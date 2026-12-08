package config

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// expectedFlag encodes the JSON-key to flag-name rule: colors.X -> color-X,
// otherwise underscores become dashes.
func expectedFlag(key string) string {
	if strings.HasPrefix(key, "colors.") {
		return "color-" + strings.ReplaceAll(strings.TrimPrefix(key, "colors."), "_", "-")
	}
	return strings.ReplaceAll(key, "_", "-")
}

func TestOptionTableStructural(t *testing.T) {
	if len(Options) == 0 {
		t.Fatal("option table is empty")
	}
	flags := map[string]bool{}
	jsonKeys := map[string]bool{}
	for _, o := range Options {
		if o.JSONKey == "" || o.Flag == "" || o.Help == "" {
			t.Fatalf("option %+v must have JSONKey, Flag and Help", o)
		}
		if strings.ContainsAny(o.Flag, "._") {
			t.Fatalf("flag %q must be kebab-case", o.Flag)
		}
		if flags[o.Flag] {
			t.Fatalf("duplicate flag %q", o.Flag)
		}
		if jsonKeys[o.JSONKey] {
			t.Fatalf("duplicate JSON key %q", o.JSONKey)
		}
		flags[o.Flag] = true
		jsonKeys[o.JSONKey] = true
		if o.Flag != expectedFlag(o.JSONKey) {
			t.Fatalf("JSON key %q maps to flag %q, want %q", o.JSONKey, o.Flag, expectedFlag(o.JSONKey))
		}
	}
}

func jsonValue(kind Kind, sample string) any {
	switch kind {
	case KindBool:
		v, _ := strconv.ParseBool(sample)
		return v
	case KindNumber:
		v, _ := strconv.ParseFloat(sample, 64)
		return v
	}
	return sample
}

func sampleFor(o Option) string {
	switch o.JSONKey {
	case "alphabet":
		return "jkl"
	case "uppercase":
		return "false"
	case "font_size":
		return "20"
	case "timeout_seconds":
		return "60"
	default: // colors
		return "#112233"
	}
}

// TestFileAndFlagAgree proves the same option value set via the file and via a
// flag yields an identical effective config.
func TestFileAndFlagAgree(t *testing.T) {
	for _, o := range Options {
		sample := sampleFor(o)

		m := map[string]any{}
		setPath(m, o.JSONKey, jsonValue(o.Kind, sample))
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		fromFile, err := Parse(data)
		if err != nil {
			t.Fatalf("%s via file: %v", o.JSONKey, err)
		}

		fromFlag := Defaults()
		if err := o.Set(&fromFlag, sample); err != nil {
			t.Fatalf("%s via flag: %v", o.JSONKey, err)
		}

		if !reflect.DeepEqual(fromFile, fromFlag) {
			t.Fatalf("%s: file %+v != flag %+v", o.JSONKey, fromFile, fromFlag)
		}
	}
}
