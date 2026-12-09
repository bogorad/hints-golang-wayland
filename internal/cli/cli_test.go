package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/bogorad/hints-golang-wayland/internal/config"
)

func execute(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	root := newRootCmd()
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), errb.String(), err
}

func TestHelpToStdout(t *testing.T) {
	out, errb, err := execute(t, "--help")
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	if errb != "" {
		t.Fatalf("--help wrote to stderr: %q", errb)
	}
	if !strings.Contains(out, "--alphabet") || !strings.Contains(out, "JSON: alphabet") {
		t.Fatalf("help missing options:\n%s", out)
	}
}

func TestShortHelpToStdout(t *testing.T) {
	out, errb, err := execute(t, "-h")
	if err != nil || errb != "" {
		t.Fatalf("-h: err=%v stderr=%q", err, errb)
	}
	if !strings.Contains(out, "Usage") {
		t.Fatalf("-h missing usage:\n%s", out)
	}
}

func TestBadFlagToStderr(t *testing.T) {
	_, errb, err := execute(t, "--definitely-not-a-flag")
	if err == nil {
		t.Fatal("bad flag: expected error")
	}
	if !strings.Contains(errb, "unknown flag") {
		t.Fatalf("bad flag stderr = %q", errb)
	}
}

func TestCheckConfigAndFlagOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"alphabet":"abc"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	out, _, err := execute(t, "--config", path, "check-config")
	if err != nil {
		t.Fatalf("check-config: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if m["alphabet"] != "abc" {
		t.Fatalf("alphabet from file = %v, want abc", m["alphabet"])
	}
	if _, err := config.Parse([]byte(out)); err != nil {
		t.Fatalf("check-config output is not a valid config: %v", err)
	}

	out, _, err = execute(t, "--config", path, "--alphabet", "jkl", "check-config")
	if err != nil {
		t.Fatalf("check-config override: %v", err)
	}
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	if m["alphabet"] != "jkl" {
		t.Fatalf("flag did not override config: %v", m["alphabet"])
	}
}

func TestCompletionMentionsFlags(t *testing.T) {
	out, _, err := execute(t, "completion", "bash")
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	for _, want := range []string{"--alphabet", "--font-size", "--color-text", "_carapace"} {
		if !strings.Contains(out, want) {
			t.Fatalf("completion output missing %q", want)
		}
	}
}

func TestEveryOptionHasFlag(t *testing.T) {
	root := newRootCmd()
	for _, o := range config.Options {
		f := root.PersistentFlags().Lookup(o.Flag)
		if f == nil {
			t.Fatalf("option %q has no --%s flag", o.JSONKey, o.Flag)
		}
		if !strings.Contains(f.Usage, "JSON: "+o.JSONKey) {
			t.Fatalf("flag --%s help lacks JSON key %q", o.Flag, o.JSONKey)
		}
	}
	// Every registered persistent flag except --config must map to a JSON key.
	root.PersistentFlags().VisitAll(func(f *pflag.Flag) {
		if f.Name == "config" {
			return
		}
		if f.Name == config.AppRuleFlag {
			if !strings.Contains(f.Usage, "JSON: apps") {
				t.Fatalf("flag --%s help lacks JSON key apps", f.Name)
			}
			return
		}
		if _, ok := config.OptionByFlag(f.Name); !ok {
			t.Fatalf("flag --%s has no JSON key in the option table", f.Name)
		}
	})
}

// TestAppRuleMatchesFile proves the --app-rule flag and the file "apps" key
// give the same effective config, and that the flag overrides per field.
func TestAppRuleMatchesFile(t *testing.T) {
	dir := t.TempDir()
	rule := `{"hide_roles":["list item","text"],"offset":{"x":1,"y":-2},"min_size":5,"wake_chromium":true}`
	withApp := filepath.Join(dir, "with-app.json")
	if err := os.WriteFile(withApp, []byte(`{"apps":{"demo":`+rule+`}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	fromFile, _, err := execute(t, "--config", withApp, "check-config")
	if err != nil {
		t.Fatalf("file: %v", err)
	}
	fromFlag, _, err := execute(t, "--config", empty, "--app-rule", "demo="+rule, "check-config")
	if err != nil {
		t.Fatalf("flag: %v", err)
	}
	if fromFile != fromFlag {
		t.Fatalf("file and flag differ:\nfile: %s\nflag: %s", fromFile, fromFlag)
	}

	out, _, err := execute(t, "--config", withApp, "--app-rule", `demo={"min_size":9}`, "check-config")
	if err != nil {
		t.Fatalf("override: %v", err)
	}
	var m struct {
		Apps map[string]struct {
			HideRoles []string `json:"hide_roles"`
			MinSize   int      `json:"min_size"`
		} `json:"apps"`
	}
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	if m.Apps["demo"].MinSize != 9 || len(m.Apps["demo"].HideRoles) != 2 {
		t.Fatalf("per-field override failed: %+v", m.Apps["demo"])
	}

	if _, _, err := execute(t, "--app-rule", `demo={"bogus":1}`, "check-config"); err == nil {
		t.Fatal("unknown app field via flag: expected error")
	}
	if _, _, err := execute(t, "--app-rule", `missing-equals`, "check-config"); err == nil {
		t.Fatal("malformed --app-rule: expected error")
	}
}

// A --config path the user names must exist; only the default may be absent.
func TestMissingExplicitConfigFails(t *testing.T) {
	if _, _, err := execute(t, "--config", filepath.Join(t.TempDir(), "nope.json"), "check-config"); err == nil {
		t.Fatal("missing --config file: expected error")
	}
}

func TestChooseMode(t *testing.T) {
	tests := []struct {
		name     string
		swaySock string
		labwcPID string
		desktop  string
		want     runMode
		wantErr  bool
	}{
		{name: "sway socket", swaySock: "/run/user/1000/sway-ipc.sock", want: modeSway},
		{name: "sway wins over labwc", swaySock: "/x", labwcPID: "1234", desktop: "labwc", want: modeSway},
		{name: "labwc pid", labwcPID: "1234", want: modeLabwc},
		{name: "labwc desktop", desktop: "labwc", want: modeLabwc},
		{name: "labwc in list", desktop: "ubuntu:Labwc:GNOME", want: modeLabwc},
		{name: "unknown", want: modeUnknown, wantErr: true},
		{name: "sway desktop only", desktop: "sway", want: modeUnknown, wantErr: true},
	}
	for _, tt := range tests {
		got, err := chooseMode(tt.swaySock, tt.labwcPID, tt.desktop)
		if tt.wantErr {
			if err == nil {
				t.Fatalf("%s: want error, got mode %v", tt.name, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tt.name, err)
		}
		if got != tt.want {
			t.Fatalf("%s: mode = %v, want %v", tt.name, got, tt.want)
		}
	}
}
