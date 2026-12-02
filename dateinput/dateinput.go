// Package dateinput is a headless, unstyled date field edited a segment at
// a time: the year, the month and the day in the locale's order, and with
// a finer Granularity the hour, the minute, the second and AM or PM.
//
//	dateinput.Root{View: core.View{Label: "Birthday", Children: []core.Node{
//		dateinput.Segments{View: box, Segment: func(cx *core.Scope) core.Node {
//			return dateinput.Segment{View: core.View{...}} // StateOf(cx) reads it
//		}},
//	}}}
//
// Segments lays out a Segment for each segment and for the literal text
// between them ("/", ".", ", "), in the order and words of Locale; a
// Segment with no children shows its text, the placeholder ("mm", "dd",
// "yyyy", "––") while it is empty.
//
// Each segment is a spin button and a Tab stop. Typing digits fills the
// focused segment and moves on once no digit could follow ("1" waits in a
// month, "3" moves on); Up and Down step it, wrapping within its bounds
// (an empty one starts at the Placeholder's or its lowest or highest
// value), Page Up and Page Down by a larger step (5 years, 2 months, 7
// days, 2 hours, 15 minutes or seconds), Home and End to its bounds; Left
// and Right move between segments, mirrored in RTL; Backspace and Delete
// empty it, and Backspace on an empty segment moves back; A and P set AM
// and PM; Mod+V pastes a whole date (ISO, the locale's digits, month
// names, two-digit years, as value/date.ParseDate reads them). A day past
// its month's end follows the month and the year down.
//
// The value is a Value, its zero empty: it holds a date once every
// segment is filled, and turns empty as one is emptied. Changes report
// behavior.ReasonInputChange for digits, Backspace, Delete, A and P,
// behavior.ReasonStepKey for the arrows, Page and Home/End keys,
// behavior.ReasonPaste for a paste, behavior.ReasonIncrementPress and
// ReasonDecrementPress for assistive technology's increment and
// decrement, behavior.ReasonImperative for a Controller or an agent and
// behavior.ReasonReset for a form reset; Details.Cancel keeps the value
// and the segments show it again.
//
// A date before Min, after Max or Unavailable shows "invalid" at once and
// fails rangeUnderflow, rangeOverflow or badInput in a form, as does a
// partly filled date (badInput). The Root shows data-slot "dateinput" and
// "disabled", "readonly", "invalid", "focused" and "filled"; Segments
// "dateinput-segments" with the same states; each Segment
// "dateinput-segment", "type=year" … "type=dayPeriod" or "type=literal",
// "placeholder", "focused", "disabled" and "invalid".
//
// Inside a field.Root the field names it and shows its validity; inside a
// form.Root it submits Value.Format under Name. The Root registers a
// "dateinput" component with the active agent.Bridge exposing "value"
// (YYYY-MM-DD, with THH:mm or THH:mm:ss at a finer Granularity, "" when
// empty) and "segments", with the "setValue" (any text a paste reads) and
// "clear" actions.
//
// base.TimeField edits a time a segment at a time behind one hidden text
// field, with no date segments and no part per segment; until base has
// them, nsgo-ui keeps its own segments (internal/segment).
package dateinput

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/internal/segment"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Granularity is the finest segment the field shows.
type Granularity uint8

const (
	// Day shows the date alone.
	Day Granularity = iota
	// Hour adds the hour (and AM or PM on a 12-hour clock).
	Hour
	// Minute adds the minute.
	Minute
	// Second adds the second.
	Second
)

// Value is a date with, at Granularity Hour and finer, a time of day. The
// zero Value is empty.
type Value struct {
	Date date.ISODate
	Time date.TimeOfDay
}

// IsZero reports an empty value.
func (v Value) IsZero() bool { return v.Date.IsZero() }

// String writes v as YYYY-MM-DD, with THH:mm (THH:mm:ss with seconds) when
// it has a time; "" when it is empty.
func (v Value) String() string {
	switch {
	case v.IsZero():
		return ""
	case v.Time == (date.TimeOfDay{}):
		return v.Date.String()
	}
	return v.Date.String() + "T" + v.Time.String()
}

// Format writes v to g: YYYY-MM-DD, YYYY-MM-DDTHH:mm or
// YYYY-MM-DDTHH:mm:ss; "" when it is empty.
func (v Value) Format(g Granularity) string {
	switch {
	case v.IsZero():
		return ""
	case g == Day:
		return v.Date.String()
	}
	return v.Date.String() + "T" + v.Time.ISO(g == Second)
}

// Compare returns -1, 0 or 1 as v is before, the same as or after o.
func (v Value) Compare(o Value) int {
	if c := v.Date.Compare(o.Date); c != 0 {
		return c
	}
	a := v.Time.Hour*3600 + v.Time.Minute*60 + v.Time.Second
	b := o.Time.Hour*3600 + o.Time.Minute*60 + o.Time.Second
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// ParseValue reads YYYY-MM-DD, with THH:mm or THH:mm:ss (or a space for
// the T).
func ParseValue(s string) (Value, error) {
	s = strings.TrimSpace(s)
	ds, ts, hasTime := strings.Cut(strings.Replace(s, " ", "T", 1), "T")
	d, err := date.ParseISO(ds)
	if err != nil {
		return Value{}, fmt.Errorf("want YYYY-MM-DD[THH:mm[:ss]], got %q", s)
	}
	v := Value{Date: d}
	if hasTime {
		t, err := date.ParseTimeOfDay(ts)
		if err != nil {
			return Value{}, fmt.Errorf("want YYYY-MM-DD[THH:mm[:ss]], got %q", s)
		}
		v.Time = t
	}
	return v, nil
}

// Parse reads a date typed in locale's way, as value/date.ParseDate does,
// followed at a finer Granularity by a time as value/date.ParseTime reads
// it; YYYY-MM-DDTHH:mm:ss too. Two-digit years fall within the century
// around reference.
func Parse(text, locale string, reference date.ISODate) (Value, bool) {
	text = strings.TrimSpace(text)
	if v, err := ParseValue(text); err == nil {
		return v, true
	}
	if d, ok := date.ParseDate(text, locale, reference); ok {
		return Value{Date: d}, true
	}
	// A date and a time: the time follows the last separator after which
	// it reads.
	for i := len(text) - 1; i > 0; i-- {
		if c := text[i]; c != ' ' && c != ',' && c != 'T' {
			continue
		}
		ds := strings.TrimRight(strings.TrimSpace(text[:i]), ",")
		ts := strings.TrimSpace(text[i+1:])
		d, ok := date.ParseDate(ds, locale, reference)
		if !ok {
			continue
		}
		if t, ok := date.ParseTime(ts, locale); ok {
			return Value{Date: d, Time: t}, true
		}
	}
	return Value{}, false
}

// SegmentType is what a segment holds.
type SegmentType = segment.Kind

// The segment types.
const (
	SegmentLiteral   = segment.Literal
	SegmentYear      = segment.Year
	SegmentMonth     = segment.Month
	SegmentDay       = segment.Day
	SegmentHour      = segment.Hour
	SegmentMinute    = segment.Minute
	SegmentSecond    = segment.Second
	SegmentDayPeriod = segment.Period
)

// SegmentState is what a segment shows: its type, its text (the
// placeholder while empty), whether it is empty and focused.
type SegmentState = segment.State

// Root owns the value. Its View is the group holding the Segments;
// View.Label names it (the enclosing field's label when empty) and
// View.Disabled disables every segment.
type Root struct {
	View core.View
	// Value makes the value controlled; OnValueChange must store it.
	Value func() Value
	// DefaultValue is the initial value when Value is nil.
	DefaultValue Value
	// OnValueChange runs before each change; Details.Cancel keeps the
	// value.
	OnValueChange func(value Value, details *primitive.Details)
	// OnValueCommit reports each change once it is applied.
	OnValueCommit func(value Value, details *primitive.Details)
	// Granularity is the finest segment shown: Day, Hour, Minute or
	// Second.
	Granularity Granularity
	// HourCycle is the clock's, date.H12 or date.H23 and so on; the
	// locale's (the user's own setting when Locale is empty) when empty.
	HourCycle date.HourCycle
	// Locale orders, writes and reads the segments, a BCP 47 tag;
	// i18n.Language(cx) when empty.
	Locale string
	// Min and Max bound the value: one outside is invalid. A zero bound is
	// open.
	Min, Max Value
	// Unavailable reports the dates that cannot be picked: one is invalid.
	Unavailable func(date.ISODate) bool
	// Placeholder is the date an empty year, month or day steps from;
	// today when zero.
	Placeholder date.ISODate
	// ReadOnly keeps the segments focusable but stops a person or an agent
	// from changing the value.
	ReadOnly func() bool
	// Controller, when set, reads and sets the value from outside.
	Controller *primitive.StateController[Value]
	// Name is what an enclosing form.Root submits the value under; empty
	// takes the enclosing field.Root's Name.
	Name string
}

// Render implements core.Node.
func (r Root) Render(cx *core.Scope) core.Node {
	g := r.Granularity
	today := r.Placeholder
	if today.IsZero() {
		today = date.FromTime(cx.WallTime())
	}
	norm := func(v Value) Value {
		if v.IsZero() {
			return Value{}
		}
		if g == Day {
			v.Time = date.TimeOfDay{}
		}
		if g < Minute {
			v.Time.Minute = 0
		}
		if g < Second {
			v.Time.Second = 0
		}
		return v
	}
	var value func() Value
	if r.Value != nil {
		value = func() Value { return norm(r.Value()) }
	}
	_, out := segment.New(cx, segment.Options[Value]{
		Kind:          "dateinput",
		View:          r.View,
		Locale:        r.Locale,
		HasDate:       true,
		Granularity:   segment.Granularity(g),
		HourCycle:     r.HourCycle,
		Value:         value,
		Default:       norm(r.DefaultValue),
		OnValueChange: r.OnValueChange,
		OnValueCommit: r.OnValueCommit,
		Controller:    r.Controller,
		Name:          r.Name,
		ReadOnly:      r.ReadOnly,
		Equal:         func(a, b Value) bool { return a == b },
		ToValue: func(v Value) (segment.Value, bool) {
			return segment.Value{Date: v.Date, Time: v.Time}, !v.IsZero()
		},
		FromValue: func(v segment.Value, set bool) Value {
			if !set {
				return Value{}
			}
			return norm(Value{Date: v.Date, Time: v.Time})
		},
		Check: func(v Value) []primitive.ValidityKey {
			if v.IsZero() {
				return nil
			}
			var keys []primitive.ValidityKey
			if !r.Min.IsZero() && v.Compare(norm(r.Min)) < 0 {
				keys = append(keys, primitive.RangeUnderflow)
			}
			if !r.Max.IsZero() && v.Compare(norm(r.Max)) > 0 {
				keys = append(keys, primitive.RangeOverflow)
			}
			if r.Unavailable != nil && r.Unavailable(v.Date) {
				keys = append(keys, primitive.BadInput)
			}
			return keys
		},
		Parse: func(text, locale string) (Value, bool) {
			v, ok := Parse(text, locale, today)
			return norm(v), ok
		},
		String:      func(v Value) string { return v.Format(g) },
		Placeholder: func() segment.Value { return segment.Value{Date: today} },
	})
	return out
}

// Segments is the box holding a Segment for each segment and literal, in
// the locale's order. It shows data-slot "dateinput-segments" and the
// Root's states.
type Segments struct {
	View core.View
	// Segment returns each segment's part, a Segment, in its scope, where
	// StateOf reads it; a bare Segment when nil.
	Segment func(cx *core.Scope) core.Node
}

// Render implements core.Node.
func (s Segments) Render(cx *core.Scope) core.Node {
	f := segment.Of(cx, "dateinput", "Segments")
	return f.Segments(s.View, primitive.Slot("dateinput", "segments"), s.Segment,
		func(*core.Scope) core.Node { return Segment{} })
}

// Segment is one segment, a spin button, or the literal text between two,
// hidden from assistive technology. With no children it shows its text.
type Segment struct {
	View core.View
}

// Render implements core.Node.
func (s Segment) Render(cx *core.Scope) core.Node {
	return segment.Of(cx, "dateinput", "Segment").Segment(cx, s.View, primitive.Slot("dateinput", "segment"))
}

// StateOf returns what the segment cx renders in shows; call it inside
// Segments' Segment function.
func StateOf(cx *core.Scope) func() SegmentState { return segment.StateOf(cx, "dateinput") }

// FromTime is t's date and time of day in its location.
func FromTime(t time.Time) Value { return Value{Date: date.FromTime(t), Time: date.TimeOf(t)} }
