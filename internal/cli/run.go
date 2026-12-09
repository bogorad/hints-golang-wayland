package cli

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/bogorad/hints-golang-wayland/internal/atspi"
	"github.com/bogorad/hints-golang-wayland/internal/config"
	"github.com/bogorad/hints-golang-wayland/internal/hints"
	"github.com/bogorad/hints-golang-wayland/internal/overlay"
	"github.com/bogorad/hints-golang-wayland/internal/sway"
	"github.com/bogorad/hints-golang-wayland/internal/toplevel"
)

// runMode says which compositor path a run uses.
type runMode int

const (
	modeUnknown runMode = iota
	modeSway
	modeLabwc
)

// errUnsupportedCompositor is the clear error for a compositor the tool does
// not know.
var errUnsupportedCompositor = errors.New("unsupported compositor: set SWAYSOCK for Sway, or run under labwc (LABWC_PID set, or XDG_CURRENT_DESKTOP contains labwc)")

// chooseMode is the one place that decides the compositor path. Sway wins when
// $SWAYSOCK is set. Else labwc is used when $LABWC_PID is set or
// $XDG_CURRENT_DESKTOP is a colon-separated list that contains "labwc" (case
// insensitive). Else it returns the unsupported-compositor error. It is pure
// so it can be tested.
func chooseMode(swaySock, labwcPID, currentDesktop string) (runMode, error) {
	if swaySock != "" {
		return modeSway, nil
	}
	if labwcPID != "" || desktopHasLabwc(currentDesktop) {
		return modeLabwc, nil
	}
	return modeUnknown, errUnsupportedCompositor
}

// desktopHasLabwc reports whether a colon-separated XDG_CURRENT_DESKTOP list
// has a "labwc" entry, ignoring case.
func desktopHasLabwc(desktop string) bool {
	for _, part := range strings.Split(desktop, ":") {
		if strings.EqualFold(strings.TrimSpace(part), "labwc") {
			return true
		}
	}
	return false
}

// runHints performs one hints run with the resolved config and returns the
// process exit code: 0 clicked, 1 cancelled, 2 error.
func runHints(cfg config.Config) int {
	ctx := context.Background()

	// Watchdog: some setup calls (Sway socket, D-Bus auth, Wayland roundtrips)
	// have no deadline of their own. Never let one hang the tool. Process exit
	// also makes Sway drop any overlay that holds the keyboard. The budget is
	// far past the run timeout, so it cannot cut a normal click.
	watchdog := time.AfterFunc(setupBudget+cfg.Timeout+5*time.Second, func() {
		fmt.Fprintln(os.Stderr, "hints: watchdog: run took too long, exiting")
		os.Exit(2)
	})
	defer watchdog.Stop()

	mode, err := chooseMode(os.Getenv("SWAYSOCK"), os.Getenv("LABWC_PID"), os.Getenv("XDG_CURRENT_DESKTOP"))
	if err != nil {
		return fail(err)
	}
	if mode == modeSway {
		return runSway(ctx, cfg)
	}
	return runLabwc(ctx, cfg)
}

// runSway is the Sway path. It is unchanged from the earlier single-mode run:
// focused window from Sway IPC, app by PID, frame by PID, origin from the Sway
// node rect. The labwc path does not reuse any of this.
func runSway(ctx context.Context, cfg config.Config) int {
	sc, err := sway.DialEnv()
	if err != nil {
		return fail(err)
	}
	focused, err := sc.FocusedWindow()
	sc.Close()
	if err != nil {
		return fail(err)
	}

	addr, err := atspi.BusAddress(ctx)
	if err != nil {
		return fail(err)
	}
	conn, err := atspi.Dial(addr, atspi.PerCallTimeout)
	if err != nil {
		return fail(err)
	}
	defer conn.Close()

	apps, err := atspi.DiscoverPID(ctx, conn, focused.PID)
	if err != nil {
		return fail(err)
	}
	winW := int32(focused.WindowRect.Width)
	winH := int32(focused.WindowRect.Height)
	app, frame, err := atspi.Select(apps, focused.PID, focused.Name, winW, winH)
	if err != nil {
		return fail(err)
	}

	appID := focused.AppID
	if appID == "" {
		appID = focused.Class
	}
	return finishRun(ctx, cfg, runInput{
		conn:  conn,
		app:   app,
		frame: frame,
		appID: appID,
		winW:  winW,
		winH:  winH,
		origin: hints.ContentOrigin(
			int32(focused.Rect.X), int32(focused.Rect.Y),
			int32(focused.WindowRect.X), int32(focused.WindowRect.Y),
		),
		offset:  hints.FrameOffset(hints.MajorVersion(app.Version), focused.Border),
		output:  focused.Output,
		recheck: func() error { return sameFocus(focused) },
	})
}

// runLabwc is the labwc path. There is no IPC: the focused window comes from
// foreign-toplevel. That protocol gives no position, so the run is refused
// unless the window is maximized or fullscreen on exactly one output. Then the
// frame fills the output and its origin is the output's logical origin.
func runLabwc(ctx context.Context, cfg config.Config) int {
	sess, err := toplevel.Open(ctx)
	if err != nil {
		return fail(err)
	}
	defer sess.Close()
	top := sess.Toplevel()
	if err := requireLabwc(top); err != nil {
		return fail(err)
	}
	// The title must name one window among all foreign toplevels. The room's
	// accessibility bus holds only this compositor's apps, so a unique title
	// ties the frame to the window.
	if top.TitleCount > 1 {
		return fail(errors.New("two windows have the same title; close one or rename it"))
	}
	out := top.Outputs[0]

	addr, err := atspi.BusAddress(ctx)
	if err != nil {
		return fail(err)
	}
	conn, err := atspi.Dial(addr, atspi.PerCallTimeout)
	if err != nil {
		return fail(err)
	}
	defer conn.Close()

	apps, err := atspi.DiscoverAll(ctx, conn)
	if err != nil {
		return fail(err)
	}
	debugFrames(top.Title, apps, out.W, out.H)
	app, frame, err := atspi.SelectNoPID(apps, top.Title, out.W, out.H)
	if err != nil {
		return fail(err)
	}

	return finishRun(ctx, cfg, runInput{
		conn:   conn,
		app:    app,
		frame:  frame,
		appID:  top.AppID,
		winW:   out.W,
		winH:   out.H,
		origin: hints.Point{X: out.X, Y: out.Y},
		offset: 0,
		output: out.Name,
		base:   sess.Ctx(),
		beforeClick: func() error {
			if sess.Changed() {
				return toplevel.ErrChanged
			}
			return nil
		},
	})
}

// requireLabwc refuses unless the window is maximized or fullscreen and on
// exactly one output. The message tells the person to maximize the window.
func requireLabwc(top *toplevel.Toplevel) error {
	if !top.Maximized && !top.Fullscreen {
		return fmt.Errorf("maximize the focused window: labwc reports it is neither maximized nor fullscreen")
	}
	if len(top.Outputs) != 1 {
		return fmt.Errorf("maximize the focused window on exactly one output: it entered %d outputs", len(top.Outputs))
	}
	return nil
}

// runInput is the shared input of the two paths: the chosen frame, the size
// the element extents use, the origin and frame offset that turn a
// window-relative point into a global point, the output name, and the focus
// re-check.
type runInput struct {
	conn    *atspi.Conn
	app     atspi.App
	frame   atspi.Frame
	appID   string
	winW    int32
	winH    int32
	origin  hints.Point
	offset  int32
	output  string
	recheck func() error // pre-overlay focus check (Sway)

	// base is the parent of the overlay context (labwc watch context). A nil
	// base uses ctx.
	base context.Context
	// beforeClick is the overlay before-click guard (labwc). A nil value leaves
	// the Sway behaviour unchanged.
	beforeClick func() error
}

// finishRun is the common tail: per-app rules, walk, labels, dump, focus
// re-check, and the overlay run. Both paths call it.
func finishRun(ctx context.Context, cfg config.Config, in runInput) int {
	ar := cfg.Apps[in.appID]
	rules := atspi.Rules{
		HideRoles:    roleSet(ar.HideRoles),
		ShowRoles:    roleSet(ar.ShowRoles),
		DescendRoles: roleSet(ar.DescendRoles),
		MinSize:      ar.MinSize,
	}
	if ar.WakeChromium || isChromiumToolkit(in.app.Toolkit) {
		atspi.WakeChromium(ctx, in.conn, in.frame.Ref, "chromium")
	}

	elems, err := atspi.Walk(ctx, in.conn, in.frame.Ref, in.winW, in.winH, 10*time.Second, rules)
	if err != nil {
		return fail(err)
	}
	if len(elems) == 0 {
		return fail(fmt.Errorf("no clickable elements in the focused window"))
	}

	labels, err := hints.Labels(len(elems), cfg.Alphabet)
	if err != nil {
		return fail(err)
	}
	hs := make([]overlay.Hint, len(elems))
	for i, e := range elems {
		c := hints.Center(in.origin, hints.Rect{X: e.Ext.X, Y: e.Ext.Y, W: e.Ext.W, H: e.Ext.H}, in.offset)
		c.X += ar.Offset.X
		c.Y += ar.Offset.Y
		hs[i] = overlay.Hint{Label: labels[i], X: c.X, Y: c.Y, Left: c.X - e.Ext.W/2}
	}
	writeDump(labels, elems, hs)

	opts := overlay.Options{
		Alphabet:        cfg.Alphabet,
		Uppercase:       cfg.Uppercase,
		FontSize:        cfg.FontSize,
		TextColor:       toRGBA(cfg.Text),
		BackgroundColor: toRGBA(cfg.Background),
		TypedColor:      toRGBA(cfg.Typed),
		BeforeClick:     in.beforeClick,
	}
	// The AT-SPI work above can take seconds. If focus, workspace, or geometry
	// changed meanwhile, the computed points are stale: stop, never click.
	if in.recheck != nil {
		if err := in.recheck(); err != nil {
			return fail(err)
		}
	}
	base := ctx
	if in.base != nil {
		base = in.base
	}
	runCtx, cancel := context.WithTimeout(base, cfg.Timeout)
	defer cancel()
	res, err := overlay.Run(runCtx, in.output, hs, opts)
	if err != nil {
		return fail(err)
	}
	if !res.Clicked {
		fmt.Fprintln(os.Stderr, "hints: cancelled")
		return 1
	}
	return 0
}

// debugFrames prints one line per frame on the accessibility bus when
// HINTS_DEBUG is set. It shows only the ACTIVE flag, whether the name equals
// the title (true/false, never the name text), and the frame size against the
// output size. It never logs element names or text.
func debugFrames(title string, apps []atspi.App, outW, outH int32) {
	if os.Getenv("HINTS_DEBUG") == "" {
		return
	}
	for _, a := range apps {
		for _, f := range a.Frames {
			fmt.Fprintf(os.Stderr,
				"hints: debug: frame active=%t name-match=%t frame=%dx%d output=%dx%d\n",
				f.Active, f.Name == title, f.Ext.W, f.Ext.H, outW, outH)
		}
	}
}

func roleSet(roles []uint32) map[uint32]bool {
	if len(roles) == 0 {
		return nil
	}
	m := make(map[uint32]bool, len(roles))
	for _, r := range roles {
		m[r] = true
	}
	return m
}

func toRGBA(c config.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

func isChromiumToolkit(toolkit string) bool {
	switch toolkit {
	case "Chromium", "chromium", "Electron", "electron":
		return true
	}
	return false
}

// writeDump writes label and element identity to $HINTS_DUMP when set. This is
// a test hook for the smoke script; it never writes element names or text.
func writeDump(labels []string, elems []atspi.Element, hs []overlay.Hint) {
	path := os.Getenv("HINTS_DUMP")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	for i, e := range elems {
		fmt.Fprintf(f, "%s\t%d\t%s\t%s\t%d\t%d\n",
			labels[i], e.Role, e.Ref.Name, string(e.Ref.Path), hs[i].X, hs[i].Y)
	}
}

func fail(err error) int {
	msg := err.Error()
	fmt.Fprintln(os.Stderr, "hints: "+msg)
	notify(msg)
	return 2
}

// notify shows one desktop notification with a short reason. It is
// best-effort: any failure is ignored because stderr is invisible under
// Sway exec and the notification is the only user-visible channel.
func notify(reason string) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	obj := conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	obj.CallWithContext(ctx, "org.freedesktop.Notifications.Notify", 0,
		"hints", uint32(0), "", "hints: "+reason, "", []string{},
		map[string]dbus.Variant{}, int32(4000))
}

// sameFocus re-reads the focused window and fails if it is not the same
// window at the same place and size as when the hints were computed.
func sameFocus(before *sway.Focused) error {
	sc, err := sway.DialEnv()
	if err != nil {
		return err
	}
	defer sc.Close()
	now, err := sc.FocusedWindow()
	if err != nil {
		return err
	}
	if now.ID != before.ID || now.Rect != before.Rect || now.WindowRect != before.WindowRect || now.Output != before.Output {
		return fmt.Errorf("focused window changed while reading it; run again")
	}
	return nil
}

// setupBudget is the time allowed for everything before the overlay run:
// Sway, AT-SPI discovery, wake-up, walk (10 s), and extents.
const setupBudget = 15 * time.Second
