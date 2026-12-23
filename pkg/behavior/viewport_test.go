package behavior_test

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type viewportLog struct{ changes, commits []string }

func (l *viewportLog) add(to *[]string) func(behavior.ViewportValue, behavior.Reason) {
	return func(v behavior.ViewportValue, r behavior.Reason) {
		*to = append(*to, fmt.Sprintf("%s:%g,%g@%g", r, round2(float64(v.X)), round2(float64(v.Y)), round2(v.Zoom)))
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// nodeRefs are the canvasFrame's nodes.
var nodeRefs = map[string]*core.Ref{}

var boardNodes = map[string]core.Bounds{
	"a": {Origin: core.Point{X: 20, Y: 20}, Size: core.Size{Width: 60, Height: 40}},
	"b": {Origin: core.Point{X: 330, Y: 400}, Size: core.Size{Width: 60, Height: 40}},
}

// canvasFrame is a 400 by 300 frame showing two nodes through a Viewport.
func canvasFrame(t *testing.T, opts behavior.ViewportOptions) (*nsgotest.App, *behavior.Viewport, *viewportLog) {
	t.Helper()
	log := &viewportLog{}
	opts.OnChange = log.add(&log.changes)
	opts.OnCommit = log.add(&log.commits)
	var vp *behavior.Viewport
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		vp = behavior.NewViewport(cx, opts)
		var nodes []core.Node
		for _, k := range []string{"a", "b"} {
			r := boardNodes[k]
			nodeRefs[k] = new(core.Ref)
			nodes = append(nodes, vp.BindNode(core.View{
				Ref: nodeRefs[k], TestID: k, Label: k, Role: core.RoleButton, Focusable: func() bool { return true },
				StyleFunc: func() core.Style { return vp.Place(r) },
			}, func() core.Bounds { return r }))
		}
		return vp.Bind(core.View{
			TestID: "frame", Label: "Board",
			Style:    core.Style{Width: core.Pt(400), Height: core.Pt(300), Overflow: core.Hidden},
			Children: nodes,
		})
	}, contract.Desktop)
	return app, vp, log
}

func TestViewportWheelPansAndZooms(t *testing.T) {
	app, vp, log := canvasFrame(t, behavior.ViewportOptions{})
	// The wheel pans the content as a scroll would.
	app.Wheel("id:frame", core.Point{X: 10, Y: 40}, core.Modifiers{})
	if v := vp.Value(); v != (behavior.ViewportValue{X: -10, Y: -40, Zoom: 1}) {
		t.Fatalf("wheel: %+v", v)
	}
	if !slices.Equal(log.commits, []string{"wheel:-10,-40@1"}) {
		t.Fatalf("commits %v", log.commits)
	}
	// With Command it zooms around the pointer, the middle here: the
	// canvas point there stays put.
	before := vp.ToCanvas(core.Point{X: 200, Y: 150})
	app.Wheel("id:frame", core.Point{Y: -200}, core.Modifiers{Platform: true})
	if z := vp.Zoom(); z != 2 {
		t.Fatalf("zoom %v, want 2", z)
	}
	if after := vp.ToCanvas(core.Point{X: 200, Y: 150}); after != before {
		t.Fatalf("the point under the pointer moved: %v -> %v", before, after)
	}
	contract.Announced(t, app, "Zoom 200%")
	// Control zooms too, kept within MaxZoom.
	app.Wheel("id:frame", core.Point{Y: -2000}, core.Modifiers{Control: true})
	if z := vp.Zoom(); z != 4 {
		t.Fatalf("zoom %v, want the limit 4", z)
	}
}

func TestViewportZoomKeysAnnounce(t *testing.T) {
	app, vp, log := canvasFrame(t, behavior.ViewportOptions{})
	app.Focus("id:frame")
	app.Key("=")
	if z := vp.Zoom(); z != 1.25 {
		t.Fatalf("+: %v", z)
	}
	contract.Announced(t, app, "Zoom 125%")
	app.Key("-")
	app.Key("-")
	if z := round2(vp.Zoom()); z != 0.8 {
		t.Fatalf("−: %v", z)
	}
	contract.Announced(t, app, "Zoom 80%")
	app.Key("0")
	if z := vp.Zoom(); z != 1 {
		t.Fatalf("0: %v", z)
	}
	// The zoom keys keep the middle of the frame in place.
	if got := vp.ToCanvas(core.Point{X: 200, Y: 150}); got != (core.Point{X: 200, Y: 150}) {
		t.Fatalf("middle moved to %v", got)
	}
	contract.Announced(t, app, "Zoom 100%")
	if r := log.commits[len(log.commits)-1]; r != "zoomKey:0,0@1" {
		t.Fatalf("last commit %q", r)
	}
	// The arrows pan the focused frame, Shift ten times as far.
	app.Key("right")
	app.Key("shift+down")
	if v := vp.Value(); v.X != -40 || v.Y != -400 {
		t.Fatalf("arrows: %+v", v)
	}
	// At a limit the key still says the zoom.
	for range 20 {
		app.Key("=")
	}
	app.Announced = nil
	app.Key("=")
	contract.Announced(t, app, "Zoom 400%")
}

func TestViewportPinchZoomsAroundTheFingers(t *testing.T) {
	app, vp, log := canvasFrame(t, behavior.ViewportOptions{NoInertia: true})
	app.Pinch("id:frame", 1, 1.5, 2)
	if z := vp.Zoom(); z != 2 {
		t.Fatalf("pinch zoom %v", z)
	}
	// The fingers are at the frame's middle: what was there stays there.
	if got := vp.ToCanvas(core.Point{X: 200, Y: 150}); got != (core.Point{X: 200, Y: 150}) {
		t.Fatalf("pinch moved the middle to %v", got)
	}
	if n := len(log.commits); n != 1 || log.commits[0] != "pinch:-200,-150@2" {
		t.Fatalf("pinch commits %v", log.commits)
	}
	if len(log.changes) < 2 {
		t.Fatalf("pinch changes %v", log.changes)
	}
}

func TestViewportDragPansAndCoasts(t *testing.T) {
	app, vp, log := canvasFrame(t, behavior.ViewportOptions{})
	// A drag on the empty frame pans with it.
	app.DragAt("id:frame", core.Point{X: 300, Y: 250}, core.Point{X: -50, Y: 0}, core.Point{X: -100, Y: -20})
	app.Advance(5 * time.Second)
	v := vp.Value()
	if v.X > -100 || v.Y > -20 || v.Zoom != 1 {
		t.Fatalf("drag: %+v", v)
	}
	if c := log.commits; len(c) != 1 || c[0][:5] != "drag:" {
		t.Fatalf("drag commits %v", c)
	}
}

func TestViewportFitRevealAndConversions(t *testing.T) {
	app, vp, log := canvasFrame(t, behavior.ViewportOptions{})
	all := core.Bounds{Origin: core.Point{X: 20, Y: 20}, Size: core.Size{Width: 370, Height: 420}}
	app.Post(func() { vp.Fit(all, behavior.FitOptions{Padding: 20}) })
	app.Settle()
	v := vp.Value()
	if round2(v.Zoom) != 0.62 {
		t.Fatalf("fit zoom %v", v.Zoom)
	}
	// The fitted rectangle sits in the middle of the frame.
	r := vp.Rect(all)
	if mx, my := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2; math.Abs(float64(mx-200)) > 0.01 || math.Abs(float64(my-150)) > 0.01 {
		t.Fatalf("fit middle %v,%v", mx, my)
	}
	if got := vp.ToScreen(vp.ToCanvas(core.Point{X: 33, Y: 77})); math.Abs(float64(got.X-33)) > 1e-3 || math.Abs(float64(got.Y-77)) > 1e-3 {
		t.Fatalf("round trip %v", got)
	}
	// ZoomTo, ZoomBy and PanBy are imperative.
	app.Post(func() {
		vp.ZoomTo(1)
		vp.Set(behavior.ViewportValue{Zoom: 1}, 0)
		vp.PanBy(-10, 0)
		vp.ZoomBy(2)
	})
	app.Settle()
	if v := vp.Value(); v.Zoom != 2 || v.X != -220 || v.Y != -150 {
		t.Fatalf("calls: %+v", v)
	}
	if !slices.ContainsFunc(log.commits, func(s string) bool { return s == "imperative:-10,0@1" }) {
		t.Fatalf("commits %v", log.commits)
	}
	// Visible is the canvas the frame shows.
	if vis := vp.Visible(); vis != (core.Bounds{Origin: core.Point{X: 110, Y: 75}, Size: core.Size{Width: 200, Height: 150}}) {
		t.Fatalf("visible %+v", vis)
	}
}

func TestViewportPansToAFocusedNode(t *testing.T) {
	app, vp, log := canvasFrame(t, behavior.ViewportOptions{})
	// b lies below the frame, clipped; focusing it, as a spatial move or
	// the platform's Tab does, brings it in with the margin.
	app.Post(func() { nodeRefs["b"].Focus() })
	app.Settle()
	contract.CheckFocus(t, app, "id:b")
	r := vp.Rect(boardNodes["b"])
	if r.Origin.X+r.Size.Width != 400-16 || r.Origin.Y+r.Size.Height != 300-16 {
		t.Fatalf("b on screen at %+v", r)
	}
	if c := log.commits[len(log.commits)-1]; c[:6] != "focus:" {
		t.Fatalf("commit %q", c)
	}
	// a, now above the frame, comes back.
	app.Post(func() { nodeRefs["a"].Focus() })
	app.Settle()
	if r := vp.Rect(boardNodes["a"]); r.Origin.X != 16 || r.Origin.Y != 16 {
		t.Fatalf("a on screen at %+v", r)
	}
	// A node in view does not move it.
	n := len(log.commits)
	app.Focus("id:frame")
	app.Focus("id:a")
	app.Settle()
	if len(log.commits) != n {
		t.Fatal("focusing a node in view moved the viewport")
	}
}

func TestViewportControlledAndDisabled(t *testing.T) {
	var value *core.Signal[behavior.ViewportValue]
	var vp *behavior.Viewport
	disabled := false
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignal(cx, behavior.ViewportValue{Zoom: 1})
		vp = behavior.NewViewport(cx, behavior.ViewportOptions{
			Value:    value.Get,
			OnChange: func(v behavior.ViewportValue, _ behavior.Reason) { value.Set(v) },
			Disabled: func() bool { return disabled },
			MinZoom:  func() float64 { return 0.5 },
		})
		return vp.Bind(core.View{TestID: "frame", Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}})
	}, contract.Desktop)
	app.Wheel("id:frame", core.Point{Y: 30}, core.Modifiers{})
	if value.GetUntracked().Y != -30 {
		t.Fatalf("controlled wheel: %+v", value.GetUntracked())
	}
	app.Post(func() { vp.ZoomTo(0.1) })
	app.Settle()
	if vp.Zoom() != 0.5 {
		t.Fatalf("MinZoom: %v", vp.Zoom())
	}
	disabled = true
	before := value.GetUntracked()
	app.Wheel("id:frame", core.Point{Y: 30}, core.Modifiers{})
	app.Focus("id:frame")
	app.Key("=")
	app.Pinch("id:frame", 1, 2)
	if got := value.GetUntracked(); got != before {
		t.Fatalf("moved while disabled: %+v", got)
	}
}

func TestViewportDisabledWheelDeclinesToEnclosingScroll(t *testing.T) {
	disabled := true
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		vp := behavior.NewViewport(cx, behavior.ViewportOptions{
			Disabled: func() bool { return disabled },
		})
		return core.Scroll{
			TestID: "page",
			Style:  core.Style{Width: core.Pt(300), Height: core.Pt(150)},
			Children: []core.Node{
				core.View{
					Style: core.Style{Height: core.Pt(600)},
					Children: []core.Node{
						vp.Bind(core.View{TestID: "frame", Style: core.Style{Width: core.Pt(300), Height: core.Pt(100)}}),
					},
				},
			},
		}
	}, contract.Desktop)

	app.Wheel("id:frame", core.Point{Y: -40}, core.Modifiers{})
	if y := app.Find("id:page").Offset.Y; y != 40 {
		t.Fatalf("disabled viewport did not pass wheel to enclosing scroll: offset %v", y)
	}
	disabled = false
	app.Wheel("id:frame", core.Point{Y: -40}, core.Modifiers{})
	if y := app.Find("id:page").Offset.Y; y != 40 {
		t.Fatalf("enabled viewport let enclosing scroll move to %v", y)
	}
}
