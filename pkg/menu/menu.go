// Package menu is a headless dropdown and context menu: a Trigger, or a
// ContextTrigger area, opens a Content list of items beside it. Up and Down
// move between the enabled items, Home and End jump to the ends, typing a
// label's first letters moves to it, the pointer resting on an item focuses
// it, and Enter, Space or a press activates an item and closes the menu.
// Escape and a press outside close it; focus returns to the trigger except
// after a press outside.
//
//	menu.Root{Label: "File", Children: []core.Node{
//		menu.Trigger{View: core.View{Children: []core.Node{core.Text{Content: "File"}}}},
//		menu.Content{View: core.View{Children: []core.Node{
//			menu.Item{Value: "new", Shortcut: "mod+n", OnSelect: newFile, View: core.View{Label: "New", ...}},
//			menu.CheckboxItem{Value: "wrap", Checked: wrap.Get, OnCheckedChange: setWrap, View: ...},
//			menu.Separator{},
//			menu.Sub{Children: []core.Node{
//				menu.SubTrigger{View: core.View{Label: "Recent", ...}},
//				menu.SubContent{View: core.View{Children: recent}},
//			}},
//		}}},
//	}}
//
// Items are actions (Item), toggles (CheckboxItem) and choices (RadioItem
// inside a RadioGroup); toggles and choices keep the menu open unless
// CloseOnSelect. An Item's OnAction may finish later: the item is pending
// meanwhile and the menu closes once it succeeds. A Sub nests a menu: its
// SubTrigger opens it after the pointer rests on it for 100 ms, or with
// Right (Left in right-to-left layouts), Enter or Space, and Left closes it
// again; the pointer may cross the trigger's siblings diagonally on its way
// to the submenu without closing it. Presented as a sheet, a submenu
// replaces its parent's level.
//
// The Trigger opens the menu on Down, Enter and Space with the first item
// focused, and on Up with the last. A ContextTrigger opens it at the
// pointer on a secondary click or a long press, and at itself on Shift+F10.
//
// Agents see a "menu" component with an "open" state, its items and the
// "setOpen", "open", "close", "toggle" and "activate" actions; "activate"
// takes an item's value or label, whether the menu is open or not, and
// reaches the items of its submenus too. Each submenu is a "menu" of its
// own, a CheckboxItem a "checkbox" with "setChecked" and "toggle", and a
// RadioGroup a "radiogroup" with "setValue"; agents reach them while the
// menu is closed, which opens it.
package menu

import (
	"fmt"
	"slices"
	"strings"
	"time"

	imenubar "github.com/nsgo-dev/nsgo-ui/internal/menubar"
	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// level is one list of items with its overlay: the menu's own, or a
// submenu's.
type level struct {
	*overlay.Root
	m         *root
	parent    *level
	roving    *behavior.RovingFocus
	typeahead *behavior.Typeahead
	items     []*item
	// last focuses the last item as the level opens, after Up on its
	// trigger. hover is set while a submenu opens for the pointer resting
	// on its trigger, which leaves the focus there.
	last  bool
	hover bool
	// over is the item the pointer is on.
	over *item
	// subs are the submenus opened from this level's items; subsChanged
	// counts their changes, for reactive computations.
	subs        []*level
	subsChanged *core.Signal[int]

	// A submenu's: the SubTrigger item opening it, its panel, the safe
	// area toward it, the pending open and whether the pointer is on it.
	trigger   *item
	panel     *core.Ref
	safe      *behavior.SafeArea
	openDelay time.Duration
	stopOpen  func() bool
	onContent bool
	// exit is where the pointer was last on the trigger, until the safe
	// area starts from it.
	exit *core.Point
}

type root struct {
	*level
	onSelect func(string, *primitive.Details)
	noWrap   bool
	// all are the mounted items of every level.
	all []*item
	// data are the items Root.Items declares, entries the declarations.
	data    []*item
	entries []Entry
	// point is where a ContextTrigger opened the menu; contexts counts the
	// mounted ContextTriggers.
	point    *core.Signal[*core.Point]
	contexts int
	// bar is the enclosing menubar.Root, if any.
	bar             *imenubar.Host
	barEntry        *imenubar.Menu
	triggerDisabled func() bool
}

var (
	rootKey  = core.NewKey[*root]("nsgo-ui/menu.root", nil)
	levelKey = core.NewKey[*level]("nsgo-ui/menu.level", nil)
)

func useRoot(cx *core.Scope) *root {
	m := rootKey.Use(cx)
	if m == nil {
		panic("menu: part rendered outside menu.Root")
	}
	return m
}

func use(cx *core.Scope) *level {
	useRoot(cx)
	return levelKey.Use(cx)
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
	// Items declares the menu's items as data, which an Entries part
	// inside Content renders. Their shortcuts work while the menu is
	// closed, and agents list and activate them whether or not they are
	// rendered.
	Items []Entry
	// NoWrap stops Up and Down at the first and last items; by default
	// they loop around, in submenus too.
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

// StateOf returns the state of the menu or submenu cx renders in, which
// its parts' views read to style themselves: where the Content went, its
// motion phase and whether it is a sheet. Call it inside the Root.
func StateOf(cx *core.Scope) primitive.PopupState { return use(cx).Root }

// Render implements core.Node.
func (m Root) Render(cx *core.Scope) core.Node {
	bar := imenubar.Use(cx)
	fwd := m.FocusableWhenDisabled
	if bar != nil && bar.FocusableWhenDisabled != nil && bar.FocusableWhenDisabled() {
		fwd = true
	}
	r := &root{onSelect: m.OnSelect, noWrap: m.NoWrap, entries: m.Items, point: core.NewSignal[*core.Point](cx, nil), bar: bar}
	r.level = newLevel(cx, r, nil, m.NoWrap, overlay.Options{
		Kind:         "menu",
		Label:        m.Label,
		LabelFunc:    m.LabelFunc,
		Open:         m.Open,
		DefaultOpen:  m.DefaultOpen,
		OnOpenChange: m.OnOpenChange,
		// A menu's items take no text, so a touch focuses them too.
		NoTouchPanelFocus:    true,
		Modality:             m.Modal,
		Dismissible:          m.Dismissible,
		OnDismissAttempt:     m.OnDismissAttempt,
		FinalFocus:           m.FinalFocus,
		OnOpenChangeComplete: m.OnOpenChangeComplete,
		OnPayloadChange:      m.OnPayloadChange,
		Controller:           m.Controller,

		FocusableWhenDisabled: fwd,
	})
	if bar != nil {
		entry := &imenubar.Menu{
			Label: r.Component().Label,
			Open:  r.Open,
			Peek:  r.Peek,
			Disabled: func() bool {
				return (bar.Disabled != nil && bar.Disabled()) || (r.triggerDisabled != nil && r.triggerDisabled())
			},
			Trigger: r.TriggerRef,
			OpenMenu: func(last, hover bool, reason behavior.Reason) error {
				r.last, r.hover = last, hover
				if r.Peek() {
					if !hover {
						r.initialFocus()
					}
					return nil
				}
				err := r.SetOpen(true, reason)
				if err != nil {
					r.last, r.hover = false, false
					return err
				}
				r.ReturnToTrigger()
				return nil
			},
			CloseMenu: func(returnFocus bool, reason behavior.Reason) error {
				if !returnFocus {
					return r.CloseNoFocus(reason)
				}
				return r.SetOpen(false, reason)
			},
		}
		r.barEntry = entry
		bar.Register(cx, entry)
		was := core.Untracked(cx, r.Open)
		cx.Effect(func() {
			now := r.Open()
			if now && !was {
				cx.Untrack(func() { bar.Opened(entry, behavior.ReasonImperative) })
			}
			was = now
		})
	}
	cx.Effect(func() {
		if !r.Open() {
			cx.Untrack(func() { r.point.Set(nil) })
		}
	})
	r.declare(cx, m.Items)
	rootKey.Provide(cx, r)
	return core.Group(m.Children)
}

// newLevel creates a level owned by cx with its overlay and agent
// component.
func newLevel(cx *core.Scope, m *root, parent *level, noWrap bool, o overlay.Options) *level {
	lv := &level{
		m:           m,
		parent:      parent,
		roving:      behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisVertical, HomeKeys: true, NoWrap: noWrap, Manual: true, Remember: true}),
		typeahead:   behavior.NewTypeahead(cx, behavior.TypeaheadOptions{}),
		subsChanged: core.NewSignal(cx, 0),
	}
	o.InitialFocus = lv.initialFocus
	lv.Root = overlay.New(cx, o)
	comp := lv.Component()
	comp.SetItems(lv.agentItems)
	comp.Action("activate", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "activate")
		if err != nil {
			return nil, err
		}
		it, err := lv.find(want)
		if err != nil {
			return nil, err
		}
		return m.activate(cx, it, behavior.ReasonImperative, true)
	})
	levelKey.Provide(cx, lv)
	return lv
}

// sortItems returns items in tree order.
func sortItems(items []*item) []*item {
	out := slices.Clone(items)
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

// sorted returns the level's mounted items in tree order.
func (lv *level) sorted() []*item { return sortItems(lv.items) }

func (lv *level) enabled(it *item) bool {
	return it.disabled == nil || !core.Untracked(lv.Scope(), it.disabled)
}

// initialFocus focuses the first enabled item, or the last after Up on the
// trigger, as the roving Tab stop and returns it. A submenu opened by the
// pointer resting on its trigger leaves the focus there.
func (lv *level) initialFocus() *core.Ref {
	if lv.hover {
		lv.hover = false
		return nil
	}
	items := lv.sorted()
	if lv.last {
		slices.Reverse(items)
	}
	lv.last = false
	for _, it := range items {
		if lv.roving.Focus(it.ref) {
			return it.ref
		}
	}
	return nil
}

func (lv *level) agentItems() []agent.Item {
	var out []agent.Item
	seen := map[string]bool{}
	for _, it := range lv.sorted() {
		if it.kind == kindSub {
			continue
		}
		seen[it.value] = true
		out = append(out, lv.agentItem(it))
	}
	if lv.parent == nil {
		// Declared items not rendered, as while no Entries part is.
		for _, it := range lv.m.data {
			if it.top && !seen[it.value] {
				out = append(out, lv.agentItem(it))
			}
		}
	}
	return out
}

func (lv *level) agentItem(it *item) agent.Item {
	return agent.Item{Value: it.value, Label: core.Untracked(lv.Scope(), it.label), Disabled: !lv.enabled(it)}
}

// find returns the item whose value, or else label, is want: among the
// level's items first, then for the menu's own level among its submenus'
// and its declared items.
func (lv *level) find(want string) (*item, error) {
	lists := [][]*item{lv.sorted()}
	if lv.parent == nil {
		lists = append(lists, sortItems(lv.m.all), lv.m.data)
	}
	for _, exact := range []bool{true, false} {
		for _, items := range lists {
			idx := slices.IndexFunc(items, func(it *item) bool { return it.kind != kindSub && lv.matches(it, want, exact) })
			if idx < 0 {
				continue
			}
			if it := items[idx]; !lv.enabled(it) {
				return nil, fmt.Errorf("menu item %q is disabled", core.Untracked(lv.Scope(), it.label))
			}
			return items[idx], nil
		}
	}
	return nil, fmt.Errorf("unknown menu item %q", want)
}

func (lv *level) matches(it *item, want string, exact bool) bool {
	if exact {
		return it.value == want
	}
	want = strings.TrimSpace(want)
	return strings.EqualFold(it.value, want) || strings.EqualFold(strings.TrimSpace(core.Untracked(lv.Scope(), it.label)), want)
}

// seek moves focus to the next enabled item whose label starts with
// the typed prefix.
func (lv *level) seek(ch string, from *item) bool {
	items := lv.sorted()
	idx, ok := lv.typeahead.Match(ch, len(items),
		func(i int) string { return core.Untracked(lv.Scope(), items[i].label) },
		func(i int) bool { return !lv.enabled(items[i]) },
		slices.Index(items, from))
	return ok && lv.roving.Focus(items[idx].ref)
}

// hovered follows the pointer at p over the level's item it, nil off its
// items: unless the pointer is on its way to an open submenu, the
// submenus of other items close and it takes the focus.
func (lv *level) hovered(it *item, p core.Point) {
	for _, s := range lv.subs {
		if s.trigger != it {
			// Off the trigger: the safe area starts where it left, whether
			// or not the trigger heard the pointer leave yet.
			s.startSafe()
		}
	}
	for _, s := range lv.subs {
		if s.safe.Contains(p) {
			return
		}
	}
	for _, s := range lv.subs {
		s.safe.Stop()
		if s.trigger != it && s.Peek() {
			s.cancelOpen()
			_ = s.SetOpen(false, behavior.ReasonHover)
		}
	}
	if it != nil && lv.enabled(it) && !it.ref.HoldsFocus() {
		lv.roving.Focus(it.ref)
	}
}

// closeKey is the arrow key that closes a submenu: the one pointing back
// at its trigger. openKey is the other.
func closeKey(cx *core.Scope) string {
	if core.Untracked(cx, cx.Env().RTL) {
		return "right"
	}
	return "left"
}

func openKey(cx *core.Scope) string {
	if core.Untracked(cx, cx.Env().RTL) {
		return "left"
	}
	return "right"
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
	r := useRoot(cx)
	tv := t.View
	if r.bar != nil {
		r.triggerDisabled = tv.Disabled
		if r.bar.Disabled != nil {
			tv.Disabled = primitive.Any(r.bar.Disabled, tv.Disabled)
		}
		if tv.Role == core.RoleNone {
			tv.Role = core.RoleMenuItem
		}
	}
	v := primitive.Part{
		OnKeyDown: func(ev core.KeyEvent) bool {
			if r.bar != nil && r.bar.Vertical() {
				if ev.Modifiers == (core.Modifiers{}) && ev.Key == openKey(cx) {
					r.last = false
					if r.Peek() {
						r.initialFocus()
						return true
					}
					_ = r.SetOpen(true, behavior.ReasonTriggerPress)
					return true
				}
				return false
			}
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
	}.Bind(tv)
	v = r.TriggerPart(cx, v, overlay.TriggerOptions{Payload: t.Payload, Shortcut: t.Shortcut})
	if r.bar != nil {
		v = r.bar.BindTrigger(cx, r.barEntry, v)
	}
	return v
}

// Content is the menu's list, laid in an overlay beside its anchor, the
// trigger that opened it by default or the point a ContextTrigger was
// pressed at, or in a sheet along the window's bottom. It stays mounted,
// hidden, while the menu is closed, so agents list its items, and shown
// while it closes until its transition ends. It closes for
// ReasonAnchorHidden once its anchor unmounts or leaves the window, and
// shows the data states popover.Content does. Presented as a sheet, its
// items, separators and group labels are hidden while one of its submenus
// is open, which takes its place.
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
	r := useRoot(cx)
	p := overlay.Placement{
		Side: c.Side, Align: c.Align, SideOffset: c.SideOffset, AlignOffset: c.AlignOffset,
		CollisionPadding: c.CollisionPadding, Anchor: c.Anchor, ArrowPadding: c.ArrowPadding,
		Presentation: c.Presentation,
	}.Or(c.Placement, c.Offset, c.Margin)
	if p.Anchor.IsZero() && r.contexts > 0 {
		// Opened by a ContextTrigger, the menu lies at the pointer, its
		// start corner on it.
		p.Anchor = behavior.Anchor{Bounds: r.contextBounds}
		if p.Align == 0 {
			p.Align = core.AlignStart
		}
	}
	if r.bar != nil {
		if r.bar.Vertical() && c.Side == 0 && c.Placement == 0 {
			p.Side = behavior.SideEnd
		}
		if p.Align == 0 {
			p.Align = core.AlignStart
		}
	}
	return r.level.content(cx, c.View, p)
}

// contextBounds is where a context menu lies: at the point a
// ContextTrigger was pressed at, or along the trigger that opened it.
func (r *root) contextBounds() core.Bounds {
	if p := r.point.Get(); p != nil {
		return core.Bounds{Origin: *p}
	}
	b, _ := r.TriggerRef().Bounds()
	return b
}

// content renders the level's panel as p places it.
func (lv *level) content(cx *core.Scope, v core.View, p overlay.Placement) core.Node {
	v.Children = append(slices.Clone(v.Children), lv.roving.Keys())
	move := v.OnMouseMove
	v.OnMouseMove = func(ev core.MouseEvent) {
		lv.hovered(lv.over, ev.PagePosition)
		if move != nil {
			move(ev)
		}
	}
	if lv.parent != nil {
		enter, leave := v.OnMouseEnter, v.OnMouseLeave
		v.OnMouseEnter = func(ev core.MouseEvent) {
			lv.onContent = true
			lv.safe.Stop()
			if enter != nil {
				enter(ev)
			}
		}
		v.OnMouseLeave = func(ev core.MouseEvent) {
			lv.onContent = false
			if leave != nil {
				leave(ev)
			}
		}
		if v.Ref == nil {
			v.Ref = new(core.Ref)
		}
		lv.panel = v.Ref
	}
	return lv.Anchored(cx, p, v, core.RoleMenu)
}

// replaced reports whether the level is a sheet one of whose submenus is
// open, which takes its place: its items, separators and group labels are
// hidden meanwhile. Tracked.
func (lv *level) replaced() bool { return lv.Sheet() && lv.subOpen() }

// hideWhen returns v hidden (DisplayNone) while hide returns true.
func hideWhen(v core.View, hide func() bool) core.View {
	style, base := v.StyleFunc, v.Style
	v.StyleFunc = func() core.Style {
		s := base
		if style != nil {
			s = s.Merge(style())
		}
		if hide() {
			s.Display = core.DisplayNone
		}
		return s
	}
	return v
}

// subOpen reports whether one of the level's submenus is open, tracked.
func (lv *level) subOpen() bool {
	lv.subsChanged.Get()
	for _, s := range lv.subs {
		if s.Open() {
			return true
		}
	}
	return false
}

// textOf returns the text of the core.Text nodes among nodes.
func textOf(nodes []core.Node) string {
	var out []string
	for _, n := range nodes {
		switch n := n.(type) {
		case core.Text:
			out = append(out, n.Content)
		case core.View:
			if s := textOf(n.Children); s != "" {
				out = append(out, s)
			}
		}
	}
	return strings.Join(out, " ")
}

// Arrow points from the Content at its anchor, as popover.Arrow does.
type Arrow struct{ View core.View }

// Render implements core.Node.
func (a Arrow) Render(cx *core.Scope) core.Node { return use(cx).Arrow(cx, a.View) }

// Separator divides groups of items; it takes no focus.
type Separator struct{ View core.View }

// Render implements core.Node.
func (s Separator) Render(cx *core.Scope) core.Node {
	lv := use(cx)
	v := s.View
	v.NoFocus = true
	return hideWhen(v, lv.replaced)
}

// group is a Group's or RadioGroup's: the Ref and the text of its
// GroupLabel.
type group struct {
	label *core.Ref
	name  func() string
}

var groupKey = core.NewKey[*group]("nsgo-ui/menu.group", nil)

// Group holds related items; its View defaults to RoleGroup and is named
// by View.Label or its GroupLabel.
type Group struct{ View core.View }

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	use(cx)
	gr := &group{label: new(core.Ref)}
	groupKey.Provide(cx, gr)
	return primitive.Part{Role: core.RoleGroup, LabelledBy: []*core.Ref{gr.label}}.Bind(g.View)
}

// GroupLabel is the visible heading naming the Group or RadioGroup it is
// in, for screen readers and, by its View.Label or else its text, for
// agents; it takes no focus.
type GroupLabel struct{ View core.View }

// Render implements core.Node.
func (l GroupLabel) Render(cx *core.Scope) core.Node {
	lv := use(cx)
	v := hideWhen(l.View, lv.replaced)
	v.NoFocus = true
	if g := groupKey.Use(cx); g != nil {
		v = primitive.Part{Ref: g.label}.Bind(v)
		g.name = primitive.LabelOf(v, textOf(v.Children))
	}
	return v
}
