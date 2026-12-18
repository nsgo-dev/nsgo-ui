package behavior_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type dragLog struct {
	drops   []behavior.Drop[string]
	cancels []string
	starts  []string
}

func dragList(log *dragLog, keys []string, opts behavior.DragDropOptions[string], dd **behavior.DragDrop[string]) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		opts.OnDrop = func(d behavior.Drop[string]) { log.drops = append(log.drops, d) }
		opts.OnCancel = func(k string, r behavior.Reason) { log.cancels = append(log.cancels, k+":"+r.String()) }
		opts.OnDragStart = func(k string, r behavior.Reason) { log.starts = append(log.starts, k+":"+r.String()) }
		d := behavior.NewDragDrop(cx, opts)
		*dd = d
		var children []core.Node
		for _, k := range keys {
			children = append(children, d.Bind(cx, core.View{
				TestID:   k,
				Label:    strings.ToUpper(k),
				Style:    core.Style{Height: core.Pt(40)},
				OnPress:  func(core.PressEvent) {},
				Children: []core.Node{core.Text{TestID: k + "-at", ContentFunc: func() string { return d.TargetAt(k).String() }}},
			}, behavior.DragItem[string]{Key: k}))
		}
		children = append(children, d.Keys())
		return core.View{Children: children}
	}
}

func TestDragDropKeyboardReorder(t *testing.T) {
	var (
		log dragLog
		dd  *behavior.DragDrop[string]
	)
	opts := behavior.DragDropOptions[string]{Label: strings.ToUpper}
	app := nsgotest.Start(t, dragList(&log, []string{"a", "b", "c", "d"}, opts, &dd), contract.Desktop)

	app.Key("tab")
	contract.CheckFocus(t, app, "id:a")
	app.Key("space")
	if k, ok := dd.Dragging(); !ok || k != "a" {
		t.Fatalf("space should pick a up, dragging = %q %v", k, ok)
	}
	app.Key("up") // already first: stays at its place
	app.Key("down")
	if got := app.Find("id:b-at").Text; got != "after" {
		t.Fatalf("one step down targets after b, got %q", got)
	}
	app.Key("down")
	contract.CheckFocus(t, app, "id:a") // arrows move the target, not the focus
	app.Key("enter")
	want := []behavior.Drop[string]{{From: "a", To: behavior.DropTarget[string]{Key: "c", Position: behavior.DropAfter}, Reason: behavior.ReasonKeyboard}}
	if !slices.Equal(log.drops, want) {
		t.Fatalf("drops = %+v, want %+v", log.drops, want)
	}
	if _, ok := dd.Dragging(); ok || app.Find("id:c-at").Text != "" {
		t.Fatal("drop should end the drag and clear the target")
	}
	wantSaid := []string{
		"Picked up A. Use the arrow keys to move it, Space or Enter to drop it, Escape to cancel.",
		"A, after B.",
		"A, after C.",
		"Dropped A after C.",
	}
	if !slices.Equal(app.Announced, wantSaid) {
		t.Fatalf("announced %q", app.Announced)
	}

	// Escape puts it back, Tab too, and up from the last moves before others.
	app.Key("end")
	contract.CheckFocus(t, app, "id:a") // not dragging: End is not handled
	app.Key("space")
	app.Key("up")
	app.Key("escape")
	app.Key("space")
	app.Key("tab")
	if len(log.drops) != 1 || !slices.Equal(log.cancels, []string{"a:escapeKey", "a:focusOut"}) {
		t.Fatalf("drops %v cancels %v", log.drops, log.cancels)
	}
	if !slices.Equal(log.starts, []string{"a:keyboard", "a:keyboard", "a:keyboard"}) {
		t.Fatalf("starts = %v", log.starts)
	}
	if got := app.Announced[len(app.Announced)-1]; got != "Moved A back to its original place." {
		t.Fatalf("last announcement %q", got)
	}
}

func TestDragDropKeyboardDropAtOriginCommitsNothing(t *testing.T) {
	var (
		log dragLog
		dd  *behavior.DragDrop[string]
	)
	app := nsgotest.Start(t, dragList(&log, []string{"a", "b", "c"}, behavior.DragDropOptions[string]{}, &dd), contract.Desktop)
	app.Key("tab")
	app.Key("space")
	app.Key("down")
	app.Key("up")
	app.Key("space")
	if len(log.drops) != 0 || len(log.cancels) != 0 {
		t.Fatalf("drops %v cancels %v", log.drops, log.cancels)
	}
	if got := app.Announced[len(app.Announced)-1]; got != "Dropped a back at its original place." {
		t.Fatalf("last announcement %q", got)
	}
}

func TestDragDropNestTargetsAndCanDrop(t *testing.T) {
	var (
		log dragLog
		dd  *behavior.DragDrop[string]
	)
	opts := behavior.DragDropOptions[string]{
		Nest:    true,
		CanDrop: func(from string, to behavior.DropTarget[string]) bool { return to.Key != "c" },
	}
	app := nsgotest.Start(t, dragList(&log, []string{"a", "b", "c", "d"}, opts, &dd), contract.Desktop)
	app.Key("tab")
	app.Key("space")
	var seen []string
	for range 5 {
		app.Key("down")
		tgt, _ := dd.Target()
		seen = append(seen, tgt.Position.String()+" "+tgt.Key)
	}
	want := []string{"inside b", "after b", "inside d", "after d", "after d"}
	if !slices.Equal(seen, want) {
		t.Fatalf("keyboard targets = %v, want %v", seen, want)
	}
	app.Key("escape")
}

func TestDragDropPointer(t *testing.T) {
	var (
		log dragLog
		dd  *behavior.DragDrop[string]
	)
	app := nsgotest.Start(t, dragList(&log, []string{"a", "b", "c", "d"}, behavior.DragDropOptions[string]{}, &dd), contract.Desktop)

	// Below the threshold nothing drags.
	app.Drag("id:a", core.Point{Y: 2})
	if len(log.starts) != 0 {
		t.Fatalf("a short drag started %v", log.starts)
	}

	// The lower half of c drops after it, the upper half of d before it.
	app.Drag("id:a", core.Point{Y: 95})
	app.Drag("id:d", core.Point{Y: -95})
	want := []behavior.Drop[string]{
		{From: "a", To: behavior.DropTarget[string]{Key: "c", Position: behavior.DropAfter}, Reason: behavior.ReasonDrag},
		{From: "d", To: behavior.DropTarget[string]{Key: "b", Position: behavior.DropBefore}, Reason: behavior.ReasonDrag},
	}
	if !slices.Equal(log.drops, want) {
		t.Fatalf("drops = %+v, want %+v", log.drops, want)
	}

	// Next to itself is its own place: nothing to commit.
	app.Drag("id:b", core.Point{Y: 30})
	if len(log.drops) != 2 {
		t.Fatalf("dropping b after a... got %+v", log.drops)
	}

	// Escape cancels a pointer drag; the rest of the gesture is ignored.
	f := app.Touch("id:a", core.Point{X: 10, Y: 20})
	f.Move(core.Point{X: 10, Y: 70})
	if got := app.Find("id:b-at").Text; got != "after" {
		t.Fatalf("hovering b's lower half targets after b, got %q", got)
	}
	app.Key("escape")
	f.Move(core.Point{X: 10, Y: 130})
	f.Lift()
	if len(log.drops) != 2 || !slices.Equal(log.cancels, []string{"a:escapeKey"}) {
		t.Fatalf("drops %v cancels %v", log.drops, log.cancels)
	}
	if _, ok := dd.Dragging(); ok {
		t.Fatal("canceled drag still active")
	}
}

func TestDragDropAutoScrollAndCleanup(t *testing.T) {
	var (
		log   dragLog
		dd    *behavior.DragDrop[string]
		shown *core.Signal[bool]
	)
	var keys []string
	for i := range 12 {
		keys = append(keys, fmt.Sprintf("i%d", i))
	}
	scroll := new(core.Ref)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		shown = core.NewSignal(cx, true)
		return core.Show{When: shown.Get, Then: func(cx *core.Scope) core.Node {
			list := dragList(&log, keys, behavior.DragDropOptions[string]{Scroll: scroll}, &dd)(cx)
			return core.Scroll{Ref: scroll, TestID: "scroll", Style: core.Style{Height: core.Pt(200)}, Children: []core.Node{list}}
		}}
	}, contract.Desktop)

	f := app.Touch("id:i0", core.Point{X: 10, Y: 20})
	f.Move(core.Point{X: 10, Y: 190})
	f.Hold(time.Second)
	if off := app.Find("id:scroll").Offset.Y; off <= 0 {
		t.Fatalf("holding near the bottom edge should scroll, offset %v", off)
	}
	tgt, ok := dd.Target()
	if !ok || tgt.Key == "i4" || tgt.Key == "i0" {
		t.Fatalf("target should follow the scrolled items, got %+v %v", tgt, ok)
	}

	// Unmounting mid-drag stops the auto-scroll and calls nothing.
	app.Post(func() { shown.Set(false) })
	app.Settle()
	f.Hold(time.Second)
	f.Lift()
	if len(log.drops) != 0 || len(log.cancels) != 0 {
		t.Fatalf("unmounted drag committed: drops %v cancels %v", log.drops, log.cancels)
	}
}
