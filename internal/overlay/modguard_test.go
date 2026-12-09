package overlay

import "testing"

// Modifier bits from the standard xkb indexes.
const (
	bitShift = uint32(1) << 0
	bitLock  = uint32(1) << 1
	bitCtrl  = uint32(1) << xkbControl
	bitAlt   = uint32(1) << xkbMod1
	bitMod2  = uint32(1) << 4
	bitSuper = uint32(1) << xkbMod4
)

type guardStep struct {
	mods       bool // true: modifiers update; false: key press
	depressed  uint32
	latched    uint32
	wantCancel bool
}

func TestModGuard(t *testing.T) {
	tests := []struct {
		name  string
		steps []guardStep
	}{
		{
			name: "super held at start then released then label",
			steps: []guardStep{
				{mods: true, depressed: bitSuper},
				{mods: true, depressed: 0},
				{mods: false, wantCancel: false},
			},
		},
		{
			name: "super held at start then alt pressed",
			steps: []guardStep{
				{mods: true, depressed: bitSuper},
				{mods: true, depressed: bitSuper | bitAlt, wantCancel: true},
			},
		},
		{
			name: "alt pressed after start",
			steps: []guardStep{
				{mods: true, depressed: 0},
				{mods: true, depressed: bitAlt, wantCancel: true},
			},
		},
		{
			name: "super released then pressed again",
			steps: []guardStep{
				{mods: true, depressed: bitSuper},
				{mods: true, depressed: 0},
				{mods: true, depressed: bitSuper, wantCancel: true},
			},
		},
		{
			name: "label key while super still held from start",
			steps: []guardStep{
				{mods: true, depressed: bitSuper},
				{mods: false, wantCancel: true},
			},
		},
		{
			name: "shift and caps lock do not cancel",
			steps: []guardStep{
				{mods: true, depressed: bitShift | bitLock | bitMod2},
				{mods: false, wantCancel: false},
			},
		},
		{
			name: "ctrl pressed after start",
			steps: []guardStep{
				{mods: true, depressed: 0},
				{mods: true, depressed: bitCtrl, wantCancel: true},
			},
		},
		{
			name: "latched alt cancels",
			steps: []guardStep{
				{mods: true, depressed: 0},
				{mods: true, latched: bitAlt, wantCancel: true},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newModGuard()
			g.enter()
			for i, st := range tt.steps {
				var got bool
				if st.mods {
					got = g.modifiers(st.depressed, st.latched)
				} else {
					got = g.keyPress()
				}
				if got != st.wantCancel {
					t.Fatalf("step %d: cancel = %v, want %v", i, got, st.wantCancel)
				}
			}
		})
	}
}
