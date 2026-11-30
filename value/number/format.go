package number

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FormatOptions are how FormatNumber writes a number and ParseNumber reads
// one.
type FormatOptions struct {
	// Decimals fixes the digits after the decimal separator; a negative
	// Decimals shows the shortest form that reads back as the same value,
	// up to MaxDecimals.
	Decimals int
	// Percent shows a fraction as hundredths, 0.25 as "25%", and
	// ParseNumber reads "25%" or "25" back as 0.25.
	Percent bool
	// NoGrouping leaves out the separators between the integer's groups.
	NoGrouping bool
	// Func, when set, writes the number instead, as "3 of 5 stars" for 3.
	// ParseNumber does not read it back.
	Func func(v float64) string
}

// PartType is what a part of a formatted number is.
type PartType string

const (
	PartMinusSign   PartType = "minusSign"
	PartInteger     PartType = "integer"
	PartGroup       PartType = "group"
	PartDecimal     PartType = "decimal"
	PartFraction    PartType = "fraction"
	PartPercentSign PartType = "percentSign"
	// PartLiteral is other text, as the space before a percent sign or
	// what FormatOptions.Func writes.
	PartLiteral PartType = "literal"
)

// Part is a piece of a formatted number, styled apart or rolled digit by
// digit as an odometer does.
type Part struct {
	Type  PartType
	Value string
}

// FormatNumber writes v as lang writes numbers, with its digits, separators,
// minus and percent sign: "1,234.5" in English and "1.234,5" in German for
// 1234.5 with Decimals -1. lang is a language as i18n.Language returns it;
// "" writes locale-neutrally, with ASCII digits, a "." and no grouping, as
// text read back by code is written. NaN and infinities are "".
func FormatNumber(v float64, lang string, opts FormatOptions) string {
	var b strings.Builder
	for _, p := range FormatParts(v, lang, opts) {
		b.WriteString(p.Value)
	}
	return b.String()
}

// FormatParts is FormatNumber split into its parts, in order; their values
// joined are FormatNumber's text. Func's text is one literal part.
func FormatParts(v float64, lang string, opts FormatOptions) []Part {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	if opts.Func != nil {
		if s := opts.Func(v); s != "" {
			return []Part{{PartLiteral, s}}
		}
		return nil
	}
	sym := symbolsOf(lang)
	if opts.Percent {
		v *= 100
	}
	var s string
	if opts.Decimals < 0 {
		s = strconv.FormatFloat(RoundTo(v, MaxDecimals), 'f', -1, 64)
	} else {
		s = strconv.FormatFloat(v, 'f', min(opts.Decimals, MaxDecimals), 64)
	}
	negative := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	if strings.Trim(s, "0.") == "" {
		negative = false
	}
	whole, frac, _ := strings.Cut(s, ".")

	var parts []Part
	if negative {
		parts = append(parts, Part{PartMinusSign, sym.minus})
	}
	if opts.Percent {
		parts = append(parts, affix(sym.percentPrefix)...)
	}
	parts = append(parts, groups(whole, sym, opts.NoGrouping)...)
	if frac != "" {
		parts = append(parts, Part{PartDecimal, sym.decimal}, Part{PartFraction, sym.localize(frac)})
	}
	if opts.Percent {
		parts = append(parts, affix(sym.percentSuffix)...)
	}
	return parts
}

// groups splits an integer's ASCII digits into lang's groups.
func groups(whole string, sym symbols, off bool) []Part {
	if off || sym.group == "" || len(whole) <= sym.primary {
		return []Part{{PartInteger, sym.localize(whole)}}
	}
	var rev []string
	rest := whole
	size := sym.primary
	for len(rest) > size {
		rev = append(rev, rest[len(rest)-size:])
		rest = rest[:len(rest)-size]
		size = sym.secondary
	}
	rev = append(rev, rest)
	var parts []Part
	for i := len(rev) - 1; i >= 0; i-- {
		parts = append(parts, Part{PartInteger, sym.localize(rev[i])})
		if i > 0 {
			parts = append(parts, Part{PartGroup, sym.group})
		}
	}
	return parts
}

// affix splits a percent prefix or suffix into its sign and the spaces
// around it.
func affix(s string) []Part {
	var parts []Part
	for s != "" {
		r, _ := utf8.DecodeRuneInString(s)
		i := strings.IndexFunc(s, func(c rune) bool { return isSpace(c) != isSpace(r) })
		if i < 0 {
			i = len(s)
		}
		t := PartPercentSign
		if isSpace(r) {
			t = PartLiteral
		}
		parts = append(parts, Part{t, s[:i]})
		s = s[i:]
	}
	return parts
}

// localize writes ASCII digits as lang's.
func (s symbols) localize(ascii string) string {
	if s.digits[0] == '0' {
		return ascii
	}
	var b strings.Builder
	for _, r := range ascii {
		b.WriteRune(s.digits[r-'0'])
	}
	return b.String()
}

// FormatRange writes the range from lo to hi as lang writes numbers, with an
// en dash between them: "5–10", or "5% – 10%" where an end has more than
// digits. Equal ends are written once; an end that is NaN or infinite
// leaves the other alone.
func FormatRange(lo, hi float64, lang string, opts FormatOptions) string {
	a, b := FormatNumber(lo, lang, opts), FormatNumber(hi, lang, opts)
	switch {
	case a == "" || a == b:
		return b
	case b == "":
		return a
	}
	if opts.Percent || opts.Func != nil || lo < 0 || hi < 0 {
		return a + " – " + b
	}
	return a + "–" + b
}

func isSpace(r rune) bool { return unicode.IsSpace(r) || r == ' ' }
