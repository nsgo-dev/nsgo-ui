// Package timeinput is a headless, unstyled time-of-day field edited a
// segment at a time: the hour, the minute, the second and AM or PM, in the
// locale's order and hour cycle.
//
//	timeinput.Root{View: core.View{Label: "Alarm", Children: []core.Node{
//		timeinput.Segments{View: box, Segment: func(cx *core.Scope) core.Node {
//			return timeinput.Segment{View: core.View{...}} // StateOf(cx) reads it
//		}},
//	}}}
//
// It edits as dateinput does: each segment is a spin button and a Tab
// stop; digits fill the focused segment and move on once no digit could
// follow; Up and Down step it, wrapping (an empty one starts at its lowest
// or highest value), Page Up and Page Down by 2 hours or 15 minutes or
// seconds, Home and End to its bounds; Left and Right move between
// segments, mirrored in RTL; Backspace and Delete empty it, Backspace on
// an empty segment moving back; A and P set AM and PM; Mod+V pastes a
// whole time (13:04, 1:04 pm, the locale's own, as value/date.ParseTime
// reads it). Changes report the reasons dateinput's do; Details.Cancel
// keeps the value and the segments show it again.
//
// The value is a Value, empty until every segment is filled. A time before
// Min, after Max or Unavailable shows "invalid" and fails rangeUnderflow,
// rangeOverflow or badInput in a form, as does a partly filled time
// (badInput). The Root shows data-slot "timeinput" and "disabled",
// "readonly", "invalid", "focused" and "filled"; Segments
// "timeinput-segments"; each Segment "timeinput-segment", "type=hour" …
// "type=dayPeriod" or "type=literal", "placeholder", "focused",
// "disabled" and "invalid".
//
// Inside a field.Root the field names it and shows its validity; inside a
// form.Root it submits HH:mm (HH:mm:ss at Second) under Name. The Root
// registers a "timeinput" component with the active agent.Bridge exposing
// "value" (HH:mm or HH:mm:ss, "" when empty) and "segments", with the
// "setValue" (any text a paste reads) and "clear" actions.
//
// base.TimeField edits a time behind one hidden text field without a part
// or a spin button per segment, Page keys, Backspace moving back, pasting
// or bounds; until base has them, nsgo-ui keeps its own segments
// (internal/segment).
package timeinput

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/internal/segment"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Granularity is the finest segment the field shows.
type Granularity uint8

const (
	// Minute shows the hour and the minute.
	Minute Granularity = iota
	// Hour shows the hour alone.
	Hour
	// Second adds the second.
	Second
)

func (g Granularity) segment() segment.Granularity {
	switch g {
	case Hour:
		return segment.GranHour
	case Second:
		return segment.GranSecond
	}
	return segment.GranMinute
}

// Value is a time of day, or none: the zero Value is empty.
type Value struct {
	Time date.TimeOfDay
	// Set reports a time; false is empty.
	Set bool
}

// Of is the Value holding t.
func Of(t date.TimeOfDay) Value { return Value{Time: t, Set: true} }

// String writes v as HH:mm, or HH:mm:ss when it has seconds; "" when it is
// empty.
func (v Value) String() string {
	if !v.Set {
		return ""
	}
	return v.Time.String()
}

// Format writes v to g: HH:mm, or HH:mm:ss at Second; "" when it is empty.
func (v Value) Format(g Granularity) string {
	if !v.Set {
		return ""
	}
	return v.Time.ISO(g == Second)
}

// Parse reads a time typed in locale's way, as value/date.ParseTime does;
// HH:mm and HH:mm:ss too.
func Parse(text, locale string) (Value, bool) {
	text = strings.TrimSpace(text)
	if t, err := date.ParseTimeOfDay(text); err == nil {
		return Of(t), true
	}
	if t, ok := date.ParseTime(text, locale); ok {
		return Of(t), true
	}
	return Value{}, false
}

func seconds(t date.TimeOfDay) int { return t.Hour*3600 + t.Minute*60 + t.Second }

// SegmentType is what a segment holds.
type SegmentType = segment.Kind

// The segment types.
const (
	SegmentLiteral   = segment.Literal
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
	// Granularity is the finest segment shown: Minute (the default), Hour
	// or Second.
	Granularity Granularity
	// HourCycle is the clock's, date.H12 or date.H23 and so on; the
	// locale's (the user's own setting when Locale is empty) when empty.
	HourCycle date.HourCycle
	// Locale orders, writes and reads the segments, a BCP 47 tag;
	// i18n.Language(cx) when empty.
	Locale string
	// Min and Max bound the value: one outside is invalid. An empty bound
	// is open.
	Min, Max Value
	// Unavailable reports the times that cannot be picked: one is invalid.
	Unavailable func(date.TimeOfDay) bool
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
	norm := func(v Value) Value {
		if !v.Set {
			return Value{}
		}
		if g == Hour {
			v.Time.Minute = 0
		}
		if g != Second {
			v.Time.Second = 0
		}
		return v
	}
	var value func() Value
	if r.Value != nil {
		value = func() Value { return norm(r.Value()) }
	}
	_, out := segment.New(cx, segment.Options[Value]{
		Kind:          "timeinput",
		View:          r.View,
		Locale:        r.Locale,
		Granularity:   g.segment(),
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
			return segment.Value{Time: v.Time}, v.Set
		},
		FromValue: func(v segment.Value, set bool) Value {
			if !set {
				return Value{}
			}
			return norm(Of(v.Time))
		},
		Check: func(v Value) []primitive.ValidityKey {
			if !v.Set {
				return nil
			}
			var keys []primitive.ValidityKey
			if r.Min.Set && seconds(v.Time) < seconds(norm(r.Min).Time) {
				keys = append(keys, primitive.RangeUnderflow)
			}
			if r.Max.Set && seconds(v.Time) > seconds(norm(r.Max).Time) {
				keys = append(keys, primitive.RangeOverflow)
			}
			if r.Unavailable != nil && r.Unavailable(v.Time) {
				keys = append(keys, primitive.BadInput)
			}
			return keys
		},
		Parse: func(text, locale string) (Value, bool) {
			v, ok := Parse(text, locale)
			return norm(v), ok
		},
		String: func(v Value) string { return v.Format(g) },
	})
	return out
}

// Segments is the box holding a Segment for each segment and literal, in
// the locale's order. It shows data-slot "timeinput-segments" and the
// Root's states.
type Segments struct {
	View core.View
	// Segment returns each segment's part, a Segment, in its scope, where
	// StateOf reads it; a bare Segment when nil.
	Segment func(cx *core.Scope) core.Node
}

// Render implements core.Node.
func (s Segments) Render(cx *core.Scope) core.Node {
	f := segment.Of(cx, "timeinput", "Segments")
	return f.Segments(s.View, primitive.Slot("timeinput", "segments"), s.Segment,
		func(*core.Scope) core.Node { return Segment{} })
}

// Segment is one segment, a spin button, or the literal text between two,
// hidden from assistive technology. With no children it shows its text.
type Segment struct {
	View core.View
}

// Render implements core.Node.
func (s Segment) Render(cx *core.Scope) core.Node {
	return segment.Of(cx, "timeinput", "Segment").Segment(cx, s.View, primitive.Slot("timeinput", "segment"))
}

// StateOf returns what the segment cx renders in shows; call it inside
// Segments' Segment function.
func StateOf(cx *core.Scope) func() SegmentState { return segment.StateOf(cx, "timeinput") }
