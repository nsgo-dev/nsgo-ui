// Package radiogroup is a headless, unstyled radio group: a Root holding the
// checked value and Item radios sharing a single Tab stop.
//
//	radiogroup.Root{View: core.View{Label: "Plan"}, DefaultValue: "free", Children: ...}
//	  radiogroup.Item{Value: "free", View: core.View{Label: "Free", ...}}
//
// Arrow keys move focus to the previous or next enabled radio and check it,
// Left and Right mirrored in RTL; disabled radios are skipped.
//
// Root registers a "radiogroup" component with the active agent.Bridge
// exposing "value", the radios as Items and a "setValue" action.
package radiogroup

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type rootCtx struct {
	comp   *primitive.Component
	choice *primitive.Choice
	items  *primitive.ItemSet
	roving *behavior.RovingFocus
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/radiogroup.Root", nil)

// Root owns the checked value. Its View defaults to RoleRadioGroup;
// View.Label names the group for agents and View.Disabled disables every
// radio.
type Root struct {
	View core.View
	// Value makes the group controlled; OnValueChange must store it.
	Value func() string
	// DefaultValue is the initially checked value when Value is nil; empty
	// checks nothing.
	DefaultValue string
	// OnValueChange runs before each change; Details.Cancel keeps the
	// current radio.
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and sets the value from outside.
	Controller *primitive.StateController[string]
	// Name is what an enclosing form.Root submits the value under; empty
	// takes the enclosing field.Root's Name.
	Name string
	// ReadOnly keeps the control focusable but stops a person or an agent
	// from changing its value.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps disabled items reachable with the
	// keyboard; pressing them still does nothing.
	FocusableWhenDisabled bool
}

// Render implements core.Node.
func (g Root) Render(cx *core.Scope) core.Node {
	v := g.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "radiogroup",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleRadioGroup,
		Disabled:  v.Disabled,
		ReadOnly:  g.ReadOnly,
		Closed:    true,

		FocusableWhenDisabled: g.FocusableWhenDisabled,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    g.Value,
		Default:  g.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: g.OnValueChange,
		OnCommit: g.OnValueCommit,
	})
	g.Controller.Attach(cx, state)
	items := primitive.NewItemSet(cx)
	r := &rootCtx{
		comp:   comp,
		choice: primitive.NewChoice(comp, state, items.Items),
		items:  items,
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{FocusableWhenDisabled: g.FocusableWhenDisabled}),
	}
	primitive.RegisterState(comp, state, primitive.FormValue{
		Name:    g.Name,
		Entries: func() []any { return choiceEntries(state.Get()) },
		Focus:   func() { items.FocusFirst(r.roving) },
	})
	rootKey.Provide(cx, r)
	v = comp.Root(v)
	v.Children = append(slices.Clone(v.Children), r.roving.Keys())
	return v
}

// Item is one radio checking Value when pressed. Its View defaults to
// RoleRadio; View.Label names it for agents (Value when empty) and
// View.Disabled skips it.
type Item struct {
	View  core.View
	Value string
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := rootKey.Use(cx)
	if r == nil {
		panic("radiogroup.Item must be rendered inside radiogroup.Root")
	}
	checked := func() bool { return r.choice.Is(it.Value) }
	disabled := primitive.Any(r.comp.Disabled, it.View.Disabled)
	v := primitive.Part{
		Scope:    cx,
		ReadOnly: r.comp.ReadOnly,
		Role:     core.RoleRadio,
		Checked:  checked,
		Disabled: r.comp.Disabled,
		OnPress:  func(core.PressEvent) { _, _ = r.choice.Select(it.Value, behavior.ReasonItemPress) },

		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}.Bind(it.View)
	v = r.roving.Bind(cx, v, behavior.RovingItem{
		Current:  checked,
		Disabled: disabled,
		Activate: func() { _, _ = r.choice.Select(it.Value, behavior.ReasonListNavigation) },
	})
	r.items.Add(cx, v.Ref, it.Value, primitive.LabelOf(it.View, it.Value), disabled)
	return v
}

// choiceEntries submits the chosen value, nothing while none is.
func choiceEntries(v string) []any {
	if v == "" {
		return nil
	}
	return []any{v}
}
