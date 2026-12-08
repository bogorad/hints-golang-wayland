package atspi

import "testing"

func TestSelectBySize(t *testing.T) {
	apps := []App{{PID: 42, Frames: []Frame{
		{Ref: Ref{Name: "app", Path: "/1"}, Ext: Extents{W: 800, H: 600}},
		{Ref: Ref{Name: "app", Path: "/2"}, Ext: Extents{W: 1000, H: 700}},
	}}}
	_, frame, err := Select(apps, 42, "", 1010, 695)
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if frame.Ref.Path != "/2" {
		t.Fatalf("picked %q, want /2", frame.Ref.Path)
	}
}

func TestSelectNotOnBus(t *testing.T) {
	apps := []App{{PID: 7, Frames: []Frame{{Ref: Ref{Name: "app", Path: "/1"}}}}}
	_, _, err := Select(apps, 42, "", 800, 600)
	if err != ErrNotOnBus {
		t.Fatalf("err = %v, want ErrNotOnBus", err)
	}
}

func TestSelectSingleFrame(t *testing.T) {
	apps := []App{{PID: 42, Frames: []Frame{{Ref: Ref{Name: "app", Path: "/1"}, Ext: Extents{W: 10, H: 10}}}}}
	_, frame, err := Select(apps, 42, "", 9999, 9999)
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if frame.Ref.Path != "/1" {
		t.Fatalf("picked %q", frame.Ref.Path)
	}
}

func TestSelectActiveFallback(t *testing.T) {
	apps := []App{{PID: 42, Frames: []Frame{
		{Ref: Ref{Name: "app", Path: "/1"}, Ext: Extents{W: 10, H: 10}},
		{Ref: Ref{Name: "app", Path: "/2"}, Ext: Extents{W: 10, H: 10}, Active: true},
	}}}
	// Neither frame fits the window size, so the single ACTIVE frame wins.
	_, frame, err := Select(apps, 42, "", 500, 500)
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if frame.Ref.Path != "/2" {
		t.Fatalf("picked %q, want /2", frame.Ref.Path)
	}
}

func TestSelectAmbiguous(t *testing.T) {
	apps := []App{{PID: 42, Frames: []Frame{
		{Ref: Ref{Name: "app", Path: "/1"}, Ext: Extents{W: 10, H: 10}},
		{Ref: Ref{Name: "app", Path: "/2"}, Ext: Extents{W: 10, H: 10}},
	}}}
	_, _, err := Select(apps, 42, "", 500, 500)
	if err != ErrAmbiguous {
		t.Fatalf("err = %v, want ErrAmbiguous", err)
	}
}

// Two frames share title and size; the ACTIVE one must win (review finding 1).
func TestSelectActiveBeatsSameTitleAndSize(t *testing.T) {
	apps := []App{{PID: 42, Frames: []Frame{
		{Ref: Ref{Name: "app", Path: "/w1"}, Name: "Home", Ext: Extents{W: 800, H: 600}},
		{Ref: Ref{Name: "app", Path: "/w2"}, Name: "Home", Ext: Extents{W: 800, H: 600}, Active: true},
	}}}
	for _, title := range []string{"Home", ""} {
		_, frame, err := Select(apps, 42, title, 800, 600)
		if err != nil {
			t.Fatalf("title %q: %v", title, err)
		}
		if frame.Ref.Path != "/w2" {
			t.Fatalf("title %q: picked %q, want the ACTIVE /w2", title, frame.Ref.Path)
		}
	}
}

// Two equal candidates and no ACTIVE frame: refuse, never guess.
func TestSelectTieIsAmbiguous(t *testing.T) {
	apps := []App{{PID: 42, Frames: []Frame{
		{Ref: Ref{Name: "app", Path: "/w1"}, Name: "Home", Ext: Extents{W: 800, H: 600}},
		{Ref: Ref{Name: "app", Path: "/w2"}, Name: "Home", Ext: Extents{W: 800, H: 600}},
	}}}
	if _, _, err := Select(apps, 42, "Home", 800, 600); err != ErrAmbiguous {
		t.Fatalf("err = %v, want ErrAmbiguous", err)
	}
}
