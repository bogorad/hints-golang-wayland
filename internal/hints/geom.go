// Package hints holds the pure, testable parts of the tool: label
// generation, narrowing, keymap decoding, and coordinate math.
package hints

// Point is a position in global compositor logical space.
type Point struct {
	X, Y int32
}

// Rect is a logical rectangle.
type Rect struct {
	X, Y, W, H int32
}

// Box is the layout box of all active outputs in logical space.
type Box struct {
	X, Y, W, H int32
}

// VirtualPointerScale is the fixed-point scale of
// zwlr_virtual_pointer_v1.motion_absolute (1/120 of the layout box).
const VirtualPointerScale = 120

// ContentOrigin returns the global logical origin of a window's content box:
// the Sway node rect origin plus the window_rect offset within the node.
func ContentOrigin(rectX, rectY, winX, winY int32) Point {
	return Point{X: rectX + winX, Y: rectY + winY}
}

// Center returns the global logical centre of an element given its window
// extents. frameOffset shifts the element origin when a toolkit's reported
// window origin is inset from the Sway content origin (GTK3 CSD).
func Center(origin Point, ext Rect, frameOffset int32) Point {
	return Point{
		X: origin.X + ext.X - frameOffset + ext.W/2,
		Y: origin.Y + ext.Y - frameOffset + ext.H/2,
	}
}

// BoundingBox returns the bounding box of the given output rectangles. Empty
// or zero-sized rectangles are ignored.
func BoundingBox(rects []Rect) Box {
	first := true
	var minX, minY, maxX, maxY int32
	for _, r := range rects {
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		if first {
			minX, minY, maxX, maxY = r.X, r.Y, r.X+r.W, r.Y+r.H
			first = false
			continue
		}
		if r.X < minX {
			minX = r.X
		}
		if r.Y < minY {
			minY = r.Y
		}
		if r.X+r.W > maxX {
			maxX = r.X + r.W
		}
		if r.Y+r.H > maxY {
			maxY = r.Y + r.H
		}
	}
	if first {
		return Box{}
	}
	return Box{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
}

// Absolute maps a global logical point to the four motion_absolute arguments
// against the given layout box.
func Absolute(p Point, b Box) (x, y, xExtent, yExtent uint32) {
	return clampU32(int64(p.X-b.X) * VirtualPointerScale),
		clampU32(int64(p.Y-b.Y) * VirtualPointerScale),
		clampU32(int64(b.W) * VirtualPointerScale),
		clampU32(int64(b.H) * VirtualPointerScale)
}

const maxU32 = int64(1<<32 - 1)

func clampU32(v int64) uint32 {
	if v < 0 {
		return 0
	}
	if v > maxU32 {
		return uint32(maxU32)
	}
	return uint32(v)
}
