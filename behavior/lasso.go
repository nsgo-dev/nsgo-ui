package behavior

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// ReasonLasso is a rectangle drawn on a surface selecting what it touches,
// reported once as it is let go.
var ReasonLasso = NewReason("lasso")

// LassoChange is the selection a lasso leaves as it is let go: Keys, in
// order, for ReasonLasso. Added is true when Shift added them to what was
// selected before.
type LassoChange[K comparable] struct {
	Keys   []K
	Added  bool
	Reason Reason
}

// LassoMessage is the English text a Lasso announces for the count of
// selected items unless LassoOptions.Message is set.
func LassoMessage(count int) string {
	switch count {
	case 0:
		return "No items selected."
	case 1:
		return "1 item selected."
	}
	return fmt.Sprintf("%d items selected.", count)
}

// LassoOptions configures a Lasso.
type LassoOptions[K comparable] struct {
	// Selected returns the current selection, which Shift adds to.
	Selected func() []K
	// OnChange runs once as the rectangle is let go, with the selection
	// it leaves, unless that is the selection already.
	OnChange func(LassoChange[K])
	// Selectable reports whether the rectangle selects key; every item
	// when nil.
	Selectable func(key K) bool
	// Message is the text screen readers hear as the rectangle is let go,
	// with the number of selected items; LassoMessage when nil, nothing
	// when it returns "".
	Message func(count int) string
	// Threshold is how far a pointer moves before the rectangle shows; 3
	// points when zero.
	Threshold core.Points
	// Disabled blocks drawing while it returns true.
	Disabled func() bool
	// Scroll is the scroll view holding the surface, which a pointer
	// drawing near its edges scrolls (AutoScroll); Edge is that band, 32
	// points when zero.
	Scroll *core.Ref
	Edge   core.Points
	// OnStart runs as the rectangle shows; OnCancel as it goes without a
	// change, for ReasonEscapeKey (Escape), ReasonDrag (the platform took
	// the pointer) or ReasonImperative (Cancel).
	OnStart  func()
	OnCancel func(reason Reason)
}

type lassoItem[K comparable] struct {
	key K
	ref *core.Ref
}

// Lasso selects the items a rectangle touches: a pointer or a finger
// dragged from the surface's empty space, not from an item, draws it. The
// items it touches show as hit while it is drawn (Hit, the "lassoed" data
// state) and the selection changes once, as it is let go; Shift held as it
// starts adds them to the selection, and Escape lets it go without a
// change. The count selected is announced. Bind the surface with Surface,
// each item with Bind, and render LassoRect to show the rectangle.
type Lasso[K comparable] struct {
	cx       *core.Scope
	opts     LassoOptions[K]
	items    []*lassoItem[K]
	drag     *Drag
	scroll   *AutoScroll
	rect     *core.Signal[core.Bounds]
	preview  *core.Signal[[]K]
	base     []K
	add      bool
	fromItem bool
	shift    bool
	content  core.Point
	at       core.Point
}

// NewLasso creates a Lasso owned by cx.
func NewLasso[K comparable](cx *core.Scope, opts LassoOptions[K]) *Lasso[K] {
	if opts.Message == nil {
		opts.Message = LassoMessage
	}
	l := &Lasso[K]{
		cx:      cx,
		opts:    opts,
		rect:    core.NewSignal(cx, core.Bounds{}),
		preview: core.NewSignalFunc[[]K](cx, nil, slices.Equal[[]K]),
	}
	// Reading the held keys once asks the platform for them, so Shift is
	// known by the time a drag starts.
	cx.Untrack(func() { core.KeyHeld(cx, "shift") })
	l.scroll = NewAutoScroll(cx, AutoScrollOptions{Scroll: opts.Scroll, Edge: opts.Edge, OnScroll: l.aim})
	l.drag = NewDrag(cx, DragOptions{
		Threshold: opts.Threshold,
		Disabled:  opts.Disabled,
		CanStart:  func(any) bool { return !l.fromItem },
		OnStart: func(ev DragEvent) {
			l.add = l.shift
			l.base = nil
			if l.add && opts.Selected != nil {
				l.base = slices.Clone(core.Untracked(cx, opts.Selected))
			}
			l.content = l.contentOrigin()
			l.at = ev.At
			l.aim()
			l.scroll.Follow(ev.At)
			if opts.OnStart != nil {
				opts.OnStart()
			}
		},
		OnMove: func(ev DragEvent) {
			l.at = ev.At
			l.aim()
			l.scroll.Follow(ev.At)
		},
		OnEnd: func(ev DragEvent) {
			l.at = ev.At
			l.aim()
			keys := slices.Clone(l.preview.GetUntracked())
			l.reset()
			l.commit(keys)
		},
		OnCancel: func(ev DragEvent) {
			l.reset()
			if opts.OnCancel != nil {
				opts.OnCancel(ev.Reason)
			}
		},
	})
	return l
}

// Drag returns the Drag drawing the rectangle.
func (l *Lasso[K]) Drag() *Drag { return l.drag }

// Drawing reports whether the rectangle is being drawn. Tracked.
func (l *Lasso[K]) Drawing() bool { return l.drag.Dragging() }

// Rect returns the rectangle in surface points while it is drawn. Tracked.
func (l *Lasso[K]) Rect() core.Bounds { return l.rect.Get() }

// Preview returns the selection the rectangle would leave if let go now:
// the items it touches, after those selected before with Shift; nil while
// it is not drawn. Tracked.
func (l *Lasso[K]) Preview() []K { return slices.Clone(l.preview.Get()) }

// Hit reports whether key is in the Preview. Tracked.
func (l *Lasso[K]) Hit(key K) bool { return slices.Contains(l.preview.Get(), key) }

// Cancel lets the rectangle go without a change, reporting OnCancel for
// reason (ReasonImperative when zero). It reports whether one was drawn.
func (l *Lasso[K]) Cancel(reason Reason) bool { return l.drag.Cancel(reason) }

// Keys returns a node that binds Escape to let the rectangle go without a
// change wherever the focus is. Render it once near the surface.
func (l *Lasso[K]) Keys() core.Node { return l.drag.Keys() }

// Surface makes v the surface a rectangle is drawn on: a drag starting on
// its empty space, not on a bound item, draws one. Other handlers of v
// still run.
func (l *Lasso[K]) Surface(v core.View) core.View {
	v = l.drag.Bind(v, l)
	pan := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		if ev.Phase == core.GestureBegan {
			start := core.Point{X: ev.PagePosition.X - ev.Translation.X, Y: ev.PagePosition.Y - ev.Translation.Y}
			l.fromItem = l.itemAt(start)
			l.shift = core.Untracked(l.cx, func() bool { return core.KeyHeld(l.cx, "shift") })
		}
		pan(ev)
	}
	return v
}

// Bind enrolls v as the item key for cx's lifetime: the rectangle selects
// it as it touches v's box, and v carries the "lassoed" data state while
// in the Preview.
func (l *Lasso[K]) Bind(cx *core.Scope, v core.View, key K) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	it := &lassoItem[K]{key: key, ref: v.Ref}
	l.items = append(l.items, it)
	cx.Cleanup(func() {
		l.items = slices.DeleteFunc(l.items, func(o *lassoItem[K]) bool { return o == it })
	})
	states := v.PartStates
	v.PartStates = func() core.PartStates {
		var ps core.PartStates
		if states != nil {
			ps = states()
		}
		if l.Hit(key) {
			ps.Data = append(slices.Clip(ps.Data), "lassoed")
		}
		return ps
	}
	return v
}

func (l *Lasso[K]) itemAt(p core.Point) bool {
	for _, it := range l.items {
		if b, ok := it.ref.Bounds(); ok && contains(b, p) {
			return true
		}
	}
	return false
}

func contains(b core.Bounds, p core.Point) bool {
	return p.X >= b.Origin.X && p.X < b.Origin.X+b.Size.Width &&
		p.Y >= b.Origin.Y && p.Y < b.Origin.Y+b.Size.Height
}

func touches(a, b core.Bounds) bool {
	return a.Origin.X <= b.Origin.X+b.Size.Width && b.Origin.X <= a.Origin.X+a.Size.Width &&
		a.Origin.Y <= b.Origin.Y+b.Size.Height && b.Origin.Y <= a.Origin.Y+a.Size.Height
}

// contentOrigin is where Scroll's content is, so the rectangle's start
// stays on the content it went down on as it scrolls.
func (l *Lasso[K]) contentOrigin() core.Point {
	if l.opts.Scroll == nil {
		return core.Point{}
	}
	c, _ := l.opts.Scroll.ContentBounds()
	return c.Origin
}

// aim sizes the rectangle to the pointer and finds what it touches.
func (l *Lasso[K]) aim() {
	if !l.drag.active.GetUntracked() {
		return
	}
	ev := l.drag.event(ReasonLasso)
	c := l.contentOrigin()
	start := core.Point{X: ev.Start.X + c.X - l.content.X, Y: ev.Start.Y + c.Y - l.content.Y}
	lo := core.Point{X: min(start.X, l.at.X), Y: min(start.Y, l.at.Y)}
	hi := core.Point{X: max(start.X, l.at.X), Y: max(start.Y, l.at.Y)}
	rect := core.Bounds{Origin: lo, Size: core.Size{Width: hi.X - lo.X, Height: hi.Y - lo.Y}}
	l.rect.Set(rect)
	keys := slices.Clone(l.base)
	for _, it := range l.items {
		if l.opts.Selectable != nil && !l.opts.Selectable(it.key) {
			continue
		}
		if b, ok := it.ref.Bounds(); ok && touches(rect, b) && !slices.Contains(keys, it.key) {
			keys = append(keys, it.key)
		}
	}
	if keys == nil {
		keys = []K{}
	}
	l.preview.Set(keys)
}

func (l *Lasso[K]) reset() {
	l.scroll.Stop()
	l.preview.Set(nil)
	l.rect.Set(core.Bounds{})
	l.base = nil
}

func (l *Lasso[K]) commit(keys []K) {
	var before []K
	if l.opts.Selected != nil {
		before = core.Untracked(l.cx, l.opts.Selected)
	}
	same := len(before) == len(keys)
	for _, k := range keys {
		same = same && slices.Contains(before, k)
	}
	if !same && l.opts.OnChange != nil {
		l.opts.OnChange(LassoChange[K]{Keys: keys, Added: l.add, Reason: ReasonLasso})
	}
	Announce(l.cx, l.opts.Message(len(keys)), Polite)
}

// LassoRect shows a Lasso's rectangle while it is drawn, above everything
// else, hidden from assistive technology and letting the pointer through.
// Render it once, anywhere under the Lasso's owner.
type LassoRect[K comparable] struct {
	Lasso  *Lasso[K]
	Style  core.Style
	TestID string
}

// Render implements core.Node.
func (r LassoRect[K]) Render(cx *core.Scope) core.Node {
	if r.Lasso == nil {
		return nil
	}
	l := r.Lasso
	return core.Show{
		When: l.Drawing,
		Then: func(cx *core.Scope) core.Node {
			rtl := cx.Env().RTL
			return core.Overlay{
				TestID:        r.TestID,
				PointerEvents: core.PointerEventsNone,
				StyleFunc: func() core.Style {
					b := l.Rect()
					s := core.Style{Position: core.Absolute, Top: core.Pt(b.Origin.Y),
						Width: core.Pt(b.Size.Width), Height: core.Pt(b.Size.Height)}
					if rtl() {
						s.Right = core.Pt(b.Origin.X)
					} else {
						s.Left = core.Pt(b.Origin.X)
					}
					return r.Style.Merge(s)
				},
				Children: []core.Node{core.View{
					AccessibilityElementsHidden: func() bool { return true },
					Style:                       core.Style{FlexGrow: 1},
				}},
			}
		},
	}
}
