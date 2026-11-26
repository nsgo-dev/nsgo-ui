package behavior

import (
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo/core"
)

// FilterMode is how a query matches an item's text.
type FilterMode uint8

const (
	// FilterContains matches each query word anywhere in the text.
	FilterContains FilterMode = iota
	// FilterStartsWith matches each query word at the start of a word of
	// the text.
	FilterStartsWith
)

// FilterOptions configures a Filter over an item collection.
type FilterOptions struct {
	// Query returns the text typed; leading and trailing spaces are ignored.
	Query func() string
	// Count returns the number of items, in document order.
	Count func() int
	// Label returns item i's visible label.
	Label func(i int) string
	// Keywords optionally returns more words item i matches by, such as
	// aliases of a command.
	Keywords func(i int) []string
	// Mode chooses contains (default) or word-start matching.
	Mode FilterMode
}

// Filter narrows a collection to the items whose label or keywords match a
// query, case- and diacritic-insensitively, as a combobox or command palette
// does. Every word of the query has to match; an empty query matches every
// item.
type Filter struct {
	matches func() []int
	empty   func() bool
}

// NewFilter creates a Filter owned by cx that recomputes when what Query,
// Count, Label or Keywords read changes.
func NewFilter(cx *core.Scope, opts FilterOptions) *Filter {
	query := opts.Query
	if query == nil {
		query = func() string { return "" }
	}
	count := opts.Count
	if count == nil {
		count = func() int { return 0 }
	}
	memo := core.NewMemoFunc(cx, func() []int {
		return FilterItems(query(), count(), opts.Label, opts.Keywords, opts.Mode)
	}, slices.Equal[[]int])
	empty := core.NewMemo(cx, func() bool { return len(memo.Get()) == 0 })
	return &Filter{matches: memo.Get, empty: empty.Get}
}

// Matches returns the indexes of the matching items in document order.
// Tracked inside reactive computations.
func (f *Filter) Matches() []int { return f.matches() }

// Len returns the number of matching items. Tracked.
func (f *Filter) Len() int { return len(f.matches()) }

// Empty reports whether nothing matches, the signal to show an empty state.
// Tracked.
func (f *Filter) Empty() bool { return f.empty() }

// Has reports whether item i matches. Tracked.
func (f *Filter) Has(i int) bool {
	for _, m := range f.matches() {
		if m == i {
			return true
		}
		if m > i {
			break
		}
	}
	return false
}

// FilterItems returns the indexes of the count items matching query in
// document order, and is the computation behind Filter. label is required;
// keywords may be nil.
func FilterItems(query string, count int, label func(int) string, keywords func(int) []string, mode FilterMode) []int {
	if count <= 0 || label == nil {
		return nil
	}
	words := strings.Fields(FoldText(query))
	out := make([]int, 0, count)
	for i := range count {
		if len(words) == 0 || matchesAll(words, i, label, keywords, mode) {
			out = append(out, i)
		}
	}
	return out
}

func matchesAll(words []string, i int, label func(int) string, keywords func(int) []string, mode FilterMode) bool {
	texts := []string{FoldText(label(i))}
	if keywords != nil {
		for _, k := range keywords(i) {
			texts = append(texts, FoldText(k))
		}
	}
	for _, w := range words {
		found := false
		for _, t := range texts {
			if matchWord(t, w, mode) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func matchWord(text, word string, mode FilterMode) bool {
	if mode != FilterStartsWith {
		return strings.Contains(text, word)
	}
	for at := 0; at <= len(text); {
		i := strings.Index(text[at:], word)
		if i < 0 {
			return false
		}
		i += at
		if i == 0 || !isWordRune(lastRune(text[:i])) {
			return true
		}
		at = i + 1
	}
	return false
}

// MatchText reports whether every word of query matches text as FilterItems
// matches a label.
func MatchText(query, text string, mode FilterMode) bool {
	words := strings.Fields(FoldText(query))
	if len(words) == 0 {
		return true
	}
	return matchesAll(words, 0, func(int) string { return text }, nil, mode)
}

// FoldText returns s lowercased with diacritics removed ("Crème Brûlée" is
// "creme brulee"), the form Filter compares: precomposed Latin letters fold
// to their base letters, ligatures such as "ß" and "æ" spell out, and
// combining marks are dropped.
func FoldText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		r = unicode.ToLower(r)
		if f, ok := foldRunes[r]; ok {
			b.WriteString(f)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func lastRune(s string) rune {
	var last rune
	for _, r := range s {
		last = r
	}
	return last
}

// foldRunes maps lowercase precomposed letters to their base letters.
var foldRunes = func() map[rune]string {
	groups := map[string]string{
		"a":  "àáâãäåāăąǎǟǡǻȁȃȧ",
		"c":  "çćĉċč",
		"d":  "ďđð",
		"e":  "èéêëēĕėęěȅȇȩ",
		"g":  "ĝğġģǧǵ",
		"h":  "ĥħȟ",
		"i":  "ìíîïĩīĭįıǐȉȋ",
		"j":  "ĵǰ",
		"k":  "ķǩ",
		"l":  "ĺļľŀł",
		"n":  "ñńņňŉǹ",
		"o":  "òóôõöøōŏőơǒǫǭǿȍȏȫȭȯȱ",
		"r":  "ŕŗřȑȓ",
		"s":  "śŝşšș",
		"t":  "ţťŧț",
		"u":  "ùúûüũūŭůűųưǔǖǘǚǜȕȗ",
		"w":  "ŵ",
		"y":  "ýÿŷȳ",
		"z":  "źżž",
		"ae": "æǣǽ",
		"oe": "œ",
		"ss": "ß",
		"th": "þ",
	}
	m := make(map[rune]string)
	for base, runes := range groups {
		for _, r := range runes {
			m[r] = base
		}
	}
	return m
}()
