package behavior_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMovePointerKeysAndCancel(t *testing.T) {
	var (
		pos     core.Point
		ends    []core.Point
		cancels []core.Point
		reasons []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		m := behavior.NewMove(cx, behavior.MoveOptions{
			Axis:    behavior.AxisHorizontal,
			OnStart: func(r behavior.Reason) { reasons = append(reasons, r.String()) },
			OnMove:  func(e behavior.MoveEvent) { pos.X += e.Delta.X; pos.Y += e.Delta.Y },
			OnEnd:   func(e behavior.MoveEvent) { ends = append(ends, e.Offset) },
			OnCancel: func(e behavior.MoveEvent) {
				cancels = append(cancels, e.Offset)
				pos.X -= e.Offset.X
			},
		})
		return core.View{Children: []core.Node{
			m.Bind(core.View{TestID: "handle", Label: "Splitter", Style: core.Style{Width: core.Pt(20), Height: core.Pt(40)}}),
			m.Keys(),
		}}
	}, contract.Desktop)

	app.Drag("id:handle", core.Point{X: 60, Y: 30})
	if pos != (core.Point{X: 60}) || !slices.Equal(ends, []core.Point{{X: 60}}) {
		t.Fatalf("pointer move: pos %v ends %v", pos, ends)
	}

	app.Key("tab")
	contract.CheckFocus(t, app, "id:handle")
	app.Key("right")
	app.Key("shift+left")
	app.Key("up") // off the axis: ignored
	if pos != (core.Point{X: -30}) {
		t.Fatalf("keyboard move: pos %v", pos)
	}

	f := app.Touch("id:handle", core.Point{X: 10, Y: 10})
	f.Move(core.Point{X: 50, Y: 10})
	app.Key("escape")
	f.Move(core.Point{X: 90, Y: 10})
	f.Lift()
	if pos != (core.Point{X: -30}) || !slices.Equal(cancels, []core.Point{{X: 40}}) {
		t.Fatalf("escape should cancel the pointer move: pos %v cancels %v", pos, cancels)
	}
	if !slices.Equal(reasons, []string{"drag", "keyboard", "keyboard", "drag"}) {
		t.Fatalf("start reasons = %v", reasons)
	}
}

func TestSwipeThresholdsAndReverse(t *testing.T) {
	var swiped, canceled []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s := behavior.NewSwipe(cx, behavior.SwipeOptions{
			Directions:    behavior.SwipeRight | behavior.SwipeLeft,
			Distance:      80,
			OnSwipe:       func(e behavior.SwipeEvent) { swiped = append(swiped, e.Direction.String()) },
			OnSwipeCancel: func(e behavior.SwipeEvent) { canceled = append(canceled, e.Direction.String()) },
		})
		return s.Bind(core.View{TestID: "toast", Style: core.Style{Width: core.Pt(200), Height: core.Pt(60)}})
	}, contract.Desktop)

	// Far enough commits.
	f := app.Touch("id:toast", core.Point{X: 100, Y: 30})
	for x := core.Points(110); x <= 190; x += 10 {
		f.Move(core.Point{X: x, Y: 30})
	}
	f.Lift()
	// Fast enough commits however short.
	app.Drag("id:toast", core.Point{X: -40})
	// Short and slow snaps back.
	f = app.Touch("id:toast", core.Point{X: 100, Y: 30})
	f.Move(core.Point{X: 115, Y: 30})
	f.Move(core.Point{X: 120, Y: 30})
	f.Hold(200 * time.Millisecond)
	f.Lift()
	// Going back toward the start cancels even past the distance.
	f = app.Touch("id:toast", core.Point{X: 10, Y: 30})
	for x := core.Points(20); x <= 120; x += 10 {
		f.Move(core.Point{X: x, Y: 30})
	}
	f.Move(core.Point{X: 100, Y: 30})
	f.Lift()
	// A vertical drag is not a swipe here.
	app.Drag("id:toast", core.Point{Y: 80})

	if !slices.Equal(swiped, []string{"right", "left"}) {
		t.Fatalf("swiped = %v", swiped)
	}
	if !slices.Equal(canceled, []string{"right", "right"}) {
		t.Fatalf("canceled = %v", canceled)
	}
}

func TestSwipeProjectsWhereAReleaseCoasts(t *testing.T) {
	var last behavior.SwipeEvent
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s := behavior.NewSwipe(cx, behavior.SwipeOptions{
			Directions:    behavior.SwipeRight,
			OnSwipe:       func(e behavior.SwipeEvent) { last = e },
			OnSwipeCancel: func(e behavior.SwipeEvent) { last = e },
		})
		return s.Bind(core.View{TestID: "card", Style: core.Style{Width: core.Pt(200), Height: core.Pt(60)}})
	}, contract.Desktop)

	// A flick coasts past where it was released, by ProjectDistance of its
	// speed.
	f := app.Touch("id:card", core.Point{X: 20, Y: 30})
	for x := core.Points(30); x <= 80; x += 10 {
		f.Move(core.Point{X: x, Y: 30})
	}
	f.Lift()
	want := last.Distance + behavior.ProjectDistance(last.Velocity.X, behavior.DecelerationNormal)
	if last.Velocity.X <= 0 || last.Projected <= last.Distance || math.Abs(float64(last.Projected-want)) > 0.01 {
		t.Fatalf("flick: distance=%v velocity=%v projected=%v, want %v", last.Distance, last.Velocity, last.Projected, want)
	}

	// Held still before it lifts, it stays where it was released.
	f = app.Touch("id:card", core.Point{X: 20, Y: 30})
	f.Move(core.Point{X: 35, Y: 30})
	f.Move(core.Point{X: 40, Y: 30})
	f.Hold(200 * time.Millisecond)
	f.Lift()
	if last.Velocity.X != 0 || last.Projected != last.Distance {
		t.Fatalf("held: velocity=%v projected=%v distance=%v", last.Velocity, last.Projected, last.Distance)
	}
}
