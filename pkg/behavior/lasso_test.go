package behavior_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type lassoLog struct {
	changes []behavior.LassoChange[string]
	cancels []behavior.Reason
	starts  int
}

// lassoCanvas lays out items on a 300 by 200 surface: a and b on top, c
// and d below, e (not selectable) at the bottom right.
func lassoCanvas(log *lassoLog, selected *[]string, out **behavior.Lasso[string]) func(cx *core.Scope) core.Node {
	at := map[string]core.Point{"a": {X: 10, Y: 10}, "b": {X: 100, Y: 10}, "c": {X: 10, Y: 100}, "d": {X: 100, Y: 100}, "e": {X: 220, Y: 140}}
	return func(cx *core.Scope) core.Node {
		sel := core.NewSignalFunc(cx, *selected, slices.Equal[[]string])
		l := behavior.NewLasso(cx, behavior.LassoOptions[string]{
			Selected:   sel.Get,
			Selectable: func(k string) bool { return k != "e" },
			OnChange: func(c behavior.LassoChange[string]) {
				log.changes = append(log.changes, c)
				sel.Set(c.Keys)
				*selected = c.Keys
			},
			OnStart:  func() { log.starts++ },
			OnCancel: func(r behavior.Reason) { log.cancels = append(log.cancels, r) },
		})
		*out = l
		var items []core.Node
		for _, k := range []string{"a", "b", "c", "d", "e"} {
			p := at[k]
			items = append(items, l.Bind(cx, core.View{
				TestID:   k,
				Label:    k,
				Selected: func() bool { return slices.Contains(sel.Get(), k) },
				OnPress:  func(core.PressEvent) {},
				Style: core.Style{Position: core.Absolute, Left: core.Pt(p.X), Top: core.Pt(p.Y),
					Width: core.Pt(40), Height: core.Pt(40)},
			}, k))
		}
		items = append(items, l.Keys(), behavior.LassoRect[string]{Lasso: l, TestID: "rect"})
		return l.Surface(core.View{
			TestID:   "surface",
			Style:    core.Style{Width: core.Pt(300), Height: core.Pt(200)},
			Children: items,
		})
	}
}

func TestLassoPointer(t *testing.T) {
	var (
		log      lassoLog
		selected = []string{}
		l        *behavior.Lasso[string]
	)
	app := nsgotest.Start(t, lassoCanvas(&log, &selected, &l), contract.Desktop)

	// Drawn from empty space over a and b: they show as hit, and nothing
	// changes until the finger lifts.
	f := app.Touch("id:surface", core.Point{X: 5, Y: 5})
	f.Move(core.Point{X: 120, Y: 30})
	f.Move(core.Point{X: 120, Y: 30})
	if !l.Drawing() || !slices.Equal(l.Preview(), []string{"a", "b"}) {
		t.Fatalf("preview = %v drawing %v", l.Preview(), l.Drawing())
	}
	if !app.Exists("id:rect") || !app.Find("id:rect").Children[0].Props.ElementsHidden {
		t.Fatal("the rectangle should show, hidden from assistive technology")
	}
	if r := l.Rect(); r.Size.Width != 115 || r.Size.Height != 25 {
		t.Fatalf("rect = %+v", r)
	}
	if !l.Hit("a") || l.Hit("c") || len(log.changes) != 0 || log.starts != 1 {
		t.Fatalf("hits a %v c %v, changes %v", l.Hit("a"), l.Hit("c"), log.changes)
	}
	f.Lift()
	if len(log.changes) != 1 || !slices.Equal(log.changes[0].Keys, []string{"a", "b"}) ||
		log.changes[0].Reason != behavior.ReasonLasso || log.changes[0].Added {
		t.Fatalf("changes = %+v", log.changes)
	}
	if l.Drawing() || app.Exists("id:rect") || l.Preview() != nil {
		t.Fatal("the rectangle should go as the finger lifts")
	}
	contract.Announced(t, app, "2 items selected.")

	// Shift adds; the unselectable item is never hit.
	app.KeyDown("shift")
	app.DragAt("id:surface", core.Point{X: 290, Y: 190}, core.Point{X: -200, Y: -70})
	app.KeyUp("shift")
	if len(log.changes) != 2 || !slices.Equal(log.changes[1].Keys, []string{"a", "b", "d"}) || !log.changes[1].Added {
		t.Fatalf("Shift should add d, got %+v", log.changes)
	}
	contract.Announced(t, app, "3 items selected.")

	// Without Shift the rectangle replaces the selection.
	app.DragAt("id:surface", core.Point{X: 5, Y: 90}, core.Point{X: 50, Y: 40})
	if !slices.Equal(selected, []string{"c"}) {
		t.Fatalf("selected = %v, want [c]", selected)
	}

	// Escape lets it go without a change.
	n := len(log.changes)
	f = app.Touch("id:surface", core.Point{X: 5, Y: 5})
	f.Move(core.Point{X: 200, Y: 190})
	f.Move(core.Point{X: 200, Y: 190})
	if !slices.Equal(l.Preview(), []string{"a", "b", "c", "d"}) {
		t.Fatalf("preview = %v", l.Preview())
	}
	app.Key("escape")
	f.Lift()
	if len(log.changes) != n || !slices.Equal(log.cancels, []behavior.Reason{behavior.ReasonEscapeKey}) || !slices.Equal(selected, []string{"c"}) {
		t.Fatalf("Escape: changes %v cancels %v selected %v", log.changes, log.cancels, selected)
	}

	// A drag starting on an item is not a lasso.
	app.Drag("id:a", core.Point{X: 150, Y: 150})
	if log.starts != 4 || len(log.changes) != n {
		t.Fatalf("a drag from an item drew: starts %d", log.starts)
	}
	// Drawing what is selected already changes nothing, but still says
	// the count.
	app.DragAt("id:surface", core.Point{X: 5, Y: 90}, core.Point{X: 50, Y: 40})
	if len(log.changes) != n {
		t.Fatalf("an unchanged selection was reported: %+v", log.changes[n:])
	}
	contract.Announced(t, app, "1 item selected.")
}

func TestLassoCancelAndDisabled(t *testing.T) {
	var (
		l        *behavior.Lasso[string]
		cancels  []behavior.Reason
		changes  int
		disabled = true
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		l = behavior.NewLasso(cx, behavior.LassoOptions[string]{
			Disabled: func() bool { return disabled },
			OnChange: func(behavior.LassoChange[string]) { changes++ },
			OnCancel: func(r behavior.Reason) { cancels = append(cancels, r) },
			Message:  func(n int) string { return "" },
		})
		return l.Surface(core.View{TestID: "surface", Style: core.Style{Width: core.Pt(200), Height: core.Pt(200)}, Children: []core.Node{
			l.Bind(cx, core.View{TestID: "x", Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}}, "x"),
		}})
	}, contract.Desktop)
	app.DragAt("id:surface", core.Point{X: 100, Y: 100}, core.Point{X: -90, Y: -90})
	if changes != 0 || l.Drawing() {
		t.Fatal("a disabled lasso drew")
	}
	disabled = false
	f := app.Touch("id:surface", core.Point{X: 100, Y: 100})
	f.Move(core.Point{X: 10, Y: 10})
	f.Move(core.Point{X: 10, Y: 10})
	if !l.Hit("x") {
		t.Fatal("x should be hit")
	}
	if !l.Cancel(0) || l.Cancel(0) {
		t.Fatal("Cancel reports whether one was drawn")
	}
	f.Lift()
	if changes != 0 || !slices.Equal(cancels, []behavior.Reason{behavior.ReasonImperative}) {
		t.Fatalf("changes %d cancels %v", changes, cancels)
	}
	if behavior.LassoMessage(0) != "No items selected." || behavior.ReasonLasso.String() != "lasso" {
		t.Fatal("messages and reason names")
	}
}
