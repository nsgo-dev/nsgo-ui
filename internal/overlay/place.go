package overlay

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Placement places anchored content.
type Placement struct {
	// Side is the side of the anchor the content goes on, flipped to the
	// opposite one when there is no room; Align its alignment along it,
	// centered when 0.
	Side  behavior.Side
	Align core.Align
	// SideOffset is the gap to the anchor; AlignOffset moves the content
	// along the side, toward the end in the layout's direction.
	SideOffset, AlignOffset core.Points
	// CollisionPadding keeps the content off the window's edges.
	CollisionPadding core.Points
	// Anchor is what the content is placed against; the trigger that
	// opened it when zero.
	Anchor behavior.Anchor
	// ArrowPadding keeps the Arrow part off the content's corners.
	ArrowPadding core.Points
	// HoldToRoom keeps the content no taller than the room on its side.
	HoldToRoom bool
	// Presentation is PresentPopover unless the content may be a sheet.
	Presentation behavior.Presentation
	// PointerEvents is the overlay's, as core.Overlay's.
	PointerEvents core.PointerEvents
	// Wrap, when set, binds the panel after the overlay has, as a hover
	// popup's content binding.
	Wrap func(core.View) core.View
	// Cover, when set and CoverShown reports true, is a view inside the
	// content laid over the anchor, as a select's chosen row lies over its
	// trigger, in place of Side and Align (core.Overlay's Cover).
	Cover      *core.Ref
	CoverShown func() bool
	// FollowsTrigger puts the content right after the view rendered before
	// it, its trigger, in the Tab order, as a non-modal RoleDialog layer
	// named as the overlay is: a hover card the focus moves into with Tab.
	FollowsTrigger bool
}

// Or returns p with the former placement fields filling Side, SideOffset
// and CollisionPadding where those are zero.
func (p Placement) Or(placement core.Placement, offset, margin core.Points) Placement {
	if p.Side == behavior.SideDefault {
		p.Side = behavior.SideOf(placement)
	}
	if p.SideOffset == 0 {
		p.SideOffset = offset
	}
	if p.CollisionPadding == 0 {
		p.CollisionPadding = margin
	}
	return p
}

// Anchored renders v as the overlay's panel with role, placed against its
// anchor as p says, or presented as a sheet along the window's bottom. Its
// parts read where it went from Position, and it closes for
// ReasonAnchorHidden once its anchor leaves the window or unmounts.
func (r *Root) Anchored(cx *core.Scope, p Placement, v core.View, role core.Role) core.Node {
	r.anchored = true
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	env := cx.Env()
	if p.Presentation != behavior.PresentPopover {
		cx.Effect(func() {
			sheet := p.Presentation.Resolve(env.Window().Width, env.Pointer()) == behavior.PresentSheet
			cx.Untrack(func() { r.sheet.Set(sheet) })
		})
		cx.Cleanup(func() {
			if !r.cx.Disposed() {
				r.sheet.Set(false)
			}
		})
	}
	wrap := func(cx *core.Scope, v core.View) core.View {
		v = r.Panel(cx, v, role)
		if p.Wrap != nil {
			v = p.Wrap(v)
		}
		return v
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if r.sheet.Get() {
			return r.sheetLayer(cx, wrap(cx, r.swipeDown(cx).Bind(v)), role)
		}
		rtl := env.RTL()
		anchor := p.Anchor.Ref
		content := false
		if anchor == nil && p.Anchor.Bounds == nil {
			anchor, content = r.AnchorRef(), true
		}
		side := p.Side.Or(behavior.SideBottom).Physical(rtl)
		var shift core.Transform
		if side.Vertical() {
			shift.TranslateX = p.AlignOffset
			if rtl {
				shift.TranslateX = -p.AlignOffset
			}
		} else {
			shift.TranslateY = p.AlignOffset
		}
		layer := new(core.Ref)
		bounds := func() (core.Bounds, bool) {
			if anchor != nil {
				return anchor.Bounds()
			}
			return p.Anchor.Bounds(), true
		}
		o := core.Overlay{
			Ref:           layer,
			Anchor:        anchor,
			AnchorContent: content,
			AnchorBounds:  p.Anchor.Bounds,
			Placement:     side.Placement(),
			Align:         p.Align,
			Offset:        p.SideOffset,
			Margin:        p.CollisionPadding,
			HoldToRoom:    p.HoldToRoom,
			Cover:         p.Cover,
			CoverShown:    p.CoverShown,
			PointerEvents: p.PointerEvents,
			Style:         core.Style{Transform: shift},
			OnPosition: func(pos core.OverlayPosition) {
				r.placed(pos, layer, bounds, p, core.Point{X: shift.TranslateX, Y: shift.TranslateY}, anchor != nil)
			},
			Children: []core.Node{wrap(cx, v)},
		}
		if p.FollowsTrigger {
			o.Role, o.LabelFunc = core.RoleDialog, r.comp.Label
		}
		return r.Layer(o)
	})
}

// sheetLayer lays panel, of role, along the bottom of the window. A sheet
// is modal, so a panel without a dialog role, such as a menu, lies in a
// RoleDialog named as the overlay is, which screen readers keep to.
func (r *Root) sheetLayer(cx *core.Scope, panel core.View, role core.Role) core.Node {
	o := core.Overlay{
		Style:         sheet,
		PointerEvents: core.PointerEventsBoxNone,
		Children:      []core.Node{panel},
	}
	if role != core.RoleDialog && role != core.RoleAlertDialog {
		o.Role, o.LabelFunc = core.RoleDialog, r.comp.Label
	}
	return r.Layer(o)
}

var sheet = Cover.Merge(core.Style{Direction: core.Column, JustifyContent: core.JustifyEnd, AlignItems: core.AlignStretch})

// swipeDown closes the overlay for ReasonSwipe as its sheet is swiped down,
// unless it is not dismissible.
func (r *Root) swipeDown(cx *core.Scope) *behavior.Swipe {
	return behavior.NewSwipe(cx, behavior.SwipeOptions{
		Directions: behavior.SwipeDown,
		Disabled:   func() bool { return !r.Open() },
		OnSwipe: func(e behavior.SwipeEvent) {
			if e.Direction == behavior.SwipeDown {
				r.dismiss.Dismiss(behavior.ReasonSwipe)
			}
		},
	})
}

// SwipeDismiss returns a Swipe that dismisses the overlay for ReasonSwipe
// as its panel is swiped in the direction close gives for the layout,
// unless it is not dismissible.
func (r *Root) SwipeDismiss(cx *core.Scope, dirs behavior.SwipeDirection, close func(rtl bool) behavior.SwipeDirection) *behavior.Swipe {
	env := cx.Env()
	return behavior.NewSwipe(cx, behavior.SwipeOptions{
		Directions: dirs,
		Disabled:   func() bool { return !r.Open() },
		OnSwipe: func(e behavior.SwipeEvent) {
			if e.Direction == close(core.Untracked(cx, env.RTL)) {
				r.dismiss.Dismiss(behavior.ReasonSwipe)
			}
		},
	})
}

// placed records where the content went and closes the overlay when its
// anchor element has left the window.
func (r *Root) placed(pos core.OverlayPosition, layer *core.Ref, anchor func() (core.Bounds, bool), p Placement, shift core.Point, element bool) {
	ob, ok := layer.Bounds()
	if !ok {
		ob = pos.Bounds
	}
	ob.Origin.X += shift.X
	ob.Origin.Y += shift.Y
	ab, ok := anchor()
	if element && (!ok || r.offWindow(ab)) {
		r.anchorGone(func() bool {
			b, ok := anchor()
			return !ok || r.offWindow(b)
		})
		return
	}
	side := behavior.SideOf(pos.Placement)
	align := p.Align
	if align != core.AlignStart && align != core.AlignEnd {
		align = core.AlignCenter
	}
	at := core.Point{X: ab.Origin.X + ab.Size.Width/2 - ob.Origin.X, Y: ab.Origin.Y + ab.Size.Height/2 - ob.Origin.Y}
	at.X = clamp(at.X, 0, ob.Size.Width)
	at.Y = clamp(at.Y, 0, ob.Size.Height)
	out := behavior.Position{
		Placed: true, Side: side, Align: align,
		AvailableWidth: pos.Available.Width, AvailableHeight: pos.Available.Height,
		AnchorWidth: ab.Size.Width, AnchorHeight: ab.Size.Height,
	}
	length, center := ob.Size.Height, at.Y
	switch side {
	case behavior.SideBottom:
		out.TransformOrigin = core.Point{X: at.X}
		length, center = ob.Size.Width, at.X
	case behavior.SideTop:
		out.TransformOrigin = core.Point{X: at.X, Y: ob.Size.Height}
		length, center = ob.Size.Width, at.X
	case behavior.SideRight:
		out.TransformOrigin = core.Point{Y: at.Y}
	case behavior.SideLeft:
		out.TransformOrigin = core.Point{X: ob.Size.Width, Y: at.Y}
	}
	if r.arrow != nil {
		if b, ok := r.arrow.Bounds(); ok {
			size := b.Size.Height
			if side.Vertical() {
				size = b.Size.Width
			}
			lo, hi := p.ArrowPadding, max(length-p.ArrowPadding-size, p.ArrowPadding)
			off := center - size/2
			out.ArrowOffset = clamp(off, lo, hi)
			out.ArrowClamped = off < lo-0.5 || off > hi+0.5
		}
	}
	r.pos.Set(out)
}

// offWindow reports whether b, an anchor's surface bounds, is hidden: no
// size, or wholly outside the window.
func (r *Root) offWindow(b core.Bounds) bool {
	if b.Size.Width <= 0 && b.Size.Height <= 0 {
		return true
	}
	w := core.Untracked(r.cx, r.cx.Env().Window)
	if w.Width <= 0 || w.Height <= 0 {
		return false
	}
	return b.Origin.X+b.Size.Width <= 0 || b.Origin.Y+b.Size.Height <= 0 ||
		b.Origin.X >= w.Width || b.Origin.Y >= w.Height
}

// Arrow binds v as the arrow pointing from the anchored content at its
// anchor: it lies outside the panel's edge facing the anchor, at
// Position.ArrowOffset along it, and shows the "side-*" data states and
// "clamped" when it cannot point at the anchor's center. Render it inside
// the panel; it is hidden in a sheet.
func (r *Root) Arrow(cx *core.Scope, v core.View) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	r.arrow = ref
	cx.Cleanup(func() {
		if r.arrow == ref {
			r.arrow = nil
		}
	})
	style := v.StyleFunc
	v.StyleFunc = func() core.Style {
		s := v.Style
		if style != nil {
			s = s.Merge(style())
		}
		pos := r.pos.Get()
		s.Position = core.Absolute
		at := core.Pt(pos.ArrowOffset)
		switch pos.Side.Or(behavior.SideBottom) {
		case behavior.SideBottom:
			s.Bottom, s.Left = core.Pct(100), at
		case behavior.SideTop:
			s.Top, s.Left = core.Pct(100), at
		case behavior.SideRight:
			s.Right, s.Top = core.Pct(100), at
		case behavior.SideLeft:
			s.Left, s.Top = core.Pct(100), at
		}
		if r.sheet.Get() || !pos.Placed {
			s.Display = core.DisplayNone
		}
		return s
	}
	v.NoFocus = true
	return primitive.Part{
		Hidden: func() bool { return true },
		PartStates: func() core.PartStates {
			pos := r.pos.Get()
			data := []string{primitive.DataValue(primitive.DataSide, pos.Side.Or(behavior.SideBottom).String())}
			if pos.ArrowClamped {
				data = append(data, "clamped")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
}

func clamp(v, lo, hi core.Points) core.Points { return max(min(v, hi), lo) }

func alignName(a core.Align) string {
	switch a {
	case core.AlignStart:
		return "start"
	case core.AlignEnd:
		return "end"
	}
	return "center"
}
