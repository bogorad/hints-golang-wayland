package atspi

import (
	"context"
	"fmt"

	"github.com/godbus/dbus/v5"
)

func (c *Conn) getProp(ctx context.Context, r Ref, iface, prop string) (dbus.Variant, error) {
	call, err := c.call(ctx, r.Name, r.Path, "org.freedesktop.DBus.Properties", "Get", iface, prop)
	if err != nil {
		return dbus.Variant{}, err
	}
	var v dbus.Variant
	if err := call.Store(&v); err != nil {
		return dbus.Variant{}, err
	}
	return v, nil
}

// ToolkitName reads org.a11y.atspi.Application.ToolkitName.
func (c *Conn) ToolkitName(ctx context.Context, r Ref) (string, error) {
	v, err := c.getProp(ctx, r, IfaceApp, "ToolkitName")
	if err != nil {
		return "", err
	}
	s, ok := v.Value().(string)
	if !ok {
		return "", fmt.Errorf("ToolkitName: unexpected type %T", v.Value())
	}
	return s, nil
}

// ToolkitVersion reads org.a11y.atspi.Application.ToolkitVersion.
func (c *Conn) ToolkitVersion(ctx context.Context, r Ref) (string, error) {
	v, err := c.getProp(ctx, r, IfaceApp, "ToolkitVersion")
	if err != nil {
		return "", err
	}
	s, ok := v.Value().(string)
	if !ok {
		return "", fmt.Errorf("ToolkitVersion: unexpected type %T", v.Value())
	}
	return s, nil
}
