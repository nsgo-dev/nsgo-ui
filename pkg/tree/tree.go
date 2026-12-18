// Package tree is a headless hierarchical list of selectable, checkable,
// expandable items, whose children may load later and which can be
// reordered and nested by dragging.
//
// A Root holds the selected, checked and expanded keys and registers a
// "tree" component with the active agent.Bridge. Each Item is one node; a
// Group inside it holds its children and makes it a branch, a Toggle
// expands and collapses it and an ItemCheckbox checks it:
//
//	tree.Root[string]{View: core.View{Label: "Files", Children: []core.Node{
//		tree.Item[string]{Value: "src", View: core.View{Label: "src", Children: []core.Node{
//			tree.Toggle{View: core.View{Children: ...}},
//			core.Text{Content: "src"},
//			tree.Group{View: core.View{Children: []core.Node{
//				tree.Item[string]{Value: "main.go", View: core.View{Label: "main.go", ...}},
//			}}},
//		}}},
//	}}}
//
// Root.Items renders the same from data, such as behavior.TreeFromPaths
// builds, each item's View coming from RenderItem.
//
// Items form one Tab stop. Up and Down move between the visible items, Home
// and End jump to the first and last, Right expands a collapsed branch or
// enters an expanded one, Left collapses an expanded branch or goes to the
// parent, Alt+Right and Alt+Left expand and collapse the focused item with
// every branch under it (all mirrored in RTL), "*" expands every sibling
// of the focused item, and typing focuses the next item whose label starts
// with what was typed. A single selection follows the focus; a multiple one
// keeps it apart as a listbox does: Enter, Space or a press toggle the
// focused item, Shift extends a range and mod+a selects every visible item.
// Mode SelectNone selects nothing. Disabled items are skipped and cannot be
// selected or checked.
//
// With Checkable, Space checks the focused item instead, and CheckStrategy
// says how a check spreads: under the cascading strategies a branch with
// some of its leaves checked is indeterminate (mixed). Current marks the
// item of the page on show, OnAction runs, possibly for a while, when an
// item is pressed or Enter is pressed on it, and ExpandOnPress makes those
// expand and collapse a branch too. HasChildren and LoadChildren load an
// item's children the first time it is expanded; a failed load is tried
// again by expanding the item again, or by Right on it.
//
// With OnMove set the items can be dragged (behavior.DragDrop, on
// behavior.Drag and AutoScroll): a pointer drops an item before,
// after or inside the item under it, and on the focused item Space picks it
// up (so a multiple selection toggles with Enter, and a Checkable tree
// moves items only by pointer and agents), Up and Down move it
// through the places it can go, Space or Enter drops it and Escape or Tab
// cancels. OnMove reports the new parent and index; the application moves
// its data, and the moved item keeps the focus and shows inside its new,
// expanded parent.
//
// A Controller reads and sets the selection and the checked items and
// expands, collapses and reveals items from outside.
//
// Agents read "value" (the selected keys, as a listbox's), "expanded",
// "checked", "current", the items whose action is "pending" or
// "actionFailed", those "loading" or that failed to ("loadFailed"), and the
// items in tree order. They act with "setValue", "toggle", "clear" (not in
// Mode SelectNone), "expand", "collapse", "expandAll", "collapseAll",
// "check" and "setChecked" with Checkable, "activate" with OnAction, and
// "move" with OnMove. A collapsed Group stays mounted but hidden, so an
// agent acting on a control inside it expands every ancestor first through
// Reveals.
package tree

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/internal/pick"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

var (
	rootKey = core.NewKey[any]("nsgo-ui/tree.root", nil)
	itemKey = core.NewKey[any]("nsgo-ui/tree.item", nil)
)

// SelectionMode is how a tree's items are selected.
type SelectionMode uint8

const (
	// SelectSingle selects one item, which follows the focus.
	SelectSingle SelectionMode = iota
	// SelectMultiple selects several items, apart from the focus.
	SelectMultiple
	// SelectNone selects nothing: presses and Enter only expand, check
	// and act.
	SelectNone
)

// Move is where a drag or an agent moved the item Key: to Target, which
// puts it under Parent (the top level when HasParent is false) at Index
// among Parent's other children.
type Move[K comparable] struct {
	Key       K
	Target    behavior.DropTarget[K]
	Parent    K
	HasParent bool
	Index     int
}

// Root is a tree of items keyed by K. Its View defaults to RoleTree;
// View.Label names it for agents and View.Disabled disables every item.
type Root[K comparable] struct {
	View core.View
	// Value makes the selection controlled; OnValueChange must store
	// accepted values. A single selection holds at most one key.
	Value func() []K
	// DefaultValue is the initial selection when Value is nil.
	DefaultValue []K
	// OnValueChange runs before each selection change; Details.Cancel keeps
	// the value.
	OnValueChange func(value []K, details *primitive.Details)
	// OnValueCommit reports each selection change once it is applied; it
	// cannot cancel it.
	OnValueCommit func(value []K, details *primitive.Details)
	// Controller, when set, reads and sets the selection, expands,
	// collapses and reveals items and sets the checked items from outside.
	Controller *Controller[K]
	// ReadOnly keeps the items focusable and expandable but stops a person
	// or an agent from changing the selection or the checked items or
	// moving items.
	ReadOnly func() bool
	// Multiple allows several selected items; it is Mode SelectMultiple.
	Multiple bool
	// Mode is how items are selected: one at a time (SelectSingle, the
	// default), several (SelectMultiple) or not at all (SelectNone), for a
	// tree whose items only navigate, check or act.
	Mode SelectionMode
	// Checkable gives each item a checked state, which Space, an
	// ItemCheckbox part and agents toggle and which CheckStrategy spreads
	// through the tree.
	Checkable bool
	// Checked makes the checked items controlled; OnCheckedChange must
	// store accepted values.
	Checked func() []K
	// DefaultChecked is the initially checked items when Checked is nil.
	DefaultChecked []K
	// OnCheckedChange runs before each change of the checked items;
	// Details.Cancel keeps them.
	OnCheckedChange func(checked []K, details *primitive.Details)
	// CheckStrategy is how checking an item spreads and which keys the
	// checked value holds (behavior.TreeCheckLeaf by default): the
	// cascading strategies check every enabled leaf under an item and show
	// a branch with some of its leaves checked as indeterminate. The tree
	// counts the items mounted, so the children of a Lazy Group count once
	// it shows them.
	CheckStrategy behavior.TreeCheckStrategy
	// Current returns the item of the page or document on show, if any,
	// which shows the "current" data state, takes the Tab stop while
	// nothing is selected and is the "current" agents read.
	Current func() (K, bool)
	// OnAction runs when an item is activated by a press or Enter, after
	// the selection changes, and may finish later: until it calls done
	// the item is pending (busy, its presses ignored), and an error leaves
	// it in the error state until its next activation.
	OnAction func(key K, details *primitive.Details, done func(err error))
	// ExpandOnPress makes a press or Enter on a branch expand or collapse
	// it too.
	ExpandOnPress bool
	// Items, when set, renders the tree from data, as
	// behavior.TreeFromPaths builds it: an Item for each node, with its
	// children in a Group, after View.Children.
	Items []behavior.TreeItem[K]
	// RenderItem returns the View of an item rendered from Items or from
	// what LoadChildren returned; it must place ItemData.Group, the
	// item's children, inside. When nil the item shows its label and
	// then its Group. The View's Label defaults to the item's Label and
	// it is disabled when the item is.
	RenderItem func(ItemData[K]) core.View
	// HasChildren reports whether an item without children of its own
	// (no Children in Items, no Group) has children LoadChildren loads.
	HasChildren func(key K) bool
	// LoadChildren loads the children of an item HasChildren reports, on
	// a goroutine of its own, the first time the item is expanded; ctx is
	// canceled once the tree unmounts. Until it returns the item is busy
	// with the "loading" data state; the tree then renders the children
	// with RenderItem. An error leaves the item with the "failed" data
	// state: expanding it again, or Right on it, tries again.
	LoadChildren func(key K, ctx context.Context) ([]behavior.TreeItem[K], error)
	// Expanded makes the expanded items controlled; OnExpandedChange must
	// store accepted values.
	Expanded func() []K
	// DefaultExpanded is the initially expanded items when Expanded is nil.
	DefaultExpanded []K
	// OnExpandedChange runs before each expansion change; Details.Cancel
	// keeps the items as they are.
	OnExpandedChange func(expanded []K, details *primitive.Details)
	// OnMove, when set, lets users drag items and agents move them. It runs
	// for each move with Reason ReasonDrag, ReasonKeyboard or, for an agent,
	// ReasonImperative; Details.Cancel rejects the move. Moving an item to
	// its own place does not run it.
	OnMove func(move Move[K], details *primitive.Details)
	// Scroll is the scroll view holding the tree, which a drag scrolls near
	// its edges.
	Scroll *core.Ref
	// Format names a key for agents; fmt.Sprint when nil.
	Format func(K) string
}

type node[K comparable] struct {
	s        *state[K]
	key      K
	parent   *node[K]
	ref      *core.Ref
	group    *core.Ref
	label    func() string
	disabled func() bool
	// branch is set while a Group of the item's own is mounted.
	branch     *core.Signal[bool]
	disclosure *behavior.Disclosure
	act        *primitive.Action
	// data marks an item rendered from Items or loaded children, whose
	// loaded children its ItemData.Group holds.
	data bool
}

type state[K comparable] struct {
	cx       *core.Scope
	comp     *primitive.Component
	set      *pick.Set[K]
	expanded *primitive.State[[]K]
	roving   *behavior.RovingFocus
	ta       *behavior.Typeahead
	drag     *behavior.DragDrop[K]
	onMove   func(Move[K], *primitive.Details)
	disabled func() bool
	nodes    []*node[K]
	// ver changes as items mount and unmount.
	ver *core.Signal[int]
	// refocus is the item a keyboard move gives the focus back to.
	refocus *K

	mode          SelectionMode
	checkable     bool
	strategy      behavior.TreeCheckStrategy
	checked       *primitive.State[[]K]
	checks        checkCache[K]
	current       func() (K, bool)
	onAction      func(K, *primitive.Details, func(error))
	expandOnPress bool
	render        func(ItemData[K]) core.View
	hasChildren   func(K) bool
	loadChildren  func(K, context.Context) ([]behavior.TreeItem[K], error)
	loads         *core.Signal[map[K]load[K]]
	loadGen       int
	ctx           context.Context
}

// Render implements core.Node.
func (r Root[K]) Render(cx *core.Scope) core.Node {
	v := r.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "tree",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleTree,
		Disabled:  v.Disabled,
		ReadOnly:  r.ReadOnly,
		Closed:    true,
	})
	mode := r.Mode
	if r.Multiple && mode == SelectSingle {
		mode = SelectMultiple
	}
	s := &state[K]{
		cx:            cx,
		comp:          comp,
		disabled:      comp.Disabled,
		onMove:        r.OnMove,
		ver:           core.NewSignal(cx, 0),
		mode:          mode,
		checkable:     r.Checkable,
		strategy:      r.CheckStrategy,
		current:       r.Current,
		onAction:      r.OnAction,
		expandOnPress: r.ExpandOnPress,
		render:        r.RenderItem,
		hasChildren:   r.HasChildren,
		loadChildren:  r.LoadChildren,
		loads:         core.NewSignalFunc(cx, map[K]load[K]{}, func(a, b map[K]load[K]) bool { return false }),
		ctx:           cx.Context(),
		ta:            behavior.NewTypeahead(cx, behavior.TypeaheadOptions{}),
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     behavior.AxisVertical,
			HomeKeys: true,
			NoWrap:   true,
			Manual:   mode != SelectSingle,
		}),
		set: pick.New(cx, pick.Options[K]{
			Kind:     "tree",
			Value:    r.Value,
			Default:  r.DefaultValue,
			OnChange: r.OnValueChange,
			Multiple: mode == SelectMultiple,
			Disabled: comp.Disabled,
			ReadOnly: comp.ReadOnly,
			OnCommit: r.OnValueCommit,
			Format:   r.Format,
		}),
		expanded: primitive.NewStateFunc(cx, primitive.StateOptions[[]K]{
			Value:    r.Expanded,
			Default:  slices.Clone(r.DefaultExpanded),
			Disabled: comp.Disabled,
			OnChange: r.OnExpandedChange,
		}, slices.Equal[[]K]),
	}
	if r.Checkable {
		s.checked = primitive.NewStateFunc(cx, primitive.StateOptions[[]K]{
			Value:    r.Checked,
			Default:  slices.Clone(r.DefaultChecked),
			Disabled: comp.Disabled,
			ReadOnly: comp.ReadOnly,
			OnChange: r.OnCheckedChange,
		}, slices.Equal[[]K])
	}
	r.Controller.attach(s)
	if r.OnMove != nil {
		s.drag = behavior.NewDragDrop(cx, behavior.DragDropOptions[K]{
			Nest:     true,
			Scroll:   r.Scroll,
			Disabled: primitive.Any(comp.Disabled, comp.ReadOnly),
			Label:    s.labelOf,
			CanDrop:  s.canDrop,
			Targets:  s.targets,
			OnDrop: func(d behavior.Drop[K]) {
				_ = s.move(d.From, d.To, d.Reason)
			},
		})
	}
	rootKey.Provide(cx, s)
	s.register()
	s.keepFocusShown()

	v.Children = slices.Clip(v.Children)
	if len(r.Items) > 0 {
		v.Children = append(v.Children, s.dataItems(r.Items, 1))
	}
	v.Children = append(v.Children, s.roving.Keys())
	if s.set.Multiple() {
		v.Children = append(v.Children, s.rangeKeys())
	}
	if s.drag != nil {
		v.Children = append(v.Children, s.drag.Keys())
	}
	return comp.Root(primitive.Part{MultiSelectable: mode == SelectMultiple}.Bind(v))
}

func (s *state[K]) format(k K) string { return s.set.Format(k) }

func (s *state[K]) node(k K) *node[K] {
	for _, n := range s.nodes {
		if n.key == k {
			return n
		}
	}
	return nil
}

func (s *state[K]) labelOf(k K) string {
	if n := s.node(k); n != nil {
		return core.Untracked(s.cx, n.label)
	}
	return s.format(k)
}

// sorted returns the nodes in tree order.
func (s *state[K]) sorted() []*node[K] {
	out := slices.Clone(s.nodes)
	slices.SortStableFunc(out, func(a, b *node[K]) int {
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

// children returns parent's children (the top level for nil) in tree order.
func (s *state[K]) children(parent *node[K]) []*node[K] {
	return slices.DeleteFunc(s.sorted(), func(n *node[K]) bool { return n.parent != parent })
}

// shown returns the visible, enabled nodes in tree order.
func (s *state[K]) shown() []*node[K] {
	return slices.DeleteFunc(s.sorted(), func(n *node[K]) bool {
		return core.Untracked(s.cx, func() bool { return n.disabled() || !n.visible() })
	})
}

func (s *state[K]) shownKeys() []K {
	var keys []K
	for _, n := range s.shown() {
		keys = append(keys, n.key)
	}
	return keys
}

func (s *state[K]) focused() *node[K] {
	ref := core.Untracked(s.cx, s.roving.Focused)
	for _, n := range s.nodes {
		if n.ref == ref {
			return n
		}
	}
	return nil
}

// focus moves the focus to n, which a single selection follows.
func (s *state[K]) focus(n *node[K]) {
	if s.roving.Focus(n.ref) && s.mode == SelectSingle {
		_ = s.set.Select(n.key, behavior.ReasonListNavigation)
	}
}

// setExpanded requests the keys of ns expanded or collapsed for reason and
// reports whether each is in that state afterwards.
func (s *state[K]) setExpanded(ns []*node[K], open bool, reason behavior.Reason) bool {
	s.expanded.Update(func(cur []K) []K {
		next := slices.Clone(cur)
		for _, n := range ns {
			has := slices.Contains(next, n.key)
			switch {
			case open && !has:
				next = append(next, n.key)
			case !open && has:
				next = slices.DeleteFunc(next, func(k K) bool { return k == n.key })
			}
		}
		return next
	}, reason)
	for _, n := range ns {
		if core.Untracked(s.cx, n.open) != open {
			return false
		}
	}
	return true
}

// keepFocusShown moves the focus from an item a collapse hides to its
// nearest shown ancestor.
func (s *state[K]) keepFocusShown() {
	s.cx.Effect(func() {
		ref := s.roving.Focused()
		var n *node[K]
		for _, x := range s.nodes {
			if x.ref == ref {
				n = x
			}
		}
		if n == nil || n.visible() {
			return
		}
		s.cx.Untrack(func() {
			for p := n.parent; p != nil; p = p.parent {
				if p.visible() {
					s.roving.Focus(p.ref)
					return
				}
			}
		})
	})
}

// rangeKeys binds the multiple-selection range and select-all keys while an
// item has the focus.
func (s *state[K]) rangeKeys() core.Node {
	return core.Show{
		When: func() bool { return s.roving.Focused() != nil },
		Then: func(cx *core.Scope) core.Node {
			opts := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
			extend := func(key string, step behavior.RovingStep) {
				cx.OnKeyWith(key, opts, primitive.KeyHandler(cx, func() {
					if s.roving.Move(step) {
						if n := s.focused(); n != nil {
							_ = s.set.Range(s.shownKeys(), n.key, behavior.ReasonListNavigation)
						}
					}
				}))
			}
			extend("shift+up", behavior.StepPrevious)
			extend("shift+down", behavior.StepNext)
			extend("shift+home", behavior.StepFirst)
			extend("shift+end", behavior.StepLast)
			cx.OnKeyWith("mod+a", core.KeyOptions{When: core.KeyNotEditing}, primitive.KeyHandler(cx, func() {
				_ = s.set.Commit(s.shownKeys(), behavior.ReasonKeyboard)
			}))
			return nil
		},
	}
}

// press selects or toggles n as a press with mods does, expands or
// collapses it with ExpandOnPress and runs OnAction.
func (s *state[K]) press(n *node[K], mods core.Modifiers) {
	if core.Untracked(s.cx, n.disabled) {
		return
	}
	switch {
	case s.mode == SelectNone:
	case s.mode == SelectSingle:
		_ = s.set.Select(n.key, behavior.ReasonItemPress)
	case mods.Shift:
		_ = s.set.Range(s.shownKeys(), n.key, behavior.ReasonItemPress)
	default:
		_ = s.set.Toggle(n.key, behavior.ReasonItemPress)
	}
	if s.expandOnPress && core.Untracked(s.cx, n.expandable) {
		s.setExpanded([]*node[K]{n}, !core.Untracked(s.cx, n.open), behavior.ReasonItemPress)
	}
	if n.act != nil {
		n.act.Start(behavior.ReasonItemPress, nil)
	}
}

// keyDown handles the tree's own keys on the focused item n.
func (s *state[K]) keyDown(n *node[K], ev core.KeyEvent) bool {
	m := ev.Modifiers
	right, left := "right", "left"
	if core.Untracked(s.cx, s.cx.Env().RTL) {
		right, left = left, right
	}
	if m.Alt && !m.Control && !m.Platform && !m.Shift {
		switch ev.Key {
		case right:
			s.expandSubtree(n, true, behavior.ReasonKeyboard)
		case left:
			s.expandSubtree(n, false, behavior.ReasonKeyboard)
		default:
			return false
		}
		return true
	}
	if m.Control || m.Alt || m.Platform {
		return false
	}
	switch {
	case ev.Key == "*" || ev.Key == "8" && m.Shift:
		s.expandSiblings(n)
	case m.Shift:
		return s.typeahead(n, ev)
	case ev.Key == right:
		s.enter(n)
	case ev.Key == left:
		s.leave(n)
	default:
		return s.typeahead(n, ev)
	}
	return true
}

// enter expands a collapsed branch, retries loading the children of an
// expanded one that failed, or focuses an expanded one's first child.
func (s *state[K]) enter(n *node[K]) {
	if !core.Untracked(s.cx, n.expandable) {
		return
	}
	if s.retry(n) {
		return
	}
	if !core.Untracked(s.cx, n.open) {
		s.setExpanded([]*node[K]{n}, true, behavior.ReasonKeyboard)
		return
	}
	for _, c := range s.shown() {
		if c.parent == n {
			s.focus(c)
			return
		}
	}
}

// leave collapses an expanded branch, or focuses the parent.
func (s *state[K]) leave(n *node[K]) {
	if core.Untracked(s.cx, n.expandable) && core.Untracked(s.cx, n.open) {
		s.setExpanded([]*node[K]{n}, false, behavior.ReasonKeyboard)
		return
	}
	if p := n.parent; p != nil && !core.Untracked(s.cx, p.disabled) {
		s.focus(p)
	}
}

func (s *state[K]) expandSiblings(n *node[K]) {
	var ns []*node[K]
	for _, c := range s.children(n.parent) {
		if core.Untracked(s.cx, c.expandable) {
			ns = append(ns, c)
		}
	}
	if len(ns) > 0 {
		s.setExpanded(ns, true, behavior.ReasonKeyboard)
	}
}

// expandSubtree expands or collapses n and every branch under it, leaving
// out, when expanding, the branches whose children are still to load.
func (s *state[K]) expandSubtree(n *node[K], open bool, reason behavior.Reason) {
	var ns []*node[K]
	for _, x := range append([]*node[K]{n}, s.descendants(n)...) {
		if core.Untracked(s.cx, x.expandable) && (!open || x == n || !core.Untracked(s.cx, x.unloaded)) {
			ns = append(ns, x)
		}
	}
	if len(ns) > 0 {
		s.setExpanded(ns, open, reason)
	}
}

// descendants returns the nodes under n in tree order.
func (s *state[K]) descendants(n *node[K]) []*node[K] {
	return slices.DeleteFunc(s.sorted(), func(x *node[K]) bool { return !x.within(n) })
}

// typeahead focuses the next visible item whose label starts with what was
// typed.
func (s *state[K]) typeahead(n *node[K], ev core.KeyEvent) bool {
	ch, ok := behavior.IsTypeaheadKey(ev)
	if !ok {
		return false
	}
	shown := s.shown()
	cur := slices.Index(shown, n)
	i, ok := s.ta.Match(ch, len(shown),
		func(i int) string { return core.Untracked(s.cx, shown[i].label) },
		nil, cur)
	if ok {
		s.focus(shown[i])
	}
	return true
}

// canDrop keeps an item from being dropped on itself, inside its own
// descendants or inside a disabled item, which cannot expand to show it.
func (s *state[K]) canDrop(from K, to behavior.DropTarget[K]) bool {
	n, t := s.node(from), s.node(to.Key)
	if n == nil || t == nil || t == n || t.within(n) {
		return false
	}
	return to.Position != behavior.DropInside || !core.Untracked(s.cx, t.disabled)
}

// resolve returns where dropping n at to puts it.
func (s *state[K]) resolve(n *node[K], to behavior.DropTarget[K]) (Move[K], bool) {
	t := s.node(to.Key)
	if t == nil {
		return Move[K]{}, false
	}
	m := Move[K]{Key: n.key, Target: to}
	parent := t.parent
	if to.Position == behavior.DropInside {
		parent = t
	}
	if parent != nil {
		m.Parent, m.HasParent = parent.key, true
	}
	siblings := slices.DeleteFunc(s.children(parent), func(c *node[K]) bool { return c == n })
	switch to.Position {
	case behavior.DropInside:
		m.Index = len(siblings)
	case behavior.DropBefore, behavior.DropAfter:
		m.Index = slices.Index(siblings, t)
		if to.Position == behavior.DropAfter {
			m.Index++
		}
	default:
		return Move[K]{}, false
	}
	return m, true
}

// inPlace reports whether m leaves n where it is.
func (s *state[K]) inPlace(n *node[K], m Move[K]) bool {
	samePar := n.parent == nil && !m.HasParent || n.parent != nil && m.HasParent && n.parent.key == m.Parent
	return samePar && slices.Index(s.children(n.parent), n) == m.Index
}

// targets lists the places the keyboard moves from through, in the order
// they show: before each visible item, inside each collapsed enabled one or leaf,
// and after the last child of each level, leaving out from's descendants
// and the places equal to its own.
func (s *state[K]) targets(from K) ([]behavior.DropTarget[K], int) {
	n := s.node(from)
	origin := behavior.DropTarget[K]{Key: from, Position: behavior.DropBefore}
	if n == nil {
		return []behavior.DropTarget[K]{origin}, 0
	}
	var out []behavior.DropTarget[K]
	start := 0
	add := func(key K, pos behavior.DropPosition) {
		t := behavior.DropTarget[K]{Key: key, Position: pos}
		if m, ok := s.resolve(n, t); ok && !s.inPlace(n, m) && s.canDrop(from, t) {
			out = append(out, t)
		}
	}
	var walk func(parent *node[K])
	walk = func(parent *node[K]) {
		kids := s.children(parent)
		last := -1
		for i, c := range kids {
			if c != n {
				last = i
			}
		}
		for i, c := range kids {
			if c == n {
				start = len(out)
				out = append(out, origin)
				continue
			}
			add(c.key, behavior.DropBefore)
			open := core.Untracked(s.cx, c.open) && slices.ContainsFunc(s.children(c), func(k *node[K]) bool { return k != n })
			if open {
				// The end of an expanded branch is after its last child.
				walk(c)
			} else {
				add(c.key, behavior.DropInside)
			}
			if i == last {
				add(c.key, behavior.DropAfter)
			}
		}
	}
	walk(nil)
	return out, start
}

// move commits dropping from at to for reason.
func (s *state[K]) move(from K, to behavior.DropTarget[K], reason behavior.Reason) error {
	n := s.node(from)
	if n == nil {
		return fmt.Errorf("unknown tree item %q", s.format(from))
	}
	if !s.canDrop(from, to) {
		return fmt.Errorf("cannot move tree item %q %s %q", s.labelOf(from), to.Position, s.labelOf(to.Key))
	}
	m, ok := s.resolve(n, to)
	if !ok {
		return fmt.Errorf("unknown drop position %q", to.Position)
	}
	if s.inPlace(n, m) {
		return nil
	}
	var d *primitive.Details
	if !primitive.Dispatch(s.cx, reason, func(dd *primitive.Details) { d = dd; s.onMove(m, d) }) {
		return primitive.ErrCanceled
	}
	s.comp.Emit("move", s.format(from), to.Position.String()+" "+s.format(to.Key), d)
	if m.HasParent {
		// Show the item where it went.
		if p := s.node(m.Parent); p != nil {
			s.setExpanded(append(p.ancestors(), p), true, reason)
		}
	}
	if reason == behavior.ReasonKeyboard {
		// The moved item may mount again elsewhere: give it the focus back
		// once it shows.
		s.refocus = &from
	}
	return nil
}

// laidOut gives n the focus back as it is laid out after a keyboard move
// mounted it again.
func (s *state[K]) laidOut(n *node[K]) {
	if s.refocus != nil && *s.refocus == n.key {
		s.refocus = nil
		if s.focused() != n {
			s.roving.Focus(n.ref)
		}
	}
}

// find returns the node whose name or label matches want.
func (s *state[K]) find(want string) (*node[K], error) {
	sorted := s.sorted()
	items := make([]agent.Item, len(sorted))
	for i, n := range sorted {
		items[i] = agent.Item{Value: s.format(n.key), Label: core.Untracked(s.cx, n.label)}
	}
	if i := primitive.FindItem(items, want); i >= 0 {
		return sorted[i], nil
	}
	return nil, fmt.Errorf("unknown tree item %q", want)
}

func (s *state[K]) agentEntries() ([]agent.Item, []K) {
	sorted := s.sorted()
	items := make([]agent.Item, len(sorted))
	keys := make([]K, len(sorted))
	for i, n := range sorted {
		items[i] = agent.Item{
			Value:    s.format(n.key),
			Label:    core.Untracked(s.cx, n.label),
			Disabled: core.Untracked(s.cx, n.disabled),
		}
		keys[i] = n.key
	}
	return items, keys
}

func (s *state[K]) expandedNames(keys []K) any {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = s.format(k)
	}
	return out
}

// register wires the agent state, actions and reveal handler.
func (s *state[K]) register() {
	c := s.comp
	if s.mode == SelectNone {
		c.SetItems(func() []agent.Item { items, _ := s.agentEntries(); return items })
		c.SetState(s.agentState)
	} else {
		s.set.Register(c, pick.Agent[K]{Entries: s.agentEntries, State: s.agentState})
	}
	primitive.ExposeAs(c, "expanded", s.expanded, s.expandedNames)
	if s.checked != nil {
		s.registerChecks()
	}
	expand := func(name string, open bool) agent.ActionFunc {
		return func(args []any) (any, error) {
			want, err := primitive.ArgString(args, name)
			if err != nil {
				return nil, err
			}
			n, err := s.find(want)
			if err != nil {
				return nil, err
			}
			ns := []*node[K]{n}
			if open {
				if s.retry(n) {
					return s.expandedNames(s.expanded.Peek()), nil
				}
				// Expanding an item shows it too.
				ns = append(n.ancestors(), n)
			}
			if !s.setExpanded(ns, open, behavior.ReasonImperative) {
				if core.Untracked(s.cx, s.expanded.Disabled) {
					return nil, fmt.Errorf("tree %q is disabled", c.Label())
				}
				return nil, primitive.ErrCanceled
			}
			return s.expandedNames(s.expanded.Peek()), nil
		}
	}
	c.Action("expand", expand("expand", true))
	c.Action("collapse", expand("collapse", false))
	all := func(open bool) agent.ActionFunc {
		return func([]any) (any, error) {
			if err := s.expandAll(open, behavior.ReasonImperative); err != nil {
				return nil, err
			}
			return s.expandedNames(s.expanded.Peek()), nil
		}
	}
	c.Action("expandAll", all(true))
	c.Action("collapseAll", all(false))
	if s.onAction != nil {
		c.Action("activate", func(args []any) (any, error) {
			want, err := primitive.ArgString(args, "activate")
			if err != nil {
				return nil, err
			}
			n, err := s.find(want)
			if err != nil {
				return nil, err
			}
			if core.Untracked(s.cx, n.disabled) {
				return nil, fmt.Errorf("tree item %q is disabled", core.Untracked(s.cx, n.label))
			}
			return n.act.Agent(behavior.ReasonImperative, nil)
		})
	}
	if s.onMove != nil {
		c.Action("move", func(args []any) (any, error) {
			names, err := primitive.ArgStrings(args, "move")
			if err != nil || len(names) != 3 {
				return nil, fmt.Errorf("move takes the item, the target item and before, after or inside")
			}
			n, err := s.find(names[0])
			if err != nil {
				return nil, err
			}
			t, err := s.find(names[1])
			if err != nil {
				return nil, err
			}
			var pos behavior.DropPosition
			switch strings.ToLower(strings.TrimSpace(names[2])) {
			case "before":
				pos = behavior.DropBefore
			case "after":
				pos = behavior.DropAfter
			case "inside":
				pos = behavior.DropInside
			default:
				return nil, fmt.Errorf("move position must be before, after or inside, not %q", names[2])
			}
			if core.Untracked(s.cx, s.comp.ReadOnly) {
				return nil, fmt.Errorf("tree %q is read-only", c.Label())
			}
			if err := s.move(n.key, behavior.DropTarget[K]{Key: t.key, Position: pos}, behavior.ReasonImperative); err != nil {
				return nil, err
			}
			return "moved", nil
		})
	}
	c.OnReveal(func(target string) bool {
		var ns []*node[K]
		for _, n := range s.sorted() {
			if c.Contains(s.format(n.key), target) {
				ns = append(ns, n)
			}
		}
		return len(ns) > 0 && s.setExpanded(ns, true, behavior.ReasonImperative)
	})
}

// agentState adds the current item, the items whose action is pending or
// failed and the items loading or failing to load their children.
func (s *state[K]) agentState() map[string]any {
	st := map[string]any{}
	if k, ok := s.currentKey(); ok {
		st["current"] = s.format(k)
	}
	var pending, failed []string
	for _, n := range s.sorted() {
		if n.act == nil {
			continue
		}
		if core.Untracked(s.cx, n.act.Pending) {
			pending = append(pending, s.format(n.key))
		}
		if core.Untracked(s.cx, n.act.Error) != nil {
			failed = append(failed, s.format(n.key))
		}
	}
	if pending != nil {
		st["pending"] = pending
	}
	if failed != nil {
		st["actionFailed"] = failed
	}
	loading, loadFailed := s.loadNames()
	if loading != nil {
		st["loading"] = loading
	}
	if loadFailed != nil {
		st["loadFailed"] = loadFailed
	}
	return st
}

func (s *state[K]) currentKey() (k K, ok bool) {
	if s.current != nil {
		s.cx.Untrack(func() { k, ok = s.current() })
	}
	return k, ok
}

// isCurrent reports, tracked, whether k is the Current item.
func (s *state[K]) isCurrent(k K) bool {
	if s.current == nil {
		return false
	}
	c, ok := s.current()
	return ok && c == k
}

// expandAll expands every branch whose children are not still to load, or
// collapses every branch.
func (s *state[K]) expandAll(open bool, reason behavior.Reason) error {
	var ns []*node[K]
	for _, n := range s.sorted() {
		if core.Untracked(s.cx, n.expandable) && (!open || !core.Untracked(s.cx, n.unloaded)) {
			ns = append(ns, n)
		}
	}
	if len(ns) == 0 || s.setExpanded(ns, open, reason) {
		return nil
	}
	if core.Untracked(s.cx, s.expanded.Disabled) {
		return fmt.Errorf("tree %q is disabled", s.comp.Label())
	}
	return primitive.ErrCanceled
}

// reveal expands k's ancestors and scrolls it into view.
func (s *state[K]) reveal(k K, reason behavior.Reason) error {
	n := s.node(k)
	if n == nil {
		return fmt.Errorf("unknown tree item %q", s.format(k))
	}
	if as := n.ancestors(); len(as) > 0 && !s.setExpanded(as, true, reason) {
		if core.Untracked(s.cx, s.expanded.Disabled) {
			return fmt.Errorf("tree %q is disabled", s.comp.Label())
		}
		return primitive.ErrCanceled
	}
	n.ref.Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest, Horizontal: core.ScrollAlignNearest})
	return nil
}

func (n *node[K]) open() bool { return slices.Contains(n.s.expanded.Get(), n.key) }

// expandable reports, tracked, whether n has children to show: a Group of
// its own, or children loaded or still to load.
func (n *node[K]) expandable() bool {
	if n.branch.Get() {
		return true
	}
	if !n.loadable() {
		return false
	}
	l, ok := n.s.loads.Get()[n.key]
	return !ok || l.state != loadDone || len(l.items) > 0
}

// visible reports whether every ancestor of n is expanded.
func (n *node[K]) visible() bool {
	for p := n.parent; p != nil; p = p.parent {
		if !p.open() {
			return false
		}
	}
	return true
}

func (n *node[K]) level() int {
	l := 1
	for p := n.parent; p != nil; p = p.parent {
		l++
	}
	return l
}

// within reports whether n is a descendant of a.
func (n *node[K]) within(a *node[K]) bool {
	for p := n.parent; p != nil; p = p.parent {
		if p == a {
			return true
		}
	}
	return false
}

// ancestors returns n's ancestors from the top level down.
func (n *node[K]) ancestors() []*node[K] {
	var out []*node[K]
	for p := n.parent; p != nil; p = p.parent {
		out = append(out, p)
	}
	slices.Reverse(out)
	return out
}

// area is n's own row: its box above its expanded Group.
func (n *node[K]) area() (core.Bounds, bool) {
	if !core.Untracked(n.s.cx, n.visible) {
		return core.Bounds{}, false
	}
	b, ok := n.ref.Bounds()
	if !ok {
		return b, false
	}
	if core.Untracked(n.s.cx, n.open) {
		if g, ok := n.group.Bounds(); ok && g.Origin.Y > b.Origin.Y && g.Size.Height > 0 {
			b.Size.Height = min(b.Size.Height, g.Origin.Y-b.Origin.Y)
		}
	}
	return b, true
}

// Item is one node of the Root it is inside, a child of the Item whose Group
// holds it. Its View defaults to RoleTreeItem and reports the item's level,
// selection, checked state and expansion; View.Label names it for
// typeahead, screen readers and agents (the key's name when empty) and
// View.Disabled keeps it from being focused, selected and checked. It shows
// the "current" data state while it is the Root's Current, "loading" and
// "failed" as its children load, and "pending" and "error" as its OnAction
// runs.
type Item[K comparable] struct {
	View core.View
	// Value is the item's key; it must be unique in the tree.
	Value K

	// data marks an item rendered from Root.Items or loaded children.
	data bool
}

// Render implements core.Node.
func (i Item[K]) Render(cx *core.Scope) core.Node {
	s, ok := rootKey.Use(cx).(*state[K])
	if !ok {
		panic("tree: Item must be inside a tree.Root of the same key type")
	}
	parent, _ := itemKey.Use(cx).(*node[K])
	n := &node[K]{
		s:      s,
		key:    i.Value,
		parent: parent,
		ref:    primitive.RefOr(i.View.Ref),
		group:  new(core.Ref),
		label:  primitive.LabelOf(i.View, s.format(i.Value)),
		branch: core.NewSignal(cx, false),
		data:   i.data,
	}
	if s.onAction != nil {
		n.act = primitive.NewAction(cx, primitive.ActionOptions{Run: func(d *primitive.Details, done func(error)) {
			s.onAction(i.Value, d, done)
		}})
	}
	part := primitive.Part{
		Ref:       n.ref,
		Role:      core.RoleTreeItem,
		LabelFunc: n.label,
		Disabled:  s.disabled,
		ReadOnly:  s.comp.ReadOnly,
		Expanded:  func() bool { return n.expandable() && n.open() },
		OnPress:   func(ev core.PressEvent) { s.press(n, ev.Modifiers) },
		OnKeyDown: func(ev core.KeyEvent) bool { return s.keyDown(n, ev) },
		OnFocus: func() {
			s.refocus = nil
			s.set.Sel.SetCursor(i.Value)
		},
		PartStates: func() core.PartStates {
			var st core.PartStates
			if s.isCurrent(i.Value) {
				st.Data = append(st.Data, "current")
			}
			switch n.loadState() {
			case loadLoading:
				st.Data = append(st.Data, "loading")
			case loadFailed:
				st.Data = append(st.Data, "failed")
			}
			if s.checked != nil {
				st.Data = append(st.Data, n.check().String())
			}
			return st
		},
	}
	selected := func() bool { return s.set.Has(i.Value) }
	if s.mode != SelectNone {
		part.Selected = selected
		part.SelectionItem = func() bool { return true }
	}
	if s.checked != nil {
		part.Checked = func() bool { return n.check() == behavior.TreeChecked }
	}
	v := part.Bind(i.View)
	if s.checked != nil {
		v.Indeterminate = func() bool { return n.check() == behavior.TreeIndeterminate }
	}
	v.Busy = primitive.Any(func() bool { return n.loadState() == loadLoading }, v.Busy)
	v = n.act.Bind(v)
	// A pointer press focuses the item, pending or not, so the keys go on
	// from it.
	press := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if !n.ref.HoldsFocus() && !core.Untracked(s.cx, n.disabled) {
			s.roving.Focus(n.ref)
		}
		press(ev)
	}
	layout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		s.laidOut(n)
		if layout != nil {
			layout(b)
		}
	}
	v.Expandable = n.expandable
	if v.AccessibilityLevel == nil {
		v.AccessibilityLevel = n.level
	}
	n.disabled = v.Disabled
	if n.disabled == nil {
		n.disabled = func() bool { return false }
	}
	n.disclosure = behavior.NewDisclosure(cx, behavior.DisclosureOptions{
		Open:         n.open,
		Disabled:     s.disabled,
		OnOpenChange: func(open bool, reason behavior.Reason) { s.setExpanded([]*node[K]{n}, open, reason) },
		PanelRef:     n.group,
	})

	s.nodes = append(s.nodes, n)
	s.ver.Update(func(v int) int { return v + 1 })
	cx.Cleanup(func() {
		s.nodes = slices.DeleteFunc(s.nodes, func(x *node[K]) bool { return x == n })
		cx.Untrack(func() { s.ver.Update(func(v int) int { return v + 1 }) })
	})
	itemKey.Provide(cx, n)
	s.watchLoad(cx, n)

	var activate func()
	if s.mode == SelectSingle {
		activate = func() { _ = s.set.Select(i.Value, behavior.ReasonListNavigation) }
	}
	v = s.roving.Bind(cx, v, behavior.RovingItem{
		Current: func() bool {
			if s.mode != SelectNone && selected() {
				return true
			}
			return s.isCurrent(i.Value) && (s.mode == SelectNone || len(s.set.State.Get()) == 0)
		},
		Disabled: func() bool { return n.disabled() || !n.visible() },
		Activate: activate,
	})
	if s.drag != nil {
		v = s.drag.Bind(cx, v, behavior.DragItem[K]{Key: i.Value, Disabled: n.disabled, Area: n.area})
	}
	if s.checked != nil {
		// Space checks the item, ahead of picking it up to drag.
		keys := v.OnKeyDown
		v.OnKeyDown = func(ev core.KeyEvent) bool {
			if ev.Key == "space" && ev.Modifiers == (core.Modifiers{}) && !s.dragging() {
				if !ev.Repeat {
					s.toggleCheck(n, behavior.ReasonKeyboard)
				}
				return true
			}
			return keys != nil && keys(ev)
		}
	}
	if !i.data && s.hasChildren != nil {
		v.Children = append(slices.Clip(v.Children), s.loadedGroup(n))
	}
	return primitive.TrackInput(cx, v)
}

func (s *state[K]) dragging() bool {
	if s.drag == nil {
		return false
	}
	var ok bool
	s.cx.Untrack(func() { _, ok = s.drag.Dragging() })
	return ok
}

// Group holds the children of the Item it is inside, which makes that item
// a branch. Its View defaults to RoleGroup and is hidden while the item is
// collapsed; it stays mounted unless Lazy is set.
type Group struct {
	View core.View
	// Lazy mounts the children only while the item is expanded. Agents cannot
	// reveal or select items inside unmounted children.
	Lazy bool
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	b, ok := itemKey.Use(cx).(interface {
		bindGroup(*core.Scope, Group, bool) core.Node
	})
	if !ok {
		panic("tree.Group must be inside a tree.Item")
	}
	return b.bindGroup(cx, g, true)
}

// bindGroup binds the item's Group; own marks one the app or Items gave,
// which makes the item a branch, rather than the one holding loaded
// children.
func (n *node[K]) bindGroup(cx *core.Scope, g Group, own bool) core.Node {
	if own {
		n.branch.Set(true)
		cx.Cleanup(func() { cx.Untrack(func() { n.branch.Set(false) }) })
	}
	render := func(cx *core.Scope) core.Node {
		n.s.comp.Region(cx, n.s.format(n.key), n.open)
		v := g.View
		if v.Role == core.RoleNone {
			v.Role = core.RoleGroup
		}
		if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
			v.LabelledBy = []*core.Ref{n.ref}
		}
		return n.disclosure.BindPanel(v)
	}
	if g.Lazy {
		return core.Show{When: n.open, Then: render}
	}
	return render(cx)
}

// Toggle expands and collapses the Item it is inside when pressed, as an
// item's chevron does. It reports the expanded state but takes no keyboard
// focus and is hidden from screen readers, which expand the item with its
// own keys. Pressing it on an item without children does nothing.
type Toggle struct {
	View core.View
}

// Render implements core.Node.
func (t Toggle) Render(cx *core.Scope) core.Node {
	b, ok := itemKey.Use(cx).(interface {
		bindToggle(*core.Scope, core.View) core.View
	})
	if !ok {
		panic("tree.Toggle must be inside a tree.Item")
	}
	return b.bindToggle(cx, t.View)
}

func (n *node[K]) bindToggle(cx *core.Scope, v core.View) core.View {
	own := v.OnPress
	v.OnPress = nil
	v = n.disclosure.BindTrigger(v)
	toggle := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if core.Untracked(n.s.cx, n.expandable) {
			toggle(ev)
		}
		if own != nil {
			own(ev)
		}
	}
	v.NoFocus = true
	v.AccessibilityElementsHidden = primitive.Any(func() bool { return true }, v.AccessibilityElementsHidden)
	return primitive.TrackInput(cx, v)
}
