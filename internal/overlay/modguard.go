package overlay

// xkb modifier indexes as used by the wl_keyboard modifiers bitmask:
// Shift, Lock, Control, Mod1, Mod2, Mod3, Mod4, Mod5.
const (
	xkbControl = 2
	xkbMod1    = 3
	xkbMod4    = 6

	// commandModMask holds the bits for Control, Mod1 (Alt) and Mod4
	// (Super/Logo). Shift, Lock (Caps) and Mod2 (NumLock) are not command
	// modifiers. The overlay has the xkb keymap text but not an xkb state, so
	// it uses these standard indexes.
	commandModMask = uint32(1)<<xkbControl | uint32(1)<<xkbMod1 | uint32(1)<<xkbMod4
)

// modGuard decides when a keyboard event must cancel the overlay because a
// command modifier (Ctrl, Alt, Super) is new or held. It is pure (no I/O), so
// it is easy to test.
type modGuard struct {
	mask     uint32
	entered  bool
	started  bool
	baseline uint32
	cur      uint32
}

func newModGuard() modGuard { return modGuard{mask: commandModMask} }

// enter resets the guard for a new keyboard focus. The next modifiers update
// sets the baseline.
func (g *modGuard) enter() {
	g.entered = true
	g.started = false
	g.baseline = 0
	g.cur = 0
}

// leave clears the guard when keyboard focus ends.
func (g *modGuard) leave() {
	g.entered = false
	g.started = false
	g.baseline = 0
	g.cur = 0
}

// modifiers records a modifiers update and returns true when a command
// modifier is pressed that is not in the baseline. Latched counts as pressed.
// The first update after enter sets the baseline and never cancels, because the
// person may still hold a modifier from the key that started the tool.
func (g *modGuard) modifiers(depressed, latched uint32) bool {
	command := (depressed | latched) & g.mask
	g.cur = command
	if !g.entered {
		return false
	}
	if !g.started {
		g.baseline = command
		g.started = true
		return false
	}
	// A released baseline modifier leaves the baseline.
	g.baseline &= command
	return command&^g.baseline != 0
}

// keyPress returns true when a command modifier is currently held. Such a key
// must cancel and must never be a label key.
func (g *modGuard) keyPress() bool {
	return g.cur != 0
}
