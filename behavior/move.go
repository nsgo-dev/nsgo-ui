package behavior

import "github.com/nsgo-dev/nsgo/core"

const defaultMoveStep core.Points = 10

// MoveEvent is a step of a Move: how far the handle moved since the last
// step (Delta) and since it started (Offset), for Reason (ReasonDrag for a
// pointer, ReasonKeyboard for the arrow keys, ReasonEscapeKey when Escape puts a
// pointer move back).
type MoveEvent struct {
	Delta  core.Point
	Offset core.Point
	Reason Reason
}

// MoveOptions configures a Move.
type MoveOptions struct {
	// Axis restricts movement to AxisHorizontal or AxisVertical; AxisBoth
	// moves freely.
	Axis Axis
	// Step is how far an arrow key, or Alt with one, moves the handle; 10
	// points when zero.
	Step core.Points
	// LargeStep is how far Shift with an arrow key moves it; ten Steps when
	// zero.
	LargeStep core.Points
	// AltArrows leaves the plain arrow keys to the focus, as between the
	// nodes of a canvas: only Alt with an arrow key moves the handle.
	AltArrows bool
	// Scale is how many points on screen a unit of the handle's space
	// takes, as a canvas's zoom: pointer movement is divided by it, so
	// events report units. 1 when nil or not positive.
	Scale func() float64
	// Threshold is how far a pointer moves before a move starts; the
	// platform's pan slop (10 points) when zero.
	Threshold core.Points
	// Disabled blocks moving while it returns true.
	Disabled func() bool
	// OnStart runs as a pointer move or an arrow key starts moving.
	OnStart func(reason Reason)
	// OnMove runs for each step. A pointer reports its deltas; an arrow key
	// one Step.
	OnMove func(MoveEvent)
	// OnEnd runs as the pointer lifts, or after each arrow key's step, with
	// the total Offset of the move.
	OnEnd func(MoveEvent)
	// OnCancel runs when Escape ends a pointer move, or the platform cancels
	// it, with the Offset to undo.
	OnCancel func(MoveEvent)
}

// Move drags a handle, such as a splitter, a slider thumb or a node on a
// canvas, by pointer deltas, with the arrow keys (or Alt with them) as its
// keyboard equivalent while the handle has the focus. It reports movement
// only: the application moves what the handle controls. Left, Right, Up and
// Down move the same way in RTL layouts, as they are physical directions.
// MoveItems moves keyed items it holds the positions of.
type Move struct {
	cx     *core.Scope
	opts   MoveOptions
	moving *core.Signal[bool]
	offset *core.Signal[core.Point]
	last   core.Point
}

// NewMove creates a Move owned by cx; a pointer move in progress ends when cx
// is cleaned up.
func NewMove(cx *core.Scope, opts MoveOptions) *Move {
	if opts.Step <= 0 {
		opts.Step = defaultMoveStep
	}
	if opts.LargeStep <= 0 {
		opts.LargeStep = opts.Step * 10
	}
	return &Move{
		cx:     cx,
		opts:   opts,
		moving: core.NewSignal(cx, false),
		offset: core.NewSignal(cx, core.Point{}),
	}
}

// Moving reports whether a pointer is moving the handle, tracked inside
// reactive computations.
func (m *Move) Moving() bool { return m.moving.Get() }

// Offset returns how far the pointer has moved the handle since it started,
// tracked inside reactive computations.
func (m *Move) Offset() core.Point { return m.offset.Get() }

func (m *Move) disabled() bool {
	return m.opts.Disabled != nil && core.Untracked(m.cx, m.opts.Disabled)
}

// Bind makes v the handle: a pointer dragging it and the arrow keys while it
// has the focus move it. v becomes a focus stop unless it sets Focusable.
func (m *Move) Bind(v core.View) core.View {
	if t := m.opts.Threshold; t > 0 && v.PanActivation == (core.PanActivation{}) {
		v.PanActivation = core.PanActivation{ActiveOffsetX: t, ActiveOffsetY: t}
	}
	if v.Focusable == nil {
		v.Focusable = func() bool { return m.opts.Disabled == nil || !m.opts.Disabled() }
	}
	pan := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		m.pan(ev)
		if pan != nil {
			pan(ev)
		}
	}
	key := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if m.key(ev) {
			return true
		}
		return key != nil && key(ev)
	}
	return v
}

// Keys returns a node that binds Escape to cancel a pointer move. Render it
// once near the handle.
func (m *Move) Keys() core.Node {
	return core.Show{
		When: m.moving.Get,
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, func() { m.Cancel() })
			return nil
		},
	}
}

// Cancel ends a pointer move, reporting OnCancel with the offset to undo. It
// reports whether a move was active.
func (m *Move) Cancel() bool {
	if !m.moving.GetUntracked() {
		return false
	}
	off := m.offset.GetUntracked()
	m.reset()
	if m.opts.OnCancel != nil {
		m.opts.OnCancel(MoveEvent{Offset: off, Reason: ReasonEscapeKey})
	}
	return true
}

func (m *Move) reset() {
	m.moving.Set(false)
	m.offset.Set(core.Point{})
	m.last = core.Point{}
}

// constrain keeps p on the Move's axis.
func (m *Move) constrain(p core.Point) core.Point {
	switch m.opts.Axis {
	case AxisHorizontal:
		p.Y = 0
	case AxisVertical:
		p.X = 0
	}
	return p
}

func (m *Move) pan(ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if m.disabled() || m.moving.GetUntracked() {
			return
		}
		m.moving.Set(true)
		m.last = core.Point{}
		if m.opts.OnStart != nil {
			m.opts.OnStart(ReasonDrag)
		}
		m.step(ev.Translation)
	case core.GestureChanged, core.GestureEnded:
		if !m.moving.GetUntracked() {
			return
		}
		m.step(ev.Translation)
		if ev.Phase == core.GestureEnded {
			off := m.offset.GetUntracked()
			m.reset()
			if m.opts.OnEnd != nil {
				m.opts.OnEnd(MoveEvent{Offset: off, Reason: ReasonDrag})
			}
		}
	case core.GestureCancelled:
		m.Cancel()
	}
}

// scaled divides a pointer translation by the Scale.
func (m *Move) scaled(t core.Point) core.Point {
	return scalePoint(t, scaleOf(m.cx, m.opts.Scale))
}

// step reports the pointer translated to t from where it started.
func (m *Move) step(t core.Point) {
	t = m.constrain(m.scaled(t))
	delta := core.Point{X: t.X - m.last.X, Y: t.Y - m.last.Y}
	m.last = t
	m.offset.Set(t)
	if delta != (core.Point{}) && m.opts.OnMove != nil {
		m.opts.OnMove(MoveEvent{Delta: delta, Offset: t, Reason: ReasonDrag})
	}
}

func (m *Move) key(ev core.KeyEvent) bool {
	if m.moving.GetUntracked() {
		if ev.Key == "escape" {
			m.Cancel()
			return true
		}
		return false
	}
	mods := ev.Modifiers
	if mods.Control || mods.Platform || m.opts.AltArrows && !mods.Alt || m.disabled() {
		return false
	}
	step := m.opts.Step
	if mods.Shift {
		step = m.opts.LargeStep
	}
	var d core.Point
	switch ev.Key {
	case "left":
		d.X = -step
	case "right":
		d.X = step
	case "up":
		d.Y = -step
	case "down":
		d.Y = step
	default:
		return false
	}
	d = m.constrain(d)
	if d == (core.Point{}) {
		return false
	}
	if m.opts.OnStart != nil {
		m.opts.OnStart(ReasonKeyboard)
	}
	ev2 := MoveEvent{Delta: d, Offset: d, Reason: ReasonKeyboard}
	if m.opts.OnMove != nil {
		m.opts.OnMove(ev2)
	}
	if m.opts.OnEnd != nil {
		m.opts.OnEnd(MoveEvent{Offset: d, Reason: ReasonKeyboard})
	}
	return true
}
