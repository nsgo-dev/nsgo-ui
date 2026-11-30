package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	// defaultDragEdge is how close to a scroll view's edge a dragging
	// pointer starts scrolling it.
	defaultDragEdge core.Points = 32
	// defaultAutoScrollSpeed is how far an AutoScroll scrolls a display
	// frame with the pointer at the very edge.
	defaultAutoScrollSpeed core.Points = 12
)

// AutoScrollOptions configures an AutoScroll.
type AutoScrollOptions struct {
	// Scroll is the scroll view to scroll.
	Scroll *core.Ref
	// Axis limits scrolling to AxisVertical or AxisHorizontal; AxisBoth
	// scrolls along both.
	Axis Axis
	// Edge is the band inside Scroll's edges where a pointer scrolls it;
	// 32 points when zero.
	Edge core.Points
	// Speed is how far it scrolls a display frame with the pointer at the
	// very edge, less the farther into the band it is; 12 points when
	// zero.
	Speed core.Points
	// OnScroll runs after each frame that scrolled, once the content has
	// moved, so a drag aims again at what is now under the pointer.
	OnScroll func()
}

// AutoScroll scrolls a scroll view while a pointer is held near its
// edges, as while dragging something past what is in view, faster the
// nearer the edge. Follow it with the pointer's position; it scrolls a
// little each display frame until the pointer leaves the band, the content
// ends or Stop is called.
type AutoScroll struct {
	cx       *core.Scope
	opts     AutoScrollOptions
	at       core.Point
	on       bool
	stop     func()
	scrolled bool
}

// NewAutoScroll creates an AutoScroll owned by cx; it stops when cx is
// cleaned up.
func NewAutoScroll(cx *core.Scope, opts AutoScrollOptions) *AutoScroll {
	if opts.Edge <= 0 {
		opts.Edge = defaultDragEdge
	}
	if opts.Speed <= 0 {
		opts.Speed = defaultAutoScrollSpeed
	}
	a := &AutoScroll{cx: cx, opts: opts}
	cx.Cleanup(a.Stop)
	return a
}

// Follow tells the AutoScroll where the pointer is, in surface points,
// starting or stopping the scrolling.
func (a *AutoScroll) Follow(at core.Point) {
	a.at, a.on = at, true
	if a.velocity() == (core.Point{}) {
		a.halt()
		return
	}
	if a.stop == nil {
		a.stop = a.cx.RequestAnimationFrame(a.frame)
	}
}

// Stop stops scrolling until the next Follow.
func (a *AutoScroll) Stop() {
	a.on = false
	a.halt()
}

// Scrolling reports whether it is scrolling.
func (a *AutoScroll) Scrolling() bool { return a.stop != nil }

func (a *AutoScroll) halt() {
	if a.stop != nil {
		a.stop()
		a.stop = nil
	}
	a.scrolled = false
}

// along returns the scroll speed for a pointer at pos in a span from lo of
// length size: negative near the start, positive near the end.
func (a *AutoScroll) along(pos, lo, size core.Points) core.Points {
	edge := min(a.opts.Edge, size/2)
	if edge <= 0 {
		return 0
	}
	speed := func(depth core.Points) core.Points {
		return max(1, a.opts.Speed*min(1, depth/edge))
	}
	switch {
	case pos < lo+edge:
		return -speed(lo + edge - pos)
	case pos > lo+size-edge:
		return speed(pos - (lo + size - edge))
	}
	return 0
}

// velocity is how far to scroll this frame, before clamping.
func (a *AutoScroll) velocity() core.Point {
	if !a.on || a.opts.Scroll == nil {
		return core.Point{}
	}
	b, ok := a.opts.Scroll.Bounds()
	if !ok {
		return core.Point{}
	}
	var v core.Point
	if a.opts.Axis != AxisHorizontal {
		v.Y = a.along(a.at.Y, b.Origin.Y, b.Size.Height)
	}
	if a.opts.Axis != AxisVertical {
		v.X = a.along(a.at.X, b.Origin.X, b.Size.Width)
	}
	return v
}

func (a *AutoScroll) frame(time.Time) {
	a.stop = nil
	if a.scrolled && a.opts.OnScroll != nil {
		a.scrolled = false
		a.opts.OnScroll()
	}
	a.scrolled = false
	v := a.velocity()
	if v == (core.Point{}) {
		return
	}
	b, ok1 := a.opts.Scroll.Bounds()
	c, ok2 := a.opts.Scroll.ContentBounds()
	if !ok1 || !ok2 {
		return
	}
	off := core.Point{X: b.Origin.X - c.Origin.X, Y: b.Origin.Y - c.Origin.Y}
	limit := core.Point{X: max(0, c.Size.Width-b.Size.Width), Y: max(0, c.Size.Height-b.Size.Height)}
	to := core.Point{X: max(0, min(limit.X, off.X+v.X)), Y: max(0, min(limit.Y, off.Y+v.Y))}
	if to == off {
		return // at the end it scrolls toward
	}
	a.opts.Scroll.ScrollTo(to, false)
	a.scrolled = true
	a.stop = a.cx.RequestAnimationFrame(a.frame)
}
