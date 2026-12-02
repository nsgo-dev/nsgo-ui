package behavior

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// PresenceOptions configures a Presence.
type PresenceOptions struct {
	// Present is the state the presence follows: a popup's or a
	// disclosure's open state.
	Present func() bool
	// OnComplete runs once the view has entered or exited: after its
	// transition has ended, at once when it has none or the user asks for
	// reduced motion.
	OnComplete func(present bool)
}

// Presence keeps a view shown through its enter and exit transitions. As
// Present turns true the view mounts in MotionStarting for one commit, so
// styles for the "starting-style" data state are where its enter transition
// starts from, then goes idle; as Present turns false it stays mounted in
// MotionEnding until its exit transition ends. The bound view's
// OnTransitionEnd ends a phase; a view without a transition ends it at
// once, and while the user asks for reduced motion there are no phases.
type Presence struct {
	cx         *core.Scope
	present    func() bool
	onComplete func(bool)
	phase      *core.Signal[MotionPhase]
	mounted    *core.Signal[bool]
	// entering is set from the moment the view enters until its enter
	// transition ends; turn counts the changes, so a superseded enter's
	// posted step does nothing.
	entering *core.Signal[bool]
	turn     int
	// view is the bound view's Ref; animated is set when its style or
	// classes give it a transition or an animation.
	view     *core.Ref
	animated bool
}

// NewPresence creates a Presence owned by cx.
func NewPresence(cx *core.Scope, opts PresenceOptions) *Presence {
	present := opts.Present
	if present == nil {
		present = func() bool { return false }
	}
	was := core.Untracked(cx, present)
	p := &Presence{
		cx:         cx,
		present:    present,
		onComplete: opts.OnComplete,
		phase:      core.NewSignal(cx, MotionIdle),
		mounted:    core.NewSignal(cx, was),
		entering:   core.NewSignal(cx, false),
	}
	cx.Effect(func() {
		now := p.present()
		if now == was {
			return
		}
		was = now
		cx.Untrack(func() { p.moved(now) })
	})
	return p
}

func (p *Presence) moved(present bool) {
	p.turn++
	reduce := p.cx.Env().ReduceMotion()
	if present {
		p.mounted.Set(true)
		p.entering.Set(true)
		if !reduce {
			p.phase.Set(MotionStarting)
		} else {
			p.phase.Set(MotionIdle)
		}
		// The starting styles go out in this commit, the present ones in
		// the next, whose transition's end completes the enter. A view
		// mounting now waits for the commit that lays it out, so its
		// starting styles are not lost in the same one.
		at := p.turn
		idle := func() {
			if p.turn != at {
				return
			}
			p.phase.Set(MotionIdle)
			if reduce || !p.waits() {
				p.Done()
			}
		}
		p.cx.Post(func() {
			if p.turn != at {
				return
			}
			if v := p.view; v != nil && !reduce {
				v.Measure(func(core.Bounds, core.Bounds, bool) { idle() })
				return
			}
			idle()
		})
		return
	}
	p.entering.Set(false)
	if !p.mounted.GetUntracked() {
		return
	}
	p.phase.Set(MotionEnding)
	if reduce || !p.waits() {
		p.Done()
	}
}

// waits reports whether the phases wait for the bound view's transition to
// end: a mounted view with a transition or an animation.
func (p *Presence) waits() bool { return p.view != nil && p.animated }

// Done ends the phase in progress, as the bound view's OnTransitionEnd
// does: an exit unmounts the view, an enter completes. Call it when
// something other than a style transition animates the view, such as a
// spring. It does nothing in MotionStarting or at rest.
func (p *Presence) Done() {
	present := core.Untracked(p.cx, p.present)
	switch {
	case !present && p.phase.GetUntracked() == MotionEnding:
		p.phase.Set(MotionIdle)
		p.mounted.Set(false)
		p.complete(false)
	case present && p.entering.GetUntracked() && p.phase.GetUntracked() == MotionIdle:
		p.entering.Set(false)
		p.complete(true)
	}
}

func (p *Presence) complete(present bool) {
	if f := p.onComplete; f != nil {
		p.cx.Untrack(func() { f(present) })
	}
}

// Present reports the state the presence follows, tracked.
func (p *Presence) Present() bool { return p.present() }

// Phase returns the motion phase, tracked.
func (p *Presence) Phase() MotionPhase { return p.phase.Get() }

// Mounted reports whether the view is shown: present, or exiting in
// MotionEnding. Tracked.
func (p *Presence) Mounted() bool { return p.mounted.Get() }

// Settled reports whether the view is at rest in the present state: it has
// entered and its enter transition has ended, or it has exited. Tracked.
func (p *Presence) Settled(present bool) bool {
	if p.present() != present || p.phase.Get() != MotionIdle {
		return false
	}
	if present {
		return !p.entering.Get()
	}
	return !p.mounted.Get()
}

// Exited reports whether the view is absent and its exit transition has
// ended, so it can unmount. Tracked.
func (p *Presence) Exited() bool { return p.Settled(false) }

// Data returns the "starting-style" or "ending-style" data state of the
// phase in progress, none at rest. Tracked.
func (p *Presence) Data() []string {
	if ph := p.phase.Get(); ph != MotionIdle {
		return []string{ph.String() + "-style"}
	}
	return nil
}

// Bind makes v the view whose transition ends the phases: its
// OnTransitionEnd calls Done, and its style or classes, read once, tell
// whether it has a transition to wait for. It shows the phase as the
// "starting-style" and "ending-style" data states. Mount it while Mounted holds.
func (p *Presence) Bind(cx *core.Scope, v core.View) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	p.view, p.animated = ref, Animates(cx, v)
	cx.Cleanup(func() {
		if p.view == ref {
			p.view = nil
		}
	})
	own := v.OnTransitionEnd
	v.OnTransitionEnd = func() {
		if own != nil {
			own()
		}
		p.Done()
	}
	v.PartStates = withData(v.PartStates, p.Data)
	return v
}

// withData adds the data states data returns to states.
func withData(states func() core.PartStates, data func() []string) func() core.PartStates {
	return func() core.PartStates {
		var s core.PartStates
		if states != nil {
			s = states()
		}
		if d := data(); len(d) > 0 {
			s.Data = append(append([]string(nil), s.Data...), d...)
		}
		return s
	}
}

// Animates reports whether v's style or classes give it a transition or an
// animation: Style.Transition with a duration, or a transition, duration
// or animate class under any variant.
func Animates(cx *core.Scope, v core.View) bool {
	if v.Style.Transition.Duration > 0 {
		return true
	}
	if v.StyleFunc != nil && core.Untracked(cx, v.StyleFunc).Transition.Duration > 0 {
		return true
	}
	classes := v.Class
	if v.ClassFunc != nil {
		classes += " " + core.Untracked(cx, v.ClassFunc)
	}
	for _, c := range strings.Fields(classes) {
		if i := strings.LastIndexByte(c, ':'); i >= 0 {
			c = c[i+1:]
		}
		c = strings.TrimPrefix(c, "!")
		if c == "transition" || strings.HasPrefix(c, "transition-") || strings.HasPrefix(c, "duration-") || strings.HasPrefix(c, "animate-") {
			return true
		}
	}
	return false
}
