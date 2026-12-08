package hints

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// keycodeRe matches an xkb_keycodes entry: <AD01> = 24;
var keycodeRe = regexp.MustCompile(`<([A-Za-z0-9_]+)>\s*=\s*(\d+)\s*;`)

// keysymRe matches a key definition and its symbol body: key <AD01> { ... };
var keysymRe = regexp.MustCompile(`(?s)key\s+<([A-Za-z0-9_]+)>\s*\{([^}]*)\}`)

// bracketRe matches a bracketed list such as [ q, Q ].
var bracketRe = regexp.MustCompile(`\[([^\]]*)\]`)

// ParseKeymap decodes an xkb_v1 keymap into a map from Wayland (evdev)
// keycode to its Latin letter. It reads the first keysym of each key, which is
// group 1 level 1: the Latin layout, regardless of the active layout group.
// Only single ASCII letter keys are reported.
func ParseKeymap(data []byte) (map[uint32]rune, error) {
	text := string(bytes.TrimRight(data, "\x00"))
	if !strings.Contains(text, "xkb_keycodes") || !strings.Contains(text, "xkb_symbols") {
		return nil, fmt.Errorf("hints: keymap is not an xkb keymap")
	}

	keycodes := make(map[string]uint32)
	for _, m := range keycodeRe.FindAllStringSubmatch(text, -1) {
		n, err := strconv.ParseUint(m[2], 10, 32)
		if err != nil {
			continue
		}
		keycodes[m[1]] = uint32(n)
	}

	out := make(map[uint32]rune)
	for _, m := range keysymRe.FindAllStringSubmatch(text, -1) {
		name, body := m[1], m[2]
		xkb, ok := keycodes[name]
		if !ok || xkb < 9 {
			continue
		}
		if letter, ok := firstLetter(body); ok {
			out[xkb-8] = letter
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("hints: no letter keys found in keymap")
	}
	return out, nil
}

// firstLetter returns the first ASCII letter among the bracket lists in a key
// symbol body. xkbcomp emits keysyms either as names (q) or as hex values
// (0x71); accessors such as type[Group1] are skipped.
func firstLetter(body string) (rune, bool) {
	for _, m := range bracketRe.FindAllStringSubmatch(body, -1) {
		token := strings.TrimSpace(strings.SplitN(m[1], ",", 2)[0])
		if r, ok := keysymLetter(token); ok {
			return r, true
		}
	}
	return 0, false
}

func keysymLetter(token string) (rune, bool) {
	if len(token) == 1 {
		return asciiLetter(rune(token[0]))
	}
	if len(token) > 2 && (token[0] == '0') && (token[1] == 'x' || token[1] == 'X') {
		if v, err := strconv.ParseUint(token[2:], 16, 32); err == nil {
			return asciiLetter(rune(v))
		}
	}
	return 0, false
}

func asciiLetter(r rune) (rune, bool) {
	if r >= 'a' && r <= 'z' {
		return r, true
	}
	if r >= 'A' && r <= 'Z' {
		return r - 'A' + 'a', true
	}
	return 0, false
}

// FallbackKeymap is the fixed US evdev letter mapping, used only when no xkb
// keymap was received.
func FallbackKeymap() map[uint32]rune {
	letters := "qwertyuiopasdfghjklzxcvbnm"
	codes := []uint32{
		16, 17, 18, 19, 20, 21, 22, 23, 24, 25,
		30, 31, 32, 33, 34, 35, 36, 37, 38,
		44, 45, 46, 47, 48, 49, 50,
	}
	out := make(map[uint32]rune, len(letters))
	for i, c := range letters {
		out[codes[i]] = c
	}
	return out
}
