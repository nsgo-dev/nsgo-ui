package skilldocs

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Sheet renders Visible of its Rows rows: the keys move through every
// row, Page Up and Page Down a screen at a time, and Shift extends a
// range from the cell a move without Shift left.
func Sheet(cx *core.Scope) core.Node {
	const rows, cols, visible = 500, 3, 8
	first := core.NewSignal(cx, 0)
	anchor := core.NewSignal(cx, behavior.GridPosition{})
	active := core.NewSignal(cx, behavior.GridPosition{})
	grid := behavior.NewGridFocus(cx, behavior.GridOptions{
		Rows:     func() int { return rows },
		Cols:     func() int { return cols },
		PageSize: func() int { return visible },
		// Scroll a row in before it takes the focus.
		Reveal: func(p behavior.GridPosition) {
			if f := first.GetUntracked(); p.Row < f {
				first.Set(p.Row)
			} else if p.Row >= f+visible {
				first.Set(p.Row - visible + 1)
			}
		},
		OnMove: func(cell behavior.GridPosition, d behavior.GridMove) {
			if !d.Shift {
				anchor.Set(cell)
			}
			active.Set(cell)
		},
	})
	shown := func() []int {
		var out []int
		for r := first.Get(); r < min(first.Get()+visible, rows); r++ {
			out = append(out, r)
		}
		return out
	}
	selected := func(p behavior.GridPosition) bool {
		a, b := anchor.Get(), active.Get()
		return p.Row >= min(a.Row, b.Row) && p.Row <= max(a.Row, b.Row) &&
			p.Col >= min(a.Col, b.Col) && p.Col <= max(a.Col, b.Col)
	}
	return core.View{Role: core.RoleGrid, Label: "Sheet", Children: []core.Node{
		core.Each(shown, func(r int) int { return r }, func(cx *core.Scope, r func() int, _ func() int) core.Node {
			var cells []core.Node
			for c := range cols {
				p := behavior.GridPosition{Row: r(), Col: c}
				id := fmt.Sprintf("cell-%d-%d", p.Row, p.Col)
				cells = append(cells, grid.Bind(cx, core.View{
					Role: core.RoleCell, TestID: id, Label: id,
					Selected: func() bool { return selected(p) },
					OnPress:  func(core.PressEvent) {},
					Children: []core.Node{core.Text{Content: id}},
				}, behavior.GridCell{Row: p.Row, Col: p.Col}))
			}
			return core.View{Role: core.RoleRow, Style: core.Style{Direction: core.Row}, Children: cells}
		}),
		grid.Keys(),
	}}
}

// Board moves between cards of any size by where they are on screen.
func Board(cx *core.Scope, names []string) core.Node {
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{
		Remember: true,
		Move:     behavior.SpatialMove(behavior.SpatialOptions{}),
	})
	var cards []core.Node
	for i, name := range names {
		cards = append(cards, rf.Bind(cx, core.View{
			Role: core.RoleButton, Label: name, TestID: name, OnPress: func(core.PressEvent) {},
			Style:    core.Style{Width: core.Pt(core.Points(60 + 30*(i%3))), Height: core.Pt(40)},
			Children: []core.Node{core.Text{Content: name}},
		}, behavior.RovingItem{}))
	}
	cards = append(cards, rf.Keys())
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, Width: core.Pt(300)}, Children: cards}
}

func TestSheetAndBoard(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{Sheet(cx), Board(cx, []string{"a", "b", "c", "d", "e"})}}
	}, contract.Desktop)
	app.Focus("id:cell-0-0")
	app.Key("pagedown")
	app.Key("shift+right")
	contract.CheckFocus(t, app, "id:cell-8-1")
	if !app.Find("id:cell-8-0").Props.Selected || app.Exists("id:cell-0-0") {
		t.Fatal("the range spans the two cells and row 0 scrolled away")
	}
	app.Key("mod+end")
	contract.CheckFocus(t, app, "id:cell-499-2")

	app.Focus("id:a")
	app.Key("down")
	contract.CheckFocus(t, app, "id:d")
}
