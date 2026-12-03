// Package datelink joins a calendar.Root to the datepicker.Root it is
// placed in: base.Calendar picks the base.DatePicker's value, and the
// calendar's agent actions and the start of a range it drops on Escape go
// to the picker.
package datelink

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Link is what a date picker gives the calendar in its content.
type Link struct {
	// Range picks a start and an end, else one date.
	Range bool
	// Value is the picker's value, tracked.
	Value func() []date.ISODate
	// Pick asks the picker to take v, picked by an agent or a Controller
	// for reason, and reports whether it did.
	Pick func(v []date.ISODate, reason behavior.Reason) bool
	// Dropped hears that the range started on d was dropped, as Escape
	// does, which base reports to no one.
	Dropped func(d date.ISODate)
	// Min, Max and Unavailable are the picker's bounds, for a calendar
	// that sets none of its own.
	Min, Max    date.ISODate
	Unavailable func(date.ISODate) bool
}

// Key provides the Link.
var Key = core.NewKey[*Link]("nsgo-ui/datelink", nil)
