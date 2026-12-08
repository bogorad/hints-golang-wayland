package hints

import "strings"

// MajorVersion returns the leading integer component of a dotted version.
func MajorVersion(v string) string {
	if i := strings.IndexByte(v, '.'); i >= 0 {
		return v[:i]
	}
	return v
}

// marginTotal is the measured frame size margin (frame WINDOW size minus Sway
// content size) per toolkit major version and Sway border mode, from spike B.
var marginTotal = map[string]map[string]int32{
	"3": {"normal": 40, "csd": 52},
	"4": {"normal": 0, "csd": 0},
}

// FrameOffset returns the amount to subtract from an element's WINDOW origin to
// reach the Sway content origin. A GTK3 toplevel WINDOW includes its CSD
// shadow on every side, so its origin sits half the frame margin above and
// left of the content. Other toolkits need no offset.
func FrameOffset(toolkitMajor, border string) int32 {
	byBorder, ok := marginTotal[toolkitMajor]
	if !ok {
		return 0
	}
	total, ok := byBorder[border]
	if !ok {
		total = byBorder["normal"]
	}
	return total / 2
}
