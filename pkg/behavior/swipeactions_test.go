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

type mailLog struct {
	changes []string
	full    []string
	pressed []string
}

// inbox is two rows with a Pin action at their start and Archive and
// Delete at their end; a full swipe deletes.
func inbox(t *testing.T, env ...nsgotest.Option) (*nsgotest.App, *behavior.SwipeActions[string], *mailLog) {
	t.Helper()
	log := &mailLog{}
	var s *behavior.SwipeActions[string]
	opts := append([]nsgotest.Option{contract.Desktop}, env...)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s = behavior.NewSwipeActions(cx, behavior.SwipeActionsOptions[string]{
			OnChange: func(o *behavior.SwipeOpen[string], r behavior.Reason) {
				if o == nil {
					log.changes = append(log.changes, "closed:"+r.String())
				} else {
					log.changes = append(log.changes, o.Key+" "+o.Side.String()+":"+r.String())
				}
			},
			OnFullSwipe: func(k string, side behavior.SwipeSide) bool {
				log.full = append(log.full, k+" "+side.String())
				return side == behavior.SwipeEnd
			},
		})
		row := func(cx *core.Scope, k string) core.Node {
			action := func(name string, side behavior.SwipeSide) core.Node {
				return s.BindAction(cx, core.View{
					TestID: k + "-" + name, Label: name,
					OnPress:  func(core.PressEvent) { log.pressed = append(log.pressed, k+" "+name) },
					Style:    core.Style{Width: core.Pt(60)},
					Children: []core.Node{core.Text{Content: name}},
				}, k, side)
			}
			fill := core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Direction: core.Row}
			start, end := fill, fill
			start.Left = core.Pt(0)
			end.Right = core.Pt(0)
			return s.BindRow(cx, core.View{
				TestID: k, Label: k,
				Style: core.Style{Width: core.Pt(300), Height: core.Pt(44), Overflow: core.Hidden},
				Children: []core.Node{
					s.BindActions(cx, core.View{TestID: k + "-start", Style: start, Children: []core.Node{action("Pin", behavior.SwipeStart)}}, k, behavior.SwipeStart),
					s.BindActions(cx, core.View{TestID: k + "-end", Style: end, Children: []core.Node{action("Archive", behavior.SwipeEnd), action("Delete", behavior.SwipeEnd)}}, k, behavior.SwipeEnd),
					s.BindContent(core.View{TestID: k + "-content", Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0)},
						Children: []core.Node{core.Text{Content: k}}}, k),
				},
			}, k)
		}
		return core.View{Children: []core.Node{core.Func(func(cx *core.Scope) core.Node { return row(cx, "a") }), core.Func(func(cx *core.Scope) core.Node { return row(cx, "b") })}}
	}, opts...)
	return app, s, log
}

func TestSwipeActionsOpenCloseAndOneAtATime(t *testing.T) {
	app, s, log := inbox(t)
	if app.Exists("id:a-end") {
		t.Fatal("closed actions are shown")
	}

	// A slow swipe past half of the end actions' width opens them.
	f := app.Touch("id:a", core.Point{X: 250, Y: 20})
	for x := core.Points(240); x >= 170; x -= 10 {
		f.Move(core.Point{X: x, Y: 20})
	}
	if !s.Swiping("a") || s.Offset("a") != -80 {
		t.Fatalf("swiping: %v %v", s.Swiping("a"), s.Offset("a"))
	}
	f.Hold(100 * time.Millisecond)
	f.Lift()
	if !s.IsOpen("a") || s.Offset("a") != -120 {
		t.Fatalf("open: %v %v", s.IsOpen("a"), s.Offset("a"))
	}
	if !app.Exists("id:a-end") {
		t.Fatal("open actions are hidden")
	}

	// Swiping another row closes the first.
	f = app.Touch("id:b", core.Point{X: 50, Y: 20})
	for x := core.Points(60); x <= 100; x += 10 {
		f.Move(core.Point{X: x, Y: 20})
	}
	f.Hold(100 * time.Millisecond)
	f.Lift()
	if s.IsOpen("a") || !s.IsOpen("b") {
		t.Fatalf("one at a time: a=%v b=%v", s.IsOpen("a"), s.IsOpen("b"))
	}
	if k, side, ok := s.Open(); !ok || k != "b" || side != behavior.SwipeStart {
		t.Fatalf("open %v %v %v", k, side, ok)
	}

	// A short swipe back closes it.
	app.Drag("id:b", core.Point{X: -20})
	if s.IsOpen("b") {
		t.Fatal("swiped back stays open")
	}
	want := []string{"a end:swipe", "closed:swipe", "b start:swipe", "closed:swipe"}
	if !slices.Equal(log.changes, want) {
		t.Fatalf("changes %v, want %v", log.changes, want)
	}
}

func TestSwipeActionsFullSwipe(t *testing.T) {
	app, s, log := inbox(t)
	f := app.Touch("id:a", core.Point{X: 280, Y: 20})
	for x := core.Points(270); x >= 80; x -= 10 {
		f.Move(core.Point{X: x, Y: 20})
	}
	if !s.Full("a") {
		t.Fatalf("past 60%%: offset %v", s.Offset("a"))
	}
	f.Lift()
	if !slices.Equal(log.full, []string{"a end"}) || s.IsOpen("a") {
		t.Fatalf("full swipe: %v open=%v", log.full, s.IsOpen("a"))
	}
	// A refused full swipe opens the row.
	app.Drag("id:a", core.Point{X: 250})
	if !slices.Equal(log.full, []string{"a end", "a start"}) || !s.IsOpen("a") {
		t.Fatalf("refused: %v open=%v", log.full, s.IsOpen("a"))
	}
}

func TestSwipeActionsKeyboardAndRTL(t *testing.T) {
	app, s, log := inbox(t)
	app.Focus("id:a")
	app.Key("left")
	contract.CheckFocus(t, app, "id:a-Archive")
	if _, side, _ := s.Open(); side != behavior.SwipeEnd {
		t.Fatalf("left opened %v", side)
	}
	app.Key("escape")
	contract.CheckFocus(t, app, "id:a")
	if s.IsOpen("a") {
		t.Fatal("escape left the row open")
	}

	// Pressing an action closes the row.
	app.Key("right")
	contract.CheckFocus(t, app, "id:a-Pin")
	app.Key("enter")
	if !slices.Equal(log.pressed, []string{"a Pin"}) || s.IsOpen("a") {
		t.Fatalf("pressed %v open=%v", log.pressed, s.IsOpen("a"))
	}

	// The focus leaving closes the row.
	app.Focus("id:a")
	app.Key("left")
	app.Focus("id:b")
	if s.IsOpen("a") {
		t.Fatal("focus out left the row open")
	}
	want := []string{"a end:keyboard", "closed:escapeKey", "a start:keyboard", "closed:itemPress", "a end:keyboard", "closed:focusOut"}
	if !slices.Equal(log.changes, want) {
		t.Fatalf("changes %v, want %v", log.changes, want)
	}

	// Screen readers show a side through an action.
	app.AccessibilityAction("id:b", "showEndActions")
	if k, side, ok := s.Open(); !ok || k != "b" || side != behavior.SwipeEnd {
		t.Fatalf("accessibility action: %v %v %v", k, side, ok)
	}
}

func TestSwipeActionsMirrorInRTL(t *testing.T) {
	app, s, _ := inbox(t, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true}))
	// Right moves the content right, uncovering the end actions.
	app.Focus("id:a")
	app.Key("right")
	if _, side, ok := s.Open(); !ok || side != behavior.SwipeEnd || s.Offset("a") <= 0 {
		t.Fatalf("rtl right: %v %v offset %v", side, ok, s.Offset("a"))
	}
}
