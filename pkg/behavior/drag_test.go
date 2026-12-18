package behavior_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDragThresholdFramesAndEscape(t *testing.T) {
	var (
		log  []string
		d    *behavior.Drag
		last behavior.DragEvent
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		d = behavior.NewDrag(cx, behavior.DragOptions{
			OnStart:  func(ev behavior.DragEvent) { log = append(log, "start:"+ev.Tag.(string)) },
			OnMove:   func(ev behavior.DragEvent) { log = append(log, "move"); last = ev },
			OnEnd:    func(ev behavior.DragEvent) { log = append(log, "end"); last = ev },
			OnCancel: func(ev behavior.DragEvent) { log = append(log, "cancel:"+ev.Reason.String()) },
		})
		return core.View{Children: []core.Node{
			d.Bind(core.View{TestID: "box", Style: core.Style{Width: core.Pt(80), Height: core.Pt(80)}}, "box"),
			d.Keys(),
			behavior.DragPreview{Drag: d, TestID: "preview", Content: func(cx *core.Scope) core.Node {
				return core.Text{Content: "copy"}
			}},
		}}
	}, contract.Desktop)

	// Two points is below the default threshold of three.
	contract.Drag(app, "id:box", contract.By(core.Point{X: 2}))
	if len(log) != 0 || app.Exists("id:preview") {
		t.Fatalf("a short drag started: %v", log)
	}

	f := app.Touch("id:box", core.Point{X: 40, Y: 40})
	f.Move(core.Point{X: 50, Y: 40})
	if !slices.Equal(log, []string{"start:box"}) {
		t.Fatalf("a move waits for the next frame: %v", log)
	}
	if !app.Exists("id:preview") || !app.Find("id:preview").Children[0].Props.ElementsHidden {
		t.Fatal("the preview should float, hidden from assistive technology")
	}
	f.Move(core.Point{X: 70, Y: 60})
	f.Lift()
	if !slices.Equal(log, []string{"start:box", "move", "end"}) {
		t.Fatalf("log = %v", log)
	}
	if last.Offset != (core.Point{X: 30, Y: 20}) || last.Origin.Size.Width != 80 {
		t.Fatalf("last event %+v", last)
	}
	if app.Exists("id:preview") {
		t.Fatal("the preview should go with the drag")
	}

	log = nil
	f = app.Touch("id:box", core.Point{X: 40, Y: 40})
	f.Move(core.Point{X: 60, Y: 40})
	app.Key("escape")
	f.Move(core.Point{X: 80, Y: 40})
	f.Lift()
	if !slices.Equal(log, []string{"start:box", "cancel:escapeKey"}) || d.Dragging() {
		t.Fatalf("log = %v", log)
	}
}

func TestSettleDraft(t *testing.T) {
	var (
		value *core.Signal[int]
		s     *behavior.SettleDraft[int]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignal(cx, 1)
		s = behavior.NewSettleDraft(cx, behavior.SettleDraftOptions[int]{
			Value: value.Get,
			Equal: func(a, b int) bool { return a == b },
		})
		return core.Text{TestID: "v", ContentFunc: func() string { return string(rune('0' + s.Get())) }}
	}, contract.Desktop)
	shown := func() string { return app.Find("id:v").Text }

	app.Post(func() { s.Set(2) })
	app.Settle()
	if shown() != "2" {
		t.Fatalf("the draft shows: %s", shown())
	}
	app.Post(func() { value.Set(2) })
	app.Settle()
	app.Post(func() { value.Set(3) }) // the draft is gone: the value shows
	app.Settle()
	if shown() != "3" {
		t.Fatalf("caught up then changed: %s", shown())
	}

	// Another value wins over the draft.
	app.Post(func() { s.Set(5) })
	app.Settle()
	app.Post(func() { value.Set(4) })
	app.Settle()
	if shown() != "4" {
		t.Fatalf("another change should win: %s", shown())
	}

	// A value that never comes drops the draft after a second.
	app.Post(func() { s.Set(7) })
	app.Settle()
	app.Advance(900 * time.Millisecond)
	if shown() != "7" {
		t.Fatalf("draft %s", shown())
	}
	app.Advance(200 * time.Millisecond)
	if shown() != "4" {
		t.Fatalf("timed out draft %s", shown())
	}
}
