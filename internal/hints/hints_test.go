package hints

import "testing"

func TestLabelsEqualLengthAndUnique(t *testing.T) {
	cases := []int{1, 2, 9, 10, 81, 82, 100}
	for _, n := range cases {
		labels, err := Labels(n, HomeRow)
		if err != nil {
			t.Fatalf("Labels(%d): %v", n, err)
		}
		if len(labels) != n {
			t.Fatalf("Labels(%d) returned %d", n, len(labels))
		}
		seen := make(map[string]bool, n)
		w := len(labels[0])
		for _, l := range labels {
			if len(l) != w {
				t.Fatalf("Labels(%d): uneven lengths %q vs %q", n, labels[0], l)
			}
			if seen[l] {
				t.Fatalf("Labels(%d): duplicate %q", n, l)
			}
			seen[l] = true
		}
	}
}

func TestLabelsFirstIsFirstAlphabet(t *testing.T) {
	labels, err := Labels(3, HomeRow)
	if err != nil {
		t.Fatal(err)
	}
	if labels[0] != "a" || labels[1] != "s" || labels[2] != "d" {
		t.Fatalf("got %v", labels)
	}
}

func TestFilterNarrow(t *testing.T) {
	labels := []string{"aa", "as", "sa", "ss"}
	f := NewFilter(labels)
	if got := f.Remaining(); len(got) != 4 {
		t.Fatalf("initial remaining = %v", got)
	}
	f.Push('a')
	if got := f.Remaining(); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("after a: %v", got)
	}
	f.Push('s')
	if idx, ok := f.Match(); !ok || idx != 1 {
		t.Fatalf("match = %d,%v", idx, ok)
	}
	f.Backspace()
	if f.Typed() != "a" {
		t.Fatalf("typed = %q", f.Typed())
	}
}

func TestFilterSingleLetterMatch(t *testing.T) {
	f := NewFilter([]string{"a", "s", "d"})
	f.Push('s')
	if idx, ok := f.Match(); !ok || idx != 1 {
		t.Fatalf("match = %d,%v", idx, ok)
	}
}

func TestCoordinateMath(t *testing.T) {
	// rect origin (100,200), window_rect offset (1,30).
	origin := ContentOrigin(100, 200, 1, 30)
	if origin != (Point{X: 101, Y: 230}) {
		t.Fatalf("origin = %v", origin)
	}
	// element at (10,20) size 40x20 -> centre (30,30) relative, no offset.
	got := Center(origin, Rect{X: 10, Y: 20, W: 40, H: 20}, 0)
	if got != (Point{X: 131, Y: 260}) {
		t.Fatalf("center = %v", got)
	}
	// CSD offset of 52 shifts the origin.
	got = Center(origin, Rect{X: 10, Y: 20, W: 40, H: 20}, 52)
	if got != (Point{X: 79, Y: 208}) {
		t.Fatalf("csd center = %v", got)
	}
}

func TestBoundingBoxAndAbsolute(t *testing.T) {
	box := BoundingBox([]Rect{{X: 0, Y: 0, W: 1920, H: 1080}, {X: 1920, Y: 0, W: 1280, H: 720}})
	if box != (Box{X: 0, Y: 0, W: 3200, H: 1080}) {
		t.Fatalf("box = %v", box)
	}
	x, y, xe, ye := Absolute(Point{X: 1920, Y: 0}, box)
	if x != 1920*120 || y != 0 || xe != 3200*120 || ye != 1080*120 {
		t.Fatalf("absolute = %d %d %d %d", x, y, xe, ye)
	}
}

func TestFrameOffset(t *testing.T) {
	if FrameOffset("3", "csd") != 26 {
		t.Fatalf("gtk3 csd offset = %d, want 26", FrameOffset("3", "csd"))
	}
	if FrameOffset("3", "normal") != 20 {
		t.Fatalf("gtk3 normal offset = %d, want 20", FrameOffset("3", "normal"))
	}
	if FrameOffset("4", "csd") != 0 {
		t.Fatal("gtk4 should not offset")
	}
}

func TestParseKeymap(t *testing.T) {
	km := []byte(`xkb_keymap {
	xkb_keycodes "test" {
		<AD01> = 24;
		<AC01> = 38;
	};
	xkb_symbols "test" {
		key <AD01> { type[Group1]= "ALPHABETIC", [ q, Q, Cyrillic_shorti, Cyrillic_SHORTI ] };
		key <AC01> { [ a, A ] };
	};
};
`)
	got, err := ParseKeymap(km)
	if err != nil {
		t.Fatal(err)
	}
	if got[16] != 'q' {
		t.Fatalf("keycode 16 = %q, want q", got[16])
	}
	// xkb AC01 = 38, so evdev = 30.
	if got[30] != 'a' {
		t.Fatalf("keycode 30 = %q, want a", got[30])
	}
}

func TestParseKeymapRejectsGarbage(t *testing.T) {
	if _, err := ParseKeymap([]byte("not a keymap")); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseKeymapHexKeysyms(t *testing.T) {
	// xkbcomp emits hex keysym values; this mirrors a real expanded keymap.
	km := []byte(`xkb_keymap {
	xkb_keycodes "test" {
		minimum = 8;
		<AD01> = 24;
		<AC01> = 38;
	};
	xkb_symbols "test" {
		key <AD01> {	[ 0x71, 0x51 ] };
		key <AC01> {	[ 0x61, 0x41 ] };
	};
};
`)
	got, err := ParseKeymap(km)
	if err != nil {
		t.Fatal(err)
	}
	if got[16] != 'q' || got[30] != 'a' {
		t.Fatalf("got %v", got)
	}
}

func TestParseKeymapMinimalOneKey(t *testing.T) {
	// wtype uploads a minimal keymap: keycode K1 = 10 maps to 'a'.
	km := []byte(`xkb_keymap {
	xkb_keycodes "(unnamed)" {
		minimum = 8;
		maximum = 255;
		<K1> = 10;
	};
	xkb_symbols "(unnamed)" {
		key <K1> {	[ 0x61 ] };
	};
};
`)
	got, err := ParseKeymap(km)
	if err != nil {
		t.Fatal(err)
	}
	if got[2] != 'a' {
		t.Fatalf("evdev 2 = %q, want a; map=%v", got[2], got)
	}
}
