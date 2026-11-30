// Package accordion is a headless stack of disclosures: Items, each a
// Trigger that shows and hides its Content, with one or several open at a
// time.
//
//	accordion.Root{View: core.View{Label: "FAQ", Children: ...}}
//	  accordion.Item{Value: "ship", View: core.View{Children: ...}}
//	    accordion.Trigger{View: core.View{Label: "Shipping", Children: ...}}
//	    accordion.Content{View: core.View{Children: ...}}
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
// transition ends, with the "starting" and "ending" data states in those
// phases. Closing an item with the focus inside its Content sends the focus
// to its Trigger.
package accordion

import (
	"fmt"
	"slices"
	"strings"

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
}

type itemCtx struct {
	r          *rootCtx
	value      string
	label      func() string
	disclosure *behavior.Disclosure
	panel      *behavior.Panel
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
	Controller *primitive.StateController[[]string]
	// FocusableWhenDisabled keeps disabled triggers reachable with the
	// arrow keys; pressing them still does nothing.
	FocusableWhenDisabled bool
	// Multiple lets several items be open at once. Otherwise opening an item
	// closes the open one.
	Multiple bool
	// Collapsible lets the only open item close when Multiple is false.
	Collapsible bool
}

// Render implements core.Node.
func (a Root) Render(cx *core.Scope) core.Node {
	v := a.View
	r := &rootCtx{byValue: map[string]*itemCtx{}, multiple: a.Multiple, collapsible: a.Collapsible}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "accordion",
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
	a.Controller.Attach(cx, r.state)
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
		if !r.state.Set(next, behavior.ReasonImperative) && !slices.Equal(r.state.Peek(), next) {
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
	return r.comp.Root(v)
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
	r.state.Update(func(cur []string) []string {
		has := slices.Contains(cur, value)
		switch {
		case open == has:
			return cur
		case open && r.multiple:
			return append(slices.Clone(cur), value)
		case open:
			return []string{value}
		case !r.multiple && !r.collapsible:
			return cur
		}
		return slices.DeleteFunc(slices.Clone(cur), func(v string) bool { return v == value })
	}, reason)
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
}

// Render implements core.Node.
func (i Item) Render(cx *core.Scope) core.Node {
	r := rootKey.Use(cx)
	if r == nil {
		panic("accordion.Item must be rendered inside accordion.Root")
	}
	it := &itemCtx{r: r, value: i.Value, label: primitive.LabelOf(i.View, i.Value)}
	it.disclosure = behavior.NewDisclosure(cx, behavior.DisclosureOptions{
		Open:         it.open,
		Disabled:     primitive.Any(r.comp.Disabled, i.View.Disabled),
		Shown:        func() bool { return it.panel.Mounted() },
		OnOpenChange: func(open bool, reason behavior.Reason) { r.request(it.value, open, reason) },
	})
	it.panel = behavior.NewPanel(cx, behavior.PanelOptions{
		Open:    it.open,
		Trigger: it.disclosure.TriggerRef,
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
	return i.View
}

func use(cx *core.Scope, part string) *itemCtx {
	it := itemKey.Use(cx)
	if it == nil {
		panic("accordion." + part + " must be rendered inside accordion.Item")
	}
	return it
}

// Trigger toggles its item when pressed. Its View defaults to RoleButton,
// reports the expanded state and takes part in the triggers' arrow-key
// navigation; View.Label names the item for agents.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	it := use(cx, "Trigger")
	if t.View.Label != "" || t.View.LabelFunc != nil {
		it.label = primitive.LabelOf(t.View, it.value)
	}
	v := it.disclosure.BindTrigger(t.View)
	v = primitive.Part{Scope: cx, FocusableWhenDisabled: it.r.comp.FocusableWhenDisabled()}.Bind(v)
	v = it.r.roving.Bind(cx, v, behavior.RovingItem{Current: it.open, Disabled: it.disclosure.Disabled})
	it.r.items.Add(cx, v.Ref, it.value, func() string { return it.label() }, it.disclosure.Disabled)
	return v
}

// Content shows its View while its item is open, and through its exit
// transition after it closes. It defaults to RoleRegion labelled by the
// item's Trigger and stays mounted but hidden while closed unless Lazy is
// set.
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
		return it.panel.Bind(cx, it.disclosure.BindPanel(c.View))
	}
	if c.Lazy {
		return core.Show{When: it.panel.Mounted, Then: render}
	}
	return render(cx)
}
