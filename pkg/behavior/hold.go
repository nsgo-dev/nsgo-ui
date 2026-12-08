package behavior

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultHoldDelay                 = 500 * time.Millisecond
	defaultHoldTolerance core.Points = 10
)

// HoldInput is what pressed a Hold or a Repeat: a mouse, a finger or a
// key.
type HoldInput uint8

const (
	HoldMouse HoldInput = iota + 1
	HoldTouch
	HoldKeyboard
)

func (i HoldInput) String() string {
	switch i {
	case HoldMouse:
		return "mouse"
	case HoldTouch:
		return "touch"
	case HoldKeyboard:
		return "keyboard"
	}
	return ""
}

// HoldEvent is a press of a Hold: what pressed it, and for OnHold how
// many times it has fired, from 1.
type HoldEvent struct {
	Input HoldInput
	Count int
}

// HoldEnd is how a press of a Hold ended: Held once it fired at least
// once (Count times), Canceled when it ended without a release, for Reason
// (ReasonDrag for a pointer moving past the tolerance or a scroll taking
// the finger, ReasonEscapeKey, ReasonFocusOut, ReasonImperative for
// Cancel or Disabled).
type HoldEnd struct {
	Input    HoldInput
	Held     bool
	Canceled bool
	Count    int
	Reason   Reason
}

// HoldOptions configures a Hold.
type HoldOptions struct {
	// Delay is how long a press is held before OnHold runs; 500 ms when
	// zero.
	Delay time.Duration
	// Repeat runs OnHold again every Repeat while the press is held; once
	// when zero.
	Repeat time.Duration
	// Tolerance is how far a pointer may move before the hold, in points,
	// before the press is canceled; 10 when zero.
	Tolerance core.Points
	// NoKeys leaves Space and Enter to the view: a key press presses it
	// once instead of holding.
	NoKeys bool
	// Disabled refuses new presses and cancels one held while it returns
	// true.
	Disabled func() bool
	// OnPress runs as a press starts; returning false ignores it.
	OnPress func(HoldEvent) bool
	// OnHold runs once the press is held for Delay, then every Repeat;
	// returning false stops repeating.
	OnHold func(HoldEvent) bool
	// OnEnd runs once per press, however it ends.
	OnEnd func(HoldEnd)
}

// Hold is a press that does something once held, as a hold-to-confirm
// button or a long press, by mouse, finger, or Space or Enter while the
// view has the focus. Moving past Tolerance before the hold, a scroll
// taking the finger, Escape (which goes no further) and the focus leaving
// cancel it. A press that was held or canceled does not press the view;
// one released early does. Bound views show the "holding" data state while
// pressed and "held" once held.
type Hold struct {
	cx      *core.Scope
	opts    HoldOptions
	holding *core.Signal[bool]
	held    *core.Signal[bool]
	input   HoldInput
	count   int
	start   core.Point
	run     int
	stop    func() bool
	due     time.Time
	// finger is a touch that went down on the view, for the press down
	// it brings.
	finger bool
	// swallow skips the press that ends a held or canceled press.
	swallow bool
}

// NewHold creates a Hold owned by cx: a press in progress stops without a
// call when cx is cleaned up.
func NewHold(cx *core.Scope, opts HoldOptions) *Hold {
	if opts.Delay <= 0 {
		opts.Delay = defaultHoldDelay
	}
	if opts.Tolerance <= 0 {
		opts.Tolerance = defaultHoldTolerance
	}
	h := &Hold{cx: cx, opts: opts, holding: core.NewSignal(cx, false), held: core.NewSignal(cx, false)}
	if opts.Disabled != nil {
		cx.Effect(func() {
			if opts.Disabled() {
				cx.Untrack(func() { h.cancel(ReasonImperative) })
			}
		})
	}
	cx.Cleanup(h.halt)
	return h
}

// Holding reports whether a press is down, tracked inside reactive
// computations.
func (h *Hold) Holding() bool { return h.holding.Get() }

// Held reports whether the press down has been held past Delay. Tracked.
func (h *Hold) Held() bool { return h.held.Get() }

// Cancel ends the press in progress as canceled, for ReasonImperative. It
// reports whether one was.
func (h *Hold) Cancel() bool { return h.cancel(ReasonImperative) }

func (h *Hold) disabled() bool {
	return h.opts.Disabled != nil && core.Untracked(h.cx, h.opts.Disabled)
}

func (h *Hold) halt() {
	h.run++
	if h.stop != nil {
		stop := h.stop
		h.stop = nil
		stop()
	}
}

func (h *Hold) begin(input HoldInput, at core.Point) bool {
	if h.holding.GetUntracked() || h.cx.Disposed() || h.disabled() {
		return false
	}
	h.swallow = false
	if h.opts.OnPress != nil && !h.opts.OnPress(HoldEvent{Input: input}) {
		return false
	}
	h.input, h.count, h.start = input, 0, at
	h.holding.Set(true)
	h.halt()
	h.due = h.cx.Now()
	h.schedule(h.run, h.opts.Delay)
	return true
}

func (h *Hold) schedule(run int, d time.Duration) {
	now := h.cx.Now()
	if now.Sub(h.due) > d {
		h.due = now
	}
	h.due = h.due.Add(d)
	wait := max(h.due.Sub(now), 0)
	h.cx.Run(func() {
		h.stop = h.cx.AfterFunc(wait, func() {
			h.stop = nil
			if run != h.run || h.cx.Disposed() || !h.holding.GetUntracked() {
				return
			}
			h.fire(run)
		})
	})
}

func (h *Hold) fire(run int) {
	h.count++
	h.held.Set(true)
	more := true
	if h.opts.OnHold != nil {
		h.cx.Untrack(func() { more = h.opts.OnHold(HoldEvent{Input: h.input, Count: h.count}) })
	}
	if more && h.opts.Repeat > 0 && run == h.run && h.holding.GetUntracked() {
		h.schedule(run, h.opts.Repeat)
	}
}

// end finishes the press in progress: released, or canceled for reason.
func (h *Hold) end(canceled bool, reason Reason) bool {
	if !h.holding.GetUntracked() {
		return false
	}
	h.halt()
	ev := HoldEnd{Input: h.input, Held: h.held.GetUntracked(), Canceled: canceled, Count: h.count, Reason: reason}
	if !h.cx.Disposed() {
		h.holding.Set(false)
		h.held.Set(false)
	}
	h.swallow = ev.Held || canceled
	if h.opts.OnEnd != nil {
		h.opts.OnEnd(ev)
	}
	return true
}

func (h *Hold) cancel(reason Reason) bool { return h.end(true, reason) }

// moved cancels a pointer press that went past Tolerance before the hold.
func (h *Hold) moved(at core.Point) {
	if !h.holding.GetUntracked() || h.held.GetUntracked() || h.input == HoldKeyboard {
		return
	}
	if core.Points(math.Hypot(float64(at.X-h.start.X), float64(at.Y-h.start.Y))) > h.opts.Tolerance {
		h.cancel(ReasonDrag)
	}
}

// Bind makes v the held view, keeping its own handlers. Its OnPress runs
// for a press released before the hold, and, unless NoKeys, for a Space
// or Enter press released before it.
func (h *Hold) Bind(v core.View) core.View {
	press := v.OnPress
	touch := v.OnTouch
	v.OnTouch = func(ev core.TouchEvent) {
		h.touched(ev)
		if touch != nil {
			touch(ev)
		}
	}
	down := v.OnPressDown
	v.OnPressDown = func(ev core.PressEvent) {
		input := HoldMouse
		if h.finger {
			input = HoldTouch
		}
		// Space and Enter hold through the keys unless NoKeys leaves them
		// to the view. Keyboard marks the last input, so a finger after a
		// key carries it too.
		if h.finger || !ev.Keyboard || !h.opts.NoKeys {
			h.begin(input, ev.PagePosition)
		}
		h.finger = false
		if down != nil {
			down(ev)
		}
	}
	up := v.OnPressUp
	v.OnPressUp = func(ev core.PressEvent) {
		if h.input != HoldKeyboard {
			h.end(false, 0)
		}
		if up != nil {
			up(ev)
		}
	}
	v.OnPress = func(ev core.PressEvent) {
		if h.swallow {
			h.swallow = false
			return
		}
		if press != nil {
			press(ev)
		}
	}
	move := v.OnMouseMove
	v.OnMouseMove = func(ev core.MouseEvent) {
		if h.input == HoldMouse {
			h.moved(ev.PagePosition)
		}
		if move != nil {
			move(ev)
		}
	}
	key := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if h.key(ev) {
			return true
		}
		return key != nil && key(ev)
	}
	keyUp := v.OnKeyUp
	v.OnKeyUp = func(ev core.KeyEvent) {
		if (ev.Key == "space" || ev.Key == "enter") && h.input == HoldKeyboard && h.holding.GetUntracked() {
			held := h.held.GetUntracked()
			h.end(false, 0)
			if !held && press != nil {
				h.swallow = false
				press(core.PressEvent{Keyboard: true})
			}
		}
		if keyUp != nil {
			keyUp(ev)
		}
	}
	blur := v.OnBlur
	v.OnBlur = func() {
		h.cancel(ReasonFocusOut)
		if blur != nil {
			blur()
		}
	}
	return holdStates(v, h.holding.Get, h.held.Get)
}

func (h *Hold) touched(ev core.TouchEvent) {
	switch ev.Phase {
	case core.TouchStart:
		h.finger = true
	case core.TouchMove:
		if h.input == HoldTouch {
			for _, t := range ev.Touches {
				if t.Changed {
					h.moved(t.PagePosition)
				}
			}
		}
	case core.TouchCancel:
		h.finger = false
		if h.input == HoldTouch {
			h.cancel(ReasonDrag)
		}
	}
}

func (h *Hold) key(ev core.KeyEvent) bool {
	if h.holding.GetUntracked() && ev.Key == "escape" {
		return h.cancel(ReasonEscapeKey)
	}
	if h.opts.NoKeys || ev.Key != "space" && ev.Key != "enter" {
		return false
	}
	m := ev.Modifiers
	if m.Shift || m.Control || m.Alt || m.Platform {
		return false
	}
	if ev.Repeat || h.holding.GetUntracked() {
		return h.holding.GetUntracked() && h.input == HoldKeyboard
	}
	return h.begin(HoldKeyboard, core.Point{})
}

// holdStates adds the "holding" and "held" data states to v.
func holdStates(v core.View, holding, held func() bool) core.View {
	v.PartStates = withData(v.PartStates, dataWhen("holding", holding, "held", held))
	return v
}
