// Package config loads the optional JSON config file and exposes one option
// table that also drives the Cobra flag set, so config keys and flags stay in
// lock-step.
package config

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/bogorad/hints-golang-wayland/internal/atspi"
)

// Built-in defaults (current behavior).
const (
	DefaultAlphabet       = "asdfghjklqwertyuiopzxcvbnm"
	DefaultFontSize       = 16
	DefaultTimeoutSeconds = 30
)

// Color is an 8-bit RGBA color.
type Color struct {
	R, G, B, A uint8
}

// Offset is a global-pixel shift added to every hint centre for an app.
type Offset struct {
	X, Y int32
}

// AppRules are the per-application adjustments.
type AppRules struct {
	HideRoles    []uint32
	ShowRoles    []uint32
	DescendRoles []uint32
	Offset       Offset
	MinSize      int32
	WakeChromium bool
}

// Config is the resolved configuration.
type Config struct {
	Alphabet   []rune
	Uppercase  bool
	FontSize   float64
	Text       Color
	Background Color
	Typed      Color
	Timeout    time.Duration
	Apps       map[string]AppRules
}

// Kind is the value type of an option.
type Kind int

const (
	KindString Kind = iota
	KindBool
	KindNumber
	KindColor
)

// Option is one user option, defined once and used by both the JSON loader and
// the Cobra flag set. JSONKey is the snake_case file key (dots for nested
// objects); Flag is the kebab-case flag name without the leading dashes.
type Option struct {
	JSONKey   string
	Flag      string
	Shorthand string
	Kind      Kind
	Default   string
	Help      string
}

// Options is the single option table. Every entry must appear in both the
// config file and the flag set; --config is the only flag-only item.
var Options = []Option{
	{"alphabet", "alphabet", "", KindString, DefaultAlphabet,
		"Label alphabet: 2-26 distinct lowercase a-z letters"},
	{"uppercase", "uppercase", "", KindBool, "true",
		"Display labels in uppercase (--uppercase=false to disable)"},
	{"font_size", "font-size", "", KindNumber, "16",
		"Hint font size (8-48)"},
	{"colors.text", "color-text", "", KindColor, "#ffff00",
		"Hint text color (#rrggbb or #rrggbbaa)"},
	{"colors.background", "color-background", "", KindColor, "#000000c0",
		"Hint background color (#rrggbb or #rrggbbaa)"},
	{"colors.typed", "color-typed", "", KindColor, "#ffff00",
		"Typed-prefix color (#rrggbb or #rrggbbaa)"},
	{"timeout_seconds", "timeout-seconds", "", KindNumber, "30",
		"Overlay timeout in seconds (5-120)"},
}

func optionByJSONKey(key string) (Option, bool) {
	for _, o := range Options {
		if o.JSONKey == key {
			return o, true
		}
	}
	return Option{}, false
}

// OptionByFlag returns the option registered under a flag name.
func OptionByFlag(name string) (Option, bool) {
	for _, o := range Options {
		if o.Flag == name {
			return o, true
		}
	}
	return Option{}, false
}

// Set parses a textual value (from the file or a flag) into cfg using the same
// validation, and reports errors with the option name.
func (o Option) Set(cfg *Config, raw string) error {
	switch o.JSONKey {
	case "alphabet":
		a, err := validateAlphabet(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", o.JSONKey, err)
		}
		cfg.Alphabet = a
	case "uppercase":
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("%s: %v", o.JSONKey, err)
		}
		cfg.Uppercase = b
	case "font_size":
		v, err := parseNumber(o.JSONKey, raw)
		if err != nil {
			return err
		}
		if err := ValidateFontSize(v); err != nil {
			return err
		}
		cfg.FontSize = v
	case "colors.text", "colors.background", "colors.typed":
		c, err := parseColor(o.JSONKey, raw)
		if err != nil {
			return err
		}
		switch o.JSONKey {
		case "colors.text":
			cfg.Text = c
		case "colors.background":
			cfg.Background = c
		case "colors.typed":
			cfg.Typed = c
		}
	case "timeout_seconds":
		v, err := parseNumber(o.JSONKey, raw)
		if err != nil {
			return err
		}
		if err := ValidateTimeout(v); err != nil {
			return err
		}
		cfg.Timeout = time.Duration(v * float64(time.Second))
	default:
		return fmt.Errorf("%s: unknown option", o.JSONKey)
	}
	return nil
}

// Get returns a canonical textual value for the option.
func (o Option) Get(cfg Config) string {
	switch o.JSONKey {
	case "alphabet":
		return string(cfg.Alphabet)
	case "uppercase":
		return strconv.FormatBool(cfg.Uppercase)
	case "font_size":
		return strconv.FormatFloat(cfg.FontSize, 'g', -1, 64)
	case "colors.text":
		return formatColor(cfg.Text)
	case "colors.background":
		return formatColor(cfg.Background)
	case "colors.typed":
		return formatColor(cfg.Typed)
	case "timeout_seconds":
		return strconv.FormatFloat(cfg.Timeout.Seconds(), 'g', -1, 64)
	}
	return ""
}

// Defaults returns the built-in configuration, derived from the option table.
func Defaults() Config {
	var cfg Config
	for _, o := range Options {
		_ = o.Set(&cfg, o.Default)
	}
	cfg.Apps = map[string]AppRules{}
	return cfg
}

// Path returns the config file path: $XDG_CONFIG_HOME/hints-golang-wayland/
// config.json (default ~/.config/...).
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "hints-golang-wayland", "config.json"), nil
}

// Load reads and parses the default config file. A missing file yields defaults.
func Load() (Config, error) {
	p, err := Path()
	if err != nil {
		return Defaults(), nil
	}
	return LoadPath(p)
}

// LoadPath reads and parses the config file at p. An empty path or a missing
// file yields defaults.
func LoadPath(p string) (Config, error) {
	if p == "" {
		return Defaults(), nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Defaults(), nil
		}
		return Config{}, err
	}
	return Parse(data)
}

// ValidateAlphabet checks a flag-style alphabet string.
func ValidateAlphabet(s string) ([]rune, error) { return validateAlphabet(s) }

// ValidateFontSize checks a font size against the allowed range.
func ValidateFontSize(v float64) error {
	if v < 8 || v > 48 {
		return fmt.Errorf("font_size: must be between 8 and 48")
	}
	return nil
}

// ValidateTimeout checks a timeout in seconds against the allowed range.
func ValidateTimeout(v float64) error {
	if v < 5 || v > 120 {
		return fmt.Errorf("timeout_seconds: must be between 5 and 120")
	}
	return nil
}

type rawOffset struct {
	X *int `json:"x"`
	Y *int `json:"y"`
}

type rawApp struct {
	HideRoles    []string   `json:"hide_roles"`
	ShowRoles    []string   `json:"show_roles"`
	DescendRoles []string   `json:"descend_roles"`
	Offset       *rawOffset `json:"offset"`
	MinSize      *int       `json:"min_size"`
	WakeChromium *bool      `json:"wake_chromium"`
}

// Parse decodes JSON bytes onto the defaults and validates the result. The
// top-level keys are validated against the option table; unknown keys are
// rejected with the field path.
func Parse(data []byte) (Config, error) {
	cfg := Defaults()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var top map[string]json.RawMessage
	if err := dec.Decode(&top); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	for key, raw := range top {
		switch key {
		case "apps":
			if err := parseApps(raw, &cfg); err != nil {
				return Config{}, err
			}
		case "colors":
			var colors map[string]json.RawMessage
			if err := json.Unmarshal(raw, &colors); err != nil {
				return Config{}, fmt.Errorf("colors: %v", err)
			}
			for sub, rv := range colors {
				jkey := "colors." + sub
				opt, ok := optionByJSONKey(jkey)
				if !ok {
					return Config{}, fmt.Errorf("config: unknown field %q", jkey)
				}
				text, err := rawToText(opt.Kind, rv)
				if err != nil {
					return Config{}, fmt.Errorf("%s: %v", jkey, err)
				}
				if err := opt.Set(&cfg, text); err != nil {
					return Config{}, err
				}
			}
		default:
			opt, ok := optionByJSONKey(key)
			if !ok {
				return Config{}, fmt.Errorf("config: unknown field %q", key)
			}
			text, err := rawToText(opt.Kind, raw)
			if err != nil {
				return Config{}, fmt.Errorf("%s: %v", key, err)
			}
			if err := opt.Set(&cfg, text); err != nil {
				return Config{}, err
			}
		}
	}
	return cfg, nil
}

func parseApps(raw json.RawMessage, cfg *Config) error {
	var apps map[string]json.RawMessage
	if err := json.Unmarshal(raw, &apps); err != nil {
		return fmt.Errorf("apps: %v", err)
	}
	for id, body := range apps {
		if err := applyApp(cfg, id, body); err != nil {
			return err
		}
	}
	return nil
}

// maxPixels bounds per-app pixel values (offset, min_size).
const maxPixels = 100000

// AppRuleFlag is the flag that carries one apps entry on the command line.
// Its value is APP_ID=<JSON object>, where the JSON object is exactly one
// entry of the config file "apps" map. It is the flag side of the "apps" key.
const AppRuleFlag = "app-rule"

// ApplyAppRule applies one --app-rule value (APP_ID={...}) to cfg. It uses
// the same decoder, validation, and merge as an "apps" entry in the file, so
// the file and the flag cannot differ in behavior.
func ApplyAppRule(cfg *Config, spec string) error {
	id, body, ok := strings.Cut(spec, "=")
	id = strings.TrimSpace(id)
	if !ok || id == "" {
		return fmt.Errorf("--%s %q: want APP_ID={...json...}", AppRuleFlag, spec)
	}
	return applyApp(cfg, id, json.RawMessage(body))
}

// applyApp decodes one apps entry and merges it onto any rules already set
// for that app: a field present in body replaces the earlier value, an
// absent field keeps it. Defaults < file < flags therefore holds per field.
func applyApp(cfg *Config, id string, body json.RawMessage) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	var ra rawApp
	if err := dec.Decode(&ra); err != nil {
		return fmt.Errorf("apps[%q]: %v", id, err)
	}
	if dec.More() {
		return fmt.Errorf("apps[%q]: unexpected data after the JSON object", id)
	}
	if cfg.Apps == nil {
		cfg.Apps = map[string]AppRules{}
	}
	ar, err := mergeApp(id, cfg.Apps[id], ra)
	if err != nil {
		return err
	}
	cfg.Apps[id] = ar
	return nil
}

func rawToText(kind Kind, raw json.RawMessage) (string, error) {
	switch kind {
	case KindString, KindColor:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", fmt.Errorf("expected a string")
		}
		return s, nil
	case KindBool:
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return "", fmt.Errorf("expected a boolean")
		}
		return strconv.FormatBool(b), nil
	case KindNumber:
		var n json.Number
		if err := json.Unmarshal(raw, &n); err != nil {
			return "", fmt.Errorf("expected a number")
		}
		return n.String(), nil
	}
	return "", fmt.Errorf("unsupported option type")
}

func parseNumber(field, raw string) (float64, error) {
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %v", field, err)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s: must be a finite number", field)
	}
	return v, nil
}

func validateAlphabet(s string) ([]rune, error) {
	rs := []rune(s)
	if len(rs) < 2 || len(rs) > 26 {
		return nil, fmt.Errorf("must contain between 2 and 26 letters")
	}
	seen := make(map[rune]bool, len(rs))
	for _, r := range rs {
		if r < 'a' || r > 'z' {
			return nil, fmt.Errorf("must be lowercase a-z, got %q", r)
		}
		if seen[r] {
			return nil, fmt.Errorf("duplicate letter %q", r)
		}
		seen[r] = true
	}
	return rs, nil
}

func parseColor(field, s string) (Color, error) {
	if (len(s) != 7 && len(s) != 9) || s[0] != '#' {
		return Color{}, fmt.Errorf("%s: want #rrggbb or #rrggbbaa", field)
	}
	b, err := hex.DecodeString(s[1:])
	if err != nil {
		return Color{}, fmt.Errorf("%s: invalid hex", field)
	}
	c := Color{R: b[0], G: b[1], B: b[2], A: 0xff}
	if len(b) == 4 {
		c.A = b[3]
	}
	return c, nil
}

func formatColor(c Color) string {
	if c.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func mergeApp(id string, ar AppRules, ra rawApp) (AppRules, error) {
	var err error
	if ra.HideRoles != nil {
		if ar.HideRoles, err = resolveRoles(id, "hide_roles", ra.HideRoles); err != nil {
			return AppRules{}, err
		}
	}
	if ra.ShowRoles != nil {
		if ar.ShowRoles, err = resolveRoles(id, "show_roles", ra.ShowRoles); err != nil {
			return AppRules{}, err
		}
	}
	if ra.DescendRoles != nil {
		if ar.DescendRoles, err = resolveRoles(id, "descend_roles", ra.DescendRoles); err != nil {
			return AppRules{}, err
		}
	}
	if ra.Offset != nil {
		if ra.Offset.X != nil {
			if *ra.Offset.X < -maxPixels || *ra.Offset.X > maxPixels {
				return AppRules{}, fmt.Errorf("apps[%q].offset.x: must be between %d and %d", id, -maxPixels, maxPixels)
			}
			ar.Offset.X = int32(*ra.Offset.X)
		}
		if ra.Offset.Y != nil {
			if *ra.Offset.Y < -maxPixels || *ra.Offset.Y > maxPixels {
				return AppRules{}, fmt.Errorf("apps[%q].offset.y: must be between %d and %d", id, -maxPixels, maxPixels)
			}
			ar.Offset.Y = int32(*ra.Offset.Y)
		}
	}
	if ra.MinSize != nil {
		if *ra.MinSize < 0 || *ra.MinSize > maxPixels {
			return AppRules{}, fmt.Errorf("apps[%q].min_size: must be between 0 and %d", id, maxPixels)
		}
		ar.MinSize = int32(*ra.MinSize)
	}
	if ra.WakeChromium != nil {
		ar.WakeChromium = *ra.WakeChromium
	}
	return ar, nil
}

func resolveRoles(id, field string, names []string) ([]uint32, error) {
	if len(names) == 0 {
		return nil, nil
	}
	out := make([]uint32, 0, len(names))
	for i, n := range names {
		v, ok := atspi.RoleByName(n)
		if !ok {
			return nil, fmt.Errorf("apps[%q].%s[%d]: unknown role %q", id, field, i, n)
		}
		out = append(out, v)
	}
	return out, nil
}

// Map returns the effective config as the config-file schema.
func (c Config) Map() map[string]any {
	m := map[string]any{}
	for _, o := range Options {
		raw := o.Get(c)
		switch o.Kind {
		case KindBool:
			v, _ := strconv.ParseBool(raw)
			setPath(m, o.JSONKey, v)
		case KindNumber:
			v, _ := strconv.ParseFloat(raw, 64)
			setPath(m, o.JSONKey, v)
		default:
			setPath(m, o.JSONKey, raw)
		}
	}
	apps := map[string]any{}
	for id, ar := range c.Apps {
		apps[id] = appMap(ar)
	}
	m["apps"] = apps
	return m
}

// JSON returns the effective config marshalled as a config file.
func (c Config) JSON() ([]byte, error) {
	return json.MarshalIndent(c.Map(), "", "  ")
}

func setPath(m map[string]any, key string, v any) {
	parts := strings.SplitN(key, ".", 2)
	if len(parts) == 1 {
		m[key] = v
		return
	}
	nested, ok := m[parts[0]].(map[string]any)
	if !ok {
		nested = map[string]any{}
		m[parts[0]] = nested
	}
	nested[parts[1]] = v
}

func appMap(ar AppRules) map[string]any {
	return map[string]any{
		"hide_roles":    roleNameList(ar.HideRoles),
		"show_roles":    roleNameList(ar.ShowRoles),
		"descend_roles": roleNameList(ar.DescendRoles),
		"offset":        map[string]any{"x": ar.Offset.X, "y": ar.Offset.Y},
		"min_size":      ar.MinSize,
		"wake_chromium": ar.WakeChromium,
	}
}

func roleNameList(roles []uint32) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		if n, ok := atspi.RoleName(r); ok {
			out = append(out, n)
		} else {
			out = append(out, strconv.Itoa(int(r)))
		}
	}
	return out
}
