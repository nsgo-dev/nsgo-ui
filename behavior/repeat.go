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
	return r
}

// Active reports whether a press is being held and repeating. Tracked inside
// reactive computations.
func (r *Repeat) Active() bool { return r.active.Get() }

// Start steps once and begins repeating; it reports false when disabled, when
// already active, or when the first step stops it.
func (r *Repeat) Start() bool {
	if r.cx.Disposed() || r.stop != nil || core.Untracked(r.cx, r.disabled) {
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
		r.schedule(r.run, r.delay)
	}
	return true
}

// Stop ends a held press; calling it while idle does nothing.
func (r *Repeat) Stop() {
	r.halt()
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
			if run != r.run || r.cx.Disposed() {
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

// Bind wires v as a stepper button: pressing down starts the repeat, and
// releasing, losing focus or leaving the view stops it. A press without a
// press down, from Return, Space or an accessibility action, steps once.
// Bind keeps v's own handlers, and its Disabled joins Repeat's.
func (r *Repeat) Bind(v core.View) core.View {
	prevDisabled := v.Disabled
	if prevDisabled == nil {
		v.Disabled = r.disabled
	} else {
		v.Disabled = func() bool { return r.disabled() || prevDisabled() }
	}
	prevDown := v.OnPressDown
	v.OnPressDown = func(ev core.PressEvent) {
		r.pointer = true
		r.Start()
		if prevDown != nil {
			prevDown(ev)
		}
	}
	prevUp := v.OnPressUp
	v.OnPressUp = func(ev core.PressEvent) {
		r.Stop()
		if prevUp != nil {
			prevUp(ev)
		}
	}
	prevPress := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if r.pointer && !ev.Keyboard {
			r.pointer = false
		} else if !core.Untracked(r.cx, r.disabled) {
			r.step()
		}
		if prevPress != nil {
			prevPress(ev)
		}
	}
	prevBlur := v.OnBlur
	v.OnBlur = func() {
		r.pointer = false
		r.Stop()
		if prevBlur != nil {
			prevBlur()
		}
	}
	prevLeave := v.OnMouseLeave
	v.OnMouseLeave = func(ev core.MouseEvent) {
		r.Stop()
		if prevLeave != nil {
			prevLeave(ev)
		}
	}
	return v
}
