// Package switchctl is a headless, unstyled switch built on core: a
// setting that is on or off and takes effect at once. Its import path
// is github.com/nsgo-dev/nsgo-ui/switch; switch is a Go keyword, so import
// it under a name such as switchctl.
//
//	switchctl.Root{Name: "wifi", DefaultChecked: true, View: core.View{Label: "Wi-Fi", Children: ...}}
//	  switchctl.Thumb{View: core.View{...}}
//
// A Root is a Tab stop of RoleSwitch; pressing it, Space or Enter flips it.
// Inside a form.Root it submits its state, true or false, under Name, or
// with a Value that Value while on and UncheckedValue, when set, while off;
// a required field misses it while off, and a reset puts its default back.
//
// Root renders its View as the switch itself, and the Thumb part goes
// anywhere inside it. The parts show the styling contract's states: their
// slot (switch, switch-thumb), "checked" or "unchecked", "disabled",
// "readonly", "required" and "invalid". Root registers a "switch" component with the active agent.Bridge exposing
// "checked" with the "setChecked" and "toggle" actions.
package switchctl

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Root is a switch. Its View defaults to RoleSwitch; View.Label names it
// for agents (the enclosing field's label when empty), View.Disabled
// disables it and View.OnPress runs on each press it takes.
type Root struct {
	View core.View
	// Checked makes the state controlled; OnCheckedChange must store it.
	Checked func() bool
	// DefaultChecked is the initial state when Checked is nil.
	DefaultChecked bool
	// OnCheckedChange runs before each change; Details.Cancel keeps the
	// current state.
	OnCheckedChange func(checked bool, details *primitive.Details)
	// OnCheckedCommit reports each change once it is applied; it cannot
	// cancel it.
	OnCheckedCommit func(checked bool, details *primitive.Details)
	// Controller, when set, reads and sets the checked state from outside.
	Controller *primitive.StateController[bool]
	// ReadOnly keeps the switch focusable but stops a person or an agent
	// from flipping it.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps the disabled switch a Tab stop; pressing
	// it still does nothing.
	FocusableWhenDisabled bool
	// Name is what an enclosing form.Root submits the switch under; empty
	// takes the enclosing field.Root's Name.
	Name string
	// Value is what the form submits while the switch is on; without it
	// the form gets its state, true or false.
	Value string
	// UncheckedValue is what the form submits while a switch with a Value
	// is off; nothing when empty.
	UncheckedValue string
	// As, when set, renders the bound view instead of the switch's own,
	// such as a styled switch made from one; the view's OnPress flips it.
	As func(v core.View) core.Node
}

type rootCtx struct {
	states func(slot string) func() core.PartStates
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/switch.Root", nil)

// Render implements core.Node.
func (s Root) Render(cx *core.Scope) core.Node {
	v := s.View
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "switch",
		Slot:      primitive.Slot("switch", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleSwitch,
		Disabled:  v.Disabled,
		ReadOnly:  s.ReadOnly,

		FocusableWhenDisabled: s.FocusableWhenDisabled,
	})
	// canceled records whether the last change's callback canceled it, so
	// an agent's write a controlled value does not follow is not one.
	canceled := false
	state := primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    s.Checked,
		Default:  s.DefaultChecked,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: func(next bool, d *primitive.Details) {
			if s.OnCheckedChange != nil {
				s.OnCheckedChange(next, d)
			}
			canceled = d.Canceled()
		},
		OnCommit: s.OnCheckedCommit,
	})
	s.Controller.Attach(cx, state)
	primitive.Expose(comp, "checked", state)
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
	comp.Action("toggle", func([]any) (any, error) { return set(!state.Peek()) })
	comp.Action("setChecked", func(args []any) (any, error) {
		checked, err := primitive.ArgBool(args, "setChecked")
		if err != nil {
			return nil, err
		}
		return set(checked)
	})
	primitive.RegisterState(comp, state, primitive.FormValue{
		Name: s.Name,
		Entries: func() []any {
			on := state.Get()
			switch {
			case s.Value == "":
				return []any{on}
			case on:
				return []any{s.Value}
			case s.UncheckedValue != "":
				return []any{s.UncheckedValue}
			}
			return nil
		},
		Empty: func() bool { return !state.Get() },
	})
	field := comp.Field()
	r := &rootCtx{states: primitive.CheckStates{Checked: state.Get, Disabled: primitive.Any(comp.Disabled, v.Disabled), ReadOnly: comp.ReadOnly,
		Invalid: comp.Invalid, Required: func() bool { return field != nil && field.IsRequired() }}.States}
	rootKey.Provide(cx, r)
	v = primitive.Part{
		Scope:      cx,
		Checked:    state.Get,
		PartStates: r.states(""),
		OnPress:    func(core.PressEvent) { state.Set(!state.Peek(), behavior.ReasonTriggerPress) },
	}.Bind(v)
	v = comp.Root(v)
	if s.As != nil {
		return s.As(v)
	}
	return Base(cx, v)
}

// Base renders a switch's bound view, whose OnPress takes each press, as
// the switch: a pressable view on core (primitive.Pressable). The name is
// kept from when it rendered a base.Switch.
func Base(_ *core.Scope, v core.View) core.Node { return primitive.Pressable(v) }

// Thumb is the knob inside a Root, skipped by assistive technology, which
// hears the switch's own state. It shows the switch's states, so its style
// can slide it across while "checked".
type Thumb struct {
	View core.View
}

// Render implements core.Node.
func (t Thumb) Render(cx *core.Scope) core.Node {
	r := rootKey.Use(cx)
	if r == nil {
		panic("switchctl.Thumb must be rendered inside switchctl.Root")
	}
	return primitive.Part{
		Slot:       primitive.Slot("switch", "thumb"),
		NoFocus:    true,
		Hidden:     func() bool { return true },
		PartStates: r.states(""),
	}.Bind(t.View)
}
