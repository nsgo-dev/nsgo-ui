// Package segment is the segmented date and time field dateinput and
// timeinput share: the segments in a locale's order, the editing of each
// (digits, steps, clearing, AM and PM), and the Root and Segment parts.
package segment

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/i18n"
)

// Kind is what a segment holds.
type Kind uint8

const (
	Literal Kind = iota
	Year
	Month
	Day
	Hour
	Minute
	Second
	Period
	kinds
)

// String is the segment's type as its data state and agents name it.
func (k Kind) String() string {
	return [...]string{"literal", "year", "month", "day", "hour", "minute", "second", "dayPeriod"}[k]
}

// Name names the segment for assistive technology.
func (k Kind) Name() string {
	return [...]string{"", "Year", "Month", "Day", "Hour", "Minute", "Second", "AM/PM"}[k]
}

// Granularity is the finest segment shown.
type Granularity uint8

const (
	// GranDay shows no time.
	GranDay Granularity = iota
	GranHour
	GranMinute
	GranSecond
)

// Piece is a segment of a layout, with a literal's text.
type Piece struct {
	Kind Kind
	Text string
}

// Layout returns the segments of a date (hasDate) and a time to g in
// locale's order and words, by CLDR's skeletons through nsgo's i18n, with
// the hours in cycle. Locale "" lays out YYYY-MM-DD HH:mm:ss.
func Layout(locale string, hasDate bool, g Granularity, cycle date.HourCycle) []Piece {
	if locale == "" {
		return isoLayout(hasDate, g)
	}
	skeleton := ""
	if hasDate {
		skeleton = "yMd"
	}
	switch g {
	case GranHour:
		skeleton += "j"
	case GranMinute:
		skeleton += "jm"
	case GranSecond:
		skeleton += "jms"
	}
	if g != GranDay && cycle != "" && !strings.Contains(locale, "-hc-") {
		if strings.Contains(locale, "-u-") {
			locale += "-hc-" + string(cycle)
		} else {
			locale += "-u-hc-" + string(cycle)
		}
	}
	at := time.Date(2026, time.November, 25, 13, 4, 5, 0, time.UTC)
	var out []Piece
	for _, p := range i18n.FormatDateToParts(locale, at, i18n.DateOptions{Skeleton: skeleton}) {
		k := Literal
		switch p.Field {
		case i18n.YearField:
			k = Year
		case i18n.MonthField:
			k = Month
		case i18n.DayField:
			k = Day
		case i18n.HourField:
			k = Hour
		case i18n.MinuteField:
			k = Minute
		case i18n.SecondField:
			k = Second
		case i18n.DayPeriodField:
			k = Period
		case i18n.LiteralField:
		default:
			continue
		}
		if k == Literal {
			if n := len(out); n > 0 && out[n-1].Kind == Literal {
				out[n-1].Text += p.Value
				continue
			}
			out = append(out, Piece{Kind: Literal, Text: p.Value})
			continue
		}
		out = append(out, Piece{Kind: k})
	}
	if !complete(out, hasDate, g) {
		return isoLayout(hasDate, g)
	}
	return out
}

// complete reports whether pieces hold every segment hasDate and g ask for.
func complete(pieces []Piece, hasDate bool, g Granularity) bool {
	var has [kinds]bool
	for _, p := range pieces {
		has[p.Kind] = true
	}
	need := []Kind{}
	if hasDate {
		need = append(need, Year, Month, Day)
	}
	for k, min := range map[Kind]Granularity{Hour: GranHour, Minute: GranMinute, Second: GranSecond} {
		if g >= min {
			need = append(need, k)
		}
	}
	for _, k := range need {
		if !has[k] {
			return false
		}
	}
	return true
}

func isoLayout(hasDate bool, g Granularity) []Piece {
	var out []Piece
	if hasDate {
		out = append(out, Piece{Kind: Year}, Piece{Text: "-"}, Piece{Kind: Month}, Piece{Text: "-"}, Piece{Kind: Day})
	}
	if g == GranDay {
		return out
	}
	if hasDate {
		out = append(out, Piece{Text: " "})
	}
	out = append(out, Piece{Kind: Hour})
	if g >= GranMinute {
		out = append(out, Piece{Text: ":"}, Piece{Kind: Minute})
	}
	if g >= GranSecond {
		out = append(out, Piece{Text: ":"}, Piece{Kind: Second})
	}
	return out
}

// Value is what the segments hold together: a date and a time of day.
type Value struct {
	Date date.ISODate
	Time date.TimeOfDay
}

// Fields are the segments' values, -1 for an empty one: the hour as the
// clock shows it, the period 0 for AM and 1 for PM.
type Fields [kinds]int

// Empty is fields with every segment empty.
func Empty() Fields {
	var f Fields
	for i := range f {
		f[i] = -1
	}
	return f
}

// Editor edits the segments of a layout.
type Editor struct {
	Pieces []Piece
	Cycle  date.HourCycle
	F      Fields
	// typed is the digits typed into the segment typedKind so far.
	typed     int
	typedN    int
	typedKind Kind
}

// NewEditor returns an editor of pieces with every segment empty.
func NewEditor(pieces []Piece, cycle date.HourCycle) Editor {
	return Editor{Pieces: pieces, Cycle: cycle, F: Empty()}
}

// Has reports whether the layout has a segment of kind k.
func (e *Editor) Has(k Kind) bool {
	for _, p := range e.Pieces {
		if p.Kind == k {
			return true
		}
	}
	return false
}

// twelve reports a clock with AM and PM.
func (e *Editor) twelve() bool { return e.Cycle.Is12Hour() }

// Bounds returns the values segment k takes, the day's by the month and
// year held (31 days, and February's 29, while they are empty).
func (e *Editor) Bounds(k Kind) (lo, hi int) {
	switch k {
	case Year:
		return 1, 9999
	case Month:
		return 1, 12
	case Day:
		y, m := e.F[Year], e.F[Month]
		if m < 1 {
			return 1, 31
		}
		if y < 1 {
			y = 2000
		}
		return 1, date.DaysInMonth(y, time.Month(m))
	case Hour:
		switch e.Cycle {
		case date.H11:
			return 0, 11
		case date.H12:
			return 1, 12
		case date.H24:
			return 1, 24
		}
		return 0, 23
	case Minute, Second:
		return 0, 59
	case Period:
		return 0, 1
	}
	return 0, 0
}

// LargeStep is how far Page Up and Page Down step segment k.
func LargeStep(k Kind) int {
	switch k {
	case Year:
		return 5
	case Month, Hour:
		return 2
	case Day:
		return 7
	case Minute, Second:
		return 15
	}
	return 1
}

// Complete reports whether every segment is filled.
func (e *Editor) Complete() bool {
	for _, p := range e.Pieces {
		if p.Kind != Literal && e.F[p.Kind] < 0 {
			return false
		}
	}
	return true
}

// Blank reports whether every segment is empty.
func (e *Editor) Blank() bool {
	for _, p := range e.Pieces {
		if p.Kind != Literal && e.F[p.Kind] >= 0 {
			return false
		}
	}
	return true
}

// Value returns the value the complete segments hold; the date is zero
// without date segments.
func (e *Editor) Value() Value {
	var v Value
	if e.Has(Year) {
		v.Date, _ = date.New(e.F[Year], time.Month(e.F[Month]), e.F[Day])
	}
	if e.Has(Hour) {
		v.Time.Hour = e.hour24()
		v.Time.Minute = max(e.F[Minute], 0)
		v.Time.Second = max(e.F[Second], 0)
	}
	return v
}

func (e *Editor) hour24() int {
	h := e.F[Hour]
	if e.twelve() {
		return date.HourFrom(h, e.F[Period] == 1, e.Cycle)
	}
	return date.HourFrom(h, false, e.Cycle)
}

// Set fills the segments with v.
func (e *Editor) Set(v Value) {
	e.F = Empty()
	e.typedN = 0
	if e.Has(Year) {
		e.F[Year], e.F[Month], e.F[Day] = v.Date.Year, int(v.Date.Month), v.Date.Day
	}
	if e.Has(Hour) {
		h, pm := date.DisplayHour(v.Time.Hour, e.Cycle)
		e.F[Hour] = h
		if e.twelve() {
			e.F[Period] = 0
			if pm {
				e.F[Period] = 1
			}
		}
		if e.Has(Minute) {
			e.F[Minute] = v.Time.Minute
		}
		if e.Has(Second) {
			e.F[Second] = v.Time.Second
		}
	}
}

// Clear empties every segment.
func (e *Editor) Clear() {
	e.F = Empty()
	e.typedN = 0
}

// clampDay keeps the day within its month.
func (e *Editor) clampDay() {
	if _, hi := e.Bounds(Day); e.F[Day] > hi {
		e.F[Day] = hi
	}
}

// put sets segment k to v.
func (e *Editor) put(k Kind, v int) {
	e.F[k] = v
	if k == Year || k == Month {
		e.clampDay()
	}
}

// Step moves segment k by delta, wrapping within its bounds (the year
// stops at its own). An empty segment takes from, the placeholder's value.
func (e *Editor) Step(k Kind, delta, from int) {
	e.typedN = 0
	lo, hi := e.Bounds(k)
	v := e.F[k]
	if v < 0 {
		e.put(k, min(max(from, lo), hi))
		return
	}
	if k == Year {
		e.put(k, min(max(v+delta, lo), hi))
		return
	}
	span := hi - lo + 1
	e.put(k, ((v-lo+delta)%span+span)%span+lo)
}

// SetTo sets segment k to v, within its bounds.
func (e *Editor) SetTo(k Kind, v int) {
	e.typedN = 0
	lo, hi := e.Bounds(k)
	e.put(k, min(max(v, lo), hi))
}

// Digit types d into segment k and reports whether the segment is done,
// the focus moving on: when no digit could follow.
func (e *Editor) Digit(k Kind, d int) (done bool) {
	if k == Period || k == Literal {
		return false
	}
	lo, hi := e.Bounds(k)
	digits := 2
	if k == Year {
		digits = 4
	}
	n, count := d, 1
	if e.typedN > 0 && e.typedKind == k {
		n, count = e.typed*10+d, e.typedN+1
		if n > hi {
			n, count = d, 1
		}
	}
	e.typed, e.typedN, e.typedKind = n, count, k
	if n >= lo {
		e.put(k, n)
	} else {
		// A leading 0: wait for the next digit.
		e.F[k] = -1
	}
	if count >= digits || n*10 > hi {
		e.typedN = 0
		if n < lo {
			e.F[k] = lo
		}
		return true
	}
	return false
}

// Erase empties segment k and reports whether it held a value.
func (e *Editor) Erase(k Kind) bool {
	e.typedN = 0
	if e.F[k] < 0 {
		return false
	}
	e.F[k] = -1
	return true
}

// SetPeriod sets AM or PM, and reports whether the clock has them.
func (e *Editor) SetPeriod(pm bool) bool {
	if !e.twelve() || !e.Has(Period) {
		return false
	}
	e.typedN = 0
	e.F[Period] = 0
	if pm {
		e.F[Period] = 1
	}
	return true
}

// Pending reports a year being typed, which holds no value until its
// fourth digit or the focus leaves it.
func (e *Editor) Pending() bool { return e.typedN > 0 && e.typedKind == Year }

// EndTyping forgets the digits typed, as the focus leaves a segment.
func (e *Editor) EndTyping() { e.typedN = 0 }

// Text writes segment k as it shows, in locale's digits and day period
// names, and whether it is empty, showing its placeholder.
func (e *Editor) Text(k Kind, locale string) (string, bool) {
	v := e.F[k]
	if v < 0 {
		return Placeholder(k), true
	}
	switch k {
	case Period:
		return PeriodName(v == 1, locale), false
	case Year:
		return date.LocalizeDigits(fmt.Sprintf("%04d", v), locale), false
	}
	return date.LocalizeDigits(fmt.Sprintf("%02d", v), locale), false
}

// Placeholder is what an empty segment shows.
func Placeholder(k Kind) string {
	switch k {
	case Year:
		return "yyyy"
	case Month:
		return "mm"
	case Day:
		return "dd"
	case Period:
		return "AM"
	}
	return "––"
}

// PeriodName names AM or PM as locale does.
func PeriodName(pm bool, locale string) string {
	if locale != "" {
		h := 1
		if pm {
			h = 13
		}
		at := time.Date(2026, time.January, 1, h, 0, 0, 0, time.UTC)
		for _, p := range i18n.FormatDateToParts(locale+hcSuffix(locale), at, i18n.DateOptions{Skeleton: "jm"}) {
			if p.Field == i18n.DayPeriodField {
				return p.Value
			}
		}
	}
	if pm {
		return "PM"
	}
	return "AM"
}

// hcSuffix asks for a 12-hour clock, so a day period is written.
func hcSuffix(locale string) string {
	switch {
	case strings.Contains(locale, "-hc-"):
		return ""
	case strings.Contains(locale, "-u-"):
		return "-hc-h12"
	}
	return "-u-hc-h12"
}
