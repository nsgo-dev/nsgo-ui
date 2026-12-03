// Package segment is what dateinput and timeinput add to base.DateField
// and base.TimeField, which they render with Parts: the value's state with
// its reasons and sources, validation and forms, agents, and the parts'
// slots and states.
package segment

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Kind is what a segment holds, base's.
type Kind = base.TimeSegment

// Name is k's data state value, as Intl names the fields: "year", "month",
// "day", "hour", "minute", "second", "dayPeriod" and "literal".
func Name(k Kind) string {
	switch k {
	case base.SegmentYear:
		return "year"
	case base.SegmentMonth:
		return "month"
	case base.SegmentDay:
		return "day"
	case base.SegmentHour:
		return "hour"
	case base.SegmentMinute:
		return "minute"
	case base.SegmentSecond:
		return "second"
	case base.SegmentPeriod:
		return "dayPeriod"
	}
	return "literal"
}

// HourCycle is c as base's fields take it: the user's for "".
func HourCycle(c date.HourCycle) base.HourCycle {
	switch {
	case c == "":
		return base.HourCycleUser
	case c.Is12Hour():
		return base.HourCycle12
	}
	return base.HourCycle23
}

// State is what a segment shows.
type State struct {
	// Kind is what it holds; base.SegmentLiteral for the text between
	// segments.
	Kind Kind
	// Text is its value as it shows, its placeholder while empty, or a
	// literal's text.
	Text string
	// Placeholder reports an empty segment.
	Placeholder bool
	// Focused reports the segment with the focus.
	Focused bool
}

// Field is a Root: its options, and how its package renders base's field.
type Field[T any] struct {
	// Kind is the component's kind and slot: "dateinput", "timeinput".
	Kind string
	View core.View
	// Value, Default, OnValueChange, OnValueCommit, Controller, Name and
	// ReadOnly are the Root's.
	Value         func() T
	Default       T
	OnValueChange func(T, *primitive.Details)
	OnValueCommit func(T, *primitive.Details)
	Controller    *primitive.StateController[T]
	Name          string
	ReadOnly      func() bool
	Equal         func(a, b T) bool
	Empty         func(T) bool
	// Check returns what a value fails: below the minimum, above the
	// maximum, unavailable.
	Check func(T) []primitive.ValidityKey
	// Parse reads an agent's text in locale.
	Parse func(text, locale string) (T, bool)
	// String writes the value for agents and forms, "" when empty.
	String func(T) string
	// Render returns base's field with Parts, adopting v: it shows value,
	// reports the user's edits to changed and is disabled while disabled
	// says.
	Render func(cx *core.Scope, v core.View, value func() T, changed func(T), disabled func() bool) core.View
}

// entry is a segment's entry as base shows it.
type entry struct {
	get func() base.TimeFieldSegmentEntry
}

// field is the state the parts read.
type field struct {
	cx   *core.Scope
	kind string
	comp *primitive.Component
	// pending is the reason of the key or action base is handling, and
	// paste says a paste is on its way from the clipboard.
	pending behavior.Reason
	paste   bool
	focus   *core.Signal[Kind]
	// entries are the segments shown, and rev counts their changes.
	entries []*entry
	rev     *core.Signal[int]
	check   func() []primitive.ValidityKey
	valued  func() bool
	// first is the first segment's ref.
	first     *core.Ref
	firstKind Kind
}

var fieldKey = core.NewKey[*field]("nsgo-ui/segment.field", nil)

func of(cx *core.Scope, kind, part string) *field {
	f := fieldKey.Use(cx)
	if f == nil {
		panic(kind + "." + part + " must be rendered inside " + kind + ".Root")
	}
	return f
}

// none is no segment focused.
const none = Kind(255)

// Render renders the Root: base's field with its state, its agent and form
// registration and its slot and states.
func Render[T any](cx *core.Scope, o Field[T]) core.Node {
	v := o.View
	v.Ref = primitive.RefOr(v.Ref)
	f := &field{cx: cx, kind: o.Kind, focus: core.NewSignal(cx, none), rev: core.NewSignal(cx, 0)}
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
	// shown is what base shows: the value, again after a refused edit.
	resync := core.NewSignal(cx, 0)
	var undo T
	shown := func() T {
		if n := resync.Get(); n%2 == 1 {
			// An edit refused: base shows something else for a moment, so
			// that the value coming back reaches it.
			return undo
		}
		return state.Get()
	}
	changed := func(next T) {
		f.rev.Set(f.rev.GetUntracked() + 1)
		reason := f.pending
		set := func() {
			if o.Equal(next, state.Peek()) {
				return
			}
			if !state.Set(next, reason) {
				undo = next
				resync.Set(resync.GetUntracked() + 1)
				cx.Post(func() { resync.Set(resync.GetUntracked() + 1) })
			}
		}
		switch {
		case reason != 0:
			set()
		case f.paste:
			f.paste = false
			reason = behavior.ReasonPaste
			agent.WithSource(cx, agent.SourceKeyboard, set)
		default:
			// Typing on a touch screen, into base's native field.
			reason = behavior.ReasonInputChange
			set()
		}
	}
	// valued reports a value, or a segment filled.
	f.valued = func() bool {
		f.rev.Get()
		if !o.Empty(state.Get()) {
			return true
		}
		for _, e := range f.entries {
			if !e.get().Placeholder {
				return true
			}
		}
		return false
	}
	f.check = func() []primitive.ValidityKey {
		v := state.Get()
		if o.Empty(v) {
			if f.valued() {
				return []primitive.ValidityKey{primitive.BadInput}
			}
			return nil
		}
		if o.Check == nil {
			return nil
		}
		return o.Check(v)
	}
	primitive.RegisterState(f.comp, state, primitive.FormValue{
		Name: o.Name,
		Value: func() any {
			if s := o.String(state.Get()); s != "" {
				return s
			}
			return nil
		},
		Empty: func() bool { return !f.valued() },
		Check: f.check,
		Focus: f.focusFirst,
	})
	register(f, o, state)
	fieldKey.Provide(cx, f)

	v.PartStates = primitive.MergeStates(v.PartStates, primitive.DataStates(func() []string { return f.data(true) }))
	v = f.comp.Root(v)
	// Read-only segments stay focusable: Segment drops the keys that edit,
	// and the state refuses an edit typed on a touch screen.
	out := o.Render(cx, v, shown, changed, f.comp.Disabled)
	// base's root is invalid by its own bounds; the form's and the field's
	// join them.
	out.Invalid = primitive.Any(out.Invalid, f.comp.Invalid)
	return out
}

// focusFirst focuses the first segment, for a form.
func (f *field) focusFirst() {
	if r := f.first; r != nil {
		r.Focus()
	}
}

// invalid reports a field its form or field shows invalid, or holding a
// value it cannot take; segments partly filled show invalid only after a
// submit attempt, through the form.
func (f *field) invalid() bool {
	if f.comp.Invalid() {
		return true
	}
	keys := f.check()
	return len(keys) > 0 && !slices.Equal(keys, []primitive.ValidityKey{primitive.BadInput}) ||
		slices.Contains(keys, primitive.BadInput) && !f.partial()
}

// partial reports a segment still empty.
func (f *field) partial() bool {
	for _, e := range f.entries {
		if e.get().Placeholder {
			return true
		}
	}
	return false
}

// data is the root's data states, or with root false the Segments'.
func (f *field) data(root bool) []string {
	var out []string
	if f.comp.Disabled() {
		out = append(out, primitive.DataDisabled)
	}
	if !root && f.comp.ReadOnly() {
		out = append(out, primitive.DataReadOnly)
	}
	if f.invalid() {
		out = append(out, primitive.DataInvalid)
	}
	if f.focus.Get() != none {
		out = append(out, primitive.DataFocused)
	}
	if root && f.valued() {
		out = append(out, primitive.DataFilled)
	}
	return out
}

// register exposes the field to agents: "value" as String writes it, the
// segments' texts, and the "setValue" (text Parse reads, "" to clear) and
// "clear" actions.
func register[T any](f *field, o Field[T], state *primitive.State[T]) {
	comp := f.comp
	primitive.ExposeAs(comp, "value", state, func(v T) any { return o.String(v) })
	comp.SetState(func() map[string]any {
		f.rev.Get()
		segs := map[string]any{}
		for _, e := range f.entries {
			if en := e.get(); !en.Placeholder {
				segs[Name(en.Segment)] = en.Label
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
		var next T
		if strings.TrimSpace(text) != "" {
			v, ok := o.Parse(strings.TrimSpace(text), core.Untracked(f.cx, f.cx.Env().Locale))
			if !ok {
				return nil, fmt.Errorf("%s %q cannot read %q", f.kind, comp.Label(), text)
			}
			next = v
		}
		if !o.Equal(next, state.Peek()) && !state.Set(next, behavior.ReasonImperative) {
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

var entryKey = core.NewKey[func() base.TimeFieldSegmentEntry]("nsgo-ui/segment.entry", nil)

// Segments renders base.TimeFieldSegments from v: a segment for each, as
// factory returns it in its scope, else segment's.
func Segments(cx *core.Scope, kind string, v core.View, factory, segment func(cx *core.Scope) core.Node) core.Node {
	f := of(cx, kind, "Segments")
	if factory == nil {
		factory = segment
	}
	v = primitive.Part{Slot: primitive.Slot(kind, "segments"), PartStates: primitive.DataStates(func() []string { return f.data(false) })}.Bind(v)
	return primitive.Adopt(cx, base.TimeFieldSegments{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Segment: func(get func() base.TimeFieldSegmentEntry) core.Node {
			return core.Func(func(cx *core.Scope) core.Node {
				if core.Untracked(cx, get).Segment != base.SegmentLiteral {
					e := &entry{get: get}
					f.entries = append(f.entries, e)
					f.rev.Set(f.rev.GetUntracked() + 1)
					cx.Cleanup(func() { f.entries = slices.DeleteFunc(f.entries, func(x *entry) bool { return x == e }) })
				}
				entryKey.Provide(cx, get)
				return factory(cx)
			})
		},
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
	}, v)
}

// StateOf reads the segment cx renders in.
func StateOf(cx *core.Scope, kind string) func() State {
	f, get := of(cx, kind, "Segment"), entryKey.Use(cx)
	if get == nil {
		panic(kind + ".StateOf must be called inside a Segments' segment")
	}
	return func() State {
		e := get()
		return State{Kind: e.Segment, Text: e.Label, Placeholder: e.Placeholder,
			Focused: e.Segment != base.SegmentLiteral && f.focus.Get() == e.Segment}
	}
}

// Segment renders base.TimeFieldSegment from v, with its slot and states,
// telling the field the reasons of the keys and actions base handles.
func Segment(cx *core.Scope, kind string, v core.View) core.Node {
	f, get := of(cx, kind, "Segment"), entryKey.Use(cx)
	if get == nil {
		panic(kind + ".Segment must be rendered by " + kind + ".Segments")
	}
	st := StateOf(cx, kind)
	k := core.Untracked(cx, get).Segment
	data := primitive.DataStates(func() []string {
		s := st()
		out := []string{primitive.DataValue("type", Name(s.Kind))}
		if s.Placeholder {
			out = append(out, primitive.DataPlaceholder)
		}
		if s.Focused {
			out = append(out, primitive.DataFocused)
		}
		if k != base.SegmentLiteral {
			if f.comp.Disabled() {
				out = append(out, primitive.DataDisabled)
			}
			if f.invalid() {
				out = append(out, primitive.DataInvalid)
			}
		}
		return out
	})
	own := v.OnKeyDown
	v.OnKeyDown = nil
	v.Ref = primitive.RefOr(v.Ref)
	v = primitive.Part{Slot: primitive.Slot(kind, "segment"), PartStates: data}.Bind(v)
	out := primitive.Adopt(cx, base.TimeFieldSegment{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Children: v.Children,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
	}, v)
	if k == base.SegmentLiteral {
		return out
	}
	if f.first == nil || f.firstKind == k {
		f.first, f.firstKind = v.Ref, k
	}
	baseKey := out.OnKeyDown
	out.OnKeyDown = func(ev core.KeyEvent) bool {
		if own != nil && own(ev) {
			return true
		}
		if baseKey == nil {
			return false
		}
		reason, edits := keyReason(f, ev)
		if edits && f.comp.ReadOnly() {
			// Read-only: the keys that edit do nothing; moving between the
			// segments still does.
			return false
		}
		if reason == behavior.ReasonPaste {
			f.paste = true
		}
		f.pending = reason
		defer func() { f.pending = 0 }()
		return baseKey(ev)
	}
	baseAction := out.OnAccessibilityAction
	out.OnAccessibilityAction = func(name string) {
		if baseAction == nil || f.comp.ReadOnly() {
			return
		}
		f.pending = behavior.ReasonIncrementPress
		if name == core.ActionDecrement {
			f.pending = behavior.ReasonDecrementPress
		}
		defer func() { f.pending = 0 }()
		agent.WithSource(cx, agent.SourceVirtual, func() { baseAction(name) })
	}
	out.OnFocus = primitive.Chain0(func() { f.focus.Set(k) }, out.OnFocus)
	out.OnBlur = primitive.Chain0(func() {
		if core.Untracked(cx, f.focus.Get) == k {
			f.focus.Set(none)
		}
	}, out.OnBlur)
	if fc := f.comp.Field(); fc != nil && out.AccessibilityDescriptionFunc == nil && out.AccessibilityDescription == "" {
		out.AccessibilityDescriptionFunc = fc.DescriptionText
	}
	// The keys and presses report the device that made them.
	return primitive.Part{Scope: cx}.Bind(out)
}

// keyReason is the reason of a key a segment hears, and whether it edits.
func keyReason(f *field, ev core.KeyEvent) (behavior.Reason, bool) {
	m := ev.Modifiers
	mod := m.Control && !m.Platform
	if core.Untracked(f.cx, f.cx.Env().AppleKeys) {
		mod = m.Platform && !m.Control
	}
	switch {
	case mod && !m.Alt && !m.Shift && ev.Key == "v":
		return behavior.ReasonPaste, true
	case m.Control || m.Platform || m.Alt:
		return 0, false
	}
	switch ev.Key {
	case "up", "down", "pageup", "pagedown", "home", "end":
		return behavior.ReasonStepKey, true
	case "left", "right", "tab":
		return 0, false
	}
	return behavior.ReasonInputChange, true
}
