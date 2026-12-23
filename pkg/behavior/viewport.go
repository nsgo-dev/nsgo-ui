package behavior

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// ReasonPinch is a two-finger pinch, or a touchpad's, zooming a
// Viewport; ReasonZoomKey is +, − or 0 zooming it.
var (
	ReasonPinch   = NewReason("pinch")
	ReasonZoomKey = NewReason("zoomKey")
)

const (
	defaultMinZoom      = 0.1
	defaultMaxZoom      = 4
	defaultZoomStep     = 1.25
	defaultPanStep      = core.Points(40)
	defaultRevealMargin = core.Points(16)
	// wheelZoomPoints is how far a wheel turned with Control or Command
	// moves to double or halve the zoom.
	wheelZoomPoints = 200
	// coastStop is the speed, in points a second, below which a fling
	// stops.
	coastStop = 8
)

// ViewportValue is how a canvas shows in its frame: the canvas origin
// sits at X and Y, in frame points, and a canvas unit takes Zoom points.
type ViewportValue struct {
	X, Y core.Points
	Zoom float64
}

// ViewportOptions configures a Viewport.
type ViewportOptions struct {
	// Value makes the viewport controlled; OnChange must store it.
	Value func() ViewportValue
	// Default is the initial viewport when Value is nil; a zero Zoom is 1.
	Default ViewportValue
	// OnChange runs for each change, through a gesture too, for
	// ReasonWheel, ReasonDrag, ReasonPinch, ReasonZoomKey, ReasonKeyboard
	// (the arrows on the frame), ReasonFocus (a focused node brought into
	// view) or the reason a call gives (ReasonImperative by default).
	OnChange func(v ViewportValue, reason Reason)
	// OnCommit runs once a gesture, with the fling after it, ends, and
	// after each key, wheel notch and call, with the viewport it left.
	OnCommit func(v ViewportValue, reason Reason)
	// MinZoom and MaxZoom limit the zoom; 0.1 and 4 when nil.
	MinZoom, MaxZoom func() float64
	// ZoomStep is how much + and − multiply or divide the zoom; 1.25
	// when not above 1.
	ZoomStep float64
	// PanStep is how far an arrow key pans while the frame itself has the
	// focus; 40 points when zero, ten times as far with Shift.
	PanStep core.Points
	// RevealMargin is the room Reveal, and a focused node coming into
	// view, keeps from the frame's edges; 16 points when zero.
	RevealMargin core.Points
	// NoInertia stops a pan or a pinch as the fingers lift, where it
	// coasts on by default.
	NoInertia bool
	// Message is what screen readers hear as the zoom changes; "Zoom
	// 150%" when nil.
	Message func(zoom float64) string
	// Disabled ignores gestures and keys while it returns true; calls
	// still move the viewport.
	Disabled func() bool
}

// Viewport pans and zooms a canvas inside a frame: the wheel pans, and
// zooms with Control or Command held; a pinch zooms around the fingers
// and pans with them (on touch screens and precision touchpads; mouse-only
// desktops zoom with Control/Command + wheel or +, − and 0); a drag on the
// frame's empty space pans; on the focused frame +, − and 0 zoom in, out
// and to 100%, announced, and the arrows pan. A pan or a pinch coasts on
// after the fingers lift.
// Fit, Reveal, ZoomBy, ZoomTo and PanBy move it from code, and ToCanvas
// and ToScreen convert between frame points and canvas units. A node
// bound with BindNode comes into view as it takes the focus.
//
// Bind the frame, which should clip its content, and place each node
// with Place, so the canvas is laid out in frame points, or read Value to
// draw it.
type Viewport struct {
	cx    *core.Scope
	opts  ViewportOptions
	own   *core.Signal[ViewportValue]
	frame *core.Ref
	size  *core.Signal[core.Size]

	// gesture is the reason of the gesture under way, 0 when none; start
	// is the viewport it started from and anchor the canvas point under
	// the fingers then.
	gesture Reason
	start   ViewportValue
	anchor  core.Point
	moved   bool

	// coast is the fling after a gesture: velocity in frame points a
	// second, zoom in log2 units a second, around at.
	coastStop func()
	coastVel  core.Point
	coastZoom float64
	coastAt   core.Point
	coastLast time.Time
	coastWhy  Reason

	// lastZoom is the zoom last committed, so a new one is announced.
	lastZoom float64
}

// NewViewport creates a Viewport owned by cx.
func NewViewport(cx *core.Scope, opts ViewportOptions) *Viewport {
	if opts.ZoomStep <= 1 {
		opts.ZoomStep = defaultZoomStep
	}
	if opts.PanStep <= 0 {
		opts.PanStep = defaultPanStep
	}
	if opts.RevealMargin <= 0 {
		opts.RevealMargin = defaultRevealMargin
	}
	v := &Viewport{cx: cx, opts: opts, frame: new(core.Ref), size: core.NewSignal(cx, core.Size{})}
	if opts.Value == nil {
		d := opts.Default
		if d.Zoom <= 0 {
			d.Zoom = 1
		}
		v.own = core.NewSignal(cx, d)
	}
	v.lastZoom = v.peek().Zoom
	cx.Cleanup(func() {
		if v.coastStop != nil {
			v.coastStop()
			v.coastStop = nil
		}
	})
	return v
}

// Value returns the viewport. Tracked.
func (v *Viewport) Value() ViewportValue {
	var val ViewportValue
	if v.own != nil {
		val = v.own.Get()
	} else {
		val = v.opts.Value()
	}
	if val.Zoom <= 0 || math.IsNaN(val.Zoom) || math.IsInf(val.Zoom, 0) {
		val.Zoom = 1
	}
	return val
}

func (v *Viewport) peek() ViewportValue { return core.Untracked(v.cx, v.Value) }

// Zoom returns the zoom. Tracked.
func (v *Viewport) Zoom() float64 { return v.Value().Zoom }

// Size returns the frame's size, as its last layout left it. Tracked.
func (v *Viewport) Size() core.Size {
	if s := v.size.Get(); s != (core.Size{}) {
		return s
	}
	if b, ok := v.frame.Bounds(); ok {
		return b.Size
	}
	return core.Size{}
}

// Moving reports whether a gesture, or the fling after it, is moving the
// viewport. Tracked only through Value.
func (v *Viewport) Moving() bool { return v.gesture != 0 || v.coastStop != nil }

func (v *Viewport) zoomLimits() (lo, hi float64) {
	lo, hi = defaultMinZoom, defaultMaxZoom
	if v.opts.MinZoom != nil {
		lo = core.Untracked(v.cx, v.opts.MinZoom)
	}
	if v.opts.MaxZoom != nil {
		hi = core.Untracked(v.cx, v.opts.MaxZoom)
	}
	if lo <= 0 {
		lo = defaultMinZoom
	}
	if hi < lo {
		hi = lo
	}
	return lo, hi
}

func (v *Viewport) clampZoom(z float64) float64 {
	lo, hi := v.zoomLimits()
	return max(lo, min(z, hi))
}

// ToCanvas converts p, a point in the frame, to canvas units.
func (v *Viewport) ToCanvas(p core.Point) core.Point { return toCanvas(v.Value(), p) }

// ToScreen converts p, a point of the canvas, to frame points.
func (v *Viewport) ToScreen(p core.Point) core.Point { return toScreen(v.Value(), p) }

func toCanvas(val ViewportValue, p core.Point) core.Point {
	return core.Point{X: core.Points(float64(p.X-val.X) / val.Zoom), Y: core.Points(float64(p.Y-val.Y) / val.Zoom)}
}

func toScreen(val ViewportValue, p core.Point) core.Point {
	return core.Point{X: val.X + core.Points(float64(p.X)*val.Zoom), Y: val.Y + core.Points(float64(p.Y)*val.Zoom)}
}

// Visible returns the part of the canvas the frame shows, in canvas
// units. Tracked.
func (v *Viewport) Visible() core.Bounds {
	val, size := v.Value(), v.Size()
	o := toCanvas(val, core.Point{})
	return core.Bounds{Origin: o, Size: core.Size{
		Width:  core.Points(float64(size.Width) / val.Zoom),
		Height: core.Points(float64(size.Height) / val.Zoom),
	}}
}

// Rect converts r, a rectangle of the canvas, to frame points. Tracked.
func (v *Viewport) Rect(r core.Bounds) core.Bounds {
	val := v.Value()
	return core.Bounds{Origin: toScreen(val, r.Origin), Size: core.Size{
		Width:  core.Points(float64(r.Size.Width) * val.Zoom),
		Height: core.Points(float64(r.Size.Height) * val.Zoom),
	}}
}

// Place returns the style that lays out a node whose box on the canvas is
// r: absolute in the frame, moved and sized by the viewport. Tracked.
func (v *Viewport) Place(r core.Bounds) core.Style {
	s := v.Rect(r)
	return core.Style{
		Position: core.Absolute,
		Left:     core.Pt(s.Origin.X), Top: core.Pt(s.Origin.Y),
		Width: core.Pt(s.Size.Width), Height: core.Pt(s.Size.Height),
	}
}

// Set changes the viewport to val, its zoom kept within the limits, for
// reason (ReasonImperative when zero), and commits it. It reports whether
// the viewport changed.
func (v *Viewport) Set(val ViewportValue, reason Reason) bool {
	if reason == 0 {
		reason = ReasonImperative
	}
	v.stopCoast()
	changed := v.change(val, reason)
	if changed {
		v.commit(reason)
	}
	return changed
}

// PanBy moves the canvas by dx and dy frame points, as ReasonImperative.
func (v *Viewport) PanBy(dx, dy core.Points) bool {
	val := v.peek()
	val.X += dx
	val.Y += dy
	return v.Set(val, ReasonImperative)
}

// ZoomBy multiplies the zoom by factor around the frame's middle, as
// ReasonImperative.
func (v *Viewport) ZoomBy(factor float64) bool {
	return v.ZoomAt(v.peek().Zoom*factor, v.middle(), ReasonImperative)
}

// ZoomTo sets the zoom to zoom around the frame's middle, as
// ReasonImperative.
func (v *Viewport) ZoomTo(zoom float64) bool {
	return v.ZoomAt(zoom, v.middle(), ReasonImperative)
}

// ZoomAt sets the zoom to zoom keeping the canvas point under at, a point
// in the frame, where it is, for reason (ReasonImperative when zero).
func (v *Viewport) ZoomAt(zoom float64, at core.Point, reason Reason) bool {
	if zoom <= 0 || math.IsNaN(zoom) || math.IsInf(zoom, 0) {
		return false
	}
	return v.Set(zoomAround(v.peek(), v.clampZoom(zoom), at), reason)
}

func zoomAround(val ViewportValue, zoom float64, at core.Point) ViewportValue {
	c := toCanvas(val, at)
	return ViewportValue{X: at.X - core.Points(float64(c.X)*zoom), Y: at.Y - core.Points(float64(c.Y)*zoom), Zoom: zoom}
}

func (v *Viewport) middle() core.Point {
	s := core.Untracked(v.cx, v.Size)
	return core.Point{X: s.Width / 2, Y: s.Height / 2}
}

// FitOptions configures Viewport.Fit.
type FitOptions struct {
	// Padding is the room kept around the rectangle, in frame points.
	Padding core.Points
	// MaxZoom keeps a small rectangle from being zoomed past it; the
	// viewport's own limit when zero.
	MaxZoom float64
	// Reason is the change's reason; ReasonImperative when zero.
	Reason Reason
}

// Fit zooms and pans so r, a rectangle of the canvas, shows whole in the
// middle of the frame. It does nothing before the frame is laid out.
func (v *Viewport) Fit(r core.Bounds, opts FitOptions) bool {
	size := core.Untracked(v.cx, v.Size)
	w, h := float64(size.Width-2*opts.Padding), float64(size.Height-2*opts.Padding)
	if w <= 0 || h <= 0 {
		return false
	}
	zoom := math.Inf(1)
	if r.Size.Width > 0 {
		zoom = w / float64(r.Size.Width)
	}
	if r.Size.Height > 0 {
		zoom = min(zoom, h/float64(r.Size.Height))
	}
	if math.IsInf(zoom, 0) {
		zoom = v.peek().Zoom
	}
	if opts.MaxZoom > 0 {
		zoom = min(zoom, opts.MaxZoom)
	}
	zoom = v.clampZoom(zoom)
	cx, cy := float64(r.Origin.X)+float64(r.Size.Width)/2, float64(r.Origin.Y)+float64(r.Size.Height)/2
	val := ViewportValue{
		X:    size.Width/2 - core.Points(cx*zoom),
		Y:    size.Height/2 - core.Points(cy*zoom),
		Zoom: zoom,
	}
	return v.Set(val, opts.Reason)
}

// Reveal pans the least it takes to bring r, a rectangle of the canvas,
// into view with RevealMargin around it, for reason (ReasonImperative
// when zero), keeping the zoom; a rectangle larger than the frame shows
// its top left. It reports whether the viewport moved.
func (v *Viewport) Reveal(r core.Bounds, reason Reason) bool {
	size := core.Untracked(v.cx, v.Size)
	if size.Width <= 0 || size.Height <= 0 {
		return false
	}
	val := v.peek()
	s := core.Bounds{Origin: toScreen(val, r.Origin), Size: core.Size{
		Width: core.Points(float64(r.Size.Width) * val.Zoom), Height: core.Points(float64(r.Size.Height) * val.Zoom),
	}}
	m := v.opts.RevealMargin
	m = min(m, max(0, (size.Width-s.Size.Width)/2), max(0, (size.Height-s.Size.Height)/2))
	val.X += revealShift(s.Origin.X, s.Size.Width, size.Width, m)
	val.Y += revealShift(s.Origin.Y, s.Size.Height, size.Height, m)
	return v.Set(val, reason)
}

// revealShift is how far to move a span at pos of length n into a view of
// length view with margin m around it.
func revealShift(pos, n, view, m core.Points) core.Points {
	switch {
	case pos < m || n > view-2*m:
		return m - pos
	case pos+n > view-m:
		return view - m - (pos + n)
	}
	return 0
}

func (v *Viewport) change(val ViewportValue, reason Reason) bool {
	val.Zoom = v.clampZoom(val.Zoom)
	if val == v.peek() {
		return false
	}
	if v.own != nil {
		v.own.Set(val)
	}
	if v.opts.OnChange != nil {
		v.opts.OnChange(val, reason)
	}
	return true
}

// commit reports the viewport for reason and announces a new zoom.
func (v *Viewport) commit(reason Reason) {
	val := v.peek()
	if v.opts.OnCommit != nil {
		v.opts.OnCommit(val, reason)
	}
	if v.lastZoom != val.Zoom {
		v.lastZoom = val.Zoom
		Announce(v.cx, v.message(val.Zoom), Polite)
	}
}

func (v *Viewport) message(zoom float64) string {
	if v.opts.Message != nil {
		return v.opts.Message(zoom)
	}
	return ZoomMessage(zoom)
}

// ZoomMessage is the default announcement of a Viewport's zoom: "Zoom
// 150%".
func ZoomMessage(zoom float64) string {
	return fmt.Sprintf("Zoom %d%%", int(math.Round(zoom*100)))
}

func (v *Viewport) disabled() bool {
	return v.opts.Disabled != nil && core.Untracked(v.cx, v.opts.Disabled)
}

// Bind makes v the frame: it takes the wheel, pinches, drags on its empty
// space and, while it has the focus, the zoom keys and the arrows. It
// becomes a focus stop unless it sets Focusable, and keeps its Ref and
// handlers.
func (v *Viewport) Bind(view core.View) core.View {
	if view.Ref != nil {
		v.frame = view.Ref
	}
	view.Ref = v.frame
	if view.Focusable == nil {
		view.Focusable = func() bool { return true }
	}
	if view.PanActivation == (core.PanActivation{}) {
		view.PanActivation = core.PanActivation{ActiveOffsetX: 3, ActiveOffsetY: 3}
	}
	layout := view.OnLayout
	view.OnLayout = func(b core.Bounds) {
		v.size.Set(b.Size)
		if layout != nil {
			layout(b)
		}
	}
	wheel := view.OnWheel
	view.OnWheel = func(ev core.WheelEvent) bool {
		if v.wheel(ev) {
			return true
		}
		return wheel != nil && wheel(ev)
	}
	pinch := view.OnPinch
	view.OnPinch = func(ev core.GestureEvent) {
		v.pinch(ev)
		if pinch != nil {
			pinch(ev)
		}
	}
	pan := view.OnPan
	view.OnPan = func(ev core.PanEvent) {
		v.pan(ev)
		if pan != nil {
			pan(ev)
		}
	}
	key := view.OnKeyDown
	view.OnKeyDown = func(ev core.KeyEvent) bool {
		if v.key(ev) {
			return true
		}
		return key != nil && key(ev)
	}
	return view
}

// BindNode makes v, a node on the canvas whose box rect returns in canvas
// units, come into view as it takes the focus (Reveal, for ReasonFocus).
// It keeps v's OnFocus.
func (v *Viewport) BindNode(view core.View, rect func() core.Bounds) core.View {
	focus := view.OnFocus
	view.OnFocus = func() {
		if rect != nil && v.gesture == 0 {
			v.Reveal(core.Untracked(v.cx, rect), ReasonFocus)
		}
		if focus != nil {
			focus()
		}
	}
	return view
}

// begin starts a gesture for reason, ending a fling and any other gesture
// first.
func (v *Viewport) begin(reason Reason, at core.Point) {
	v.stopCoast()
	if v.gesture != 0 && v.gesture != reason {
		v.end()
	}
	if v.gesture == 0 {
		v.gesture = reason
		v.start = v.peek()
		v.anchor = toCanvas(v.start, at)
		v.moved = false
	}
}

// end finishes the gesture under way, committing what it moved.
func (v *Viewport) end() {
	reason := v.gesture
	v.gesture = 0
	if v.moved {
		v.moved = false
		v.commit(reason)
	}
}

func (v *Viewport) step(val ViewportValue) {
	if v.change(val, v.gesture) {
		v.moved = true
	}
}

func (v *Viewport) wheel(ev core.WheelEvent) bool {
	if v.disabled() {
		return false
	}
	m := ev.Modifiers
	d := ev.Delta
	if m.Shift && d.X == 0 && !ev.Touchpad {
		d.X, d.Y = d.Y, 0
	}
	val := v.peek()
	if m.Control || m.Platform {
		zoom := v.clampZoom(val.Zoom * math.Exp2(-float64(d.Y)/wheelZoomPoints))
		v.begin(ReasonWheel, ev.Position)
		v.step(zoomAround(val, zoom, ev.Position))
	} else {
		v.begin(ReasonWheel, ev.Position)
		v.step(ViewportValue{X: val.X - d.X, Y: val.Y - d.Y, Zoom: val.Zoom})
	}
	// A wheel's notch is a step of its own; a touchpad's scroll ends as
	// its fingers, and the momentum after them, lift.
	if !ev.Touchpad || ev.Phase == core.GestureEnded || ev.Phase == core.GestureCancelled {
		v.end()
	}
	return true
}

func (v *Viewport) pinch(ev core.GestureEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if v.disabled() {
			return
		}
		v.begin(ReasonPinch, ev.Position)
	case core.GestureChanged, core.GestureEnded:
		if v.gesture != ReasonPinch {
			return
		}
		if ev.Value > 0 {
			zoom := v.clampZoom(v.start.Zoom * float64(ev.Value))
			// The canvas point the fingers began on stays under them.
			v.step(ViewportValue{
				X:    ev.Position.X - core.Points(float64(v.anchor.X)*zoom),
				Y:    ev.Position.Y - core.Points(float64(v.anchor.Y)*zoom),
				Zoom: zoom,
			})
		}
		if ev.Phase == core.GestureEnded {
			rate := 0.0
			if ev.Value > 0 {
				rate = float64(ev.Velocity) / float64(ev.Value) / math.Ln2
			}
			v.fling(core.Point{}, rate, ev.Position)
		}
	case core.GestureCancelled:
		if v.gesture == ReasonPinch {
			v.end()
		}
	}
}

func (v *Viewport) pan(ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if v.disabled() {
			return
		}
		v.begin(ReasonDrag, ev.Position)
		v.step(ViewportValue{X: v.start.X + ev.Translation.X, Y: v.start.Y + ev.Translation.Y, Zoom: v.start.Zoom})
	case core.GestureChanged, core.GestureEnded:
		if v.gesture != ReasonDrag {
			return
		}
		v.step(ViewportValue{X: v.start.X + ev.Translation.X, Y: v.start.Y + ev.Translation.Y, Zoom: v.start.Zoom})
		if ev.Phase == core.GestureEnded {
			v.fling(ev.Velocity, 0, ev.Position)
		}
	case core.GestureCancelled:
		if v.gesture == ReasonDrag {
			v.end()
		}
	}
}

// fling ends the gesture, letting it coast at vel (frame points a
// second) and zoom (log2 a second) around at, unless NoInertia or the
// user asks for reduced motion.
func (v *Viewport) fling(vel core.Point, zoom float64, at core.Point) {
	reason := v.gesture
	if v.opts.NoInertia || core.Untracked(v.cx, v.cx.Env().ReduceMotion) ||
		math.Hypot(float64(vel.X), float64(vel.Y)) < coastStop && math.Abs(zoom) < 0.05 {
		v.end()
		return
	}
	v.coastVel, v.coastZoom, v.coastAt, v.coastWhy = vel, zoom, at, reason
	v.coastLast = time.Time{}
	var frame func(now time.Time)
	frame = func(now time.Time) {
		v.coastStop = nil
		if !v.coastLast.IsZero() {
			if !v.coastStep(now.Sub(v.coastLast)) {
				v.finishCoast()
				return
			}
		}
		v.coastLast = now
		v.coastStop = v.cx.RequestAnimationFrame(frame)
	}
	v.coastStop = v.cx.RequestAnimationFrame(frame)
}

// coastStep moves the fling on by dt and reports whether it goes on.
func (v *Viewport) coastStep(dt time.Duration) bool {
	ms := float64(dt) / float64(time.Millisecond)
	if ms <= 0 {
		return true
	}
	decay := math.Pow(DecelerationNormal, ms)
	// The distance covered while the speed decays from v to v*decay.
	k := (1 - decay) / (1 - DecelerationNormal) / 1000
	val := v.peek()
	val.X += core.Points(float64(v.coastVel.X) * k)
	val.Y += core.Points(float64(v.coastVel.Y) * k)
	if v.coastZoom != 0 {
		zoom := v.clampZoom(val.Zoom * math.Exp2(v.coastZoom*k))
		if zoom == val.Zoom {
			v.coastZoom = 0
		}
		val = zoomAround(val, zoom, v.coastAt)
		val.X += core.Points(float64(v.coastVel.X) * k)
		val.Y += core.Points(float64(v.coastVel.Y) * k)
	}
	v.coastVel = core.Point{X: core.Points(float64(v.coastVel.X) * decay), Y: core.Points(float64(v.coastVel.Y) * decay)}
	v.coastZoom *= decay
	if !v.change(val, v.coastWhy) {
		return false
	}
	v.moved = true
	return math.Hypot(float64(v.coastVel.X), float64(v.coastVel.Y)) >= coastStop || math.Abs(v.coastZoom) >= 0.05
}

func (v *Viewport) finishCoast() {
	v.coastVel, v.coastZoom = core.Point{}, 0
	v.end()
}

// stopCoast ends a fling, committing where it stopped.
func (v *Viewport) stopCoast() {
	if v.coastStop != nil {
		v.coastStop()
		v.coastStop = nil
		v.finishCoast()
	}
}

func (v *Viewport) key(ev core.KeyEvent) bool {
	if v.disabled() {
		return false
	}
	m := ev.Modifiers
	if m.Control || m.Alt || m.Platform {
		return false
	}
	val := v.peek()
	switch ev.Key {
	case "=", "+", "plus", "add":
		return v.zoomKey(val.Zoom * v.opts.ZoomStep)
	case "-", "minus", "subtract":
		return v.zoomKey(val.Zoom / v.opts.ZoomStep)
	case "0":
		return v.zoomKey(1)
	}
	step := v.opts.PanStep
	if m.Shift {
		step *= 10
	}
	switch ev.Key {
	case "left":
		val.X += step
	case "right":
		val.X -= step
	case "up":
		val.Y += step
	case "down":
		val.Y -= step
	default:
		return false
	}
	v.Set(val, ReasonKeyboard)
	return true
}

// zoomKey zooms to zoom around the middle for a zoom key; at a limit it
// still announces the zoom, so the key is heard.
func (v *Viewport) zoomKey(zoom float64) bool {
	if !v.ZoomAt(zoom, v.middle(), ReasonZoomKey) {
		Announce(v.cx, v.message(v.peek().Zoom), Polite)
	}
	return true
}
