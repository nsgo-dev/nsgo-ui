package behavior

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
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
	// FilterFuzzy matches the query's letters in order with gaps between
	// them ("gp" in "Git push"), as value/text's FuzzyScore ranks them;
	// Listbox sorts its matches by that score.
	FilterFuzzy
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
	// Mode chooses contains (default), word-start or fuzzy matching.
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
	texts := []string{label(i)}
	if keywords != nil {
		texts = append(texts, keywords(i)...)
	}
	m := textMode(mode)
	for _, w := range words {
		found := false
		for _, t := range texts {
			if text.Match(w, t, m) {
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

// MatchText reports whether every word of query matches text as FilterItems
// matches a label; it is value/text's Match.
func MatchText(query, s string, mode FilterMode) bool { return text.Match(query, s, textMode(mode)) }

func textMode(mode FilterMode) text.Mode {
	switch mode {
	case FilterStartsWith:
		return text.StartsWith
	case FilterFuzzy:
		return text.Fuzzy
	}
	return text.Contains
}

// FoldText returns s lowercased with diacritics removed ("Crème Brûlée" is
// "creme brulee"), the form Filter compares; it is value/text's Fold.
func FoldText(s string) string { return text.Fold(s) }

// MatchRanges returns the parts of s the words of query match in mode,
// for highlighting with value/text's MatchSegments; it is value/text's
// MatchRanges.
func MatchRanges(query, s string, mode FilterMode) []text.Range {
	return text.MatchRanges(query, s, textMode(mode))
}
