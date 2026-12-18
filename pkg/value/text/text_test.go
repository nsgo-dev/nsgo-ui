package text_test

import (
	"slices"
	"sort"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
)

func TestFold(t *testing.T) {
	tests := map[string]string{
		"Crème Brûlée":  "creme brulee",
		"Ångström ÆSIR": "angstrom aesir",
		"Straße":        "strasse",
		"Œuvre":         "oeuvre",
		"Zoë":          "zoe",
		"ÇA VA":         "ca va",
		"":              "",
		"日本語":           "日本語",
		"Ünïcödé 123 ½": "unicode 123 ½",
	}
	for in, want := range tests {
		if got := text.Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMatch(t *testing.T) {
	tests := []struct {
		query, text string
		mode        text.Mode
		want        bool
	}{
		{"", "anything", text.Contains, true},
		{"   ", "anything", text.StartsWith, true},
		{"", "anything", text.Fuzzy, true},
		{"APPLE", "Pineapple", text.Contains, true},
		{"apple", "Pineapple", text.StartsWith, false},
		{"bru", "Crème Brûlée", text.StartsWith, true},
		{"rul", "Crème Brûlée", text.StartsWith, false},
		{"creme bru", "Crème Brûlée", text.Contains, true},
		{"creme pie", "Crème Brûlée", text.Contains, false},
		{"zoë", "Zoe", text.Contains, true},
		{"strasse", "Straße", text.Contains, true},
		{"gp", "Git push", text.Fuzzy, true},
		{"g p", "Git push", text.Fuzzy, true},
		{"pg", "Git push", text.Fuzzy, false},
		{"set", "Git push", text.Fuzzy, false},
		{"resume", "Résumé", text.Fuzzy, true},
		{"x", "", text.Contains, false},
	}
	for _, tt := range tests {
		if got := text.Match(tt.query, tt.text, tt.mode); got != tt.want {
			t.Errorf("Match(%q, %q, %d) = %v, want %v", tt.query, tt.text, tt.mode, got, tt.want)
		}
	}
}

func TestFuzzyScore(t *testing.T) {
	tests := []struct {
		query, text string
		lo, hi      float64
	}{
		{"", "Settings", 1, 1},
		{"settings", "Settings", 1, 1},
		{"Résumé", "resume", 1, 1},
		{"set", "Settings", 0.8, 0.99},
		{"set", "Open settings", 0.6, 0.79},
		{"tin", "Settings", 0.4, 0.59},
		{"gp", "Git push", 0.01, 0.39},
		{"set", "Git push", 0, 0},
		{"long query", "short", 0, 0},
	}
	for _, tt := range tests {
		got := text.FuzzyScore(tt.query, tt.text)
		if got < tt.lo || got > tt.hi {
			t.Errorf("FuzzyScore(%q, %q) = %v, want %v..%v", tt.query, tt.text, got, tt.lo, tt.hi)
		}
	}
}

func TestFuzzyScoreRanks(t *testing.T) {
	items := []string{"Open settings", "Git push", "Settings", "Reset all", "Server status"}
	var kept []string
	for _, it := range items {
		if text.FuzzyScore("set", it) > 0 {
			kept = append(kept, it)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		return text.FuzzyScore("set", kept[i]) > text.FuzzyScore("set", kept[j])
	})
	want := []string{"Settings", "Open settings", "Reset all", "Server status"}
	if !slices.Equal(kept, want) {
		t.Fatalf("ranked %q, want %q", kept, want)
	}

	// Letters at word starts and together beat scattered ones.
	if a, b := text.FuzzyScore("gp", "Git push"), text.FuzzyScore("gp", "Bigger plop"); a <= b {
		t.Fatalf("word starts %v should beat scattered %v", a, b)
	}
	if a, b := text.FuzzyScore("set", "Settings"), text.FuzzyScore("set", "Settings and more"); a <= b {
		t.Fatalf("shorter text %v should beat longer %v", a, b)
	}
}

func TestMatchRanges(t *testing.T) {
	r := func(pairs ...int) []text.Range {
		var out []text.Range
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, text.Range{Start: pairs[i], End: pairs[i+1]})
		}
		return out
	}
	tests := []struct {
		name        string
		query, text string
		mode        text.Mode
		want        []text.Range
	}{
		{"starts with", "set", "Settings", text.StartsWith, r(0, 3)},
		{"contains first place", "an", "banana", text.Contains, r(1, 3)},
		{"starts with skips inside words", "an", "banana an", text.StartsWith, r(7, 9)},
		{"each word", "bru crème", "Crème Brûlée", text.Contains, r(0, 6, 7, 11)},
		{"folded letters cover original bytes", "creme", "Crème", text.Contains, r(0, 6)},
		{"combining mark kept with its letter", "e", "éx", text.Contains, r(0, 3)},
		{"ligature", "ss", "Straße", text.Contains, r(4, 6)},
		{"half a ligature", "s", "ß", text.Contains, r(0, 2)},
		{"overlapping words merge", "ban ana", "banana", text.Contains, r(0, 4)},
		{"no match", "pie", "Settings", text.Contains, nil},
		{"one word missing", "set pie", "Settings", text.Contains, nil},
		{"blank query", "  ", "Settings", text.Contains, nil},
		{"fuzzy whole query", "push", "Git push", text.Fuzzy, r(4, 8)},
		{"fuzzy prefers a word start", "an", "banana anchor", text.Fuzzy, r(7, 9)},
		{"fuzzy whole query inside a word", "ush", "Git push", text.Fuzzy, r(5, 8)},
		{"fuzzy letters in runs", "gpu", "Git push", text.Fuzzy, r(0, 1, 4, 6)},
		{"fuzzy letters at word starts", "gs", "Git status gs", text.Fuzzy, r(11, 13)},
		{"fuzzy picks word starts", "gst", "Git status", text.Fuzzy, r(0, 1, 4, 6)},
		{"fuzzy no match", "zz", "Git push", text.Fuzzy, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := text.MatchRanges(tt.query, tt.text, tt.mode); !slices.Equal(got, tt.want) {
				t.Fatalf("MatchRanges(%q, %q) = %v, want %v", tt.query, tt.text, got, tt.want)
			}
		})
	}
}

func TestMatchSegments(t *testing.T) {
	seg := func(s string, m bool) text.Segment { return text.Segment{Text: s, Match: m} }
	tests := []struct {
		name   string
		text   string
		ranges []text.Range
		want   []text.Segment
	}{
		{"prefix", "Settings", []text.Range{{0, 3}}, []text.Segment{seg("Set", true), seg("tings", false)}},
		{"middle and end", "Crème Brûlée", []text.Range{{7, 15}}, []text.Segment{seg("Crème ", false), seg("Brûlée", true)}},
		{"several", "Git push", []text.Range{{0, 1}, {4, 6}}, []text.Segment{seg("G", true), seg("it ", false), seg("pu", true), seg("sh", false)}},
		{"no ranges", "Settings", nil, []text.Segment{seg("Settings", false)}},
		{"whole", "Set", []text.Range{{0, 3}}, []text.Segment{seg("Set", true)}},
		{"unsorted and overlapping", "abcdef", []text.Range{{3, 5}, {0, 2}, {1, 3}}, []text.Segment{seg("abcde", true), seg("f", false)}},
		{"clipped", "abc", []text.Range{{-2, 1}, {2, 9}}, []text.Segment{seg("a", true), seg("b", false), seg("c", true)}},
		{"empty range dropped", "abc", []text.Range{{1, 1}}, []text.Segment{seg("abc", false)}},
		{"empty text", "", []text.Range{{0, 2}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := text.MatchSegments(tt.text, tt.ranges); !slices.Equal(got, tt.want) {
				t.Fatalf("MatchSegments = %+v, want %+v", got, tt.want)
			}
		})
	}

	// Ranges from MatchRanges split the original text, accents kept.
	label := "Crème Brûlée"
	got := text.MatchSegments(label, text.MatchRanges("BRULEE", label, text.StartsWith))
	if want := []text.Segment{seg("Crème ", false), seg("Brûlée", true)}; !slices.Equal(got, want) {
		t.Fatalf("highlight = %+v, want %+v", got, want)
	}
}
