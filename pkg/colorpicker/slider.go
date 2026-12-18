package colorpicker

import (
	"math"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/color"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

var sliderKey = core.NewKey[*sliderCtx]("nsgo-ui/colorpicker.slider", nil)

type sliderCtx struct {
	cx       *core.Scope
	root     *root
	ch       Channel
	orient   Orientation
	step     float64
	track    *core.Ref
	thumb    *core.Ref
	dragging *core.Signal[bool]
	start    color.Color
}

// SliderState exposes reactive 1D slider state to styled views inside Slider
// via SliderStateOf.
type SliderState struct {
	ctx *sliderCtx
}

// SliderStateOf returns the reactive SliderState of the enclosing Slider, or
// nil outside one.
func SliderStateOf(cx *core.Scope) *SliderState {
	s := sliderKey.Use(cx)
	if s == nil {
		return nil
	}
	return &SliderState{ctx: s}
}

// Channel returns the channel this slider controls.
func (s *SliderState) Channel() Channel { return s.ctx.ch }

// Orientation returns Horizontal or Vertical.
func (s *SliderState) Orientation() Orientation { return s.ctx.orient }

// Value returns the current channel value. Tracked.
func (s *SliderState) Value() float64 { return s.ctx.value() }

// Min returns the channel's minimum value. Tracked.
func (s *SliderState) Min() float64 {
	lo, _ := s.ctx.rng().Bounds()
	return lo
}

// Max returns the channel's maximum value. Tracked.
func (s *SliderState) Max() float64 {
	_, hi := s.ctx.rng().Bounds()
	return hi
}

// Fraction returns the current value as a 0..1 fraction of the channel range.
// Tracked.
func (s *SliderState) Fraction() float64 { return s.ctx.fraction() }

// ThumbAt returns where to place SliderThumb's middle along its track as a
// 0..1 fraction from the left (mirrored in RTL) for Horizontal sliders, or
// from the top (1 - Fraction) for Vertical sliders. Tracked.
func (s *SliderState) ThumbAt() float64 {
	f := s.ctx.fraction()
	if s.ctx.orient == Vertical {
		return 1 - f
	}
	if s.ctx.cx.Env().RTL() {
		return 1 - f
	}
	return f
}

// Dragging reports whether a pointer is dragging this slider. Tracked.
func (s *SliderState) Dragging() bool { return s.ctx.dragging.Get() }

func (s *sliderCtx) rng() number.Range {
	return s.root.channelRange(s.ch, s.step)
}

func (s *sliderCtx) value() float64 {
	return s.root.channelValue(s.root.value(), s.ch)
}

func (s *sliderCtx) fraction() float64 {
	r := s.rng()
	lo, hi := r.Bounds()
	return number.FractionOf(number.Clamp(s.value(), lo, hi), lo, hi, number.Scale{})
}

func (s *sliderCtx) at(p core.Point) (float64, bool) {
	b, ok := s.track.Bounds()
	if !ok {
		return 0, false
	}
	var frac float64
	if s.orient == Vertical {
		if b.Size.Height <= 0 {
			return 0, false
		}
		frac = 1 - math.Max(0, math.Min(1, float64(p.Y/b.Size.Height)))
	} else {
		if b.Size.Width <= 0 {
			return 0, false
		}
		frac = math.Max(0, math.Min(1, float64(p.X/b.Size.Width)))
		if core.Untracked(s.cx, s.cx.Env().RTL) {
			frac = 1 - frac
		}
	}
	r := core.Untracked(s.cx, s.rng)
	lo, hi := r.Bounds()
	v := number.ValueAt(frac, lo, hi, number.Scale{})
	return roundPrecision(number.ScrubTo(v, r, number.ScrubOptions{}).Committed(), r.Step), true
}

func (s *sliderCtx) focusThumb() {
	if s.thumb != nil && !s.thumb.HoldsFocus() {
		s.thumb.Focus()
	}
}

func (s *sliderCtx) pan(ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if !s.root.editable() || s.dragging.GetUntracked() {
			return
		}
		s.start = s.root.peek()
		s.dragging.Set(true)
		s.root.beginDrag()
		s.focusThumb()
		if v, ok := s.at(ev.Position); ok {
			s.root.setChannel(s.ch, v, behavior.ReasonDrag)
		}
	case core.GestureChanged, core.GestureEnded:
		if !s.dragging.GetUntracked() {
			return
		}
		if v, ok := s.at(ev.Position); ok {
			s.root.setChannel(s.ch, v, behavior.ReasonDrag)
		}
		if ev.Phase == core.GestureEnded {
			s.dragging.Set(false)
			s.root.endDrag(behavior.ReasonDrag)
		}
	case core.GestureCancelled:
		if s.dragging.GetUntracked() {
			s.dragging.Set(false)
			s.root.cancelDrag(s.start)
		}
	}
}

// Slider is a 1D channel slider track. Channel defaults to ChannelHue and
// Orientation defaults to Horizontal.
type Slider struct {
	View core.View
	// Channel selects which color channel this slider controls (ChannelHue
	// when empty).
	Channel Channel
	// Orientation is Horizontal (default) or Vertical.
	Orientation Orientation
	// Step optionally overrides the channel's default step.
	Step float64
}

// Render implements core.Node.
func (s Slider) Render(cx *core.Scope) core.Node {
	r := use(cx, "Slider")
	ch := s.Channel
	if ch == "" {
		ch = ChannelHue
	}
	trackRef := primitive.RefOr(s.View.Ref)
	ctx := &sliderCtx{
		cx:       cx,
		root:     r,
		ch:       ch,
		orient:   s.Orientation,
		step:     s.Step,
		track:    trackRef,
		dragging: core.NewSignal(cx, false),
	}
	sliderKey.Provide(cx, ctx)

	v := s.View
	v.Ref = trackRef
	if v.Focusable == nil {
		v.NoFocus = true
	}
	if v.PanActivation == (core.PanActivation{}) {
		if s.Orientation == Vertical {
			v.PanActivation = core.PanActivation{ActiveOffsetY: 1}
		} else {
			v.PanActivation = core.PanActivation{ActiveOffsetX: 1}
		}
	}
	origPress := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if !ev.Keyboard && r.editable() {
			if val, ok := ctx.at(ev.Position); ok {
				ctx.focusThumb()
				r.setChannel(ch, val, behavior.ReasonTrackPress)
			}
		}
		if origPress != nil {
			origPress(ev)
		}
	}
	origPan := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		ctx.pan(ev)
		if origPan != nil {
			origPan(ev)
		}
	}
	v.PartStates = primitive.MergeStates(v.PartStates, func() core.PartStates {
		ps := partStates(r.outOfGamut(), ctx.dragging.Get(), false, false, s.Orientation.String())
		ps.Disabled = r.comp.Disabled()
		if r.comp.ReadOnly() {
			ps.Data = append(ps.Data, "readonly")
		}
		return ps
	})
	return primitive.TrackInput(cx, v)
}

// SliderThumb is the focusable handle inside Slider. It exposes
// RoleAdjustable with the channel's range and formatted value text, handles
// arrow keys (RTL-aware when Horizontal), Shift ×10, PageUp/PageDown (a tenth
// of the range) and Home/End, and supports increment/decrement accessibility
// actions.
type SliderThumb struct {
	View core.View
}

// Render implements core.Node.
func (t SliderThumb) Render(cx *core.Scope) core.Node {
	ctx := sliderKey.Use(cx)
	if ctx == nil {
		panic("colorpicker.SliderThumb must be rendered inside colorpicker.Slider")
	}
	r := ctx.root
	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	ctx.thumb = v.Ref
	r.notePrimary(v.Ref)
	if v.Role == core.RoleNone {
		v.Role = core.RoleAdjustable
	}
	if v.Label == "" && v.LabelFunc == nil {
		v.LabelFunc = func() string {
			return specFor(ctx.ch, r.space()).label
		}
	}
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue {
			rng := ctx.rng()
			lo, hi := rng.Bounds()
			cur := ctx.value()
			return core.AccessibilityValue{
				Min:  float32(lo),
				Max:  float32(hi),
				Now:  float32(cur),
				Text: formatChannelValue(ctx.ch, cur, r.space()),
			}
		}
	}
	if v.AccessibilityActions == nil && v.AccessibilityActionsFunc == nil {
		v.AccessibilityActions = []core.AccessibilityAction{
			{Name: core.ActionIncrement},
			{Name: core.ActionDecrement},
		}
	}
	if v.Focusable == nil {
		v.Focusable = func() bool { return !r.comp.Disabled() }
	}
	if v.Disabled == nil {
		v.Disabled = r.comp.Disabled
	}
	origAction := v.OnAccessibilityAction
	v.OnAccessibilityAction = func(name string) {
		if r.editable() {
			rng := core.Untracked(cx, ctx.rng)
			cur := r.channelValue(r.peek(), ctx.ch)
			switch name {
			case core.ActionIncrement:
				r.setChannel(ctx.ch, roundPrecision(number.StepValue(cur, 1, rng), rng.Step), behavior.ReasonIncrementPress)
			case core.ActionDecrement:
				r.setChannel(ctx.ch, roundPrecision(number.StepValue(cur, -1, rng), rng.Step), behavior.ReasonDecrementPress)
			}
		}
		if origAction != nil {
			origAction(name)
		}
	}
	origKey := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if !ctx.dragging.GetUntracked() {
			rtl := ctx.orient == Horizontal && core.Untracked(cx, cx.Env().RTL)
			rng := core.Untracked(cx, ctx.rng)
			cur := r.channelValue(r.peek(), ctx.ch)
			if next, ok := stepChannel(cur, ev, rng, number.KeyOptions{
				Arrows: number.ArrowsBoth,
				RTL:    rtl,
			}); ok {
				if r.editable() {
					r.setChannel(ctx.ch, next, behavior.ReasonStepKey)
				}
				return true
			}
		}
		return origKey != nil && origKey(ev)
	}
	v.PartStates = primitive.MergeStates(v.PartStates, func() core.PartStates {
		ps := partStates(r.outOfGamut(), ctx.dragging.Get(), false, false, ctx.orient.String())
		ps.Disabled = r.comp.Disabled()
		if r.comp.ReadOnly() {
			ps.Data = append(ps.Data, "readonly")
		}
		return ps
	})
	return primitive.TrackInput(cx, v)
}
