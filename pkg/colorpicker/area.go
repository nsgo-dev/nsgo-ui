package colorpicker

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/color"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

var areaKey = core.NewKey[*areaCtx]("nsgo-ui/colorpicker.area", nil)

type areaCtx struct {
	root *root
	area *behavior.Area
	xCh  func() Channel
	yCh  func() Channel
	step float64
	drag bool
}

// AreaState exposes reactive 2D surface state to styled views inside Area via
// AreaStateOf.
type AreaState struct {
	ctx *areaCtx
}

// AreaStateOf returns the reactive AreaState of the enclosing Area, or nil
// outside one.
func AreaStateOf(cx *core.Scope) *AreaState {
	a := areaKey.Use(cx)
	if a == nil {
		return nil
	}
	return &AreaState{ctx: a}
}

// ThumbAt returns where to place AreaThumb's middle as fractions of the
// surface's width from its left (mirrored in RTL) and height from its top.
// Tracked.
func (s *AreaState) ThumbAt() (left, top float64) { return s.ctx.area.ThumbAt() }

// Fractions returns the current values as 0..1 fractions along X and Y.
// Tracked.
func (s *AreaState) Fractions() (x, y float64) { return s.ctx.area.Fractions() }

// Dragging reports whether a pointer is dragging on the surface. Tracked.
func (s *AreaState) Dragging() bool { return s.ctx.area.Dragging() }

// XChannel returns the channel controlled along the horizontal axis. Tracked.
func (s *AreaState) XChannel() Channel { return s.ctx.xCh() }

// YChannel returns the channel controlled along the vertical axis. Tracked.
func (s *AreaState) YChannel() Channel { return s.ctx.yCh() }

// Area is the 2D color selection surface built on behavior.Area. When
// XChannel or YChannel is empty, it chooses the active space's natural pair
// (S/V for HSV, S/L for HSL, R/G for SRGB, C/L for OKLCH).
type Area struct {
	View core.View
	// XChannel and YChannel override the default axes for the active space.
	XChannel Channel
	YChannel Channel
	// Step optionally overrides the default keyboard step on both axes.
	Step float64
}

// Render implements core.Node.
func (a Area) Render(cx *core.Scope) core.Node {
	r := use(cx, "Area")
	xCh := func() Channel {
		if a.XChannel != "" {
			return a.XChannel
		}
		x, _ := defaultAreaChannels(r.space())
		return x
	}
	yCh := func() Channel {
		if a.YChannel != "" {
			return a.YChannel
		}
		_, y := defaultAreaChannels(r.space())
		return y
	}
	var ctx *areaCtx
	area := behavior.NewArea(cx, behavior.AreaOptions{
		Value: func() behavior.AreaValue {
			c := r.value()
			return behavior.AreaValue{
				X: r.channelValue(c, xCh()),
				Y: r.channelValue(c, yCh()),
			}
		},
		X: func() number.Range { return r.channelRange(xCh(), a.Step) },
		Y: func() number.Range { return r.channelRange(yCh(), a.Step) },
		ValueText: func(v behavior.AreaValue) string {
			sp := r.space()
			xc, yc := xCh(), yCh()
			xs, ys := specFor(xc, sp), specFor(yc, sp)
			return fmt.Sprintf("%s %s, %s %s",
				xs.label, formatChannelValue(xc, v.X, sp),
				ys.label, formatChannelValue(yc, v.Y, sp))
		},
		Disabled: func() bool { return r.comp.Disabled() || r.comp.ReadOnly() },
		OnChange: func(v behavior.AreaValue, reason behavior.Reason) {
			if reason == behavior.ReasonDrag && !ctx.drag {
				ctx.drag = true
				r.beginDrag()
			}
			r.setChannels(xCh(), v.X, yCh(), v.Y, reason)
		},
		OnCommit: func(_ behavior.AreaValue, reason behavior.Reason) {
			if ctx.drag {
				ctx.drag = false
				r.endDrag(reason)
			}
		},
	})
	ctx = &areaCtx{root: r, area: area, xCh: xCh, yCh: yCh, step: a.Step}
	areaKey.Provide(cx, ctx)

	v := area.BindSurface(a.View)
	// Handle gesture cancellation so dragging state and state.Begin are cleaned up.
	origPan := v.OnPan
	var dragStart color.Color
	v.OnPan = func(ev core.PanEvent) {
		if ev.Phase == core.GestureBegan && r.editable() {
			dragStart = r.peek()
		}
		if origPan != nil {
			origPan(ev)
		}
		if ev.Phase == core.GestureCancelled && ctx.drag {
			ctx.drag = false
			r.cancelDrag(dragStart)
		}
	}
	v.PartStates = primitive.MergeStates(v.PartStates, func() core.PartStates {
		ps := partStates(r.outOfGamut(), area.Dragging(), false, false, "")
		ps.Disabled = r.comp.Disabled()
		if r.comp.ReadOnly() {
			ps.Data = append(ps.Data, "readonly")
		}
		return ps
	})
	return primitive.TrackInput(cx, v)
}

// AreaThumb is the focusable handle inside Area. Arrow keys step X and Y
// (mirrored in RTL), Shift multiplies by 10, PageUp/PageDown step Y by a
// tenth of its range, and Home/End jump X to its bounds.
type AreaThumb struct {
	View core.View
}

// Render implements core.Node.
func (t AreaThumb) Render(cx *core.Scope) core.Node {
	ctx := areaKey.Use(cx)
	if ctx == nil {
		panic("colorpicker.AreaThumb must be rendered inside colorpicker.Area")
	}
	r := ctx.root
	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	r.notePrimary(v.Ref)
	if v.Label == "" && v.LabelFunc == nil {
		v.LabelFunc = func() string {
			sp := r.space()
			xs, ys := specFor(ctx.xCh(), sp), specFor(ctx.yCh(), sp)
			return xs.label + " and " + ys.label
		}
	}
	// ReadOnly keeps the thumb focusable while blocking edits.
	if v.Focusable == nil {
		v.Focusable = func() bool { return !r.comp.Disabled() }
	}
	if v.Disabled == nil {
		v.Disabled = r.comp.Disabled
	}
	v = ctx.area.BindThumb(v)
	// Intercept PageUp/PageDown before behavior.Area so Y always steps by
	// exactly a tenth of its range even on channels where 10*Step != (Max-Min)/10.
	boundKey := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if (ev.Key == "pageup" || ev.Key == "pagedown") && !ev.Modifiers.Control && !ev.Modifiers.Platform {
			if r.editable() && !ctx.area.Dragging() {
				yc := core.Untracked(cx, ctx.yCh)
				rng := core.Untracked(cx, func() number.Range { return r.channelRange(yc, ctx.step) })
				cur := r.channelValue(r.peek(), yc)
				if next, ok := stepChannel(cur, ev, rng, number.KeyOptions{Arrows: number.ArrowsVertical}); ok {
					r.setChannel(yc, next, behavior.ReasonStepKey)
				}
				return true
			}
		}
		return boundKey != nil && boundKey(ev)
	}
	v.PartStates = primitive.MergeStates(v.PartStates, func() core.PartStates {
		ps := partStates(r.outOfGamut(), ctx.area.Dragging(), false, false, "")
		ps.Disabled = r.comp.Disabled()
		if r.comp.ReadOnly() {
			ps.Data = append(ps.Data, "readonly")
		}
		return ps
	})
	return primitive.TrackInput(cx, v)
}
