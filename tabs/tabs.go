// Package tabs is a headless, unstyled tabs component: a Root holding the
// selected value, a List of Tab triggers sharing a single Tab stop, and one
// Panel per value.
//
//	tabs.Root{View: core.View{Label: "Settings"}, DefaultValue: "general", Children: ...}
//	  tabs.List{View: core.View{Children: ...}}
//	    tabs.Tab{Value: "general", View: core.View{Label: "General", ...}}
//	  tabs.Panel{Value: "general", View: core.View{Children: ...}}
//
// Arrow keys move along Root.Orientation (Left and Right mirrored in RTL),
// Home and End jump to the first and last enabled tab, and disabled tabs are
// skipped. With automatic activation (the default) moving focus selects the
// tab; with Manual, Enter or Space selects it.
//
// Root registers a "tabs" component with the active agent.Bridge exposing
// "value", the tabs as Items and a "setValue" action. Inactive panels stay
// mounted but hidden, so an agent acting on a control inside one switches to
// its tab first through Reveals; set Panel.Lazy to unmount them instead.
package tabs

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
	refs   map[string]*core.Ref
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/tabs.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("tabs." + part + " must be rendered inside tabs.Root")
	}
	return r
}

// tabRef returns the Ref of value's tab, adopting own when the Tab sets one,
// so its Panel can be labelled by it whichever renders first.
func (r *rootCtx) tabRef(value string, own *core.Ref) *core.Ref {
	if own != nil {
		r.refs[value] = own
		return own
	}
	ref, ok := r.refs[value]
	if !ok {
		ref = new(core.Ref)
		r.refs[value] = ref
	}
	return ref
}

// Root owns the selected tab value. Its View is the root element; View.Label
// names the tabs for agents and View.Disabled disables every tab.
type Root struct {
	View core.View
	// Value makes the selection controlled; OnValueChange must store it.
	Value func() string
	// DefaultValue is the initially selected value when Value is nil.
	DefaultValue string
	// OnValueChange runs before each selection change; Details.Cancel keeps
	// the current tab.
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports each selection once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and selects the value from outside.
	Controller *primitive.StateController[string]
	// ReadOnly keeps the tabs focusable but stops a person or an agent from
	// selecting another one.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps disabled tabs reachable with the arrow
	// keys; pressing them still does nothing.
	FocusableWhenDisabled bool
	// Orientation picks the arrow keys that move between tabs.
	Orientation primitive.Orientation
	// Manual moves focus with arrow keys without selecting; Enter, Space or a
	// press selects the focused tab.
	Manual bool
}

// Render implements core.Node.
func (t Root) Render(cx *core.Scope) core.Node {
	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "tabs",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  v.Disabled,
		ReadOnly:  t.ReadOnly,
		Closed:    true,

		FocusableWhenDisabled: t.FocusableWhenDisabled,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    t.Value,
		Default:  t.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: t.OnValueChange,
		OnCommit: t.OnValueCommit,
	})
	t.Controller.Attach(cx, state)
	items := primitive.NewItemSet(cx)
	r := &rootCtx{
		comp:   comp,
		choice: primitive.NewChoice(comp, state, items.Items),
		items:  items,
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     t.Orientation.Axis(),
			HomeKeys: true,
			Manual:   t.Manual,

			FocusableWhenDisabled: t.FocusableWhenDisabled,
		}),
		refs: map[string]*core.Ref{},
	}
	comp.SetState(func() map[string]any {
		return map[string]any{"orientation": t.Orientation.String()}
	})
	comp.OnReveal(func(target string) bool {
		for _, value := range items.Values() {
			if comp.Contains(value, target) {
				_, err := r.choice.Select(value, behavior.ReasonImperative)
				return err == nil
			}
		}
		return false
	})
	rootKey.Provide(cx, r)
	return comp.Root(v)
}

// List is the tab list holding the Tab triggers. Its View defaults to
// RoleTabList named after the Root.
type List struct {
	View core.View
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	r := use(cx, "List")
	v := primitive.Part{Role: core.RoleTabList, LabelFunc: r.comp.Label}.Bind(l.View)
	v.Children = append(slices.Clone(v.Children), r.roving.Keys())
	return v
}

// Tab selects Value when pressed. Its View defaults to RoleTab; View.Label
// names the tab for agents (Value when empty) and View.Disabled skips it.
type Tab struct {
	View  core.View
	Value string
}

// Render implements core.Node.
func (t Tab) Render(cx *core.Scope) core.Node {
	r := use(cx, "Tab")
	selected := func() bool { return r.choice.Is(t.Value) }
	disabled := primitive.Any(r.comp.Disabled, t.View.Disabled)
	v := primitive.Part{
		Scope:    cx,
		Ref:      r.tabRef(t.Value, t.View.Ref),
		Role:     core.RoleTab,
		Selected: selected,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnPress:  func(core.PressEvent) { _, _ = r.choice.Select(t.Value, behavior.ReasonItemPress) },

		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}.Bind(t.View)
	v = r.roving.Bind(cx, v, behavior.RovingItem{
		Current:  selected,
		Disabled: disabled,
		Activate: func() { _, _ = r.choice.Select(t.Value, behavior.ReasonListNavigation) },
	})
	r.items.Add(cx, v.Ref, t.Value, primitive.LabelOf(t.View, t.Value), disabled)
	return v
}

// Panel shows its View while Value is selected. It is labelled by its Tab
// and stays mounted but hidden while inactive unless Lazy is set.
type Panel struct {
	View  core.View
	Value string
	// Lazy mounts the panel only while it is active. Agents cannot reveal
	// controls inside an unmounted panel.
	Lazy bool
}

// Render implements core.Node.
func (p Panel) Render(cx *core.Scope) core.Node {
	r := use(cx, "Panel")
	active := func() bool { return r.choice.Is(p.Value) }
	d := behavior.NewDisclosure(cx, behavior.DisclosureOptions{
		Open:       active,
		TriggerRef: r.tabRef(p.Value, nil),
		PanelRef:   p.View.Ref,
	})
	render := func(cx *core.Scope) core.Node {
		r.comp.Region(cx, p.Value, active)
		return d.BindPanel(p.View)
	}
	if p.Lazy {
		return core.Show{When: active, Then: render}
	}
	return render(cx)
}
