// Package toggle is a headless, unstyled two-state button and a group of
// them.
//
//	toggle.Root{DefaultPressed: true, View: core.View{Label: "Mute", Children: ...}}
//
//	toggle.Group{View: core.View{Label: "Format"}, Multiple: true, Children: ...}
//	  toggle.Item{Value: "bold", View: core.View{Label: "Bold", ...}}
//
// A Root is a button reporting its pressed state; pressing it,
// Enter or Space flips it. It registers a "toggle" component with the active
// agent.Bridge exposing "pressed" with the "toggle" and "setPressed" actions.
//
// A Group holds Items behind a single Tab stop: arrow keys along
// Group.Orientation move the focus between enabled items (Left and Right
// mirrored in RTL), Home and End jump to the ends, and pressing an item
// flips it. Without Multiple pressing an item releases the pressed one, and
// pressing the pressed item releases it. The Group registers a "togglegroup"
// component exposing the pressed values as "value", the items as Items and a
// "setValue" action taking the values to press.
package toggle

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Root is a toggle button owning its pressed state. Its View defaults to
// RoleButton; View.Label names it for agents and View.Disabled blocks user
// and agent changes.
type Root struct {
	View core.View
	// Pressed makes the state controlled; OnPressedChange must store it.
	Pressed func() bool
	// DefaultPressed is the initial state when Pressed is nil.
	DefaultPressed bool
	// OnPressedChange runs before each change; Details.Cancel keeps the
	// current state.
	OnPressedChange func(pressed bool, details *primitive.Details)
	// OnPressedCommit reports each change once it is applied; it cannot
	// cancel it.
	OnPressedCommit func(pressed bool, details *primitive.Details)
	// Controller, when set, reads and sets the pressed state from outside.
	Controller *primitive.StateController[bool]
	// ReadOnly keeps the button focusable but stops a person or an agent
	// from flipping it.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps the disabled button a Tab stop; pressing
	// it still does nothing.
	FocusableWhenDisabled bool
}

// Render implements core.Node.
func (t Root) Render(cx *core.Scope) core.Node {
	v := t.View
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "toggle",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       primitive.RefOr(v.Ref),
		Role:      core.RoleButton,
		Disabled:  v.Disabled,
		ReadOnly:  t.ReadOnly,

		FocusableWhenDisabled: t.FocusableWhenDisabled,
	})
	state := primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    t.Pressed,
		Default:  t.DefaultPressed,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: t.OnPressedChange,
		OnCommit: t.OnPressedCommit,
	})
	t.Controller.Attach(cx, state)
	primitive.Expose(comp, "pressed", state)
	set := func(pressed bool) (any, error) {
		if !state.Set(pressed, behavior.ReasonImperative) && state.Peek() != pressed {
			if err := primitive.Blocked(comp, state, behavior.ReasonImperative); err != nil {
				return nil, err
			}
			return nil, primitive.ErrCanceled
		}
		return pressed, nil
	}
	comp.Action("toggle", func([]any) (any, error) { return set(!state.Peek()) })
	comp.Action("setPressed", func(args []any) (any, error) {
		pressed, err := primitive.ArgBool(args, "setPressed")
		if err != nil {
			return nil, err
		}
		return set(pressed)
	})
	return primitive.Part{
		Scope:   cx,
		Pressed: state.Get,
		OnPress: func(core.PressEvent) { state.Set(!state.Peek(), behavior.ReasonTriggerPress) },
	}.Bind(comp.Root(v))
}

type groupCtx struct {
	comp     *primitive.Component
	state    *primitive.State[[]string]
	items    *primitive.ItemSet
	roving   *behavior.RovingFocus
	multiple bool
}

var groupKey = core.NewKey[*groupCtx]("nsgo-ui/toggle.Group", nil)

// Group owns the pressed values of its Items. Its View defaults to
// RoleGroup; View.Label names the group for agents and View.Disabled
// disables every item.
type Group struct {
	View core.View
	// Value makes the pressed values controlled; OnValueChange must store
	// them.
	Value func() []string
	// DefaultValue is the initially pressed values when Value is nil.
	DefaultValue []string
	// OnValueChange runs before each change with the pressed values in item
	// order; Details.Cancel keeps the current ones.
	OnValueChange func(value []string, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value []string, details *primitive.Details)
	// Controller, when set, reads and sets the value from outside.
	Controller *primitive.StateController[[]string]
	// ReadOnly keeps the control focusable but stops a person or an agent
	// from changing its value.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps disabled items reachable with the
	// keyboard; pressing them still does nothing.
	FocusableWhenDisabled bool
	// Multiple lets several items be pressed at once.
	Multiple bool
	// Orientation picks the arrow keys that move between items.
	Orientation primitive.Orientation
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	v := g.View
	v.Ref = primitive.RefOr(v.Ref)
	r := &groupCtx{multiple: g.Multiple, items: primitive.NewItemSet(cx)}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "togglegroup",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleGroup,
		Disabled:  v.Disabled,
		ReadOnly:  g.ReadOnly,
		Closed:    true,

		FocusableWhenDisabled: g.FocusableWhenDisabled,
	})
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[[]string]{
		Value:    g.Value,
		Default:  slices.Clone(g.DefaultValue),
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnChange: g.OnValueChange,
		OnCommit: g.OnValueCommit,
	}, slices.Equal[[]string])
	g.Controller.Attach(cx, r.state)
	r.roving = behavior.NewRovingFocus(cx, behavior.RovingOptions{
		Axis:     g.Orientation.Axis(),
		HomeKeys: true,
		Manual:   true,

		FocusableWhenDisabled: g.FocusableWhenDisabled,
	})
	primitive.Expose(r.comp, "value", r.state)
	r.comp.SetItems(r.items.Items)
	r.comp.SetState(func() map[string]any {
		return map[string]any{"multiple": g.Multiple, "orientation": g.Orientation.String()}
	})
	r.comp.Action("setValue", r.setValue)
	groupKey.Provide(cx, r)
	v = r.comp.Root(v)
	v.Children = append(slices.Clone(v.Children), r.roving.Keys())
	return v
}

// setValue is the agent action pressing exactly the items its arguments
// name by value or label.
func (r *groupCtx) setValue(args []any) (any, error) {
	wants, err := primitive.ArgStrings(args, "setValue")
	if err != nil {
		return nil, err
	}
	if !r.multiple && len(wants) > 1 {
		return nil, fmt.Errorf("togglegroup %q presses one item at a time", r.comp.Label())
	}
	items := r.items.Items()
	var picked []string
	for _, want := range wants {
		i := primitive.FindItem(items, want)
		switch {
		case i < 0:
			return nil, fmt.Errorf("unknown togglegroup item %q", want)
		case items[i].Disabled:
			return nil, fmt.Errorf("togglegroup item %q is disabled", items[i].Label)
		}
		picked = append(picked, items[i].Value)
	}
	next := r.ordered(picked)
	if !r.state.Set(next, behavior.ReasonImperative) && !slices.Equal(r.state.Peek(), next) {
		if err := primitive.Blocked(r.comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		return nil, primitive.ErrCanceled
	}
	return next, nil
}

// ordered returns values without duplicates in item order, those of no item
// last.
func (r *groupCtx) ordered(values []string) []string {
	out := []string{}
	for _, v := range r.items.Values() {
		if slices.Contains(values, v) && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	for _, v := range values {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// flip presses or releases value's item for reason.
func (r *groupCtx) flip(value string, reason behavior.Reason) {
	r.state.Update(func(cur []string) []string {
		switch {
		case slices.Contains(cur, value):
			return slices.DeleteFunc(slices.Clone(cur), func(v string) bool { return v == value })
		case r.multiple:
			return r.ordered(append(slices.Clone(cur), value))
		}
		return []string{value}
	}, reason)
}

// Item is one toggle button of a Group, pressed while Value is in the
// group's value. Its View defaults to RoleButton; View.Label names it for
// agents (Value when empty) and View.Disabled skips it.
type Item struct {
	View  core.View
	Value string
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := groupKey.Use(cx)
	if r == nil {
		panic("toggle.Item must be rendered inside toggle.Group")
	}
	pressed := func() bool { return slices.Contains(r.state.Get(), it.Value) }
	disabled := primitive.Any(r.comp.Disabled, it.View.Disabled)
	v := primitive.Part{
		Scope:    cx,
		Role:     core.RoleButton,
		Pressed:  pressed,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnPress:  func(core.PressEvent) { r.flip(it.Value, behavior.ReasonItemPress) },

		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}.Bind(it.View)
	v = r.roving.Bind(cx, v, behavior.RovingItem{Current: pressed, Disabled: disabled})
	r.items.Add(cx, v.Ref, it.Value, primitive.LabelOf(it.View, it.Value), disabled)
	return v
}
