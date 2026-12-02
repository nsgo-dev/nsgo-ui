package slider

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/number"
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
	return primitive.Part{Slot: primitive.Slot("slider", "value"), PartStates: r.states("", false)}.Bind(v)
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

// Control is the area that takes the pointer: pressing it moves the nearest
// thumb there, and dragging moves it on. It is not a Tab stop; the thumbs
// are.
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
	v = primitive.Part{Slot: primitive.Slot("slider", "control"), PartStates: r.states("", false)}.Bind(v)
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
	return primitive.Part{Slot: primitive.Slot("slider", "track"), PartStates: r.states("", false)}.Bind(t.View)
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
	rtl := cx.Env().RTL
	v.StyleFunc = func() core.Style {
		start, size := r.indicator()
		s := core.Style{Position: core.Absolute}
		switch {
		case r.vertical:
			s.Left, s.Right = core.Pt(0), core.Pt(0)
			s.Top, s.Height = core.Pct(float32(100-start-size)), core.Pct(float32(size))
		case rtl():
			s.Top, s.Bottom = core.Pt(0), core.Pt(0)
			s.Left, s.Width = core.Pct(float32(100-start-size)), core.Pct(float32(size))
		default:
			s.Top, s.Bottom = core.Pt(0), core.Pt(0)
			s.Left, s.Width = core.Pct(float32(start)), core.Pct(float32(size))
		}
		if own != nil {
			s = s.Merge(own())
		}
		return s
	}
	return primitive.Part{Slot: primitive.Slot("slider", "indicator"), NoFocus: true, Hidden: func() bool { return true }, PartStates: r.states("", false)}.Bind(v)
}

// Thumb is the handle of value Index, a Tab stop of RoleAdjustable taking
// the slider's keys. Its View.Label names it, the slider's label (with its
// number among several thumbs) when empty. It centers itself on its value
// with an absolute position; its own StyleFunc wins.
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
	cx.Cleanup(func() {
		if r.thumbs[i] == v.Ref {
			delete(r.thumbs, i)
		}
	})
	value := func() float64 {
		vals := r.values()
		if i < len(vals) {
			return vals[i]
		}
		return r.rng().Min
	}
	position := func() float64 { return r.fraction(value()) * 100 }
	primitive.ProvideVars(cx, primitive.Vars{"slider-thumb-position": position})
	if v.Label == "" && v.LabelFunc == nil {
		v.LabelFunc = func() string {
			label := r.comp.Label()
			if n := len(r.values()); n > 1 {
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
	rtl := cx.Env().RTL
	v.StyleFunc = func() core.Style {
		pos := float32(position())
		s := core.Style{Position: core.Absolute, Transform: core.Transform{TranslateXPercent: -50, TranslateYPercent: -50}}
		switch {
		case r.vertical:
			s.Left, s.Top = core.Pct(50), core.Pct(100-pos)
		case rtl():
			s.Top, s.Left = core.Pct(50), core.Pct(100-pos)
		default:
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
		PartStates: r.states("", true, i),
		OnKeyDown: func(ev core.KeyEvent) bool {
			if r.dragging.GetUntracked() >= 0 {
				return false
			}
			m, ok := number.StepFromKey(ev, number.KeyOptions{RTL: !r.vertical && core.Untracked(cx, rtl)})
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
