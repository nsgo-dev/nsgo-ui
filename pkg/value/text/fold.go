package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Fold returns s lowercased with diacritics removed ("Crème Brûlée" is
// "creme brulee"), the form matching compares: precomposed Latin letters fold
// to their base letters, ligatures such as "ß" and "æ" spell out, and
// combining marks are dropped.
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteString(foldRune(r))
	}
	return b.String()
}

func foldRune(r rune) string {
	r = unicode.ToLower(r)
	if f, ok := foldRunes[r]; ok {
		return f
	}
	return string(r)
}

// folded is a text folded with Fold, keeping for each of its runes the byte
// range of the original text it came from.
type folded struct {
	text  string
	runes []foldedRune
}

type foldedRune struct {
	r rune
	// at is the rune's byte offset in the folded text.
	at int
	// start and end are the original bytes it came from, with the
	// combining marks that followed them.
	start, end int
}

func fold(s string) folded {
	var b strings.Builder
	b.Grow(len(s))
	runes := make([]foldedRune, 0, len(s))
	for i, r := range s {
		size := utf8.RuneLen(r)
		if size < 0 {
			size = 1
		}
		if unicode.Is(unicode.Mn, r) {
			// A dropped mark belongs to the letter before it.
			for k := len(runes) - 1; k >= 0 && runes[k].end == i; k-- {
				runes[k].end = i + size
			}
			continue
		}
		for _, fr := range foldRune(r) {
			runes = append(runes, foldedRune{r: fr, at: b.Len(), start: i, end: i + size})
			b.WriteRune(fr)
		}
	}
	return folded{text: b.String(), runes: runes}
}

// wordStart reports whether rune k of f starts a word: the first rune, or
// one after a rune that is neither a letter nor a digit.
func (f folded) wordStart(k int) bool {
	return k == 0 || !isWordRune(f.runes[k-1].r)
}

// original maps folded runes [from, to) to the original text's bytes.
func (f folded) original(from, to int) Range {
	return Range{Start: f.runes[from].start, End: f.runes[to-1].end}
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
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

// find returns the first rune of f where folded word w starts, at a word
// start if wordStart, or -1.
func (f folded) find(w string, wordStart bool) int {
	for k := range f.runes {
		if strings.HasPrefix(f.text[f.runes[k].at:], w) && (!wordStart || f.wordStart(k)) {
			return k
		}
	}
	return -1
}

// span returns the original bytes of folded word w found at rune k.
func (f folded) span(k int, w string) Range {
	end := k
	for end < len(f.runes) && f.runes[end].at < f.runes[k].at+len(w) {
		end++
	}
	return f.original(k, end)
}
