package imagecropper_test

import (
	"bytes"
	"image/png"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/imagecropper"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/image"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	stdimage "image"
)

type commit struct {
	crop   image.Region
	reason behavior.Reason
	source agent.ChangeSource
}

type fixture struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	ctl     *imagecropper.Controller
	commits []commit
	changes int
}

var handles = []behavior.ResizeHandle{
	behavior.ResizeN, behavior.ResizeNE, behavior.ResizeE, behavior.ResizeSE,
	behavior.ResizeS, behavior.ResizeSW, behavior.ResizeW, behavior.ResizeNW,
}

// start mounts a cropper of a 400 by 300 image in a 400 by 300 Viewport,
// so an image pixel takes a point in ModeBox at zoom 1.
func start(t *testing.T, root imagecropper.Root, opts ...nsgotest.Option) *fixture {
	f := &fixture{ctl: imagecropper.NewController()}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.bridge = agent.New(cx, agent.Options{})
		root.ImageSize = stdimage.Pt(400, 300)
		root.Controller = f.ctl
		change := root.OnCropChange
		root.OnCropChange = func(c image.Region, d *primitive.Details) {
			f.changes++
			if change != nil {
				change(c, d)
			}
		}
		root.OnCropCommit = func(c image.Region, d *primitive.Details) {
			f.commits = append(f.commits, commit{c, d.Reason, d.Source})
		}
		var hs []core.Node
		for _, h := range handles {
			hs = append(hs, imagecropper.Handle{Position: h, View: core.View{TestID: "h-" + h.String(),
				Style: core.Style{Width: core.Pt(10), Height: core.Pt(10)}}})
		}
		btn := core.Style{Height: core.Pt(20)}
		root.View = core.View{TestID: "root", Label: "Photo", Children: []core.Node{
			imagecropper.Viewport{View: core.View{TestID: "viewport", Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)},
				Children: []core.Node{
					imagecropper.Image{View: core.Image{TestID: "image", Source: core.Src("photo.png")}},
					imagecropper.Selection{View: core.View{TestID: "selection", Class: "data-dragging:opacity-50 [&[data-shape=circle]]:opacity-75", Children: append([]core.Node{
						imagecropper.Grid{View: core.View{TestID: "grid"}, Line: core.View{TestID: "line"}},
					}, hs...)}},
				}}},
			imagecropper.Zoom{View: core.View{TestID: "zoom-in", Style: btn}},
			imagecropper.Zoom{Out: true, View: core.View{TestID: "zoom-out", Style: btn}},
			imagecropper.Rotate{View: core.View{TestID: "rotate", Style: btn}},
			imagecropper.Rotate{CounterClockwise: true, View: core.View{TestID: "rotate-left", Style: btn}},
			imagecropper.Flip{View: core.View{TestID: "flip", Style: btn}},
			imagecropper.Flip{Vertical: true, View: core.View{TestID: "flip-v", Style: btn}},
		}}
		return root
	}, append([]nsgotest.Option{contract.Desktop, nsgotest.Size(600, 500)}, opts...)...)
	return f
}

func (f *fixture) crop() image.Region {
	var out image.Region
	f.app.Post(func() { out = f.ctl.Crop() })
	f.app.Settle()
	return out
}

func (f *fixture) zoom() float64 {
	var out float64
	f.app.Post(func() { out = f.ctl.Zoom() })
	f.app.Settle()
	return out
}

func (f *fixture) do(fn func()) {
	f.app.Post(fn)
	f.app.Settle()
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func rect(r image.Region) [4]float64 { return [4]float64{r.X, r.Y, r.Width, r.Height} }

func (f *fixture) want(t *testing.T, after string, x, y, w, h float64) {
	t.Helper()
	c := f.crop()
	// Half a pixel: real touches land between points.
	close := func(a, b float64) bool { return math.Abs(a-b) < 0.5 }
	if !close(c.X, x) || !close(c.Y, y) || !close(c.Width, w) || !close(c.Height, h) {
		t.Fatalf("crop after %s = %v, want %v", after, rect(c), [4]float64{x, y, w, h})
	}
}

func (f *fixture) last(t *testing.T) commit {
	t.Helper()
	if len(f.commits) == 0 {
		t.Fatal("no commit")
	}
	return f.commits[len(f.commits)-1]
}

func frameOf(app *nsgotest.App, sel string) core.Bounds {
	v := app.Find(sel)
	return core.Bounds{Origin: v.Frame.Origin, Size: v.Frame.Size}
}

func TestBoxLayout(t *testing.T) {
	f := start(t, imagecropper.Root{AspectRatio: 1})
	f.want(t, "mounting", 50, 0, 300, 300)
	if b := frameOf(f.app, "selection"); b != (core.Bounds{Origin: core.Point{X: 50}, Size: core.Size{Width: 300, Height: 300}}) {
		t.Fatalf("selection frame %v", b)
	}
	if b := frameOf(f.app, "image"); b != (core.Bounds{Size: core.Size{Width: 400, Height: 300}}) {
		t.Fatalf("image frame %v", b)
	}
	if b := frameOf(f.app, "h-se"); b.Origin != (core.Point{X: 295, Y: 295}) {
		t.Fatalf("se handle at %v", b.Origin)
	}
	sel := f.app.Find("selection")
	if sel.Props.Role != core.RoleAdjustable || sel.Props.Label != "Crop" || sel.Props.Value.Text != "Crop 300 by 300 at 50, 0" {
		t.Fatalf("selection props %+v", sel.Props)
	}
}

func TestSelectionKeyboard(t *testing.T) {
	f := start(t, imagecropper.Root{DefaultCrop: image.Region{X: 100, Y: 100, Width: 100, Height: 50}})
	app := f.app
	app.Focus("selection")
	app.Key("right")
	f.want(t, "Right", 101, 100, 100, 50)
	app.Key("shift+down")
	f.want(t, "Shift+Down", 101, 110, 100, 50)
	app.Key("end")
	f.want(t, "End", 300, 110, 100, 50)
	app.Key("right")
	f.want(t, "Right at the edge", 300, 110, 100, 50)
	app.Key("pagedown")
	f.want(t, "Page Down", 290, 110, 100, 50)
	app.Key("home")
	f.want(t, "Home", 0, 110, 100, 50)
	last := f.last(t)
	if last.reason != behavior.ReasonMoveKey || last.source != agent.SourceKeyboard {
		t.Fatalf("commit %+v, want a keyboard moveKey", last)
	}
	if n := len(f.commits); n != 5 {
		t.Fatalf("%d commits, want one a key that moved", n)
	}
	contract.Announced(t, app, "Crop 100 by 50 at 0, 110")
	app.AccessibilityAction("selection", core.ActionIncrement)
	f.want(t, "the increment action", 1, 110, 100, 50)
	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{Selector: "selection"})
}

func TestHandlesAreSliders(t *testing.T) {
	f := start(t, imagecropper.Root{DefaultCrop: image.Region{X: 100, Y: 100, Width: 100, Height: 50}, MinWidth: 20, MinHeight: 10})
	keys := map[behavior.ResizeHandle][2]string{
		behavior.ResizeN: {"up", "down"}, behavior.ResizeS: {"down", "up"},
		behavior.ResizeE: {"right", "left"}, behavior.ResizeW: {"left", "right"},
		behavior.ResizeNE: {"right", "left"}, behavior.ResizeSE: {"right", "left"},
		behavior.ResizeNW: {"left", "right"}, behavior.ResizeSW: {"left", "right"},
	}
	for _, h := range handles {
		sel := "h-" + h.String()
		f.do(func() { _ = f.ctl.SetCrop(image.Region{X: 100, Y: 100, Width: 100, Height: 50}) })
		contract.CheckPattern(t, f.app, contract.PatternSlider, contract.PatternOptions{
			Selector: sel, ForwardKey: keys[h][0], BackwardKey: keys[h][1],
		})
	}
	f.do(func() { _ = f.ctl.SetCrop(image.Region{X: 100, Y: 100, Width: 100, Height: 50}) })
	app := f.app
	if l := app.Find("h-nw").Props.Label; l != "Resize top left" {
		t.Fatalf("label %q", l)
	}
	app.Focus("h-se")
	app.Key("right")
	app.Key("shift+down")
	f.want(t, "Right and Shift+Down on the bottom right", 100, 100, 101, 60)
	if last := f.last(t); last.reason != behavior.ReasonResizeKey {
		t.Fatalf("reason %v", last.reason)
	}
	app.Key("pageup")
	f.want(t, "Page Up", 100, 100, 111, 70)
	app.AccessibilityAction("h-se", core.ActionDecrement)
	f.want(t, "the decrement action", 100, 100, 110, 69)
	app.Key("home")
	f.want(t, "Home", 100, 100, 20, 10)
	app.Focus("h-w")
	app.Key("end")
	f.want(t, "End on the left", 0, 100, 120, 10)
}

func TestAspectRatioKeepsShape(t *testing.T) {
	f := start(t, imagecropper.Root{AspectRatio: 2, DefaultCrop: image.Region{X: 100, Y: 100, Width: 100, Height: 50}})
	f.want(t, "mounting", 100, 100, 100, 50)
	f.app.Focus("h-e")
	f.app.Key("shift+right")
	f.want(t, "Shift+Right on the right", 100, 97.5, 110, 55)
	f.do(func() { _ = f.ctl.SetCrop(image.Region{X: 0, Y: 0, Width: 100, Height: 100}) })
	f.want(t, "a square crop", 0, 14.64, 141.42, 70.71)
}

func TestZoomRotateFlipKeysAndButtons(t *testing.T) {
	f := start(t, imagecropper.Root{DefaultCrop: image.Region{X: 10, Y: 20, Width: 30, Height: 40}, MaxZoom: 2})
	app := f.app
	app.Focus("selection")
	app.Key("=")
	if z := f.zoom(); !near(z, 1.25) {
		t.Fatalf("zoom after + = %v", z)
	}
	contract.Announced(t, app, "Zoom 125%")
	// The view zooms toward the crop, as far as the image covers the frame.
	if b := frameOf(app, "image"); !near(float64(b.Size.Width), 500) || b.Origin != (core.Point{}) {
		t.Fatalf("image frame %v at zoom 1.25", b)
	}
	if b := frameOf(app, "selection"); math.Abs(float64(b.Origin.X)-12.5) > 1 || math.Abs(float64(b.Size.Width)-37.5) > 1 {
		t.Fatalf("selection frame %v at zoom 1.25", b)
	}
	app.Press("zoom-in")
	app.Press("zoom-in")
	app.Press("zoom-in")
	if z := f.zoom(); !near(z, 2) || !app.Find("zoom-in").Props.Disabled {
		t.Fatalf("zoom %v, zoom in disabled %v at the limit", f.zoom(), app.Find("zoom-in").Props.Disabled)
	}
	app.Focus("selection")
	app.Key("-")
	app.Press("zoom-out")
	app.Press("zoom-out")
	app.Press("zoom-out")
	if z := f.zoom(); z != 1 || !app.Find("zoom-out").Props.Disabled {
		t.Fatalf("zoom %v after zooming out", z)
	}
	if len(f.commits) != 0 {
		t.Fatalf("zooming a box committed %+v", f.commits)
	}

	app.Focus("selection")
	app.Key("r")
	c := f.crop()
	if c.Rotation != 90 || rect(c) != [4]float64{240, 10, 40, 30} {
		t.Fatalf("crop after R = %+v", c)
	}
	if f.last(t).reason != imagecropper.ReasonRotateKey {
		t.Fatalf("R reason %v", f.last(t).reason)
	}
	if b := frameOf(app, "image"); math.Abs(float64(b.Size.Width)-300) > 1 {
		t.Fatalf("turned image frame %v", b)
	}
	app.Key("shift+r")
	if c := f.crop(); c.Rotation != 0 || rect(c) != [4]float64{10, 20, 30, 40} {
		t.Fatalf("crop after Shift+R = %+v", c)
	}
	app.Press("rotate")
	app.Press("rotate-left")
	app.Press("flip")
	c = f.crop()
	if c.Rotation != 0 || !c.FlipX || rect(c) != [4]float64{360, 20, 30, 40} || !app.Find("flip").Props.Pressed {
		t.Fatalf("crop after the buttons = %+v", c)
	}
	if last := f.last(t); last.reason != behavior.ReasonTriggerPress {
		t.Fatalf("button reason %v", last.reason)
	}
	contract.Announced(t, app, "Crop 30 by 40 at 360, 20, flipped horizontally")
	app.Press("flip-v")
	if c := f.crop(); !c.FlipY || app.Find("flip-v").Props.Pressed != true {
		t.Fatalf("flip vertically: %+v", c)
	}
}

func TestBoxPointerDragResizeAndEscape(t *testing.T) {
	f := start(t, imagecropper.Root{DefaultCrop: image.Region{X: 100, Y: 100, Width: 100, Height: 50}})
	app := f.app
	contract.Drag(app, "selection", contract.By(core.Point{X: 40, Y: -20}))
	f.want(t, "dragging the selection", 140, 80, 100, 50)
	if len(f.commits) != 1 || f.commits[0].reason != behavior.ReasonDrag || f.changes < 2 {
		t.Fatalf("commits %+v after %d changes, want one drag commit after live changes", f.commits, f.changes)
	}
	if !near(f.commits[0].crop.X, 140) {
		t.Fatalf("committed %v", rect(f.commits[0].crop))
	}
	contract.Drag(app, "h-se", contract.By(core.Point{X: 30, Y: 30}))
	f.want(t, "dragging the bottom right", 140, 80, 130, 80)
	contract.Drag(app, "h-nw", contract.By(core.Point{X: -500, Y: -500}))
	f.want(t, "dragging the top left past the image", 0, 0, 270, 160)

	// Escape puts the crop back mid drag and commits nothing.
	n := len(f.commits)
	finger := app.Touch("selection", core.Point{X: 50, Y: 50})
	for _, x := range []core.Points{60, 70, 80, 90} {
		finger.Move(core.Point{X: x, Y: 50})
	}
	if c := f.crop(); near(c.X, 0) {
		t.Fatalf("the drag did not move the crop: %v", rect(c))
	}
	if op := app.Find("selection").Style.Opacity; op != 0.5 {
		t.Fatalf("selection opacity %v while dragged, want the data-dragging style", op)
	}
	app.Key("escape")
	finger.Lift()
	f.want(t, "Escape", 0, 0, 270, 160)
	if len(f.commits) != n {
		t.Fatalf("Escape committed %+v", f.commits[n:])
	}
	contract.Announced(t, app, "Crop 270 by 160 at 0, 0")

	// Shift keeps a free crop's shape while a corner is dragged.
	f.do(func() { _ = f.ctl.SetCrop(image.Region{X: 100, Y: 100, Width: 100, Height: 50}) })
	app.KeyDown("shift")
	contract.Drag(app, "h-se", contract.By(core.Point{X: 100, Y: 10}))
	app.KeyUp("shift")
	f.want(t, "Shift dragging a corner", 100, 100, 200, 100)
}

func TestBoxWheelPinchAndPan(t *testing.T) {
	f := start(t, imagecropper.Root{DefaultCrop: image.Region{X: 100, Y: 100, Width: 100, Height: 50}})
	app := f.app
	app.Pinch("viewport", 1.5, 3)
	if z := f.zoom(); math.Abs(z-3) > 0.1 {
		t.Fatalf("zoom after a pinch = %v", z)
	}
	before := frameOf(app, "image").Origin
	app.Pan("viewport", core.Point{X: 50, Y: 20})
	if after := frameOf(app, "image").Origin; after.X <= before.X {
		t.Fatalf("a pan moved the image from %v to %v", before, after)
	}
	f.want(t, "zooming and panning the view", 100, 100, 100, 50)
	if len(f.commits) != 0 {
		t.Fatalf("the view committed %+v", f.commits)
	}
	// The wheel last: targets without one skip from here.
	app.Wheel("viewport", core.Point{Y: 400}, core.Modifiers{})
	if z := f.zoom(); z != 1 {
		t.Fatalf("zoom after a wheel back = %v", z)
	}
	app.Wheel("viewport", core.Point{Y: -200}, core.Modifiers{})
	if z := f.zoom(); !near(z, 2) {
		t.Fatalf("zoom after a wheel notch = %v", z)
	}
	contract.Announced(t, app, "Zoom 200%")
}

func startFrame(t *testing.T, root imagecropper.Root) *fixture {
	root.Mode = imagecropper.ModeFrame
	root.Padding = 50
	return start(t, root)
}

func TestFrameLayoutAndKeys(t *testing.T) {
	f := startFrame(t, imagecropper.Root{AspectRatio: 1, Shape: image.Circle})
	app := f.app
	f.want(t, "mounting", 50, 0, 300, 300)
	// The frame is 200 by 200 in the middle; the image covers it.
	if b := frameOf(app, "selection"); b != (core.Bounds{Origin: core.Point{X: 100, Y: 50}, Size: core.Size{Width: 200, Height: 200}}) {
		t.Fatalf("frame %v", b)
	}
	if b := frameOf(app, "image"); math.Abs(float64(b.Size.Width)-266.67) > 1 || math.Abs(float64(b.Origin.X-(100-33.33))) > 1 {
		t.Fatalf("image %v", b)
	}
	if app.Exists("h-se") {
		t.Fatal("a frame has handles")
	}
	if op := app.Find("selection").Style.Opacity; op != 0.75 {
		t.Fatalf("selection opacity %v, want the data-circle style", op)
	}
	app.Focus("selection")
	app.Key("=")
	if z := f.zoom(); !near(z, 1.25) {
		t.Fatalf("zoom %v", z)
	}
	f.want(t, "+", 80, 30, 240, 240)
	if last := f.last(t); last.reason != behavior.ReasonZoomKey || last.source != agent.SourceKeyboard {
		t.Fatalf("commit %+v", last)
	}
	app.Key("shift+left")
	f.want(t, "Shift+Left", 70, 30, 240, 240)
	app.Key("end")
	f.want(t, "End", 160, 30, 240, 240)
	f.do(func() { _ = f.ctl.SetZoom(100) })
	if z := f.zoom(); z != 4 {
		t.Fatalf("zoom past MaxZoom = %v", z)
	}
	app.Key("r")
	if c := f.crop(); c.Rotation != 90 || !near(c.Width, 75) {
		t.Fatalf("turned frame crop %+v", c)
	}
	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{Selector: "selection"})
}

// TestRotateKeyOnCyrillicLayout presses R's position where the layout types
// another script's letter there.
func TestRotateKeyOnCyrillicLayout(t *testing.T) {
	f := start(t, imagecropper.Root{}, nsgotest.Environment(core.Environment{
		OS: core.OSWindows, Idiom: core.IdiomDesktop, KeyCodeNames: map[string]string{"KeyR": "к"},
	}))
	f.app.Focus("selection")
	f.app.KeyCode("KeyR")
	if c := f.crop(); c.Rotation != 90 {
		t.Fatalf("crop after R = %+v", c)
	}
}

func TestFramePointer(t *testing.T) {
	f := startFrame(t, imagecropper.Root{AspectRatio: 1})
	app := f.app
	f.do(func() { _ = f.ctl.SetZoom(2) })
	f.want(t, "zoom 2", 125, 75, 150, 150)
	n := len(f.commits)
	// A drag moves the image: the crop goes the other way, a point of
	// the frame being 0.75 pixels at zoom 2.
	contract.Drag(app, "selection", contract.By(core.Point{X: 40, Y: 20}))
	f.want(t, "a drag", 95, 60, 150, 150)
	if len(f.commits) != n+1 || f.last(t).reason != behavior.ReasonDrag {
		t.Fatalf("commits %+v, want one drag commit", f.commits[n:])
	}
	app.Pinch("viewport", 0.8, 0.5)
	if z := f.zoom(); !near(z, 1) {
		t.Fatalf("zoom after pinching in = %v", z)
	}
	if last := f.last(t); last.reason != behavior.ReasonPinch || !near(last.crop.Width, 300) {
		t.Fatalf("pinch commit %+v", last)
	}
	// Escape puts back the crop a drag moved.
	before := f.crop()
	n = len(f.commits)
	finger := app.Touch("selection", core.Point{X: 50, Y: 50})
	for _, x := range []core.Points{60, 70, 80, 90} {
		finger.Move(core.Point{X: x, Y: 50})
	}
	if c := f.crop(); near(c.X, before.X) {
		t.Fatalf("the drag did not move the crop")
	}
	app.Key("escape")
	finger.Lift()
	if c := f.crop(); rect(c) != rect(before) || len(f.commits) != n {
		t.Fatalf("crop %v after Escape, want %v; commits %+v", rect(c), rect(before), f.commits[n:])
	}
	// The wheel last: targets without one skip from here.
	app.Wheel("viewport", core.Point{Y: -200}, core.Modifiers{})
	if z := f.zoom(); !near(z, 2) || f.last(t).reason != behavior.ReasonWheel {
		t.Fatalf("zoom %v after a wheel notch, reason %v", z, f.last(t).reason)
	}
}

func TestControlledCrop(t *testing.T) {
	var crop *core.Signal[image.Region]
	f := &fixture{ctl: imagecropper.NewController()}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		crop = core.NewSignal(cx, image.Region{X: 10, Y: 10, Width: 100, Height: 100})
		return imagecropper.Root{
			ImageSize:  stdimage.Pt(400, 300),
			Controller: f.ctl,
			Crop:       crop.Get,
			OnCropChange: func(c image.Region, d *primitive.Details) {
				if c.X > 20 {
					d.Cancel()
					return
				}
				crop.Set(c)
			},
			View: core.View{Label: "Photo", Children: []core.Node{
				imagecropper.Viewport{View: core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
					imagecropper.Selection{View: core.View{TestID: "selection"}},
				}}},
			}},
		}
	}, contract.Desktop)
	f.app.Focus("selection")
	f.app.Key("shift+right")
	f.want(t, "Shift+Right", 20, 10, 100, 100)
	f.app.Key("right")
	f.want(t, "a canceled Right", 20, 10, 100, 100)
	contract.Drag(f.app, "selection", contract.By(core.Point{X: 50}))
	f.want(t, "a canceled drag", 20, 10, 100, 100)
	f.do(func() { crop.Set(image.Region{X: 0, Y: 0, Width: 1000, Height: 50}) })
	f.want(t, "the owner's crop past the image", 0, 0, 400, 50)
}

func TestAgentAndDisabled(t *testing.T) {
	f := start(t, imagecropper.Root{AspectRatio: 0, Shape: image.Circle})
	contract.CheckAgentReady(t, f.app, f.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Photo"},
		Components: []contract.ComponentCheck{{
			Ref: "Photo", Kind: "imagecropper",
			Actions: []string{"setCrop", "setZoom", "rotate", "flip", "reset"},
			State: map[string]any{
				"mode": "box", "shape": "circle", "zoom": 1,
				"crop": map[string]any{"x": 0, "y": 0, "width": 400, "height": 300, "rotation": 0, "flipX": false, "flipY": false},
			},
		}},
	})
	changes := contract.Changes(f.app, f.bridge)
	act := func(action string, args ...any) agent.ActResult {
		var res agent.ActResult
		f.do(func() {
			res = f.bridge.Act(t.Context(), []agent.Step{{Ref: "Photo", Action: action, Args: args}})
		})
		return res
	}
	if res := act("setCrop", 10, 20, 30, 40); !res.OK {
		t.Fatalf("setCrop: %+v", res.Error)
	}
	f.want(t, "setCrop", 10, 20, 30, 40)
	if last := f.last(t); last.reason != behavior.ReasonImperative || last.source != agent.SourceAgent {
		t.Fatalf("agent commit %+v", last)
	}
	changes.Expect(t, contract.ChangeCheck{Key: "crop", Reason: "imperative", Source: "agent"})
	act("rotate", 2)
	act("flip", "vertical")
	c := f.crop()
	if c.Rotation != 180 || !c.FlipY {
		t.Fatalf("crop %+v after rotate and flip", c)
	}
	if res := act("flip", "sideways"); res.OK {
		t.Fatal("flip sideways succeeded")
	}
	act("setZoom", 3)
	if z := f.zoom(); z != 3 {
		t.Fatalf("zoom %v", z)
	}
	act("reset")
	f.want(t, "reset", 0, 0, 400, 300)
	if z := f.zoom(); z != 1 {
		t.Fatalf("zoom after reset %v", z)
	}
}

func TestRTLKeepsPhysicalArrows(t *testing.T) {
	f := start(t, imagecropper.Root{DefaultCrop: image.Region{X: 100, Y: 100, Width: 100, Height: 50}},
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true}))
	if b := frameOf(f.app, "selection"); b.Origin.X != 100 {
		t.Fatalf("the crop mirrored in RTL: %v", b)
	}
	f.app.Focus("selection")
	f.app.Key("right")
	f.want(t, "Right in RTL", 101, 100, 100, 50)
	f.app.Focus("h-e")
	f.app.Key("right")
	f.want(t, "Right on the right handle in RTL", 101, 100, 101, 50)
}

func TestDisabled(t *testing.T) {
	disabled := true
	g := &fixture{ctl: imagecropper.NewController()}
	g.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return imagecropper.Root{
			ImageSize: stdimage.Pt(400, 300), Controller: g.ctl,
			DefaultCrop: image.Region{X: 100, Y: 100, Width: 100, Height: 50},
			View: core.View{Label: "Photo", Disabled: func() bool { return disabled }, Children: []core.Node{
				imagecropper.Viewport{View: core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
					imagecropper.Selection{View: core.View{TestID: "selection"}},
				}}},
				imagecropper.Rotate{View: core.View{TestID: "rotate", Style: core.Style{Height: core.Pt(20)}}},
			}},
		}
	}, contract.Desktop)
	if !g.app.Find("selection").Props.Disabled || !g.app.Find("rotate").Props.Disabled {
		t.Fatal("parts not disabled")
	}
	g.app.Wheel("selection", core.Point{Y: -200}, core.Modifiers{})
	if z := g.zoom(); z != 1 {
		t.Fatalf("a disabled cropper zoomed to %v", z)
	}
	// The controller still changes it.
	g.do(func() { _ = g.ctl.Rotate(1) })
	if c := g.crop(); c.Rotation != 90 {
		t.Fatalf("controller rotate on a disabled cropper: %+v", c)
	}
}

func TestLoadedSizeAndCropImage(t *testing.T) {
	ctl := imagecropper.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return imagecropper.Root{
			Controller: ctl, Shape: image.Circle, AspectRatio: 1,
			View: core.View{Label: "Photo", Children: []core.Node{
				imagecropper.Viewport{View: core.View{Style: core.Style{Width: core.Pt(200), Height: core.Pt(100)}, Children: []core.Node{
					imagecropper.Image{View: core.Image{TestID: "image", Source: core.Src("photo.png")}},
				}}},
			}},
		}
	}, contract.Desktop)
	app.Load("image", core.Size{Width: 40, Height: 20})
	var crop image.Region
	var data []byte
	var err error
	src := stdimage.NewRGBA(stdimage.Rect(0, 0, 40, 20))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	app.Post(func() {
		crop = ctl.Crop()
		data, err = ctl.CropImage(src, image.CropOptions{})
	})
	app.Settle()
	if rect(crop) != [4]float64{10, 0, 20, 20} {
		t.Fatalf("crop of the loaded image %v", rect(crop))
	}
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds().Dx() != 20 {
		t.Fatalf("output %v", out.Bounds())
	}
	if _, _, _, a := out.At(0, 0).RGBA(); a != 0 {
		t.Fatal("a circle's corner is not transparent")
	}
}
