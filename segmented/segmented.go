// Package segmented is a headless, unstyled segmented control: a Root
// holding one required choice among Item segments behind a single Tab stop.
//
//	segmented.Root{View: core.View{Label: "View"}, DefaultValue: "list", Children: ...}
//	  segmented.Item{Value: "list", View: core.View{Label: "List", ...}}
//
// Arrow keys along Root.Orientation, horizontal by default, move the focus
// to the previous or next enabled segment and select it, Left and Right
// mirrored in RTL; Home and End jump to the ends and disabled segments are
// skipped. Once a segment is selected the choice cannot be cleared: pressing
// the selected segment keeps it.
//
// An Indicator inside the Root follows the selected segment's rectangle, as
// a sliding thumb, or the hovered segment's with FollowHover, and shows
// which way the selection moved. With ReadOnly the arrow keys move the
// focus only. Inside a form.Root the value is submitted under Name.
//
// Root registers a "segmented" component with the active agent.Bridge
// exposing "value", the segments as Items and a "setValue" action.
package segmented

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type rootCtx struct {
	comp   *primitive.Component
	choice *primitive.Choice
	items  *primitive.ItemSet
	roving *behavior.RovingFocus
	ind    *primitive.Indicator
	refs   map[string]*core.Ref
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/segmented.Root", nil)

// Root owns the selected value. Its View defaults to RoleRadioGroup;
// View.Label names the control for agents and View.Disabled disables every
// segment.
type Root struct {
	View core.View
	// Value makes the control controlled; OnValueChange must store it.
	Value func() string
	// DefaultValue is the initially selected value when Value is nil; empty
	// selects nothing until a segment is picked.
	DefaultValue string
	// OnValueChange runs before each change; Details.Cancel keeps the
	// current segment.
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
	// Orientation picks the arrow keys that move between segments.
	Orientation primitive.Orientation
}

// Render implements core.Node.
func (s Root) Render(cx *core.Scope) core.Node {
	v := s.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "segmented",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleRadioGroup,
		Disabled:  v.Disabled,
		ReadOnly:  s.ReadOnly,
		Closed:    true,

		FocusableWhenDisabled: s.FocusableWhenDisabled,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    s.Value,
		Default:  s.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: s.OnValueChange,
		OnCommit: s.OnValueCommit,
	})
	s.Controller.Attach(cx, state)
	items := primitive.NewItemSet(cx)
	r := &rootCtx{
		comp:   comp,
		choice: primitive.NewChoice(comp, state, items.Items),
		items:  items,
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     s.Orientation.Axis(),
			HomeKeys: true,

			FocusableWhenDisabled: s.FocusableWhenDisabled,
		}),
		refs: map[string]*core.Ref{},
	}
	r.ind = primitive.NewIndicator(cx, primitive.IndicatorOptions{
		Container: v.Ref,
		Selected:  func() *core.Ref { return r.refs[state.Get()] },
	})
	comp.SetState(func() map[string]any {
		return map[string]any{"orientation": s.Orientation.String()}
	})
	// A required choice: the agent action refuses to clear it.
	comp.Action("setValue", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(want) == "" {
			return nil, fmt.Errorf("segmented %q requires a segment", comp.Label())
		}
		it, err := r.choice.Select(want, behavior.ReasonImperative)
		if err != nil {
			return nil, err
		}
		return it.Value, nil
	})
	primitive.RegisterState(comp, state, primitive.FormValue{
		Name:    s.Name,
		Entries: func() []any { return choiceEntries(state.Get()) },
		Focus:   func() { items.FocusFirst(r.roving) },
	})
	rootKey.Provide(cx, r)
	v = r.ind.BindContainer(comp.Root(v))
	v.Children = append(slices.Clone(v.Children), r.roving.Keys())
	return v
}

// Item is one segment selecting Value when pressed. Its View defaults to
// RoleRadio and reports the selected state; View.Label names it for agents
// (Value when empty) and View.Disabled skips it.
type Item struct {
	View  core.View
	Value string
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := rootKey.Use(cx)
	if r == nil {
		panic("segmented.Item must be rendered inside segmented.Root")
	}
	selected := func() bool { return r.choice.Is(it.Value) }
	disabled := primitive.Any(r.comp.Disabled, it.View.Disabled)
	v := primitive.Part{
		Scope:    cx,
		ReadOnly: r.comp.ReadOnly,
		Role:     core.RoleRadio,
		Selected: selected,
		Checked:  selected,
		Disabled: r.comp.Disabled,
		OnPress:  func(core.PressEvent) { _, _ = r.choice.Select(it.Value, behavior.ReasonItemPress) },

		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}.Bind(it.View)
	v = r.roving.Bind(cx, v, behavior.RovingItem{
		Current:  selected,
		Disabled: disabled,
		Activate: func() { _, _ = r.choice.Select(it.Value, behavior.ReasonListNavigation) },
	})
	r.items.Add(cx, v.Ref, it.Value, primitive.LabelOf(it.View, it.Value), disabled)
	ref := v.Ref
	r.refs[it.Value] = ref
	r.ind.Measure()
	cx.Cleanup(func() {
		if r.refs[it.Value] == ref {
			delete(r.refs, it.Value)
		}
	})
	return r.ind.BindItem(v)
}

// Indicator follows the selected segment, as a sliding thumb: render it
// inside the Root, which positions it, and it takes the selected segment's
// rectangle in the Root (Left, Top, Width and Height, which its own style
// may override), hidden while none is selected. Give it a transition to
// slide. It shows the "activation-left", "-right", "-up" and "-down" data
// states, where the selected segment lies from the one selected before,
// and the views inside it read the rectangles through
// primitive.IndicatorOf.
type Indicator struct {
	View core.View
	// FollowHover moves it to the segment the pointer rests on, back to
	// the selected one as the pointer leaves, with the "hovering" data
	// state.
	FollowHover bool
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	r := rootKey.Use(cx)
	if r == nil {
		panic("segmented.Indicator must be rendered inside segmented.Root")
	}
	r.ind.Provide(cx)
	return r.ind.Bind(i.View, i.FollowHover)
}

// choiceEntries submits the chosen value, nothing while none is.
func choiceEntries(v string) []any {
	if v == "" {
		return nil
	}
	return []any{v}
}
