package number

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// ParseNumber reads text as lang writes numbers, around spaces: digits of
// any script, lang's group and decimal separators and minus, a leading "+",
// and with Percent a percent sign, dividing by 100. "1.234,5" in German is
// 1234.5, and "٣٫٥" is 3.5. For lang "" it reads what FormatNumber writes
// for "", with an ASCII "-" or U+2212 minus. It reports false for anything
// else, an exponent, "Inf", a lone "-" or an empty text included.
func ParseNumber(text, lang string, opts FormatOptions) (float64, bool) {
	s, ok := normalize(text, lang, opts.Percent)
	if !ok || !strings.ContainsAny(s, "0123456789") || strings.HasSuffix(s, ",") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	if opts.Percent {
		v = RoundTo(v/100, MaxDecimals)
	}
	return v, true
}

// IsPartialNumber reports whether text could still become a number as the
// user types on, so a field can wait on a lone "-" instead of rejecting it:
// "", "-", "." and "1." are partial, "1-" and "a" are not. Every text
// ParseNumber reads is partial.
func IsPartialNumber(text, lang string, opts FormatOptions) bool {
	_, ok := normalize(text, lang, opts.Percent)
	return ok
}

// normalize rewrites text in strconv's syntax, reporting whether it is a
// number or the start of one.
func normalize(text, lang string, percent bool) (string, bool) {
	sym := symbolsOf(lang)
	s := strings.Map(func(r rune) rune {
		if isBidiMark(r) {
			return -1
		}
		return r
	}, text)
	s = strings.TrimFunc(s, isSpace)
	if percent {
		for _, sign := range []string{"%", "٪", "％", "﹪"} {
			if t, ok := strings.CutSuffix(s, sign); ok {
				s = t
				break
			}
			if t, ok := strings.CutPrefix(s, sign); ok {
				s = t
				break
			}
		}
		s = strings.TrimFunc(s, isSpace)
	}

	var b strings.Builder
	b.Grow(len(s))
	minus := strings.Map(func(r rune) rune {
		if isBidiMark(r) {
			return -1
		}
		return r
	}, sym.minus)
	switch {
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	case strings.HasPrefix(s, "-"):
		s = s[1:]
		b.WriteByte('-')
	case strings.HasPrefix(s, "−"):
		s = s[len("−"):]
		b.WriteByte('-')
	case minus != "" && strings.HasPrefix(s, minus):
		s = s[len(minus):]
		b.WriteByte('-')
	}
	if percent && b.Len() > 0 {
		// A minus written before the percent sign, as "-%25".
		for _, sign := range []string{"%", "٪"} {
			if t, ok := strings.CutPrefix(s, sign); ok {
				s = t
				break
			}
		}
	}

	digits, decimal, grouped := 0, false, false
	for s != "" {
		r, size := utf8.DecodeRuneInString(s)
		d, ok := digitValue(r)
		if lang == "" && (r < '0' || r > '9') {
			ok = false
		}
		switch {
		case ok:
			b.WriteByte(byte('0' + d))
			digits++
			grouped = false
		case !decimal && !grouped && isDecimal(s, sym, lang):
			size = decimalLen(s, sym)
			b.WriteByte('.')
			decimal = true
		case lang != "" && !decimal && digits > 0 && !grouped && isGroup(r, sym):
			grouped = true
		default:
			return "", false
		}
		s = s[size:]
	}
	if grouped {
		// A group separator typed last, as "1," on the way to "1,000":
		// partial, not yet a number.
		b.WriteByte(',')
	}
	return b.String(), true
}

// isDecimal reports whether s starts with a decimal separator: lang's, the
// Arabic one, or for a language a "." or "," that is not its group
// separator.
func isDecimal(s string, sym symbols, lang string) bool {
	if lang == "" {
		return strings.HasPrefix(s, ".")
	}
	if strings.HasPrefix(s, sym.decimal) || strings.HasPrefix(s, "٫") {
		return true
	}
	for _, sep := range []string{".", ","} {
		if strings.HasPrefix(s, sep) && sym.group != sep {
			return true
		}
	}
	return false
}

func decimalLen(s string, sym symbols) int {
	if strings.HasPrefix(s, sym.decimal) {
		return len(sym.decimal)
	}
	if strings.HasPrefix(s, "٫") {
		return len("٫")
	}
	return 1
}

// isGroup reports whether r separates groups: lang's separator, any space
// where that is a space, an apostrophe where that is one, or the Arabic
// separator.
func isGroup(r rune, sym symbols) bool {
	g, _ := utf8.DecodeRuneInString(sym.group)
	switch {
	case r == g, r == '٬':
		return true
	case isSpace(g):
		return isSpace(r)
	case g == '’' || g == '\'':
		return r == '’' || r == '\''
	}
	return false
}

func isBidiMark(r rune) bool {
	return r == '‎' || r == '‏' || r == '؜' || r >= '‪' && r <= '‮' || r >= '⁦' && r <= '⁩'
}
