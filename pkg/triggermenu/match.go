package triggermenu

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
)

// Match is a trigger and the query typed after it, before the caret.
type Match struct {
	// Trigger is the index of the trigger in Root.Triggers.
	Trigger int
	// Char is the trigger's Char.
	Char string
	// Start is where the match starts in the text, in UTF-16 units: the
	// trigger's first character, or where a continued match (AfterContinue)
	// takes up after the text inserted before it.
	Start int
	// End is the caret, where the query ends, in UTF-16 units.
	End int
	// Query is the text between the trigger and the caret.
	Query string
	// Continued reports a match that follows an insertion of
	// AfterContinue, with no trigger character of its own.
	Continued bool
}

// continued is where a match of AfterContinue takes up: trigger's items
// for the text typed from start. start is -1 when there is none.
type continued struct {
	trigger int
	start   int
}

// find returns the match the caret at caret (UTF-16 units) is in, the
// trigger closest before it whose query is valid; a continued match comes
// first.
func find(triggers []Trigger, text string, caret int, cont continued) (Match, bool) {
	if caret < 0 || caret > core.UTF16Len(text) {
		return Match{}, false
	}
	before := text[:core.UTF16Offset(text, caret)]
	if cont.start >= 0 && cont.trigger < len(triggers) && cont.start <= caret {
		at := core.UTF16Offset(text, cont.start)
		if q := before[at:]; triggers[cont.trigger].valid(q) {
			return Match{Trigger: cont.trigger, Char: triggers[cont.trigger].Char, Start: cont.start, End: caret, Query: q, Continued: true}, true
		}
	}
	best, found := Match{}, false
	for i, t := range triggers {
		if t.Char == "" {
			continue
		}
		at, ok := t.last(before)
		if !ok {
			continue
		}
		q := before[at+len(t.Char):]
		if !t.valid(q) {
			continue
		}
		start := core.UTF16Len(before[:at])
		if !found || start > best.Start {
			best, found = Match{Trigger: i, Char: t.Char, Start: start, End: caret, Query: q}, true
		}
	}
	return best, found
}

// last returns the byte offset of the last occurrence of the trigger in
// before that starts where Boundary allows.
func (t Trigger) last(before string) (int, bool) {
	end := len(before)
	for end > 0 {
		at := strings.LastIndex(before[:end], t.Char)
		if at < 0 {
			return 0, false
		}
		if t.boundary(before[:at]) {
			return at, true
		}
		end = at
	}
	return 0, false
}

// boundary reports whether the trigger may start after prefix.
func (t Trigger) boundary(prefix string) bool {
	if prefix == "" {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(prefix)
	switch t.Boundary {
	case BoundaryStart:
		return false
	case BoundaryLine:
		return r == '\n'
	case BoundaryAny:
		return true
	}
	return wordBreak(r)
}

// wordBreak reports whether a trigger may start after r: a space, a
// punctuation mark or symbol, or a character of a script written without
// spaces between words (Han, Hiragana, Katakana, Thai, ...), where every
// character may end a word.
func wordBreak(r rune) bool {
	switch {
	case unicode.IsSpace(r), unicode.IsPunct(r), unicode.IsSymbol(r):
		return true
	case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar):
		return true
	}
	return false
}

// valid reports whether q may be the query of a match of the trigger: no
// line break, no space at its start, no more spaces than Spaces allows,
// each other character allowed by Pattern and no longer than MaxLength.
func (t Trigger) valid(q string) bool {
	if q == "" {
		return true
	}
	if t.MaxLength > 0 && utf8.RuneCountInString(q) > t.MaxLength {
		return false
	}
	first, _ := utf8.DecodeRuneInString(q)
	if unicode.IsSpace(first) {
		return false
	}
	spaces := 0
	for _, r := range q {
		switch {
		case r == '\n' || r == '\r':
			return false
		case unicode.IsSpace(r):
			spaces++
			if t.Spaces != SpacesAny && spaces > t.Spaces {
				return false
			}
		case t.Pattern != nil && !t.Pattern.MatchString(string(r)):
			return false
		}
	}
	return true
}

// mapOffset follows UTF-16 offset at from text old to next, an edit between
// them: an offset before the edit stays, one after it moves by the edit's
// length, and one inside what the edit replaced is -1, as is -1 itself.
func mapOffset(at int, old, next string) int {
	if at < 0 || old == next {
		return at
	}
	start, oldEnd, newEnd := diff(old, next)
	switch {
	case at < start:
		return at
	case at >= oldEnd:
		return at + newEnd - oldEnd
	}
	return -1
}

// mapEnd is mapOffset for an offset that ends text before it, as where a
// continued match or a command's arguments start: text inserted right at
// it goes after it.
func mapEnd(at int, old, next string) int {
	if at < 0 || old == next {
		return at
	}
	if start, oldEnd, _ := diff(old, next); start == oldEnd && at == start {
		return at
	}
	return mapOffset(at, old, next)
}

// diff returns the edit from old to next in UTF-16 units: where it starts,
// and where it ends in old and in next.
func diff(old, next string) (start, oldEnd, newEnd int) {
	p := 0
	for p < len(old) && p < len(next) && old[p] == next[p] {
		p++
	}
	q := 0
	for q < len(old)-p && q < len(next)-p && old[len(old)-1-q] == next[len(next)-1-q] {
		q++
	}
	for p > 0 && p < len(old) && !utf8.RuneStart(old[p]) {
		p--
	}
	for q > 0 && !utf8.RuneStart(old[len(old)-q]) {
		q--
	}
	start = core.UTF16Len(old[:p])
	return start, core.UTF16Len(old[:len(old)-q]), core.UTF16Len(next[:len(next)-q])
}

// slice returns text between UTF-16 offsets from and to.
func slice(text string, from, to int) string {
	return text[core.UTF16Offset(text, from):core.UTF16Offset(text, to)]
}

// splice replaces text between UTF-16 offsets from and to with s.
func splice(text string, from, to int, s string) string {
	return text[:core.UTF16Offset(text, from)] + s + text[core.UTF16Offset(text, to):]
}
