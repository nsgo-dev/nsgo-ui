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
// pressing the pressed item releases it only with Deselectable. An Item's
// OnPressedChange runs before the Group's OnValueChange and can cancel the
// change too. Inside a form.Root the Group submits one entry per pressed
// value under Name, and a reset presses its default values again for
// behavior.ReasonReset. The Group registers a "togglegroup" component
// exposing the pressed values as "value", the items as Items and a
// "setValue" action taking the values to press.
//
// Icon is the decorative icon of a Root or an Item, showing the "pressed"
// or "unpressed" data state, so one icon can be drawn for each state.
package toggle

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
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
	pressedKey.Provide(cx, &pressedCtx{pressed: state.Get, disabled: comp.Disabled})
	// The press goes in first, so a disabled button kept focusable
	// stays a Tab stop and ignores it.
	return comp.Root(primitive.Part{
		Scope:   cx,
		Pressed: state.Get,
		OnPress: func(core.PressEvent) { state.Set(!state.Peek(), behavior.ReasonTriggerPress) },
	}.Bind(v))
}

type pressedCtx struct {
	pressed  func() bool
	disabled func() bool
}

var pressedKey = core.NewKey[*pressedCtx]("nsgo-ui/toggle.pressed", nil)

// Icon is a decorative icon inside a Root or an Item, skipped by assistive
// technology, which hears the button's pressed state. It shows the
// "pressed" or "unpressed" data state and the button's disabled state, so
// its style can draw an outline icon for one and a filled one for the
// other; Mirror flips it in right-to-left layouts, with the "mirror" data
// state.
type Icon struct {
	View   core.View
	Mirror bool
}

// Render implements core.Node.
func (i Icon) Render(cx *core.Scope) core.Node {
	b := pressedKey.Use(cx)
	if b == nil {
		panic("toggle.Icon must be rendered inside toggle.Root or toggle.Item")
	}
	v := i.View
	if i.Mirror {
		v = primitive.Mirror(cx, v)
	}
	return primitive.Part{
		NoFocus: true,
		Hidden:  func() bool { return true },
		PartStates: func() core.PartStates {
			data := "unpressed"
			if b.pressed() {
				data = "pressed"
			}
			return core.PartStates{Disabled: b.disabled != nil && b.disabled(), Data: []string{data}}
		},
	}.Bind(v)
}

type groupCtx struct {
	comp     *primitive.Component
	state    *primitive.State[[]string]
	items    *primitive.ItemSet
	roving   *behavior.RovingFocus
	multiple bool
	// deselectable lets a single-press group release its pressed item.
	deselectable bool
	// hooks are the Items' OnPressedChange by value.
	hooks map[string]func(bool, *primitive.Details)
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
	// Deselectable lets a single-press group release its pressed item, by
	// pressing it again or by an agent's setValue with no values; without
	// it, once an item is pressed one stays pressed. Multiple groups can
	// always release every item.
	Deselectable bool
	// Name is what an enclosing form.Root submits the pressed values under,
	// one entry each; empty takes the enclosing field.Root's Name.
	Name string
	// Orientation picks the arrow keys that move between items.
	Orientation primitive.Orientation
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	v := g.View
	v.Ref = primitive.RefOr(v.Ref)
	r := &groupCtx{
		multiple:     g.Multiple,
		deselectable: g.Deselectable || g.Multiple,
		items:        primitive.NewItemSet(cx),
		hooks:        map[string]func(bool, *primitive.Details){},
	}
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
		OnChange: func(next []string, d *primitive.Details) {
			r.itemsChange(next, d)
			if !d.Canceled() && g.OnValueChange != nil {
				g.OnValueChange(next, d)
			}
		},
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
	primitive.RegisterState(r.comp, r.state, primitive.FormValue{
		Name: g.Name,
		Entries: func() []any {
			var out []any
			for _, v := range r.state.Get() {
				out = append(out, v)
			}
			return out
		},
		Focus: func() { r.items.FocusFirst(r.roving) },
	})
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
	if len(wants) == 0 && !r.deselectable && len(r.state.Peek()) > 0 {
		return nil, fmt.Errorf("togglegroup %q keeps one item pressed", r.comp.Label())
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
		case slices.Contains(cur, value) && !r.deselectable:
			return cur
		case slices.Contains(cur, value):
			return slices.DeleteFunc(slices.Clone(cur), func(v string) bool { return v == value })
		case r.multiple:
			return r.ordered(append(slices.Clone(cur), value))
		}
		return []string{value}
	}, reason)
}

// itemsChange runs the OnPressedChange of each Item next presses or
// releases, in item order, until one cancels d.
func (r *groupCtx) itemsChange(next []string, d *primitive.Details) {
	cur := r.state.Peek()
	for _, v := range r.items.Values() {
		hook := r.hooks[v]
		was, now := slices.Contains(cur, v), slices.Contains(next, v)
		if hook == nil || was == now {
			continue
		}
		hook(now, d)
		if d.Canceled() {
			return
		}
	}
}

// Item is one toggle button of a Group, pressed while Value is in the
// group's value. Its View defaults to RoleButton; View.Label names it for
// agents (Value when empty) and View.Disabled skips it.
type Item struct {
	View  core.View
	Value string
	// OnPressedChange runs before the Group's OnValueChange whenever a
	// change presses or releases this item, with the same Details;
	// Details.Cancel keeps the group's value.
	OnPressedChange func(pressed bool, details *primitive.Details)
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
	if hook := it.OnPressedChange; hook != nil {
		r.hooks[it.Value] = hook
		cx.Cleanup(func() { delete(r.hooks, it.Value) })
	}
	pressedKey.Provide(cx, &pressedCtx{pressed: pressed, disabled: disabled})
	return v
}
