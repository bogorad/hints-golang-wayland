package atspi

import (
	"context"
	"strings"
	"time"
)

// WakeChromium nudges Chromium and Electron apps into populating their
// accessibility tree. It calls GetAttributes on the frame to wake the
// backend, then polls for children for up to one second. It is best-effort:
// errors are ignored and the walk proceeds regardless.
func WakeChromium(ctx context.Context, conn *Conn, frame Ref, toolkit string) {
	switch strings.ToLower(strings.TrimSpace(toolkit)) {
	case "chromium", "electron":
	default:
		return
	}
	_, _ = conn.GetAttributes(ctx, frame)
	deadline := time.Now().Add(time.Second)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		if documentHasChildren(ctx, conn, frame) {
			return
		}
		if time.Now().After(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// documentHasChildren reports whether the frame's document (its direct child,
// or a grandchild) already exposes children.
func documentHasChildren(ctx context.Context, conn *Conn, frame Ref) bool {
	kids, err := conn.Children(ctx, frame)
	if err != nil {
		return false
	}
	for _, k := range kids {
		gk, err := conn.Children(ctx, k)
		if err == nil && len(gk) > 0 {
			return true
		}
	}
	return false
}
