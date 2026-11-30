// Package toolbar is a headless, unstyled toolbar: a Root grouping Item
// controls behind a single Tab stop.
//
//	toolbar.Root{View: core.View{Label: "Formatting"}, Children: ...}
//	  toolbar.Item{View: core.View{Label: "Bold", OnPress: ..., ...}}
//
// Arrow keys along Root.Orientation move focus between enabled items (Left
// and Right mirrored in RTL), Home and End jump to the ends, and Tab returns
// to the item focused last.
//
// Root registers a "toolbar" component with the active agent.Bridge and
// pushes its label onto the agent section path, so controls inside can be
// addressed as "Formatting > Bold". An Item with OnPress registers as a
// "button" with a "press" action.
package toolbar

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type rootCtx struct {
	comp   *primitive.Component
	roving *behavior.RovingFocus
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/toolbar.Root", nil)

// Root groups the toolbar's items. Its View defaults to RoleToolbar;
// View.Label names the toolbar and its agent section, and View.Disabled
// disables every item.
type Root struct {
	View core.View
	// Orientation picks the arrow keys that move between items.
	Orientation primitive.Orientation
	// FocusableWhenDisabled keeps disabled items reachable with the arrow
	// keys, as toolbars commonly do; pressing them still does nothing.
	FocusableWhenDisabled bool
}

// Render implements core.Node.
func (t Root) Render(cx *core.Scope) core.Node {
	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "toolbar",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleToolbar,
		Disabled:  v.Disabled,

		FocusableWhenDisabled: t.FocusableWhenDisabled,
	})
	comp.SetState(func() map[string]any {
		return map[string]any{"orientation": t.Orientation.String()}
	})
	agent.ProvideSection(cx, core.Untracked(cx, comp.Label))
	r := &rootCtx{
		comp: comp,
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     t.Orientation.Axis(),
			HomeKeys: true,
			Remember: true,

			FocusableWhenDisabled: t.FocusableWhenDisabled,
		}),
	}
	rootKey.Provide(cx, r)
	v = comp.Root(v)
	v.Children = append(slices.Clone(v.Children), r.roving.Keys())
	return v
}

// Item is one focusable toolbar control. Its View defaults to RoleButton;
// View.Label names it for agents and View.Disabled skips it.
type Item struct {
	View core.View
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := rootKey.Use(cx)
	if r == nil {
		panic("toolbar.Item must be rendered inside toolbar.Root")
	}
	disabled := primitive.Any(r.comp.Disabled, it.View.Disabled)
	v := primitive.Part{
		Scope:    cx,
		Role:     core.RoleButton,
		Disabled: r.comp.Disabled,

		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}.Bind(it.View)
	v = r.roving.Bind(cx, v, behavior.RovingItem{Disabled: disabled})
	if press := v.OnPress; press != nil {
		c := primitive.New(cx, primitive.Spec{
			Kind:      "button",
			LabelFunc: primitive.LabelOf(it.View, ""),
			Ref:       v.Ref,
			Disabled:  disabled,
		})
		c.Action("press", func([]any) (any, error) {
			press(core.PressEvent{})
			return true, nil
		})
	}
	return v
}
