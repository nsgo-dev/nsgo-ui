package behavior_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var filterLabels = []string{"Crème Brûlée", "Apple pie", "Café au lait", "Straße", "Pineapple", "Œuvre", "Zoë"}

var filterKeywords = map[int][]string{
	1: {"dessert", "baked"},
	4: {"fruit"},
}

func TestFilterItems(t *testing.T) {
	label := func(i int) string { return filterLabels[i] }
	keywords := func(i int) []string { return filterKeywords[i] }
	tests := []struct {
		name  string
		query string
		mode  behavior.FilterMode
		want  []int
	}{
		{"empty query matches all", "", behavior.FilterContains, []int{0, 1, 2, 3, 4, 5, 6}},
		{"blank query matches all", "   ", behavior.FilterContains, []int{0, 1, 2, 3, 4, 5, 6}},
		{"case insensitive", "APPLE", behavior.FilterContains, []int{1, 4}},
		{"diacritics in label", "creme", behavior.FilterContains, []int{0}},
		{"diacritics in query", "CAFÉ", behavior.FilterContains, []int{2}},
		{"accented query on plain", "pïe", behavior.FilterContains, []int{1}},
		{"sharp s", "strasse", behavior.FilterContains, []int{3}},
		{"ligature", "oeuvre", behavior.FilterContains, []int{5}},
		{"diaeresis", "zoe", behavior.FilterContains, []int{6}},
		{"combining marks", "zoë", behavior.FilterContains, []int{6}},
		{"keywords", "dessert", behavior.FilterContains, []int{1}},
		{"words across label and keywords", "pine fruit", behavior.FilterContains, []int{4}},
		{"every word must match", "apple baked", behavior.FilterContains, []int{1}},
		{"no match", "pizza", behavior.FilterContains, []int{}},
		{"starts with word", "pie", behavior.FilterStartsWith, []int{1}},
		{"starts with skips inside word", "apple", behavior.FilterStartsWith, []int{1}},
		{"starts with any word", "lait", behavior.FilterStartsWith, []int{2}},
		{"starts with keyword", "fru", behavior.FilterStartsWith, []int{4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := behavior.FilterItems(tt.query, len(filterLabels), label, keywords, tt.mode)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("FilterItems(%q) = %v, want %v", tt.query, got, tt.want)
			}
		})
	}

	if got := behavior.FilterItems("a", 0, label, nil, behavior.FilterContains); got != nil {
		t.Fatalf("no items = %v, want nil", got)
	}
	if !behavior.MatchText("", "anything", behavior.FilterContains) || !behavior.MatchText("BRU", "Crème Brûlée", behavior.FilterStartsWith) {
		t.Fatal("MatchText missed a match")
	}
	if behavior.MatchText("rul", "Crème Brûlée", behavior.FilterStartsWith) {
		t.Fatal("MatchText matched inside a word in FilterStartsWith")
	}
	if got := behavior.FoldText("Ångström ÆSIR"); got != "angstrom aesir" {
		t.Fatalf("FoldText = %q", got)
	}
}

func TestFilterReactive(t *testing.T) {
	var (
		query  *core.Signal[string]
		items  *core.Signal[[]string]
		filter *behavior.Filter
		empty  []bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		query = core.NewSignal(cx, "")
		items = core.NewSignalFunc(cx, []string{"Alpha", "Beta", "Gamma"}, slices.Equal[[]string])
		filter = behavior.NewFilter(cx, behavior.FilterOptions{
			Query: query.Get,
			Count: func() int { return len(items.Get()) },
			Label: func(i int) string { return items.Get()[i] },
		})
		cx.Effect(func() { empty = append(empty, filter.Empty()) })
		return core.View{}
	}, desktopEnv)

	if got := filter.Matches(); !slices.Equal(got, []int{0, 1, 2}) {
		t.Fatalf("initial matches = %v", got)
	}
	app.Post(func() { query.Set("ta") })
	app.Settle()
	if got := filter.Matches(); !slices.Equal(got, []int{1}) || !filter.Has(1) || filter.Has(0) || filter.Len() != 1 {
		t.Fatalf("matches for ta = %v", got)
	}
	app.Post(func() { query.Set("zeta") })
	app.Settle()
	if !filter.Empty() {
		t.Fatal("expected empty for zeta")
	}
	app.Post(func() { items.Set([]string{"Alpha", "Zeta"}) })
	app.Settle()
	if got := filter.Matches(); !slices.Equal(got, []int{1}) {
		t.Fatalf("matches after items change = %v", got)
	}
	if want := []bool{false, true, false}; !slices.Equal(empty, want) {
		t.Fatalf("Empty history = %v, want %v", empty, want)
	}
}
