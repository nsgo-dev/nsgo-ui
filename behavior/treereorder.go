package behavior

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// defaultIndent is how far a TreeReorder's levels are indented.
const defaultIndent core.Points = 20

// TreeReorderRow is a visible row of a tree flattened in display order: an item
// and its Depth, 0 at the top level. A row's parent is the nearest row
// above it one level shallower.
type TreeReorderRow[K comparable] struct {
	Key   K
	Depth int
}

// TreeReorderChange is a committed tree move: Key, with the rows under it,
// went under Parent (the top level when HasParent is false) at Index
// among Parent's other children, at Depth, leaving Rows, for Reason
// (ReasonDrag, ReasonMoveKey or ReasonImperative).
type TreeReorderChange[K comparable] struct {
	Key       K
	Parent    K
	HasParent bool
	Index     int
	Depth     int
	Rows      []TreeReorderRow[K]
	Reason    Reason
}

// TreeReorderStep describes a step of a tree move for the text screen
// readers hear.
type TreeReorderStep[K comparable] struct {
	Kind  DragMessageKind
	Key   K
	Label string
	// Depth is the item's level, 0 at the top; Parent and ParentLabel are
	// the item above it, when HasParent.
	Depth       int
	Parent      K
	ParentLabel string
	HasParent   bool
	// Position is the 1-based place among the Count children of its
	// parent.
	Position, Count int
	// Origin is true when the item is where it started.
	Origin bool
}

// TreeReorderMessage is the English text a TreeReorder announces for m
// unless TreeReorderOptions.Message is set.
func TreeReorderMessage[K comparable](m TreeReorderStep[K]) string {
	where := fmt.Sprintf("position %d of %d", m.Position, m.Count)
	if m.HasParent {
		where += " in " + m.ParentLabel
	} else {
		where += " at the top level"
	}
	switch m.Kind {
	case DragPickedUp:
		return fmt.Sprintf("Picked up %s, %s. Use Up and Down to move, Left and Right to change the level, Space to drop, Escape to cancel.", m.Label, where)
	case DragMoved:
		return fmt.Sprintf("%s, %s, level %d.", m.Label, where, m.Depth+1)
	case DragDropped:
		if m.Origin {
			return fmt.Sprintf("Dropped %s back at its original place.", m.Label)
		}
		return fmt.Sprintf("Dropped %s at %s, level %d.", m.Label, where, m.Depth+1)
	case DragCanceled:
		return fmt.Sprintf("Moved %s back to its original place.", m.Label)
	}
	return ""
}

// TreeReorderOptions configures a TreeReorder.
type TreeReorderOptions[K comparable] struct {
	// Value makes the rows controlled: the visible rows in order, which
	// OnChange must store. After a drop the dropped rows show until Value
	// takes them, at most Settle (one second when zero).
	Value func() []TreeReorderRow[K]
	// Default is the initial rows when Value is nil.
	Default []TreeReorderRow[K]
	// OnChange runs for each committed move.
	OnChange func(TreeReorderChange[K])
	Settle   time.Duration
	// Indent is how far a level is indented: dragging a row sideways by
	// Indent changes its depth by one. 20 points when zero.
	Indent core.Points
	// MaxDepth is how many levels the rows may take: 2 lets a top-level
	// row hold children but not grandchildren. Unlimited when zero.
	MaxDepth int
	// CanDrop reports whether a move is allowed; every move that keeps a
	// valid tree is when nil.
	CanDrop func(TreeReorderChange[K]) bool
	// Disabled blocks every move while it returns true.
	Disabled func() bool
	// Label names an item for announcements; fmt.Sprint when nil.
	Label func(K) string
	// Message is the text screen readers hear for each step;
	// TreeReorderMessage when nil, nothing when it returns "".
	Message func(TreeReorderStep[K]) string
	// Threshold, Scroll and Edge are Reorder's.
	Threshold core.Points
	Scroll    *core.Ref
	Edge      core.Points
	// OnDragStart and OnCancel are Reorder's, for the item picked up.
	OnDragStart func(key K, reason Reason)
	OnCancel    func(key K, reason Reason)
}

type treeSession[K comparable] struct {
	key     K
	group   []TreeReorderRow[K]
	origin  []TreeReorderRow[K]
	pointer bool
}

// TreeReorder moves the rows of a tree, flattened to its visible rows
// with their depths, to new places and levels, by pointer, touch and
// keyboard. A row moves with the rows under it. Render the rows from
// Rows, keyed by their keys and indented by Depth, and bind each with
// Bind.
//
// A pointer drags a row up and down to a new place, and sideways by
// Indent to change its level; on a focused row Space picks it up, Up and
// Down move it, Left and Right change its level (mirrored in RTL), Home
// and End move it to the first and last place, Space or Enter drops it
// and Escape or Tab puts it back. A row can only go where the tree stays
// valid: no deeper than one level under the row above it, no shallower
// than the row below it, and within MaxDepth and CanDrop.
type TreeReorder[K comparable] struct {
	cx      *core.Scope
	opts    TreeReorderOptions[K]
	items   sortItems[K]
	own     *core.Signal[[]TreeReorderRow[K]]
	settle  *SettleDraft[[]TreeReorderRow[K]]
	session *core.Signal[*treeSession[K]]
	draft   *core.Signal[[]TreeReorderRow[K]]
	drag    *Drag
	scroll  *AutoScroll
	last    DragEvent
}

// NewTreeReorder creates a TreeReorder owned by cx.
func NewTreeReorder[K comparable](cx *core.Scope, opts TreeReorderOptions[K]) *TreeReorder[K] {
	if opts.Label == nil {
		opts.Label = func(k K) string { return fmt.Sprint(k) }
	}
	if opts.Message == nil {
		opts.Message = TreeReorderMessage[K]
	}
	if opts.Indent <= 0 {
		opts.Indent = defaultIndent
	}
	t := &TreeReorder[K]{
		cx:      cx,
		opts:    opts,
		items:   sortItems[K]{cx: cx},
		session: core.NewSignal[*treeSession[K]](cx, nil),
		draft:   core.NewSignalFunc[[]TreeReorderRow[K]](cx, nil, slices.Equal[[]TreeReorderRow[K]]),
	}
	value := opts.Value
	if value == nil {
		t.own = core.NewSignalFunc(cx, slices.Clone(opts.Default), slices.Equal[[]TreeReorderRow[K]])
		value = t.own.Get
	}
	t.settle = NewSettleDraft(cx, SettleDraftOptions[[]TreeReorderRow[K]]{Value: value, Equal: slices.Equal[[]TreeReorderRow[K]], Timeout: opts.Settle})
	t.scroll = NewAutoScroll(cx, AutoScrollOptions{Scroll: opts.Scroll, Axis: AxisVertical, Edge: opts.Edge, OnScroll: func() { t.aim(t.last) }})
	t.drag = NewDrag(cx, DragOptions{
		Threshold: opts.Threshold,
		CanStart: func(tag any) bool {
			k, ok := tag.(K)
			return ok && t.session.GetUntracked() == nil && !t.blocked(k)
		},
		OnStart: func(ev DragEvent) {
			if t.begin(ev.Tag.(K), ReasonDrag, true) {
				t.aim(ev)
				t.scroll.Follow(ev.At)
			}
		},
		OnMove: func(ev DragEvent) {
			t.aim(ev)
			t.scroll.Follow(ev.At)
		},
		OnEnd: func(ev DragEvent) {
			t.aim(ev)
			t.drop(ReasonDrag)
		},
		OnCancel: func(ev DragEvent) { t.cancel(ev.Reason) },
	})
	return t
}

// Rows returns the rows to render: the draft while a drag moves them or a
// dropped move settles, else the value. Tracked.
func (t *TreeReorder[K]) Rows() []TreeReorderRow[K] {
	if t.session.Get() != nil {
		return slices.Clone(t.draft.Get())
	}
	return slices.Clone(t.settle.Get())
}

// Depth returns key's depth in Rows, -1 when it is not shown. Tracked.
func (t *TreeReorder[K]) Depth(key K) int {
	for _, r := range t.Rows() {
		if r.Key == key {
			return r.Depth
		}
	}
	return -1
}

// Dragging returns the item being moved and whether a drag is active.
// Tracked.
func (t *TreeReorder[K]) Dragging() (K, bool) {
	if s := t.session.Get(); s != nil {
		return s.key, true
	}
	var zero K
	return zero, false
}

// IsDragging reports whether key moves with the dragged item. Tracked.
func (t *TreeReorder[K]) IsDragging(key K) bool {
	s := t.session.Get()
	return s != nil && slices.ContainsFunc(s.group, func(r TreeReorderRow[K]) bool { return r.Key == key })
}

// Drag returns the Drag following the pointer, for a DragPreview.
func (t *TreeReorder[K]) Drag() *Drag { return t.drag }

// Keys returns a node that binds Escape to cancel a pointer drag. Render
// it once near the rows.
func (t *TreeReorder[K]) Keys() core.Node { return t.drag.Keys() }

// Cancel puts an active drag back, for reason (ReasonImperative when
// zero). It reports whether a drag was active.
func (t *TreeReorder[K]) Cancel(reason Reason) bool {
	if reason == 0 {
		reason = ReasonImperative
	}
	s := t.session.GetUntracked()
	if s == nil {
		return false
	}
	if s.pointer && t.drag.Dragging() {
		return t.drag.Cancel(reason)
	}
	t.cancel(reason)
	return true
}

// Move moves key, with the rows under it, under parent (the top level
// when hasParent is false) at index among parent's other children, for
// ReasonImperative. It reports an error when the move is not allowed, and
// does nothing during a drag.
func (t *TreeReorder[K]) Move(key K, parent K, hasParent bool, index int) error {
	if t.session.GetUntracked() != nil {
		return fmt.Errorf("cannot move %s during a drag", t.opts.Label(key))
	}
	rows := core.Untracked(t.cx, t.settle.Get)
	at := slices.IndexFunc(rows, func(r TreeReorderRow[K]) bool { return r.Key == key })
	if at < 0 {
		return fmt.Errorf("no row %s", t.opts.Label(key))
	}
	group := subtree(rows, at)
	rest := slices.Delete(slices.Clone(rows), at, at+len(group))
	// Find the slot: after the index-th child of parent, or the parent's
	// first child place.
	start, depth := 0, 0
	end := len(rest)
	if hasParent {
		pi := slices.IndexFunc(rest, func(r TreeReorderRow[K]) bool { return r.Key == parent })
		if pi < 0 {
			return fmt.Errorf("cannot move %s into %s", t.opts.Label(key), t.opts.Label(parent))
		}
		start, depth = pi+1, rest[pi].Depth+1
		end = pi + len(subtree(rest, pi))
	}
	slot, n := start, 0
	for i := start; i < end && n < index; i++ {
		if rest[i].Depth == depth {
			n++
			slot = i + len(subtree(rest, i))
		}
	}
	if n < index {
		slot = end
	}
	next := compose(rest, group, slot, depth)
	ch, ok := t.change(next, key, ReasonImperative)
	if !ok || !t.valid(rest, group, slot, depth) {
		return fmt.Errorf("cannot move %s there", t.opts.Label(key))
	}
	if slices.Equal(next, rows) {
		return nil
	}
	if t.own != nil {
		t.own.Set(next)
	} else {
		t.settle.Set(next)
	}
	if t.opts.OnChange != nil {
		t.opts.OnChange(ch)
	}
	return nil
}

// Bind enrolls v as the row key for cx's lifetime, as Reorder.Bind does.
func (t *TreeReorder[K]) Bind(cx *core.Scope, v core.View, key K, item ReorderItem) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	disabled := item.Disabled
	if disabled == nil {
		disabled = v.Disabled
	}
	t.items.add(cx, &sortEntry[K]{key: key, ref: v.Ref, disabled: disabled}, t.gone)
	if !item.Handle {
		v = t.drag.Bind(v, key)
	}
	own := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if t.key(key, ev) {
			return true
		}
		return own != nil && own(ev)
	}
	onBlur := v.OnBlur
	v.OnBlur = func() {
		t.blurred(key)
		if onBlur != nil {
			onBlur()
		}
	}
	return sortStates(v, func() bool { return t.IsDragging(key) })
}

// BindHandle makes v a drag handle of the row key. Use it with
// ReorderItem.Handle.
func (t *TreeReorder[K]) BindHandle(v core.View, key K) core.View { return t.drag.Bind(v, key) }

func (t *TreeReorder[K]) blocked(key K) bool {
	return t.opts.Disabled != nil && core.Untracked(t.cx, t.opts.Disabled) || t.items.fixed(key)
}

func (t *TreeReorder[K]) gone(key K) {
	t.cx.Post(func() {
		if s := t.session.GetUntracked(); s != nil && s.key == key && t.items.entry(key) == nil {
			t.end()
		}
	})
}

func (t *TreeReorder[K]) blurred(key K) {
	s := t.session.GetUntracked()
	if s == nil || s.pointer || s.key != key {
		return
	}
	t.cx.Post(func() {
		if t.session.GetUntracked() == s && !t.items.focused([]K{key}) && core.FocusedRef(t.cx) != nil {
			t.cancel(ReasonFocusOut)
		}
	})
}

// subtree returns the rows of the item at i and those under it.
func subtree[K comparable](rows []TreeReorderRow[K], i int) []TreeReorderRow[K] {
	end := i + 1
	for end < len(rows) && rows[end].Depth > rows[i].Depth {
		end++
	}
	return rows[i:end]
}

// compose puts group into rest at slot, its first row at depth.
func compose[K comparable](rest, group []TreeReorderRow[K], slot, depth int) []TreeReorderRow[K] {
	shift := depth - group[0].Depth
	moved := make([]TreeReorderRow[K], len(group))
	for i, r := range group {
		moved[i] = TreeReorderRow[K]{Key: r.Key, Depth: r.Depth + shift}
	}
	return slices.Insert(slices.Clone(rest), slot, moved...)
}

// depths returns the depths group may take at slot of rest.
func (t *TreeReorder[K]) depths(rest, group []TreeReorderRow[K], slot int) (lo, hi int) {
	if slot > 0 {
		hi = rest[slot-1].Depth + 1
	}
	if slot < len(rest) {
		lo = rest[slot].Depth
	}
	if t.opts.MaxDepth > 0 {
		h := 0
		for _, r := range group {
			h = max(h, r.Depth-group[0].Depth)
		}
		hi = min(hi, t.opts.MaxDepth-1-h)
	}
	return lo, hi
}

func (t *TreeReorder[K]) valid(rest, group []TreeReorderRow[K], slot, depth int) bool {
	lo, hi := t.depths(rest, group, slot)
	if depth < lo || depth > hi {
		return false
	}
	if t.opts.CanDrop == nil {
		return true
	}
	ch, ok := t.change(compose(rest, group, slot, depth), group[0].Key, 0)
	return ok && t.opts.CanDrop(ch)
}

// change describes rows with key in its new place.
func (t *TreeReorder[K]) change(rows []TreeReorderRow[K], key K, reason Reason) (TreeReorderChange[K], bool) {
	at := slices.IndexFunc(rows, func(r TreeReorderRow[K]) bool { return r.Key == key })
	if at < 0 {
		return TreeReorderChange[K]{}, false
	}
	d := rows[at].Depth
	ch := TreeReorderChange[K]{Key: key, Depth: d, Rows: slices.Clone(rows), Reason: reason}
	pi := -1
	for i := at - 1; i >= 0; i-- {
		if rows[i].Depth == d-1 {
			pi = i
			break
		}
	}
	if pi >= 0 {
		ch.Parent, ch.HasParent = rows[pi].Key, true
	}
	for i := pi + 1; i < at; i++ {
		if rows[i].Depth == d {
			ch.Index++
		}
	}
	return ch, true
}

// step describes the dragged item's place in rows for announcements.
func (t *TreeReorder[K]) stepOf(kind DragMessageKind, s *treeSession[K], rows []TreeReorderRow[K]) TreeReorderStep[K] {
	ch, _ := t.change(rows, s.key, 0)
	m := TreeReorderStep[K]{Kind: kind, Key: s.key, Label: t.opts.Label(s.key), Depth: ch.Depth, Position: ch.Index + 1, Origin: slices.Equal(rows, s.origin)}
	if ch.HasParent {
		m.Parent, m.HasParent, m.ParentLabel = ch.Parent, true, t.opts.Label(ch.Parent)
	}
	pi := -1
	if ch.HasParent {
		pi = slices.IndexFunc(rows, func(r TreeReorderRow[K]) bool { return r.Key == ch.Parent })
	}
	for i := pi + 1; i < len(rows) && (pi < 0 || rows[i].Depth > rows[pi].Depth); i++ {
		if rows[i].Depth == ch.Depth {
			m.Count++
		}
	}
	return m
}

func (t *TreeReorder[K]) announce(kind DragMessageKind, s *treeSession[K], rows []TreeReorderRow[K]) {
	Announce(t.cx, t.opts.Message(t.stepOf(kind, s, rows)), Assertive)
}

func (t *TreeReorder[K]) begin(key K, reason Reason, pointer bool) bool {
	if t.session.GetUntracked() != nil || t.blocked(key) {
		return false
	}
	rows := core.Untracked(t.cx, t.settle.Get)
	at := slices.IndexFunc(rows, func(r TreeReorderRow[K]) bool { return r.Key == key })
	if at < 0 {
		return false
	}
	t.settle.Clear()
	s := &treeSession[K]{key: key, group: slices.Clone(subtree(rows, at)), origin: rows, pointer: pointer}
	t.draft.Set(slices.Clone(rows))
	t.session.Set(s)
	if t.opts.OnDragStart != nil {
		t.opts.OnDragStart(key, reason)
	}
	t.announce(DragPickedUp, s, rows)
	return true
}

func (t *TreeReorder[K]) end() {
	t.scroll.Stop()
	if s := t.session.GetUntracked(); s != nil && s.pointer && t.drag.Dragging() {
		t.drag.reset()
	}
	t.session.Set(nil)
	t.draft.Set(nil)
}

func (t *TreeReorder[K]) cancel(reason Reason) {
	s := t.session.GetUntracked()
	if s == nil {
		return
	}
	if !s.pointer {
		t.items.keepFocus(s.key)
	}
	t.end()
	t.announce(DragCanceled, s, s.origin)
	if t.opts.OnCancel != nil {
		t.opts.OnCancel(s.key, reason)
	}
}

func (t *TreeReorder[K]) drop(reason Reason) {
	s := t.session.GetUntracked()
	if s == nil {
		return
	}
	rows := t.draft.GetUntracked()
	if !s.pointer {
		t.items.keepFocus(s.key)
	}
	moved := !slices.Equal(rows, s.origin)
	if moved {
		t.settle.Set(rows)
	}
	t.end()
	t.announce(DragDropped, s, rows)
	if !moved {
		return
	}
	if t.own != nil {
		t.own.Set(slices.Clone(rows))
	}
	if t.opts.OnChange != nil {
		ch, _ := t.change(rows, s.key, reason)
		t.opts.OnChange(ch)
	}
}

// where returns the rest of the rows, the dragged rows' slot in them and
// their depth.
func (t *TreeReorder[K]) where(s *treeSession[K]) ([]TreeReorderRow[K], int, int) {
	cur := t.draft.GetUntracked()
	at := slices.IndexFunc(cur, func(r TreeReorderRow[K]) bool { return r.Key == s.key })
	return slices.Delete(slices.Clone(cur), at, at+len(s.group)), at, cur[at].Depth
}

// place shows the dragged rows at slot and depth, when valid, and reports
// whether they moved.
func (t *TreeReorder[K]) place(s *treeSession[K], rest []TreeReorderRow[K], slot, depth int) bool {
	if !t.valid(rest, s.group, slot, depth) {
		return false
	}
	next := compose(rest, s.group, slot, depth)
	cur := t.draft.GetUntracked()
	if slices.Equal(next, cur) {
		return false
	}
	if !s.pointer {
		t.items.keepFocus(s.key)
	}
	t.draft.Set(next)
	return true
}

// nearest returns the depth at slot closest to want, and whether any is
// valid.
func (t *TreeReorder[K]) nearest(s *treeSession[K], rest []TreeReorderRow[K], slot, want int) (int, bool) {
	lo, hi := t.depths(rest, s.group, slot)
	if lo > hi {
		return 0, false
	}
	want = max(lo, min(want, hi))
	for off := 0; off <= hi-lo; off++ {
		for _, d := range []int{want - off, want + off} {
			if d >= lo && d <= hi && t.valid(rest, s.group, slot, d) {
				return d, true
			}
		}
	}
	return 0, false
}

// slide moves the dragged rows from slot toward to, stopping at the first
// valid slot on the way there, or past it in the same direction.
func (t *TreeReorder[K]) slide(s *treeSession[K], to int) {
	rest, slot, depth := t.where(s)
	dir := 1
	if to < slot {
		dir = -1
	}
	for p := to; p >= 0 && p <= len(rest); p += dir {
		if d, ok := t.nearest(s, rest, p, depth); ok {
			if t.place(s, rest, p, d) {
				t.announce(DragMoved, s, t.draft.GetUntracked())
			}
			return
		}
		if p == slot {
			return
		}
	}
}

func (t *TreeReorder[K]) level(s *treeSession[K], dir int) {
	rest, slot, depth := t.where(s)
	if t.place(s, rest, slot, depth+dir) {
		t.announce(DragMoved, s, t.draft.GetUntracked())
	}
}

func (t *TreeReorder[K]) key(key K, ev core.KeyEvent) bool {
	s := t.session.GetUntracked()
	if s == nil {
		return pickUpKey(ev) && t.begin(key, ReasonMoveKey, false)
	}
	if s.pointer {
		return ev.Key == "escape" && t.drag.Cancel(ReasonEscapeKey)
	}
	if s.key != key {
		return false
	}
	rtl := core.Untracked(t.cx, t.cx.Env().RTL)
	rest, slot, _ := t.where(s)
	switch readDragKey(ev, false, rtl) {
	case dragKeyPrev:
		t.slide(s, slot-1)
	case dragKeyNext:
		t.slide(s, slot+1)
	case dragKeyBack:
		t.level(s, -1)
	case dragKeyForward:
		t.level(s, 1)
	case dragKeyHome:
		t.slideFrom(s, 0, 1)
	case dragKeyEnd:
		t.slideFrom(s, len(rest), -1)
	case dragKeyDrop:
		t.drop(ReasonMoveKey)
	case dragKeyCancel:
		t.cancel(ReasonEscapeKey)
	case dragKeyTab:
		t.cancel(ReasonFocusOut)
		return false
	}
	return true
}

// slideFrom moves the dragged rows to the first valid slot from p going
// dir.
func (t *TreeReorder[K]) slideFrom(s *treeSession[K], p, dir int) {
	rest, slot, depth := t.where(s)
	for ; p >= 0 && p <= len(rest); p += dir {
		if p == slot {
			return
		}
		if d, ok := t.nearest(s, rest, p, depth); ok {
			if t.place(s, rest, p, d) {
				t.announce(DragMoved, s, t.draft.GetUntracked())
			}
			return
		}
	}
}

// aim moves the dragged rows to the slot under the dragged row's middle,
// at the depth its sideways offset asks for.
func (t *TreeReorder[K]) aim(ev DragEvent) {
	t.last = ev
	s := t.session.GetUntracked()
	if s == nil || !s.pointer {
		return
	}
	pt := dragCenter(ev)
	rest, slot, _ := t.where(s)
	last, first := -1, -1
	for i, r := range rest {
		if b, ok := t.items.bounds(r.Key); ok {
			if first < 0 {
				first = i
			}
			if center(b).Y < pt.Y {
				last = i
			}
		}
	}
	if first < 0 {
		return
	}
	p := last + 1
	if last < 0 {
		p = first
	}
	dx := ev.Offset.X
	if core.Untracked(t.cx, t.cx.Env().RTL) {
		dx = -dx
	}
	want := s.group[0].Depth + int(math.Round(float64(dx/t.opts.Indent)))
	if d, ok := t.nearest(s, rest, p, want); ok {
		t.place(s, rest, p, d)
	} else if d, ok := t.nearest(s, rest, slot, want); ok {
		t.place(s, rest, slot, d)
	}
}
