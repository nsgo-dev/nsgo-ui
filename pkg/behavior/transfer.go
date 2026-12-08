package behavior

import (
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// TransferList is one list of a Transfer: its key and its items in order.
type TransferList[K, L comparable] struct {
	List  L
	Items []K
}

func equalLists[K, L comparable](a, b []TransferList[K, L]) bool {
	return slices.EqualFunc(a, b, func(x, y TransferList[K, L]) bool {
		return x.List == y.List && slices.Equal(x.Items, y.Items)
	})
}

func cloneLists[K, L comparable](lists []TransferList[K, L]) []TransferList[K, L] {
	out := make([]TransferList[K, L], len(lists))
	for i, l := range lists {
		out[i] = TransferList[K, L]{List: l.List, Items: slices.Clone(l.Items)}
	}
	return out
}

// TransferChange is a committed transfer: Keys moved from the list From to
// the list To (the same list for a reorder within it), the first at
// Index, leaving Lists, for Reason (ReasonDrag, ReasonMoveKey or
// ReasonImperative).
type TransferChange[K, L comparable] struct {
	Keys     []K
	From, To L
	Index    int
	Lists    []TransferList[K, L]
	Reason   Reason
}

// TransferStep describes a step of a transfer for the text screen readers
// hear.
type TransferStep[K, L comparable] struct {
	Kind DragMessageKind
	// Keys are the moved items and Label their name.
	Keys  []K
	Label string
	// List and ListLabel are the list the items are in; Position is the
	// 1-based place of the first among the Count items there.
	List            L
	ListLabel       string
	Position, Count int
	// Origin is true when the items are where they started.
	Origin bool
}

// TransferMessage is the English text a Transfer announces for m unless
// TransferOptions.Message is set.
func TransferMessage[K, L comparable](m TransferStep[K, L]) string {
	switch m.Kind {
	case DragPickedUp:
		return fmt.Sprintf("Picked up %s in %s, position %d of %d. Use Up and Down to move, Left and Right to change the list, Space to drop, Escape to cancel.", m.Label, m.ListLabel, m.Position, m.Count)
	case DragMoved:
		return fmt.Sprintf("%s, %s, position %d of %d.", m.Label, m.ListLabel, m.Position, m.Count)
	case DragDropped:
		if m.Origin {
			return fmt.Sprintf("Dropped %s back in %s.", m.Label, m.ListLabel)
		}
		return fmt.Sprintf("Dropped %s in %s at position %d of %d.", m.Label, m.ListLabel, m.Position, m.Count)
	case DragCanceled:
		return fmt.Sprintf("Moved %s back to %s.", m.Label, m.ListLabel)
	}
	return ""
}

// TransferOptions configures a Transfer.
type TransferOptions[K, L comparable] struct {
	// Value makes the lists controlled: every list in order, side by
	// side, with its items, which OnChange must store. After a drop the
	// dropped lists show until Value takes them, at most Settle (one
	// second when zero).
	Value func() []TransferList[K, L]
	// Default is the initial lists when Value is nil.
	Default []TransferList[K, L]
	// OnChange runs for each committed transfer.
	OnChange func(TransferChange[K, L])
	Settle   time.Duration
	// Accepts reports whether list takes item; every list takes every
	// item when nil. The list an item starts in always takes it back.
	Accepts func(item K, list L) bool
	// Selected returns the selected keys: picking up one of them carries
	// the selected items of its list along.
	Selected func() []K
	// Disabled blocks every transfer while it returns true.
	Disabled func() bool
	// Label names an item and ListLabel a list for announcements;
	// fmt.Sprint when nil.
	Label     func(K) string
	ListLabel func(L) string
	// Message is the text screen readers hear for each step;
	// TransferMessage when nil, nothing when it returns "".
	Message func(TransferStep[K, L]) string
	// Threshold, Scroll and Edge are Reorder's.
	Threshold core.Points
	Scroll    *core.Ref
	Edge      core.Points
	// OnDragStart and OnCancel are Reorder's.
	OnDragStart func(keys []K, reason Reason)
	OnCancel    func(keys []K, reason Reason)
}

type transferSession[K, L comparable] struct {
	keys    []K
	from    L
	origin  []TransferList[K, L]
	pointer bool
}

type transferTarget[L comparable] struct {
	list  L
	index int
	ok    bool
}

type listEntry[L comparable] struct {
	list L
	ref  *core.Ref
}

// Transfer moves items between lists laid out side by side, such as the
// columns of a board, and within them, by pointer, touch and keyboard.
// Render each list from Items, keyed by the items' keys, inside a view
// bound with BindList, and bind each item with Bind.
//
// A pointer drags an item onto another list, or another place in its
// own; the list under it carries the "drop-target" data state and Target
// says where it would go, and the item moves as it is let go. On a
// focused item Space picks it up, Up and Down move it within its list,
// Left and Right move it to the next list that Accepts it (mirrored in
// RTL), Home and End to the start and end of its list, Space or Enter
// drops it and Escape or Tab puts it back; the keys move it at once, and
// it keeps the focus as it changes lists. With Selected, the selected
// items of a list move together. Disabled items cannot be picked up.
type Transfer[K, L comparable] struct {
	cx      *core.Scope
	opts    TransferOptions[K, L]
	items   sortItems[K]
	lists   []*listEntry[L]
	own     *core.Signal[[]TransferList[K, L]]
	settle  *SettleDraft[[]TransferList[K, L]]
	session *core.Signal[*transferSession[K, L]]
	draft   *core.Signal[[]TransferList[K, L]]
	target  *core.Signal[transferTarget[L]]
	drag    *Drag
	scroll  *AutoScroll
	last    DragEvent
}

// NewTransfer creates a Transfer owned by cx.
func NewTransfer[K, L comparable](cx *core.Scope, opts TransferOptions[K, L]) *Transfer[K, L] {
	if opts.Label == nil {
		opts.Label = func(k K) string { return fmt.Sprint(k) }
	}
	if opts.ListLabel == nil {
		opts.ListLabel = func(l L) string { return fmt.Sprint(l) }
	}
	if opts.Message == nil {
		opts.Message = TransferMessage[K, L]
	}
	t := &Transfer[K, L]{
		cx:      cx,
		opts:    opts,
		items:   sortItems[K]{cx: cx},
		session: core.NewSignal[*transferSession[K, L]](cx, nil),
		draft:   core.NewSignalFunc[[]TransferList[K, L]](cx, nil, equalLists[K, L]),
		target:  core.NewSignal(cx, transferTarget[L]{}),
	}
	value := opts.Value
	if value == nil {
		t.own = core.NewSignalFunc(cx, cloneLists(opts.Default), equalLists[K, L])
		value = t.own.Get
	}
	t.settle = NewSettleDraft(cx, SettleDraftOptions[[]TransferList[K, L]]{Value: value, Equal: equalLists[K, L], Timeout: opts.Settle})
	t.scroll = NewAutoScroll(cx, AutoScrollOptions{Scroll: opts.Scroll, Edge: opts.Edge, OnScroll: func() { t.aim(t.last) }})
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
			tg := t.target.GetUntracked()
			if !tg.ok {
				t.cancel(ReasonDrag)
				return
			}
			s := t.session.GetUntracked()
			t.draft.Set(placeIn(t.draft.GetUntracked(), s.keys, tg.list, tg.index))
			t.drop(ReasonDrag)
		},
		OnCancel: func(ev DragEvent) { t.cancel(ev.Reason) },
	})
	return t
}

// Lists returns every list with the items to render: the draft while the
// keys move items or a dropped transfer settles, else the value. Tracked.
func (t *Transfer[K, L]) Lists() []TransferList[K, L] {
	if t.session.Get() != nil {
		return cloneLists(t.draft.Get())
	}
	return cloneLists(t.settle.Get())
}

// Items returns the items of list to render, as Lists. Tracked.
func (t *Transfer[K, L]) Items(list L) []K {
	for _, l := range t.Lists() {
		if l.List == list {
			return l.Items
		}
	}
	return nil
}

// Dragging returns the keys being moved and whether a drag is active.
// Tracked.
func (t *Transfer[K, L]) Dragging() ([]K, bool) {
	if s := t.session.Get(); s != nil {
		return slices.Clone(s.keys), true
	}
	return nil, false
}

// IsDragging reports whether key is being moved. Tracked.
func (t *Transfer[K, L]) IsDragging(key K) bool {
	s := t.session.Get()
	return s != nil && slices.Contains(s.keys, key)
}

// Target returns where a pointer drag would drop its items: the list
// and the index there, and whether there is such a place. Tracked.
func (t *Transfer[K, L]) Target() (L, int, bool) {
	tg := t.target.Get()
	return tg.list, tg.index, tg.ok
}

// Drag returns the Drag following the pointer, for a DragPreview.
func (t *Transfer[K, L]) Drag() *Drag { return t.drag }

// Keys returns a node that binds Escape to cancel a pointer drag. Render
// it once near the lists.
func (t *Transfer[K, L]) Keys() core.Node { return t.drag.Keys() }

// Cancel puts an active drag back, for reason (ReasonImperative when
// zero). It reports whether a drag was active.
func (t *Transfer[K, L]) Cancel(reason Reason) bool {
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

// Move moves keys, which must be in one list, to list at index, for
// ReasonImperative. It reports an error when list does not accept them,
// and does nothing during a drag.
func (t *Transfer[K, L]) Move(keys []K, list L, index int) error {
	if t.session.GetUntracked() != nil {
		return fmt.Errorf("cannot move during a drag")
	}
	lists := core.Untracked(t.cx, t.settle.Get)
	from, ok := listOf(lists, keys...)
	if !ok || len(keys) == 0 {
		return fmt.Errorf("the items to move must be in one list")
	}
	if !slices.ContainsFunc(lists, func(l TransferList[K, L]) bool { return l.List == list }) {
		return fmt.Errorf("no list %s", t.opts.ListLabel(list))
	}
	ordered := t.ordered(lists, from, keys)
	if !t.accepts(ordered, from, list) {
		return fmt.Errorf("%s does not take %s", t.opts.ListLabel(list), groupLabel(ordered, t.opts.Label))
	}
	next := placeIn(lists, ordered, list, index)
	if equalLists(next, lists) {
		return nil
	}
	if t.own == nil {
		t.settle.Set(next)
	}
	t.commit(from, next, ordered, ReasonImperative)
	return nil
}

// BindList makes v the list list for cx's lifetime: a pointer dragging an
// item over it drops it there. v carries the "drop-target" data state
// while a pointer drag would drop in it.
func (t *Transfer[K, L]) BindList(cx *core.Scope, v core.View, list L) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	e := &listEntry[L]{list: list, ref: v.Ref}
	t.lists = append(t.lists, e)
	cx.Cleanup(func() { t.lists = slices.DeleteFunc(t.lists, func(x *listEntry[L]) bool { return x == e }) })
	states := v.PartStates
	v.PartStates = func() core.PartStates {
		var ps core.PartStates
		if states != nil {
			ps = states()
		}
		if l, _, ok := t.Target(); ok && l == list {
			ps.Data = append(slices.Clip(ps.Data), "drop-target")
		}
		return ps
	}
	return v
}

// Bind enrolls v as the item key for cx's lifetime, as Reorder.Bind does.
func (t *Transfer[K, L]) Bind(cx *core.Scope, v core.View, key K, item ReorderItem) core.View {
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

// BindHandle makes v a drag handle of the item key. Use it with
// ReorderItem.Handle.
func (t *Transfer[K, L]) BindHandle(v core.View, key K) core.View { return t.drag.Bind(v, key) }

func (t *Transfer[K, L]) blocked(key K) bool {
	return t.opts.Disabled != nil && core.Untracked(t.cx, t.opts.Disabled) || t.items.fixed(key)
}

func (t *Transfer[K, L]) gone(key K) {
	t.cx.Post(func() {
		if s := t.session.GetUntracked(); s != nil && slices.Contains(s.keys, key) && t.items.entry(key) == nil {
			t.end()
		}
	})
}

func (t *Transfer[K, L]) blurred(key K) {
	s := t.session.GetUntracked()
	if s == nil || s.pointer || !slices.Contains(s.keys, key) {
		return
	}
	t.cx.Post(func() {
		if t.session.GetUntracked() == s && !t.items.focused(s.keys) && core.FocusedRef(t.cx) != nil {
			t.cancel(ReasonFocusOut)
		}
	})
}

// listOf returns the list holding every one of keys.
func listOf[K, L comparable](lists []TransferList[K, L], keys ...K) (L, bool) {
	for _, l := range lists {
		if len(keys) > 0 && !slices.ContainsFunc(keys, func(k K) bool { return !slices.Contains(l.Items, k) }) {
			return l.List, true
		}
	}
	var zero L
	return zero, false
}

// ordered returns keys in their order in the list from.
func (t *Transfer[K, L]) ordered(lists []TransferList[K, L], from L, keys []K) []K {
	var out []K
	for _, l := range lists {
		if l.List == from {
			for _, k := range l.Items {
				if slices.Contains(keys, k) {
					out = append(out, k)
				}
			}
		}
	}
	return out
}

// placeIn moves keys to list at index.
func placeIn[K, L comparable](lists []TransferList[K, L], keys []K, list L, index int) []TransferList[K, L] {
	out := cloneLists(lists)
	for i := range out {
		out[i].Items = without(out[i].Items, keys)
	}
	for i := range out {
		if out[i].List == list {
			index = max(0, min(index, len(out[i].Items)))
			out[i].Items = slices.Insert(out[i].Items, index, keys...)
		}
	}
	return out
}

func (t *Transfer[K, L]) accepts(keys []K, from, list L) bool {
	if list == from || t.opts.Accepts == nil {
		return true
	}
	for _, k := range keys {
		if !t.opts.Accepts(k, list) {
			return false
		}
	}
	return true
}

// at returns where the first of keys is in lists: its list, index and
// the list's position among lists.
func at[K, L comparable](lists []TransferList[K, L], key K) (L, int, int) {
	for li, l := range lists {
		if i := slices.Index(l.Items, key); i >= 0 {
			return l.List, i, li
		}
	}
	var zero L
	return zero, -1, -1
}

func (t *Transfer[K, L]) announce(kind DragMessageKind, s *transferSession[K, L], lists []TransferList[K, L]) {
	list, i, li := at(lists, s.keys[0])
	if li < 0 {
		return
	}
	m := TransferStep[K, L]{
		Kind:      kind,
		Keys:      slices.Clone(s.keys),
		Label:     groupLabel(s.keys, t.opts.Label),
		List:      list,
		ListLabel: t.opts.ListLabel(list),
		Position:  i + 1,
		Count:     len(lists[li].Items),
		Origin:    equalLists(lists, s.origin),
	}
	Announce(t.cx, t.opts.Message(m), Assertive)
}

func (t *Transfer[K, L]) begin(key K, reason Reason, pointer bool) bool {
	if t.session.GetUntracked() != nil || t.blocked(key) {
		return false
	}
	lists := core.Untracked(t.cx, t.settle.Get)
	from, _, li := at(lists, key)
	if li < 0 {
		return false
	}
	t.settle.Clear()
	s := &transferSession[K, L]{keys: groupOf(lists[li].Items, key, t.opts.Selected, t.items.fixed), from: from, origin: lists, pointer: pointer}
	t.draft.Set(cloneLists(lists))
	t.session.Set(s)
	if t.opts.OnDragStart != nil {
		t.opts.OnDragStart(slices.Clone(s.keys), reason)
	}
	t.announce(DragPickedUp, s, lists)
	return true
}

func (t *Transfer[K, L]) end() {
	t.scroll.Stop()
	if s := t.session.GetUntracked(); s != nil && s.pointer && t.drag.Dragging() {
		t.drag.reset()
	}
	t.session.Set(nil)
	t.draft.Set(nil)
	t.target.Set(transferTarget[L]{})
}

func (t *Transfer[K, L]) cancel(reason Reason) {
	s := t.session.GetUntracked()
	if s == nil {
		return
	}
	if !s.pointer {
		t.items.keepFocus(s.keys[0])
	}
	t.end()
	t.announce(DragCanceled, s, s.origin)
	if t.opts.OnCancel != nil {
		t.opts.OnCancel(slices.Clone(s.keys), reason)
	}
}

func (t *Transfer[K, L]) drop(reason Reason) {
	s := t.session.GetUntracked()
	if s == nil {
		return
	}
	lists := t.draft.GetUntracked()
	if !s.pointer {
		t.items.keepFocus(s.keys[0])
	}
	moved := !equalLists(lists, s.origin)
	if moved {
		t.settle.Set(lists)
	}
	t.end()
	t.announce(DragDropped, s, lists)
	if moved {
		t.commit(s.from, lists, s.keys, reason)
	}
}

func (t *Transfer[K, L]) commit(from L, lists []TransferList[K, L], keys []K, reason Reason) {
	if t.own != nil {
		t.own.Set(cloneLists(lists))
	}
	if t.opts.OnChange != nil {
		to, i, _ := at(lists, keys[0])
		t.opts.OnChange(TransferChange[K, L]{Keys: slices.Clone(keys), From: from, To: to, Index: i, Lists: cloneLists(lists), Reason: reason})
	}
}

// moveTo shows the dragged items in list at index and announces it.
func (t *Transfer[K, L]) moveTo(s *transferSession[K, L], list L, index int) {
	cur := t.draft.GetUntracked()
	next := placeIn(cur, s.keys, list, index)
	if equalLists(next, cur) {
		return
	}
	t.items.keepFocus(s.keys[0])
	t.draft.Set(next)
	t.announce(DragMoved, s, next)
}

// hop moves the dragged items to the next list going dir that accepts
// them, keeping their index there as far as it goes.
func (t *Transfer[K, L]) hop(s *transferSession[K, L], dir int) {
	cur := t.draft.GetUntracked()
	_, i, li := at(cur, s.keys[0])
	for j := li + dir; j >= 0 && j < len(cur); j += dir {
		if t.accepts(s.keys, s.from, cur[j].List) {
			t.moveTo(s, cur[j].List, i)
			return
		}
	}
}

func (t *Transfer[K, L]) key(key K, ev core.KeyEvent) bool {
	s := t.session.GetUntracked()
	if s == nil {
		return pickUpKey(ev) && t.begin(key, ReasonMoveKey, false)
	}
	if s.pointer {
		return ev.Key == "escape" && t.drag.Cancel(ReasonEscapeKey)
	}
	if !slices.Contains(s.keys, key) {
		return false
	}
	rtl := core.Untracked(t.cx, t.cx.Env().RTL)
	cur := t.draft.GetUntracked()
	list, i, li := at(cur, s.keys[0])
	switch readDragKey(ev, false, rtl) {
	case dragKeyPrev:
		t.moveTo(s, list, max(0, i-1))
	case dragKeyNext:
		t.moveTo(s, list, i+1)
	case dragKeyBack:
		t.hop(s, -1)
	case dragKeyForward:
		t.hop(s, 1)
	case dragKeyHome:
		t.moveTo(s, list, 0)
	case dragKeyEnd:
		t.moveTo(s, list, len(cur[li].Items))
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

// aim points the target at the list under the dragged item's middle and
// the place there.
func (t *Transfer[K, L]) aim(ev DragEvent) {
	t.last = ev
	s := t.session.GetUntracked()
	if s == nil || !s.pointer {
		return
	}
	pt := dragCenter(ev)
	var hit *listEntry[L]
	for _, e := range t.lists {
		if b, ok := e.ref.Bounds(); ok && pt.X >= b.Origin.X && pt.X < b.Origin.X+b.Size.Width &&
			pt.Y >= b.Origin.Y && pt.Y < b.Origin.Y+b.Size.Height {
			hit = e
		}
	}
	if hit == nil || !t.accepts(s.keys, s.from, hit.list) {
		t.target.Set(transferTarget[L]{})
		return
	}
	index := 0
	for _, l := range t.draft.GetUntracked() {
		if l.List != hit.list {
			continue
		}
		for i, k := range without(l.Items, s.keys) {
			if b, ok := t.items.bounds(k); ok && center(b).Y < pt.Y {
				index = i + 1
			}
		}
	}
	t.target.Set(transferTarget[L]{list: hit.list, index: index, ok: true})
}
