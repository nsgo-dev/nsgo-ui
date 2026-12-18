package calendar

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
)

// Matcher reports whether a day is unavailable: Root.Unavailable makes
// every day one of its matchers matches impossible to pick. Any function
// of a date is one; On, Between, DaysOfWeek, Before and After build the
// common ones.
type Matcher func(day date.ISODate) bool

// On matches the dates given.
func On(dates ...date.ISODate) Matcher {
	dates = slices.Clone(dates)
	return func(day date.ISODate) bool { return slices.Contains(dates, day) }
}

// Between matches the days from from to to, both included; a zero end is
// open.
func Between(from, to date.ISODate) Matcher {
	return func(day date.ISODate) bool {
		return (from.IsZero() || !day.Before(from)) && (to.IsZero() || !day.After(to))
	}
}

// DaysOfWeek matches the days of the week given, as weekends.
func DaysOfWeek(days ...time.Weekday) Matcher {
	days = slices.Clone(days)
	return func(day date.ISODate) bool { return slices.Contains(days, date.Weekday(day)) }
}

// Before matches the days before d.
func Before(d date.ISODate) Matcher {
	return func(day date.ISODate) bool { return day.Before(d) }
}

// After matches the days after d.
func After(d date.ISODate) Matcher {
	return func(day date.ISODate) bool { return day.After(d) }
}
