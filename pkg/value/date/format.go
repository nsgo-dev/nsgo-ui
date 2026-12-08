package date

import (
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo/i18n"
)

// Style is how long FormatDate writes a date, as CLDR's patterns have it.
type Style = i18n.Style

const (
	// Short is numeric: "11/25/26".
	Short = i18n.ShortStyle
	// Medium abbreviates the month: "Nov 25, 2026".
	Medium = i18n.MediumStyle
	// Long writes the month out: "November 25, 2026".
	Long = i18n.LongStyle
	// Full adds the weekday: "Wednesday, November 25, 2026".
	Full = i18n.FullStyle
)

// FormatOptions are how FormatDate writes a date: by Style, or by the date
// fields of a CLDR skeleton, which the locale puts in its own order and
// form: "yMMMd", "yMMMMEEEEd", "MMMMy" (a month), "MMMd", "yMd". Neither
// is Medium.
type FormatOptions struct {
	Style    Style
	Skeleton string
}

func (o FormatOptions) i18n() i18n.DateOptions {
	if o.Skeleton != "" {
		return i18n.DateOptions{Skeleton: o.Skeleton}
	}
	if o.Style == i18n.NoStyle {
		return i18n.DateOptions{Date: Medium}
	}
	return i18n.DateOptions{Date: o.Style}
}

// FormatDate writes d the way locale does, in its digits and names, by
// CLDR's data: "Nov 25, 2026" in English, "2026年11月25日" in Chinese.
// Locale "" writes YYYY-MM-DD whatever the options.
func FormatDate(d ISODate, locale string, o FormatOptions) string {
	if locale == "" {
		return d.String()
	}
	return i18n.FormatDate(locale, d.noon(), o.i18n())
}

// PartType is what a part of a written date is.
type PartType string

const (
	PartYear    PartType = "year"
	PartMonth   PartType = "month"
	PartDay     PartType = "day"
	PartWeekday PartType = "weekday"
	// PartLiteral is the text between fields: separators, spaces and words
	// such as the "de" of "25 de nov. de 2026".
	PartLiteral PartType = "literal"
)

// Part is a piece of a written date, of FormatDateToParts or DatePattern.
type Part struct {
	Type  PartType
	Value string
}

// FormatDateToParts writes d as FormatDate does, split into typed parts
// to style or announce separately, by i18n.FormatDateToParts; their values
// joined are FormatDate's text.
func FormatDateToParts(d ISODate, locale string, o FormatOptions) []Part {
	if locale == "" {
		return isoParts(fmtNum(d.Year, 4), fmtNum(int(d.Month), 2), fmtNum(d.Day, 2))
	}
	var parts []Part
	for _, p := range i18n.FormatDateToParts(locale, d.noon(), o.i18n()) {
		t := partType(p.Field)
		if n := len(parts); n > 0 && t == PartLiteral && parts[n-1].Type == PartLiteral {
			parts[n-1].Value += p.Value
			continue
		}
		parts = append(parts, Part{t, p.Value})
	}
	return parts
}

// partType is the PartType of a date field; others, such as an era, are
// literal.
func partType(f i18n.DateField) PartType {
	switch f {
	case i18n.YearField:
		return PartYear
	case i18n.MonthField:
		return PartMonth
	case i18n.DayField:
		return PartDay
	case i18n.WeekdayField:
		return PartWeekday
	}
	return PartLiteral
}

func isoParts(y, m, d string) []Part {
	return []Part{{PartYear, y}, {PartLiteral, "-"}, {PartMonth, m}, {PartLiteral, "-"}, {PartDay, d}}
}

func fmtNum(n, width int) string {
	s := []byte(strings.Repeat("0", width))
	for i := width - 1; i >= 0 && n > 0; i-- {
		s[i] = byte('0' + n%10)
		n /= 10
	}
	return string(s)
}

// RangeSeparator is what FormatDateRange writes between a range's ends.
const RangeSeparator = " – "

// FormatDateRange writes the dates from start to end as FormatDate does,
// writing once what both ends share where the locale writes the month as a
// word: "Nov 25 – 28, 2026", "Nov 25 – Dec 2, 2026". Numeric dates, and
// ends in different years, are written in full: "11/25/2026 – 11/28/2026".
func FormatDateRange(start, end ISODate, locale string, o FormatOptions) string {
	if start == end {
		return FormatDate(start, locale, o)
	}
	full := FormatDate(start, locale, o) + RangeSeparator + FormatDate(end, locale, o)
	if locale == "" || start.Year != end.Year {
		return full
	}
	a, b := FormatDateToParts(start, locale, o), FormatDateToParts(end, locale, o)
	if len(a) != len(b) {
		return full
	}
	first, last, worded := -1, -1, false
	for i := range a {
		if a[i].Type != b[i].Type {
			return full
		}
		// The month is a word, or marked by one: "Nov", "11月".
		if a[i].Type == PartMonth && (strings.IndexFunc(a[i].Value, unicode.IsLetter) >= 0 ||
			i+1 < len(a) && unicode.IsLetter(firstRune(a[i+1].Value))) {
			worded = true
		}
		// The day and weekday are written for both ends even when they
		// match, as in "Nov 25 – Dec 25".
		if a[i].Value != b[i].Value || a[i].Type == PartDay || a[i].Type == PartWeekday {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if !worded || first < 0 {
		return full
	}
	// What is shared but holds no field joins the parts written twice.
	if !hasField(a[:first]) {
		first = 0
	}
	if !hasField(a[last+1:]) {
		last = len(a) - 1
	}
	// A period after the day, "25. November", is written for both ends.
	dot := ""
	if last+1 < len(a) && a[last].Type == PartDay && strings.HasPrefix(a[last+1].Value, ".") {
		dot = "."
	}
	var s strings.Builder
	write := func(parts []Part) {
		for _, p := range parts {
			s.WriteString(p.Value)
		}
	}
	write(a[:first])
	write(a[first : last+1])
	s.WriteString(dot + RangeSeparator)
	write(b[first : last+1])
	write(a[last+1:])
	return s.String()
}

func hasField(parts []Part) bool {
	for _, p := range parts {
		if p.Type != PartLiteral {
			return true
		}
	}
	return false
}
