package hints

import (
	"fmt"
	"strings"
)

// HomeRow is the label alphabet: home-row keys first, then the other Latin
// letters (26 total), so two letters cover 676 elements. Labels
// always use these, and keys are decoded to the same Latin letters from the
// xkb keymap, so an active non-Latin layout still types Latin labels.
var HomeRow = []rune("asdfghjklqwertyuiopzxcvbnm")

// Labels assigns one equal-length label to each of n elements. The labels are
// n distinct strings over alphabet, all of the same length. The first label is
// the first alphabet character.
func Labels(n int, alphabet []rune) ([]string, error) {
	if n <= 0 {
		return nil, nil
	}
	base := len(alphabet)
	if base < 1 {
		return nil, fmt.Errorf("hints: empty alphabet")
	}
	length := 1
	for pow := base; pow < n; pow *= base {
		length++
		if length > 64 {
			return nil, fmt.Errorf("hints: too many elements for alphabet")
		}
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		idx := make([]rune, length)
		v := i
		for pos := length - 1; pos >= 0; pos-- {
			idx[pos] = alphabet[v%base]
			v /= base
		}
		out[i] = string(idx)
	}
	return out, nil
}

// Filter tracks the letters typed so far and the hints that still match.
type Filter struct {
	labels []string
	typed  []rune
}

// NewFilter returns a filter over the given labels.
func NewFilter(labels []string) *Filter { return &Filter{labels: labels} }

// Push appends one letter.
func (f *Filter) Push(r rune) { f.typed = append(f.typed, r) }

// Backspace removes the last letter, if any.
func (f *Filter) Backspace() {
	if len(f.typed) > 0 {
		f.typed = f.typed[:len(f.typed)-1]
	}
}

// Typed returns the letters typed so far.
func (f *Filter) Typed() string { return string(f.typed) }

// Remaining returns the indices of labels that start with the typed letters.
// With no input every index remains.
func (f *Filter) Remaining() []int {
	prefix := f.Typed()
	out := make([]int, 0, len(f.labels))
	for i, l := range f.labels {
		if strings.HasPrefix(l, prefix) {
			out = append(out, i)
		}
	}
	return out
}

// Match reports the single index whose label equals the typed letters exactly.
func (f *Filter) Match() (int, bool) {
	typed := f.Typed()
	if typed == "" {
		return 0, false
	}
	found := -1
	for i, l := range f.labels {
		if l == typed {
			if found >= 0 {
				return 0, false
			}
			found = i
		}
	}
	return found, found >= 0
}
