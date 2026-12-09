// Package overlay shows one layer-shell surface with key hints, reads the
// keyboard, and clicks the chosen element through zwlr_virtual_pointer.
package overlay

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/vcaesar/go-wayland/client"
	keyboard_shortcuts_inhibit "github.com/vcaesar/go-wayland/unstable/keyboard-shortcuts-inhibit-v1"
	xdg_output "github.com/vcaesar/go-wayland/unstable/xdg-output-v1"
	wlr_layer_shell "github.com/vcaesar/go-wayland/wlr/layer-shell-v1"
	wlr_virtual_pointer "github.com/vcaesar/go-wayland/wlr/virtual-pointer-v1"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/bogorad/hints-golang-wayland/internal/hints"
)

const (
	namespace = "hints-golang-wayland"
	btnLeft   = 0x110
	stateUp   = 0
	stateDown = 1
	escKey    = 1
	bkspKey   = 14
)

// Hint is one element: its label and its global logical centre.
type Hint struct {
	Label string
	X, Y  int32 // click point: the element centre, global logical
	Left  int32 // element left edge, global logical: where the label is drawn
}

// Options controls the overlay appearance and accepted key alphabet.
type Options struct {
	Alphabet        []rune
	Uppercase       bool
	FontSize        float64
	TextColor       color.RGBA
	BackgroundColor color.RGBA
	TypedColor      color.RGBA

	// BeforeClick runs after the label is complete and before the click. If it
	// returns an error, the overlay sends no click and Run returns the error.
	// The labwc path uses it to stop a click after the window changed. Sway
	// leaves it nil.
	BeforeClick func() error
}

// Result is the outcome: whether a click was sent and where.
type Result struct {
	Clicked bool
	Point   hints.Point
}

type output struct {
	wl     *client.Output
	xo     *xdg_output.Output
	name   string
	x, y   int32
	w, h   int32
	loaded bool
}

type shmBuf struct {
	b        *client.Buffer
	released bool
	inuse    bool
}

type app struct {
	display    *client.Display
	compositor *client.Compositor
	shm        *client.Shm
	seat       *client.Seat
	layerShell *wlr_layer_shell.LayerShell
	ksi        *keyboard_shortcuts_inhibit.KeyboardShortcutsInhibitManager
	vpMgr      *wlr_virtual_pointer.VirtualPointerManager
	xdgMgr     *xdg_output.OutputManager

	outputs []*output
	target  *output
	box     hints.Box
	output  string

	surface   *client.Surface
	layer     *wlr_layer_shell.LayerSurface
	inhibitor *keyboard_shortcuts_inhibit.KeyboardShortcutsInhibitor
	vpointer  *wlr_virtual_pointer.VirtualPointer
	keyboard  *client.Keyboard
	keymap    map[uint32]rune
	mods      modGuard

	hints    []Hint
	filter   *hints.Filter
	alphabet map[rune]bool
	face     font.Face
	ascent   int
	opts     Options

	targetW, targetH int32

	mu       sync.Mutex
	stopping bool
	chosen   *hints.Point // set by match; the click happens in Run
	seenKb   bool
	cancel   bool
	result   Result
	runErr   error

	curBuf  *shmBuf
	pending []*shmBuf

	mappedOnce sync.Once
	mapped     chan struct{}
	doneOnce   sync.Once
	done       chan struct{}
	dumpOnce   sync.Once
}

// Run shows the overlay on outputName and reads the keyboard until a label
// matches, the user cancels, or ctx ends. On a match it destroys the overlay
// and clicks the chosen element. A ctx expiry, Esc, or focus loss is a cancel.
func Run(ctx context.Context, outputName string, hs []Hint, opts Options) (Result, error) {
	if len(hs) == 0 {
		return Result{}, errors.New("overlay: no hints")
	}
	alphabet := opts.Alphabet
	if len(alphabet) == 0 {
		alphabet = hints.HomeRow
	}
	if opts.FontSize <= 0 {
		opts.FontSize = 16
	}
	a := &app{
		hints:    hs,
		alphabet: make(map[rune]bool, len(alphabet)),
		mapped:   make(chan struct{}),
		done:     make(chan struct{}),
		output:   outputName,
		opts:     opts,
		mods:     newModGuard(),
	}
	for _, r := range alphabet {
		a.alphabet[r] = true
	}
	labels := make([]string, len(hs))
	for i, h := range hs {
		labels[i] = h.Label
	}
	a.filter = hints.NewFilter(labels)

	if err := a.setup(); err != nil {
		a.teardown()
		return Result{}, err
	}
	defer a.teardown()

	if err := a.buildFace(); err != nil {
		return Result{}, err
	}
	if err := a.createSurface(); err != nil {
		return Result{}, err
	}

	disp := make(chan error, 1)
	go func() { disp <- a.dispatchLoop() }()

	select {
	case <-a.mapped:
	case <-ctx.Done():
		a.display.Context().Close()
		<-disp
		return Result{Clicked: false}, nil
	case err := <-disp:
		if err != nil {
			return Result{}, err
		}
		return Result{}, errors.New("overlay: dispatch ended before map")
	}

	select {
	case <-a.done:
		<-disp
		// The dispatch loop has ended; only this goroutine touches Wayland
		// now. The overlay is already destroyed. Click exactly once.
		a.mu.Lock()
		chosen := a.chosen
		a.mu.Unlock()
		if chosen != nil {
			if opts.BeforeClick != nil {
				if err := opts.BeforeClick(); err != nil {
					return Result{Clicked: false}, err
				}
			}
			a.click(*chosen)
			a.result = Result{Clicked: true, Point: *chosen}
			// Flush and give the compositor time to deliver the injected
			// click before this connection is torn down.
			_ = a.display.Roundtrip()
			time.Sleep(150 * time.Millisecond)
		}
	case <-ctx.Done():
		a.display.Context().Close()
		<-disp
		return Result{Clicked: false}, nil
	case err := <-disp:
		if err != nil {
			return Result{}, err
		}
		return Result{Clicked: false}, nil
	}
	if a.runErr != nil {
		return Result{}, a.runErr
	}
	return a.result, nil
}

func (a *app) setup() error {
	display, err := client.Connect("")
	if err != nil {
		return fmt.Errorf("overlay: connect: %w", err)
	}
	a.display = display
	c := display.Context()
	display.SetErrorHandler(func(e client.DisplayErrorEvent) {
		a.runErr = fmt.Errorf("overlay: display error: %s", e.Message)
	})

	registry, err := display.GetRegistry()
	if err != nil {
		return fmt.Errorf("overlay: get registry: %w", err)
	}
	registry.SetGlobalHandler(func(e client.RegistryGlobalEvent) {
		bind := func(dst client.Proxy) {
			if err := registry.Bind(e.Name, e.Interface, e.Version, dst); err != nil {
				a.runErr = fmt.Errorf("overlay: bind %s: %w", e.Interface, err)
			}
		}
		switch e.Interface {
		case client.CompositorInterfaceName:
			a.compositor = client.NewCompositor(c)
			bind(a.compositor)
		case client.ShmInterfaceName:
			a.shm = client.NewShm(c)
			bind(a.shm)
		case client.SeatInterfaceName:
			a.seat = client.NewSeat(c)
			bind(a.seat)
			a.seat.SetCapabilitiesHandler(a.onCapabilities)
		case wlr_layer_shell.LayerShellInterfaceName:
			a.layerShell = wlr_layer_shell.NewLayerShell(c)
			bind(a.layerShell)
		case keyboard_shortcuts_inhibit.KeyboardShortcutsInhibitManagerInterfaceName:
			a.ksi = keyboard_shortcuts_inhibit.NewKeyboardShortcutsInhibitManager(c)
			bind(a.ksi)
		case wlr_virtual_pointer.VirtualPointerManagerInterfaceName:
			a.vpMgr = wlr_virtual_pointer.NewVirtualPointerManager(c)
			bind(a.vpMgr)
		case xdg_output.OutputManagerInterfaceName:
			a.xdgMgr = xdg_output.NewOutputManager(c)
			bind(a.xdgMgr)
		case client.OutputInterfaceName:
			out := client.NewOutput(c)
			bind(out)
			a.outputs = append(a.outputs, &output{wl: out})
		}
	})
	if err := display.Roundtrip(); err != nil {
		return fmt.Errorf("overlay: registry roundtrip: %w", err)
	}
	if err := display.Roundtrip(); err != nil {
		return fmt.Errorf("overlay: registry roundtrip: %w", err)
	}

	if a.compositor == nil || a.shm == nil || a.seat == nil || a.layerShell == nil ||
		a.vpMgr == nil || a.xdgMgr == nil || len(a.outputs) == 0 {
		return errors.New("overlay: a required Wayland global is missing")
	}

	a.pollOutputs()
	// A few extra roundtrips let the seat capabilities, keyboard object, and
	// keymap arrive before the surface is created.
	for i := 0; i < 2; i++ {
		if err := display.Roundtrip(); err != nil {
			break
		}
	}

	vp, err := a.vpMgr.CreateVirtualPointer(a.seat)
	if err != nil {
		return fmt.Errorf("overlay: create virtual pointer: %w", err)
	}
	a.vpointer = vp
	return nil
}

func (a *app) onCapabilities(e client.SeatCapabilitiesEvent) {
	if a.keyboard != nil || e.Capabilities&uint32(client.SeatCapabilityKeyboard) == 0 {
		return
	}
	kb, err := a.seat.GetKeyboard()
	if err != nil {
		return
	}
	a.keyboard = kb
	kb.SetKeymapHandler(a.onKeymap)
	kb.SetEnterHandler(func(client.KeyboardEnterEvent) {
		a.seenKb = true
		a.mods.enter()
	})
	kb.SetLeaveHandler(func(client.KeyboardLeaveEvent) {
		a.mods.leave()
		a.mu.Lock()
		active := a.seenKb && !a.stopping
		a.mu.Unlock()
		if active {
			a.cancelNow()
		}
	})
	kb.SetKeyHandler(a.onKey)
	kb.SetModifiersHandler(a.onModifiers)
}

// onModifiers cancels the run when a command modifier becomes pressed that was
// not held at keyboard enter. This catches a labwc keybinding (for example
// Alt+Tab) that raises another window without a foreign-toplevel event.
func (a *app) onModifiers(e client.KeyboardModifiersEvent) {
	if a.mods.modifiers(e.ModsDepressed, e.ModsLatched) {
		a.cancelNow()
	}
}

func (a *app) pollOutputs() {
	for _, o := range a.outputs {
		xo, err := a.xdgMgr.GetXdgOutput(o.wl)
		if err != nil {
			continue
		}
		o.xo = xo
		out := o
		xo.SetLogicalPositionHandler(func(e xdg_output.OutputLogicalPositionEvent) {
			out.x, out.y = e.X, e.Y
		})
		xo.SetLogicalSizeHandler(func(e xdg_output.OutputLogicalSizeEvent) {
			out.w, out.h = e.Width, e.Height
			out.loaded = true
		})
		xo.SetNameHandler(func(e xdg_output.OutputNameEvent) { out.name = e.Name })
	}
	for i := 0; i < 2; i++ {
		if err := a.display.Roundtrip(); err != nil {
			break
		}
	}

	a.target = nil
	if a.output != "" {
		for _, o := range a.outputs {
			if o.loaded && o.name == a.output {
				a.target = o
				break
			}
		}
	}
	if a.target == nil {
		for _, o := range a.outputs {
			if o.loaded && o.w > 0 && o.h > 0 {
				a.target = o
				break
			}
		}
	}
	rects := make([]hints.Rect, 0, len(a.outputs))
	for _, o := range a.outputs {
		rects = append(rects, hints.Rect{X: o.x, Y: o.y, W: o.w, H: o.h})
	}
	a.box = hints.BoundingBox(rects)
}

func (a *app) createSurface() error {
	if a.target == nil {
		return errors.New("overlay: no usable output")
	}
	a.targetW, a.targetH = a.target.w, a.target.h

	surface, err := a.compositor.CreateSurface()
	if err != nil {
		return fmt.Errorf("overlay: create surface: %w", err)
	}
	a.surface = surface

	layer, err := a.layerShell.GetLayerSurface(surface, a.target.wl,
		uint32(wlr_layer_shell.LayerShellLayerOverlay), namespace)
	if err != nil {
		return fmt.Errorf("overlay: get layer surface: %w", err)
	}
	a.layer = layer
	layer.SetConfigureHandler(a.onConfigure)
	layer.SetClosedHandler(func(wlr_layer_shell.LayerSurfaceClosedEvent) { a.cancelNow() })

	anchor := uint32(wlr_layer_shell.LayerSurfaceAnchorTop |
		wlr_layer_shell.LayerSurfaceAnchorBottom |
		wlr_layer_shell.LayerSurfaceAnchorLeft |
		wlr_layer_shell.LayerSurfaceAnchorRight)
	if err := layer.SetAnchor(anchor); err != nil {
		return fmt.Errorf("overlay: set anchor: %w", err)
	}
	if err := layer.SetExclusiveZone(-1); err != nil {
		return fmt.Errorf("overlay: set exclusive zone: %w", err)
	}
	if err := layer.SetKeyboardInteractivity(uint32(wlr_layer_shell.LayerSurfaceKeyboardInteractivityExclusive)); err != nil {
		return fmt.Errorf("overlay: set keyboard interactivity: %w", err)
	}
	if err := layer.SetSize(0, 0); err != nil {
		return fmt.Errorf("overlay: set size: %w", err)
	}

	// The keyboard shortcuts inhibitor is optional: labwc does not offer it.
	// With it the compositor sends shortcut keys to the overlay. Without it
	// labwc runs its own keybindings (A-Tab, A-F4, workspace keys) under the
	// overlay and reports focus only after the overlay ends. So the toplevel
	// watch can miss a keybinding that raises another window. The keyboard
	// handler guards this: it cancels on a new Ctrl, Alt or Super press and on
	// a key press while such a modifier is held. Only a present global is
	// used; Sway is unchanged.
	if a.ksi != nil {
		inhib, err := a.ksi.InhibitShortcuts(surface, a.seat)
		if err != nil {
			return fmt.Errorf("overlay: inhibit shortcuts: %w", err)
		}
		a.inhibitor = inhib
	}

	if err := surface.Commit(); err != nil {
		return fmt.Errorf("overlay: initial commit: %w", err)
	}
	return nil
}

func (a *app) buildFace() error {
	f, err := opentype.Parse(gomono.TTF)
	if err != nil {
		return fmt.Errorf("overlay: parse font: %w", err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: a.opts.FontSize, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return fmt.Errorf("overlay: new face: %w", err)
	}
	a.face = face
	a.ascent = face.Metrics().Ascent.Ceil()
	return nil
}

func (a *app) onConfigure(e wlr_layer_shell.LayerSurfaceConfigureEvent) {
	if a.layer == nil || a.isStopping() {
		return
	}
	if err := a.layer.AckConfigure(e.Serial); err != nil {
		return
	}
	w, h := e.Width, e.Height
	if w == 0 {
		w = uint32(a.targetW)
	}
	if h == 0 {
		h = uint32(a.targetH)
	}
	if w == 0 || h == 0 {
		return
	}
	a.targetW, a.targetH = int32(w), int32(h)
	a.draw(a.filter.Remaining())
	a.mappedOnce.Do(func() { close(a.mapped) })
	if path := os.Getenv("HINTS_DUMP"); path != "" {
		a.dumpOnce.Do(func() {
			if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
				_, _ = f.WriteString("READY\n")
				_ = f.Close()
			}
		})
	}
}

func (a *app) draw(idxs []int) {
	w, h := int(a.targetW), int(a.targetH)
	if w <= 0 || h <= 0 || a.target == nil || a.surface == nil {
		return
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	src := image.NewUniform(a.opts.TextColor)
	typed := image.NewUniform(a.opts.TypedColor)
	bg := image.NewUniform(a.opts.BackgroundColor)
	d := &font.Drawer{Dst: img, Src: src, Face: a.face}
	prefix := a.filter.Typed()
	for _, idx := range idxs {
		hint := a.hints[idx]
		cx := int(hint.X - a.target.x)
		cy := int(hint.Y - a.target.y)
		text := hint.Label
		pfx := prefix
		if a.opts.Uppercase {
			text = strings.ToUpper(text) // display only; typed keys stay lowercase
			pfx = strings.ToUpper(pfx)
		}
		width := font.MeasureString(a.face, text).Ceil()
		// Draw the label at the element's left edge, vertically centred, so it
		// does not hide the element's text. If the element is narrower than
		// the label, centre the label on the element instead.
		x0 := int(hint.Left-a.target.x) + 2
		if elemW := 2 * (cx - int(hint.Left-a.target.x)); elemW < width+4 {
			x0 = cx - width/2
		}
		top := cy - a.ascent/2
		box := image.Rect(x0-2, top-2, x0+width+3, top+a.ascent+3)
		draw.Draw(img, box, bg, image.Point{}, draw.Over)
		d.Dot = fixed.P(x0, cy+a.ascent/2)
		if pfx != "" && strings.HasPrefix(text, pfx) {
			d.Src = typed
			d.DrawString(pfx)
			d.Dot = fixed.P(x0+font.MeasureString(a.face, pfx).Ceil(), cy+a.ascent/2)
			text = text[len(pfx):]
		}
		d.Src = src
		d.DrawString(text)
	}
	nb, err := a.makeBuffer(w, h, img)
	if err != nil {
		a.cancelNow()
		return
	}
	if err := a.surface.Attach(nb.b, 0, 0); err != nil {
		a.destroyBuf(nb)
		return
	}
	_ = a.surface.DamageBuffer(0, 0, int32(w), int32(h))
	if err := a.surface.Commit(); err != nil {
		a.destroyBuf(nb)
		return
	}
	a.mu.Lock()
	old := a.curBuf
	a.curBuf = nb
	nb.inuse = true
	a.mu.Unlock()
	if old != nil {
		a.retireBuf(old)
	}
}

func (a *app) makeBuffer(w, h int, img *image.RGBA) (*shmBuf, error) {
	size := w * h * 4
	fd, err := memfdCreate()
	if err != nil {
		return nil, err
	}
	defer closeFd(fd)
	if err := ftruncate(fd, int64(size)); err != nil {
		return nil, err
	}
	data, err := mmapRW(fd, size)
	if err != nil {
		return nil, err
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			si := y*img.Stride + x*4
			di := (y*w + x) * 4
			// wl_shm ARGB8888 little-endian is B,G,R,A; image.RGBA already
			// stores premultiplied values.
			data[di+0] = img.Pix[si+2]
			data[di+1] = img.Pix[si+1]
			data[di+2] = img.Pix[si+0]
			data[di+3] = img.Pix[si+3]
		}
	}
	munmap(data)

	pool, err := a.shm.CreatePool(fd, int32(size))
	if err != nil {
		return nil, err
	}
	buf, err := pool.CreateBuffer(0, int32(w), int32(h), int32(w*4), uint32(client.ShmFormatArgb8888))
	_ = pool.Destroy()
	if err != nil {
		return nil, err
	}
	sb := &shmBuf{b: buf}
	buf.SetReleaseHandler(func(client.BufferReleaseEvent) { a.onRelease(sb) })
	return sb, nil
}

func (a *app) retireBuf(b *shmBuf) {
	a.mu.Lock()
	b.inuse = false
	destroy := b.released
	a.mu.Unlock()
	if destroy {
		a.destroyBuf(b)
		return
	}
	a.mu.Lock()
	a.pending = append(a.pending, b)
	a.mu.Unlock()
}

func (a *app) onRelease(b *shmBuf) {
	a.mu.Lock()
	b.released = true
	destroy := !b.inuse
	if destroy {
		for i, p := range a.pending {
			if p == b {
				a.pending = append(a.pending[:i], a.pending[i+1:]...)
				break
			}
		}
	}
	a.mu.Unlock()
	if destroy {
		a.destroyBuf(b)
	}
}

func (a *app) destroyBuf(b *shmBuf) { _ = b.b.Destroy() }

func (a *app) onKeymap(e client.KeyboardKeymapEvent) {
	fd := e.Fd
	if fd < 0 {
		return
	}
	defer closeFd(fd)
	if e.Size == 0 {
		return
	}
	data, err := mmapRO(fd, int(e.Size))
	if err != nil {
		return
	}
	km, err := hints.ParseKeymap(data)
	munmap(data)
	if err == nil {
		a.keymap = km
	}
}

func (a *app) onKey(e client.KeyboardKeyEvent) {
	if e.State != uint32(client.KeyboardKeyStatePressed) || a.isStopping() {
		return
	}
	// A key press while a command modifier is held is a compositor binding,
	// not a label key. Cancel and never click.
	if a.mods.keyPress() {
		a.cancelNow()
		return
	}
	switch e.Key {
	case escKey:
		a.cancelNow()
		return
	case bkspKey:
		a.filter.Backspace()
		a.draw(a.filter.Remaining())
		return
	}
	km := a.keymap
	if km == nil {
		km = hints.FallbackKeymap()
	}
	letter, ok := km[e.Key]
	if !ok || !a.alphabet[letter] {
		return
	}
	a.filter.Push(letter)
	if idx, ok := a.filter.Match(); ok {
		a.match(idx)
		return
	}
	a.draw(a.filter.Remaining())
}

// match records the chosen point and closes the overlay. It does NOT click:
// Run clicks on its own goroutine after the dispatch loop has ended, so a
// timeout can never interleave with a half-sent click.
func (a *app) match(idx int) {
	a.mu.Lock()
	if a.stopping {
		a.mu.Unlock()
		return
	}
	h := a.hints[idx]
	a.chosen = &hints.Point{X: h.X, Y: h.Y}
	a.stopping = true
	a.mu.Unlock()
	a.destroyOverlay()
	a.doneOnce.Do(func() { close(a.done) })
}

// isStopping reports whether the run has ended (match, cancel, or teardown).
func (a *app) isStopping() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stopping
}

func (a *app) cancelNow() {
	a.mu.Lock()
	if a.stopping {
		a.mu.Unlock()
		return
	}
	a.stopping = true
	a.cancel = true
	a.mu.Unlock()
	a.destroyOverlay()
	a.doneOnce.Do(func() { close(a.done) })
}

func (a *app) destroyOverlay() {
	if a.inhibitor != nil {
		_ = a.inhibitor.Destroy()
		a.inhibitor = nil
	}
	if a.layer != nil {
		_ = a.layer.Destroy()
		a.layer = nil
	}
	if a.surface != nil {
		_ = a.surface.Destroy()
		a.surface = nil
	}
}

func (a *app) click(point hints.Point) {
	if a.vpointer == nil {
		return
	}
	x, y, xe, ye := hints.Absolute(point, a.box)
	_ = a.vpointer.MotionAbsolute(0, x, y, xe, ye)
	_ = a.vpointer.Frame()
	_ = a.vpointer.Button(0, btnLeft, stateDown)
	_ = a.vpointer.Frame()
	_ = a.vpointer.Button(0, btnLeft, stateUp)
	_ = a.vpointer.Frame()
}

func (a *app) dispatchLoop() error {
	c := a.display.Context()
	for {
		a.mu.Lock()
		stopping := a.stopping
		a.mu.Unlock()
		if stopping {
			return nil
		}
		d := c.GetDispatch()
		if err := d(); err != nil {
			a.mu.Lock()
			stopping = a.stopping
			a.mu.Unlock()
			if stopping {
				return nil
			}
			return err
		}
	}
}

func (a *app) teardown() {
	a.mu.Lock()
	a.stopping = true
	a.mu.Unlock()
	if a.display != nil {
		_ = a.display.Context().Close()
	}
}
