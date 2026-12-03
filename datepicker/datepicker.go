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
// Root renders base.DatePicker with Parts, and the parts base's: Input is
// a base.DatePickerInput, Trigger a base.DatePickerTrigger, Clear a
// base.DatePickerClear, Content a base.DatePickerContent and Preset a
// base.DatePickerPreset; a calendar.Root in the Content renders a
// base.Calendar that picks the picker's value. So the typed text, the
// popup or the sheet, the keys and the picks are base's: an Input shows
// its date in the locale's numeric order (DateFormat) and reads what the
// user types on Enter or as it loses the focus, in the app's locale: ISO
// dates, the locale's digits with or without separators, two-digit years
// and month names; text that does not read keeps the value and leaves the
// Input "invalid" (and badInput in a form) until it reads, and an emptied
// Input clears its date. Alt+Down in an Input opens the calendar. A date
// picked closes the popup unless NoCloseOnSelect; a range closes once its
// end is picked, staying open after its start (base's OnRangeStart). The
// value is a []date.ISODate, as calendar's: one date, or in Range mode a
// start and an end; a Range picker has two Inputs, Index 0 for the start
// and 1 for the end.
//
// nsgo-ui adds the value and the open state with cancelable changes and
// their reasons and sources, Min, Max and Unavailable for typed dates (one
// outside keeps the value and leaves its Input invalid), Dismissible and
// NoDismissWhileIncomplete, which keep the popup open on Escape, presses
// outside and swipes (while a range has a start alone), the Content's
// dialog with the focus moving into it, forms, the Controller, agents and
// the parts' slots and states.
//
// Changes report behavior.ReasonSubmit for Enter in an Input,
// behavior.ReasonBlur as it loses the focus, ReasonClearPress for Clear,
// behavior.ReasonSelect for a Preset, behavior.ReasonItemPress for a day
// picked, behavior.ReasonImperative for a Controller or an agent and
// behavior.ReasonReset for a form reset; Details.Cancel keeps the value.
//
// The Root shows data-slot "datepicker" and "open" or "closed",
// "disabled", "readonly", "invalid" and "filled"; the parts show
// "datepicker-input", "datepicker-trigger" (with "popup-open"),
// "datepicker-hint", "datepicker-clear", "datepicker-content" (with
// "open" and "presentation=sheet") and "datepicker-preset" (with
// "selected").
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
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/calendar"
	"github.com/oneo-me/nsgo-ui/input"
	"github.com/oneo-me/nsgo-ui/internal/datelink"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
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
	open     *primitive.State[bool]
	locale   string
	format   string
	disabled func() bool
	readOnly func() bool
	sheet    bool
	// start is the start of a range its calendar has picked halfway, and
	// half a range's end typed alone.
	start *core.Signal[date.ISODate]
	half  *core.Signal[base.DateValue]
	// pending is the reason of the part base is handling, from is the
	// Input, by Index, whose text it reads, and refused says the last
	// change was refused.
	pending behavior.Reason
	from    int
	refused bool
	// bad is the Inputs' base invalid states, and outside the Inputs whose
	// date is out of bounds.
	bad     [2]func() bool
	outside *core.Signal[[2]bool]
	inputs  [2]*core.Ref
	panel   *core.Ref
	trigger *core.Ref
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

// toBase is v as base.DatePicker holds it.
func toBase(v []date.ISODate, mode Mode) base.DateValue {
	d := base.DateValue{Range: mode == Range}
	if len(v) > 0 {
		d.Start = v[0].Time(time.UTC)
	}
	if mode == Range && len(v) > 1 {
		d.End = v[1].Time(time.UTC)
	}
	return d
}

// fromBase is v as the picker holds it, its half a range's start alone.
func fromBase(v base.DateValue) (dates []date.ISODate, half bool) {
	if v.Start.IsZero() {
		return nil, false
	}
	if !v.Range {
		return []date.ISODate{date.FromTime(v.Start)}, false
	}
	if v.End.IsZero() {
		return nil, true
	}
	return []date.ISODate{date.FromTime(v.Start), date.FromTime(v.End)}, false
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
	r := &root{cx: cx, cfg: c, start: core.NewSignal(cx, date.ISODate{}),
		half: core.NewSignal(cx, base.DateValue{Range: c.Mode == Range}), outside: core.NewSignal(cx, [2]bool{}),
		inputs: [2]*core.Ref{new(core.Ref), new(core.Ref)}, panel: new(core.Ref), trigger: new(core.Ref)}
	r.locale = core.Untracked(cx, cx.Env().Locale)
	field := primitive.FieldOf(cx)
	disabled := field.AnyDisabled(v.Disabled)
	r.disabled = func() bool { return disabled != nil && disabled() }
	r.readOnly = func() bool { return c.ReadOnly != nil && c.ReadOnly() || field.IsReadOnly() }
	env := cx.Env()
	r.sheet = c.Presentation.Resolve(core.Untracked(cx, env.Window).Width, core.Untracked(cx, env.Pointer)) == behavior.PresentSheet
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "datepicker",
		Slot:      primitive.Slot("datepicker", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  r.disabled,
		ReadOnly:  r.readOnly,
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
			r.outside.Set([2]bool{})
			r.half.Set(base.DateValue{Range: c.Mode == Range})
			r.start.Set(date.ISODate{})
			if c.OnValueCommit != nil {
				c.OnValueCommit(v, d)
			}
		},
	}, slices.Equal)
	r.open = primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    c.Open,
		Default:  c.DefaultOpen,
		OnChange: c.OnOpenChange,
	})
	c.Controller.Attach(cx, r.state)
	// A closed popup drops a range picked halfway.
	cx.Effect(func() {
		if !r.open.Get() {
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
			if r.badInput() {
				return []primitive.ValidityKey{primitive.BadInput}
			}
			return nil
		},
		Focus:    func() { r.inputs[0].Focus() },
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
				r.open.Set(false, reason)
			}
			return true
		},
		Dropped:     func(d date.ISODate) { r.dropped(d) },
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
			out := []string{primitive.OpenData(r.open.Get())}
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
	r.format = c.DateFormat
	if r.format == "" {
		r.format = strftimeOf(r.locale)
	}
	presentation := base.PresentPopup
	if r.sheet {
		presentation = base.PresentSheet
	}
	placement := c.Placement
	if placement == 0 {
		placement = core.PlaceBottom
	}
	return primitive.Adopt(cx, base.DatePicker{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Value: func() base.DateValue {
			if cur := r.state.Get(); len(cur) > 0 {
				return toBase(cur, c.Mode)
			}
			return r.half.Get()
		},
		Range:        c.Mode == Range,
		Open:         r.open.Get,
		Disabled:     r.disabled,
		DateFormat:   r.format,
		KeepOpen:     c.NoCloseOnSelect,
		PopupRef:     r.panel,
		Presentation: presentation,
		Placement:    placement,
		Align:        c.Align,
		Offset:       c.Offset,
		Parts:        true,
		Children:     v.Children,
		RootClass:    v.Class, RootStyle: v.Style,
		OnChange:     r.changed,
		OnOpenChange: r.openChange,
		OnRangeStart: func(t time.Time) { r.start.Set(date.FromTime(t)) },
		Label:        r.comp.Label(),
		TestID:       v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}, v)
}

// changed takes a value base reports, for the reason of the part that
// made it: a day picked when none says.
func (r *root) changed(v base.DateValue) {
	reason := r.pending
	if reason == 0 {
		reason = behavior.ReasonItemPress
		if !v.IsSet() {
			reason = ReasonClearPress
		}
	}
	next, half := fromBase(v)
	r.refused = false
	if half {
		// A range's start typed alone waits for its end.
		if len(r.state.Peek()) > 0 && !r.set(nil, reason) {
			r.refused = true
			return
		}
		r.half.Set(v)
		return
	}
	for _, d := range next {
		if !r.pickable(d) {
			out := r.outside.GetUntracked()
			out[r.from] = true
			r.outside.Set(out)
			r.refused = true
			return
		}
	}
	if !r.set(next, reason) {
		r.refused = true
		return
	}
	r.half.Set(base.DateValue{Range: r.cfg.Mode == Range})
}

// openChange takes base's request to open or close the popup.
func (r *root) openChange(open bool, reason base.Reason) {
	rs := behavior.ReasonTriggerPress
	switch reason {
	case base.ReasonPressOutside:
		rs = behavior.ReasonOutsidePress
	case base.ReasonBackdropPress:
		rs = behavior.ReasonBackdropPress
	case base.ReasonCancel:
		rs = behavior.ReasonEscapeKey
	case base.ReasonSwipe:
		rs = behavior.ReasonSwipe
	case base.ReasonSelect:
		rs = behavior.ReasonSelect
	}
	if open && r.readOnly() {
		return
	}
	if !open && reason == base.ReasonSelect && r.refused {
		// The pick was refused: the popup stays for another.
		return
	}
	if !open && behavior.IsDismissal(rs) && rs != behavior.ReasonTriggerPress && !r.dismissible() {
		if r.cfg.OnDismissAttempt != nil {
			r.cfg.OnDismissAttempt(rs)
		}
		return
	}
	r.open.Set(open, rs)
}

// dismissible reports whether Escape, presses outside and swipes may
// close the popup now.
func (r *root) dismissible() bool {
	if r.cfg.NoDismissWhileIncomplete && r.cfg.Mode == Range && !core.Untracked(r.cx, r.start.Get).IsZero() {
		return false
	}
	return r.cfg.Dismissible == nil || core.Untracked(r.cx, r.cfg.Dismissible)
}

// dropped hears the calendar drop the start of a range, on Escape.
func (r *root) dropped(d date.ISODate) {
	if r.start.GetUntracked() == d {
		r.start.Set(date.ISODate{})
	}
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

// badInput reports an Input whose text does not read or whose date is out
// of bounds.
func (r *root) badInput() bool {
	o := r.outside.Get()
	for i, bad := range r.bad {
		if o[i] || bad != nil && bad() {
			return true
		}
	}
	return false
}

func (r *root) invalid() bool { return r.badInput() || r.comp.Invalid() }

func (r *root) editable() bool { return !r.disabled() && !r.readOnly() }

// register exposes the picker to agents.
func (r *root) register() {
	comp := r.comp
	primitive.ExposeAs(comp, "value", r.state, func(v []date.ISODate) any { return calendar.ISOStrings(v) })
	primitive.Expose(comp, "open", r.open)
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
	setOpen := func(open bool) (any, error) {
		if open && !r.editable() {
			return nil, fmt.Errorf("datepicker %q is disabled or read-only", comp.Label())
		}
		if open != r.open.Peek() && !r.open.Set(open, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return nil, nil
	}
	comp.Action("setOpen", func(args []any) (any, error) {
		open, err := primitive.ArgBool(args, "setOpen")
		if err != nil {
			return nil, err
		}
		return setOpen(open)
	})
	comp.Action("open", func([]any) (any, error) { return setOpen(true) })
	comp.Action("close", func([]any) (any, error) { return setOpen(false) })
	comp.Action("toggle", func([]any) (any, error) { return setOpen(!r.open.Peek()) })
}
