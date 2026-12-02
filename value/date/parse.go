package date

import (
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/nsgo-dev/nsgo/i18n"
)

// Pattern is how locale writes a date in digits, for date inputs: the order
// of its fields, what separates them and a placeholder and an example to
// show while it is empty.
type Pattern struct {
	// Fields is the order of the year, month and day: PartMonth, PartDay,
	// PartYear in American English.
	Fields [3]PartType
	// Separator is what comes between the first two fields: "/", ".",
	// ". ".
	Separator string
	// Parts are the fields, as "YYYY", "MM" and "DD", and the literals
	// around them, a date input's segments.
	Parts []Part
	// Placeholder is Parts joined: "MM/DD/YYYY", "DD.MM.YYYY".
	Placeholder string
	// Example is a date written so, in the locale's digits: "11/25/2026".
	Example string
}

var isoPattern = func() Pattern {
	parts := isoParts("YYYY", "MM", "DD")
	return Pattern{Fields: [3]PartType{PartYear, PartMonth, PartDay}, Separator: "-", Parts: parts,
		Placeholder: "YYYY-MM-DD", Example: "2026-11-25"}
}()

var patterns sync.Map // locale → Pattern

// DatePattern returns how locale writes a date in digits, by the parts
// i18n.FormatDateToParts gives for CLDR's yMd skeleton. "" is YYYY-MM-DD, as is a locale whose
// numeric dates have no year, month and day to read.
func DatePattern(locale string) Pattern {
	if locale == "" {
		return isoPattern
	}
	if p, ok := patterns.Load(locale); ok {
		return p.(Pattern)
	}
	p := derivePattern(locale)
	patterns.Store(locale, p)
	return p
}

func derivePattern(locale string) Pattern {
	// 2026-11-25: each field's number differs from the others'.
	t := time.Date(2026, time.November, 25, 12, 0, 0, 0, time.UTC)
	o := i18n.DateOptions{Skeleton: "yMd"}
	p := Pattern{Example: i18n.FormatDate(locale, t, o)}
	n := 0
	for _, dp := range i18n.FormatDateToParts(locale, t, o) {
		var part Part
		switch partType(dp.Field) {
		case PartYear:
			part = Part{PartYear, "YYYY"}
		case PartMonth:
			part = Part{PartMonth, "MM"}
		case PartDay:
			part = Part{PartDay, "DD"}
		default:
			lit := stripMarks(dp.Value)
			if lit == "" {
				continue
			}
			if n == 1 && p.Separator == "" {
				p.Separator = lit
			}
			if k := len(p.Parts); k > 0 && p.Parts[k-1].Type == PartLiteral {
				p.Parts[k-1].Value += lit
			} else {
				p.Parts = append(p.Parts, Part{PartLiteral, lit})
			}
			continue
		}
		if n == 3 {
			return isoPattern
		}
		p.Fields[n] = part.Type
		n++
		p.Parts = append(p.Parts, part)
	}
	if n != 3 || p.Fields[0] == p.Fields[1] || p.Fields[1] == p.Fields[2] || p.Fields[0] == p.Fields[2] {
		return isoPattern
	}
	var b strings.Builder
	for _, part := range p.Parts {
		b.WriteString(part.Value)
	}
	p.Placeholder = b.String()
	return p
}

// stripMarks removes the bidirectional marks right-to-left locales write
// around separators.
func stripMarks(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '‎', '‏', '؜', '⁦', '⁧', '⁨', '⁩':
			return -1
		}
		return r
	}, s)
}

// number reads a run of digits, ASCII or of digits.
func number(s string, digits [10]rune) (int, bool) {
	n := 0
	for _, r := range s {
		v, ok := digitValue(r, digits)
		if !ok {
			return 0, false
		}
		n = n*10 + v
	}
	return n, s != ""
}

// TwoDigitYearPast is how many years before the reference year a two-digit
// year may be: ParseDate reads it in the 100 years from 80 years before
// the reference year to 19 after, so "26" is 2026 and "60" is 1960 in 2026.
const TwoDigitYearPast = 80

// ParseDate reads a date typed in locale's way: YYYY-MM-DD; its numeric
// order ("11/25/2026" in English, "25.11.2026" in German), with any
// separators; or a month name, wide or abbreviated, in the locale or in
// English, with the day and year ("Nov 25 2026", "25. November",
// "2026年11月25日"). Weekday names are ignored. A date without a year takes
// reference's, a two-digit year falls in the 100 years around reference's
// (TwoDigitYearPast), and a year of four digits leading the text reads as
// year-month-day in any locale. A zero reference is today in the local
// time zone. It reports false for text that is not a date, such as
// "2/30".
func ParseDate(text, locale string, reference ISODate) (ISODate, bool) {
	text = strings.TrimSpace(text)
	if d, err := ParseISO(text); err == nil {
		return d, true
	}
	if reference.IsZero() {
		reference, _ = Today("")
	}
	folded, month := findMonth(strings.ToLower(text), locale)

	type num struct{ v, digits int }
	var nums []num
	dg := digitsOf(locale)
	var run string
	for _, t := range tokens(folded) {
		if kindOf([]rune(t)[0]) != tokenDigits {
			continue
		}
		v, ok := number(t, dg)
		if !ok {
			return ISODate{}, false
		}
		nums = append(nums, num{v, len([]rune(t))})
		run = t
	}
	order := DatePattern(locale).Fields
	if n := len([]rune(run)); month == 0 && len(nums) == 1 && (n == 6 || n == 8) {
		// Digits alone, in the locale's order: two each for the month and
		// the day, and the year's two or four, which lead in any locale
		// when four digits make a year.
		r := []rune(run)
		if n == 8 && order[0] != PartYear {
			if y, _ := number(string(r[:4]), dg); y > 1231 {
				order = [3]PartType{PartYear, PartMonth, PartDay}
			}
		}
		nums = nums[:0]
		for _, f := range order {
			w := 2
			if f == PartYear {
				w = n - 4
			}
			v, _ := number(string(r[:w]), dg)
			nums = append(nums, num{v, w})
			r = r[w:]
		}
	}
	var y, m, d, yDigits int
	switch {
	case month > 0 && len(nums) == 1:
		m, d, yDigits = month, nums[0].v, 0
	case month > 0 && len(nums) == 2:
		m = month
		dayFirst := true
		switch {
		case nums[0].digits > 2 || nums[0].v > 31:
			dayFirst = false
		case nums[1].digits > 2 || nums[1].v > 31:
		default:
			dayFirst = indexOf(order, PartDay) < indexOf(order, PartYear)
		}
		if dayFirst {
			d, y, yDigits = nums[0].v, nums[1].v, nums[1].digits
		} else {
			y, yDigits, d = nums[0].v, nums[0].digits, nums[1].v
		}
	case month == 0 && len(nums) == 3:
		if nums[0].digits > 2 {
			order = [3]PartType{PartYear, PartMonth, PartDay}
		}
		for i, f := range order {
			switch f {
			case PartYear:
				y, yDigits = nums[i].v, nums[i].digits
			case PartMonth:
				m = nums[i].v
			case PartDay:
				d = nums[i].v
			}
		}
	case month == 0 && len(nums) == 2:
		if nums[0].digits > 2 || nums[1].digits > 2 {
			return ISODate{}, false
		}
		if indexOf(order, PartMonth) < indexOf(order, PartDay) {
			m, d = nums[0].v, nums[1].v
		} else {
			d, m = nums[0].v, nums[1].v
		}
	default:
		return ISODate{}, false
	}
	switch {
	case yDigits == 0:
		y = reference.Year
	case yDigits <= 2:
		y = windowYear(y, reference.Year)
	}
	return New(y, time.Month(m), d)
}

// windowYear places a two-digit year in the 100 years from TwoDigitYearPast
// years before ref.
func windowYear(yy, ref int) int {
	base := ref - TwoDigitYearPast
	y := base - base%100 + yy
	if y < base {
		y += 100
	}
	return y
}

func indexOf(order [3]PartType, t PartType) int {
	for i, f := range order {
		if f == t {
			return i
		}
	}
	return -1
}

// findMonth finds a month name in lower-cased text: the longest of
// locale's and English names written in full, else a word starting one
// name only. It returns text with the name taken out, its periods spaces,
// and the month, 0 for none.
func findMonth(text, locale string) (string, int) {
	text = strings.ReplaceAll(text, ".", " ")
	var full []string // index i is month i%12+1
	for _, loc := range []string{locale, "en"} {
		if loc == "" {
			continue
		}
		for _, names := range [][12]string{MonthNames(loc, Wide), MonthNames(loc, Abbreviated), formatMonthNames(loc, Wide), formatMonthNames(loc, Abbreviated)} {
			prefix := monthPrefix(loc)
			for _, n := range names {
				full = append(full, strings.TrimSpace(strings.ReplaceAll(strings.ToLower(prefix+n), ".", " ")))
			}
		}
	}
	best, at, month := "", -1, 0
	for i, name := range full {
		if len(name) <= len(best) || strings.IndexFunc(name, unicode.IsLetter) < 0 && !strings.ContainsFunc(name, isIdeograph) {
			continue
		}
		if j := indexWord(text, name); j >= 0 {
			best, at, month = name, j, i%12+1
		}
	}
	if at >= 0 {
		return text[:at] + " " + text[at+len(best):], month
	}
	// A word of three letters or more starting one month's name.
	for _, t := range tokens(text) {
		if kindOf([]rune(t)[0]) != tokenWord || len([]rune(t)) < 3 {
			continue
		}
		found := 0
		for i, name := range full {
			if strings.HasPrefix(name, t) {
				if found != 0 && found != i%12+1 {
					found = -1
					break
				}
				found = i%12 + 1
			}
		}
		if found > 0 {
			return strings.Replace(text, t, " ", 1), found
		}
	}
	return text, 0
}

func isIdeograph(r rune) bool { return kindOf(r) == tokenIdeograph }

// indexWord returns where name stands in text as a whole word, not inside
// a longer one, or -1.
func indexWord(text, name string) int {
	for off := 0; off <= len(text); {
		j := strings.Index(text[off:], name)
		if j < 0 {
			return -1
		}
		j += off
		before, after := lastRune(text[:j]), firstRune(text[j+len(name):])
		if !continues(before, firstRune(name)) && !continues(after, lastRune(name)) {
			return j
		}
		off = j + 1
	}
	return -1
}

// continues reports whether r next to edge joins it in one word or number.
func continues(r, edge rune) bool {
	switch {
	case r == 0:
		return false
	case unicode.IsDigit(r):
		return unicode.IsDigit(edge)
	case unicode.IsLetter(r) && !isIdeograph(r):
		return unicode.IsLetter(edge) && !isIdeograph(edge)
	}
	return false
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func lastRune(s string) rune {
	r := []rune(s)
	if len(r) == 0 {
		return 0
	}
	return r[len(r)-1]
}

// formatMonthNames returns the names of the months in locale as a date
// writes them, by i18n.MonthNames, which differ from those standing alone
// in some locales: "ноября", not "ноябрь".
func formatMonthNames(locale string, width Width) [12]string {
	var names [12]string
	copy(names[:], i18n.MonthNames(locale, width.i18n(), i18n.FormatContext))
	return names
}

// monthPrefix returns the letters a date writes against a month's name,
// as Hebrew's ב in "25 בנובמבר", or "".
func monthPrefix(locale string) string {
	parts := FormatDateToParts(ISODate{2026, time.November, 25}, locale, FormatOptions{Style: Long})
	for i, p := range parts {
		if p.Type == PartMonth && i > 0 && parts[i-1].Type == PartLiteral {
			lit := []rune(parts[i-1].Value)
			j := len(lit)
			for j > 0 && unicode.IsLetter(lit[j-1]) && !isIdeograph(lit[j-1]) {
				j--
			}
			return string(lit[j:])
		}
	}
	return ""
}
