package atspi

import "testing"

func TestShouldDescend(t *testing.T) {
	showing := []uint32{1 << (StateShowing % 32)}
	sensitive := []uint32{1 << (StateSensitive % 32)}
	zero := []uint32{0, 0}
	const pushButton = 1

	cases := []struct {
		name   string
		states []uint32
		role   uint32
		want   bool
	}{
		{"showing descends", showing, RolePanel, true},
		{"all-zero state descends", zero, pushButton, true},
		{"filler descends", sensitive, RoleFiller, true},
		{"panel descends", sensitive, RolePanel, true},
		{"scroll pane descends", sensitive, RoleScrollPane, true},
		{"viewport descends", sensitive, RoleViewport, true},
		{"document frame descends", sensitive, RoleDocumentFrame, true},
		{"document web descends", sensitive, RoleDocumentWeb, true},
		{"normal non-showing prunes", sensitive, pushButton, false},
	}
	for _, c := range cases {
		if got := shouldDescend(c.states, c.role); got != c.want {
			t.Errorf("%s: shouldDescend(%v, %d) = %v, want %v", c.name, c.states, c.role, got, c.want)
		}
	}
}

func TestChildOffset(t *testing.T) {
	// One hop: a host at (20,67) in window coordinates.
	x, y := childOffset(0, 0, Extents{X: 20, Y: 67}, true)
	if x != 20 || y != 67 {
		t.Fatalf("one hop = (%d,%d), want (20,67)", x, y)
	}
	// Two hops: nested host origin (100,50) adds to the first.
	x, y = childOffset(x, y, Extents{X: 100, Y: 50}, true)
	if x != 120 || y != 117 {
		t.Fatalf("two hops = (%d,%d), want (120,117)", x, y)
	}
	// Same bus: offset unchanged.
	x, y = childOffset(120, 117, Extents{X: 999, Y: 999}, false)
	if x != 120 || y != 117 {
		t.Fatalf("same bus = (%d,%d), want (120,117)", x, y)
	}
}

func TestAllZeroStates(t *testing.T) {
	if !allZeroStates(nil) || !allZeroStates([]uint32{0, 0}) {
		t.Fatal("expected all-zero")
	}
	if allZeroStates([]uint32{0, 1}) {
		t.Fatal("expected non-zero")
	}
}

func TestKeepRules(t *testing.T) {
	showing := []uint32{1 << (StateShowing % 32)}
	sensitive := []uint32{1 << (StateSensitive % 32)}
	both := []uint32{(1 << (StateShowing % 32)) | (1 << (StateSensitive % 32))}
	const pushButton = 43

	rules := Rules{
		HideRoles: map[uint32]bool{61: true},
		ShowRoles: map[uint32]bool{RoleStatic: true},
	}
	if !keep(true, both, pushButton, rules) {
		t.Fatal("showing+sensitive push button should be kept")
	}
	if keep(true, both, 61, rules) {
		t.Fatal("hidden role must be dropped")
	}
	if !keep(true, showing, RoleStatic, rules) {
		t.Fatal("show_roles should keep an otherwise-dropped role")
	}
	if keep(false, sensitive, pushButton, rules) {
		t.Fatal("non-showing must not survive")
	}
}

func TestFilterMinSize(t *testing.T) {
	in := []Element{
		{Ext: Extents{W: 20, H: 20}},
		{Ext: Extents{W: 5, H: 20}},
		{Ext: Extents{W: 20, H: 3}},
	}
	out := filterMinSize(in, 10)
	if len(out) != 1 {
		t.Fatalf("kept %d, want 1", len(out))
	}
	if got := filterMinSize(in, 0); len(got) != 3 {
		t.Fatalf("min 0 kept %d, want 3", len(got))
	}
}

func TestNeedsAction(t *testing.T) {
	none := Rules{}
	if !needsAction(61, none) || !needsAction(32, none) || !needsAction(56, none) {
		t.Fatal("text, list item, table cell must need an action")
	}
	if needsAction(88, none) || needsAction(43, none) {
		t.Fatal("link and push button must not need an action")
	}
	show := Rules{ShowRoles: map[uint32]bool{32: true}}
	if needsAction(32, show) {
		t.Fatal("show_roles must bypass the action check")
	}
}
