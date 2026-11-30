package behavior

import (
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// autoScrollInterval is how often a pointer held near a scroll view's edge
// scrolls it by one more item.
const autoScrollInterval = 60 * time.Millisecond

// defaultDragEdge is how close to a scroll view's edge a dragging pointer
// starts scrolling it.
const defaultDragEdge core.Points = 32

// DropPosition says where a dragged item goes relative to the item it is
// dropped on.
type DropPosition uint8

const (
	// DropBefore places the item before the target, as its previous sibling.
	DropBefore DropPosition = iota + 1
	// DropAfter places the item after the target, as its next sibling.
	DropAfter
	// DropInside places the item inside the target, as its last child.
	DropInside
)

func (p DropPosition) String() string {
	switch p {
	case DropBefore:
		return "before"
	case DropAfter:
		return "after"
	case DropInside:
		return "inside"
	}
	return ""
}

// DropTarget is where a dragged item would go: Position relative to the item
// Key. A target whose Key is the dragged item's own is its current place.
type DropTarget[K comparable] struct {
	Key      K
	Position DropPosition
}

// Drop is a committed drag: the item From moves To a target, for Reason
// (ReasonDrag for a pointer, ReasonKeyboard for the keys).
type Drop[K comparable] struct {
	From   K
	To     DropTarget[K]
	Reason Reason
}

// DragMessageKind is the step of a drag a DragMessage describes.
type DragMessageKind uint8

const (
	// DragPickedUp is an item picked up.
	DragPickedUp DragMessageKind = iota + 1
	// DragMoved is the keyboard moving the drop target.
	DragMoved
	// DragDropped is an item dropped.
	DragDropped
	// DragCanceled is a drag put back.
	DragCanceled
)

// DragMessage describes a drag step for the text screen readers hear.
type DragMessage[K comparable] struct {
	Kind DragMessageKind
	// Key and Label are the dragged item and its name.
	Key   K
	Label string
	// Target and TargetLabel are the drop target and its item's name; HasTarget
	// is false when there is none, Origin true when it is the item's own place.
	Target      DropTarget[K]
	TargetLabel string
	HasTarget   bool
	Origin      bool
}

// DefaultDragMessage is the English text DragDrop announces for m unless
// DragDropOptions.Message is set.
func DefaultDragMessage[K comparable](m DragMessage[K]) string {
	where := "back at its original place"
	if m.HasTarget && !m.Origin {
		where = m.Target.Position.String() + " " + m.TargetLabel
	}
	switch m.Kind {
	case DragPickedUp:
		return fmt.Sprintf("Picked up %s. Use the arrow keys to move it, Space or Enter to drop it, Escape to cancel.", m.Label)
	case DragMoved:
		return fmt.Sprintf("%s, %s.", m.Label, where)
	case DragDropped:
		return fmt.Sprintf("Dropped %s %s.", m.Label, where)
	case DragCanceled:
		return fmt.Sprintf("Moved %s back to its original place.", m.Label)
	}
	return ""
}

// DragDropOptions configures a DragDrop.
type DragDropOptions[K comparable] struct {
	// Axis is the direction the items run: AxisHorizontal for a row, which
	// Left and Right move along (mirrored in RTL); anything else is a column
	// moved along with Up and Down.
	Axis Axis
	// Nest allows DropInside: the middle of an item takes the dragged one as
	// a child, its first and last quarters before and after it.
	Nest bool
	// Threshold is how far a pointer moves before a drag starts; the
	// platform's pan slop (10 points) when zero.
	Threshold core.Points
	// Scroll is the scroll view holding the items. A pointer held within
	// Edge of its start or end scrolls it one item at a time.
	Scroll *core.Ref
	// Edge is the auto-scroll band at Scroll's edges; 32 points when zero.
	Edge core.Points
	// Disabled blocks every drag while it returns true.
	Disabled func() bool
	// Label names an item for announcements; fmt.Sprint when nil.
	Label func(K) string
	// CanDrop reports whether from may be dropped at to; every target is
	// allowed when nil. The item's own place is always allowed.
	CanDrop func(from K, to DropTarget[K]) bool
	// Targets lists, in order, the places the keyboard moves from through,
	// with the index of its current place in the list. When nil they are the
	// places between the other items in tree order (and inside each with
	// Nest).
	Targets func(from K) (targets []DropTarget[K], start int)
	// Message is the text screen readers hear for each step;
	// DefaultDragMessage when nil, nothing when it returns "".
	Message func(DragMessage[K]) string
	// OnDragStart runs when an item is picked up.
	OnDragStart func(key K, reason Reason)
	// OnDrop commits a drop that moves an item. Dropping an item on its own
	// place ends the drag without it.
	OnDrop func(Drop[K])
	// OnCancel runs when a drag ends without a drop, for ReasonEscapeKey
	// (Escape), ReasonFocusOut (Tab or the focus leaving the item) or
	// ReasonDrag (a pointer released over no target).
	OnCancel func(key K, reason Reason)
}

// DragItem configures one item of a DragDrop.
type DragItem[K comparable] struct {
	// Key identifies the item; it must be unique in the DragDrop.
	Key K
	// Disabled keeps the item from being picked up; the view's Disabled when
	// nil. It can still be a drop target.
	Disabled func() bool
	// Area returns the item's box in surface points, where a pointer drops
	// before, after or inside it; the bound view's Bounds when nil, as a tree
	// item holding its children narrows it to its own row.
	Area func() (core.Bounds, bool)
	// Handle starts pointer drags only from views bound with BindHandle; the
	// keys still pick the item up.
	Handle bool
}

type dragEntry[K comparable] struct {
	key      K
	ref      *core.Ref
	disabled func() bool
	area     func() (core.Bounds, bool)
}

func (e *dragEntry[K]) bounds() (core.Bounds, bool) {
	if e.area != nil {
		return e.area()
	}
	return e.ref.Bounds()
}

type dragSession[K comparable] struct {
	key     K
	pointer bool
	at      core.Point
	targets []DropTarget[K]
	index   int
}

type dropState[K comparable] struct {
	target DropTarget[K]
	ok     bool
}

// DragDrop reorders, and with Nest nests, a dynamic group of items with a
// pointer and with the keyboard. A pointer drags an item past Threshold,
// drops it before or after the item under it (or inside with Nest),
// scrolls Scroll near its edges, and Escape cancels. On a focused item Space
// picks it up, the arrow keys (and Home and End) move the drop target, Space
// or Enter drops and Escape or Tab cancels. Each step is announced to screen
// readers. DragDrop only reports the drop through OnDrop: the application
// moves its data.
//
// Bound items carry the "dragging" data state while dragged and
// "drop-before", "drop-after" or "drop-inside" while they are the target, for
// styles; Target and Dragging read the same reactively.
type DragDrop[K comparable] struct {
	cx       *core.Scope
	opts     DragDropOptions[K]
	items    []*dragEntry[K]
	session  *core.Signal[*dragSession[K]]
	target   *core.Signal[dropState[K]]
	offset   *core.Signal[core.Point]
	stopTick func() bool
}

// NewDragDrop creates a DragDrop owned by cx; an active drag and its
// auto-scroll end when cx is cleaned up.
func NewDragDrop[K comparable](cx *core.Scope, opts DragDropOptions[K]) *DragDrop[K] {
	if opts.Label == nil {
		opts.Label = func(k K) string { return fmt.Sprint(k) }
	}
	if opts.Message == nil {
		opts.Message = DefaultDragMessage[K]
	}
	if opts.Edge <= 0 {
		opts.Edge = defaultDragEdge
	}
	d := &DragDrop[K]{
		cx:      cx,
		opts:    opts,
		session: core.NewSignal[*dragSession[K]](cx, nil),
		target:  core.NewSignal(cx, dropState[K]{}),
		offset:  core.NewSignal(cx, core.Point{}),
	}
	cx.Cleanup(d.stopScroll)
	return d
}

// Dragging returns the dragged item's key and whether a drag is active,
// tracked inside reactive computations.
func (d *DragDrop[K]) Dragging() (K, bool) {
	if s := d.session.Get(); s != nil {
		return s.key, true
	}
	var zero K
	return zero, false
}

// Target returns the current drop target and whether there is one, tracked
// inside reactive computations.
func (d *DragDrop[K]) Target() (DropTarget[K], bool) {
	t := d.target.Get()
	return t.target, t.ok
}

// TargetAt returns where the current drop target places the dragged item
// relative to key, or 0 when key is not the target. Tracked.
func (d *DragDrop[K]) TargetAt(key K) DropPosition {
	t := d.target.Get()
	if !t.ok || t.target.Key != key {
		return 0
	}
	if s := d.session.Get(); s != nil && s.key == key {
		return 0
	}
	return t.target.Position
}

// Offset returns how far a pointer has dragged the item since it went down,
// for a drag preview, tracked inside reactive computations. It is zero for
// keyboard drags.
func (d *DragDrop[K]) Offset() core.Point { return d.offset.Get() }

// Cancel ends the active drag without dropping it, for reason
// (ReasonImperative when zero), as Escape does. It reports whether a drag was
// active.
func (d *DragDrop[K]) Cancel(reason Reason) bool {
	if reason == 0 {
		reason = ReasonImperative
	}
	return d.cancel(reason)
}

// Bind enrolls v as the item item.Key for cx's lifetime: a pointer drag on it
// (unless item.Handle) and Space while it has the focus pick it up, and its
// key handler, which runs before v's own while a drag is active, moves and
// drops it. Bind it after any other binding that wraps v's OnKeyDown, so the
// drag keys come first.
func (d *DragDrop[K]) Bind(cx *core.Scope, v core.View, item DragItem[K]) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	disabled := item.Disabled
	if disabled == nil {
		disabled = v.Disabled
	}
	e := &dragEntry[K]{key: item.Key, ref: v.Ref, disabled: disabled, area: item.Area}
	d.items = append(d.items, e)
	cx.Cleanup(func() {
		d.items = slices.DeleteFunc(d.items, func(x *dragEntry[K]) bool { return x == e })
		if s := d.session.GetUntracked(); s != nil && s.key == e.key && d.entry(e.key) == nil {
			cx.Untrack(d.end)
		}
	})

	if !item.Handle {
		v = d.bindPan(v, item.Key)
	}
	own := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if d.key(e, ev) {
			return true
		}
		return own != nil && own(ev)
	}
	onBlur := v.OnBlur
	v.OnBlur = func() {
		if s := d.session.GetUntracked(); s != nil && !s.pointer && s.key == e.key {
			d.cancel(ReasonFocusOut)
		}
		if onBlur != nil {
			onBlur()
		}
	}
	states := v.PartStates
	v.PartStates = func() core.PartStates {
		var ps core.PartStates
		if states != nil {
			ps = states()
		}
		if k, ok := d.Dragging(); ok && k == item.Key {
			ps.Data = append(slices.Clip(ps.Data), "dragging")
		}
		if p := d.TargetAt(item.Key); p != 0 {
			ps.Data = append(slices.Clip(ps.Data), "drop-"+p.String())
		}
		return ps
	}
	return v
}

// BindHandle makes v a drag handle of the item key: a pointer dragging v
// drags the item. Use it with DragItem.Handle.
func (d *DragDrop[K]) BindHandle(v core.View, key K) core.View {
	return d.bindPan(v, key)
}

func (d *DragDrop[K]) bindPan(v core.View, key K) core.View {
	if t := d.opts.Threshold; t > 0 && v.PanActivation == (core.PanActivation{}) {
		v.PanActivation = core.PanActivation{ActiveOffsetX: t, ActiveOffsetY: t}
	}
	own := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		d.pan(key, ev)
		if own != nil {
			own(ev)
		}
	}
	return v
}

// Keys returns a node that binds Escape to cancel a pointer drag, which
// holds no keyboard focus. Render it once among the items' container's
// children.
func (d *DragDrop[K]) Keys() core.Node {
	return core.Show{
		When: func() bool { s := d.session.Get(); return s != nil && s.pointer },
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, func() { d.cancel(ReasonEscapeKey) })
			return nil
		},
	}
}

func (d *DragDrop[K]) entry(key K) *dragEntry[K] {
	for _, e := range d.items {
		if e.key == key {
			return e
		}
	}
	return nil
}

func (d *DragDrop[K]) sorted() []*dragEntry[K] {
	out := slices.Clone(d.items)
	slices.SortStableFunc(out, func(a, b *dragEntry[K]) int {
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

func (d *DragDrop[K]) blocked(e *dragEntry[K]) bool {
	return d.opts.Disabled != nil && core.Untracked(d.cx, d.opts.Disabled) ||
		e.disabled != nil && core.Untracked(d.cx, e.disabled)
}

func (d *DragDrop[K]) announce(kind DragMessageKind, key K, t dropState[K]) {
	m := DragMessage[K]{Kind: kind, Key: key, Label: d.opts.Label(key), Target: t.target, HasTarget: t.ok}
	if t.ok {
		m.Origin = t.target.Key == key
		m.TargetLabel = d.opts.Label(t.target.Key)
	}
	if text := d.opts.Message(m); text != "" {
		Announce(d.cx, text, Assertive)
	}
}

func (d *DragDrop[K]) begin(key K, reason Reason, pointer bool) *dragSession[K] {
	if d.session.GetUntracked() != nil {
		return nil
	}
	s := &dragSession[K]{key: key, pointer: pointer}
	d.offset.Set(core.Point{})
	d.target.Set(dropState[K]{target: DropTarget[K]{Key: key, Position: DropBefore}, ok: true})
	d.session.Set(s)
	if d.opts.OnDragStart != nil {
		d.opts.OnDragStart(key, reason)
	}
	return s
}

// end resets the drag state without callbacks.
func (d *DragDrop[K]) end() {
	d.stopScroll()
	d.session.Set(nil)
	d.target.Set(dropState[K]{})
	d.offset.Set(core.Point{})
}

func (d *DragDrop[K]) cancel(reason Reason) bool {
	s := d.session.GetUntracked()
	if s == nil {
		return false
	}
	d.end()
	d.announce(DragCanceled, s.key, dropState[K]{})
	if d.opts.OnCancel != nil {
		d.opts.OnCancel(s.key, reason)
	}
	return true
}

func (d *DragDrop[K]) drop(reason Reason) {
	s := d.session.GetUntracked()
	if s == nil {
		return
	}
	t := d.target.GetUntracked()
	if !t.ok {
		d.cancel(reason)
		return
	}
	d.end()
	d.announce(DragDropped, s.key, t)
	if t.target.Key != s.key && d.opts.OnDrop != nil {
		d.opts.OnDrop(Drop[K]{From: s.key, To: t.target, Reason: reason})
	}
}

func (d *DragDrop[K]) allowed(from K, t DropTarget[K]) bool {
	return t.Key == from || d.opts.CanDrop == nil || d.opts.CanDrop(from, t)
}

// key handles ev on item e and reports whether it consumed it.
func (d *DragDrop[K]) key(e *dragEntry[K], ev core.KeyEvent) bool {
	m := ev.Modifiers
	plain := !m.Shift && !m.Control && !m.Alt && !m.Platform
	s := d.session.GetUntracked()
	if s == nil {
		if ev.Key == "space" && plain && !ev.Repeat && !d.blocked(e) {
			return d.pickUp(e.key)
		}
		return false
	}
	if s.pointer {
		if ev.Key == "escape" {
			d.cancel(ReasonEscapeKey)
			return true
		}
		return false
	}
	prev, next := "up", "down"
	if d.opts.Axis == AxisHorizontal {
		prev, next = "left", "right"
		if core.Untracked(d.cx, d.cx.Env().RTL) {
			prev, next = next, prev
		}
	}
	switch ev.Key {
	case "space", "enter":
		if !ev.Repeat {
			d.drop(ReasonKeyboard)
		}
	case "escape":
		d.cancel(ReasonEscapeKey)
	case "tab":
		d.cancel(ReasonFocusOut)
		return false
	case prev:
		d.step(s, s.index-1)
	case next:
		d.step(s, s.index+1)
	case "home":
		d.step(s, 0)
	case "end":
		d.step(s, len(s.targets)-1)
	}
	return true
}

func (d *DragDrop[K]) pickUp(key K) bool {
	targets, start := d.keyTargets(key)
	s := d.begin(key, ReasonKeyboard, false)
	if s == nil {
		return false
	}
	s.targets, s.index = targets, start
	d.target.Set(dropState[K]{target: targets[start], ok: true})
	d.announce(DragPickedUp, key, dropState[K]{})
	return true
}

func (d *DragDrop[K]) step(s *dragSession[K], to int) {
	to = max(0, min(to, len(s.targets)-1))
	if to == s.index {
		return
	}
	s.index = to
	t := dropState[K]{target: s.targets[to], ok: true}
	d.target.Set(t)
	d.announce(DragMoved, s.key, t)
}

// keyTargets returns the keyboard's targets for from, always holding its
// own place at the returned index.
func (d *DragDrop[K]) keyTargets(from K) ([]DropTarget[K], int) {
	origin := DropTarget[K]{Key: from, Position: DropBefore}
	var targets []DropTarget[K]
	start := -1
	if d.opts.Targets != nil {
		all, at := d.opts.Targets(from)
		for i, t := range all {
			if i == at || t.Key == from {
				if start < 0 {
					start = len(targets)
					targets = append(targets, t)
				}
				continue
			}
			if d.allowed(from, t) {
				targets = append(targets, t)
			}
		}
	} else {
		sorted := d.sorted()
		self := slices.IndexFunc(sorted, func(e *dragEntry[K]) bool { return e.key == from })
		add := func(t DropTarget[K]) {
			if d.allowed(from, t) {
				targets = append(targets, t)
			}
		}
		for i, e := range sorted {
			switch {
			case i == self:
				start = len(targets)
				targets = append(targets, origin)
			case self < 0 || i < self:
				add(DropTarget[K]{Key: e.key, Position: DropBefore})
				if d.opts.Nest {
					add(DropTarget[K]{Key: e.key, Position: DropInside})
				}
			default:
				if d.opts.Nest {
					add(DropTarget[K]{Key: e.key, Position: DropInside})
				}
				add(DropTarget[K]{Key: e.key, Position: DropAfter})
			}
		}
	}
	if start < 0 {
		start = len(targets)
		targets = append(targets, origin)
	}
	return targets, start
}

func (d *DragDrop[K]) pan(key K, ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		e := d.entry(key)
		if e == nil || d.blocked(e) {
			return
		}
		if d.begin(key, ReasonDrag, true) == nil {
			return
		}
		d.announce(DragPickedUp, key, dropState[K]{})
		d.pointerAt(ev)
	case core.GestureChanged, core.GestureEnded:
		s := d.session.GetUntracked()
		if s == nil || !s.pointer || s.key != key {
			return
		}
		d.pointerAt(ev)
		if ev.Phase == core.GestureEnded {
			d.drop(ReasonDrag)
		}
	case core.GestureCancelled:
		if s := d.session.GetUntracked(); s != nil && s.pointer && s.key == key {
			d.cancel(ReasonDrag)
		}
	}
}

func (d *DragDrop[K]) pointerAt(ev core.PanEvent) {
	s := d.session.GetUntracked()
	s.at = ev.PagePosition
	d.offset.Set(ev.Translation)
	d.hover(s)
	d.autoScroll()
}

// hover points the target at the item under the session's pointer.
func (d *DragDrop[K]) hover(s *dragSession[K]) {
	t, ok := d.targetAt(s.key, s.at)
	d.target.Set(dropState[K]{target: t, ok: ok})
}

func (d *DragDrop[K]) horizontal() bool { return d.opts.Axis == AxisHorizontal }

// span returns b's start and length along the items' axis.
func (d *DragDrop[K]) span(b core.Bounds) (core.Points, core.Points) {
	if d.horizontal() {
		return b.Origin.X, b.Size.Width
	}
	return b.Origin.Y, b.Size.Height
}

func (d *DragDrop[K]) targetAt(from K, p core.Point) (DropTarget[K], bool) {
	pos := p.Y
	if d.horizontal() {
		pos = p.X
	}
	type box struct {
		e        *dragEntry[K]
		lo, size core.Points
	}
	var boxes []box
	for _, e := range d.sorted() {
		if b, ok := e.bounds(); ok && (b.Size.Width > 0 || b.Size.Height > 0) {
			lo, size := d.span(b)
			boxes = append(boxes, box{e, lo, size})
		}
	}
	if len(boxes) == 0 {
		return DropTarget[K]{}, false
	}
	reversed := d.horizontal() && core.Untracked(d.cx, d.cx.Env().RTL)
	var hit *box
	for i := range boxes {
		b := &boxes[i]
		if pos >= b.lo && pos < b.lo+b.size && (hit == nil || b.size < hit.size) {
			hit = b
		}
	}
	frac := 0.5
	if hit == nil {
		// Before, between or past the items: before the next item, or
		// after the last.
		hit, frac = &boxes[len(boxes)-1], 1
		for i := range boxes {
			if pos < boxes[i].lo {
				hit, frac = &boxes[i], 0
				break
			}
		}
		if reversed {
			frac = 1 - frac
		}
	} else if hit.size > 0 {
		frac = float64((pos - hit.lo) / hit.size)
		if reversed {
			frac = 1 - frac
		}
	}
	key := hit.e.key
	if key == from {
		return DropTarget[K]{Key: from, Position: DropBefore}, true
	}
	half := DropBefore
	if frac >= 0.5 {
		half = DropAfter
	}
	var order []DropPosition
	switch {
	case d.opts.Nest && frac < 0.25:
		order = []DropPosition{DropBefore, DropInside}
	case d.opts.Nest && frac > 0.75:
		order = []DropPosition{DropAfter, DropInside}
	case d.opts.Nest:
		order = []DropPosition{DropInside, half}
	default:
		order = []DropPosition{half}
	}
	for _, pos := range order {
		t := DropTarget[K]{Key: key, Position: pos}
		if !d.opts.Nest {
			t = d.normalize(from, t)
		}
		if d.allowed(from, t) {
			return t, true
		}
	}
	return DropTarget[K]{}, false
}

// normalize turns a flat list's target next to from into from's own place.
func (d *DragDrop[K]) normalize(from K, t DropTarget[K]) DropTarget[K] {
	sorted := d.sorted()
	self := slices.IndexFunc(sorted, func(e *dragEntry[K]) bool { return e.key == from })
	at := slices.IndexFunc(sorted, func(e *dragEntry[K]) bool { return e.key == t.Key })
	if self >= 0 && at >= 0 && (t.Position == DropAfter && at == self-1 || t.Position == DropBefore && at == self+1) {
		return DropTarget[K]{Key: from, Position: DropBefore}
	}
	return t
}

// edge returns -1 or 1 while a pointer drag is within Edge of Scroll's start
// or end, else 0.
func (d *DragDrop[K]) edge() int {
	s := d.session.GetUntracked()
	if s == nil || !s.pointer || d.opts.Scroll == nil {
		return 0
	}
	b, ok := d.opts.Scroll.Bounds()
	if !ok {
		return 0
	}
	lo, size := d.span(b)
	pos := s.at.Y
	if d.horizontal() {
		pos = s.at.X
	}
	switch {
	case pos < lo+d.opts.Edge:
		return -1
	case pos > lo+size-d.opts.Edge:
		return 1
	}
	return 0
}

func (d *DragDrop[K]) autoScroll() {
	if d.edge() == 0 {
		d.stopScroll()
		return
	}
	if d.stopTick == nil {
		d.stopTick = d.cx.AfterFunc(autoScrollInterval, d.tick)
	}
}

func (d *DragDrop[K]) stopScroll() {
	if d.stopTick != nil {
		d.stopTick()
		d.stopTick = nil
	}
}

// tick scrolls Scroll by revealing the first item past the edge the pointer
// is near, then aims the target again under the still pointer.
func (d *DragDrop[K]) tick() {
	d.stopTick = nil
	dir := d.edge()
	s := d.session.GetUntracked()
	if dir == 0 || s == nil {
		return
	}
	sb, _ := d.opts.Scroll.Bounds()
	lo, size := d.span(sb)
	items := d.sorted()
	if dir < 0 {
		slices.Reverse(items)
	}
	for _, e := range items {
		b, ok := e.bounds()
		if !ok {
			continue
		}
		start, length := d.span(b)
		if dir < 0 && start < lo-0.5 || dir > 0 && start+length > lo+size+0.5 {
			box := b
			if rb, ok := e.ref.Bounds(); ok {
				box.Origin = core.Point{X: b.Origin.X - rb.Origin.X, Y: b.Origin.Y - rb.Origin.Y}
			}
			align := core.ScrollAlignStart
			if dir > 0 {
				align = core.ScrollAlignEnd
			}
			opts := core.RevealOptions{Vertical: core.ScrollAlignNearest, Horizontal: core.ScrollAlignNearest}
			if d.horizontal() {
				opts.Horizontal = align
			} else {
				opts.Vertical = align
			}
			e.ref.RevealBox(box, opts)
			break
		}
	}
	d.hover(s)
	d.stopTick = d.cx.AfterFunc(autoScrollInterval, d.tick)
}
