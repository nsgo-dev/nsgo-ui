package calendar

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Matcher reports whether a day is unavailable: Root.Unavailable makes
// every day one of its matchers matches impossible to pick. Any function
// of a date is one; On, Between, DaysOfWeek, Before and After build the
// common ones.
type Matcher func(day date.ISODate) bool

// at is d as base's calendars hold days: midnight UTC.
func at(d date.ISODate) time.Time { return d.Time(time.UTC) }

// On matches the dates given.
func On(dates ...date.ISODate) Matcher {
	dates = slices.Clone(dates)
	return func(day date.ISODate) bool { return slices.Contains(dates, day) }
}

// Between matches the days from from to to, both included; a zero end is
// open.
func Between(from, to date.ISODate) Matcher {
	var lo, hi time.Time
	if !from.IsZero() {
		lo = at(from)
	}
	if !to.IsZero() {
		hi = at(to)
	}
	match := base.DatesBetween(lo, hi)
	return func(day date.ISODate) bool { return match(at(day)) }
}

// DaysOfWeek matches the days of the week given, as weekends.
func DaysOfWeek(days ...time.Weekday) Matcher {
	n := make([]int, len(days))
	for i, d := range days {
		n[i] = int(d)
	}
	match := base.DaysOfWeek(n...)
	return func(day date.ISODate) bool { return match(at(day)) }
}

// Before matches the days before d.
func Before(d date.ISODate) Matcher {
	match := base.DatesOutside(at(d), time.Time{})
	return func(day date.ISODate) bool { return match(at(day)) }
}

// After matches the days after d.
func After(d date.ISODate) Matcher {
	match := base.DatesOutside(time.Time{}, at(d))
	return func(day date.ISODate) bool { return match(at(day)) }
}
