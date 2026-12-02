// Package accordion is a headless stack of disclosures: Items, each a
// Trigger that shows and hides its Content, with one or several open at a
// time.
//
//	accordion.Root{View: core.View{Label: "FAQ", Children: ...}}
//	  accordion.Item{Value: "ship", View: core.View{Children: ...}}
//	    accordion.Trigger{View: core.View{Label: "Shipping", Children: ...}}
//	    accordion.Content{View: core.View{Children: ...}}
//
// Wrap a Trigger in a Header to give it a heading of its own (level 3
// unless Header.Level says).
//
// Up and Down move the focus between enabled triggers, wrapping around, and
// Home and End jump to the first and last; Enter or Space toggles the
// focused item.
//
// Root registers an "accordion" component with the active agent.Bridge
// exposing the open item values as "value", the items as Items, and the
// "open", "close", "toggle" and "setValue" actions. Closed Content stays
// mounted but hidden, so an agent acting on a control inside it opens its
// item first through Reveals; set Content.Lazy to unmount it instead.
//
// Content is a behavior.Panel: give its View a layout transition and it
// grows open from zero height and shrinks closed, staying shown until its
// transition ends, with the "starting-style" and "ending-style" data states in those
// phases; Item.OnOpenChangeComplete runs once it has. PanelOf gives the
// parts inside an Item its Panel, whose Height, Width and Measured size
// drive an animation of their own. Closing an item with the focus inside
// its Content sends the focus to its Trigger.
//
// A Controller from NewController, passed in Root.Controller, reads and
// sets the open items from outside and opens or closes them all.
//
// The parts render base's Accordion, AccordionItem, AccordionHeader,
// AccordionTrigger and AccordionPanel, and show the styling contract's
// states: each its slot (accordion, accordion-item, accordion-header,
// accordion-trigger, accordion-content), "open" or "closed" and
// "disabled". The views inside an Item read its Content's measured size
// as the "accordion-panel-height" and "accordion-panel-width" variables
// (primitive.Var). The arrow keys between triggers are nsgo-ui's, as
// base's triggers are Tab stops each.
package accordion

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type rootCtx struct {
	comp        *primitive.Component
	state       *primitive.State[[]string]
	items       *primitive.ItemSet
	byValue     map[string]*itemCtx
	roving      *behavior.RovingFocus
	multiple    bool
	collapsible bool
	size        behavior.PanelSize
}

type itemCtx struct {
	r          *rootCtx
	value      string
	label      func() string
	disclosure *behavior.Disclosure
	panel      *behavior.Panel
	onChange   func(open bool, details *primitive.Details)
}

var (
	rootKey = core.NewKey[*rootCtx]("nsgo-ui/accordion.Root", nil)
	itemKey = core.NewKey[*itemCtx]("nsgo-ui/accordion.Item", nil)
)

// Root owns the open item values. Its View is the root element; View.Label
// names the accordion for agents (the enclosing field's label when empty)
// and View.Disabled disables every item.
type Root struct {
	View core.View
	// Value makes the open items controlled; OnValueChange must store them.
	Value func() []string
	// DefaultValue is the initially open items when Value is nil.
	DefaultValue []string
	// OnValueChange runs before each change; Details.Cancel keeps the
	// current items open.
	OnValueChange func(value []string, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value []string, details *primitive.Details)
	// Controller, when set, reads and sets the open items from outside.
	Controller *Controller
	// FocusableWhenDisabled keeps disabled triggers reachable with the
	// arrow keys; pressing them still does nothing.
	FocusableWhenDisabled bool
	// Multiple lets several items be open at once. Otherwise opening an item
	// closes the open one.
	Multiple bool
	// Collapsible lets the only open item close when Multiple is false.
	Collapsible bool
	// Size is the size the items' Content animates; behavior.PanelHeight
	// when zero.
	Size behavior.PanelSize
}

// Render implements core.Node.
func (a Root) Render(cx *core.Scope) core.Node {
	v := a.View
	r := &rootCtx{byValue: map[string]*itemCtx{}, multiple: a.Multiple, collapsible: a.Collapsible, size: a.Size}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "accordion",
		Slot:      primitive.Slot("accordion", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  v.Disabled,
		Closed:    true,

		FocusableWhenDisabled: a.FocusableWhenDisabled,
	})
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[[]string]{
		Value:    a.Value,
		Default:  slices.Clone(a.DefaultValue),
		Disabled: r.comp.Disabled,
		OnChange: a.OnValueChange,
		OnCommit: a.OnValueCommit,
	}, slices.Equal[[]string])
	a.Controller.attach(cx, r)
	r.items = primitive.NewItemSet(cx)
	r.roving = behavior.NewRovingFocus(cx, behavior.RovingOptions{
		Axis:     behavior.AxisVertical,
		HomeKeys: true,
		Manual:   true,

		FocusableWhenDisabled: a.FocusableWhenDisabled,
	})
	primitive.Expose(r.comp, "value", r.state)
	r.comp.SetItems(r.items.Items)
	r.comp.Action("open", r.action("open", func(*itemCtx) bool { return true }))
	r.comp.Action("close", r.action("close", func(*itemCtx) bool { return false }))
	r.comp.Action("toggle", r.action("toggle", func(it *itemCtx) bool { return !it.open() }))
	r.comp.Action("setValue", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		next := []string{}
		if strings.TrimSpace(want) != "" {
			it, err := r.find(want)
			if err != nil {
				return nil, err
			}
			next = []string{it.value}
		}
		if !r.change(next, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return next, nil
	})
	r.comp.OnReveal(func(target string) bool {
		for _, value := range r.items.Values() {
			if it := r.byValue[value]; it != nil && r.comp.Contains(value, target) {
				return it.set(true, behavior.ReasonImperative)
			}
		}
		return false
	})
	rootKey.Provide(cx, r)
	v.Children = append(slices.Clone(v.Children), r.roving.Keys())
	v.PartStates = primitive.MergeStates(primitive.DataStates(func() []string {
		if r.comp.Disabled() {
			return []string{primitive.DataDisabled}
		}
		return nil
	}), v.PartStates)
	v = r.comp.Root(v)
	b := primitive.Adopt(cx, base.Accordion{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Value:    r.shown,
		Multiple: func() bool { return a.Multiple },
		Disabled: r.comp.Disabled,
		Class:    v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		Label: v.Label, TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}, v)
	b.Disabled = v.Disabled
	return b
}

// shown returns the values of the items whose Content is shown: open, or
// closing through its exit transition. base.Accordion follows them, as its
// panel hides at once when its item leaves its value; the parts report
// the open state themselves.
func (r *rootCtx) shown() []string {
	var out []string
	for value, it := range r.byValue {
		if it.panel.Mounted() {
			out = append(out, value)
		}
	}
	return out
}

// find returns the item whose value, or else agent label, matches want
// case-insensitively.
func (r *rootCtx) find(want string) (*itemCtx, error) {
	items := r.items.Items()
	match := func(ok func(agent.Item) bool) *itemCtx {
		for _, it := range items {
			if ok(it) {
				return r.byValue[it.Value]
			}
		}
		return nil
	}
	if it := match(func(it agent.Item) bool { return it.Value == want }); it != nil {
		return it, nil
	}
	want = strings.TrimSpace(want)
	if it := match(func(it agent.Item) bool {
		return strings.EqualFold(it.Value, want) || strings.EqualFold(strings.TrimSpace(it.Label), want)
	}); it != nil {
		return it, nil
	}
	return nil, fmt.Errorf("unknown accordion item %q", want)
}

// action returns the agent action that opens or closes, as next reports, the
// item named by its argument.
func (r *rootCtx) action(name string, next func(*itemCtx) bool) agent.ActionFunc {
	return func(args []any) (any, error) {
		want, err := primitive.ArgString(args, name)
		if err != nil {
			return nil, err
		}
		it, err := r.find(want)
		if err != nil {
			return nil, err
		}
		cx := r.comp.Scope()
		if core.Untracked(cx, it.disclosure.Disabled) {
			return nil, fmt.Errorf("accordion item %q is disabled", core.Untracked(cx, it.label))
		}
		open := core.Untracked(cx, func() bool { return next(it) })
		if !it.set(open, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return open, nil
	}
}

// request asks for value's item to open or close for reason.
func (r *rootCtx) request(value string, open bool, reason behavior.Reason) {
	cur := r.state.Peek()
	has := slices.Contains(cur, value)
	var next []string
	switch {
	case open == has:
		return
	case open && r.multiple:
		next = append(slices.Clone(cur), value)
	case open:
		next = []string{value}
	case !r.multiple && !r.collapsible:
		return
	default:
		next = slices.DeleteFunc(slices.Clone(cur), func(v string) bool { return v == value })
	}
	r.change(next, reason)
}

// change asks for next to be the open items for reason: each item it opens
// or closes hears it first through its OnOpenChange, and an item that
// cancels keeps its state. It reports whether the open items are next
// afterwards.
func (r *rootCtx) change(next []string, reason behavior.Reason) bool {
	cur := r.state.Peek()
	want := slices.Clone(next)
	cx := r.comp.Scope()
	without := func(list []string, value string) []string {
		return slices.DeleteFunc(slices.Clone(list), func(v string) bool { return v == value })
	}
	// Closing items hear it first: one that stays open in a single
	// accordion keeps the item that would replace it closed.
	for _, opening := range []bool{false, true} {
		for _, value := range r.items.Values() {
			it := r.byValue[value]
			if it == nil || it.onChange == nil {
				continue
			}
			was, open := slices.Contains(cur, value), slices.Contains(next, value)
			if was == open || open != opening {
				continue
			}
			d := primitive.NewDetails(cx, reason)
			it.onChange(open, d)
			switch {
			case !d.Canceled():
			case open:
				next = without(next, value)
			case r.multiple:
				next = append(slices.Clone(next), value)
			default:
				next = []string{value}
			}
		}
	}
	if !slices.Equal(next, cur) {
		r.state.Set(next, reason)
	}
	return slices.Equal(r.state.Peek(), want)
}

// all asks for every enabled item open, or every item closed, for reason.
func (r *rootCtx) all(open bool, reason behavior.Reason) bool {
	if !open {
		return r.change([]string{}, reason)
	}
	cx := r.comp.Scope()
	var next []string
	for _, value := range r.items.Values() {
		it := r.byValue[value]
		if slices.Contains(r.state.Peek(), value) || it != nil && !core.Untracked(cx, it.disclosure.Disabled) {
			next = append(next, value)
		}
	}
	return r.change(next, reason)
}

func (it *itemCtx) open() bool { return slices.Contains(it.r.state.Get(), it.value) }

// set requests the item open or closed for reason and reports whether it is
// in that state afterwards.
func (it *itemCtx) set(open bool, reason behavior.Reason) bool {
	it.disclosure.Set(open, reason)
	return core.Untracked(it.r.comp.Scope(), it.open) == open
}

// Item is one section of the accordion holding a Trigger and a Content.
// View.Label names the item for agents when its Trigger has no label
// (Value when both are empty) and View.Disabled disables the item.
type Item struct {
	View core.View
	// Value identifies the item in Root's value; it must be unique.
	Value string
	// OnOpenChange runs before the item opens or closes, before Root's
	// OnValueChange; Details.Cancel keeps it as it is.
	OnOpenChange func(open bool, details *primitive.Details)
	// OnOpenChangeComplete runs once the item's Content has opened or
	// closed and its transition has ended.
	OnOpenChangeComplete func(open bool)
}

// Render implements core.Node.
func (i Item) Render(cx *core.Scope) core.Node {
	r := rootKey.Use(cx)
	if r == nil {
		panic("accordion.Item must be rendered inside accordion.Root")
	}
	it := &itemCtx{r: r, value: i.Value, label: primitive.LabelOf(i.View, i.Value), onChange: i.OnOpenChange}
	it.disclosure = behavior.NewDisclosure(cx, behavior.DisclosureOptions{
		Open:         it.open,
		Disabled:     primitive.Any(r.comp.Disabled, i.View.Disabled),
		Shown:        func() bool { return it.panel.Mounted() },
		OnOpenChange: func(open bool, reason behavior.Reason) { r.request(it.value, open, reason) },
	})
	it.panel = behavior.NewPanel(cx, behavior.PanelOptions{
		Open:                 it.open,
		Trigger:              it.disclosure.TriggerRef,
		Size:                 r.size,
		OnOpenChangeComplete: i.OnOpenChangeComplete,
		FocusTrigger: func(ref *core.Ref) {
			if !r.roving.Focus(ref) {
				ref.Focus()
			}
		},
	})
	r.byValue[i.Value] = it
	cx.Cleanup(func() {
		if r.byValue[i.Value] == it {
			delete(r.byValue, i.Value)
		}
	})
	itemKey.Provide(cx, it)
	primitive.ProvideVars(cx, panelVars(it.panel))
	v := i.View
	v.PartStates = primitive.MergeStates(it.states(primitive.Slot("accordion", "item")), v.PartStates)
	b := primitive.Adopt(cx, base.AccordionItem{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Value: i.Value, Disabled: v.Disabled,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}, v)
	b.Disabled = v.Disabled
	return b
}

// panelVars returns the "accordion-panel-height" and "-width" variables of
// panel: its content's measured size.
func panelVars(panel *behavior.Panel) primitive.Vars {
	return primitive.Vars{
		"accordion-panel-height": func() float64 { return float64(panel.Measured().Height) },
		"accordion-panel-width":  func() float64 { return float64(panel.Measured().Width) },
	}
}

// states returns the part states of the item's part slot: its slot when
// set, "open" or "closed" and "disabled".
func (it *itemCtx) states(slot string) func() core.PartStates {
	return func() core.PartStates {
		data := []string{primitive.OpenData(it.open())}
		if slot != "" {
			data = append(data, primitive.DataValue(primitive.DataSlot, slot))
		}
		if it.disclosure.Disabled() {
			data = append(data, primitive.DataDisabled)
		}
		return core.PartStates{Data: data}
	}
}

func use(cx *core.Scope, part string) *itemCtx {
	it := itemKey.Use(cx)
	if it == nil {
		panic("accordion." + part + " must be rendered inside accordion.Item")
	}
	return it
}

// PanelOf returns the Panel of the Item cx is in: its Open, Phase, Height,
// Width and Measured size, tracked, follow the item's Content as it opens
// and closes.
func PanelOf(cx *core.Scope) *behavior.Panel { return use(cx, "PanelOf").panel }

// Header is the heading around an item's Trigger, a base.AccordionHeader of
// Level (3 when 0) showing the "open" data state while its item is open
// ("closed" otherwise) and the disabled state while it is disabled.
type Header struct {
	View  core.View
	Level int
}

// Render implements core.Node.
func (h Header) Render(cx *core.Scope) core.Node {
	it := use(cx, "Header")
	v := h.View
	v.PartStates = primitive.MergeStates(primitive.MergeStates(it.states(primitive.Slot("accordion", "header")), func() core.PartStates {
		return core.PartStates{Disabled: it.disclosure.Disabled()}
	}), v.PartStates)
	b := primitive.Adopt(cx, base.AccordionHeader{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Level: h.Level,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}, v)
	if v.AccessibilityLevel != nil {
		b.AccessibilityLevel = v.AccessibilityLevel
	}
	return b
}

// Trigger toggles its item when pressed, a base.AccordionTrigger. Its View
// defaults to RoleButton, reports the expanded state and takes part in the
// triggers' arrow-key navigation; View.Label names the item for agents.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	it := use(cx, "Trigger")
	if t.View.Label != "" || t.View.LabelFunc != nil {
		it.label = primitive.LabelOf(t.View, it.value)
	}
	c := it.disclosure.BindTrigger(t.View)
	v := primitive.Adopt(cx, base.AccordionTrigger{
		Ref: c.Ref, Hooks: primitive.Hooks(c),
		Class: c.Class, Style: c.Style, StyleFunc: c.StyleFunc, Children: c.Children,
		Label: c.Label, Hint: c.Hint, TestID: c.TestID, OnLayout: c.OnLayout, Tooltip: c.Tooltip,
	}, c)
	// base's trigger is expanded while the item is shown, through its exit
	// transition too; and presses go through the item's disclosure, so its
	// own toggle, which reports to no OnChange, does nothing.
	v = primitive.Part{
		Slot:       primitive.Slot("accordion", "trigger"),
		Scope:      cx,
		Expanded:   it.open,
		PartStates: it.states(""),

		FocusableWhenDisabled: it.r.comp.FocusableWhenDisabled(),
	}.Bind(v)
	v = it.r.roving.Bind(cx, v, behavior.RovingItem{Current: it.open, Disabled: it.disclosure.Disabled})
	it.r.items.Add(cx, v.Ref, it.value, func() string { return it.label() }, it.disclosure.Disabled)
	return v
}

// Content shows its View while its item is open, and through its exit
// transition after it closes, a base.AccordionPanel. It defaults to
// RoleRegion labelled by the item's Trigger and stays mounted but hidden
// while closed unless Lazy is set.
type Content struct {
	View core.View
	// Lazy mounts the content only while its item is open or closing.
	// Agents cannot reveal controls inside unmounted content.
	Lazy bool
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	it := use(cx, "Content")
	render := func(cx *core.Scope) core.Node {
		it.r.comp.Region(cx, it.value, it.disclosure.Open)
		v := c.View
		v.PartStates = primitive.MergeStates(it.states(primitive.Slot("accordion", "content")), v.PartStates)
		v = it.panel.Bind(cx, it.disclosure.BindPanel(v))
		b := primitive.Adopt(cx, base.AccordionPanel{
			Ref: v.Ref, Hooks: primitive.Hooks(v),
			KeepMounted: func() bool { return true },
			Class:       v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
			Label: v.Label, TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
		}, v)
		// Hidden from assistive technology as soon as the item closes,
		// not once base's panel, which follows the shown items, hides.
		b.AccessibilityElementsHidden = v.AccessibilityElementsHidden
		return b
	}
	if c.Lazy {
		return core.Show{When: it.panel.Mounted, Then: render}
	}
	return render(cx)
}
