package primitive

import (
	"github.com/nsgo-dev/nsgo/core"
)

// ActivationDirection is where the item a selection moved to lies on
// screen from the item selected before it.
type ActivationDirection uint8

const (
	// ActivationNone is a first selection, or one whose items were not
	// laid out.
	ActivationNone ActivationDirection = iota
	ActivationLeft
	ActivationRight
	ActivationUp
	ActivationDown
)

func (d ActivationDirection) String() string {
	switch d {
	case ActivationLeft:
		return "left"
	case ActivationRight:
		return "right"
	case ActivationUp:
		return "up"
	case ActivationDown:
		return "down"
	}
	return "none"
}

// Data returns the data state styles read for d: activation-direction
// with d's name, "activation-direction=left" to "activation-direction=down"
// or "activation-direction=none", which [&[data-activation-direction=left]]:
// classes read.
func (d ActivationDirection) Data() []string {
	return []string{DataValue(DataActivationDirection, d.String())}
}

// IndicatorOptions configures an Indicator.
type IndicatorOptions struct {
	// Container is the element the items and the indicator are in; the
	// rectangles are measured from its top left corner.
	Container *core.Ref
	// Selected returns the Ref of the selected item, nil while none is.
	// It is read in a reactive computation.
	Selected func() *core.Ref
}

// Indicator follows the rectangle of a component's selected item, as the
// sliding underline of tabs or the thumb of a segmented control, and of
// the item the pointer rests on. Items report their layout and hover
// through BindItem; the part drawing it is bound with Bind.
type Indicator struct {
	cx       *core.Scope
	opts     IndicatorOptions
	rect     *core.Signal[core.Bounds]
	shown    *core.Signal[bool]
	hover    *core.Signal[*core.Ref]
	hoverAt  *core.Signal[core.Bounds]
	dir      *core.Signal[ActivationDirection]
	measured *core.Ref
	posted   bool
}

var indicatorKey = core.NewKey[*Indicator]("nsgo-ui/primitive.Indicator", nil)

// NewIndicator creates an Indicator owned by cx.
func NewIndicator(cx *core.Scope, opts IndicatorOptions) *Indicator {
	i := &Indicator{
		cx:      cx,
		opts:    opts,
		rect:    core.NewSignal(cx, core.Bounds{}),
		shown:   core.NewSignal(cx, false),
		hover:   core.NewSignal[*core.Ref](cx, nil),
		hoverAt: core.NewSignal(cx, core.Bounds{}),
		dir:     core.NewSignal(cx, ActivationNone),
	}
	cx.Effect(func() {
		opts.Selected()
		i.hover.Get()
		cx.Untrack(i.Measure)
	})
	return i
}

// SetContainer makes ref the container the rectangles are measured from,
// as a list part adopting its caller's Ref does.
func (i *Indicator) SetContainer(ref *core.Ref) {
	if ref != i.opts.Container {
		i.opts.Container = ref
		i.Measure()
	}
}

// Provide makes i what IndicatorOf returns under cx.
func (i *Indicator) Provide(cx *core.Scope) { indicatorKey.Provide(cx, i) }

// Vars returns the selected item's rectangle in the container as styling
// variables named prefix-left, -top, -width, -height, -right and -bottom,
// in points; prefix is "active-tab" for tabs.
func (i *Indicator) Vars(prefix string) Vars {
	rect := func(fn func(b, in core.Bounds) core.Points) func() float64 {
		return func() float64 {
			var in core.Bounds
			if i.opts.Container != nil {
				in, _ = i.opts.Container.Bounds()
			}
			return float64(fn(i.Rect(), in))
		}
	}
	return Vars{
		prefix + "-left":   rect(func(b, _ core.Bounds) core.Points { return b.Origin.X }),
		prefix + "-top":    rect(func(b, _ core.Bounds) core.Points { return b.Origin.Y }),
		prefix + "-width":  rect(func(b, _ core.Bounds) core.Points { return b.Size.Width }),
		prefix + "-height": rect(func(b, _ core.Bounds) core.Points { return b.Size.Height }),
		prefix + "-right": rect(func(b, in core.Bounds) core.Points {
			return in.Size.Width - b.Origin.X - b.Size.Width
		}),
		prefix + "-bottom": rect(func(b, in core.Bounds) core.Points {
			return in.Size.Height - b.Origin.Y - b.Size.Height
		}),
	}
}

// IndicatorOf returns the Indicator a component part provides to the
// views inside it, as tabs.Indicator and segmented.Indicator do, or nil.
func IndicatorOf(cx *core.Scope) *Indicator { return indicatorKey.Use(cx) }

// Measure measures the rectangles again once the changes made so far are
// laid out. Items bound with BindItem call it as they move or resize.
func (i *Indicator) Measure() {
	if i.posted {
		return
	}
	i.posted = true
	i.cx.Post(func() {
		i.posted = false
		i.measure()
	})
}

// within returns the rectangle of ref in the container.
func (i *Indicator) within(ref *core.Ref) (core.Bounds, bool) {
	if ref == nil {
		return core.Bounds{}, false
	}
	b, ok := ref.Bounds()
	if !ok {
		return core.Bounds{}, false
	}
	if c := i.opts.Container; c != nil {
		if cb, ok := c.Bounds(); ok {
			b.Origin.X -= cb.Origin.X
			b.Origin.Y -= cb.Origin.Y
		}
	}
	return b, true
}

func (i *Indicator) measure() {
	sel := core.Untracked(i.cx, i.opts.Selected)
	b, ok := i.within(sel)
	if ok {
		if prev := i.measured; prev != nil && prev != sel && i.shown.GetUntracked() {
			i.dir.Set(direction(i.rect.GetUntracked(), b))
		}
		i.measured = sel
		i.rect.Set(b)
	}
	i.shown.Set(ok)
	if h, ok := i.within(i.hover.GetUntracked()); ok {
		i.hoverAt.Set(h)
	}
}

// direction is where to lies from from: the axis it moved further along.
func direction(from, to core.Bounds) ActivationDirection {
	cx := func(b core.Bounds) float64 { return float64(b.Origin.X) + float64(b.Size.Width)/2 }
	cy := func(b core.Bounds) float64 { return float64(b.Origin.Y) + float64(b.Size.Height)/2 }
	dx, dy := cx(to)-cx(from), cy(to)-cy(from)
	abs := func(f float64) float64 {
		if f < 0 {
			return -f
		}
		return f
	}
	switch {
	case dx == 0 && dy == 0:
		return ActivationNone
	case abs(dx) >= abs(dy) && dx < 0:
		return ActivationLeft
	case abs(dx) >= abs(dy):
		return ActivationRight
	case dy < 0:
		return ActivationUp
	}
	return ActivationDown
}

// Rect returns the selected item's rectangle in the container, tracked.
func (i *Indicator) Rect() core.Bounds { return i.rect.Get() }

// Shown reports whether an item is selected and laid out, tracked.
func (i *Indicator) Shown() bool { return i.shown.Get() }

// Hovered reports whether the pointer rests on an item, tracked.
func (i *Indicator) Hovered() bool { return i.hover.Get() != nil }

// HoverRect returns the rectangle of the item the pointer rests on, or the
// selected item's while it rests on none, tracked.
func (i *Indicator) HoverRect() core.Bounds {
	if i.hover.Get() != nil {
		return i.hoverAt.Get()
	}
	return i.rect.Get()
}

// Direction returns where the selected item lies from the one selected
// before it, tracked.
func (i *Indicator) Direction() ActivationDirection { return i.dir.Get() }

// BindItem makes v an item whose layout and hover the Indicator follows.
func (i *Indicator) BindItem(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	v.OnLayout = Chain(func(core.Bounds) { i.Measure() }, v.OnLayout)
	v.OnMouseEnter = Chain(func(core.MouseEvent) { i.hover.Set(ref) }, v.OnMouseEnter)
	v.OnMouseLeave = Chain(func(core.MouseEvent) {
		if i.hover.GetUntracked() == ref {
			i.hover.Set(nil)
		}
	}, v.OnMouseLeave)
	return v
}

// BindContainer makes v the container whose layout changes move the items.
func (i *Indicator) BindContainer(v core.View) core.View {
	v.OnLayout = Chain(func(core.Bounds) { i.Measure() }, v.OnLayout)
	return v
}

// Bind places v over the selected item, or over the hovered one with
// followHover: absolutely positioned at its rectangle (the caller's style
// sets the rest, such as an underline's height and bottom edge, after
// Left, Top, Width and Height, which it may override), hidden from
// assistive technology and out of the focus order. It shows the
// activation-direction data state and "hovering" while
// following the pointer; it is hidden while no item is selected.
func (i *Indicator) Bind(v core.View, followHover bool) core.View {
	rect := i.Rect
	if followHover {
		rect = i.HoverRect
	}
	style, base := v.StyleFunc, v.Style
	v.StyleFunc = func() core.Style {
		b := rect()
		s := core.Style{
			Position: core.Absolute,
			Left:     core.Pt(b.Origin.X),
			Top:      core.Pt(b.Origin.Y),
			Width:    core.Pt(b.Size.Width),
			Height:   core.Pt(b.Size.Height),
		}.Merge(base)
		if style != nil {
			s = s.Merge(style())
		}
		if !i.Shown() {
			s.Display = core.DisplayNone
		}
		return s
	}
	return Part{
		NoFocus: true,
		Hidden:  func() bool { return true },
		PartStates: func() core.PartStates {
			data := i.Direction().Data()
			if followHover && i.Hovered() {
				data = append(data, "hovering")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
}

// Mirror flips v horizontally in right-to-left layouts, with the "mirror"
// data state, for an icon pointing along the text, such as an arrow or a
// chevron.
func Mirror(cx *core.Scope, v core.View) core.View {
	env := cx.Env()
	style, base := v.StyleFunc, v.Style
	v.StyleFunc = func() core.Style {
		s := base
		if style != nil {
			s = style()
		}
		if env.RTL() {
			s = s.Merge(core.Style{Transform: core.Transform{ScaleX: -1, ScaleY: 1}})
		}
		return s
	}
	return Part{PartStates: func() core.PartStates {
		if env.RTL() {
			return core.PartStates{Data: []string{"mirror"}}
		}
		return core.PartStates{}
	}}.Bind(v)
}
