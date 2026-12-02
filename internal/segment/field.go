package segment

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Options configure a segmented field holding a T.
type Options[T any] struct {
	// Kind is the component's kind and slot: "dateinput", "timeinput".
	Kind string
	View core.View
	// Locale lays out and writes the segments; i18n.Language(cx) when
	// empty.
	Locale string
	// HasDate shows the year, month and day; Granularity the time's
	// segments down to it.
	HasDate     bool
	Granularity Granularity
	// HourCycle is the clock's; the locale's (the user's own setting when
	// Locale is empty) when empty.
	HourCycle     date.HourCycle
	Value         func() T
	Default       T
	OnValueChange func(T, *primitive.Details)
	OnValueCommit func(T, *primitive.Details)
	Controller    *primitive.StateController[T]
	Name          string
	ReadOnly      func() bool
	Equal         func(a, b T) bool
	// ToValue reads a T: its value and whether it holds one.
	ToValue func(T) (Value, bool)
	// FromValue makes a T of the segments' value, an empty T when !set.
	FromValue func(v Value, set bool) T
	// Check returns what a value fails: below the minimum, above the
	// maximum, unavailable.
	Check func(T) []primitive.ValidityKey
	// Parse reads a pasted or agent's text in the locale.
	Parse func(text, locale string) (T, bool)
	// String writes the value for agents and forms, "" when empty.
	String func(T) string
	// Placeholder is the value an empty segment steps from.
	Placeholder func() Value
}

// Field is a segmented field's state, which its parts read.
type Field struct {
	cx     *core.Scope
	comp   *primitive.Component
	kind   string
	locale string
	ed     *Editor
	rev    *core.Signal[int]
	focus  *core.Signal[Kind]
	refs   [kinds]*core.Ref
	order  []Kind
	commit func(behavior.Reason)
	fill   func(text string, reason behavior.Reason) bool
	check  func() []primitive.ValidityKey
	shown  func() bool
	place  func() Value
}

var fieldKey = core.NewKey[*Field]("nsgo-ui/segment.Field", nil)

// Of returns the field cx renders in; part names the part for the panic.
func Of(cx *core.Scope, kind, part string) *Field {
	f := fieldKey.Use(cx)
	if f == nil {
		panic(kind + "." + part + " must be rendered inside " + kind + ".Root")
	}
	return f
}

// Locale resolves the locale and the hour cycle of a field: Locale, else
// the app's language and the user's own hour cycle.
func Locale(cx *core.Scope, locale string, cycle date.HourCycle) (string, date.HourCycle) {
	if locale == "" {
		locale = core.Untracked(cx, func() string { return i18n.Language(cx) })
		if cycle == "" {
			cycle = date.HourCycle(core.Untracked(cx, func() string { return i18n.Regional(cx).HourCycle }))
		}
	}
	if cycle == "" {
		cycle = date.HourCycleOf(locale)
	}
	return locale, cycle
}

// New renders the field's root: the component, its state and its
// registration with agents and forms.
func New[T any](cx *core.Scope, o Options[T]) (*Field, core.Node) {
	v := o.View
	v.Ref = primitive.RefOr(v.Ref)
	locale, cycle := Locale(cx, o.Locale, o.HourCycle)
	pieces := Layout(locale, o.HasDate, o.Granularity, cycle)
	ed := NewEditor(pieces, cycle)
	f := &Field{cx: cx, kind: o.Kind, locale: locale, ed: &ed, rev: core.NewSignal(cx, 0), focus: core.NewSignal(cx, Literal)}
	for _, p := range pieces {
		if p.Kind != Literal {
			f.order = append(f.order, p.Kind)
			f.refs[p.Kind] = new(core.Ref)
		}
	}
	f.comp = primitive.New(cx, primitive.Spec{
		Kind:      o.Kind,
		Slot:      primitive.Slot(o.Kind, ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleGroup,
		Disabled:  v.Disabled,
		ReadOnly:  o.ReadOnly,
	})
	state := primitive.NewStateFunc(cx, primitive.StateOptions[T]{
		Value:    o.Value,
		Default:  o.Default,
		Disabled: f.comp.Disabled,
		ReadOnly: f.comp.ReadOnly,
		OnChange: o.OnValueChange,
		OnCommit: o.OnValueCommit,
	}, o.Equal)
	o.Controller.Attach(cx, state)
	f.place = o.Placeholder
	if f.place == nil {
		f.place = func() Value { return Value{} }
	}

	// show puts value into the segments.
	show := func(value T) {
		if val, ok := o.ToValue(value); ok {
			f.ed.Set(val)
		} else {
			f.ed.Clear()
		}
		f.rev.Set(f.rev.GetUntracked() + 1)
	}
	show(state.Peek())
	last := state.Peek()
	cx.Effect(func() {
		value := state.Get()
		cx.Untrack(func() {
			if o.Equal(value, last) {
				return
			}
			last = value
			show(value)
		})
	})
	current := func() T {
		if f.ed.Complete() {
			return o.FromValue(f.ed.Value(), true)
		}
		return o.FromValue(Value{}, false)
	}
	f.commit = func(reason behavior.Reason) {
		f.rev.Set(f.rev.GetUntracked() + 1)
		if f.ed.Pending() {
			return
		}
		next := current()
		if o.Equal(next, state.Peek()) {
			return
		}
		prev := last
		last = next
		if !state.Set(next, reason) {
			last = prev
			show(state.Peek())
		}
	}
	f.fill = func(text string, reason behavior.Reason) bool {
		value, ok := o.Parse(strings.TrimSpace(text), locale)
		if !ok {
			return false
		}
		val, set := o.ToValue(value)
		if set {
			f.ed.Set(val)
		} else {
			f.ed.Clear()
		}
		f.commit(reason)
		return true
	}
	f.check = func() []primitive.ValidityKey {
		f.rev.Get()
		if f.ed.Blank() {
			return nil
		}
		if !f.ed.Complete() {
			return []primitive.ValidityKey{primitive.BadInput}
		}
		if o.Check == nil {
			return nil
		}
		return o.Check(state.Get())
	}
	empty := func() bool {
		f.rev.Get()
		return f.ed.Blank()
	}
	primitive.RegisterState(f.comp, state, primitive.FormValue{
		Name: o.Name,
		Value: func() any {
			if s := o.String(state.Get()); s != "" {
				return s
			}
			return nil
		},
		Empty: empty,
		Check: f.check,
		Focus: func() { f.FocusSegment(f.firstEmpty()) },
	})
	register(f, o, state)

	fieldKey.Provide(cx, f)
	v.PartStates = primitive.MergeStates(v.PartStates, primitive.DataStates(func() []string {
		var out []string
		if f.comp.Disabled() {
			out = append(out, primitive.DataDisabled)
		}
		if f.Invalid() {
			out = append(out, primitive.DataInvalid)
		}
		if f.focus.Get() != Literal {
			out = append(out, primitive.DataFocused)
		}
		if !empty() {
			out = append(out, primitive.DataFilled)
		}
		return out
	}))
	return f, f.comp.Root(v)
}

// Invalid reports a field its form or field shows invalid, or holding a
// complete value it cannot take: before the minimum, after the maximum,
// unavailable.
func (f *Field) Invalid() bool {
	if f.comp.Invalid() {
		return true
	}
	f.rev.Get()
	return f.ed.Complete() && len(f.check()) > 0
}

// firstEmpty is the first empty segment, else the first.
func (f *Field) firstEmpty() Kind {
	for _, k := range f.order {
		if f.ed.F[k] < 0 {
			return k
		}
	}
	if len(f.order) > 0 {
		return f.order[0]
	}
	return Literal
}

// FocusSegment moves the focus to segment k.
func (f *Field) FocusSegment(k Kind) {
	if r := f.refs[k]; r != nil {
		r.Focus()
	}
}

// Pieces are the segments in the locale's order.
func (f *Field) Pieces() []Piece { return f.ed.Pieces }

// Locale is the locale the field writes in.
func (f *Field) Locale() string { return f.locale }

func (f *Field) editable() bool { return !f.comp.Disabled() && !f.comp.ReadOnly() }

// register exposes the field to agents: "value" as String writes it, the
// segments' texts, and the "setValue" (text Parse reads, "" to clear) and
// "clear" actions.
func register[T any](f *Field, o Options[T], state *primitive.State[T]) {
	comp := f.comp
	primitive.ExposeAs(comp, "value", state, func(v T) any { return o.String(v) })
	comp.SetState(func() map[string]any {
		f.rev.Get()
		segs := map[string]any{}
		for _, k := range f.order {
			if t, empty := f.ed.Text(k, f.locale); !empty {
				segs[k.String()] = t
			}
		}
		st := map[string]any{"segments": segs}
		if keys := f.check(); len(keys) > 0 {
			ks := make([]string, len(keys))
			for i, k := range keys {
				ks[i] = string(k)
			}
			st["invalid"] = ks
		}
		return st
	})
	set := func(text string) (any, error) {
		if err := primitive.Blocked(comp, state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if strings.TrimSpace(text) == "" {
			f.ed.Clear()
			f.commit(behavior.ReasonImperative)
			return o.String(state.Peek()), nil
		}
		before := state.Peek()
		if !f.fill(text, behavior.ReasonImperative) {
			return nil, fmt.Errorf("%s %q cannot read %q", f.kind, comp.Label(), text)
		}
		if want, _ := o.Parse(strings.TrimSpace(text), f.locale); !o.Equal(state.Peek(), want) && o.Equal(state.Peek(), before) {
			return nil, primitive.ErrCanceled
		}
		return o.String(state.Peek()), nil
	}
	comp.Action("setValue", func(args []any) (any, error) {
		s, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		return set(s)
	})
	comp.Action("clear", func([]any) (any, error) { return set("") })
}
