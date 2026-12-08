// Package atspi is a small, hand-rolled AT-SPI over D-Bus client. It speaks
// only to the accessibility bus obtained via org.a11y.Bus, uses
// github.com/godbus/dbus/v5, and never uses cgo or libatspi.
package atspi

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
)

// PerCallTimeout is the per D-Bus call timeout.
const PerCallTimeout = 250 * time.Millisecond

// Ref is an accessible object reference: a bus name and an object path.
type Ref struct {
	Name string
	Path dbus.ObjectPath
}

// Key returns a stable string form used in maps and sets.
func (r Ref) Key() string { return r.Name + " " + string(r.Path) }

// IsNull reports whether the reference is the AT-SPI null reference.
func (r Ref) IsNull() bool {
	return r.Name == "" || r.Path == "" || r.Path == dbus.ObjectPath(PathNull)
}

// Conn wraps an accessibility-bus connection with a per-call timeout.
type Conn struct {
	c       *dbus.Conn
	perCall time.Duration
}

// BusAddress resolves the accessibility bus address. AT_SPI_BUS_ADDRESS
// overrides discovery on the session bus.
func BusAddress(ctx context.Context) (string, error) {
	if a := os.Getenv("AT_SPI_BUS_ADDRESS"); a != "" {
		return a, nil
	}
	sess, err := dbus.ConnectSessionBus()
	if err != nil {
		return "", fmt.Errorf("session bus: %w", err)
	}
	defer sess.Close()
	ctx, cancel := context.WithTimeout(ctx, PerCallTimeout)
	defer cancel()
	call := sess.Object("org.a11y.Bus", PathBus).CallWithContext(ctx, IfaceBus+".GetAddress", 0)
	if call.Err != nil {
		return "", fmt.Errorf("org.a11y.Bus.GetAddress: %w", call.Err)
	}
	var addr string
	if err := call.Store(&addr); err != nil {
		return "", fmt.Errorf("decode GetAddress: %w", err)
	}
	if addr == "" {
		return "", fmt.Errorf("org.a11y.Bus.GetAddress returned empty address")
	}
	return addr, nil
}

// Dial connects to the accessibility bus at addr.
func Dial(addr string, perCall time.Duration) (*Conn, error) {
	if perCall <= 0 {
		perCall = PerCallTimeout
	}
	c, err := dbus.Dial(addr)
	if err != nil {
		return nil, fmt.Errorf("dial a11y bus: %w", err)
	}
	if err := c.Auth(nil); err != nil {
		c.Close()
		return nil, fmt.Errorf("auth a11y bus: %w", err)
	}
	if err := c.Hello(); err != nil {
		c.Close()
		return nil, fmt.Errorf("hello a11y bus: %w", err)
	}
	return &Conn{c: c, perCall: perCall}, nil
}

// Close closes the underlying connection.
func (c *Conn) Close() error { return c.c.Close() }

func (c *Conn) call(ctx context.Context, dest string, path dbus.ObjectPath, iface, method string, args ...any) (*dbus.Call, error) {
	ctx, cancel := context.WithTimeout(ctx, c.perCall)
	defer cancel()
	call := c.c.Object(dest, path).CallWithContext(ctx, iface+"."+method, 0, args...)
	if call.Err != nil {
		return call, call.Err
	}
	return call, nil
}

// PID returns the process id that owns the given bus name.
func (c *Conn) PID(ctx context.Context, name string) (uint32, error) {
	call, err := c.call(ctx, NameDBus, "/org/freedesktop/DBus", IfaceDBus, "GetConnectionUnixProcessID", name)
	if err != nil {
		return 0, err
	}
	var pid uint32
	if err := call.Store(&pid); err != nil {
		return 0, err
	}
	return pid, nil
}

// ListNames returns every name on the accessibility bus (unique ":1.N" names
// and well-known names). It asks the bus daemon, not the AT-SPI registry.
func (c *Conn) ListNames(ctx context.Context) ([]string, error) {
	call, err := c.call(ctx, NameDBus, "/org/freedesktop/DBus", IfaceDBus, "ListNames")
	if err != nil {
		return nil, err
	}
	var names []string
	if err := call.Store(&names); err != nil {
		return nil, err
	}
	return names, nil
}
