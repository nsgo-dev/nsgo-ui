// Package menu is a headless dropdown menu: a Trigger opens a Content list
// of Items beside it. Up and Down move between the enabled items, Home and
// End jump to the ends, typing a label's first letters moves to it, and
// Enter, Space or a press activates an item and closes the menu. Escape and
// a press outside close it; focus returns to the trigger except after a
// press outside.
//
//	menu.Root{Label: "File", Children: []core.Node{
//		menu.Trigger{View: core.View{Children: []core.Node{core.Text{Content: "File"}}}},
//		menu.Content{View: core.View{Children: []core.Node{
//			menu.Item{Value: "new", OnSelect: newFile, View: core.View{Label: "New", ...}},
//			menu.Separator{},
//			menu.Group{View: core.View{Label: "Recent", Children: recent}},
//		}}},
//	}}
//
// The Trigger opens the menu on Down, Enter and Space with the first item
// focused, and on Up with the last. Agents see a "menu" component with an
// "open" state, its items and the "setOpen", "open", "close", "toggle" and
// "activate" actions;
// "activate" takes an item's value or label, whether the menu is open or
// not.
package menu

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/overlay"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type item struct {
	ref      *core.Ref
	value    string
	label    func() string
	disabled func() bool
	onSelect func(string, *primitive.Details)
}

type root struct {
	*overlay.Root
	roving    *behavior.RovingFocus
	typeahead *behavior.Typeahead
	items     []*item
	last      bool
	onSelect  func(string, *primitive.Details)
}

var rootKey = core.NewKey[*root]("nsgo-ui/menu.root", nil)

func use(cx *core.Scope) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("menu: part rendered outside menu.Root")
	}
	return r
}

// Root owns the menu's open state, its items and its agent registration. It
// renders its Children without an element of its own.
type Root struct {
	// Open makes the menu controlled; OnOpenChange then stores changes.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// OnSelect runs for every activated item after the item's own OnSelect
	// unless that canceled it.
	OnSelect func(value string, details *primitive.Details)
	// Label names the menu for agents.
	Label     string
	LabelFunc func() string
	// NoWrap stops Up and Down at the first and last items.
	NoWrap bool
	// Modal is behavior.ModalityNone by default; ModalityTrapFocus keeps
	// Tab inside the menu and ModalityModal also makes the page inert. A
	// menu presented as a sheet is modal.
	Modal behavior.Modality
	// Dismissible, when it returns false, keeps the menu open on Escape,
	// back, presses outside and swipes, reporting each to
	// OnDismissAttempt; items, triggers, the Controller and agents still
	// close it.
	Dismissible      func() bool
	OnDismissAttempt func(reason behavior.Reason)
	// FinalFocus returns the Ref focused as the menu closes in place of
	// the trigger; a nil Ref leaves the focus where it is.
	FinalFocus func() *core.Ref
	// OnOpenChangeComplete runs once the menu has opened or closed and its
	// Content's transition has ended.
	OnOpenChangeComplete func(open bool)
	// OnPayloadChange runs before a Trigger or the Controller changes the
	// payload; Details.Cancel keeps the current one.
	OnPayloadChange func(payload any, details *primitive.Details)
	// Controller, when set, opens and closes the menu from outside.
	Controller *Controller
	// FocusableWhenDisabled keeps a disabled Trigger a Tab stop.
	FocusableWhenDisabled bool
	Children              []core.Node
}

// Controller opens the menu from outside with a payload and hears how it
// closed: pass one from NewController in Root.Controller.
type Controller = primitive.OpenController

// Result is how a menu opened with Controller.Open closed.
type Result = primitive.OpenResult

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return primitive.NewOpenController() }

// StateOf returns the state of the menu cx renders in, which its parts'
// views read to style themselves: where the Content went, its motion phase
// and whether it is a sheet. Call it inside the Root.
func StateOf(cx *core.Scope) primitive.PopupState { return use(cx).Root }

// Render implements core.Node.
func (m Root) Render(cx *core.Scope) core.Node {
	r := &root{
		roving:    behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisVertical, HomeKeys: true, NoWrap: m.NoWrap, Manual: true}),
		typeahead: behavior.NewTypeahead(cx, behavior.TypeaheadOptions{}),
		onSelect:  m.OnSelect,
	}
	r.Root = overlay.New(cx, overlay.Options{
		Kind:         "menu",
		Label:        m.Label,
		LabelFunc:    m.LabelFunc,
		Open:         m.Open,
		DefaultOpen:  m.DefaultOpen,
		OnOpenChange: m.OnOpenChange,
		InitialFocus: r.initialFocus,
		// A menu's items take no text, so a touch focuses them too.
		NoTouchPanelFocus:    true,
		Modality:             m.Modal,
		Dismissible:          m.Dismissible,
		OnDismissAttempt:     m.OnDismissAttempt,
		FinalFocus:           m.FinalFocus,
		OnOpenChangeComplete: m.OnOpenChangeComplete,
		OnPayloadChange:      m.OnPayloadChange,
		Controller:           m.Controller,

		FocusableWhenDisabled: m.FocusableWhenDisabled,
	})
	comp := r.Component()
	comp.SetItems(r.agentItems)
	comp.Action("activate", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "activate")
		if err != nil {
			return nil, err
		}
		it, err := r.find(want)
		if err != nil {
			return nil, err
		}
		r.activate(cx, it, behavior.ReasonImperative)
		return it.value, nil
	})
	rootKey.Provide(cx, r)
	return core.Group(m.Children)
}

// sorted returns the mounted items in tree order.
func (r *root) sorted() []*item {
	out := slices.Clone(r.items)
	slices.SortStableFunc(out, func(a, b *item) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	return out
}

func (r *root) enabled(it *item) bool {
	return it.disabled == nil || !core.Untracked(r.Scope(), it.disabled)
}

// initialFocus focuses the first enabled item, or the last after Up on the
// trigger, as the roving Tab stop and returns it.
func (r *root) initialFocus() *core.Ref {
	items := r.sorted()
	if r.last {
		slices.Reverse(items)
	}
	r.last = false
	for _, it := range items {
		if r.roving.Focus(it.ref) {
			return it.ref
		}
	}
	return nil
}

func (r *root) agentItems() []agent.Item {
	items := r.sorted()
	out := make([]agent.Item, len(items))
	for i, it := range items {
		out[i] = agent.Item{Value: it.value, Label: core.Untracked(r.Scope(), it.label), Disabled: !r.enabled(it)}
	}
	return out
}

func (r *root) find(want string) (*item, error) {
	items := r.sorted()
	idx := slices.IndexFunc(items, func(it *item) bool { return it.value == want })
	if idx < 0 {
		want = strings.TrimSpace(want)
		idx = slices.IndexFunc(items, func(it *item) bool {
			return strings.EqualFold(it.value, want) || strings.EqualFold(strings.TrimSpace(core.Untracked(r.Scope(), it.label)), want)
		})
	}
	switch {
	case idx < 0:
		return nil, fmt.Errorf("unknown menu item %q", want)
	case !r.enabled(items[idx]):
		return nil, fmt.Errorf("menu item %q is disabled", core.Untracked(r.Scope(), items[idx].label))
	}
	return items[idx], nil
}

// activate runs the item's OnSelect and the Root's for reason, then closes
// the menu unless one of them canceled, returning the item's value to the
// Controller's Open callbacks.
func (r *root) activate(cx *core.Scope, it *item, reason behavior.Reason) {
	var d *primitive.Details
	if !primitive.Dispatch(cx, reason, func(dd *primitive.Details) {
		d = dd
		if it.onSelect != nil {
			it.onSelect(it.value, d)
		}
		if !d.Canceled() && r.onSelect != nil {
			r.onSelect(it.value, d)
		}
	}) {
		return
	}
	r.Component().Emit("activated", nil, it.value, d)
	_ = r.CloseWith(it.value, reason)
}

// seek moves focus to the next enabled item whose label starts with
// the typed prefix.
func (r *root) seek(ch string, from *item) bool {
	items := r.sorted()
	idx, ok := r.typeahead.Match(ch, len(items),
		func(i int) string { return core.Untracked(r.Scope(), items[i].label) },
		func(i int) bool { return !r.enabled(items[i]) },
		slices.Index(items, from))
	return ok && r.roving.Focus(items[idx].ref)
}

// Trigger is the button that opens and closes the menu and anchors its
// Content; place it before Content. Several triggers can share one menu,
// each opening it with its own Payload, which the items read from
// Controller.Payload.
type Trigger struct {
	View core.View
	// Payload is what the menu opens with; comparable values only.
	Payload any
	// Shortcut is a key chord that toggles the menu as pressing the
	// trigger does.
	Shortcut string
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := primitive.Part{
		OnKeyDown: func(ev core.KeyEvent) bool {
			switch ev.Key {
			case "down", "up":
				r.last = ev.Key == "up"
				if r.Peek() {
					r.initialFocus()
					return true
				}
				if r.SetOpen(true, behavior.ReasonTriggerPress) != nil {
					r.last = false
				}
				return true
			}
			return false
		},
	}.Bind(t.View)
	return r.TriggerPart(cx, v, overlay.TriggerOptions{Payload: t.Payload, Shortcut: t.Shortcut})
}

// Content is the menu's list, laid in an overlay beside its anchor, the
// trigger that opened it by default, or in a sheet along the window's
// bottom. It stays mounted, hidden, while the menu is closed, so agents
// list its items, and shown while it closes until its transition ends. It
// closes for ReasonAnchorHidden once its anchor unmounts or leaves the
// window, and shows the data states popover.Content does.
type Content struct {
	View core.View
	// Side, Align, SideOffset, AlignOffset, CollisionPadding, Anchor,
	// ArrowPadding and Presentation are popover.Content's.
	Side                                      behavior.Side
	Align                                     core.Align
	SideOffset, AlignOffset, CollisionPadding core.Points
	Anchor                                    behavior.Anchor
	ArrowPadding                              core.Points
	Presentation                              behavior.Presentation
	// Placement, Offset and Margin are the former Side, SideOffset and
	// CollisionPadding, used while those are zero.
	Placement      core.Placement
	Offset, Margin core.Points
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := c.View
	v.Children = append(slices.Clone(v.Children), r.roving.Keys())
	return r.Anchored(cx, overlay.Placement{
		Side: c.Side, Align: c.Align, SideOffset: c.SideOffset, AlignOffset: c.AlignOffset,
		CollisionPadding: c.CollisionPadding, Anchor: c.Anchor, ArrowPadding: c.ArrowPadding,
		Presentation: c.Presentation,
	}.Or(c.Placement, c.Offset, c.Margin), v, core.RoleMenu)
}

// Arrow points from the Content at its anchor, as popover.Arrow does.
type Arrow struct{ View core.View }

// Render implements core.Node.
func (a Arrow) Render(cx *core.Scope) core.Node { return use(cx).Arrow(cx, a.View) }

// Item is one action in the menu. Its View defaults to RoleMenuItem;
// View.Label names it for typeahead, agents and screen readers (Value when
// empty) and View.Disabled keeps it from being focused or activated.
type Item struct {
	View core.View
	// Value identifies the item to OnSelect and agents.
	Value string
	// OnSelect runs when the item is activated; Details.Cancel keeps the
	// menu open and skips Root.OnSelect.
	OnSelect func(value string, details *primitive.Details)
}

// Render implements core.Node.
func (i Item) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := i.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	it := &item{ref: v.Ref, value: i.Value, label: primitive.LabelOf(v, i.Value), onSelect: i.OnSelect}
	r.items = append(r.items, it)
	cx.Cleanup(func() { r.items = slices.DeleteFunc(r.items, func(e *item) bool { return e == it }) })

	v = primitive.Part{
		Scope:     cx,
		Role:      core.RoleMenuItem,
		LabelFunc: it.label,
		OnPress:   func(core.PressEvent) { r.activate(cx, it, behavior.ReasonItemPress) },
		OnKeyDown: func(ev core.KeyEvent) bool {
			ch, ok := behavior.IsTypeaheadKey(ev)
			return ok && r.seek(ch, it)
		},
	}.Bind(v)
	it.disabled = v.Disabled
	return r.roving.Bind(cx, v, behavior.RovingItem{Disabled: v.Disabled})
}

// Separator divides groups of items; it takes no focus.
type Separator struct{ View core.View }

// Render implements core.Node.
func (s Separator) Render(cx *core.Scope) core.Node {
	use(cx)
	v := s.View
	v.NoFocus = true
	return v
}

// Group holds related items; its View defaults to RoleGroup and View.Label
// names it for screen readers.
type Group struct{ View core.View }

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	use(cx)
	return primitive.Part{Role: core.RoleGroup}.Bind(g.View)
}
