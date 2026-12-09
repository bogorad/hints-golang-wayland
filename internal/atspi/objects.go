package atspi

import (
	"context"
	"fmt"
)

// HasState reports whether the state bitset holds the given state value.
func HasState(states []uint32, bit uint32) bool {
	i := bit / 32
	return i < uint32(len(states)) && states[i]&(1<<(bit%32)) != 0
}

// Children reads the direct children of r.
func (c *Conn) Children(ctx context.Context, r Ref) ([]Ref, error) {
	call, err := c.call(ctx, r.Name, r.Path, IfaceAccessible, "GetChildren")
	if err != nil {
		return nil, err
	}
	var out []Ref
	if err := call.Store(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// Role reads the numeric role of r.
func (c *Conn) Role(ctx context.Context, r Ref) (uint32, error) {
	call, err := c.call(ctx, r.Name, r.Path, IfaceAccessible, "GetRole")
	if err != nil {
		return 0, err
	}
	var out uint32
	if err := call.Store(&out); err != nil {
		return 0, err
	}
	return out, nil
}

// State reads the state bitset of r.
func (c *Conn) State(ctx context.Context, r Ref) ([]uint32, error) {
	call, err := c.call(ctx, r.Name, r.Path, IfaceAccessible, "GetState")
	if err != nil {
		return nil, err
	}
	var out []uint32
	if err := call.Store(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// Name reads the element name of r. The name is the D-Bus property "Name" of
// org.a11y.atspi.Accessible, not a method. Callers must never log this.
func (c *Conn) Name(ctx context.Context, r Ref) (string, error) {
	v, err := c.getProp(ctx, r, IfaceAccessible, "Name")
	if err != nil {
		return "", err
	}
	s, ok := v.Value().(string)
	if !ok {
		return "", fmt.Errorf("Name: unexpected type %T", v.Value())
	}
	return s, nil
}

// GetAttributes reads org.a11y.atspi.Accessible.GetAttributes for r.
func (c *Conn) GetAttributes(ctx context.Context, r Ref) (map[string]string, error) {
	call, err := c.call(ctx, r.Name, r.Path, IfaceAccessible, "GetAttributes")
	if err != nil {
		return nil, err
	}
	var out map[string]string
	if err := call.Store(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// Extents is a rectangle in the requested coordinate space.
type Extents struct {
	X, Y, W, H int32
}

// Empty reports a zero-area rectangle.
func (e Extents) Empty() bool { return e.W <= 0 || e.H <= 0 }

// GetExtents queries the extents of r in the given coordinate type.
func (c *Conn) GetExtents(ctx context.Context, r Ref, coord uint32) (Extents, error) {
	call, err := c.call(ctx, r.Name, r.Path, IfaceComponent, "GetExtents", coord)
	if err != nil {
		return Extents{}, err
	}
	var out struct {
		X int32
		Y int32
		W int32
		H int32
	}
	if err := call.Store(&out); err != nil {
		return Extents{}, err
	}
	return Extents{X: out.X, Y: out.Y, W: out.W, H: out.H}, nil
}
