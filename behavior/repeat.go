package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultRepeatDelay    = 400 * time.Millisecond
	defaultRepeatInterval = 60 * time.Millisecond
)

// RepeatOptions configures a press-and-hold auto-repeat.
type RepeatOptions struct {
	// Delay is the hold before repeating starts; 0 or less is 400ms.
	Delay time.Duration
	// Interval is the time between repeated steps; 0 or less is 60ms.
	Interval time.Duration
	// OnStep runs once on press and again on each repeat; returning false,
	// as a stepper at its bound does, stops repeating.
	OnStep func() bool
	// Disabled blocks starting while it returns true and stops a running
	// repeat once it does.
	Disabled func() bool
	// OnStart runs as a held press starts, before its first step, and
	// OnStop once it ends, however it ends: a component commits the value
	// the steps reached then.
	OnStart, OnStop func()
}

// Repeat steps once on press and keeps stepping while the press is held:
// after Delay, every Interval, until release, blur, Disabled, OnStep returning
// false or the owning scope's cleanup. Stepper buttons bind it with Bind.
//
// A mouse steps as it goes down, a finger as it lifts or once held for
// Delay, so a scroll that starts on the button never steps. While a held
// mouse is off the button the steps pause, and they go on as it comes
// back, as a scroll bar's arrows do. Space and Enter step once and, held,
// repeat at the same pace whatever the system's key repeat.
type Repeat struct {
	cx       *core.Scope
	delay    time.Duration
	interval time.Duration
	onStep   func() bool
	disabled func() bool
	onStart  func()
	onStop   func()
	active   *core.Signal[bool]
	stop     func() bool
	run      int
	// due is when the pending step was meant to run; the next is timed from
	// it, so a late timer does not push back the steps after it.
	due time.Time
	// pointer marks a press that started from OnPressDown, so the OnPress
	// that ends it does not step a second time.
	pointer bool
	// finger is a touch that went down on the view, for the press down it
	// brings; waiting is that press before it is held, and tap a finger
	// lifted before the hold, which steps on the press that follows.
	finger, waiting, tap bool
	// key is a press held with Space or Enter.
	key bool
	// paused is a held press whose mouse left the view.
	paused bool
	wait   func() bool
}

// NewRepeat creates a Repeat owned by cx: its timers stop when cx is cleaned up.
func NewRepeat(cx *core.Scope, opts RepeatOptions) *Repeat {
	r := &Repeat{
		cx:       cx,
		delay:    opts.Delay,
		interval: opts.Interval,
		onStep:   opts.OnStep,
		disabled: opts.Disabled,
		onStart:  opts.OnStart,
		onStop:   opts.OnStop,
		active:   core.NewSignal(cx, false),
	}
	if r.delay <= 0 {
		r.delay = defaultRepeatDelay
	}
	if r.interval <= 0 {
		r.interval = defaultRepeatInterval
	}
	if r.disabled == nil {
		r.disabled = func() bool { return false }
	}
	cx.Effect(func() {
		if r.disabled() {
			cx.Untrack(r.Stop)
		}
	})
	cx.Cleanup(r.halt)
	// Have the platform report the mouse buttons held, which tell a mouse
	// leaving with its button down from one only passing over.
	if cx.HasTree() {
		cx.Untrack(func() { core.MouseButtonsDown(cx) })
	}
	return r
}

// Active reports whether a press is being held and repeating. Tracked inside
// reactive computations.
func (r *Repeat) Active() bool { return r.active.Get() }

// Start steps once and begins repeating; it reports false when disabled, when
// already active, or when the first step stops it.
func (r *Repeat) Start() bool { return r.start(r.delay) }

func (r *Repeat) start(first time.Duration) bool {
	if r.cx.Disposed() || r.stop != nil || r.active.GetUntracked() || core.Untracked(r.cx, r.disabled) {
		return false
	}
	r.run++
	r.active.Set(true)
	if r.onStart != nil {
		r.onStart()
	}
	if !r.step() {
		r.Stop()
		return false
	}
	if r.stop == nil && r.active.GetUntracked() {
		r.due = r.cx.Now()
		r.schedule(r.run, first)
	}
	return true
}

// Stop ends a held press; calling it while idle does nothing.
func (r *Repeat) Stop() {
	r.halt()
	r.unwait()
	r.paused, r.key = false, false
	if !r.cx.Disposed() && r.active.GetUntracked() {
		r.active.Set(false)
		if r.onStop != nil {
			r.onStop()
		}
	}
}

// halt stops the pending timer without touching reactive state, which a
// cleanup must not write.
func (r *Repeat) halt() {
	r.run++
	r.unwait()
	if r.stop != nil {
		stop := r.stop
		r.stop = nil
		stop()
	}
}

func (r *Repeat) schedule(run int, d time.Duration) {
	now := r.cx.Now()
	if now.Sub(r.due) > d {
		// Too late to keep the beat: start it over rather than step in a burst.
		r.due = now
	}
	r.due = r.due.Add(d)
	wait := max(r.due.Sub(now), 0)
	r.cx.Run(func() {
		r.stop = r.cx.AfterFunc(wait, func() {
			r.stop = nil
			if run != r.run || r.cx.Disposed() || r.paused {
				return
			}
			if core.Untracked(r.cx, r.disabled) || !r.step() {
				r.Stop()
				return
			}
			if run == r.run {
				r.schedule(run, r.interval)
			}
		})
	})
}

func (r *Repeat) step() bool {
	if r.onStep == nil {
		return true
	}
	ok := true
	r.cx.Untrack(func() { ok = r.onStep() })
	return ok
}

// hold waits for a finger's press to be held for Delay, then steps and
// repeats every Interval.
func (r *Repeat) hold() {
	r.unwait()
	if r.cx.Disposed() || r.active.GetUntracked() || core.Untracked(r.cx, r.disabled) {
		return
	}
	r.waiting = true
	r.cx.Run(func() {
		r.wait = r.cx.AfterFunc(r.delay, func() {
			r.wait = nil
			if !r.waiting || r.cx.Disposed() {
				return
			}
			r.waiting = false
			r.start(r.interval)
		})
	})
}

// once steps one time as a press of its own: OnStart, the step, OnStop.
func (r *Repeat) once() {
	if r.cx.Disposed() || r.active.GetUntracked() || core.Untracked(r.cx, r.disabled) {
		return
	}
	r.active.Set(true)
	if r.onStart != nil {
		r.onStart()
	}
	r.step()
	r.Stop()
}

// unwait stops waiting for a finger's hold.
func (r *Repeat) unwait() {
	r.waiting = false
	if r.wait != nil {
		stop := r.wait
		r.wait = nil
		stop()
	}
}

// pause stops the steps of a held mouse while it is off the view.
func (r *Repeat) pause() {
	if !r.active.GetUntracked() || r.key || r.paused {
		return
	}
	r.paused = true
	r.run++
	if r.stop != nil {
		stop := r.stop
		r.stop = nil
		stop()
	}
}

// resume goes on stepping a paused press as its mouse comes back.
func (r *Repeat) resume() {
	if !r.paused {
		return
	}
	r.paused = false
	if !r.active.GetUntracked() {
		return
	}
	r.run++
	r.due = r.cx.Now()
	r.schedule(r.run, r.interval)
}

// Bind wires v as a stepper button: a mouse going down starts the repeat,
// a finger steps as it lifts or once held, and releasing or losing focus
// stops it; a held mouse off the view pauses it. Space and Enter step
// once, and held repeat until they come up or Escape. A press without a
// press down, from an accessibility action, steps once. Bind keeps v's own
// handlers, and its Disabled joins Repeat's.
func (r *Repeat) Bind(v core.View) core.View {
	prevDisabled := v.Disabled
	if prevDisabled == nil {
		v.Disabled = r.disabled
	} else {
		v.Disabled = func() bool { return r.disabled() || prevDisabled() }
	}
	prevTouch := v.OnTouch
	v.OnTouch = func(ev core.TouchEvent) {
		switch ev.Phase {
		case core.TouchStart:
			r.finger = true
		case core.TouchCancel:
			// A scroll view took the finger: it never steps.
			r.finger, r.tap = false, false
			r.unwait()
			if !r.key {
				r.Stop()
			}
		}
		if prevTouch != nil {
			prevTouch(ev)
		}
	}
	prevDown := v.OnPressDown
	v.OnPressDown = func(ev core.PressEvent) {
		if !r.key {
			finger := r.finger
			r.finger, r.tap = false, false
			r.pointer = true
			if finger {
				r.hold()
			} else {
				r.Start()
			}
		}
		if prevDown != nil {
			prevDown(ev)
		}
	}
	prevUp := v.OnPressUp
	v.OnPressUp = func(ev core.PressEvent) {
		if r.waiting {
			// Lifted before the hold: the press that follows steps.
			r.unwait()
			r.tap = true
		} else if !r.key {
			r.Stop()
		}
		if prevUp != nil {
			prevUp(ev)
		}
	}
	prevPress := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		switch {
		case r.tap:
			r.tap, r.pointer = false, false
			r.once()
		case r.pointer:
			// The press down stepped already.
			r.pointer = false
		case !core.Untracked(r.cx, r.disabled):
			r.step()
		}
		if prevPress != nil {
			prevPress(ev)
		}
	}
	prevKey := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if r.keyDown(ev) {
			return true
		}
		return prevKey != nil && prevKey(ev)
	}
	prevKeyUp := v.OnKeyUp
	v.OnKeyUp = func(ev core.KeyEvent) {
		if r.key && (ev.Key == "space" || ev.Key == "enter") {
			r.Stop()
		}
		if prevKeyUp != nil {
			prevKeyUp(ev)
		}
	}
	prevBlur := v.OnBlur
	v.OnBlur = func() {
		r.pointer, r.tap = false, false
		r.Stop()
		if prevBlur != nil {
			prevBlur()
		}
	}
	prevLeave := v.OnMouseLeave
	v.OnMouseLeave = func(ev core.MouseEvent) {
		if r.mouseHeld(ev) {
			r.pause()
		} else if !r.key {
			r.Stop()
		}
		if prevLeave != nil {
			prevLeave(ev)
		}
	}
	prevEnter := v.OnMouseEnter
	v.OnMouseEnter = func(ev core.MouseEvent) {
		if r.mouseHeld(ev) {
			r.resume()
		} else if r.paused {
			r.Stop()
		}
		if prevEnter != nil {
			prevEnter(ev)
		}
	}
	return holdStates(v, r.active.Get, func() bool { return false })
}

// mouseHeld reports whether a mouse button is down as ev happens.
func (r *Repeat) mouseHeld(ev core.MouseEvent) bool {
	if ev.PressedButton != core.MouseButtonNone {
		return true
	}
	held := false
	r.cx.Untrack(func() { held = len(core.MouseButtonsDown(r.cx)) > 0 })
	return held
}

// keyDown steps for Space or Enter and holds the repeat while the key is
// down; Escape ends it.
func (r *Repeat) keyDown(ev core.KeyEvent) bool {
	if r.key && ev.Key == "escape" {
		r.Stop()
		return true
	}
	if ev.Key != "space" && ev.Key != "enter" {
		return false
	}
	m := ev.Modifiers
	if m.Shift || m.Control || m.Alt || m.Platform {
		return false
	}
	if ev.Repeat || r.key {
		return r.key
	}
	if r.active.GetUntracked() || core.Untracked(r.cx, r.disabled) {
		return false
	}
	r.key = true
	if !r.Start() {
		r.key = false
	}
	return true
}
