// Package collapsible is a headless disclosure: a Trigger that shows and
// hides a Content panel.
//
//	collapsible.Root{View: core.View{Label: "Advanced", Children: ...}}
//	  collapsible.Trigger{View: core.View{Children: ...}}
//	  collapsible.Content{View: core.View{Children: ...}}
//
// Root registers a "collapsible" component with the active agent.Bridge
// exposing "open" with the "setOpen", "open", "close" and "toggle" actions.
// Closed Content stays mounted but hidden, so an agent acting on a control
// inside it opens the collapsible first through Reveals; set Content.Lazy to
// unmount it instead.
//
// Content is a behavior.Panel: give its View a layout transition and it
// grows open from zero height and shrinks closed, staying shown until its
// transition ends, with the "starting-style" and "ending-style" data states in those
// phases; Root.OnOpenChangeComplete runs once it has. PanelOf gives the
// parts inside Root its Panel, whose Height, Width and Measured size drive
// an animation of their own. Closing it with the focus inside sends the
// focus to the Trigger.
//
// Root renders a base.Collapsible, Trigger a base.CollapsibleTrigger and
// Content a base.CollapsiblePanel. The parts show the styling contract's states: each its slot (collapsible,
// collapsible-trigger, collapsible-content), "open" or "closed" and
// "disabled". The views inside Root read the Content's measured size as
// the "collapsible-panel-height" and "collapsible-panel-width" variables
// (primitive.Var).
package collapsible

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// region is the Component.Region key of the Content.
const region = "content"

type rootCtx struct {
	comp         *primitive.Component
	state        *primitive.State[bool]
	disclosure   *behavior.Disclosure
	panel        *behavior.Panel
	triggerLabel func() string
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/collapsible.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("collapsible." + part + " must be rendered inside collapsible.Root")
	}
	return r
}

// Root owns the open state. Its View is the root element; View.Label names
// the collapsible for agents (the Trigger's label, then the enclosing
// field's, when empty) and View.Disabled blocks user and agent changes.
type Root struct {
	View core.View
	// Open makes the state controlled; OnOpenChange must store it.
	Open func() bool
	// DefaultOpen is the initial state when Open is nil.
	DefaultOpen bool
	// OnOpenChange runs before each change; Details.Cancel keeps the current
	// state.
	OnOpenChange func(open bool, details *primitive.Details)
	// OnOpenChangeComplete runs once the Content has opened or closed and
	// its transition has ended.
	OnOpenChangeComplete func(open bool)
	// Controller, when set, reads and sets the open state from outside.
	Controller *primitive.StateController[bool]
	// FocusableWhenDisabled keeps the disabled Trigger a Tab stop; pressing
	// it still does nothing.
	FocusableWhenDisabled bool
	// Size is the size the Content animates; behavior.PanelHeight when
	// zero.
	Size behavior.PanelSize
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	v := c.View
	r := &rootCtx{}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:  "collapsible",
		Slot:  primitive.Slot("collapsible", ""),
		Label: v.Label,
		LabelFunc: func() string {
			if v.LabelFunc != nil {
				if l := v.LabelFunc(); l != "" {
					return l
				}
			}
			if v.Label == "" && r.triggerLabel != nil {
				return r.triggerLabel()
			}
			return ""
		},
		Ref:      v.Ref,
		Disabled: v.Disabled,

		FocusableWhenDisabled: c.FocusableWhenDisabled,
	})
	r.state = primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    c.Open,
		Default:  c.DefaultOpen,
		Disabled: r.comp.Disabled,
		OnChange: c.OnOpenChange,
	})
	c.Controller.Attach(cx, r.state)
	r.disclosure = behavior.NewDisclosure(cx, behavior.DisclosureOptions{
		Open:         r.state.Get,
		Disabled:     r.comp.Disabled,
		Shown:        func() bool { return r.panel.Mounted() },
		OnOpenChange: func(open bool, reason behavior.Reason) { r.state.Set(open, reason) },
	})
	r.panel = behavior.NewPanel(cx, behavior.PanelOptions{
		Open:                 r.state.Get,
		Trigger:              r.disclosure.TriggerRef,
		Size:                 c.Size,
		OnOpenChangeComplete: c.OnOpenChangeComplete,
	})
	primitive.Expose(r.comp, "open", r.state)
	setOpen := func(open bool) (any, error) {
		if !r.set(open, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return open, nil
	}
	r.comp.Action("setOpen", func(args []any) (any, error) {
		open, err := primitive.ArgBool(args, "setOpen")
		if err != nil {
			return nil, err
		}
		return setOpen(open)
	})
	r.comp.Action("open", func([]any) (any, error) { return setOpen(true) })
	r.comp.Action("close", func([]any) (any, error) { return setOpen(false) })
	r.comp.Action("toggle", func([]any) (any, error) { return setOpen(!r.state.Peek()) })
	r.comp.OnReveal(func(target string) bool {
		return r.comp.Contains(region, target) && r.set(true, behavior.ReasonImperative)
	})
	rootKey.Provide(cx, r)
	primitive.ProvideVars(cx, primitive.Vars{
		"collapsible-panel-height": func() float64 { return float64(r.panel.Measured().Height) },
		"collapsible-panel-width":  func() float64 { return float64(r.panel.Measured().Width) },
	})
	root := v
	root.PartStates = primitive.MergeStates(r.states(""), root.PartStates)
	root = r.comp.Root(root)
	// With FocusableWhenDisabled the Trigger's Part disables it, keeping it
	// a Tab stop.
	var disabled func() bool
	if !r.comp.FocusableWhenDisabled() {
		disabled = r.comp.Disabled
	}
	b := primitive.Adopt(cx, base.Collapsible{
		Ref: root.Ref, Hooks: primitive.Hooks(root),
		Open:     r.state.Get,
		Disabled: disabled,
		// The Trigger's press, under its input source (Part.Scope).
		OnOpenChange: func(open bool, _ core.PressEvent) { r.set(open, behavior.ReasonTriggerPress) },
		Class:        root.Class, Style: root.Style, StyleFunc: root.StyleFunc, Children: root.Children,
		TestID: root.TestID, OnLayout: root.OnLayout, Tooltip: root.Tooltip,
	}, root)
	b.Disabled = root.Disabled
	return b
}

// states returns the part states of the part slot: its slot when set,
// "open" or "closed" and "disabled".
func (r *rootCtx) states(slot string) func() core.PartStates {
	return func() core.PartStates {
		data := []string{primitive.OpenData(r.state.Get())}
		if slot != "" {
			data = append(data, primitive.DataValue(primitive.DataSlot, slot))
		}
		if r.comp.Disabled() {
			data = append(data, primitive.DataDisabled)
		}
		return core.PartStates{Data: data}
	}
}

// set requests open for reason and reports whether the collapsible is in
// that state afterwards.
func (r *rootCtx) set(open bool, reason behavior.Reason) bool {
	r.disclosure.Set(open, reason)
	return r.state.Peek() == open
}

// PanelOf returns the Panel of the Root cx is in: its Open, Phase, Height,
// Width and Measured size, tracked, follow the Content as it opens and
// closes.
func PanelOf(cx *core.Scope) *behavior.Panel { return use(cx, "PanelOf").panel }

// Trigger toggles the collapsible when pressed, a base.CollapsibleTrigger. Its View
// defaults to RoleButton and reports the expanded state.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx, "Trigger")
	if t.View.Label != "" || t.View.LabelFunc != nil {
		r.triggerLabel = primitive.LabelOf(t.View, "")
	}
	// The disclosure takes the trigger's Ref; presses are base's, which
	// report to Root's base.Collapsible.
	c := r.disclosure.BindTrigger(t.View)
	c.OnPress = t.View.OnPress
	v := primitive.Adopt(cx, base.CollapsibleTrigger{
		Ref: c.Ref, Hooks: primitive.Hooks(c),
		Class: c.Class, Style: c.Style, StyleFunc: c.StyleFunc, Children: c.Children,
		Label: c.Label, Hint: c.Hint, TestID: c.TestID, OnLayout: c.OnLayout, Tooltip: c.Tooltip,
	}, c)
	return primitive.Part{
		Slot:                  primitive.Slot("collapsible", "trigger"),
		Scope:                 cx,
		Disabled:              r.disclosure.Disabled,
		PartStates:            r.states(""),
		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}.Bind(v)
}

// Content shows its View while the collapsible is open, and through its
// exit transition after it closes, a base.CollapsiblePanel. It defaults to
// RoleRegion labelled by the Trigger and stays mounted but hidden while
// closed unless Lazy is set.
type Content struct {
	View core.View
	// Lazy mounts the content only while it is open or closing. Agents
	// cannot reveal controls inside unmounted content.
	Lazy bool
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx, "Content")
	render := func(cx *core.Scope) core.Node {
		r.comp.Region(cx, region, r.disclosure.Open)
		v := c.View
		v.PartStates = primitive.MergeStates(r.states(primitive.Slot("collapsible", "content")), v.PartStates)
		v = r.panel.Bind(cx, r.disclosure.BindPanel(v))
		b := primitive.Adopt(cx, base.CollapsiblePanel{
			Ref: v.Ref, Hooks: primitive.Hooks(v),
			KeepMounted: func() bool { return true },
			EndingStyle: r.panel.EndingStyle(),
			Class:       v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
			TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
		}, v)
		return b
	}
	if c.Lazy {
		return core.Show{When: r.panel.Mounted, Then: render}
	}
	return render(cx)
}
