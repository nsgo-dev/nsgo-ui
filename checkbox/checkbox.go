// Package checkbox is a headless, unstyled checkbox built on base.Checkbox,
// with an indeterminate state, a group of checkboxes and a parent checkbox
// that checks them all.
//
//	checkbox.Root{View: core.View{Label: "Accept terms", Children: ...}, Name: "terms"}
//	  checkbox.Indicator{View: core.View{Children: ...}}
//
//	checkbox.Group{View: core.View{Label: "Toppings"}, DefaultValue: []string{"cheese"}, Name: "toppings", Children: ...}
//	  checkbox.Root{Parent: true, View: core.View{Label: "All toppings"}}
//	  checkbox.Root{Value: "cheese", View: core.View{Label: "Cheese"}}
//	  checkbox.Root{Value: "olives", View: core.View{Label: "Olives"}}
//
// A Root is a Tab stop of RoleCheckbox. Pressing it or Space checks an
// unchecked or indeterminate checkbox and unchecks a checked one; Enter
// does nothing, as the WAI-ARIA checkbox pattern says. Indeterminate shows
// it neither checked nor unchecked until the app clears it. Inside a
// form.Root it submits its checked state, true or false, under Name, or
// with a Value that Value while checked and UncheckedValue, when set,
// while unchecked; a required field misses it while unchecked.
//
// Inside a Group a Root with a Value is checked while the group's value
// holds it, and the Group, not the Root, submits the checked values. A
// Root with Parent checks every enabled checkbox of the group (AllValues,
// else the ones rendered) when any is unchecked and unchecks them all
// otherwise; it is checked while they all are and indeterminate while only
// some are. Disabled checkboxes keep their state and do not count.
//
// Root renders a base.Checkbox; its indicator box is left out, since the
// Indicator part takes its place anywhere inside the Root. The parts show
// the styling contract's states: their slot (checkbox, checkbox-indicator,
// checkbox-group), "checked", "unchecked" or "indeterminate", "disabled",
// "readonly", "required" and "invalid". Root registers a "checkbox"
// component with the active agent.Bridge exposing "checked" with the
// "setChecked" and "toggle" actions; a Group registers a "checkboxgroup"
// exposing "value", the checkboxes as Items and a "setValue" action.
package checkbox

import (
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Root is a checkbox. Its View defaults to RoleCheckbox; View.Label names it
// for agents (the enclosing field's label when empty), View.Disabled
// disables it and View.OnPress runs on each press it takes.
type Root struct {
	View core.View
	// Checked makes the state controlled; OnCheckedChange must store it.
	// Inside a Group the group's value holds it instead.
	Checked func() bool
	// DefaultChecked is the initial state when Checked is nil.
	DefaultChecked bool
	// Indeterminate shows the checkbox neither checked nor unchecked while
	// it returns true; a press then checks it. The app clears it.
	Indeterminate func() bool
	// OnCheckedChange runs before each change; Details.Cancel keeps the
	// current state.
	OnCheckedChange func(checked bool, details *primitive.Details)
	// OnCheckedCommit reports each change once it is applied; it cannot
	// cancel it.
	OnCheckedCommit func(checked bool, details *primitive.Details)
	// Controller, when set, reads and sets the checked state from outside.
	Controller *primitive.StateController[bool]
	// ReadOnly keeps the checkbox focusable but stops a person or an agent
	// from changing it.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps the disabled checkbox a Tab stop; pressing
	// it still does nothing.
	FocusableWhenDisabled bool
	// Name is what an enclosing form.Root submits the checkbox under; empty
	// takes the enclosing field.Root's Name. A checkbox of a Group submits
	// nothing itself.
	Name string
	// Value is what the form submits while it is checked, and inside a
	// Group the value it stands for; without it the form gets the checked
	// state, true or false.
	Value string
	// UncheckedValue is what the form submits while a checkbox with a Value
	// is unchecked; nothing when empty.
	UncheckedValue string
	// Parent makes it a Group's select-all checkbox.
	Parent bool
	// As, when set, renders the bound view instead of a base.Checkbox, such
	// as a styled checkbox made from one; the view's OnPress toggles it.
	As func(v core.View) core.Node
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	v := c.View
	g := groupKey.Use(cx)
	inGroup := g != nil && (c.Parent || c.Value != "")
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "checkbox",
		Slot:      primitive.Slot("checkbox", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleCheckbox,
		Disabled:  groupDisabled(g, v.Disabled),
		ReadOnly:  groupReadOnly(g, c.ReadOnly),

		FocusableWhenDisabled: c.FocusableWhenDisabled,
	})
	indeterminate := c.Indeterminate
	opts := primitive.StateOptions[bool]{
		Value:    c.Checked,
		Default:  c.DefaultChecked,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: c.OnCheckedChange,
		OnCommit: c.OnCheckedCommit,
	}
	switch {
	case inGroup && c.Parent:
		opts.Value = func() bool { return g.allChecked() }
		indeterminate = func() bool { return g.someChecked() && !g.allChecked() }
		opts.OnChange = g.parentChange(c.OnCheckedChange)
	case inGroup:
		value := c.Value
		opts.Value = func() bool { return slices.Contains(g.state.Get(), value) }
		opts.OnChange = g.itemChange(value, c.OnCheckedChange)
	}
	// canceled records whether the last change's callbacks canceled it, so
	// an agent's write a controlled value does not follow is not one.
	canceled := false
	if change := opts.OnChange; change != nil {
		opts.OnChange = func(next bool, d *primitive.Details) { change(next, d); canceled = d.Canceled() }
	}
	state := primitive.NewState(cx, opts)
	c.Controller.Attach(cx, state)
	mixed := func() bool { return indeterminate != nil && indeterminate() }
	primitive.Expose(comp, "checked", state)
	comp.SetState(func() map[string]any {
		if mixed() {
			return map[string]any{"indeterminate": true}
		}
		return nil
	})
	set := func(checked bool) (any, error) {
		canceled = false
		if !state.Set(checked, behavior.ReasonImperative) && state.Peek() != checked {
			if err := primitive.Blocked(comp, state, behavior.ReasonImperative); err != nil {
				return nil, err
			}
			if canceled {
				return nil, primitive.ErrCanceled
			}
		}
		return checked, nil
	}
	comp.Action("toggle", func([]any) (any, error) { return set(core.Untracked(cx, mixed) || !state.Peek()) })
	comp.Action("setChecked", func(args []any) (any, error) {
		checked, err := primitive.ArgBool(args, "setChecked")
		if err != nil {
			return nil, err
		}
		return set(checked)
	})
	disabled := primitive.Any(comp.Disabled, v.Disabled)
	if inGroup && !c.Parent {
		g.add(cx, comp.Ref(), c.Value, primitive.LabelOf(v, c.Value), disabled)
	} else if !inGroup {
		primitive.RegisterState(comp, state, primitive.FormValue{
			Name:    c.Name,
			Entries: entries(state.Get, c.Value, c.UncheckedValue),
			Empty:   func() bool { return !state.Get() },
		})
	}
	field := comp.Field()
	ctx := &rootCtx{checked: state.Get, mixed: mixed, disabled: disabled, readOnly: comp.ReadOnly,
		invalid: comp.Invalid, required: func() bool { return field != nil && field.IsRequired() }}
	rootKey.Provide(cx, ctx)

	v.Indeterminate = mixed
	v = primitive.Part{
		Scope:      cx,
		Checked:    func() bool { return state.Get() && !mixed() },
		PartStates: ctx.states(""),
		OnPress: func(core.PressEvent) {
			state.Set(core.Untracked(cx, mixed) || !state.Peek(), behavior.ReasonTriggerPress)
		},
		// Enter never toggles a checkbox; Space does.
		OnKeyDown: func(e core.KeyEvent) bool { return e.Key == "enter" },
	}.Bind(v)
	v = comp.Root(v)
	if c.As != nil {
		return c.As(v)
	}
	return Base(cx, v)
}

// Base renders a checkbox's bound view as a base.Checkbox, its OnPress
// taking each press, without base's indicator box.
func Base(cx *core.Scope, v core.View) core.Node {
	press := v.OnPress
	v.OnPress = nil
	b := base.Checkbox{
		Ref: v.Ref, LabelledBy: v.LabelledBy, Hooks: primitive.Hooks(v),
		Invalid: v.Invalid, Checked: v.Checked, Indeterminate: v.Indeterminate, Disabled: v.Disabled,
		OnChangeEvent: func(_ bool, e core.PressEvent) {
			if press != nil {
				press(e)
			}
		},
		Role:  v.Role,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc,
		IndicatorStyle: core.Style{Display: core.DisplayNone},
		Children:       v.Children,
		Label:          v.Label, LabelFunc: v.LabelFunc, Hint: v.Hint, HintFunc: v.HintFunc,
		TestID: v.TestID, HitSlop: v.HitSlop, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}
	return primitive.Adopt(cx, b, v)
}

type rootCtx struct {
	checked, mixed, disabled, readOnly, invalid, required func() bool
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/checkbox.Root", nil)

// states returns the part states of a checkbox's part: its slot when set,
// the checked state, "disabled", "readonly", "required" and "invalid".
func (r *rootCtx) states(slot string) func() core.PartStates {
	return func() core.PartStates {
		var s core.PartStates
		switch {
		case r.mixed():
			s.Indeterminate = true
			s.Data = append(s.Data, primitive.DataIndeterminate)
		case r.checked():
			s.Checked = true
			s.Data = append(s.Data, primitive.DataChecked)
		default:
			s.Data = append(s.Data, primitive.DataUnchecked)
		}
		if slot != "" {
			s.Data = append(s.Data, primitive.DataValue(primitive.DataSlot, slot))
		}
		for _, st := range []struct {
			on   func() bool
			name string
		}{{r.disabled, primitive.DataDisabled}, {r.readOnly, primitive.DataReadOnly}, {r.required, primitive.DataRequired}, {r.invalid, primitive.DataInvalid}} {
			if st.on != nil && st.on() {
				s.Data = append(s.Data, st.name)
			}
		}
		s.Disabled = r.disabled()
		return s
	}
}

// Indicator is the mark inside a Root, as a check or a dash: it is mounted
// while the checkbox is checked or indeterminate, or always with
// KeepMounted, and skipped by assistive technology, which hears the
// checkbox's own state. As it appears it shows the "starting-style" data
// state for one commit, and as the checkbox is unchecked it stays mounted
// in "ending-style" until its transition ends (behavior.Presence).
type Indicator struct {
	View core.View
	// KeepMounted keeps it mounted while unchecked, for styles of its own
	// for the unchecked state.
	KeepMounted bool
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	r := rootKey.Use(cx)
	if r == nil {
		panic("checkbox.Indicator must be rendered inside checkbox.Root")
	}
	shown := func() bool { return r.checked() || r.mixed() }
	p := behavior.NewPresence(cx, behavior.PresenceOptions{Present: shown})
	part := primitive.Part{
		Slot:       primitive.Slot("checkbox", "indicator"),
		NoFocus:    true,
		Hidden:     func() bool { return true },
		PartStates: r.states(""),
	}
	return core.Show{
		When: func() bool { return i.KeepMounted || p.Mounted() },
		Then: func(cx *core.Scope) core.Node { return p.Bind(cx, part.Bind(i.View)) },
	}
}

// entries submits checked as a bool, or without one Value while checked and
// UncheckedValue, when set, while unchecked.
func entries(checked func() bool, value, unchecked string) func() []any {
	return func() []any {
		on := checked()
		switch {
		case value == "":
			return []any{on}
		case on:
			return []any{value}
		case unchecked != "":
			return []any{unchecked}
		}
		return nil
	}
}
