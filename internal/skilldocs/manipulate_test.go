package skilldocs

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Mail is a list whose rows swipe open: Archive behind each row's end,
// and a long swipe toward the start archives it at once.
func Mail(cx *core.Scope, rows []string, archive func(string)) core.Node {
	s := behavior.NewSwipeActions(cx, behavior.SwipeActionsOptions[string]{
		OnFullSwipe: func(k string, side behavior.SwipeSide) bool {
			archive(k) // the first action of side
			return true
		},
	})
	var list []core.Node
	for _, k := range rows {
		list = append(list, s.BindRow(cx, core.View{
			Label: k, TestID: k,
			Style: core.Style{Width: core.Pt(300), Height: core.Pt(44), Overflow: core.Hidden},
			Children: []core.Node{
				// The actions sit behind the content, hidden until shown.
				s.BindActions(cx, core.View{
					Style: core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), Direction: core.Row},
					Children: []core.Node{s.BindAction(cx, core.View{
						Label: "Archive", TestID: k + "-archive", Style: core.Style{Width: core.Pt(80)},
						OnPress: func(core.PressEvent) { archive(k) },
					}, k, behavior.SwipeEnd)},
				}, k, behavior.SwipeEnd),
				// The content moves by Offset as the row swipes.
				s.BindContent(core.View{
					Style:    core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0)},
					Children: []core.Node{core.Text{Content: k}},
				}, k),
			},
		}, k))
	}
	return core.View{Children: list}
}

func TestMailSwipeActions(t *testing.T) {
	var archived []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Mail(cx, []string{"a", "b"}, func(k string) { archived = append(archived, k) })
	}, contract.Desktop)
	// Left on a focused row opens its end actions and focuses Archive.
	app.Focus("id:a")
	app.Key("left")
	contract.CheckFocus(t, app, "id:a-archive")
	app.Key("enter")
	// A long swipe toward the start runs OnFullSwipe.
	f := app.Touch("id:b", core.Point{X: 290, Y: 20})
	for x := core.Points(280); x >= 60; x -= 20 {
		f.Move(core.Point{X: x, Y: 20})
	}
	f.Lift()
	if !slices.Equal(archived, []string{"a", "b"}) {
		t.Fatalf("archived %v", archived)
	}
}

// Confirm runs remove once its button is held for half a second; a
// finger moving away, Escape or the focus leaving cancels it.
func Confirm(cx *core.Scope, remove func()) core.Node {
	h := behavior.NewHold(cx, behavior.HoldOptions{
		OnHold: func(behavior.HoldEvent) bool { remove(); return false },
	})
	return h.Bind(core.View{
		Label: "Hold to delete", TestID: "delete",
		OnPress:  func(core.PressEvent) {}, // a short press: say to hold it
		Children: []core.Node{core.Text{Content: "Delete"}},
	})
}

func TestConfirmHold(t *testing.T) {
	removed := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Confirm(cx, func() { removed++ })
	}, contract.Desktop)
	// Space held on the focused button, as a finger held on it.
	app.Focus("id:delete")
	app.KeyDown("space")
	app.Advance(500 * time.Millisecond)
	app.KeyUp("space")
	f := app.Touch("id:delete", core.Point{X: 5, Y: 5})
	f.Hold(500 * time.Millisecond)
	f.Lift()
	if removed != 2 {
		t.Fatalf("removed %d times", removed)
	}
}
