package cli

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/bogorad/hints-golang-wayland/internal/atspi"
	"github.com/bogorad/hints-golang-wayland/internal/config"
	"github.com/bogorad/hints-golang-wayland/internal/hints"
	"github.com/bogorad/hints-golang-wayland/internal/overlay"
	"github.com/bogorad/hints-golang-wayland/internal/sway"
)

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
	ar := cfg.Apps[appID]
	rules := atspi.Rules{
		HideRoles:    roleSet(ar.HideRoles),
		ShowRoles:    roleSet(ar.ShowRoles),
		DescendRoles: roleSet(ar.DescendRoles),
		MinSize:      ar.MinSize,
	}
	if ar.WakeChromium || isChromiumToolkit(app.Toolkit) {
		atspi.WakeChromium(ctx, conn, frame.Ref, "chromium")
	}

	elems, err := atspi.Walk(ctx, conn, frame.Ref, winW, winH, 10*time.Second, rules)
	if err != nil {
		return fail(err)
	}
	if len(elems) == 0 {
		return fail(fmt.Errorf("no clickable elements in the focused window"))
	}

	origin := hints.ContentOrigin(
		int32(focused.Rect.X), int32(focused.Rect.Y),
		int32(focused.WindowRect.X), int32(focused.WindowRect.Y),
	)
	offset := hints.FrameOffset(hints.MajorVersion(app.Version), focused.Border)

	labels, err := hints.Labels(len(elems), cfg.Alphabet)
	if err != nil {
		return fail(err)
	}
	hs := make([]overlay.Hint, len(elems))
	for i, e := range elems {
		c := hints.Center(origin, hints.Rect{X: e.Ext.X, Y: e.Ext.Y, W: e.Ext.W, H: e.Ext.H}, offset)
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
	}
	// The AT-SPI work above can take seconds. If focus, workspace, or geometry
	// changed meanwhile, the computed points are stale: stop, never click.
	if err := sameFocus(focused); err != nil {
		return fail(err)
	}
	runCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	res, err := overlay.Run(runCtx, focused.Output, hs, opts)
	if err != nil {
		return fail(err)
	}
	if !res.Clicked {
		fmt.Fprintln(os.Stderr, "hints: cancelled")
		return 1
	}
	return 0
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
