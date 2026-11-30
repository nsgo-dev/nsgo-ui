package text

import (
	"slices"
	"strings"
)

// Mode is how a query matches a text.
type Mode uint8

const (
	// Contains matches each word of the query anywhere in the text.
	Contains Mode = iota
	// StartsWith matches each word of the query at the start of a word of
	// the text.
	StartsWith
	// Fuzzy matches the query's letters in order with gaps between them,
	// "gp" in "Git push", ignoring the query's spaces, and ranks matches
	// with FuzzyScore.
	Fuzzy
)

// Range is the bytes [Start, End) of a text.
type Range struct {
	Start, End int
}

// Match reports whether query matches text in mode, case- and
// diacritic-insensitively, as a filtered list keeps an item. In Contains and
// StartsWith every word of query has to match; in Fuzzy, FuzzyScore has to
// be above 0. An empty or blank query matches every text.
func Match(query, text string, mode Mode) bool {
	if mode == Fuzzy {
		return FuzzyScore(query, text) > 0
	}
	_, ok := wordRanges(query, text, mode == StartsWith, false)
	return ok
}

// MatchRanges returns the parts of text that query matches in mode, sorted
// and merged, to highlight: in Contains the first place each word of query
// appears, in StartsWith the first word of text each word starts, and in
// Fuzzy the whole query where it appears, at the start of a word if it does
// there, or else its letters in order where FuzzyScore found them. It
// returns nil when query does not match, or is blank.
func MatchRanges(query, text string, mode Mode) []Range {
	if mode == Fuzzy {
		return fuzzyRanges(query, text)
	}
	out, _ := wordRanges(query, text, mode == StartsWith, true)
	return out
}

// wordRanges finds each word of query in text, at a word start if
// startsWith, returning the first place of each and whether all are found.
func wordRanges(query, text string, startsWith, collect bool) ([]Range, bool) {
	words := strings.Fields(Fold(query))
	if len(words) == 0 {
		return nil, true
	}
	t := fold(text)
	var out []Range
	for _, w := range words {
		k := t.find(w, startsWith)
		if k < 0 {
			return nil, false
		}
		if collect {
			out = append(out, t.span(k, w))
		}
	}
	return merge(out), true
}

// merge sorts ranges and joins those that overlap or touch.
func merge(ranges []Range) []Range {
	slices.SortFunc(ranges, func(a, b Range) int { return a.Start - b.Start })
	var out []Range
	for _, r := range ranges {
		if r.End <= r.Start {
			continue
		}
		if n := len(out); n > 0 && r.Start <= out[n-1].End {
			out[n-1].End = max(out[n-1].End, r.End)
			continue
		}
		out = append(out, r)
	}
	return out
}

// Segment is a run of a text, matched or not, as a highlighted label renders
// it.
type Segment struct {
	Text  string
	Match bool
}

// MatchSegments splits text at ranges, as MatchRanges returns them, into
// segments that alternate between unmatched and matched, in order and
// covering text: a label renders each with its own style. Ranges out of the
// text are clipped, and overlapping ones merged; no ranges give text as one
// unmatched segment, and an empty text none.
func MatchSegments(text string, ranges []Range) []Segment {
	clipped := make([]Range, 0, len(ranges))
	for _, r := range ranges {
		r.Start, r.End = max(r.Start, 0), min(r.End, len(text))
		clipped = append(clipped, r)
	}
	var out []Segment
	at := 0
	for _, r := range merge(clipped) {
		if r.Start > at {
			out = append(out, Segment{Text: text[at:r.Start]})
		}
		out = append(out, Segment{Text: text[r.Start:r.End], Match: true})
		at = r.End
	}
	if at < len(text) {
		out = append(out, Segment{Text: text[at:]})
	}
	return out
}
