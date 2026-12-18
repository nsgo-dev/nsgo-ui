// Package datepicker is a headless, unstyled date picker: text inputs the
// user types a date into, and a calendar in a popup or a sheet.
//
//	datepicker.Root{View: core.View{Label: "Check-in", Children: []core.Node{
//		datepicker.Input{View: core.Input{...}},
//		datepicker.Trigger{View: core.View{Label: "Choose date", Children: ...}},
//		datepicker.Clear{View: ...},
//		datepicker.Hint{View: ...},                    // "MM/DD/YYYY"
//		datepicker.Content{View: core.View{Children: []core.Node{
//			datepicker.Preset{Value: []date.ISODate{today}, View: ...},
//			calendar.Root{View: ..., Children: ...},   // picks the picker's value
//		}}},
//	}}}
//
// An Input shows its date in DateFormat, the locale's numeric order by
// default, and reads what the user types on Enter or as it loses the
// focus, in the app's locale: ISO dates, the locale's digits with or
// without separators, two-digit years and month names; text that does not
// read, or a date outside Min, Max or Unavailable, keeps the value and
// leaves the Input invalid (and badInput in a form) until it reads, and an
// emptied Input clears its date. Alt+Down in an Input opens the calendar.
// The Content is a dialog in a popup, or a sheet, that the focus moves
// into as it opens, and a calendar.Root in it picks the picker's value. A
// date picked closes the popup unless NoCloseOnSelect; a range closes once
// its end is picked, staying open after its start. The value is a
// []date.ISODate, as calendar's: one date, or in Range mode a start and an
// end; a Range picker has two Inputs, Index 0 for the start and 1 for the
// end, and holds an end typed alone until the other end reads.
//
// The value and the open state change with cancelable changes and their
// reasons and sources. Dismissible and NoDismissWhileIncomplete keep the
// popup open on Escape, presses outside and swipes (while a range has a
// start alone).
//
// Changes report behavior.ReasonSubmit for Enter in an Input,
// behavior.ReasonBlur as it loses the focus, ReasonClearPress for Clear,
// behavior.ReasonSelect for a Preset, behavior.ReasonItemPress for a day
// picked, behavior.ReasonImperative for a Controller or an agent and
// behavior.ReasonReset for a form reset; Details.Cancel keeps the value.
//
// The Root shows data-slot "datepicker" and "open" or "closed",
// "disabled", "readonly", "invalid" and "filled"; the parts show
// "datepicker-trigger" (with "popup-open"), "datepicker-hint",
// "datepicker-clear", "datepicker-content" (with "open" or "closed",
// "starting-style" and "ending-style", "side", "align" and
// "presentation=sheet") and "datepicker-preset" (with "selected"). An
// Input is a core.Input, which shows no data states: style it from the
// Root's.
//
// Inside a field.Root the field names it; inside a form.Root it submits
// the date, or a range as "start/end", under Name. Root registers a
// "datepicker" component with the active agent.Bridge exposing "value"
// (ISO dates), "open" and "mode", with the "setValue" (dates), "clear",
// "open", "close", "setOpen" and "toggle" actions.
package datepicker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/internal/datelink"
	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/calendar"
	"github.com/nsgo-dev/nsgo-ui/pkg/input"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
)

// Mode is what the picker picks.
type Mode = calendar.Mode

const (
	// Single picks one date.
	Single = calendar.Single
	// Range picks a start and an end.
	Range = calendar.Range
)

// ReasonClearPress is a press on the Clear button.
var ReasonClearPress = input.ReasonClearPress

// Root owns the value and the popup. Its View holds the parts and anchors
// the popup; View.Label names the picker (the enclosing field's label when
// empty) and View.Disabled disables every part.
type Root struct {
	View core.View
	// Mode is Single or Range.
	Mode Mode
	// Value makes the value controlled; OnValueChange must store it.
	Value func() []date.ISODate
	// DefaultValue is the initial value when Value is nil.
	DefaultValue []date.ISODate
	// OnValueChange runs before each change; Details.Cancel keeps the
	// value.
	OnValueChange func(value []date.ISODate, details *primitive.Details)
	// OnValueCommit reports each change once it is applied.
	OnValueCommit func(value []date.ISODate, details *primitive.Details)
	// Open makes the popup controlled; OnOpenChange must store it.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// NoCloseOnSelect keeps the popup open once a date, or a range's end,
	// is picked in its calendar.
	NoCloseOnSelect bool
	// Dismissible, when it returns false, keeps the popup open on Escape,
	// presses outside and swipes, reporting each to OnDismissAttempt; the
	// Trigger, a picked date, the Controller and agents still close it.
	Dismissible      func() bool
	OnDismissAttempt func(reason behavior.Reason)
	// NoDismissWhileIncomplete keeps a Range picker's popup open, as
	// Dismissible does, while its calendar has a start and no end.
	NoDismissWhileIncomplete bool
	// Min and Max bound the dates typed, and picked in a calendar that
	// sets none of its own; a zero bound is open.
	Min, Max date.ISODate
	// Unavailable matches the dates that cannot be typed or picked.
	Unavailable []calendar.Matcher
	// DateFormat is how an Input writes its date, strftime's; the app's
	// locale's numeric date ("%m/%d/%Y") when empty.
	DateFormat string
	// Presentation is PresentPopover by default, the popup below the
	// Root's View; PresentSheet shows a sheet along the window's bottom,
	// and PresentAuto does so on small touch screens.
	Presentation behavior.Presentation
	// Placement, Align and Offset place the popup against the Root's View,
	// below it at its start by default.
	Placement core.Placement
	Align     core.Align
	Offset    core.Points
	// ReadOnly keeps the inputs focusable but stops a person or an agent
	// from changing the value; the calendar does not open.
	ReadOnly func() bool
	// Controller, when set, reads and sets the value from outside.
	Controller *primitive.StateController[[]date.ISODate]
	// Name is what an enclosing form.Root submits the value under; empty
	// takes the enclosing field.Root's Name.
	Name string
}

type root struct {
	cx       *core.Scope
	cfg      Root
	comp     *primitive.Component
	state    *primitive.State[[]date.ISODate]
	ov       *overlay.Root
	locale   string
	format   string
	today    date.ISODate
	disabled func() bool
	readOnly func() bool
	// start is the start of a range its calendar has picked halfway.
	start *core.Signal[date.ISODate]
	// bad is the Inputs whose text does not read or whose date cannot be
	// picked, by Index.
	bad *core.Signal[[2]bool]
	// ends are the dates the Inputs of a range hold until both read.
	ends   *core.Signal[[2]date.ISODate]
	inputs [2]*core.Ref
	// flush reads each Input's draft, for a form's submit.
	flush  [2]func()
	panel  *core.Ref
	anchor *core.Ref
}

var rootKey = core.NewKey[*root]("nsgo-ui/datepicker.root", nil)

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("datepicker." + part + " must be rendered inside datepicker.Root")
	}
	return r
}

// normalize returns v in mode's shape, as calendar's.
func normalize(v []date.ISODate, mode Mode) []date.ISODate {
	v = slices.DeleteFunc(slices.Clone(v), date.ISODate.IsZero)
	if mode == Range {
		if len(v) < 2 {
			return nil
		}
		a, b := v[0], v[1]
		if b.Before(a) {
			a, b = b, a
		}
		return []date.ISODate{a, b}
	}
	if len(v) > 1 {
		v = v[:1]
	}
	if len(v) == 0 {
		return nil
	}
	return v
}

// strftimeOf is locale's numeric date as strftime writes it: "%m/%d/%Y".
func strftimeOf(locale string) string {
	var b strings.Builder
	for _, p := range date.DatePattern(locale).Parts {
		switch p.Type {
		case date.PartYear:
			b.WriteString("%Y")
		case date.PartMonth:
			b.WriteString("%m")
		case date.PartDay:
			b.WriteString("%d")
		default:
			b.WriteString(strings.ReplaceAll(p.Value, "%", "%%"))
		}
	}
	return b.String()
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	if c.Mode != Range {
		c.Mode = Single
	}
	v := c.View
	v.Ref = primitive.RefOr(v.Ref)
	r := &root{cx: cx, cfg: c, start: core.NewSignal(cx, date.ISODate{}), bad: core.NewSignal(cx, [2]bool{}),
		ends:   core.NewSignal(cx, [2]date.ISODate{}),
		inputs: [2]*core.Ref{new(core.Ref), new(core.Ref)}, panel: new(core.Ref), anchor: v.Ref}
	r.locale = core.Untracked(cx, cx.Env().Locale)
	r.today = date.FromTime(cx.WallTime())
	r.format = c.DateFormat
	if r.format == "" {
		r.format = strftimeOf(r.locale)
	}
	field := primitive.FieldOf(cx)
	disabled := field.AnyDisabled(v.Disabled)
	r.disabled = func() bool { return disabled != nil && disabled() }
	r.readOnly = func() bool { return c.ReadOnly != nil && c.ReadOnly() || field.IsReadOnly() }
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "datepicker",
		Slot:      primitive.Slot("datepicker", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  r.disabled,
		ReadOnly:  r.readOnly,
	})
	r.ov = overlay.New(cx, overlay.Options{
		Component:    r.comp,
		Open:         c.Open,
		DefaultOpen:  c.DefaultOpen,
		OnOpenChange: c.OnOpenChange,
		Dismissible: func() bool {
			if c.NoDismissWhileIncomplete && c.Mode == Range && !r.start.Get().IsZero() {
				return false
			}
			return c.Dismissible == nil || c.Dismissible()
		},
		OnDismissAttempt: c.OnDismissAttempt,
		InitialFocus:     func() *core.Ref { return r.panel },
	})
	var value func() []date.ISODate
	if c.Value != nil {
		value = func() []date.ISODate { return normalize(c.Value(), c.Mode) }
	}
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[[]date.ISODate]{
		Value:    value,
		Default:  normalize(c.DefaultValue, c.Mode),
		Disabled: r.disabled,
		ReadOnly: r.readOnly,
		OnChange: c.OnValueChange,
		OnCommit: func(v []date.ISODate, d *primitive.Details) {
			r.bad.Set([2]bool{})
			r.ends.Set([2]date.ISODate{})
			if c.OnValueCommit != nil {
				c.OnValueCommit(v, d)
			}
		},
	}, slices.Equal)
	c.Controller.Attach(cx, r.state)
	// A closed popup drops a range picked halfway.
	cx.Effect(func() {
		if !r.ov.Open() {
			cx.Untrack(func() { r.start.Set(date.ISODate{}) })
		}
	})
	primitive.RegisterState(r.comp, r.state, primitive.FormValue{
		Name: c.Name,
		Entries: func() []any {
			v := r.state.Get()
			if c.Mode == Range && len(v) == 2 {
				return []any{v[0].String() + "/" + v[1].String()}
			}
			out := make([]any, len(v))
			for i, d := range v {
				out[i] = d.String()
			}
			return out
		},
		Check: func() []primitive.ValidityKey {
			if b := r.bad.Get(); b[0] || b[1] {
				return []primitive.ValidityKey{primitive.BadInput}
			}
			return nil
		},
		Focus: func() { r.inputs[0].Focus() },
		Flush: func() {
			for _, f := range r.flush {
				if f != nil {
					f()
				}
			}
		},
		Disabled: r.disabled,
	})
	r.register()
	rootKey.Provide(cx, r)
	datelink.Key.Provide(cx, &datelink.Link{
		Range: c.Mode == Range,
		Value: r.state.Get,
		Pick: func(v []date.ISODate, reason behavior.Reason) bool {
			if !r.set(v, reason) {
				return false
			}
			if !c.NoCloseOnSelect {
				_ = r.ov.SetOpen(false, reason)
			}
			return true
		},
		Start:       func(d date.ISODate) { r.start.Set(d) },
		Open:        r.ov.Open,
		Min:         c.Min,
		Max:         c.Max,
		Unavailable: r.unavailable,
	})
	v = primitive.Part{
		Slot:     primitive.Slot("datepicker", ""),
		Disabled: r.disabled,
		ReadOnly: r.readOnly,
		Invalid:  r.invalid,
		PartStates: primitive.DataStates(func() []string {
			out := []string{primitive.OpenData(r.ov.Open())}
			if r.disabled() {
				out = append(out, primitive.DataDisabled)
			}
			if r.invalid() {
				out = append(out, primitive.DataInvalid)
			}
			if len(r.state.Get()) > 0 {
				out = append(out, primitive.DataFilled)
			}
			return out
		}),
	}.Bind(v)
	// The view holds the parts; the picker's label names the Inputs.
	v.Label, v.LabelFunc = "", nil
	return v
}

// set takes v for reason, after the bounds; it reports whether the value
// is v.
func (r *root) set(v []date.ISODate, reason behavior.Reason) bool {
	v = normalize(v, r.cfg.Mode)
	for _, d := range v {
		if !r.pickable(d) {
			return false
		}
	}
	if slices.Equal(v, r.state.Peek()) {
		return true
	}
	return r.state.Set(v, reason)
}

func (r *root) unavailable(d date.ISODate) bool {
	for _, m := range r.cfg.Unavailable {
		if m != nil && m(d) {
			return true
		}
	}
	return false
}

func (r *root) pickable(d date.ISODate) bool {
	return (r.cfg.Min.IsZero() || !d.Before(r.cfg.Min)) && (r.cfg.Max.IsZero() || !d.After(r.cfg.Max)) && !r.unavailable(d)
}

func (r *root) invalid() bool {
	b := r.bad.Get()
	return b[0] || b[1] || r.comp.Invalid()
}

func (r *root) editable() bool { return !r.disabled() && !r.readOnly() }

// setOpen opens or closes the popup for reason; it opens only while the
// picker is editable.
func (r *root) setOpen(open bool, reason behavior.Reason) error {
	if open && !core.Untracked(r.cx, r.editable) {
		return fmt.Errorf("datepicker %q is disabled or read-only", r.comp.Label())
	}
	if open == r.ov.Peek() {
		return nil
	}
	return r.ov.SetOpen(open, reason)
}

// register exposes the picker to agents.
func (r *root) register() {
	comp := r.comp
	primitive.ExposeAs(comp, "value", r.state, func(v []date.ISODate) any { return calendar.ISOStrings(v) })
	primitive.Expose(comp, "open", r.ov.State())
	mode := r.cfg.Mode.String()
	comp.SetState(func() map[string]any { return map[string]any{"mode": mode} })
	set := func(v []date.ISODate) (any, error) {
		if err := primitive.Blocked(comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		for _, d := range v {
			if !r.pickable(d) {
				return nil, fmt.Errorf("datepicker %q cannot pick %s", comp.Label(), d)
			}
		}
		if n := normalize(v, r.cfg.Mode); len(v) > 0 && len(n) == 0 {
			return nil, fmt.Errorf("datepicker %q picks a range's start and end", comp.Label())
		}
		if !r.set(v, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return calendar.ISOStrings(r.state.Peek()), nil
	}
	comp.Action("setValue", func(args []any) (any, error) {
		ss, err := primitive.ArgStrings(args, "setValue")
		if err != nil {
			return nil, err
		}
		var v []date.ISODate
		for _, s := range ss {
			d, err := date.ParseISO(strings.TrimSpace(s))
			if err != nil {
				return nil, fmt.Errorf("setValue wants dates as YYYY-MM-DD, got %q", s)
			}
			v = append(v, d)
		}
		return set(v)
	})
	comp.Action("clear", func([]any) (any, error) { return set(nil) })
	setOpen := func(open bool) (any, error) { return nil, r.setOpen(open, behavior.ReasonImperative) }
	comp.Action("setOpen", func(args []any) (any, error) {
		open, err := primitive.ArgBool(args, "setOpen")
		if err != nil {
			return nil, err
		}
		return setOpen(open)
	})
	comp.Action("open", func([]any) (any, error) { return setOpen(true) })
	comp.Action("close", func([]any) (any, error) { return setOpen(false) })
	comp.Action("toggle", func([]any) (any, error) { return setOpen(!r.ov.Peek()) })
}
