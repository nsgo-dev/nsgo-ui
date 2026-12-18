package behavior_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func box(x, y, w, h core.Points) core.Bounds {
	return core.Bounds{Origin: core.Point{X: x, Y: y}, Size: core.Size{Width: w, Height: h}}
}

// frame renders one box with a body and eight handles.
func frame(t *testing.T, opts behavior.ResizeOptions[string]) (*nsgotest.App, *behavior.Resize[string]) {
	t.Helper()
	var r *behavior.Resize[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		r = behavior.NewResize(cx, opts)
		handle := func(h behavior.ResizeHandle, x, y func(core.Bounds) core.Points) core.Node {
			return r.Bind(core.View{
				TestID: "h-" + h.String(), Label: "Resize " + h.String(),
				StyleFunc: func() core.Style {
					b := r.Box("img")
					return core.Style{Position: core.Absolute, Left: core.Pt(x(b) - 5), Top: core.Pt(y(b) - 5), Width: core.Pt(10), Height: core.Pt(10)}
				},
			}, "img", h)
		}
		left := func(b core.Bounds) core.Points { return b.Origin.X }
		midX := func(b core.Bounds) core.Points { return b.Origin.X + b.Size.Width/2 }
		right := func(b core.Bounds) core.Points { return b.Origin.X + b.Size.Width }
		top := func(b core.Bounds) core.Points { return b.Origin.Y }
		midY := func(b core.Bounds) core.Points { return b.Origin.Y + b.Size.Height/2 }
		bottom := func(b core.Bounds) core.Points { return b.Origin.Y + b.Size.Height }
		return core.View{Style: core.Style{Width: core.Pt(600), Height: core.Pt(500)}, Children: []core.Node{
			r.Bind(core.View{TestID: "body", Label: "Move image", StyleFunc: func() core.Style {
				b := r.Box("img")
				return core.Style{Position: core.Absolute, Left: core.Pt(b.Origin.X + 6), Top: core.Pt(b.Origin.Y + 6), Width: core.Pt(b.Size.Width - 12), Height: core.Pt(b.Size.Height - 12)}
			}}, "img", behavior.ResizeMove),
			handle(behavior.ResizeN, midX, top), handle(behavior.ResizeE, right, midY),
			handle(behavior.ResizeS, midX, bottom), handle(behavior.ResizeW, left, midY),
			handle(behavior.ResizeNE, right, top), handle(behavior.ResizeNW, left, top),
			handle(behavior.ResizeSE, right, bottom), handle(behavior.ResizeSW, left, bottom),
			r.Keys(),
		}}
	}, contract.Desktop, nsgotest.Size(700, 600))
	return app, r
}

func TestResizeHandlesLimitsAndGrid(t *testing.T) {
	var changes []behavior.ResizeChange[string]
	app, r := frame(t, behavior.ResizeOptions[string]{
		Default:  map[string]core.Bounds{"img": box(100, 100, 200, 100)},
		Min:      func(string) core.Size { return core.Size{Width: 50, Height: 40} },
		Max:      func(string) core.Size { return core.Size{Width: 300} },
		Bounds:   func(string) (core.Bounds, bool) { return box(0, 0, 500, 400), true },
		Step:     10,
		Label:    func(string) string { return "Photo" },
		OnChange: func(c behavior.ResizeChange[string]) { changes = append(changes, c) },
	})

	// The bottom-right corner lands on the grid.
	app.Drag("id:h-se", core.Point{X: 33, Y: 47})
	if b := r.Box("img"); b != box(100, 100, 230, 150) {
		t.Fatalf("se: %v", b)
	}
	contract.Announced(t, app, "Resized Photo to 230 by 150.")

	// The right edge stops at the largest width, the left one at the
	// smallest.
	app.Drag("id:h-e", core.Point{X: 200, Y: 30})
	app.Drag("id:h-w", core.Point{X: 400})
	if b := r.Box("img"); b != box(350, 100, 50, 150) {
		t.Fatalf("e and w: %v", b)
	}

	// The body moves the box and stays inside the bounds.
	app.Drag("id:body", core.Point{X: 300, Y: -200})
	if b := r.Box("img"); b != box(450, 0, 50, 150) {
		t.Fatalf("move: %v", b)
	}

	// The top edge only takes Up and Down, Shift a large step.
	app.Focus("id:h-s")
	app.Key("left")
	app.Key("down")
	app.Key("shift+down")
	if b := r.Box("img"); b != box(450, 0, 50, 260) {
		t.Fatalf("keys: %v", b)
	}
	contract.Announced(t, app, "Resized Photo to 50 by 160.", "Resized Photo to 50 by 260.")

	// Escape puts a drag back.
	f := app.Touch("id:h-n", core.Point{X: 5, Y: 5})
	f.Move(core.Point{X: 5, Y: 60})
	if b := r.Box("img"); b.Size.Height >= 260 {
		t.Fatalf("dragging n: %v", b)
	}
	app.Key("escape")
	f.Lift()
	if b := r.Box("img"); b != box(450, 0, 50, 260) {
		t.Fatalf("escape: %v", b)
	}

	var reasons []string
	for _, c := range changes {
		reasons = append(reasons, c.Reason.String())
	}
	if !slices.Equal(reasons, []string{"drag", "drag", "drag", "drag", "resizeKey", "resizeKey"}) {
		t.Fatalf("reasons %v", reasons)
	}
}

func TestResizeAspectRatio(t *testing.T) {
	app, r := frame(t, behavior.ResizeOptions[string]{
		Default: map[string]core.Bounds{"img": box(100, 100, 160, 90)},
		Aspect:  func(string) float64 { return 16.0 / 9 },
		Step:    1,
	})
	// A corner follows the edge that moved further.
	app.Drag("id:h-se", core.Point{X: 32, Y: 5})
	if b := r.Box("img"); b != box(100, 100, 192, 108) {
		t.Fatalf("se: %v", b)
	}
	// An edge changes the other side around its middle.
	app.Focus("id:h-n")
	app.Key("shift+up")
	b := r.Box("img")
	if abs(b.Size.Height-118) > 0.01 || abs(b.Origin.Y-90) > 0.01 || abs(b.Size.Width-118*16.0/9) > 0.01 || abs(b.Origin.X+b.Size.Width/2-196) > 0.01 {
		t.Fatalf("n: %v", b)
	}
}

func TestResizeShiftKeepsShapeAndImperative(t *testing.T) {
	var reasons []string
	app, r := frame(t, behavior.ResizeOptions[string]{
		Default:  map[string]core.Bounds{"img": box(100, 100, 200, 100)},
		Disabled: func(k string) bool { return false },
		OnChange: func(c behavior.ResizeChange[string]) { reasons = append(reasons, c.Reason.String()) },
	})
	app.KeyDown("shift")
	app.Drag("id:h-se", core.Point{X: 100, Y: 10})
	app.KeyUp("shift")
	if b := r.Box("img"); b != box(100, 100, 300, 150) {
		t.Fatalf("shift corner: %v", b)
	}
	app.Post(func() {
		if b := r.Resolve("img", behavior.ResizeE, core.Point{X: -1000}); b != box(100, 100, 1, 150) {
			t.Errorf("Resolve: %v", b)
		}
		r.ResizeBy("img", behavior.ResizeW, core.Point{X: 20})
		r.ResizeTo("img", box(0, 0, 10, 10))
	})
	app.Settle()
	if b := r.Box("img"); b != box(0, 0, 10, 10) {
		t.Fatalf("imperative: %v", b)
	}
	if !slices.Equal(reasons, []string{"drag", "imperative", "imperative"}) {
		t.Fatalf("reasons %v", reasons)
	}
}

func abs(v core.Points) core.Points {
	if v < 0 {
		return -v
	}
	return v
}
