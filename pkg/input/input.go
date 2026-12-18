// Package input is a headless, unstyled single-line text input built on
// core.Input, with an optional Group around it and a Clear button.
//
//	input.Group{View: core.View{Style: row, Children: []core.Node{
//		input.Root{View: core.Input{Label: "Search", Placeholder: "Search"}, ClearOnEscape: true},
//		input.Clear{View: core.View{Label: "Clear search", Children: ...}},
//	}}}
//
// A Root owns its text, controlled through Value or uncontrolled from
// DefaultValue. OnValueChange runs before each change with its Reason
// (behavior.ReasonInputChange as the user types, behavior.ReasonPaste for a
// paste, ReasonClearPress for the Clear button, behavior.ReasonEscapeKey for
// Escape, behavior.ReasonReset for a form reset, behavior.ReasonImperative
// for a Controller or an agent) and its Source; Details.Cancel keeps the text,
// and the platform field goes back to it with the caret where it was before
// the refused edit, as it does when a controlled Value does not follow.
//
// With ClearOnEscape, Escape empties a filled input that has the focus
// (a key binding it holds while it has the focus), before an enclosing
// dialog or popover hears it, so a second Escape closes them. While an
// input method composes text, Escape is the input method's. Enter in the
// input runs View.OnSubmit and then submits an enclosing form.Root.
//
// A core.Input takes no data states, so the input shows none itself. A
// Group holds the input and its adornments, such as an icon, and shows
// data-slot "input-group" and the input's data states, "filled",
// "focused", "disabled", "readonly", "required" and "invalid" or "valid",
// for the box drawn around them. A Clear inside the Group is mounted only
// while the input is filled and editable; pressing it empties the input
// and gives it back the focus.
//
// Inside a field.Root the input takes the field's label, description,
// disabled, read-only, required and invalid states and validates against its
// constraints; inside a form.Root it submits its text under Name. It
// registers an "input" component with the active agent.Bridge exposing
// "value" (never a Masked input's) with the "setValue", "clear" and "submit"
// actions.
package input

import (
	"github.com/nsgo-dev/nsgo-ui/internal/textfield"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// ReasonClearPress is a press on an input's Clear button.
var ReasonClearPress = behavior.NewReason("clearPress")

// Root is a single-line text input. Its View is the platform field
// (core.Input); View.Label names it (the enclosing field's label, else its
// placeholder, when empty), View.Disabled disables it and View.Masked hides
// its characters and its value from agents. The Root owns View.Value and
// View.DefaultValue; View.OnChange runs after the Root took the text.
type Root struct {
	View core.Input
	// Value makes the text controlled; OnValueChange must store accepted
	// values.
	Value func() string
	// DefaultValue is the initial text when Value is nil.
	DefaultValue string
	// OnValueChange runs before each change; Details.Cancel keeps the text.
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and sets the text from outside.
	Controller *primitive.StateController[string]
	// Name is what an enclosing form.Root submits the text under; empty
	// takes the enclosing field.Root's Name.
	Name string
	// ReadOnly keeps the input focusable and its text selectable and
	// submitted, but stops a person or an agent from changing it, as
	// View.Readonly does.
	ReadOnly func() bool
	// ClearOnEscape makes Escape empty the filled input while it has the
	// focus, for behavior.ReasonEscapeKey, before an enclosing dialog
	// closes.
	ClearOnEscape bool
	// As, when set, renders the bound input instead of the platform field,
	// such as a styled field that renders it.
	As func(in core.Input) core.Node
}

// Render implements core.Node.
func (r Root) Render(cx *core.Scope) core.Node {
	in := r.View
	if in.Value != nil && r.Value == nil {
		r.Value = in.Value
	}
	if r.DefaultValue == "" {
		r.DefaultValue = in.DefaultValue
	}
	f := textfield.New(cx, textfield.Options{
		Kind:          "input",
		Input:         in,
		Value:         r.Value,
		DefaultValue:  r.DefaultValue,
		OnValueChange: r.OnValueChange,
		OnValueCommit: r.OnValueCommit,
		Controller:    r.Controller,
		Name:          r.Name,
		ReadOnly:      r.ReadOnly,
		ClearOnEscape: r.ClearOnEscape,
	})
	in = f.Bind(in)
	submit := in.OnSubmit
	if !in.Multiline {
		var enter *primitive.EnterSubmit
		in, enter = primitive.BindEnterSubmit(cx, in)
		in.OnSubmit = func(text string) {
			if submit != nil {
				submit(text)
			}
			enter.Submit()
		}
	}
	f.Comp.Action("submit", func([]any) (any, error) {
		v := f.State.Peek()
		if in.OnSubmit != nil {
			in.OnSubmit(v)
		}
		return v, nil
	})
	var out core.Node = in
	if r.As != nil {
		out = r.As(in)
	}
	return f.Render(out)
}

// Group holds a Root and its adornments, such as an icon and a Clear
// button, and shows its own slot ("input-group") and the input's states.
// Style it as the field's box.
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	link := textfield.ProvideGroup(cx)
	return primitive.Part{
		Slot: primitive.Slot("input", "group"),
		PartStates: func() core.PartStates {
			if f := link.Field(); f != nil {
				return f.States()
			}
			return core.PartStates{}
		},
	}.Bind(g.View)
}

// Clear is a button inside a Group that empties its input for
// ReasonClearPress and gives the input back the focus. It is mounted only
// while the input is filled, enabled and not read-only, and is named
// "Clear" unless View names it.
type Clear struct {
	View core.View
}

// Render implements core.Node.
func (c Clear) Render(cx *core.Scope) core.Node {
	link := textfield.GroupOf(cx)
	if link == nil {
		panic("input.Clear must be rendered inside input.Group")
	}
	return core.Show{
		When: func() bool {
			f := link.Field()
			return f != nil && f.Filled() && f.Editable()
		},
		Then: func(cx *core.Scope) core.Node {
			v := c.View
			if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
				v.Label = "Clear"
			}
			v = primitive.Part{
				Slot:  primitive.Slot("input", "clear"),
				Scope: cx,
				Role:  core.RoleButton,
				OnPress: func(core.PressEvent) {
					if f := core.Untracked(cx, link.Field); f != nil {
						f.Clear(ReasonClearPress)
					}
				},
			}.Bind(v)
			return primitive.Pressable(v)
		},
	}
}
