// Package datelink joins a calendar.Root to the datepicker.Root it is
// placed in: the calendar shows and picks the picker's value, and tells it
// the start of a range picked halfway.
package datelink

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
)

// Link is what a date picker gives the calendar in its content.
type Link struct {
	// Range picks a start and an end, else one date.
	Range bool
	// Value is the picker's value, tracked.
	Value func() []date.ISODate
	// Pick asks the picker to take v, picked for reason, and reports
	// whether it did.
	Pick func(v []date.ISODate, reason behavior.Reason) bool
	// Start hears the start of a range picked halfway, the zero date once
	// the range is done or dropped.
	Start func(d date.ISODate)
	// Open reports, tracked, whether the picker is open: a calendar drops
	// the start of a range picked halfway as it closes.
	Open func() bool
	// Min, Max and Unavailable are the picker's bounds, for a calendar
	// that sets none of its own.
	Min, Max    date.ISODate
	Unavailable func(date.ISODate) bool
}

// Key provides the Link.
var Key = core.NewKey[*Link]("nsgo-ui/datelink", nil)
