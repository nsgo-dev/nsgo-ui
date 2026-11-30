package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// defaultDragThreshold is how far a pointer moves before a Drag starts.
const defaultDragThreshold core.Points = 3

// DragEvent is a step of a Drag, in surface points.
type DragEvent struct {
	// Tag is what the dragged view was bound with.
	Tag any
	// Origin is the dragged view's box as the drag started.
	Origin core.Bounds
	// Start is where the pointer went down and At where it is now; Offset
	// is how far it moved since it went down, Delta since the previous
	// event.
	Start, At, Offset, Delta core.Point
	// Velocity is the pointer's speed in points per second.
	Velocity core.Point
	// Reason is ReasonDrag, or for OnCancel what canceled it:
	// ReasonEscapeKey, ReasonDrag when the platform took the pointer, or
	// the reason passed to Cancel.
	Reason Reason
}

// DragOptions configures a Drag.
type DragOptions struct {
	// Threshold is how far the pointer moves before the drag starts; 3
	// points when zero.
	Threshold core.Points
	// Disabled blocks starting a drag while it returns true.
	Disabled func() bool
	// CanStart reports whether a pointer may drag the view bound with
	// tag; every bound view may when nil.
	CanStart func(tag any) bool
	// OnStart runs once the pointer has moved past Threshold.
	OnStart func(DragEvent)
	// OnMove runs at most once a display frame with where the pointer is
	// then; Delta adds up the moves since the previous call.
	OnMove func(DragEvent)
	// OnEnd runs as the pointer lifts, after an OnMove for any move not yet
	// reported.
	OnEnd func(DragEvent)
	// OnCancel runs when the drag ends without OnEnd: Escape, the platform
	// canceling the pointer, Cancel, or the owner going away mid drag
	// (without a call).
	OnCancel func(DragEvent)
}

// Drag follows a pointer dragging bound views: it starts past Threshold,
// reports moves merged to one a display frame, ends as the pointer lifts
// and is canceled by Escape. It only reports: what moves, and where, is up
// to OnStart, OnMove and OnEnd. Reorder, TreeReorder, Transfer and
// DragDrop are built on it, and DragPreview shows a copy of what it drags.
type Drag struct {
	cx       *core.Scope
	opts     DragOptions
	active   *core.Signal[bool]
	tag      *core.Signal[any]
	offset   *core.Signal[core.Point]
	origin   core.Bounds
	start    core.Point
	at       core.Point
	vel      core.Point
	reported core.Point
	pending  bool
	stop     func()
}

// NewDrag creates a Drag owned by cx; a drag in progress ends without a
// call when cx is cleaned up.
func NewDrag(cx *core.Scope, opts DragOptions) *Drag {
	if opts.Threshold <= 0 {
		opts.Threshold = defaultDragThreshold
	}
	d := &Drag{
		cx:     cx,
		opts:   opts,
		active: core.NewSignal(cx, false),
		tag:    core.NewSignalFunc[any](cx, nil, func(a, b any) bool { return a == b }),
		offset: core.NewSignal(cx, core.Point{}),
	}
	cx.Cleanup(d.stopFrame)
	return d
}

// Dragging reports whether a pointer is dragging, tracked inside reactive
// computations.
func (d *Drag) Dragging() bool { return d.active.Get() }

// Tag returns the tag of the view being dragged, nil when none is.
// Tracked.
func (d *Drag) Tag() any { return d.tag.Get() }

// Offset returns how far the pointer moved since it went down, as of the
// last reported move; zero when not dragging. Tracked.
func (d *Drag) Offset() core.Point { return d.offset.Get() }

// Origin returns the dragged view's box as the drag started.
func (d *Drag) Origin() core.Bounds { return d.origin }

// Position returns where the pointer is, in surface points, as of the last
// reported move.
func (d *Drag) Position() core.Point { return d.reported }

// Cancel ends the drag in progress, reporting OnCancel for reason
// (ReasonImperative when zero). It reports whether a drag was in progress.
func (d *Drag) Cancel(reason Reason) bool {
	if reason == 0 {
		reason = ReasonImperative
	}
	if !d.active.GetUntracked() {
		return false
	}
	ev := d.event(reason)
	d.reset()
	if d.opts.OnCancel != nil {
		d.opts.OnCancel(ev)
	}
	return true
}

// Bind makes a pointer dragging v start a drag tagged tag, and Escape
// while v has the focus cancel it. Other handlers of v still run.
func (d *Drag) Bind(v core.View, tag any) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	if v.PanActivation == (core.PanActivation{}) {
		t := d.opts.Threshold
		v.PanActivation = core.PanActivation{ActiveOffsetX: t, ActiveOffsetY: t}
	}
	pan := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		d.pan(ref, tag, ev)
		if pan != nil {
			pan(ev)
		}
	}
	key := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if ev.Key == "escape" && d.Cancel(ReasonEscapeKey) {
			return true
		}
		return key != nil && key(ev)
	}
	return v
}

// Keys returns a node that binds Escape to cancel a drag wherever the
// focus is. Render it once near the bound views.
func (d *Drag) Keys() core.Node {
	return core.Show{
		When: d.active.Get,
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, func() { d.Cancel(ReasonEscapeKey) })
			return nil
		},
	}
}

func (d *Drag) blocked(tag any) bool {
	return d.opts.Disabled != nil && core.Untracked(d.cx, d.opts.Disabled) ||
		d.opts.CanStart != nil && !d.opts.CanStart(tag)
}

func (d *Drag) event(reason Reason) DragEvent {
	return DragEvent{
		Tag:      d.tag.GetUntracked(),
		Origin:   d.origin,
		Start:    d.start,
		At:       d.at,
		Offset:   core.Point{X: d.at.X - d.start.X, Y: d.at.Y - d.start.Y},
		Delta:    core.Point{X: d.at.X - d.reported.X, Y: d.at.Y - d.reported.Y},
		Velocity: d.vel,
		Reason:   reason,
	}
}

func (d *Drag) pan(ref *core.Ref, tag any, ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if d.active.GetUntracked() || d.blocked(tag) {
			return
		}
		d.start = core.Point{X: ev.PagePosition.X - ev.Translation.X, Y: ev.PagePosition.Y - ev.Translation.Y}
		d.at, d.reported, d.vel = ev.PagePosition, d.start, ev.Velocity
		d.origin, _ = ref.Bounds()
		d.tag.Set(tag)
		d.active.Set(true)
		ev := d.event(ReasonDrag)
		d.reported = d.at
		d.offset.Set(ev.Offset)
		if d.opts.OnStart != nil {
			d.opts.OnStart(ev)
		}
	case core.GestureChanged:
		if !d.active.GetUntracked() || d.tag.GetUntracked() != tag {
			return
		}
		d.at, d.vel = ev.PagePosition, ev.Velocity
		if !d.pending {
			d.pending = true
			d.stop = d.cx.RequestAnimationFrame(func(time.Time) { d.stop = nil; d.flush() })
		}
	case core.GestureEnded:
		if !d.active.GetUntracked() || d.tag.GetUntracked() != tag {
			return
		}
		d.at, d.vel = ev.PagePosition, ev.Velocity
		d.stopFrame()
		d.flush()
		if !d.active.GetUntracked() {
			return // OnMove canceled it
		}
		end := d.event(ReasonDrag)
		d.reset()
		if d.opts.OnEnd != nil {
			d.opts.OnEnd(end)
		}
	case core.GestureCancelled:
		if d.active.GetUntracked() && d.tag.GetUntracked() == tag {
			d.Cancel(ReasonDrag)
		}
	}
}

// flush reports the moves since the last OnMove.
func (d *Drag) flush() {
	d.pending = false
	if !d.active.GetUntracked() || d.at == d.reported {
		return
	}
	ev := d.event(ReasonDrag)
	d.reported = d.at
	d.offset.Set(ev.Offset)
	if d.opts.OnMove != nil {
		d.opts.OnMove(ev)
	}
}

func (d *Drag) stopFrame() {
	d.pending = false
	if d.stop != nil {
		d.stop()
		d.stop = nil
	}
}

func (d *Drag) reset() {
	d.stopFrame()
	d.active.Set(false)
	d.tag.Set(nil)
	d.offset.Set(core.Point{})
}
