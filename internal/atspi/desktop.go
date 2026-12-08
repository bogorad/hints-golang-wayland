package atspi

import (
	"context"

	"github.com/godbus/dbus/v5"
)

// DesktopApps reads the desktop root children: one reference per application.
func (c *Conn) DesktopApps(ctx context.Context) ([]Ref, error) {
	return c.Children(ctx, Ref{Name: NameRegistry, Path: dbus.ObjectPath(PathDesktopRoot)})
}
