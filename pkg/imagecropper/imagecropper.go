// Package imagecropper is a headless image cropper: it crops, zooms,
// rotates and flips a picture, and writes the crop through
// value/image.CropImage.
//
//	imagecropper.Root{ImageSize: size, AspectRatio: 1, Shape: image.Circle,
//		OnCropCommit: save, View: core.View{Label: "Profile photo", Children: []core.Node{
//			imagecropper.Viewport{View: core.View{Style: ..., Children: []core.Node{
//				imagecropper.Image{View: core.Image{Source: src}},
//				imagecropper.Selection{View: core.View{Style: ..., Children: []core.Node{
//					imagecropper.Grid{Line: core.View{Style: ...}},
//					imagecropper.Handle{Position: behavior.ResizeSE, View: core.View{Style: ...}},
//				}}},
//			}}},
//			imagecropper.Zoom{View: ...}, imagecropper.Zoom{Out: true, View: ...},
//			imagecropper.Rotate{View: ...}, imagecropper.Flip{View: ...},
//		}}}
//
// The crop is an image.Region: a rectangle in pixels of the oriented
// image (the source turned by its Rotation and mirrored by its flips),
// controlled with Crop or kept by Root from DefaultCrop, the largest
// rectangle of AspectRatio in the middle of the image when unset.
// OnCropChange can cancel each change; OnCropCommit reports the crop once
// an interaction ends: a drag or a pinch as it lets go, every key, wheel
// notch and press at once.
//
// In ModeBox the Image fits the Viewport and the Selection moves over it:
// dragging the Selection moves it, dragging a Handle (eight positions)
// resizes it, at AspectRatio and at least MinWidth by MinHeight, inside
// the image; Shift held while dragging a corner of a free crop keeps its
// shape. The wheel, a pinch and +/− zoom the view up to MaxZoom, and a
// drag on the image pans it. In ModeFrame the Selection is a fixed frame
// in the middle of the Viewport, as for a profile picture, and the image
// pans and zooms under it: a drag anywhere pans, the wheel and a pinch
// zoom around the pointer, and the crop is what the frame covers, its
// zoom from 1 (the image covering the frame) to MaxZoom.
//
// On the focused Selection the arrows move the crop Step pixels (ten with
// Shift), Page Up and Page Down ten Steps right and left, Home and End to
// the left and right edges; on a focused Handle the arrows move its edges,
// Page Up and Page Down grow and shrink the crop ten Steps, Home and End
// make it as small and as large as it can be. On both + and − zoom by ZoomStep and R turns
// the image clockwise (Shift+R counterclockwise). Escape during a drag
// puts the crop back. The Selection and the Handles are sliders (a
// Handle's value is the width, or the height for N and S, the
// Selection's the left edge) whose value text says the crop, and each
// change made with the keys is announced. Zoom, Rotate and Flip are
// buttons.
//
// Root registers an "imagecropper" component with the active
// agent.Bridge exposing the "crop", "zoom", "mode", "shape" and
// "aspectRatio", and the "setCrop" (x, y, width, height), "setZoom",
// "rotate" (quarter turns, 1 by default), "flip" ("horizontal" or
// "vertical") and "reset" actions.
//
// Every part shows its slot as data-slot: "image-cropper", then
// "image-cropper-viewport", "-image", "-selection", "-grid" (its lines
// "-grid-line"), "-handle", "-zoom", "-rotate" and "-flip". Root, Viewport,
// Selection, Grid and Handles show the mode as "mode=box" or "mode=frame",
// the shape as "shape=rectangle" or "shape=circle", and "dragging" while a
// pointer moves the crop; a Handle shows its position as "position=n" …
// "position=sw", the Selection and the Handles "disabled", the buttons
// "disabled" and a Flip "pressed" while mirrored. The views inside the
// Root read the variables "image-cropper-aspect-ratio" (AspectRatio, 0 for
// a free crop) and "image-cropper-zoom" (primitive.Var).
package imagecropper

import (
	"fmt"
	stdimage "image"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/internal/keyname"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/image"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

// ReasonRotateKey is R or Shift+R turning the image.
var ReasonRotateKey = behavior.NewReason("rotateKey")

// Mode is how the crop is chosen.
type Mode uint8

const (
	// ModeBox moves and resizes the Selection over the image.
	ModeBox Mode = iota
	// ModeFrame keeps the Selection still in the middle of the Viewport
	// and pans and zooms the image under it.
	ModeFrame
)

func (m Mode) String() string {
	if m == ModeFrame {
		return "frame"
	}
	return "box"
}

const (
	defaultMaxZoom  = 4
	defaultZoomStep = 1.25
	// far is a move past any image, for the ends of a slider.
	far = 1e7
	eps = 1e-6
)

// Root is the cropper. Its View holds the Viewport and the buttons and
// names the cropper; View.Disabled stops every change but the
// Controller's.
type Root struct {
	View core.View
	// ImageSize is the source image's size in pixels; when zero, the size
	// the Image part loads.
	ImageSize stdimage.Point
	// Crop makes the crop controlled; OnCropChange must store it.
	Crop func() image.Region
	// DefaultCrop is the crop before any change; a zero Width or Height
	// is the largest crop of AspectRatio in the middle of the image.
	DefaultCrop image.Region
	// OnCropChange runs for each change before it is applied, as a drag
	// moves too; Details.Cancel keeps the crop.
	OnCropChange func(crop image.Region, d *primitive.Details)
	// OnCropCommit reports the crop once an interaction ends.
	OnCropCommit func(crop image.Region, d *primitive.Details)
	// Mode is ModeBox or ModeFrame.
	Mode Mode
	// AspectRatio is the crop's width over its height, as 1 for a square
	// or 16.0/9; free when 0 (in ModeFrame, the image's own).
	AspectRatio float64
	// Shape is the outline of the crop, shown by the Selection's data
	// state and kept by Controller.CropImage.
	Shape image.Shape
	// MinWidth and MinHeight are the smallest crop in image pixels; 1
	// when 0.
	MinWidth, MinHeight float64
	// MaxZoom is how far the view zooms in from fitting the image (in
	// ModeFrame, from the image covering the frame); 4 when below 1.
	MaxZoom float64
	// ZoomStep is how much + and − and the Zoom buttons multiply or
	// divide the zoom; 1.25 when not above 1.
	ZoomStep float64
	// Step is how many image pixels an arrow key moves the crop or an
	// edge; 1 when 0, ten Steps with Shift.
	Step float64
	// Padding is the room around the frame in ModeFrame, in points.
	Padding core.Points
	// Text is the crop as screen readers hear it, in the value text of
	// the Selection and the Handles and in announcements; CropText when
	// nil.
	Text func(crop image.Region) string
	// Controller, when set, gets the cropper's API.
	Controller *Controller
}

// CropText is the default text of a crop: "Crop 120 by 80 at 10, 20",
// with its rotation and flips.
func CropText(r image.Region) string {
	s := fmt.Sprintf("Crop %s by %s at %s, %s", px(r.Width), px(r.Height), px(r.X), px(r.Y))
	if q := turns(r.Rotation); q != 0 {
		s += fmt.Sprintf(", rotated %d°", q*90)
	}
	switch {
	case r.FlipX && r.FlipY:
		s += ", flipped both ways"
	case r.FlipX:
		s += ", flipped horizontally"
	case r.FlipY:
		s += ", flipped vertically"
	}
	return s
}

func px(v float64) string {
	return number.FormatNumber(math.Round(v), "", number.FormatOptions{})
}

func turns(rotation int) int { return ((rotation/90)%4 + 4) % 4 }

// boxView is the view of ModeBox: the zoom over fitting the image and the
// image point in the middle of the Viewport.
type boxView struct {
	zoom   float64
	cx, cy float64
}

type rootCtx struct {
	cx       *core.Scope
	g        Root
	loaded   *core.Signal[stdimage.Point]
	state    *primitive.State[image.Region]
	comp     *primitive.Component
	vp       *behavior.Viewport
	rs       *behavior.Resize[int]
	box      *core.Signal[boxView]
	dragging *core.Signal[bool]
	// panStart is the crop a ModeFrame gesture started from, and
	// canceled whether Escape put it back.
	panStart image.Region
	canceled bool
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/imagecropper.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("imagecropper." + part + " must be rendered inside imagecropper.Root")
	}
	return r
}

// size returns the source's size in pixels. Tracked.
func (r *rootCtx) size() stdimage.Point {
	if r.g.ImageSize.X > 0 && r.g.ImageSize.Y > 0 {
		return r.g.ImageSize
	}
	return r.loaded.Get()
}

// frameSize returns the Viewport's size. Tracked.
func (r *rootCtx) frameSize() core.Size {
	if r.vp == nil {
		return core.Size{}
	}
	return r.vp.Size()
}

func (r *rootCtx) frame() bool { return r.g.Mode == ModeFrame }

func (r *rootCtx) maxZoom() float64 {
	if r.g.MaxZoom < 1 {
		return defaultMaxZoom
	}
	return r.g.MaxZoom
}

// aspect returns the aspect ratio crop must have; 0 is free.
func (r *rootCtx) aspect(crop image.Region, size stdimage.Point) float64 {
	if r.g.AspectRatio > 0 {
		return r.g.AspectRatio
	}
	if r.frame() {
		o := image.OrientedSize(size, crop.Rotation)
		if o.Y > 0 {
			return float64(o.X) / float64(o.Y)
		}
	}
	return 0
}

// normalize returns crop fitted to the image of size: a quarter turn, at
// its aspect ratio, within its size limits and inside the image.
func (r *rootCtx) normalize(crop image.Region, size stdimage.Point) image.Region {
	crop.Rotation = turns(crop.Rotation) * 90
	if size.X <= 0 || size.Y <= 0 {
		return crop
	}
	a := r.aspect(crop, size)
	if !(crop.Width > 0 && crop.Height > 0) || math.IsNaN(crop.X) || math.IsNaN(crop.Y) ||
		math.IsInf(crop.Width, 0) || math.IsInf(crop.Height, 0) {
		return image.Fit(size, a, crop)
	}
	if a > 0 && math.Abs(crop.Width/crop.Height-a) > eps {
		crop = crop.WithAspect(a, size)
	}
	fit := image.Fit(size, a, crop)
	minW, minH := max(1, r.g.MinWidth), max(1, r.g.MinHeight)
	if r.frame() {
		minW = max(minW, fit.Width/r.maxZoom())
	}
	cx, cy := crop.X+crop.Width/2, crop.Y+crop.Height/2
	w, h := crop.Width, crop.Height
	if a > 0 {
		w = min(max(w, minW, minH*a), fit.Width)
		h = w / a
	} else {
		w, h = min(max(w, minW), fit.Width), min(max(h, minH), fit.Height)
	}
	crop.X, crop.Y, crop.Width, crop.Height = cx-w/2, cy-h/2, w, h
	return crop.Clamp(size, a > 0)
}

// crop returns the crop. Tracked.
func (r *rootCtx) crop() image.Region { return r.normalize(r.state.Get(), r.size()) }

func (r *rootCtx) peek() image.Region { return core.Untracked(r.cx, r.crop) }

// shown returns the crop as a drag shows it. Tracked.
func (r *rootCtx) shown() image.Region {
	c := r.crop()
	if r.frame() || r.rs == nil {
		return c
	}
	if _, ok := r.rs.Active(0); !ok {
		return c
	}
	return withRect(c, r.rs.Box(0))
}

func withRect(r image.Region, b core.Bounds) image.Region {
	r.X, r.Y = float64(b.Origin.X), float64(b.Origin.Y)
	r.Width, r.Height = float64(b.Size.Width), float64(b.Size.Height)
	return r
}

func rectOf(r image.Region) core.Bounds {
	return core.Bounds{Origin: core.Point{X: core.Points(r.X), Y: core.Points(r.Y)},
		Size: core.Size{Width: core.Points(r.Width), Height: core.Points(r.Height)}}
}

func sameRegion(a, b image.Region) bool {
	return a.Rotation == b.Rotation && a.FlipX == b.FlipX && a.FlipY == b.FlipY &&
		math.Abs(a.X-b.X) < eps && math.Abs(a.Y-b.Y) < eps &&
		math.Abs(a.Width-b.Width) < eps && math.Abs(a.Height-b.Height) < eps
}

func (r *rootCtx) text(crop image.Region) string {
	if r.g.Text != nil {
		return r.g.Text(crop)
	}
	return CropText(crop)
}

func (r *rootCtx) announce(crop image.Region) {
	behavior.Announce(r.cx, r.text(crop), behavior.Polite)
}

func (r *rootCtx) disabled() bool { return r.state.Disabled() }

// apply requests next, normalized, for reason.
func (r *rootCtx) apply(next image.Region, reason behavior.Reason) bool {
	size := core.Untracked(r.cx, r.size)
	return r.state.Set(r.normalize(next, size), reason)
}

// window returns the frame of ModeFrame in Viewport points for crop.
func (r *rootCtx) window(crop image.Region) core.Bounds {
	f := r.frameSize()
	pad := r.g.Padding
	w, h := f.Width-2*pad, f.Height-2*pad
	if w <= 0 || h <= 0 {
		return core.Bounds{}
	}
	if a := r.aspect(crop, r.size()); a > 0 {
		if float64(w)/a <= float64(h) {
			h = core.Points(float64(w) / a)
		} else {
			w = core.Points(float64(h) * a)
		}
	}
	return core.Bounds{Origin: core.Point{X: (f.Width - w) / 2, Y: (f.Height - h) / 2}, Size: core.Size{Width: w, Height: h}}
}

// fitScale is the points an image pixel takes with the image fitting the
// Viewport in ModeBox, or covering the frame in ModeFrame. Tracked.
func (r *rootCtx) fitScale() float64 {
	size, c := r.size(), r.crop()
	if size.X <= 0 || size.Y <= 0 {
		return 1
	}
	if r.frame() {
		w := r.window(c)
		fit := image.Fit(size, r.aspect(c, size), c)
		if w.Size.Width <= 0 || fit.Width <= 0 {
			return 1
		}
		return float64(w.Size.Width) / fit.Width
	}
	f, o := r.frameSize(), image.OrientedSize(size, c.Rotation)
	s := min(float64(f.Width)/float64(o.X), float64(f.Height)/float64(o.Y))
	if s <= 0 {
		return 1
	}
	return s
}

// view returns how the oriented image shows in the Viewport. Tracked.
func (r *rootCtx) view() behavior.ViewportValue {
	c := r.crop()
	if r.frame() {
		w := r.window(c)
		if w.Size.Width <= 0 || c.Width <= 0 {
			return behavior.ViewportValue{Zoom: 1}
		}
		s := float64(w.Size.Width) / c.Width
		return behavior.ViewportValue{X: w.Origin.X - core.Points(c.X*s), Y: w.Origin.Y - core.Points(c.Y*s), Zoom: s}
	}
	b := r.clampBox(r.box.Get(), c)
	f := r.frameSize()
	s := r.fitScale() * b.zoom
	return behavior.ViewportValue{X: f.Width/2 - core.Points(b.cx*s), Y: f.Height/2 - core.Points(b.cy*s), Zoom: s}
}

// clampBox keeps b's zoom between 1 and MaxZoom and its middle where the
// image covers the Viewport, or in the middle of the image along an axis
// it does not fill. Tracked.
func (r *rootCtx) clampBox(b boxView, c image.Region) boxView {
	b.zoom = max(1, min(b.zoom, r.maxZoom()))
	o := image.OrientedSize(r.size(), c.Rotation)
	f := r.frameSize()
	s := r.fitScale() * b.zoom
	clamp := func(v, half, n float64) float64 {
		if math.IsNaN(v) || 2*half >= n {
			return n / 2
		}
		return max(half, min(v, n-half))
	}
	b.cx = clamp(b.cx, float64(f.Width)/2/s, float64(o.X))
	b.cy = clamp(b.cy, float64(f.Height)/2/s, float64(o.Y))
	return b
}

// zoom returns the zoom from 1 to MaxZoom. Tracked.
func (r *rootCtx) zoom() float64 {
	if !r.frame() {
		return max(1, min(r.box.Get().zoom, r.maxZoom()))
	}
	size, c := r.size(), r.crop()
	fit := image.Fit(size, r.aspect(c, size), c)
	if c.Width <= 0 || fit.Width <= 0 {
		return 1
	}
	return fit.Width / c.Width
}

func (r *rootCtx) zoomStep() float64 {
	if r.g.ZoomStep <= 1 {
		return defaultZoomStep
	}
	return r.g.ZoomStep
}

// setZoom zooms to z, around the crop in ModeBox, for reason, and reports whether
// the zoom changed.
func (r *rootCtx) setZoom(z float64, reason behavior.Reason) bool {
	if math.IsNaN(z) || z <= 0 {
		return false
	}
	z = max(1, min(z, r.maxZoom()))
	before := core.Untracked(r.cx, r.zoom)
	if math.Abs(z-before) < eps {
		return false
	}
	if !r.frame() {
		// Zoom around the crop, so it stays in view.
		c := r.peek()
		r.box.Set(boxView{zoom: z, cx: c.X + c.Width/2, cy: c.Y + c.Height/2})
		return true
	}
	c, size := r.peek(), core.Untracked(r.cx, r.size)
	fit := image.Fit(size, r.aspect(c, size), c)
	w, h := fit.Width/z, fit.Height/z
	c.X, c.Y = c.X+(c.Width-w)/2, c.Y+(c.Height-h)/2
	c.Width, c.Height = w, h
	r.apply(c, reason)
	return math.Abs(core.Untracked(r.cx, r.zoom)-before) > eps
}

// zoomKey zooms by factor for a key or a button and announces the zoom,
// at a limit too.
func (r *rootCtx) zoomKey(factor float64, reason behavior.Reason) {
	r.setZoom(core.Untracked(r.cx, r.zoom)*factor, reason)
	behavior.Announce(r.cx, behavior.ZoomMessage(core.Untracked(r.cx, r.zoom)), behavior.Polite)
}

func (r *rootCtx) rotate(quarterTurns int, reason behavior.Reason) bool {
	size := core.Untracked(r.cx, r.size)
	if size.X <= 0 || size.Y <= 0 {
		return false
	}
	c := r.peek()
	next := c.Rotate(quarterTurns, size)
	if r.frame() {
		// Keep the zoom: the frame's shape may turn with the image.
		z := core.Untracked(r.cx, r.zoom)
		fit := image.Fit(size, r.aspect(next, size), next)
		w, h := fit.Width/z, fit.Height/z
		next.X, next.Y = next.X+(next.Width-w)/2, next.Y+(next.Height-h)/2
		next.Width, next.Height = w, h
	}
	return r.apply(next, reason)
}

func (r *rootCtx) flip(horizontal bool, reason behavior.Reason) bool {
	size := core.Untracked(r.cx, r.size)
	if size.X <= 0 || size.Y <= 0 {
		return false
	}
	return r.apply(r.peek().Flip(horizontal, size), reason)
}

// move moves the crop by dx and dy image pixels.
func (r *rootCtx) move(dx, dy float64, reason behavior.Reason) bool {
	c := r.peek()
	c.X += dx
	c.Y += dy
	return r.apply(c, reason)
}

func (r *rootCtx) reset(reason behavior.Reason) bool {
	size := core.Untracked(r.cx, r.size)
	c := r.peek()
	fit := image.Fit(size, r.aspect(image.Region{}, size), image.Region{})
	r.box.Set(boxView{zoom: 1, cx: math.NaN(), cy: math.NaN()})
	if sameRegion(c, fit) {
		return false
	}
	return r.apply(fit, reason)
}

func (r *rootCtx) step() float64 {
	if r.g.Step <= 0 {
		return 1
	}
	return r.g.Step
}

// key handles the keys every focusable part takes: + and − zoom, R
// rotates.
func (r *rootCtx) key(ev core.KeyEvent) bool {
	m := ev.Modifiers
	if m.Control || m.Alt || m.Platform || core.Untracked(r.cx, r.disabled) {
		return false
	}
	switch key := ev.Key; {
	case key == "=" || key == "+" || key == "plus" || key == "add":
		r.zoomKey(r.zoomStep(), behavior.ReasonZoomKey)
	case key == "-" || key == "minus" || key == "subtract":
		r.zoomKey(1/r.zoomStep(), behavior.ReasonZoomKey)
	case keyname.Is(ev, "r"):
		t := 1
		if m.Shift {
			t = -1
		}
		r.rotate(t, ReasonRotateKey)
		r.announce(r.peek())
	default:
		return false
	}
	return true
}

func (r *rootCtx) data() []string {
	out := []string{primitive.DataValue("mode", r.g.Mode.String()), primitive.DataValue("shape", shapeName(r.g.Shape))}
	if r.dragging.Get() {
		out = append(out, primitive.DataDragging)
	}
	return out
}

func shapeName(s image.Shape) string {
	if s == image.Circle {
		return "circle"
	}
	return "rectangle"
}

// Render implements core.Node.
func (g Root) Render(cx *core.Scope) core.Node {
	v := g.View
	r := &rootCtx{
		cx:       cx,
		g:        g,
		loaded:   core.NewSignal(cx, stdimage.Point{}),
		box:      core.NewSignal(cx, boxView{zoom: 1, cx: math.NaN(), cy: math.NaN()}),
		dragging: core.NewSignal(cx, false),
	}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "imagecropper",
		Slot:      primitive.Slot("image-cropper", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleGroup,
		Disabled:  v.Disabled,
	})
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[image.Region]{
		Value:    g.Crop,
		Default:  g.DefaultCrop,
		Disabled: r.comp.Disabled,
		OnChange: g.OnCropChange,
		OnCommit: func(crop image.Region, d *primitive.Details) {
			if g.OnCropCommit != nil {
				g.OnCropCommit(r.normalize(crop, core.Untracked(cx, r.size)), d)
			}
		},
	}, func(a, b image.Region) bool {
		size := core.Untracked(cx, r.size)
		return sameRegion(r.normalize(a, size), r.normalize(b, size))
	})
	primitive.ExposeAs(r.comp, "crop", r.state, func(raw image.Region) any {
		return cropMap(r.normalize(raw, core.Untracked(cx, r.size)))
	})
	r.comp.SetState(func() map[string]any {
		return map[string]any{
			"zoom":        math.Round(r.zoom()*100) / 100,
			"mode":        g.Mode.String(),
			"shape":       shapeName(g.Shape),
			"aspectRatio": g.AspectRatio,
		}
	})
	r.actions()
	g.Controller.attach(cx, r)

	r.viewport()
	if !r.frame() {
		r.resize()
	}

	rootKey.Provide(cx, r)
	primitive.ProvideVars(cx, primitive.Vars{
		"image-cropper-aspect-ratio": func() float64 { return g.AspectRatio },
		"image-cropper-zoom":         r.zoom,
	})
	v = r.comp.Root(v)
	children := slices.Clone(v.Children)
	if r.rs != nil {
		children = append(children, r.rs.Keys())
	}
	children = append(children, core.Show{When: r.dragging.Get, Then: func(cx *core.Scope) core.Node {
		if r.frame() {
			cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, r.cancelPan)
		}
		return nil
	}})
	v.Children = children
	return primitive.Part{PartStates: func() core.PartStates { return core.PartStates{Data: r.data()} }}.Bind(v)
}

func cropMap(c image.Region) map[string]any {
	round := func(v float64) float64 { return math.Round(v*100) / 100 }
	return map[string]any{
		"x": round(c.X), "y": round(c.Y), "width": round(c.Width), "height": round(c.Height),
		"rotation": c.Rotation, "flipX": c.FlipX, "flipY": c.FlipY,
	}
}

// viewport creates the Viewport behind the Viewport part: in ModeBox it
// zooms and pans the view, in ModeFrame it moves the crop.
func (r *rootCtx) viewport() {
	cx := r.cx
	limit := func(z float64) func() float64 {
		return func() float64 { return r.fitScale() * z }
	}
	opts := behavior.ViewportOptions{
		Value:    r.view,
		MinZoom:  limit(1),
		MaxZoom:  func() float64 { return r.fitScale() * r.maxZoom() },
		Disabled: r.disabled,
		// A crop stays where the fingers leave it.
		NoInertia: true,
		Message: func(z float64) string {
			return behavior.ZoomMessage(z / core.Untracked(cx, r.fitScale))
		},
	}
	if r.frame() {
		opts.OnChange = func(val behavior.ViewportValue, reason behavior.Reason) {
			if r.canceled || val.Zoom <= 0 {
				return
			}
			c := r.peek()
			w := core.Untracked(cx, func() core.Bounds { return r.window(c) })
			if w.Size.Width <= 0 {
				return
			}
			if r.vp.Moving() && !r.state.Interacting() {
				r.state.Begin()
				r.panStart = c
				r.dragging.Set(true)
			}
			c.Width, c.Height = float64(w.Size.Width)/val.Zoom, float64(w.Size.Height)/val.Zoom
			c.X, c.Y = float64(w.Origin.X-val.X)/val.Zoom, float64(w.Origin.Y-val.Y)/val.Zoom
			r.apply(c, reason)
		}
		opts.OnCommit = func(_ behavior.ViewportValue, reason behavior.Reason) {
			r.dragging.Set(false)
			if r.canceled {
				r.canceled = false
				return
			}
			r.state.Commit(reason)
		}
	} else {
		opts.OnChange = func(val behavior.ViewportValue, _ behavior.Reason) {
			s := core.Untracked(cx, r.fitScale)
			f := core.Untracked(cx, r.frameSize)
			if val.Zoom <= 0 {
				return
			}
			r.box.Set(boxView{
				zoom: val.Zoom / s,
				cx:   float64(f.Width/2-val.X) / val.Zoom,
				cy:   float64(f.Height/2-val.Y) / val.Zoom,
			})
		}
	}
	r.vp = behavior.NewViewport(cx, opts)
}

// cancelPan puts back the crop a ModeFrame gesture moved, for Escape.
func (r *rootCtx) cancelPan() {
	if !r.state.Interacting() || r.canceled {
		return
	}
	r.canceled = true
	r.dragging.Set(false)
	r.apply(r.panStart, behavior.ReasonEscapeKey)
	r.state.Commit(behavior.ReasonEscapeKey)
	r.announce(r.peek())
}

// resize creates the Resize the Selection and the Handles of ModeBox
// drag.
func (r *rootCtx) resize() {
	cx := r.cx
	r.rs = behavior.NewResize(cx, behavior.ResizeOptions[int]{
		Value: func() map[int]core.Bounds { return map[int]core.Bounds{0: rectOf(r.crop())} },
		OnChange: func(ch behavior.ResizeChange[int]) {
			r.apply(withRect(r.peek(), ch.Box), ch.Reason)
		},
		// A canceled change shows the crop as it was at once.
		Settle: 1,
		Min: func(int) core.Size {
			return core.Size{Width: core.Points(max(1, r.g.MinWidth)), Height: core.Points(max(1, r.g.MinHeight))}
		},
		Bounds: func(int) (core.Bounds, bool) {
			size := core.Untracked(cx, r.size)
			if size.X <= 0 || size.Y <= 0 {
				return core.Bounds{}, false
			}
			o := image.OrientedSize(size, r.peek().Rotation)
			return core.Bounds{Size: core.Size{Width: core.Points(o.X), Height: core.Points(o.Y)}}, true
		},
		Aspect:   func(int) float64 { return r.g.AspectRatio },
		Step:     core.Points(r.step()),
		Scale:    func() float64 { return r.view().Zoom },
		Disabled: func(int) bool { return core.Untracked(cx, r.disabled) },
		Message: func(m behavior.ResizeStep[int]) string {
			next := withRect(r.peek(), m.Box)
			// A pointer drag ending or put back: its moves were applied
			// as it went, so this commits them.
			if r.state.Interacting() {
				reason := behavior.ReasonDrag
				if m.Canceled {
					reason = behavior.ReasonEscapeKey
				}
				r.apply(next, reason)
				r.state.Commit(reason)
				r.dragging.Set(false)
			}
			return r.text(next)
		},
	})
	// Apply a drag's moves as it goes.
	cx.Effect(func() {
		if _, ok := r.rs.Active(0); !ok {
			return
		}
		box := r.rs.Box(0)
		cx.Untrack(func() {
			if !r.state.Interacting() {
				r.state.Begin()
				r.dragging.Set(true)
			}
			r.apply(withRect(r.peek(), box), behavior.ReasonDrag)
		})
	})
}
