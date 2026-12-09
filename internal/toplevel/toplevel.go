// Package toplevel reads the activated window from a wlroots-style compositor
// (labwc) over zwlr_foreign_toplevel_manager_v1. labwc has no IPC, so the
// tool takes the focused window title, app_id, state, and output from this
// protocol. Foreign-toplevel gives no window position and no PID, so this
// package never guesses an origin: the caller must prove the window fills one
// output.
//
// A proxy ID is valid only on one Wayland connection. So the package keeps one
// connection open for the whole run. After Open, one goroutine dispatches that
// connection and sets a changed flag and cancels a context when the window
// moves or changes. The caller reads the flag and the context; it must not
// touch the connection.
package toplevel

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vcaesar/go-wayland/client"
	xdg_output "github.com/vcaesar/go-wayland/unstable/xdg-output-v1"
	wlr_toplevel "github.com/vcaesar/go-wayland/wlr/foreign-toplevel-management-v1"
)

// Sentinel errors for the activated-toplevel lookup.
var (
	// ErrUnsupported means the compositor has no foreign-toplevel manager.
	ErrUnsupported = errors.New("unsupported compositor: no zwlr_foreign_toplevel_manager_v1")
	// ErrNoActivated means no toplevel is currently activated.
	ErrNoActivated = errors.New("no activated toplevel")
	// ErrMultipleActivated means more than one toplevel is activated.
	ErrMultipleActivated = errors.New("more than one activated toplevel")
	// ErrChanged means the focused window changed after it was read.
	ErrChanged = errors.New("focused window changed while reading it; run again")
)

// readTimeout bounds one roundtrip. A roundtrip has no deadline of its own, so
// a compositor that stops answering must not hang the tool. This stays well
// inside the caller's watchdog budget.
const readTimeout = 3 * time.Second

// outputRounds is the most roundtrips the reader does while it waits for the
// toplevel done events and the xdg-output geometry.
const outputRounds = 10

// Output is one output the toplevel entered, with its xdg-output data.
type Output struct {
	Name string // xdg-output name, e.g. "WL-1"
	X, Y int32  // logical position
	W, H int32  // logical size
}

// Toplevel is one activated window as the compositor reports it.
type Toplevel struct {
	Title      string
	AppID      string
	Maximized  bool
	Fullscreen bool
	Activated  bool
	Outputs    []Output
	// TitleCount is the number of open (not closed) toplevels whose title
	// equals Title, including this one. A value above 1 means the title does
	// not identify one window.
	TitleCount int
}

// Session holds one foreign-toplevel connection with the activated handle.
// After Open one goroutine owns the connection and watches it. The caller must
// Close the session at the end.
type Session struct {
	display *client.Display
	r       *reader
	top     *Toplevel

	watchCtx  context.Context
	cancel    context.CancelFunc
	changed   atomic.Bool
	watchDone chan struct{}

	closeOnce sync.Once
	closeErr  error
}

// Open connects to WAYLAND_DISPLAY, reads every toplevel, and returns a
// session with the single activated one. It then starts the watch goroutine.
// Open fails when no foreign-toplevel global is present, when no toplevel is
// activated, when more than one is activated, or when the state does not
// become stable within the roundtrip limit.
func Open(ctx context.Context) (*Session, error) {
	display, err := client.Connect("")
	if err != nil {
		return nil, fmt.Errorf("toplevel: connect: %w", err)
	}
	r := &reader{
		display: display,
		outputs: map[uint32]*outputInfo{},
	}
	if err := r.run(ctx); err != nil {
		_ = display.Context().Close()
		return nil, err
	}
	handle, err := r.activatedHandle()
	if err != nil {
		_ = display.Context().Close()
		return nil, err
	}
	s := &Session{
		display:   display,
		r:         r,
		top:       r.toplevelOf(handle),
		watchDone: make(chan struct{}),
	}
	s.watchCtx, s.cancel = context.WithCancel(ctx)
	r.target = handle
	r.notify = s.markChanged
	r.watching.Store(true)
	go s.watch()
	return s, nil
}

// Toplevel returns the activated toplevel read at Open.
func (s *Session) Toplevel() *Toplevel { return s.top }

// Ctx is cancelled when the watched window changes or the caller Close runs.
func (s *Session) Ctx() context.Context { return s.watchCtx }

// Changed reports whether the watched window changed since Open.
func (s *Session) Changed() bool { return s.changed.Load() }

// Close stops the watch goroutine and closes the connection. It is safe to
// call more than once.
func (s *Session) Close() error {
	s.closeOnce.Do(func() {
		s.cancel()
		s.closeErr = s.display.Context().Close()
		<-s.watchDone
	})
	return s.closeErr
}

// markChanged sets the changed flag once and cancels the watch context.
func (s *Session) markChanged() {
	if s.changed.CompareAndSwap(false, true) {
		s.cancel()
	}
}

// watch dispatches the connection until it closes. It is the only goroutine
// that touches the connection after Open.
func (s *Session) watch() {
	defer close(s.watchDone)
	c := s.display.Context()
	for {
		if err := c.GetDispatch()(); err != nil {
			return
		}
	}
}

// withDeadline runs fn and closes the connection if ctx ends or the deadline
// passes, so a blocked roundtrip cannot hang the tool.
func withDeadline(ctx context.Context, display *client.Display, fn func() error) error {
	ch := make(chan error, 1)
	go func() { ch <- fn() }()
	timer := time.NewTimer(readTimeout)
	defer timer.Stop()
	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
		_ = display.Context().Close()
		<-ch
		return ctx.Err()
	case <-timer.C:
		_ = display.Context().Close()
		<-ch
		return fmt.Errorf("toplevel: timeout reading compositor state")
	}
}

// roundtrip runs one wl_display roundtrip with the 3 s deadline.
func (r *reader) roundtrip(ctx context.Context) error {
	return withDeadline(ctx, r.display, func() error { return r.display.Roundtrip() })
}

type outputInfo struct {
	wl     *client.Output
	xo     *xdg_output.Output
	name   string
	x, y   int32
	w, h   int32
	loaded bool
}

type topInfo struct {
	title      string
	appID      string
	maximized  bool
	fullscreen bool
	activated  bool
	closed     bool
	outputIDs  []uint32
	done       bool
}

type reader struct {
	display *client.Display
	mgr     *wlr_toplevel.ForeignToplevelManager
	xdgMgr  *xdg_output.OutputManager
	outputs map[uint32]*outputInfo
	tops    []*topInfo

	// The manager global is bound after the wl_output globals so that its
	// output_enter events can reference outputs this client already bound.
	mgrGlobal  uint32
	mgrIface   string
	mgrVersion uint32

	// target is the activated handle. watching turns on the change signals,
	// which run only after Open. notify sets the session changed flag.
	target   *topInfo
	watching atomic.Bool
	notify   func()
}

// signal records a change when the watch is active. It does nothing during the
// initial read.
func (r *reader) signal() {
	if r.watching.Load() && r.notify != nil {
		r.notify()
	}
}

func (r *reader) run(ctx context.Context) error {
	d := r.display
	c := d.Context()
	var runErr error
	d.SetErrorHandler(func(e client.DisplayErrorEvent) {
		runErr = fmt.Errorf("toplevel: display error: %s", e.Message)
	})

	registry, err := d.GetRegistry()
	if err != nil {
		return fmt.Errorf("toplevel: get registry: %w", err)
	}
	registry.SetGlobalHandler(func(e client.RegistryGlobalEvent) {
		bind := func(dst client.Proxy) {
			if err := registry.Bind(e.Name, e.Interface, e.Version, dst); err != nil {
				runErr = fmt.Errorf("toplevel: bind %s: %w", e.Interface, err)
			}
		}
		switch e.Interface {
		case wlr_toplevel.ForeignToplevelManagerInterfaceName:
			r.mgrGlobal, r.mgrIface, r.mgrVersion = e.Name, e.Interface, e.Version
		case xdg_output.OutputManagerInterfaceName:
			r.xdgMgr = xdg_output.NewOutputManager(c)
			bind(r.xdgMgr)
		case client.OutputInterfaceName:
			// A new output after Open is a change.
			r.signal()
			out := client.NewOutput(c)
			bind(out)
			r.outputs[out.ID()] = &outputInfo{wl: out}
			r.setupWlOutput(out)
		}
	})

	if err := r.roundtrip(ctx); err != nil {
		if runErr != nil {
			return runErr
		}
		return fmt.Errorf("toplevel: registry roundtrip: %w", err)
	}
	if runErr != nil {
		return runErr
	}
	if r.mgrIface == "" {
		return ErrUnsupported
	}
	// All wl_output globals are bound now (the first roundtrip finished), so
	// binding the manager here lets the compositor attach output_enter events
	// to those outputs.
	r.mgr = wlr_toplevel.NewForeignToplevelManager(c)
	r.mgr.SetToplevelHandler(r.onToplevel)
	if err := registry.Bind(r.mgrGlobal, r.mgrIface, r.mgrVersion, r.mgr); err != nil {
		return fmt.Errorf("toplevel: bind manager: %w", err)
	}
	if r.xdgMgr != nil {
		for _, o := range r.outputs {
			r.setupXdgOutput(o)
		}
	}

	// Loop roundtrips until the toplevel done events and the xdg-output data
	// have all arrived and no new toplevel appeared. Two stable rounds in a
	// row avoid a race with events that trail the first roundtrip. If the
	// state is not stable, return an error and no partial data.
	stable := 0
	for i := 0; i < outputRounds; i++ {
		before := len(r.tops)
		if err := r.roundtrip(ctx); err != nil {
			if runErr != nil {
				return runErr
			}
			return fmt.Errorf("toplevel: roundtrip: %w", err)
		}
		if runErr != nil {
			return runErr
		}
		if len(r.tops) == before && r.allDone() && r.allOutputsLoaded() {
			stable++
			if stable >= 2 {
				return nil
			}
		} else {
			stable = 0
		}
	}
	return fmt.Errorf("toplevel: state not stable after %d roundtrips", outputRounds)
}

func (r *reader) onToplevel(e wlr_toplevel.ForeignToplevelManagerToplevelEvent) {
	h := e.Toplevel
	if h == nil {
		return
	}
	// A new toplevel after Open is a change.
	r.signal()
	t := &topInfo{}
	r.tops = append(r.tops, t)

	h.SetTitleHandler(func(e wlr_toplevel.ForeignToplevelHandleTitleEvent) {
		t.title = e.Title
		if t == r.target {
			r.signal()
		}
	})
	h.SetAppIdHandler(func(e wlr_toplevel.ForeignToplevelHandleAppIdEvent) {
		t.appID = e.AppId
		if t == r.target {
			r.signal()
		}
	})
	h.SetOutputEnterHandler(func(e wlr_toplevel.ForeignToplevelHandleOutputEnterEvent) {
		if e.Output == nil {
			return
		}
		t.outputIDs = append(t.outputIDs, e.Output.ID())
		if t == r.target {
			r.signal()
		}
	})
	h.SetOutputLeaveHandler(func(e wlr_toplevel.ForeignToplevelHandleOutputLeaveEvent) {
		if e.Output == nil {
			return
		}
		id := e.Output.ID()
		for i, v := range t.outputIDs {
			if v == id {
				t.outputIDs = append(t.outputIDs[:i], t.outputIDs[i+1:]...)
				break
			}
		}
		if t == r.target {
			r.signal()
		}
	})
	h.SetStateHandler(func(e wlr_toplevel.ForeignToplevelHandleStateEvent) {
		t.setState(e.State)
		if t == r.target {
			r.signal()
		}
	})
	h.SetDoneHandler(func(wlr_toplevel.ForeignToplevelHandleDoneEvent) { t.done = true })
	h.SetClosedHandler(func(wlr_toplevel.ForeignToplevelHandleClosedEvent) {
		t.closed = true
		if t == r.target {
			r.signal()
		}
	})
}

func (t *topInfo) setState(b []byte) {
	t.maximized, t.fullscreen, t.activated = false, false, false
	for i := 0; i+4 <= len(b); i += 4 {
		switch wlr_toplevel.ForeignToplevelHandleState(binary.LittleEndian.Uint32(b[i : i+4])) {
		case wlr_toplevel.ForeignToplevelHandleStateMaximized:
			t.maximized = true
		case wlr_toplevel.ForeignToplevelHandleStateFullscreen:
			t.fullscreen = true
		case wlr_toplevel.ForeignToplevelHandleStateActivated:
			t.activated = true
		}
	}
}

func (r *reader) setupWlOutput(o *client.Output) {
	o.SetGeometryHandler(func(client.OutputGeometryEvent) { r.signal() })
	o.SetModeHandler(func(client.OutputModeEvent) { r.signal() })
	o.SetScaleHandler(func(client.OutputScaleEvent) { r.signal() })
	o.SetDoneHandler(func(client.OutputDoneEvent) { r.signal() })
}

func (r *reader) setupXdgOutput(o *outputInfo) {
	xo, err := r.xdgMgr.GetXdgOutput(o.wl)
	if err != nil {
		return
	}
	o.xo = xo
	xo.SetNameHandler(func(e xdg_output.OutputNameEvent) {
		o.name = e.Name
		r.signal()
	})
	xo.SetLogicalPositionHandler(func(e xdg_output.OutputLogicalPositionEvent) {
		o.x, o.y = e.X, e.Y
		r.signal()
	})
	xo.SetLogicalSizeHandler(func(e xdg_output.OutputLogicalSizeEvent) {
		o.w, o.h = e.Width, e.Height
		o.loaded = true
		r.signal()
	})
}

func (r *reader) allDone() bool {
	for _, t := range r.tops {
		if !t.done {
			return false
		}
	}
	return true
}

func (r *reader) allOutputsLoaded() bool {
	for _, o := range r.outputs {
		if !o.loaded {
			return false
		}
	}
	return true
}

func (r *reader) outputsOf(t *topInfo) []Output {
	out := make([]Output, 0, len(t.outputIDs))
	for _, id := range t.outputIDs {
		o := r.outputs[id]
		if o == nil {
			continue
		}
		out = append(out, Output{Name: o.name, X: o.x, Y: o.y, W: o.w, H: o.h})
	}
	return out
}

// countTitle returns how many open (not closed) toplevels have the given
// title. It is pure so it can be tested.
func countTitle(tops []*topInfo, title string) int {
	n := 0
	for _, t := range tops {
		if !t.closed && t.title == title {
			n++
		}
	}
	return n
}

func (r *reader) activatedHandle() (*topInfo, error) {
	var acts []*topInfo
	for _, t := range r.tops {
		if t.activated && !t.closed {
			acts = append(acts, t)
		}
	}
	switch len(acts) {
	case 0:
		return nil, ErrNoActivated
	case 1:
		return acts[0], nil
	default:
		return nil, ErrMultipleActivated
	}
}

func (r *reader) toplevelOf(t *topInfo) *Toplevel {
	return &Toplevel{
		Title:      t.title,
		AppID:      t.appID,
		Maximized:  t.maximized,
		Fullscreen: t.fullscreen,
		Activated:  t.activated,
		Outputs:    r.outputsOf(t),
		TitleCount: countTitle(r.tops, t.title),
	}
}
