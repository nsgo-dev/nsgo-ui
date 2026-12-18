package slider

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

// Value shows the formatted values, a single value or the values joined
// by " – ", when its View has no children of its own.
type Value struct {
	View core.View
}

// Render implements core.Node.
func (p Value) Render(cx *core.Scope) core.Node {
	r := use(cx, "Value")
	v := p.View
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{ContentFunc: r.text}}
	}
	return primitive.Part{Slot: primitive.Slot("slider", "value"), PartStates: r.states(false)}.Bind(v)
}

// text is every thumb's value text, joined by " – ".
func (r *rootCtx) text() string {
	vals := r.values()
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = r.format(v, i)
	}
	return strings.Join(parts, " – ")
}

// Control is the area that takes the pointer: pressing it moves the
// nearest thumb there and focuses it, and dragging moves it on. Its length
// along the slider is the range from Min to Max. It is not a Tab stop; the
// thumbs are.
type Control struct {
	View core.View
}

// Render implements core.Node.
func (c Control) Render(cx *core.Scope) core.Node {
	r := use(cx, "Control")
	v := c.View
	v.Ref = primitive.RefOr(v.Ref)
	r.control = v.Ref
	if v.Focusable == nil {
		v.NoFocus = true
	}
	if v.PanActivation == (core.PanActivation{}) {
		if r.vertical {
			v.PanActivation = core.PanActivation{ActiveOffsetY: 1}
		} else {
			v.PanActivation = core.PanActivation{ActiveOffsetX: 1}
		}
	}
	press := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if !ev.Keyboard && r.editable() {
			if val, ok := r.at(ev.Position); ok {
				i := r.nearest(val)
				r.focusThumb(i)
				r.setThumb(i, val, behavior.ReasonTrackPress)
			}
		}
		if press != nil {
			press(ev)
		}
	}
	v.OnPan = primitive.Chain(r.pan, v.OnPan)
	v = primitive.Part{Slot: primitive.Slot("slider", "control"), PartStates: r.states(false)}.Bind(v)
	return primitive.TrackInput(cx, v)
}

// Track is the rail the Indicator and the Thumbs are placed on, in percent
// of its length; give it a position for them to be placed against.
type Track struct {
	View core.View
}

// Render implements core.Node.
func (t Track) Render(cx *core.Scope) core.Node {
	r := use(cx, "Track")
	return primitive.Part{Slot: primitive.Slot("slider", "track"), PartStates: r.states(false)}.Bind(t.View)
}

// Indicator is the filled part of the Track: from Min to a single thumb,
// or between the first and last thumbs. It places itself with an absolute
// position across the track; its own StyleFunc wins.
type Indicator struct {
	View core.View
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	r := use(cx, "Indicator")
	v := i.View
	own := v.StyleFunc
	v.StyleFunc = func() core.Style {
		start, size := r.indicator()
		s := core.Style{Position: core.Absolute}
		from := r.flipped()
		if from {
			start = 100 - start - size
		}
		if r.vertical {
			s.Left, s.Right = core.Pt(0), core.Pt(0)
			s.Top, s.Height = core.Pct(float32(start)), core.Pct(float32(size))
		} else {
			s.Top, s.Bottom = core.Pt(0), core.Pt(0)
			s.Left, s.Width = core.Pct(float32(start)), core.Pct(float32(size))
		}
		if own != nil {
			s = s.Merge(own())
		}
		return s
	}
	return primitive.Part{Slot: primitive.Slot("slider", "indicator"), NoFocus: true, Hidden: func() bool { return true }, PartStates: r.states(false)}.Bind(v)
}

// Thumb is the handle of value Index, a Tab stop of RoleAdjustable taking
// the slider's keys. Its View.Label names it, the slider's label (with its
// number among several thumbs) when empty. It centers itself on its value
// with an absolute position; its own StyleFunc wins. The views inside it
// read its position as "slider-thumb-position".
type Thumb struct {
	View  core.View
	Index int
}

// Render implements core.Node.
func (t Thumb) Render(cx *core.Scope) core.Node {
	r := use(cx, "Thumb")
	i := t.Index
	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	r.thumbs[i] = v.Ref
	ref := v.Ref
	cx.Cleanup(func() {
		if r.thumbs[i] == ref {
			delete(r.thumbs, i)
		}
	})
	value := func() float64 {
		if vals := r.values(); i < len(vals) {
			return vals[i]
		}
		return r.rng().Min
	}
	position := func() float64 { return r.fraction(value()) * 100 }
	primitive.ProvideVars(cx, primitive.Vars{"slider-thumb-position": position})
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelFunc = func() string {
			label := r.comp.Label()
			if len(r.values()) > 1 {
				return fmt.Sprintf("%s %d", label, i+1)
			}
			return label
		}
	}
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue {
			vals := r.values()
			if i >= len(vals) {
				rng := r.rng()
				return core.AccessibilityValue{Min: float32(rng.Min), Max: float32(rng.Max), Now: float32(rng.Min)}
			}
			lo, hi := r.limits(vals, i)
			return core.AccessibilityValue{Min: float32(lo), Max: float32(hi), Now: float32(vals[i]), Text: r.format(vals[i], i)}
		}
	}
	if v.AccessibilityActions == nil && v.AccessibilityActionsFunc == nil {
		v.AccessibilityActions = []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}}
	}
	action := v.OnAccessibilityAction
	v.OnAccessibilityAction = func(name string) {
		if r.editable() {
			switch name {
			case core.ActionIncrement:
				r.move(i, number.Move{Steps: 1}, behavior.ReasonIncrementPress)
			case core.ActionDecrement:
				r.move(i, number.Move{Steps: -1}, behavior.ReasonDecrementPress)
			}
		}
		if action != nil {
			action(name)
		}
	}
	if v.Focusable == nil {
		v.Focusable = func() bool { return !r.comp.Disabled() }
	}
	own := v.StyleFunc
	v.StyleFunc = func() core.Style {
		pos := float32(position())
		if r.flipped() {
			pos = 100 - pos
		}
		s := core.Style{Position: core.Absolute, Transform: core.Transform{TranslateXPercent: -50, TranslateYPercent: -50}}
		if r.vertical {
			s.Left, s.Top = core.Pct(50), core.Pct(pos)
		} else {
			s.Top, s.Left = core.Pct(50), core.Pct(pos)
		}
		if own != nil {
			s = s.Merge(own())
		}
		return s
	}
	v = primitive.Part{
		Slot:       primitive.Slot("slider", "thumb"),
		Scope:      cx,
		Role:       core.RoleAdjustable,
		Disabled:   r.comp.Disabled,
		ReadOnly:   r.comp.ReadOnly,
		PartStates: r.states(true, i),
		OnKeyDown: func(ev core.KeyEvent) bool {
			if r.dragging.GetUntracked() >= 0 {
				return false
			}
			m, ok := number.StepFromKey(ev, number.KeyOptions{RTL: !r.vertical && r.mirrored()})
			if !ok {
				return false
			}
			if r.editable() {
				r.move(i, m, behavior.ReasonStepKey)
			}
			return true
		},
	}.Bind(v)
	v.Accessible = true
	return v
}

// mirrored reports whether a horizontal slider runs from right to left:
// in RTL, or Inverted, not both.
func (r *rootCtx) mirrored() bool { return core.Untracked(r.cx, r.cx.Env().RTL) != r.inverted }

// flipped reports whether Min is at the end the layout places last: the
// right of a horizontal slider running from right to left, or the bottom
// of a vertical one unless Inverted. Tracked.
func (r *rootCtx) flipped() bool {
	if r.vertical {
		return !r.inverted
	}
	return r.cx.Env().RTL() != r.inverted
}

// at returns the value under p, a point in the Control.
func (r *rootCtx) at(p core.Point) (float64, bool) {
	if r.control == nil {
		return 0, false
	}
	b, ok := r.control.Bounds()
	if !ok {
		return 0, false
	}
	var f float64
	if r.vertical {
		if b.Size.Height <= 0 {
			return 0, false
		}
		f = float64(p.Y / b.Size.Height)
	} else {
		if b.Size.Width <= 0 {
			return 0, false
		}
		f = float64(p.X / b.Size.Width)
	}
	if core.Untracked(r.cx, r.flipped) {
		f = 1 - f
	}
	f = math.Max(0, math.Min(1, f))
	rng := core.Untracked(r.cx, r.rng)
	return r.snap(number.ValueAt(f, rng.Min, rng.Max, number.Scale{})), true
}

// nearest returns the thumb nearest v: of thumbs at one value, the last
// when v is above them and the first otherwise, so they come apart.
func (r *rootCtx) nearest(v float64) int {
	vals := r.peek()
	best := 0
	for i, x := range vals {
		d, bd := math.Abs(x-v), math.Abs(vals[best]-v)
		if d < bd || d == bd && x < v {
			best = i
		}
	}
	return best
}

func (r *rootCtx) focusThumb(i int) {
	if ref := r.thumbs[i]; ref != nil && !ref.HoldsFocus() {
		ref.Focus()
	}
}

// pan drags the thumb nearest where it began, one interaction committed
// as it ends; a canceled drag puts the values back.
func (r *rootCtx) pan(ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if !r.editable() || r.dragging.GetUntracked() >= 0 {
			return
		}
		v, ok := r.at(ev.Position)
		if !ok {
			return
		}
		i := r.nearest(v)
		r.start = r.peek()
		r.dragging.Set(i)
		r.state.Begin()
		r.focusThumb(i)
		r.setThumb(i, v, behavior.ReasonDrag)
	case core.GestureChanged, core.GestureEnded:
		i := r.dragging.GetUntracked()
		if i < 0 {
			return
		}
		if v, ok := r.at(ev.Position); ok {
			r.setThumb(i, v, behavior.ReasonDrag)
		}
		if ev.Phase == core.GestureEnded {
			r.dragging.Set(-1)
			r.state.Commit(behavior.ReasonDrag)
		}
	case core.GestureCancelled:
		if r.dragging.GetUntracked() >= 0 {
			r.dragging.Set(-1)
			r.state.Set(r.start, behavior.ReasonDrag)
			r.state.Commit(behavior.ReasonDrag)
		}
	}
}
