package overlay

import (
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// motion follows the open state with the presence's motion phases, closes
// the nested overlays as this one closes and counts this one in its
// parent's NestedOpen.
func (r *Root) motion(cx *core.Scope) {
	r.presence = behavior.NewPresence(cx, behavior.PresenceOptions{
		Present:    r.state.Get,
		OnComplete: r.complete,
	})
	was := r.state.Peek()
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
	if open {
		return
	}
	r.touch = false
	if reason == 0 {
		reason = behavior.ReasonProgrammatic
	}
	for _, c := range slices.Clone(r.children) {
		if c.state.Peek() {
			_ = c.SetOpen(false, reason)
		}
	}
}

func (r *Root) complete(open bool) {
	if f := r.o.OnOpenChangeComplete; f != nil {
		f(open)
	}
}

// Phase returns the overlay's motion phase, tracked.
func (r *Root) Phase() behavior.MotionPhase { return r.presence.Phase() }

// Shown reports whether the content is shown: open, or closing in
// MotionEnding. Tracked.
func (r *Root) Shown() bool { return r.presence.Mounted() }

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
