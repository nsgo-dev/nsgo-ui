package behavior

import (
	"fmt"
	"maps"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// ReasonResizeKey is an arrow key moving an edge of a box, as Resize's
// handles take them.
var ReasonResizeKey = NewReason("resizeKey")

// ResizeHandle is the part of a box a Resize handle drags: an edge, a
// corner, or the whole box. Directions are physical: E is the right edge
// in RTL layouts too.
type ResizeHandle uint8

const (
	ResizeN ResizeHandle = iota + 1
	ResizeE
	ResizeS
	ResizeW
	ResizeNE
	ResizeNW
	ResizeSE
	ResizeSW
	// ResizeMove moves the box without resizing it.
	ResizeMove
)

func (h ResizeHandle) String() string {
	switch h {
	case ResizeN:
		return "n"
	case ResizeE:
		return "e"
	case ResizeS:
		return "s"
	case ResizeW:
		return "w"
	case ResizeNE:
		return "ne"
	case ResizeNW:
		return "nw"
	case ResizeSE:
		return "se"
	case ResizeSW:
		return "sw"
	case ResizeMove:
		return "move"
	}
	return ""
}

// edges reports which edges h moves.
func (h ResizeHandle) edges() (left, top, right, bottom bool) {
	switch h {
	case ResizeN:
		return false, true, false, false
	case ResizeE:
		return false, false, true, false
	case ResizeS:
		return false, false, false, true
	case ResizeW:
		return true, false, false, false
	case ResizeNE:
		return false, true, true, false
	case ResizeNW:
		return true, true, false, false
	case ResizeSE:
		return false, false, true, true
	case ResizeSW:
		return true, false, false, true
	case ResizeMove:
		return true, true, true, true
	}
	return false, false, false, false
}

func (h ResizeHandle) corner() bool { return h >= ResizeNE && h <= ResizeSW }

// ResizeChange is a committed change of a box of a Resize: Key's box went
// from Before to Box through Handle, for Reason (ReasonDrag,
// ReasonResizeKey, ReasonMoveKey for the move handle's keys, or
// ReasonImperative).
type ResizeChange[K comparable] struct {
	Key         K
	Before, Box core.Bounds
	Handle      ResizeHandle
	Reason      Reason
}

// ResizeStep describes a change of a Resize for the text screen readers
// hear.
type ResizeStep[K comparable] struct {
	Key    K
	Label  string
	Box    core.Bounds
	Handle ResizeHandle
	// Canceled is a pointer drag put back by Escape or the platform.
	Canceled bool
}

// ResizeMessage is the English text a Resize announces for m unless
// ResizeOptions.Message is set.
func ResizeMessage[K comparable](m ResizeStep[K]) string {
	back := ""
	if m.Canceled {
		back = " back"
	}
	if m.Handle == ResizeMove {
		return fmt.Sprintf("Moved %s%s to %s, %s.", m.Label, back, formatPoints(m.Box.Origin.X), formatPoints(m.Box.Origin.Y))
	}
	return fmt.Sprintf("Resized %s%s to %s by %s.", m.Label, back, formatPoints(m.Box.Size.Width), formatPoints(m.Box.Size.Height))
}

// ResizeOptions configures a Resize.
type ResizeOptions[K comparable] struct {
	// Value makes the boxes controlled, which OnChange must store; after a
	// drop the dropped box shows until Value takes it, at most Settle.
	Value func() map[K]core.Bounds
	// Default is the initial boxes when Value is nil.
	Default map[K]core.Bounds
	// OnChange runs for each committed change.
	OnChange func(ResizeChange[K])
	// Settle is how long a dropped box waits for a controlled Value; one
	// second when zero.
	Settle time.Duration
	// Min is a box's smallest size; 1 by 1 when nil, a zero side 1.
	Min func(key K) core.Size
	// Max is a box's largest size; a zero side, or nil, has no limit.
	Max func(key K) core.Size
	// Bounds is the area a box stays inside; anywhere when it reports
	// false.
	Bounds func(key K) (core.Bounds, bool)
	// Aspect is a box's width divided by its height, as 16.0/9 for a
	// video, which every change keeps; free when it returns 0 or less. A
	// corner follows whichever edge moved further, an edge changes the
	// other side around its middle. Without one, a pointer dragging a
	// corner with Shift held keeps the box's starting shape.
	Aspect func(key K) float64
	// Step is the grid a dragged edge lands on and how far an arrow key
	// moves one; 1 when zero.
	Step core.Points
	// LargeStep is how far Shift with an arrow key moves an edge; ten
	// Steps when zero.
	LargeStep core.Points
	// Scale is how many points on screen a unit takes, as a canvas's
	// zoom; 1 when nil or not positive.
	Scale func() float64
	// Disabled keeps a box as it is.
	Disabled func(key K) bool
	// Label names a box for announcements; fmt.Sprint when nil.
	Label func(K) string
	// Message is the text screen readers hear after a change;
	// ResizeMessage when nil, nothing when it returns "".
	Message func(ResizeStep[K]) string
	// Threshold is how far a pointer moves before a drag starts; 3 points
	// when zero.
	Threshold core.Points
}

type resizeTag[K comparable] struct {
	key    K
	handle ResizeHandle
}

type resizeSession[K comparable] struct {
	key    K
	handle ResizeHandle
	start  core.Bounds
	boxes  map[K]core.Bounds
}

// Resize changes the boxes of keyed items, such as the windows of a
// desktop, the images of a page or the crop of a picture, by handles on
// their edges and corners and a ResizeMove handle on their body. A
// pointer drags a handle past Threshold, the box following it divided by
// Scale, kept between Min and Max, at its Aspect, inside its Bounds and on
// the Step grid; Escape puts it back. On a focused handle the arrow keys
// move its edge a Step (an edge handle along its own axis only), Shift a
// LargeStep. Each change is announced. Render each box at Box, and bind
// every handle with Bind; Resize gives them no name, which the handle's
// view gives ("Resize bottom right").
type Resize[K comparable] struct {
	cx      *core.Scope
	opts    ResizeOptions[K]
	own     *core.Signal[map[K]core.Bounds]
	settle  *SettleDraft[map[K]core.Bounds]
	session *core.Signal[*resizeSession[K]]
	draft   *core.Signal[core.Bounds]
	drag    *Drag
}

// NewResize creates a Resize owned by cx.
func NewResize[K comparable](cx *core.Scope, opts ResizeOptions[K]) *Resize[K] {
	if opts.Step <= 0 {
		opts.Step = 1
	}
	if opts.LargeStep <= 0 {
		opts.LargeStep = opts.Step * 10
	}
	if opts.Label == nil {
		opts.Label = func(k K) string { return fmt.Sprint(k) }
	}
	if opts.Message == nil {
		opts.Message = ResizeMessage[K]
	}
	r := &Resize[K]{
		cx:      cx,
		opts:    opts,
		session: core.NewSignal[*resizeSession[K]](cx, nil),
		draft:   core.NewSignal(cx, core.Bounds{}),
	}
	value := opts.Value
	if value == nil {
		r.own = core.NewSignalFunc(cx, maps.Clone(opts.Default), maps.Equal[map[K]core.Bounds, map[K]core.Bounds])
		value = r.own.Get
	}
	r.settle = NewSettleDraft(cx, SettleDraftOptions[map[K]core.Bounds]{Value: value, Equal: maps.Equal[map[K]core.Bounds, map[K]core.Bounds], Timeout: opts.Settle})
	// Have the platform report held keys, for Shift during a drag.
	if cx.HasTree() {
		cx.Untrack(func() { core.KeysDown(cx) })
	}
	r.drag = NewDrag(cx, DragOptions{
		Threshold: opts.Threshold,
		CanStart: func(tag any) bool {
			t, ok := tag.(resizeTag[K])
			return ok && r.session.GetUntracked() == nil && !r.disabled(t.key)
		},
		OnStart: func(ev DragEvent) {
			t := ev.Tag.(resizeTag[K])
			boxes := core.Untracked(cx, r.settle.Get)
			r.settle.Clear()
			s := &resizeSession[K]{key: t.key, handle: t.handle, start: boxes[t.key], boxes: boxes}
			r.draft.Set(s.start)
			r.session.Set(s)
			r.follow(ev)
		},
		OnMove: r.follow,
		OnEnd: func(ev DragEvent) {
			r.follow(ev)
			s := r.session.GetUntracked()
			if s == nil {
				return
			}
			box := r.draft.GetUntracked()
			r.end()
			r.commit(s.boxes, s.key, s.handle, box, ReasonDrag)
		},
		OnCancel: func(DragEvent) {
			s := r.session.GetUntracked()
			if s == nil {
				return
			}
			r.end()
			r.announce(s.key, s.handle, s.start, true)
		},
	})
	return r
}

// Boxes returns every box, as a drag shows it. Tracked.
func (r *Resize[K]) Boxes() map[K]core.Bounds {
	out := maps.Clone(r.settle.Get())
	if out == nil {
		out = map[K]core.Bounds{}
	}
	if s := r.session.Get(); s != nil {
		out[s.key] = r.draft.Get()
	}
	return out
}

// Box returns key's box, as a drag shows it. Tracked.
func (r *Resize[K]) Box(key K) core.Bounds {
	if s := r.session.Get(); s != nil && s.key == key {
		return r.draft.Get()
	}
	return r.settle.Get()[key]
}

// Active returns the handle a pointer is dragging on key's box, and
// whether one is. Tracked.
func (r *Resize[K]) Active(key K) (ResizeHandle, bool) {
	if s := r.session.Get(); s != nil && s.key == key {
		return s.handle, true
	}
	return 0, false
}

// Drag returns the Drag following the pointer.
func (r *Resize[K]) Drag() *Drag { return r.drag }

// Keys returns a node that binds Escape to put a pointer drag back
// wherever the focus is. Render it once near the boxes.
func (r *Resize[K]) Keys() core.Node { return r.drag.Keys() }

// Cancel puts a pointer drag back, for reason (ReasonImperative when
// zero). It reports whether one was in progress.
func (r *Resize[K]) Cancel(reason Reason) bool { return r.drag.Cancel(reason) }

// ResizeTo sets key's box to box as it is, without checking its limits,
// for ReasonImperative. It reports whether the box changed.
func (r *Resize[K]) ResizeTo(key K, box core.Bounds) bool {
	if r.session.GetUntracked() != nil {
		return false
	}
	return r.commit(core.Untracked(r.cx, r.settle.Get), key, ResizeMove, box, ReasonImperative)
}

// ResizeBy moves handle of key's box by d within the box's limits, unless
// it is Disabled, for ReasonImperative. It reports whether the box changed.
func (r *Resize[K]) ResizeBy(key K, handle ResizeHandle, d core.Point) bool {
	if r.session.GetUntracked() != nil || r.disabled(key) {
		return false
	}
	boxes := core.Untracked(r.cx, r.settle.Get)
	return r.commit(boxes, key, handle, r.resolve(key, handle, boxes[key], d, false, 0), ReasonImperative)
}

// Resolve returns key's box with handle moved by d within the box's
// limits, as ResizeBy would set it, without changing anything: the range
// a handle can reach, for its accessibility value.
func (r *Resize[K]) Resolve(key K, handle ResizeHandle, d core.Point) core.Bounds {
	boxes := core.Untracked(r.cx, r.settle.Get)
	return r.resolve(key, handle, boxes[key], d, false, 0)
}

// Bind makes v the handle of key's box: a pointer dragging it, and the
// arrow keys while it has the focus, change the box. v becomes a focus
// stop unless it sets Focusable, and shows the "dragging" data state while
// dragged. Other handlers of v still run.
func (r *Resize[K]) Bind(v core.View, key K, handle ResizeHandle) core.View {
	if v.Focusable == nil {
		v.Focusable = func() bool { return true }
	}
	v = r.drag.Bind(v, resizeTag[K]{key, handle})
	own := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if r.key(key, handle, ev) {
			return true
		}
		return own != nil && own(ev)
	}
	return sortStates(v, func() bool { h, ok := r.Active(key); return ok && h == handle })
}

func (r *Resize[K]) disabled(key K) bool {
	return r.opts.Disabled != nil && r.opts.Disabled(key)
}

func (r *Resize[K]) end() {
	r.session.Set(nil)
	r.draft.Set(core.Bounds{})
}

// follow sizes the box being dragged after ev.
func (r *Resize[K]) follow(ev DragEvent) {
	s := r.session.GetUntracked()
	if s == nil {
		return
	}
	d := scalePoint(ev.Offset, scaleOf(r.cx, r.opts.Scale))
	keep := 0.0
	if s.handle.corner() && s.start.Size.Height > 0 && core.Untracked(r.cx, func() bool { return core.KeyHeld(r.cx, "shift") }) {
		keep = float64(s.start.Size.Width / s.start.Size.Height)
	}
	r.draft.Set(r.resolve(s.key, s.handle, s.start, d, true, keep))
}

func (r *Resize[K]) commit(boxes map[K]core.Bounds, key K, handle ResizeHandle, box core.Bounds, reason Reason) bool {
	before := boxes[key]
	if box == before {
		if reason != ReasonImperative {
			r.announce(key, handle, box, false)
		}
		return false
	}
	after := maps.Clone(boxes)
	if after == nil {
		after = map[K]core.Bounds{}
	}
	after[key] = box
	if r.own != nil {
		r.own.Set(after)
	} else {
		r.settle.Set(after)
	}
	if reason != ReasonImperative {
		r.announce(key, handle, box, false)
	}
	if r.opts.OnChange != nil {
		r.opts.OnChange(ResizeChange[K]{Key: key, Before: before, Box: box, Handle: handle, Reason: reason})
	}
	return true
}

func (r *Resize[K]) announce(key K, handle ResizeHandle, box core.Bounds, canceled bool) {
	Announce(r.cx, r.opts.Message(ResizeStep[K]{Key: key, Label: r.opts.Label(key), Box: box, Handle: handle, Canceled: canceled}), Assertive)
}

// key moves handle's edges for an arrow key.
func (r *Resize[K]) key(key K, handle ResizeHandle, ev core.KeyEvent) bool {
	m := ev.Modifiers
	if m.Control || m.Alt || m.Platform || r.session.GetUntracked() != nil || r.disabled(key) {
		return false
	}
	step := r.opts.Step
	if m.Shift {
		step = r.opts.LargeStep
	}
	l, t, rt, b := handle.edges()
	var d core.Point
	switch ev.Key {
	case "left", "right":
		if !l && !rt {
			return false
		}
		d.X = step
		if ev.Key == "left" {
			d.X = -step
		}
	case "up", "down":
		if !t && !b {
			return false
		}
		d.Y = step
		if ev.Key == "up" {
			d.Y = -step
		}
	default:
		return false
	}
	boxes := core.Untracked(r.cx, r.settle.Get)
	reason := ReasonResizeKey
	if handle == ResizeMove {
		reason = ReasonMoveKey
	}
	r.commit(boxes, key, handle, r.resolve(key, handle, boxes[key], d, false, 0), reason)
	return true
}

// limits returns key's size limits and bounds.
func (r *Resize[K]) limits(key K) (lo, hi core.Size, area core.Bounds, bounded bool) {
	lo = core.Size{Width: 1, Height: 1}
	if r.opts.Min != nil {
		m := r.opts.Min(key)
		lo = core.Size{Width: max(m.Width, 1), Height: max(m.Height, 1)}
	}
	inf := core.Points(math.Inf(1))
	hi = core.Size{Width: inf, Height: inf}
	if r.opts.Max != nil {
		m := r.opts.Max(key)
		if m.Width > 0 {
			hi.Width = max(m.Width, lo.Width)
		}
		if m.Height > 0 {
			hi.Height = max(m.Height, lo.Height)
		}
	}
	if r.opts.Bounds != nil {
		area, bounded = r.opts.Bounds(key)
	}
	return lo, hi, area, bounded
}

// resolve returns start with handle moved by d, within key's limits:
// snapped to the grid when snap, at ratio keep when the box has no Aspect
// and keep is positive.
func (r *Resize[K]) resolve(key K, handle ResizeHandle, start core.Bounds, d core.Point, snap bool, keep float64) core.Bounds {
	lo, hi, area, bounded := r.limits(key)
	inf := core.Points(math.Inf(1))
	minX, minY, maxX, maxY := -inf, -inf, inf, inf
	if bounded {
		minX, minY = area.Origin.X, area.Origin.Y
		maxX, maxY = minX+area.Size.Width, minY+area.Size.Height
	}
	step := core.Points(0)
	if snap {
		step = r.opts.Step
	}
	l, t := start.Origin.X, start.Origin.Y
	rt, b := l+start.Size.Width, t+start.Size.Height
	if handle == ResizeMove {
		w, h := start.Size.Width, start.Size.Height
		x := clampPoints(snapTo(l+d.X, step), minX, maxX-w)
		y := clampPoints(snapTo(t+d.Y, step), minY, maxY-h)
		return core.Bounds{Origin: core.Point{X: x, Y: y}, Size: start.Size}
	}
	ml, mt, mr, mb := handle.edges()
	if ml {
		l = clampPoints(snapTo(l+d.X, step), max(minX, rt-hi.Width), rt-lo.Width)
	}
	if mr {
		rt = clampPoints(snapTo(rt+d.X, step), l+lo.Width, min(maxX, l+hi.Width))
	}
	if mt {
		t = clampPoints(snapTo(t+d.Y, step), max(minY, b-hi.Height), b-lo.Height)
	}
	if mb {
		b = clampPoints(snapTo(b+d.Y, step), t+lo.Height, min(maxY, t+hi.Height))
	}
	ratio := keep
	if r.opts.Aspect != nil {
		if a := r.opts.Aspect(key); a > 0 {
			ratio = a
		}
	}
	if ratio <= 0 {
		return core.Bounds{Origin: core.Point{X: l, Y: t}, Size: core.Size{Width: rt - l, Height: b - t}}
	}
	a := core.Points(ratio)
	w, h := rt-l, b-t
	// The width the box may take at the ratio: within the size limits and,
	// from the edges that stay, inside the bounds.
	wLo := max(lo.Width, lo.Height*a)
	wHi := min(hi.Width, hi.Height*a)
	cx := start.Origin.X + start.Size.Width/2
	cy := start.Origin.Y + start.Size.Height/2
	switch {
	case handle.corner():
		if abs(d.X) < abs(d.Y)*a {
			w = h * a
		}
		if ml {
			wHi = min(wHi, rt-minX)
		} else {
			wHi = min(wHi, maxX-l)
		}
		if mt {
			wHi = min(wHi, (b-minY)*a)
		} else {
			wHi = min(wHi, (maxY-t)*a)
		}
	case ml || mr:
		wHi = min(wHi, 2*min(cy-minY, maxY-cy)*a)
		if ml {
			wHi = min(wHi, start.Origin.X+start.Size.Width-minX)
		} else {
			wHi = min(wHi, maxX-start.Origin.X)
		}
	default:
		w = h * a
		wHi = min(wHi, 2*min(cx-minX, maxX-cx))
		if mt {
			wHi = min(wHi, (start.Origin.Y+start.Size.Height-minY)*a)
		} else {
			wHi = min(wHi, (maxY-start.Origin.Y)*a)
		}
	}
	w = clampPoints(w, wLo, max(wLo, wHi))
	h = w / a
	switch {
	case handle.corner():
		if ml {
			l = start.Origin.X + start.Size.Width - w
		} else {
			l = start.Origin.X
		}
		if mt {
			t = start.Origin.Y + start.Size.Height - h
		} else {
			t = start.Origin.Y
		}
	case ml || mr:
		if ml {
			l = start.Origin.X + start.Size.Width - w
		} else {
			l = start.Origin.X
		}
		t = cy - h/2
	default:
		l = cx - w/2
		if mt {
			t = start.Origin.Y + start.Size.Height - h
		} else {
			t = start.Origin.Y
		}
	}
	return core.Bounds{Origin: core.Point{X: l, Y: t}, Size: core.Size{Width: w, Height: h}}
}
