package date

import (
	"fmt"
	"strconv"
	"time"
)

// ISODate is a calendar date with no time or time zone, in the proleptic
// Gregorian calendar, written YYYY-MM-DD. The zero ISODate is no date: it
// is not valid and String writes "".
type ISODate struct {
	Year  int
	Month time.Month
	Day   int
}

// New returns the date of year, month and day, and whether it exists:
// New(2026, time.February, 30) is not a date.
func New(year int, month time.Month, day int) (ISODate, bool) {
	d := ISODate{year, month, day}
	return d, d.IsValid()
}

// FromTime returns the date t falls on in its location.
func FromTime(t time.Time) ISODate {
	y, m, d := t.Date()
	return ISODate{y, m, d}
}

// ParseISO reads a date written YYYY-MM-DD, as String writes it.
func ParseISO(s string) (ISODate, error) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return ISODate{}, fmt.Errorf("date: %q is not YYYY-MM-DD", s)
	}
	y, ey := strconv.Atoi(s[:4])
	m, em := strconv.Atoi(s[5:7])
	d, ed := strconv.Atoi(s[8:])
	if ey != nil || em != nil || ed != nil || s[0] == '+' || s[0] == '-' || s[5] == '+' || s[8] == '+' {
		return ISODate{}, fmt.Errorf("date: %q is not YYYY-MM-DD", s)
	}
	date, ok := New(y, time.Month(m), d)
	if !ok {
		return ISODate{}, fmt.Errorf("date: %s is not a date", s)
	}
	return date, nil
}

// IsValidISO reports whether s is a date written YYYY-MM-DD.
func IsValidISO(s string) bool {
	_, err := ParseISO(s)
	return err == nil
}

// MustParseISO is ParseISO for dates known to be valid, such as constants;
// it panics on any other text.
func MustParseISO(s string) ISODate {
	d, err := ParseISO(s)
	if err != nil {
		panic(err)
	}
	return d
}

// IsValid reports whether d is a date of the years 0 through 9999 that
// YYYY-MM-DD can write.
func (d ISODate) IsValid() bool {
	return d.Year >= 0 && d.Year <= 9999 && d.Month >= time.January && d.Month <= time.December &&
		d.Day >= 1 && d.Day <= DaysInMonth(d.Year, d.Month)
}

// IsZero reports whether d is the zero ISODate, no date.
func (d ISODate) IsZero() bool { return d == ISODate{} }

// String writes d as YYYY-MM-DD, "" for the zero ISODate.
func (d ISODate) String() string {
	if d.IsZero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// Time returns midnight of d in loc, UTC when loc is nil.
func (d ISODate) Time(loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, loc)
}

// Compare returns -1, 0 or 1 as d is before, the same as or after o.
func (d ISODate) Compare(o ISODate) int {
	switch {
	case d.Year != o.Year:
		return cmp(d.Year, o.Year)
	case d.Month != o.Month:
		return cmp(int(d.Month), int(o.Month))
	}
	return cmp(d.Day, o.Day)
}

// Before reports whether d is before o.
func (d ISODate) Before(o ISODate) bool { return d.Compare(o) < 0 }

// After reports whether d is after o.
func (d ISODate) After(o ISODate) bool { return d.Compare(o) > 0 }

func cmp(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// noon is d at noon UTC, away from any day boundary.
func (d ISODate) noon() time.Time { return time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC) }

// DaysInMonth returns the number of days in month of year: 29 for February
// of a leap year.
func DaysInMonth(year int, month time.Month) int {
	switch month {
	case time.February:
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			return 29
		}
		return 28
	case time.April, time.June, time.September, time.November:
		return 30
	}
	return 31
}

// AddDays returns the date n days after d, before it for a negative n.
func AddDays(d ISODate, n int) ISODate { return fromDays(d.days() + n) }

// days is the number of days from 1970-01-01 to d, in the proleptic
// Gregorian calendar (Howard Hinnant's days_from_civil).
func (d ISODate) days() int {
	y, m := d.Year, int(d.Month)
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + d.Day - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// fromDays is the date n days after 1970-01-01.
func fromDays(n int) ISODate {
	n += 719468
	era := floorDiv(n, 146097)
	doe := n - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	day := doy - (153*mp+2)/5 + 1
	m := mp + 3
	if m > 12 {
		m -= 12
	}
	y := yoe + era*400
	if m <= 2 {
		y++
	}
	return ISODate{y, time.Month(m), day}
}

// AddMonths returns the date n months after d, its day clamped to the
// month's last: January 31 plus one month is February 28, or 29.
func AddMonths(d ISODate, n int) ISODate {
	m := d.Year*12 + int(d.Month) - 1 + n
	y, mon := floorDiv(m, 12), time.Month(m-floorDiv(m, 12)*12+1)
	return ISODate{y, mon, min(d.Day, DaysInMonth(y, mon))}
}

// AddYears returns the date n years after d; February 29 becomes
// February 28 in a year that has none.
func AddYears(d ISODate, n int) ISODate { return AddMonths(d, 12*n) }

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// DaysBetween returns the number of days from a to b, negative when b is
// before a.
func DaysBetween(a, b ISODate) int {
	return b.days() - a.days()
}

// Weekday returns the day of the week of d.
func Weekday(d ISODate) time.Weekday {
	// 1970-01-01 was a Thursday.
	return time.Weekday((d.days()%7 + 7 + 4) % 7)
}

// StartOfWeek returns the first day of the week d falls in, weeks starting
// on weekStartsOn (FirstDayOfWeek gives a locale's).
func StartOfWeek(d ISODate, weekStartsOn time.Weekday) ISODate {
	return AddDays(d, -((int(Weekday(d)) - int(weekStartsOn) + 7) % 7))
}

// EndOfWeek returns the last day of the week d falls in, weeks starting on
// weekStartsOn.
func EndOfWeek(d ISODate, weekStartsOn time.Weekday) ISODate {
	return AddDays(StartOfWeek(d, weekStartsOn), 6)
}

// StartOfMonth returns the first day of d's month.
func StartOfMonth(d ISODate) ISODate { return ISODate{d.Year, d.Month, 1} }

// EndOfMonth returns the last day of d's month.
func EndOfMonth(d ISODate) ISODate { return ISODate{d.Year, d.Month, DaysInMonth(d.Year, d.Month)} }

// ClampDate returns d moved into [lo, hi]; a zero bound is open. A hi
// before lo collapses the range to lo.
func ClampDate(d, lo, hi ISODate) ISODate {
	if !hi.IsZero() && d.After(hi) {
		d = hi
	}
	if !lo.IsZero() && d.Before(lo) {
		d = lo
	}
	return d
}

// IsSameMonth reports whether a and b fall in the same month of the same
// year.
func IsSameMonth(a, b ISODate) bool { return a.Year == b.Year && a.Month == b.Month }

// IsSameDay reports whether a and b are the same date.
func IsSameDay(a, b ISODate) bool { return a == b }

// MonthGrid returns the weeks of a calendar showing the month of d, each
// starting on weekStartsOn, with the days of the months around it filling
// the first and last weeks. With fixedWeeks, as calendars usually want so
// their height does not jump, it always returns 6 weeks; otherwise 4 to 6,
// as many as the month spans.
func MonthGrid(d ISODate, weekStartsOn time.Weekday, fixedWeeks bool) [][7]ISODate {
	first := StartOfWeek(StartOfMonth(d), weekStartsOn)
	weeks := 6
	if !fixedWeeks {
		weeks = (DaysBetween(first, EndOfMonth(d)) + 7) / 7
	}
	grid := make([][7]ISODate, weeks)
	day := first
	for w := range grid {
		for i := range grid[w] {
			grid[w][i] = day
			day = AddDays(day, 1)
		}
	}
	return grid
}

// Today returns the date it is now in timeZone, an IANA name such as
// "Asia/Shanghai"; "" is the local time zone and "UTC" is UTC.
func Today(timeZone string) (ISODate, error) {
	loc := time.Local
	if timeZone != "" {
		var err error
		if loc, err = time.LoadLocation(timeZone); err != nil {
			return ISODate{}, err
		}
	}
	return FromTime(now().In(loc)), nil
}

// now is time.Now, which tests replace.
var now = time.Now
