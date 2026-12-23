package imagecropper

import (
	stdimage "image"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/image"
	"github.com/nsgo-dev/nsgo/core"
)

// mergeStyle returns a StyleFunc applying fn over v's own style.
func mergeStyle(v core.View, fn func(s core.Style) core.Style) func() core.Style {
	own, ownFunc := v.Style, v.StyleFunc
	return func() core.Style {
		s := own
		if ownFunc != nil {
			s = s.Merge(ownFunc())
		}
		return fn(s)
	}
}

func place(s core.Style, b core.Bounds) core.Style {
	s.Position = core.Absolute
	s.Left, s.Top = core.Pt(b.Origin.X), core.Pt(b.Origin.Y)
	s.Width, s.Height = core.Pt(b.Size.Width), core.Pt(b.Size.Height)
	return s
}

// Viewport is the frame the image shows in: it clips its content, which
// holds the Image and the Selection, and takes the wheel, pinches and
// drags on it. It lays out left to right in RTL layouts too, and is no Tab
// stop unless its View says so.
type Viewport struct {
	View core.View
}

// Render implements core.Node.
func (p Viewport) Render(cx *core.Scope) core.Node {
	r := use(cx, "Viewport")
	v := p.View
	if v.Focusable == nil {
		v.Focusable = func() bool { return false }
	}
	v.StyleFunc = mergeStyle(v, func(s core.Style) core.Style {
		if s.Overflow == 0 {
			s.Overflow = core.Hidden
		}
		// The picture is physical: it, and the crop over it, do not
		// mirror in RTL layouts.
		s.LayoutDirection = core.DirectionLTR
		return s
	})
	v = r.vp.Bind(v)
	// A mouse wheel zooms; a touchpad's two fingers still pan.
	wheel := v.OnWheel
	v.OnWheel = func(ev core.WheelEvent) bool {
		if m := ev.Modifiers; !ev.Touchpad && !m.Control && !m.Platform && !m.Shift {
			ev.Modifiers.Control = true
		}
		return wheel(ev)
	}
	return primitive.Part{
		Slot:       primitive.Slot("image-cropper", "viewport"),
		PartStates: func() core.PartStates { return core.PartStates{Data: r.data()} },
	}.Bind(v)
}

// Image is the picture, placed, turned and mirrored as the crop says, in
// a view as large as the Viewport that shows the part's slot. It is
// hidden from screen readers unless it has a label. Without
// Root.ImageSize the size it loads is the image's.
type Image struct {
	View core.Image
}

// Render implements core.Node.
func (p Image) Render(cx *core.Scope) core.Node {
	r := use(cx, "Image")
	v := p.View
	if v.Label == "" && v.LabelFunc == nil {
		v.ElementsHidden = true
	}
	onLoad := v.OnLoad
	v.OnLoad = func(px core.Size) {
		r.loaded.Set(stdimage.Pt(int(math.Round(float64(px.Width))), int(math.Round(float64(px.Height)))))
		if onLoad != nil {
			onLoad(px)
		}
	}
	own, ownFunc := v.Style, v.StyleFunc
	v.StyleFunc = func() core.Style {
		s := own
		if ownFunc != nil {
			s = s.Merge(ownFunc())
		}
		size, c, val := r.size(), r.crop(), r.view()
		o := image.OrientedSize(size, c.Rotation)
		z := float64(val.Zoom)
		cx := float64(val.X) + float64(o.X)*z/2
		cy := float64(val.Y) + float64(o.Y)*z/2
		w, h := float64(size.X)*z, float64(size.Y)*z
		s = place(s, core.Bounds{Origin: core.Point{X: core.Points(cx - w/2), Y: core.Points(cy - h/2)},
			Size: core.Size{Width: core.Points(w), Height: core.Points(h)}})
		q := turns(c.Rotation)
		// The style scales before it turns: a flip after a quarter turn is
		// the other flip before it.
		fx, fy := c.FlipX, c.FlipY
		if q%2 == 1 {
			fx, fy = fy, fx
		}
		s.Transform.Rotate = float32(q * 90)
		s.Transform.ScaleX, s.Transform.ScaleY = 1, 1
		if fx {
			s.Transform.ScaleX = -1
		}
		if fy {
			s.Transform.ScaleY = -1
		}
		return s
	}
	// The picture sits in a view as large as the Viewport, which shows the
	// part's slot, as a core.Image shows no part states.
	return primitive.Part{Slot: primitive.Slot("image-cropper", "image")}.Bind(core.View{
		Style:    core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)},
		Children: []core.Node{v},
	})
}

// selectionRect returns the Selection's box in Viewport points. Tracked.
func (r *rootCtx) selectionRect() core.Bounds {
	c, val := r.shown(), r.view()
	z := float64(val.Zoom)
	return core.Bounds{
		Origin: core.Point{X: val.X + core.Points(c.X*z), Y: val.Y + core.Points(c.Y*z)},
		Size:   core.Size{Width: core.Points(c.Width * z), Height: core.Points(c.Height * z)},
	}
}

// Selection is the crop over the image, a slider whose value is its left
// edge and whose value text says the crop. It holds the Grid and the
// Handles, and is labeled "Crop" unless its View says otherwise.
type Selection struct {
	View core.View
}

// Render implements core.Node.
func (p Selection) Render(cx *core.Scope) core.Node {
	r := use(cx, "Selection")
	v := p.View
	v.StyleFunc = mergeStyle(v, func(s core.Style) core.Style { return place(s, r.selectionRect()) })
	v.AccessibilityValue = func() core.AccessibilityValue {
		c := r.shown()
		o := image.OrientedSize(r.size(), c.Rotation)
		return core.AccessibilityValue{Min: 0, Max: float32(max(0, float64(o.X)-c.Width)), Now: float32(c.X), Text: r.text(c)}
	}
	v.AccessibilityActions = []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}}
	action := v.OnAccessibilityAction
	v.OnAccessibilityAction = func(name string) {
		if !core.Untracked(cx, r.disabled) {
			switch name {
			case core.ActionIncrement:
				r.move(r.step(), 0, behavior.ReasonStepKey)
			case core.ActionDecrement:
				r.move(-r.step(), 0, behavior.ReasonStepKey)
			}
		}
		if action != nil {
			action(name)
		}
	}
	v = primitive.Part{
		Slot:     primitive.Slot("image-cropper", "selection"),
		Role:     core.RoleAdjustable,
		Label:    "Crop",
		Disabled: r.disabled,
		PartStates: func() core.PartStates {
			return core.PartStates{Data: r.partData()}
		},
	}.Bind(v)
	if r.rs != nil {
		v = r.rs.Bind(v, 0, behavior.ResizeMove)
	} else if v.Focusable == nil {
		v.Focusable = func() bool { return true }
	}
	own := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if r.selectionKey(ev) {
			return true
		}
		return own != nil && own(ev)
	}
	return primitive.TrackInput(cx, v)
}

// selectionKey moves the crop for an arrow, Page Up or Page Down (ten
// Steps right or left), Home or End, and takes the keys every part takes.
func (r *rootCtx) selectionKey(ev core.KeyEvent) bool {
	if core.Untracked(r.cx, r.disabled) || r.state.Interacting() {
		return false
	}
	m := ev.Modifiers
	if m.Control || m.Alt || m.Platform {
		return false
	}
	step := r.step()
	if m.Shift {
		step *= 10
	}
	var dx, dy float64
	switch ev.Key {
	case "left":
		dx = -step
	case "right":
		dx = step
	case "up":
		dy = -step
	case "down":
		dy = step
	case "pageup":
		dx = r.step() * 10
	case "pagedown":
		dx = -r.step() * 10
	case "home":
		dx = -far
	case "end":
		dx = far
	default:
		return r.key(ev)
	}
	r.move(dx, dy, behavior.ReasonMoveKey)
	r.announce(r.peek())
	return true
}

// Grid is a rule-of-thirds grid over the Selection, hidden from screen
// readers: Lines lines each way (2 when 0), each a copy of Line, one
// point thick unless Line's style sets its Width (vertical lines) and
// Height (horizontal ones).
type Grid struct {
	View  core.View
	Line  core.View
	Lines int
}

// Render implements core.Node.
func (p Grid) Render(cx *core.Scope) core.Node {
	r := use(cx, "Grid")
	v := p.View
	n := p.Lines
	if n <= 0 {
		n = 2
	}
	v.StyleFunc = mergeStyle(v, func(s core.Style) core.Style {
		s.Position = core.Absolute
		s.Left, s.Top, s.Right, s.Bottom = core.Pt(0), core.Pt(0), core.Pt(0), core.Pt(0)
		return s
	})
	v.AccessibilityElementsHidden = func() bool { return true }
	v.NoFocus = true
	children := slices.Clone(v.Children)
	for i := 1; i <= n; i++ {
		at := core.Pct(float32(i) * 100 / float32(n+1))
		for _, vertical := range []bool{true, false} {
			line := p.Line
			line.PartStates = primitive.MergeStates(primitive.SlotStates(primitive.Slot("image-cropper", "grid-line")), line.PartStates)
			line.StyleFunc = mergeStyle(line, func(s core.Style) core.Style {
				s.Position = core.Absolute
				if vertical {
					s.Left, s.Top, s.Bottom = at, core.Pt(0), core.Pt(0)
					if s.Width == (core.Length{}) {
						s.Width = core.Pt(1)
					}
					s.Height = core.Length{}
				} else {
					s.Top, s.Left, s.Right = at, core.Pt(0), core.Pt(0)
					if s.Height == (core.Length{}) {
						s.Height = core.Pt(1)
					}
					s.Width = core.Length{}
				}
				return s
			})
			children = append(children, line)
		}
	}
	v.Children = children
	return primitive.Part{
		Slot:       primitive.Slot("image-cropper", "grid"),
		PartStates: func() core.PartStates { return core.PartStates{Data: r.data()} },
	}.Bind(v)
}

// Handle is a handle on an edge or a corner of the Selection that resizes
// the crop in ModeBox; ModeFrame renders none. Place it inside the
// Selection, which centers it on its Position. It is a slider whose value
// is the crop's width, or its height for ResizeN and ResizeS, labeled by
// its position ("Resize top left") unless its View says otherwise.
type Handle struct {
	View     core.View
	Position behavior.ResizeHandle
}

var handleNames = map[behavior.ResizeHandle]string{
	behavior.ResizeN: "top", behavior.ResizeS: "bottom", behavior.ResizeE: "right", behavior.ResizeW: "left",
	behavior.ResizeNE: "top right", behavior.ResizeNW: "top left", behavior.ResizeSE: "bottom right", behavior.ResizeSW: "bottom left",
}

// outward returns the way handle h moves to grow the crop.
func outward(h behavior.ResizeHandle) core.Point {
	switch h {
	case behavior.ResizeN:
		return core.Point{Y: -1}
	case behavior.ResizeS:
		return core.Point{Y: 1}
	case behavior.ResizeE:
		return core.Point{X: 1}
	case behavior.ResizeW:
		return core.Point{X: -1}
	case behavior.ResizeNE:
		return core.Point{X: 1, Y: -1}
	case behavior.ResizeNW:
		return core.Point{X: -1, Y: -1}
	case behavior.ResizeSE:
		return core.Point{X: 1, Y: 1}
	case behavior.ResizeSW:
		return core.Point{X: -1, Y: 1}
	}
	return core.Point{}
}

// at returns where handle h sits on a box of size s.
func at(h behavior.ResizeHandle, s core.Size) core.Point {
	d := outward(h)
	return core.Point{X: s.Width * (d.X + 1) / 2, Y: s.Height * (d.Y + 1) / 2}
}

// measure returns a handle's value: the width, or the height of an edge
// handle on the top or the bottom.
func measure(h behavior.ResizeHandle, b core.Bounds) float64 {
	if h == behavior.ResizeN || h == behavior.ResizeS {
		return float64(b.Size.Height)
	}
	return float64(b.Size.Width)
}

// resolveBy returns the crop with handle h moved by n steps outward.
func (r *rootCtx) resolveBy(h behavior.ResizeHandle, n float64) core.Bounds {
	d := outward(h)
	return r.rs.Resolve(0, h, core.Point{X: d.X * core.Points(n), Y: d.Y * core.Points(n)})
}

// Render implements core.Node.
func (p Handle) Render(cx *core.Scope) core.Node {
	r := use(cx, "Handle")
	name, ok := handleNames[p.Position]
	if r.rs == nil || !ok {
		return nil
	}
	h := p.Position
	v := p.View
	size := core.NewSignal(cx, core.Size{})
	onLayout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		size.Set(b.Size)
		if onLayout != nil {
			onLayout(b)
		}
	}
	v.StyleFunc = mergeStyle(v, func(s core.Style) core.Style {
		pt, sz := at(h, r.selectionRect().Size), size.Get()
		s.Position = core.Absolute
		s.Left, s.Top = core.Pt(pt.X-sz.Width/2), core.Pt(pt.Y-sz.Height/2)
		return s
	})
	v.AccessibilityValue = func() core.AccessibilityValue {
		r.crop() // track the crop Resolve reads
		lo, hi := measure(h, r.resolveBy(h, -far)), measure(h, r.resolveBy(h, far))
		c := r.shown()
		return core.AccessibilityValue{Min: float32(lo), Max: float32(hi), Now: float32(measure(h, rectOf(c))), Text: r.text(c)}
	}
	v.AccessibilityActions = []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}}
	action := v.OnAccessibilityAction
	v.OnAccessibilityAction = func(name string) {
		if !core.Untracked(cx, r.disabled) {
			switch name {
			case core.ActionIncrement:
				r.apply(withRect(r.peek(), r.resolveBy(h, r.step())), behavior.ReasonStepKey)
			case core.ActionDecrement:
				r.apply(withRect(r.peek(), r.resolveBy(h, -r.step())), behavior.ReasonStepKey)
			}
		}
		if action != nil {
			action(name)
		}
	}
	v = primitive.Part{
		Slot:     primitive.Slot("image-cropper", "handle"),
		Role:     core.RoleAdjustable,
		Label:    "Resize " + name,
		Disabled: r.disabled,
		PartStates: func() core.PartStates {
			return core.PartStates{Data: append(r.partData(), primitive.DataValue("position", h.String()))}
		},
	}.Bind(v)
	v = r.rs.Bind(v, 0, h)
	own := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if r.handleKey(h, ev) {
			return true
		}
		return own != nil && own(ev)
	}
	return primitive.TrackInput(cx, v)
}

// handleKey grows or shrinks the crop ten Steps for Page Up or Page
// Down, makes it as small or as large as it can be for Home or End, and
// takes the keys every part takes.
func (r *rootCtx) handleKey(h behavior.ResizeHandle, ev core.KeyEvent) bool {
	if core.Untracked(r.cx, r.disabled) || r.state.Interacting() {
		return false
	}
	if m := ev.Modifiers; m.Control || m.Alt || m.Platform {
		return false
	}
	var n float64
	switch ev.Key {
	case "pageup":
		n = r.step() * 10
	case "pagedown":
		n = -r.step() * 10
	case "home":
		n = -far
	case "end":
		n = far
	default:
		return r.key(ev)
	}
	r.apply(withRect(r.peek(), r.resolveBy(h, n)), behavior.ReasonResizeKey)
	r.announce(r.peek())
	return true
}

// partData returns the data states of the Selection and the Handles: the
// Root's, and "disabled" while the cropper is.
func (r *rootCtx) partData() []string {
	data := r.data()
	if r.disabled() {
		data = append(data, primitive.DataDisabled)
	}
	return data
}

// button renders v as the cropper's part, a pressable button labeled label
// unless v says otherwise, pressing it running fn.
func (r *rootCtx) button(cx *core.Scope, v core.View, part, label string, disabled func() bool, pressed func() bool, fn func()) core.View {
	off := primitive.Any(r.disabled, disabled)
	return primitive.Part{
		Slot:     primitive.Slot("image-cropper", part),
		Scope:    cx,
		Label:    label,
		Disabled: off,
		Pressed:  pressed,
		PartStates: func() core.PartStates {
			var data []string
			if off() {
				data = append(data, primitive.DataDisabled)
			}
			if pressed != nil && pressed() {
				data = append(data, primitive.DataPressed)
			}
			return core.PartStates{Data: data}
		},
		OnPress: func(core.PressEvent) {
			if !core.Untracked(cx, r.disabled) && (disabled == nil || !core.Untracked(cx, disabled)) {
				fn()
			}
		},
	}.Bind(primitive.Pressable(v))
}

// Zoom is a button zooming in by Root.ZoomStep, or out with Out, labeled
// "Zoom in" or "Zoom out" unless its View says otherwise; it is disabled
// at the limit.
type Zoom struct {
	View core.View
	Out  bool
}

// Render implements core.Node.
func (p Zoom) Render(cx *core.Scope) core.Node {
	r := use(cx, "Zoom")
	label, factor := "Zoom in", r.zoomStep()
	limit := func() bool { return r.zoom() >= r.maxZoom()-eps }
	if p.Out {
		label, factor = "Zoom out", 1/factor
		limit = func() bool { return r.zoom() <= 1+eps }
	}
	return r.button(cx, p.View, "zoom", label, limit, nil, func() { r.zoomKey(factor, behavior.ReasonTriggerPress) })
}

// Rotate is a button turning the image a quarter turn clockwise, or
// counterclockwise with CounterClockwise, labeled "Rotate right" or
// "Rotate left" unless its View says otherwise.
type Rotate struct {
	View             core.View
	CounterClockwise bool
}

// Render implements core.Node.
func (p Rotate) Render(cx *core.Scope) core.Node {
	r := use(cx, "Rotate")
	label, t := "Rotate right", 1
	if p.CounterClockwise {
		label, t = "Rotate left", -1
	}
	return r.button(cx, p.View, "rotate", label, nil, nil, func() {
		r.rotate(t, behavior.ReasonTriggerPress)
		r.announce(r.peek())
	})
}

// Flip is a toggle button mirroring the image left to right, or top to
// bottom with Vertical, pressed while it is mirrored that way, labeled
// "Flip horizontally" or "Flip vertically" unless its View says
// otherwise.
type Flip struct {
	View     core.View
	Vertical bool
}

// Render implements core.Node.
func (p Flip) Render(cx *core.Scope) core.Node {
	r := use(cx, "Flip")
	label := "Flip horizontally"
	pressed := func() bool { return r.crop().FlipX }
	if p.Vertical {
		label = "Flip vertically"
		pressed = func() bool { return r.crop().FlipY }
	}
	return r.button(cx, p.View, "flip", label, nil, pressed, func() {
		r.flip(!p.Vertical, behavior.ReasonTriggerPress)
		r.announce(r.peek())
	})
}
