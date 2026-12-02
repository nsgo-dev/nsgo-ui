package date

import (
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/oneo-me/nsgo-ui/internal/weekdata"
)

// FirstDayOfWeek returns the day weeks start on in locale, a BCP 47 tag
// such as "en-US", "de" or "ar-EG": what its -u-fw- extension sets, else
// its region's, given or likely, by CLDR's week data; Monday, as ISO 8601
// has it, for "" and for regions CLDR does not name. Pass the user's own
// setting, time.Weekday(i18n.Regional(cx).FirstDayOfWeek % 7), where the
// app reads it.
func FirstDayOfWeek(locale string) time.Weekday { return weekdata.FirstDay(locale) }

// Width is how long month and weekday names are.
type Width uint8

const (
	// Wide writes names in full: "November", "Wednesday".
	Wide Width = iota
	// Abbreviated shortens them: "Nov", "Wed".
	Abbreviated
	// Narrow is a letter or so, for calendar headings: "N", "W".
	Narrow
)

// skeleton is the CLDR skeleton writing a month (letter 'M') or weekday
// ('E') name of width w.
func (w Width) skeleton(letter byte) string {
	n := 4
	switch w {
	case Abbreviated:
		n = 3
	case Narrow:
		n = 5
	}
	return strings.Repeat(string(letter), n)
}

type namesKey struct {
	locale string
	width  Width
}

var monthNames, weekdayNames sync.Map // namesKey → [12]string, [7]string

// MonthNames returns the names of the months in locale as they stand alone,
// in a calendar's heading, January first. "" writes English names.
func MonthNames(locale string, width Width) [12]string {
	key := namesKey{locale, width}
	if v, ok := monthNames.Load(key); ok {
		return v.([12]string)
	}
	var names [12]string
	for i := range names {
		names[i] = i18n.FormatDate(locale, time.Date(2026, time.Month(i+1), 15, 12, 0, 0, 0, time.UTC),
			i18n.DateOptions{Skeleton: width.skeleton('M')})
	}
	monthNames.Store(key, names)
	return names
}

// WeekdayNames returns the names of the days of the week in locale as they
// stand alone, indexed by time.Weekday: Sunday first. Rotate them by
// FirstDayOfWeek for a calendar's columns. "" writes English names.
func WeekdayNames(locale string, width Width) [7]string {
	key := namesKey{locale, width}
	if v, ok := weekdayNames.Load(key); ok {
		return v.([7]string)
	}
	var names [7]string
	for i := range names {
		// 2026-11-22 is a Sunday.
		names[i] = i18n.FormatDate(locale, time.Date(2026, time.November, 22+i, 12, 0, 0, 0, time.UTC),
			i18n.DateOptions{Skeleton: width.skeleton('E')})
	}
	weekdayNames.Store(key, names)
	return names
}

var digitSets sync.Map // locale → [10]rune

// digitsOf returns the digits 0 through 9 locale writes numbers in, read
// off what i18n writes; ASCII for "".
func digitsOf(locale string) [10]rune {
	ascii := [10]rune{'0', '1', '2', '3', '4', '5', '6', '7', '8', '9'}
	if locale == "" {
		return ascii
	}
	if v, ok := digitSets.Load(locale); ok {
		return v.([10]rune)
	}
	var found []rune
	for _, r := range i18n.FormatInteger(locale, 1234567890) {
		if unicode.IsDigit(r) {
			found = append(found, r)
		}
	}
	digits := ascii
	if len(found) == 10 {
		copy(digits[1:], found[:9])
		digits[0] = found[9]
	}
	digitSets.Store(locale, digits)
	return digits
}

// digitValue returns the value of r, a digit of digits or an ASCII digit.
func digitValue(r rune, digits [10]rune) (int, bool) {
	if r >= '0' && r <= '9' {
		return int(r - '0'), true
	}
	for i, d := range digits {
		if r == d {
			return i, true
		}
	}
	if unicode.IsDigit(r) {
		// Another script's digit: its zero is the nearest digit run's start.
		z := r
		for z > 0 && unicode.IsDigit(z-1) && r-z < 9 {
			z--
		}
		return int(r - z), true
	}
	return 0, false
}

// localize writes the ASCII digits of s in digits.
func localize(s string, digits [10]rune) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return digits[r-'0']
		}
		return r
	}, s)
}

// tokenKind is what a token of formatted text is.
type tokenKind uint8

const (
	tokenOther tokenKind = iota
	tokenDigits
	tokenWord
	// tokenIdeograph is one Han or kana character, which run together
	// without spaces: 年, 月, 星, 期.
	tokenIdeograph
)

func kindOf(r rune) tokenKind {
	switch {
	case unicode.IsDigit(r):
		return tokenDigits
	case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana):
		return tokenIdeograph
	case unicode.IsLetter(r) || unicode.IsMark(r):
		return tokenWord
	}
	return tokenOther
}

// tokens splits s into runs of digits, of letters (with the period ending
// an abbreviation) and of other text; each ideograph is a token of its own.
func tokens(s string) []string {
	var out []string
	var cur strings.Builder
	last := tokenKind(255)
	for _, r := range s {
		k := kindOf(r)
		if last == tokenWord && (r == '.' || r == '\u05f3') {
			// The period of an abbreviation, "nov.", or Hebrew's geresh.
			k = tokenWord
		}
		if cur.Len() > 0 && (k != last || k == tokenIdeograph) {
			out = append(out, cur.String())
			cur.Reset()
		}
		cur.WriteRune(r)
		last = k
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// changed reports which tokens of a are not in a longest common
// subsequence of a and b.
func changed(a, b []string) []bool {
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	out := make([]bool, n)
	i, j := 0, 0
	for i < n {
		switch {
		case j < m && a[i] == b[j]:
			i++
			j++
		case j < m && lcs[i][j+1] >= lcs[i+1][j]:
			j++
		default:
			out[i] = true
			i++
		}
	}
	return out
}
