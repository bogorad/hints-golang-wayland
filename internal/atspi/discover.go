package atspi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Sentinel selection errors so the caller can craft a specific message.
var (
	ErrNotOnBus  = errors.New("app not on accessibility bus (Electron: start with ACCESSIBILITY_ENABLED=1; Qt: QT_LINUX_ACCESSIBILITY_ALWAYS_ON=1)")
	ErrAmbiguous = errors.New("ambiguous frame match in AT-SPI")
)

// Frame is one top-level frame of an application.
type Frame struct {
	Ref    Ref
	Name   string
	Ext    Extents
	Active bool
}

// App is one desktop application with its frames.
type App struct {
	Ref     Ref
	PID     uint32
	Toolkit string
	Version string
	Frames  []Frame
}

// Discover reads every desktop application with its frames. Errors on one
// application or frame do not abort the others.
func Discover(ctx context.Context, conn *Conn) ([]App, error) {
	desk, err := conn.DesktopApps(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]App, 0, len(desk))
	for _, a := range desk {
		info := appInfo(ctx, conn, a)
		if pid, err := conn.PID(ctx, a.Name); err == nil {
			info.PID = pid
		}
		out = append(out, info)
	}
	return out, nil
}

// AppRootTimeout bounds each call to a candidate app root in DiscoverPID. It
// is longer than PerCallTimeout: a busy app (md-preview right after start)
// can need about a second to answer.
const AppRootTimeout = time.Second

// DiscoverPID finds the applications of one process. It does not trust the
// registry's app list alone: after a registry restart, Qt apps do not
// re-register, and the registry hides apps that answered slowly once (both
// verified live on Sway, 2026-12-08). So it lists every connection on the
// accessibility bus, keeps those owned by pid, and reads each app root
// directly. Registry entries for pid are added too. One app per bus name.
func DiscoverPID(ctx context.Context, conn *Conn, pid uint32) ([]App, error) {
	names := connectionNames(ctx, conn)
	if len(names) == 0 {
		return nil, errors.New("accessibility bus: no connections found")
	}
	slow := &Conn{c: conn.c, perCall: AppRootTimeout}
	var out []App
	for n := range names {
		p, err := conn.PID(ctx, n)
		if err != nil || p != pid {
			continue
		}
		info := appInfo(ctx, slow, Ref{Name: n, Path: PathAppRoot})
		info.PID = p
		out = append(out, info)
	}
	return out, nil
}

// DiscoverAll reads every application on the accessibility bus, without a PID
// filter. labwc has no window PID (foreign-toplevel gives none), so the labwc
// path cannot filter by process. It lists every connection, like DiscoverPID,
// and reads each app root directly. One app per bus name.
func DiscoverAll(ctx context.Context, conn *Conn) ([]App, error) {
	names := connectionNames(ctx, conn)
	if len(names) == 0 {
		return nil, errors.New("accessibility bus: no connections found")
	}
	slow := &Conn{c: conn.c, perCall: AppRootTimeout}
	var out []App
	for n := range names {
		info := appInfo(ctx, slow, Ref{Name: n, Path: PathAppRoot})
		if p, err := conn.PID(ctx, n); err == nil {
			info.PID = p
		}
		out = append(out, info)
	}
	return out, nil
}

// connectionNames lists every name to inspect on the accessibility bus: the
// unique ":1.N" connections plus the app names from the desktop root. The
// registry list alone is not trusted (see DiscoverPID).
func connectionNames(ctx context.Context, conn *Conn) map[string]bool {
	names := map[string]bool{}
	if all, err := conn.ListNames(ctx); err == nil {
		for _, n := range all {
			if strings.HasPrefix(n, ":") {
				names[n] = true
			}
		}
	}
	if desk, err := conn.DesktopApps(ctx); err == nil {
		for _, a := range desk {
			names[a.Name] = true
		}
	}
	return names
}

// appInfo reads toolkit data and the top-level frames of one app root.
// Errors on one field or frame do not abort the others.
func appInfo(ctx context.Context, conn *Conn, a Ref) App {
	info := App{Ref: a}
	if t, err := conn.ToolkitName(ctx, a); err == nil {
		info.Toolkit = t
	}
	if v, err := conn.ToolkitVersion(ctx, a); err == nil {
		info.Version = v
	}
	if children, err := conn.Children(ctx, a); err == nil {
		for _, ch := range children {
			f := Frame{Ref: ch}
			if n, err := conn.Name(ctx, ch); err == nil {
				f.Name = n
			}
			if ext, err := conn.GetExtents(ctx, ch, CoordWindow); err == nil {
				f.Ext = ext
			}
			if st, err := conn.State(ctx, ch); err == nil {
				f.Active = HasState(st, StateActive)
			}
			info.Frames = append(info.Frames, f)
		}
	}
	return info
}

// frameTolerance is the per-axis pixel slack allowed when matching an AT-SPI
// frame to the Sway window_rect size.
const frameTolerance = 60

// Select picks the frame whose application PID matches pid. It runs before
// the overlay takes the keyboard, so the focused window's frame is still
// ACTIVE. When several frames share the PID: keep the ACTIVE frames (or all,
// if none is ACTIVE); then narrow by exact name; then require one unique best
// size match against the Sway window_rect (within frameTolerance px each way).
// A tie or no size match is ErrAmbiguous: never guess a window.
func Select(apps []App, pid uint32, title string, winW, winH int32) (App, Frame, error) {
	type match struct {
		app   App
		frame Frame
	}
	var matches []match
	for _, a := range apps {
		if a.PID != pid {
			continue
		}
		for _, f := range a.Frames {
			matches = append(matches, match{a, f})
		}
	}
	if len(matches) == 0 {
		return App{}, Frame{}, ErrNotOnBus
	}
	if len(matches) == 1 {
		return matches[0].app, matches[0].frame, nil
	}
	cands := matches
	var active []match
	for _, m := range matches {
		if m.frame.Active {
			active = append(active, m)
		}
	}
	if len(active) > 0 {
		cands = active
	}
	if len(cands) == 1 {
		return cands[0].app, cands[0].frame, nil
	}
	if title != "" {
		var named []match
		for _, m := range cands {
			if m.frame.Name == title {
				named = append(named, m)
			}
		}
		if len(named) == 1 {
			return named[0].app, named[0].frame, nil
		}
		if len(named) > 1 {
			cands = named
		}
	}
	best, ties := -1, 0
	bestScore := int64(1 << 62)
	for i, m := range cands {
		dw := absInt32(m.frame.Ext.W - winW)
		dh := absInt32(m.frame.Ext.H - winH)
		if dw > frameTolerance || dh > frameTolerance {
			continue
		}
		score := int64(dw) + int64(dh)
		switch {
		case score < bestScore:
			bestScore, best, ties = score, i, 1
		case score == bestScore:
			ties++
		}
	}
	if best >= 0 && ties == 1 {
		return cands[best].app, cands[best].frame, nil
	}
	return App{}, Frame{}, ErrAmbiguous
}

func absInt32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// sizeTolerance is the per-axis pixel slack allowed when matching an AT-SPI
// frame to the output's logical size on labwc. A maximized frame fills its
// output, so the match must be within 2 px each way.
const sizeTolerance = 2

// SelectNoPID picks the frame of the focused labwc window without a PID.
// labwc foreign-toplevel gives no position and no PID, so the match uses the
// toplevel title and the output logical size. A candidate is a frame whose
// name equals title and whose extents W and H are each within sizeTolerance
// px of outW and outH.
//
// Chromium on Wayland in labwc does not set the ACTIVE state on its frame, so
// ACTIVE is not required. As in Select, when one or more candidates are
// ACTIVE, only the ACTIVE ones stay. Exactly one candidate wins. No candidate
// is an error that names the two causes (not maximized, or not on the
// accessibility bus); it wraps ErrNotOnBus when no app reports any frame.
// More than one candidate is ErrAmbiguous: never guess a window.
func SelectNoPID(apps []App, title string, outW, outH int32) (App, Frame, error) {
	type match struct {
		app   App
		frame Frame
	}
	var cands []match
	anyFrame := false
	for _, a := range apps {
		for _, f := range a.Frames {
			anyFrame = true
			if f.Name != title {
				continue
			}
			if absInt32(f.Ext.W-outW) > sizeTolerance || absInt32(f.Ext.H-outH) > sizeTolerance {
				continue
			}
			cands = append(cands, match{a, f})
		}
	}
	if len(cands) == 0 {
		if !anyFrame {
			return App{}, Frame{}, fmt.Errorf("%w; maximize the window", ErrNotOnBus)
		}
		return App{}, Frame{}, errors.New("no frame matches the maximized window: maximize the window and start its app on the accessibility bus")
	}
	// Prefer the ACTIVE frame when the compositor set the state.
	var act []match
	for _, m := range cands {
		if m.frame.Active {
			act = append(act, m)
		}
	}
	if len(act) > 0 {
		cands = act
	}
	if len(cands) > 1 {
		return App{}, Frame{}, ErrAmbiguous
	}
	return cands[0].app, cands[0].frame, nil
}
