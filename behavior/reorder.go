package behavior

import (
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// ReorderLayout is how the items of a Reorder are laid out.
type ReorderLayout uint8

const (
	// ReorderVertical is a column, moved along with Up and Down.
	ReorderVertical ReorderLayout = iota
	// ReorderHorizontal is a row, moved along with Left and Right
	// (mirrored in RTL).
	ReorderHorizontal
	// ReorderGrid is rows that wrap, read like text: Left and Right move
	// an item by one place (mirrored in RTL), Up and Down by a row.
	ReorderGrid
)

// ReorderChange is a committed reorder: Keys moved, the first from index
// From to index To, leaving the items in Order, for Reason (ReasonDrag,
// ReasonMoveKey or ReasonImperative).
type ReorderChange[K comparable] struct {
	Order    []K
	Keys     []K
	From, To int
	Reason   Reason
}

// ReorderStep describes a step of a reorder for the text screen readers
// hear.
type ReorderStep[K comparable] struct {
	Kind DragMessageKind
	// Keys are the moved items and Label their name: the item's, or "3
	// items".
	Keys  []K
	Label string
	// Position is the 1-based place of the first moved item among Count;
	// for DragCanceled, the place it went back to.
	Position, Count int
	// Origin is true when the items are where they started.
	Origin bool
}

// ReorderMessage is the English text a Reorder announces for m unless
// ReorderOptions.Message is set.
func ReorderMessage[K comparable](m ReorderStep[K]) string {
	switch m.Kind {
	case DragPickedUp:
		return fmt.Sprintf("Picked up %s, position %d of %d. Use the arrow keys to move, Space to drop, Escape to cancel.", m.Label, m.Position, m.Count)
	case DragMoved:
		return fmt.Sprintf("%s, position %d of %d.", m.Label, m.Position, m.Count)
	case DragDropped:
		if m.Origin {
			return fmt.Sprintf("Dropped %s back at position %d of %d.", m.Label, m.Position, m.Count)
		}
		return fmt.Sprintf("Dropped %s at position %d of %d.", m.Label, m.Position, m.Count)
	case DragCanceled:
		return fmt.Sprintf("Moved %s back to position %d of %d.", m.Label, m.Position, m.Count)
	}
	return ""
}

// ReorderOptions configures a Reorder.
type ReorderOptions[K comparable] struct {
	// Layout is how the items are laid out; a column when zero.
	Layout ReorderLayout
	// Columns is the number of items a row of a ReorderGrid holds, for Up
	// and Down; counted from the layout when nil.
	Columns func() int
	// Value makes the order controlled: the keys in order, which OnChange
	// must store. After a drop the dropped order shows until Value takes
	// it (SettleDraft), at most Settle.
	Value func() []K
	// Default is the initial order when Value is nil.
	Default []K
	// OnChange runs for each committed reorder.
	OnChange func(ReorderChange[K])
	// Settle is how long a dropped order waits for a controlled Value to
	// take it; one second when zero.
	Settle time.Duration
	// Disabled blocks every reorder while it returns true.
	Disabled func() bool
	// Selected returns the selected keys: picking up one of them carries
	// every selected item along, in order. Only the item picked up moves
	// when nil.
	Selected func() []K
	// Label names an item for announcements; fmt.Sprint when nil.
	Label func(K) string
	// Message is the text screen readers hear for each step;
	// ReorderMessage when nil, nothing when it returns "".
	Message func(ReorderStep[K]) string
	// Threshold is how far a pointer moves before a drag starts; 3 points
	// when zero.
	Threshold core.Points
	// Scroll is the scroll view holding the items, which a pointer
	// dragging near its edges scrolls (AutoScroll); Edge is that band, 32
	// points when zero.
	Scroll *core.Ref
	Edge   core.Points
	// OnDragStart runs as items are picked up, OnCancel as a drag ends
	// without a drop, for ReasonEscapeKey (Escape), ReasonFocusOut (Tab or
	// the focus leaving), ReasonDrag (the platform took the pointer) or
	// ReasonImperative (Cancel).
	OnDragStart func(keys []K, reason Reason)
	OnCancel    func(keys []K, reason Reason)
}

// ReorderItem configures one item of a Reorder.
type ReorderItem struct {
	// Disabled keeps the item from moving: it cannot be picked up, and it
	// keeps its place while others move around it. The view's Disabled
	// when nil.
	Disabled func() bool
	// Handle starts pointer drags only from views bound with BindHandle;
	// Space still picks the item up.
	Handle bool
}

type reorderSession[K comparable] struct {
	keys    []K
	origin  []K
	pointer bool
}

// Reorder moves items of a list, a row or a grid to new places by
// pointer, touch and keyboard. The items move as they are dragged: render
// them from Order, keyed by their keys (core.Each), and bind each with
// Bind.
//
// A pointer or a finger drags an item past Threshold, the others making
// room as it passes them, and drops it where it is let go; Escape puts it
// back, and Scroll scrolls near its edges. On a focused item Space picks
// it up, the arrow keys move it (Up and Down a row in a grid), Home and
// End to the first and last place, Space or Enter drops it, and Escape or
// Tab puts it back. With Selected, the selected items move together.
// Disabled items stay where they are while the others move around them.
// Each step is announced to screen readers.
//
// A drop reports OnChange with ReasonDrag or ReasonMoveKey, and Move with
// ReasonImperative, for an agent or a menu command. Bound views carry the
// "dragging" data state while dragged.
type Reorder[K comparable] struct {
	cx      *core.Scope
	opts    ReorderOptions[K]
	items   sortItems[K]
	own     *core.Signal[[]K]
	settle  *SettleDraft[[]K]
	session *core.Signal[*reorderSession[K]]
	draft   *core.Signal[[]K]
	drag    *Drag
	scroll  *AutoScroll
	last    DragEvent
}

// NewReorder creates a Reorder owned by cx.
func NewReorder[K comparable](cx *core.Scope, opts ReorderOptions[K]) *Reorder[K] {
	if opts.Label == nil {
		opts.Label = func(k K) string { return fmt.Sprint(k) }
	}
	if opts.Message == nil {
		opts.Message = ReorderMessage[K]
	}
	r := &Reorder[K]{
		cx:      cx,
		opts:    opts,
		items:   sortItems[K]{cx: cx},
		session: core.NewSignal[*reorderSession[K]](cx, nil),
		draft:   core.NewSignalFunc[[]K](cx, nil, slices.Equal[[]K]),
	}
	value := opts.Value
	if value == nil {
		r.own = core.NewSignalFunc(cx, slices.Clone(opts.Default), slices.Equal[[]K])
		value = r.own.Get
	}
	r.settle = NewSettleDraft(cx, SettleDraftOptions[[]K]{Value: value, Equal: slices.Equal[[]K], Timeout: opts.Settle})
	axis := AxisVertical
	switch opts.Layout {
	case ReorderHorizontal:
		axis = AxisHorizontal
	case ReorderGrid:
		axis = AxisBoth
	}
	r.scroll = NewAutoScroll(cx, AutoScrollOptions{Scroll: opts.Scroll, Axis: axis, Edge: opts.Edge, OnScroll: func() { r.aim(r.last) }})
	r.drag = NewDrag(cx, DragOptions{
		Threshold: opts.Threshold,
		CanStart: func(tag any) bool {
			k, ok := tag.(K)
			return ok && r.session.GetUntracked() == nil && !r.blocked(k)
		},
		OnStart: func(ev DragEvent) {
			if r.begin(ev.Tag.(K), ReasonDrag, true) {
				r.aim(ev)
				r.scroll.Follow(ev.At)
			}
		},
		OnMove: func(ev DragEvent) {
			r.aim(ev)
			r.scroll.Follow(ev.At)
		},
		OnEnd: func(ev DragEvent) {
			r.aim(ev)
			r.drop(ReasonDrag)
		},
		OnCancel: func(ev DragEvent) { r.cancel(ev.Reason) },
	})
	return r
}

// Order returns the items in the order to render them: the draft while
// a drag moves them or a dropped order settles, else the value. Tracked.
func (r *Reorder[K]) Order() []K {
	if r.session.Get() != nil {
		return slices.Clone(r.draft.Get())
	}
	return slices.Clone(r.settle.Get())
}

// Dragging returns the keys being moved and whether a drag is active.
// Tracked.
func (r *Reorder[K]) Dragging() ([]K, bool) {
	if s := r.session.Get(); s != nil {
		return slices.Clone(s.keys), true
	}
	return nil, false
}

// IsDragging reports whether key is being moved. Tracked.
func (r *Reorder[K]) IsDragging(key K) bool {
	s := r.session.Get()
	return s != nil && slices.Contains(s.keys, key)
}

// Drag returns the Drag following the pointer, for a DragPreview.
func (r *Reorder[K]) Drag() *Drag { return r.drag }

// Keys returns a node that binds Escape to cancel a pointer drag. Render
// it once near the items.
func (r *Reorder[K]) Keys() core.Node { return r.drag.Keys() }

// Cancel puts the items of an active drag back, for reason
// (ReasonImperative when zero). It reports whether a drag was active.
func (r *Reorder[K]) Cancel(reason Reason) bool {
	if reason == 0 {
		reason = ReasonImperative
	}
	s := r.session.GetUntracked()
	if s == nil {
		return false
	}
	if s.pointer && r.drag.Dragging() {
		return r.drag.Cancel(reason)
	}
	r.cancel(reason)
	return true
}

// Move moves keys, in their current order and without disabled ones, so
// the first lands at index to, for ReasonImperative; disabled items keep
// their places. It reports whether the order changed. It does nothing
// during a drag.
func (r *Reorder[K]) Move(keys []K, to int) bool {
	if r.session.GetUntracked() != nil {
		return false
	}
	order := core.Untracked(r.cx, r.settle.Get)
	var group []K
	for _, k := range order {
		if slices.Contains(keys, k) && !r.items.fixed(k) {
			group = append(group, k)
		}
	}
	if len(group) == 0 {
		return false
	}
	rest := without(order, group)
	to = max(0, min(to, len(rest)))
	p := 0
	for _, k := range rest[:to] {
		if !r.items.fixed(k) {
			p++
		}
	}
	next := placeGroup(order, group, r.items.fixed, p)
	if slices.Equal(next, order) {
		return false
	}
	r.commit(order, next, group, ReasonImperative)
	return true
}

// Bind enrolls v as the item key for cx's lifetime: a pointer dragging it
// (unless item.Handle) and Space while it has the focus pick it up, and
// its key handler, which runs before v's own during a drag, moves and
// drops it. Bind it after any other binding that wraps v's OnKeyDown, such
// as RovingFocus, so the drag keys come first.
func (r *Reorder[K]) Bind(cx *core.Scope, v core.View, key K, item ReorderItem) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	disabled := item.Disabled
	if disabled == nil {
		disabled = v.Disabled
	}
	r.items.add(cx, &sortEntry[K]{key: key, ref: v.Ref, disabled: disabled}, r.gone)
	if !item.Handle {
		v = r.drag.Bind(v, key)
	}
	own := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if r.key(key, ev) {
			return true
		}
		return own != nil && own(ev)
	}
	onBlur := v.OnBlur
	v.OnBlur = func() {
		r.blurred(key)
		if onBlur != nil {
			onBlur()
		}
	}
	return sortStates(v, func() bool { return r.IsDragging(key) })
}

// BindHandle makes v a drag handle of the item key: a pointer dragging v
// drags the item. Use it with ReorderItem.Handle.
func (r *Reorder[K]) BindHandle(v core.View, key K) core.View { return r.drag.Bind(v, key) }

func (r *Reorder[K]) blocked(key K) bool {
	return r.opts.Disabled != nil && core.Untracked(r.cx, r.opts.Disabled) || r.items.fixed(key)
}

// gone ends a drag whose item left for good.
func (r *Reorder[K]) gone(key K) {
	r.cx.Post(func() {
		if s := r.session.GetUntracked(); s != nil && slices.Contains(s.keys, key) && r.items.entry(key) == nil {
			r.end()
		}
	})
}

// blurred cancels a keyboard drag once the focus is on another view.
func (r *Reorder[K]) blurred(key K) {
	s := r.session.GetUntracked()
	if s == nil || s.pointer || !slices.Contains(s.keys, key) {
		return
	}
	r.cx.Post(func() {
		if r.session.GetUntracked() == s && !r.items.focused(s.keys) && core.FocusedRef(r.cx) != nil {
			r.cancel(ReasonFocusOut)
		}
	})
}

func (r *Reorder[K]) announce(kind DragMessageKind, s *reorderSession[K], order []K) {
	at := slices.Index(order, s.keys[0])
	m := ReorderStep[K]{
		Kind:     kind,
		Keys:     slices.Clone(s.keys),
		Label:    groupLabel(s.keys, r.opts.Label),
		Position: at + 1,
		Count:    len(order),
		Origin:   slices.Equal(order, s.origin),
	}
	Announce(r.cx, r.opts.Message(m), Assertive)
}

func (r *Reorder[K]) begin(key K, reason Reason, pointer bool) bool {
	if r.session.GetUntracked() != nil || r.blocked(key) {
		return false
	}
	order := core.Untracked(r.cx, r.settle.Get)
	if !slices.Contains(order, key) {
		return false
	}
	r.settle.Clear()
	s := &reorderSession[K]{keys: groupOf(order, key, r.opts.Selected, r.items.fixed), origin: order, pointer: pointer}
	r.draft.Set(slices.Clone(order))
	r.session.Set(s)
	if r.opts.OnDragStart != nil {
		r.opts.OnDragStart(slices.Clone(s.keys), reason)
	}
	r.announce(DragPickedUp, s, order)
	return true
}

func (r *Reorder[K]) end() {
	r.scroll.Stop()
	if s := r.session.GetUntracked(); s != nil && s.pointer && r.drag.Dragging() {
		r.drag.reset()
	}
	r.session.Set(nil)
	r.draft.Set(nil)
}

func (r *Reorder[K]) cancel(reason Reason) {
	s := r.session.GetUntracked()
	if s == nil {
		return
	}
	if !s.pointer {
		r.items.keepFocus(s.keys[0])
	}
	r.end()
	r.announce(DragCanceled, s, s.origin)
	if r.opts.OnCancel != nil {
		r.opts.OnCancel(slices.Clone(s.keys), reason)
	}
}

func (r *Reorder[K]) drop(reason Reason) {
	s := r.session.GetUntracked()
	if s == nil {
		return
	}
	order := r.draft.GetUntracked()
	if !s.pointer {
		r.items.keepFocus(s.keys[0])
	}
	if !slices.Equal(order, s.origin) {
		r.settle.Set(order)
	}
	r.end()
	r.announce(DragDropped, s, order)
	if !slices.Equal(order, s.origin) {
		r.commit(s.origin, order, s.keys, reason)
	}
}

// commit hands the order to the application.
func (r *Reorder[K]) commit(before, after, keys []K, reason Reason) {
	if r.own != nil {
		r.own.Set(slices.Clone(after))
	} else if reason == ReasonImperative {
		r.settle.Set(after)
	}
	if r.opts.OnChange != nil {
		r.opts.OnChange(ReorderChange[K]{
			Order:  slices.Clone(after),
			Keys:   slices.Clone(keys),
			From:   slices.Index(before, keys[0]),
			To:     slices.Index(after, keys[0]),
			Reason: reason,
		})
	}
}

// place moves the dragged items to slot p and reports whether they moved.
func (r *Reorder[K]) place(s *reorderSession[K], p int) bool {
	cur := r.draft.GetUntracked()
	next := placeGroup(cur, s.keys, r.items.fixed, p)
	if slices.Equal(next, cur) {
		return false
	}
	if !s.pointer {
		r.items.keepFocus(s.keys[0])
	}
	r.draft.Set(next)
	return true
}

// slots returns the slot the dragged items are in and the last slot.
func (r *Reorder[K]) slots(s *reorderSession[K]) (int, int) {
	cur := r.draft.GetUntracked()
	n := 0
	for _, k := range without(cur, s.keys) {
		if !r.items.fixed(k) {
			n++
		}
	}
	return slotOf(cur, s.keys, r.items.fixed), n
}

func (r *Reorder[K]) step(s *reorderSession[K], p int) {
	_, n := r.slots(s)
	if r.place(s, max(0, min(p, n))) {
		r.announce(DragMoved, s, r.draft.GetUntracked())
	}
}

// columns is the number of items in a grid's row.
func (r *Reorder[K]) columns() int {
	if r.opts.Columns != nil {
		return max(1, core.Untracked(r.cx, r.opts.Columns))
	}
	n := 0
	var top core.Points
	for _, k := range r.draft.GetUntracked() {
		b, ok := r.items.bounds(k)
		if !ok {
			continue
		}
		if n == 0 {
			top = b.Origin.Y
		} else if b.Origin.Y > top+0.5 {
			break
		}
		n++
	}
	return max(1, n)
}

// row moves the dragged items by dir rows of a grid.
func (r *Reorder[K]) row(s *reorderSession[K], dir int) {
	cur := r.draft.GetUntracked()
	rest := without(cur, s.keys)
	t := max(0, min(slices.Index(cur, s.keys[0])+dir*r.columns(), len(rest)))
	p := 0
	for _, k := range rest[:t] {
		if !r.items.fixed(k) {
			p++
		}
	}
	r.step(s, p)
}

// key handles ev on the item key and reports whether it consumed it.
func (r *Reorder[K]) key(key K, ev core.KeyEvent) bool {
	s := r.session.GetUntracked()
	if s == nil {
		return pickUpKey(ev) && r.begin(key, ReasonMoveKey, false)
	}
	if s.pointer {
		return ev.Key == "escape" && r.drag.Cancel(ReasonEscapeKey)
	}
	if !slices.Contains(s.keys, key) {
		return false
	}
	rtl := core.Untracked(r.cx, r.cx.Env().RTL)
	p, n := r.slots(s)
	switch readDragKey(ev, r.opts.Layout != ReorderVertical, rtl) {
	case dragKeyPrev:
		r.step(s, p-1)
	case dragKeyNext:
		r.step(s, p+1)
	case dragKeyBack:
		if r.opts.Layout == ReorderGrid {
			r.row(s, -1)
		}
	case dragKeyForward:
		if r.opts.Layout == ReorderGrid {
			r.row(s, 1)
		}
	case dragKeyHome:
		r.step(s, 0)
	case dragKeyEnd:
		r.step(s, n)
	case dragKeyDrop:
		r.drop(ReasonMoveKey)
	case dragKeyCancel:
		r.cancel(ReasonEscapeKey)
	case dragKeyTab:
		r.cancel(ReasonFocusOut)
		return false
	}
	return true
}

// aim moves the dragged items to the place under the dragged view's
// middle.
func (r *Reorder[K]) aim(ev DragEvent) {
	r.last = ev
	s := r.session.GetUntracked()
	if s == nil || !s.pointer {
		return
	}
	pt := dragCenter(ev)
	rtl := core.Untracked(r.cx, r.cx.Env().RTL)
	last, first, i := -1, -1, 0
	for _, k := range without(r.draft.GetUntracked(), s.keys) {
		if r.items.fixed(k) {
			continue
		}
		if b, ok := r.items.bounds(k); ok {
			if first < 0 {
				first = i
			}
			if before(b, pt, r.opts.Layout, rtl) {
				last = i
			}
		}
		i++
	}
	if first < 0 {
		return
	}
	p := last + 1
	if last < 0 {
		p = first
	}
	r.place(s, p)
}
