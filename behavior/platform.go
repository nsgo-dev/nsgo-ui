package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// PointerKind is what the window's main pointer is: its precision and
// whether it can hover.
type PointerKind struct {
	// Pointer is core.PointerFine for a mouse or a trackpad,
	// core.PointerCoarse for a finger and core.PointerNone for a remote
	// or a gamepad, which point at nothing.
	Pointer core.Pointer
	// Hover is whether the pointer can rest over a view without pressing
	// it: a fine pointer can; a finger and a remote cannot, so what opens
	// on hover there opens on a press.
	Hover bool
}

// Fine reports whether the pointer is a mouse or a trackpad.
func (k PointerKind) Fine() bool { return k.Pointer == core.PointerFine }

// Touch reports whether the pointer is a finger.
func (k PointerKind) Touch() bool { return k.Pointer == core.PointerCoarse }

// PointerKindOf returns the main pointer of cx's window, as the platform
// reports it (Env.Pointer), else as its kind of device implies. Tracked:
// a tablet that gains a trackpad, or a test that switches the
// environment, runs what reads it again.
func PointerKindOf(cx *core.Scope) PointerKind {
	p := cx.Env().Pointer()
	return PointerKind{Pointer: p, Hover: p == core.PointerFine}
}

// KeyboardInset returns how much of the bottom of cx's window the
// software keyboard covers: 0 while it is hidden, on a hardware keyboard
// and where the platform resizes the window for it instead. Tracked.
func KeyboardInset(cx *core.Scope) core.Points { return max(0, cx.Env().KeyboardHeight()) }

// KeyboardOpen reports whether the software keyboard covers part of cx's
// window. Tracked.
func KeyboardOpen(cx *core.Scope) bool { return KeyboardInset(cx) > 0 }

// AvoidKeyboardOptions configures an AvoidKeyboard.
type AvoidKeyboardOptions struct {
	// Gap is the room kept between the view's bottom and the keyboard.
	Gap core.Points
	// Disabled leaves the view where it is while it returns true.
	Disabled func() bool
}

// AvoidKeyboard lifts a view the software keyboard would cover, such as a
// bar fixed to the bottom or a status line under a field, by as much of
// it as the keyboard covers, moving with the keyboard: a bar at the
// bottom rises to just above it, a view higher up only as far as the
// keyboard overlaps it, and a view below the window, or one the keyboard
// does not reach, stays. The lift is a translation, so the layout around
// the view does not change; give content behind a lifted bar room with a
// bottom padding of KeyboardInset, or core.EnvKeyboard.
type AvoidKeyboard struct {
	cx     *core.Scope
	opts   AvoidKeyboardOptions
	ref    *core.Ref
	layout *core.Signal[core.Bounds]
}

// NewAvoidKeyboard creates an AvoidKeyboard owned by cx.
func NewAvoidKeyboard(cx *core.Scope, opts AvoidKeyboardOptions) *AvoidKeyboard {
	return &AvoidKeyboard{cx: cx, opts: opts, ref: new(core.Ref), layout: core.NewSignal(cx, core.Bounds{})}
}

// Open reports whether the software keyboard is open. Tracked.
func (a *AvoidKeyboard) Open() bool { return KeyboardOpen(a.cx) }

// Lift returns how far the bound view is moved up: how much of it, with
// Gap, the keyboard covers. Tracked: it follows the keyboard, the window
// and the view's layout.
func (a *AvoidKeyboard) Lift() core.Points {
	env := a.cx.Env()
	kb := KeyboardInset(a.cx)
	win := env.Window()
	a.layout.Get()
	if kb <= 0 || a.opts.Disabled != nil && a.opts.Disabled() {
		return 0
	}
	b, ok := a.ref.Bounds()
	if !ok {
		return 0
	}
	if b.Origin.Y >= win.Height {
		return 0 // below the window: scrolled away, not covered
	}
	top := win.Height - kb
	bottom := b.Origin.Y + b.Size.Height + a.opts.Gap
	return max(0, bottom-top)
}

// Bind makes v the view kept above the keyboard: its style moves it up by
// Lift, over the keyboard's own duration. It keeps v's Ref, style and
// OnLayout.
func (a *AvoidKeyboard) Bind(v core.View) core.View {
	if v.Ref != nil {
		a.ref = v.Ref
	}
	v.Ref = a.ref
	layout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		a.layout.Set(b)
		if layout != nil {
			layout(b)
		}
	}
	base, style := v.Style, v.StyleFunc
	v.StyleFunc = func() core.Style {
		s := base
		if style != nil {
			s = style()
		}
		s.Transform.TranslateY -= a.Lift()
		if s.Transition.Duration == 0 {
			s.Transition = core.Transition{Duration: a.duration(), Properties: core.TransitionTransform}
		}
		return s
	}
	return v
}

func (a *AvoidKeyboard) duration() time.Duration {
	if a.cx.Env().ReduceMotion() {
		return 0
	}
	return a.cx.Env().KeyboardDuration()
}
