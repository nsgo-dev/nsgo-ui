package number

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/i18n"
)

// symbols are how a language writes numbers, read off what i18n writes.
type symbols struct {
	// digits are the language's digits 0 through 9.
	digits [10]rune
	// decimal and group separate the fraction and the integer's groups;
	// group is "" for none.
	decimal, group string
	// primary is the size of the last group, secondary of the others.
	primary, secondary int
	// minus is written before a negative number.
	minus string
	// percentPrefix and percentSuffix surround a percentage's number.
	percentPrefix, percentSuffix string
}

// neutral writes ASCII digits, "." and "-", without grouping.
var neutral = symbols{
	digits:        [10]rune{'0', '1', '2', '3', '4', '5', '6', '7', '8', '9'},
	decimal:       ".",
	minus:         "-",
	percentSuffix: "%",
}

var cache sync.Map // lang → symbols

func symbolsOf(lang string) symbols {
	if lang == "" {
		return neutral
	}
	if s, ok := cache.Load(lang); ok {
		return s.(symbols)
	}
	s := derive(lang)
	cache.Store(lang, s)
	return s
}

// derive reads lang's symbols from numbers i18n writes; what it cannot read
// stays neutral.
func derive(lang string) symbols {
	s := neutral
	// "1234567890" gives the digits 1 through 9 and 0, and the groups.
	runs, seps := split(i18n.FormatInteger(lang, 1234567890))
	var digits []rune
	for _, r := range runs {
		digits = append(digits, []rune(r)...)
	}
	if len(digits) != 10 {
		return s
	}
	for i, r := range digits {
		s.digits[(i+1)%10] = r
	}
	if len(runs) > 1 && seps[0] != "" {
		s.group = seps[0]
		s.primary = utf8.RuneCountInString(runs[len(runs)-1])
		s.secondary = s.primary
		if len(runs) > 2 {
			s.secondary = utf8.RuneCountInString(runs[len(runs)-2])
		}
	}
	// "-1.5" gives the minus and the decimal separator.
	neg := i18n.FormatNumber(lang, -1.5)
	if i := strings.IndexRune(neg, s.digits[1]); i > 0 {
		s.minus = neg[:i]
		if _, seps := split(neg[i:]); len(seps) == 1 {
			s.decimal = seps[0]
		}
	}
	pct := i18n.FormatPercent(lang, 0.25)
	if i, j := strings.IndexRune(pct, s.digits[2]), strings.IndexRune(pct, s.digits[5]); i >= 0 && j > i {
		s.percentPrefix = pct[:i]
		s.percentSuffix = pct[j+utf8.RuneLen(s.digits[5]):]
	}
	return s
}

// split returns the runs of digits in s and the text between them.
func split(s string) (runs, seps []string) {
	var digit, other strings.Builder
	for _, r := range s {
		if unicode.IsDigit(r) {
			if other.Len() > 0 && digit.Len() == 0 && len(runs) > 0 {
				seps = append(seps, other.String())
				other.Reset()
			}
			digit.WriteRune(r)
			continue
		}
		if digit.Len() > 0 {
			runs = append(runs, digit.String())
			digit.Reset()
		}
		if len(runs) > 0 {
			other.WriteRune(r)
		}
	}
	if digit.Len() > 0 {
		runs = append(runs, digit.String())
	}
	return runs, seps
}

// digitValue returns the value of a decimal digit of any script. Unicode
// encodes each script's digits 0 through 9 in a row; rows of mathematical
// digits run on for several tens.
func digitValue(r rune) (int, bool) {
	if r >= '0' && r <= '9' {
		return int(r - '0'), true
	}
	if !unicode.IsDigit(r) {
		return 0, false
	}
	start := r
	for unicode.IsDigit(start - 1) {
		start--
	}
	return int(r-start) % 10, true
}
