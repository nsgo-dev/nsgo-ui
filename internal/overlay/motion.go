package overlay

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
)

// motion follows the open state with the motion phase, closes the nested
// overlays as this one closes and counts this one in its parent's
// NestedOpen.
func (r *Root) motion(cx *core.Scope) {
	was := r.state.Peek()
	r.shown = core.NewSignal(cx, was)
	cx.Effect(func() {
		open := r.state.Get()
		if p := r.parent; p != nil && !r.o.Transient && open != r.counted {
			r.counted = open
			cx.Untrack(func() {
				p.nested.Update(func(n int) int {
					if open {
						return n + 1
					}
					return n - 1
				})
			})
		}
		if open == was {
			return
		}
		was = open
		cx.Untrack(func() { r.moved(open) })
	})
	cx.Cleanup(func() {
		if p := r.parent; p != nil && r.counted && !p.cx.Disposed() {
			r.counted = false
			p.nested.Update(func(n int) int { return n - 1 })
		}
	})
}

func (r *Root) moved(open bool) {
	reason := r.reason
	r.reason = 0
	if !open {
		r.touch = false
	}
	if open {
		r.pending = true
		r.shown.Set(true)
		r.phase.Set(behavior.MotionStarting)
		// The starting styles go out in this commit, the open ones in the
		// next, whose transition's end completes the change.
		r.cx.Post(func() {
			if r.state.Peek() && r.phase.GetUntracked() == behavior.MotionStarting {
				r.phase.Set(behavior.MotionIdle)
				if !r.waits() {
					r.settle()
				}
			}
		})
		return
	}
	if reason == 0 {
		reason = behavior.ReasonProgrammatic
	}
	for _, c := range slices.Clone(r.children) {
		if c.state.Peek() {
			_ = c.SetOpen(false, reason)
		}
	}
	r.pending = false
	if !r.shown.GetUntracked() {
		return
	}
	r.phase.Set(behavior.MotionEnding)
	if !r.waits() {
		r.settle()
	}
}

// waits reports whether the motion phases wait for the panel's transition
// to end: a mounted panel with a transition or an animation.
func (r *Root) waits() bool { return r.panelRef != nil && r.animated }

// animates reports whether v's style or classes give it a transition or an
// animation: Style.Transition with a duration, or a transition, duration
// or animate class under any variant.
func animates(cx *core.Scope, v core.View) bool {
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

// settle ends the motion phase the panel's transition just finished: it
// hides closed content and reports OnOpenChangeComplete.
func (r *Root) settle() {
	open := r.state.Peek()
	switch {
	case !open && r.phase.GetUntracked() == behavior.MotionEnding:
		r.phase.Set(behavior.MotionIdle)
		r.shown.Set(false)
		r.complete(false)
	case open && r.pending && r.phase.GetUntracked() == behavior.MotionIdle:
		r.pending = false
		r.complete(true)
	}
}

func (r *Root) complete(open bool) {
	if f := r.o.OnOpenChangeComplete; f != nil {
		r.cx.Untrack(func() { f(open) })
	}
}

// Phase returns the overlay's motion phase, tracked.
func (r *Root) Phase() behavior.MotionPhase { return r.phase.Get() }

// Shown reports whether the content is shown: open, or closing in
// MotionEnding. Tracked.
func (r *Root) Shown() bool { return r.shown.Get() }

// Position returns where the anchored content went, tracked.
func (r *Root) Position() behavior.Position { return r.pos.Get() }

// Sheet reports whether the content is presented as a sheet, tracked.
func (r *Root) Sheet() bool { return r.sheet.Get() }

// StackIndex returns the overlay's place among the open layers of its
// window, 0 for the lowest, -1 while it is closed. Tracked.
func (r *Root) StackIndex() int {
	l := r.dismiss.Layer()
	return slices.Index(l.Stack().Active(), l)
}

// Nested reports whether the overlay is open inside another open overlay,
// tracked.
func (r *Root) Nested() bool {
	return r.parent != nil && r.parent.state.Get() && r.state.Get()
}

// NestedOpen returns how many overlays nested in this one are open,
// Transient ones aside. Tracked.
func (r *Root) NestedOpen() int { return r.nested.Get() }

// Parent returns the overlay r is nested in, or nil.
func (r *Root) Parent() *Root { return r.parent }
