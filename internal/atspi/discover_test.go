package atspi

import (
	"errors"
	"testing"

	"github.com/godbus/dbus/v5"
)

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

// A unique name match must still pass the size check. A small "Doc" frame must
// not win over a right-size "Other" frame.
func TestSelectNameNeedsSize(t *testing.T) {
	apps := []App{{PID: 42, Frames: []Frame{
		{Ref: Ref{Name: "app", Path: dbus.ObjectPath("/doc")}, Name: "Doc", Ext: Extents{W: 400, H: 300}},
		{Ref: Ref{Name: "app", Path: dbus.ObjectPath("/other")}, Name: "Other", Ext: Extents{W: 1200, H: 800}},
	}}}
	_, frame, err := Select(apps, 42, "Doc", 1200, 800)
	if err != ErrAmbiguous {
		t.Fatalf("err = %v (frame %q), want ErrAmbiguous", err, frame.Ref.Path)
	}
}

func TestSelectNoPID(t *testing.T) {
	const (
		title = "Terminal"
		outW  = int32(1920)
		outH  = int32(1080)
	)
	active := func(name string, w, h int32) Frame {
		return Frame{Ref: Ref{Name: "app", Path: dbus.ObjectPath("/" + name)}, Name: name, Ext: Extents{W: w, H: h}, Active: true}
	}
	inactive := func(path string, w, h int32) Frame {
		return Frame{Ref: Ref{Name: "app", Path: dbus.ObjectPath(path)}, Name: title, Ext: Extents{W: w, H: h}}
	}
	tests := []struct {
		name    string
		apps    []App
		wantErr error
		someErr bool
		notBus  bool
		want    string // frame path on success
	}{
		{
			name: "one match",
			apps: []App{{Frames: []Frame{
				{Ref: Ref{Name: "app", Path: "/other"}, Name: "Other", Ext: Extents{W: outW, H: outH}, Active: true},
				active(title, outW, outH),
			}}},
			want: "/Terminal",
		},
		{
			name:    "size not maximized",
			apps:    []App{{Frames: []Frame{active(title, 800, 600)}}},
			someErr: true,
		},
		{
			name:    "title mismatch",
			apps:    []App{{Frames: []Frame{active("Other", outW, outH)}}},
			someErr: true,
		},
		{
			name: "two active matches",
			apps: []App{{Frames: []Frame{
				active(title, outW, outH),
				active(title, outW, outH),
			}}},
			wantErr: ErrAmbiguous,
		},
		{
			name: "not active one match",
			apps: []App{{Frames: []Frame{inactive("/only", outW, outH)}}},
			want: "/only",
		},
		{
			name: "not active two matches",
			apps: []App{{Frames: []Frame{
				inactive("/a", outW, outH),
				inactive("/b", outW, outH),
			}}},
			wantErr: ErrAmbiguous,
		},
		{
			name: "active beats not active",
			apps: []App{{Frames: []Frame{
				inactive("/inactive", outW, outH),
				active(title, outW, outH),
			}}},
			want: "/Terminal",
		},
		{
			name: "one right size one wrong size none active",
			apps: []App{{Frames: []Frame{
				inactive("/exact", outW, outH),
				inactive("/wrong", 800, 600),
			}}},
			wantErr: ErrAmbiguous,
		},
		{
			name: "wrong size plus right size same name refuses",
			apps: []App{{Frames: []Frame{
				inactive("/wrong", 100, 100),
				inactive("/exact", outW, outH),
			}}},
			wantErr: ErrAmbiguous,
		},
		{
			name:   "no apps",
			apps:   nil,
			notBus: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, frame, err := SelectNoPID(tt.apps, title, outW, outH)
			if tt.wantErr != nil || tt.someErr || tt.notBus {
				if err == nil {
					t.Fatalf("got frame %q, want error", frame.Ref.Path)
				}
				if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				if tt.notBus && !errors.Is(err, ErrNotOnBus) {
					t.Fatalf("err = %v, want wrap of ErrNotOnBus", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("SelectNoPID: %v", err)
			}
			if string(frame.Ref.Path) != tt.want {
				t.Fatalf("picked %q, want %q", frame.Ref.Path, tt.want)
			}
		})
	}
}
