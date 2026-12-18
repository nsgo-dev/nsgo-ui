// Package radiogroup is a headless, unstyled radio group: a Root holding the
// checked value and Item radios sharing a single Tab stop.
//
//	radiogroup.Root{View: core.View{Label: "Plan"}, DefaultValue: "free", Children: ...}
//	  radiogroup.Item{Value: "free", View: core.View{Label: "Free", ...}}
//
// Arrow keys move focus to the previous or next enabled radio and check it,
// Left and Right mirrored in RTL, wrapping around unless NoLoop; disabled
// radios are skipped. With ReadOnly the arrows move the focus only. An
// Indicator inside an Item shows while it is checked, with "starting-style" and
// "ending-style" motion phases for its transitions. Inside a form.Root the value
// is submitted under Name.
//
// Root registers a "radiogroup" component with the active agent.Bridge
// exposing "value", the radios as Items and a "setValue" action.
package radiogroup

import (
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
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
	// NoLoop stops the arrow keys at the first and last radios instead of
	// wrapping around.
	NoLoop bool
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
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			NoWrap: g.NoLoop,

			FocusableWhenDisabled: g.FocusableWhenDisabled,
		}),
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
	itemKey.Provide(cx, &itemCtx{checked: checked, disabled: disabled})
	return v
}

type itemCtx struct {
	checked  func() bool
	disabled func() bool
}

var itemKey = core.NewKey[*itemCtx]("nsgo-ui/radiogroup.Item", nil)

// Indicator is the mark inside an Item, as a radio's dot: it is mounted
// while the item is checked, or always with KeepMounted, and skipped by
// assistive technology, which hears the radio's own state. As the item is
// checked it shows the "starting-style" data state for one commit, so a
// transition starts from those styles, and as it is unchecked it stays
// mounted in "ending-style" until its transition ends (behavior.Presence). It
// shows "checked" or "unchecked" and the item's disabled state.
type Indicator struct {
	View core.View
	// KeepMounted keeps it mounted while unchecked, for styles of its own
	// for the unchecked state.
	KeepMounted bool
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	it := itemKey.Use(cx)
	if it == nil {
		panic("radiogroup.Indicator must be rendered inside radiogroup.Item")
	}
	p := behavior.NewPresence(cx, behavior.PresenceOptions{Present: it.checked})
	part := primitive.Part{
		NoFocus: true,
		Hidden:  func() bool { return true },
		PartStates: func() core.PartStates {
			s := core.PartStates{Checked: it.checked(), Disabled: it.disabled != nil && it.disabled()}
			if s.Checked {
				s.Data = []string{"checked"}
			} else {
				s.Data = []string{"unchecked"}
			}
			return s
		},
	}
	return core.Show{
		When: func() bool { return i.KeepMounted || p.Mounted() },
		Then: func(cx *core.Scope) core.Node { return p.Bind(cx, part.Bind(i.View)) },
	}
}

// choiceEntries submits the chosen value, nothing while none is.
func choiceEntries(v string) []any {
	if v == "" {
		return nil
	}
	return []any{v}
}
