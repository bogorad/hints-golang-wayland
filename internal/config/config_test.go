package config

import (
	"strings"
	"testing"
)

func TestLoadMissingFileIsDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if string(cfg.Alphabet) != DefaultAlphabet {
		t.Fatalf("alphabet = %q", string(cfg.Alphabet))
	}
	if !cfg.Uppercase || cfg.FontSize != DefaultFontSize {
		t.Fatalf("defaults: uppercase=%v font=%v", cfg.Uppercase, cfg.FontSize)
	}
	if cfg.Timeout.Seconds() != DefaultTimeoutSeconds {
		t.Fatalf("timeout = %v", cfg.Timeout)
	}
}

func TestParseFullFile(t *testing.T) {
	data := []byte(`{
		"alphabet": "jkl",
		"uppercase": false,
		"font_size": 20,
		"colors": {"text": "#112233", "background": "#44556677", "typed": "#aabbccdd"},
		"timeout_seconds": 60,
		"apps": {"md-preview": {"hide_roles": ["push button"], "show_roles": ["static"],
			"descend_roles": ["scroll pane"], "offset": {"x": 5, "y": -3},
			"min_size": 12, "wake_chromium": true}}
	}`)
	cfg, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(cfg.Alphabet) != "jkl" {
		t.Fatalf("alphabet = %q", string(cfg.Alphabet))
	}
	if cfg.Uppercase {
		t.Fatal("uppercase should be false")
	}
	if cfg.FontSize != 20 || cfg.Timeout.Seconds() != 60 {
		t.Fatalf("font=%v timeout=%v", cfg.FontSize, cfg.Timeout)
	}
	if cfg.Text != (Color{0x11, 0x22, 0x33, 0xff}) {
		t.Fatalf("text = %+v", cfg.Text)
	}
	if cfg.Background != (Color{0x44, 0x55, 0x66, 0x77}) {
		t.Fatalf("background = %+v", cfg.Background)
	}
	if cfg.Typed != (Color{0xaa, 0xbb, 0xcc, 0xdd}) {
		t.Fatalf("typed = %+v", cfg.Typed)
	}
	ar, ok := cfg.Apps["md-preview"]
	if !ok {
		t.Fatal("missing app rules")
	}
	if len(ar.HideRoles) != 1 || ar.HideRoles[0] != 43 {
		t.Fatalf("hide roles = %v", ar.HideRoles)
	}
	if len(ar.ShowRoles) != 1 || ar.ShowRoles[0] != 116 {
		t.Fatalf("show roles = %v", ar.ShowRoles)
	}
	if len(ar.DescendRoles) != 1 || ar.DescendRoles[0] != 49 {
		t.Fatalf("descend roles = %v", ar.DescendRoles)
	}
	if ar.Offset.X != 5 || ar.Offset.Y != -3 {
		t.Fatalf("offset = %+v", ar.Offset)
	}
	if ar.MinSize != 12 || !ar.WakeChromium {
		t.Fatalf("minsize=%d wake=%v", ar.MinSize, ar.WakeChromium)
	}
}

func TestParseUnknownKey(t *testing.T) {
	_, err := Parse([]byte(`{"bogus": 1}`))
	if err == nil || !strings.Contains(err.Error(), `unknown field "bogus"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseBadAlphabet(t *testing.T) {
	for _, a := range []string{`"a"`, `"abcA"`, `"abca"`, `"a1"`} {
		if _, err := Parse([]byte(`{"alphabet": ` + a + `}`)); err == nil {
			t.Fatalf("alphabet %s: expected error", a)
		}
	}
}

func TestParseUnknownRole(t *testing.T) {
	data := []byte(`{"apps": {"md-preview": {"hide_roles": ["push button", "foo"]}}}`)
	_, err := Parse(data)
	if err == nil {
		t.Fatal("expected error")
	}
	want := `apps["md-preview"].hide_roles[1]: unknown role "foo"`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want substring %q", err.Error(), want)
	}
}

func TestParseBadColor(t *testing.T) {
	if _, err := Parse([]byte(`{"colors": {"text": "#xyz"}}`)); err == nil {
		t.Fatal("expected color error")
	}
}

func TestParseRangeErrors(t *testing.T) {
	for _, j := range []string{
		`{"font_size": 4}`,
		`{"font_size": 99}`,
		`{"timeout_seconds": 1}`,
		`{"timeout_seconds": 500}`,
	} {
		if _, err := Parse([]byte(j)); err == nil {
			t.Fatalf("%s: expected error", j)
		}
	}
}
