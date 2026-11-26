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
		Closed:    true,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    s.Value,
		Default:  s.DefaultValue,
		Disabled: comp.Disabled,
		OnChange: s.OnValueChange,
	})
	items := primitive.NewItemSet(cx)
	r := &rootCtx{
		comp:   comp,
		choice: primitive.NewChoice(comp, state, items.Items),
		items:  items,
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     s.Orientation.Axis(),
			HomeKeys: true,
		}),
	}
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
		it, err := r.choice.Select(want, behavior.ReasonSelect)
		if err != nil {
			return nil, err
		}
		return it.Value, nil
	})
	rootKey.Provide(cx, r)
	v = comp.Root(v)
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
	v := primitive.Part{
		Role:     core.RoleRadio,
		Selected: selected,
		Checked:  selected,
		Disabled: r.comp.Disabled,
		OnPress:  func(core.PressEvent) { _, _ = r.choice.Select(it.Value, behavior.ReasonSelect) },
	}.Bind(it.View)
	v = r.roving.Bind(cx, v, behavior.RovingItem{
		Current:  selected,
		Disabled: v.Disabled,
		Activate: func() { _, _ = r.choice.Select(it.Value, behavior.ReasonFocus) },
	})
	r.items.Add(cx, v.Ref, it.Value, primitive.LabelOf(it.View, it.Value), v.Disabled)
	return v
}
