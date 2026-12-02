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
// An Indicator inside the List follows the selected tab's rectangle, or the
// hovered tab's with FollowHover, and shows which way the selection moved;
// TabIcon is a tab's decorative icon, mirrored in RTL with Mirror. When the
// selected tab is removed the next enabled tab, or else the previous one,
// is selected for behavior.ReasonItemRemoved.
//
// The List renders base.Tabs and each Tab base.Tab, which give them their
// roles, labels and presses; nsgo-ui adds the value, agents, reasons and
// sources, orientation, manual activation and the Indicator. Every part
// shows its slot ("tabs", "tabs-list", "tabs-tab", "tabs-indicator",
// "tabs-panel", "tabs-tab-icon") and the "orientation" and
// "activation-direction" data states; a tab shows "selected", "disabled"
// and "highlighted" while the keyboard is on it. Inside the Indicator,
// primitive.Var reads the "active-tab-left", "-top", "-width", "-height",
// "-right" and "-bottom" variables.
//
// Root registers a "tabs" component with the active agent.Bridge exposing
// "value", the tabs as Items and a "setValue" action. Inactive panels stay
// mounted but hidden, so an agent acting on a control inside one switches to
// its tab first through Reveals; set Panel.Lazy to unmount them instead. A
// Lazy panel an agent or the app switches away from stays mounted, hidden,
// until it is shown again, so what a person typed in it is kept.
package tabs

import (
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type rootCtx struct {
	comp   *primitive.Component
	choice *primitive.Choice
	state  *primitive.State[string]
	items  *primitive.ItemSet
	roving *behavior.RovingFocus
	refs   map[string]*core.Ref
	ind    *primitive.Indicator
	// source is the device of the last applied selection change.
	source agent.ChangeSource
	// kept are the Lazy panels an agent or the app switched away from.
	kept *core.Signal[map[string]bool]
	// gone is set as the Root unmounts, when its tabs leave with it.
	gone bool
	// focused is the tab the keyboard focus is on, by value.
	focused     *core.Signal[string]
	orientation primitive.Orientation
}

// data returns the data states every part shows.
func (r *rootCtx) data() []string {
	return append([]string{primitive.DataValue(primitive.DataOrientation, r.orientation.String())}, r.ind.Direction().Data()...)
}

// states returns the part states showing data.
func (r *rootCtx) states() func() core.PartStates { return primitive.DataStates(r.data) }

// keep marks value's panel kept while it is left or not, by value.
func (r *rootCtx) keep(value string, on bool) {
	cur := r.kept.GetUntracked()
	if cur[value] == on {
		return
	}
	next := map[string]bool{}
	for k := range cur {
		next[k] = true
	}
	if on {
		next[value] = true
	} else {
		delete(next, value)
	}
	r.kept.Set(next)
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
		Slot:      primitive.Slot("tabs", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  v.Disabled,
		ReadOnly:  t.ReadOnly,
		Closed:    true,

		FocusableWhenDisabled: t.FocusableWhenDisabled,
	})
	var r *rootCtx
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    t.Value,
		Default:  t.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: func(next string, d *primitive.Details) {
			// Kept before a controlled owner stores next, which may unmount
			// the panel at once.
			left, source := r.state.Peek(), r.source
			keep := d.Source == agent.SourceAgent || d.Source == agent.SourceProgrammatic
			r.source = d.Source
			if keep {
				r.keep(left, true)
			}
			if t.OnValueChange != nil {
				t.OnValueChange(next, d)
			}
			if d.Canceled() {
				r.source = source
				if keep {
					r.keep(left, false)
				}
			}
		},
		OnCommit: t.OnValueCommit,
	})
	t.Controller.Attach(cx, state)
	items := primitive.NewItemSet(cx)
	r = &rootCtx{
		comp:   comp,
		choice: primitive.NewChoice(comp, state, items.Items),
		state:  state,
		items:  items,
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     t.Orientation.Axis(),
			HomeKeys: true,
			Manual:   t.Manual,

			FocusableWhenDisabled: t.FocusableWhenDisabled,
		}),
		refs:        map[string]*core.Ref{},
		focused:     core.NewSignal(cx, ""),
		orientation: t.Orientation,
		kept:        core.NewSignalFunc(cx, map[string]bool{}, func(a, b map[string]bool) bool { return len(a) == 0 && len(b) == 0 }),
	}
	r.ind = primitive.NewIndicator(cx, primitive.IndicatorOptions{
		Selected: func() *core.Ref { return r.refs[state.Get()] },
	})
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
	cx.Cleanup(func() { r.gone = true })
	rootKey.Provide(cx, r)
	v.PartStates = primitive.MergeStates(r.states(), v.PartStates)
	return comp.Root(v)
}

// List is the tab list holding the Tab triggers, a base.Tabs. Its View
// defaults to RoleTabList named after the Root.
type List struct {
	View core.View
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	r := use(cx, "List")
	c := l.View
	if c.Label == "" && c.LabelFunc == nil && len(c.LabelledBy) == 0 {
		c.LabelFunc = r.comp.Label
	}
	v := primitive.Adopt(cx, base.Tabs{
		Ref: c.Ref, Hooks: primitive.Hooks(c),
		Invalid: c.Invalid, Class: c.Class, Style: c.Style, StyleFunc: c.StyleFunc,
		Children: c.Children, Label: c.Label, LabelFunc: c.LabelFunc, TestID: c.TestID,
		OnLayout: c.OnLayout, Tooltip: c.Tooltip,
	}, c)
	v = primitive.Part{Slot: primitive.Slot("tabs", "list"), Role: core.RoleTabList, Ref: new(core.Ref), PartStates: r.states()}.Bind(v)
	r.ind.SetContainer(v.Ref)
	return r.ind.BindContainer(v)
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
	c := t.View
	// The tab's Ref is the one its Panel is labelled by.
	v := primitive.Adopt(cx, base.Tab{
		Ref: r.tabRef(t.Value, c.Ref), Hooks: primitive.Hooks(c),
		Invalid: c.Invalid, Selected: selected, Disabled: c.Disabled, OnPress: c.OnPress,
		Class: c.Class, Style: c.Style, StyleFunc: c.StyleFunc, Children: c.Children,
		Label: c.Label, LabelFunc: c.LabelFunc, AccessibilityValue: c.AccessibilityValue,
		Hint: c.Hint, HintFunc: c.HintFunc, TestID: c.TestID, OnLayout: c.OnLayout, Tooltip: c.Tooltip,
	}, c)
	env := cx.Env()
	v = primitive.Part{
		Slot:     primitive.Slot("tabs", "tab"),
		Scope:    cx,
		Role:     core.RoleTab,
		Selected: selected,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnPress:  func(core.PressEvent) { _, _ = r.choice.Select(t.Value, behavior.ReasonItemPress) },
		OnFocus:  func() { r.focused.Set(t.Value) },
		OnBlur: func() {
			if r.focused.GetUntracked() == t.Value {
				r.focused.Set("")
			}
		},
		PartStates: func() core.PartStates {
			data := r.data()
			if selected() {
				data = append(data, primitive.DataSelected)
			}
			if disabled != nil && disabled() {
				data = append(data, primitive.DataDisabled)
			}
			if r.focused.Get() == t.Value && primitive.IsFocusFromKeyboard(cx) {
				data = append(data, primitive.DataHighlighted)
			}
			return core.PartStates{Data: data}
		},

		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}.Bind(v)
	// The keys are nsgo-ui's roving focus's, which follows the orientation
	// and manual activation base.Tabs does not take, a disabled tab's too;
	// the arrows it leaves are taken as well, so base.Tabs does not move.
	v.OnKeyDown = primitive.FirstKey(v.OnKeyDown, func(ev core.KeyEvent) bool {
		if r.roving.KeyDown(ev, core.Untracked(cx, env.RTL)) {
			return true
		}
		switch ev.Key {
		case "left", "right", "up", "down", "home", "end":
			return ev.Modifiers == (core.Modifiers{})
		}
		return false
	})
	v = r.roving.Bind(cx, v, behavior.RovingItem{
		Current:  selected,
		Disabled: disabled,
		Activate: func() { _, _ = r.choice.Select(t.Value, behavior.ReasonListNavigation) },
	})
	r.items.Add(cx, v.Ref, t.Value, primitive.LabelOf(t.View, t.Value), disabled)
	r.removed(cx, t.Value)
	tabKey.Provide(cx, &tabCtx{selected: selected, disabled: disabled})
	return r.ind.BindItem(v)
}

// removed selects a neighbor for behavior.ReasonItemRemoved when value's
// tab leaves while it is selected: the next enabled tab, else the previous
// one, else none.
func (r *rootCtx) removed(cx *core.Scope, value string) {
	cx.Cleanup(func() {
		order := r.items.Values()
		at := slices.Index(order, value)
		cx.Untrack(func() {
			if r.choice.Value() != value {
				return
			}
			r.comp.Scope().Post(func() {
				if r.gone || core.Untracked(r.comp.Scope(), r.choice.Value) != value || slices.Contains(r.items.Values(), value) {
					return
				}
				live := map[string]bool{}
				for _, it := range r.items.Items() {
					live[it.Value] = !it.Disabled
				}
				next := ""
				for i := at + 1; i < len(order) && next == ""; i++ {
					if live[order[i]] {
						next = order[i]
					}
				}
				for i := at - 1; i >= 0 && next == ""; i-- {
					if live[order[i]] {
						next = order[i]
					}
				}
				r.state.Set(next, behavior.ReasonItemRemoved)
			})
		})
	})
}

type tabCtx struct {
	selected func() bool
	disabled func() bool
}

var tabKey = core.NewKey[*tabCtx]("nsgo-ui/tabs.Tab", nil)

// TabIcon is a decorative icon inside a Tab, styled by the tab's selected
// and disabled states and skipped by assistive technology. Mirror flips it
// in right-to-left layouts, with the "mirror" data state, for arrows and
// chevrons.
type TabIcon struct {
	View   core.View
	Mirror bool
}

// Render implements core.Node.
func (i TabIcon) Render(cx *core.Scope) core.Node {
	t := tabKey.Use(cx)
	if t == nil {
		panic("tabs.TabIcon must be rendered inside tabs.Tab")
	}
	v := i.View
	if i.Mirror {
		v = primitive.Mirror(cx, v)
	}
	return primitive.Part{
		Slot:    primitive.Slot("tabs", "tab-icon"),
		NoFocus: true,
		Hidden:  func() bool { return true },
		PartStates: func() core.PartStates {
			s := core.PartStates{Selected: t.selected(), Disabled: t.disabled != nil && t.disabled()}
			if s.Selected {
				s.Data = append(s.Data, primitive.DataSelected)
			}
			if s.Disabled {
				s.Data = append(s.Data, primitive.DataDisabled)
			}
			return s
		},
	}.Bind(v)
}

// Indicator follows the selected tab: render it inside the List, which
// positions it, and it takes the selected tab's rectangle in the List
// (Left, Top, Width and Height, which its own style may override), hidden
// while no tab is selected; an underline is a child at its bottom edge.
// Give it a transition to slide. It shows the "activation-direction" data
// state, where the selected tab lies from the one selected before, and
// the views inside it read the rectangles through primitive.IndicatorOf,
// or as the "active-tab-left", "-top", "-width", "-height", "-right" and
// "-bottom" variables through primitive.Var.
type Indicator struct {
	View core.View
	// FollowHover moves it to the tab the pointer rests on, back to the
	// selected one as the pointer leaves, with the "hovering" data state.
	FollowHover bool
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	r := use(cx, "Indicator")
	r.ind.Provide(cx)
	primitive.ProvideVars(cx, r.ind.Vars("active-tab"))
	v := i.View
	v.PartStates = primitive.MergeStates(primitive.MergeStates(primitive.SlotStates(primitive.Slot("tabs", "indicator")), primitive.DataStates(func() []string {
		return []string{primitive.DataValue(primitive.DataOrientation, r.orientation.String())}
	})), v.PartStates)
	return r.ind.Bind(v, i.FollowHover)
}

// Panel shows its View while Value is selected. It is labelled by its Tab
// and stays mounted but hidden while inactive unless Lazy is set. It shows
// the "activation-direction" data state the Indicator does, so panels can
// slide in from the side the new tab lies on.
type Panel struct {
	View  core.View
	Value string
	// Lazy mounts the panel only while it is active, and keeps it mounted
	// but hidden after an agent or the app switches away from it until it
	// is shown again, so their switch loses no draft. Agents cannot reveal
	// controls inside an unmounted panel.
	Lazy bool
}

// Render implements core.Node.
func (p Panel) Render(cx *core.Scope) core.Node {
	r := use(cx, "Panel")
	active := func() bool { return r.choice.Is(p.Value) }
	v := p.View
	v.PartStates = primitive.MergeStates(primitive.MergeStates(primitive.SlotStates(primitive.Slot("tabs", "panel")), r.states()), v.PartStates)
	p.View = v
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
		// Kept, once an agent or the app switched away from it, until it
		// is shown again or a person leaves it.
		cx.Effect(func() {
			now := active()
			cx.Untrack(func() {
				switch {
				case now:
					r.keep(p.Value, false)
				case r.source != agent.SourceAgent && r.source != agent.SourceProgrammatic:
					r.keep(p.Value, false)
				}
			})
		})
		return core.Show{When: func() bool { return active() || r.kept.Get()[p.Value] }, Then: render}
	}
	return render(cx)
}
