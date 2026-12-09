package toplevel

import "testing"

func TestCountTitle(t *testing.T) {
	tops := []*topInfo{
		{title: "Room"},
		{title: "Other"},
		{title: "Room", closed: true},
		{title: "Room"},
	}
	tests := []struct {
		title string
		want  int
	}{
		{"Room", 2},
		{"Other", 1},
		{"", 0},
		{"Missing", 0},
	}
	for _, tt := range tests {
		if got := countTitle(tops, tt.title); got != tt.want {
			t.Fatalf("countTitle(%q) = %d, want %d", tt.title, got, tt.want)
		}
	}
}
