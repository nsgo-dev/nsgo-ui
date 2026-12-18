package skilldocs

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Canvas holds items placed at points; a rectangle drawn from its empty
// space selects what it touches, once, as it is let go.
func Canvas(cx *core.Scope, at map[string]core.Point, selected *core.Signal[[]string]) core.Node {
	lasso := behavior.NewLasso(cx, behavior.LassoOptions[string]{
		Selected: selected.Get, // Shift adds to it
		OnChange: func(c behavior.LassoChange[string]) {
			selected.Set(c.Keys) // c.Reason is ReasonLasso; the count is announced
		},
	})
	var items []core.Node
	for key, p := range at {
		items = append(items, lasso.Bind(cx, core.View{
			TestID: key, Label: key, OnPress: func(core.PressEvent) {},
			Selected: func() bool { return slices.Contains(selected.Get(), key) },
			StyleFunc: func() core.Style {
				s := core.Style{Position: core.Absolute, Left: core.Pt(p.X), Top: core.Pt(p.Y), Width: core.Pt(40), Height: core.Pt(40)}
				if lasso.Hit(key) { // in the rectangle now: preview it
					s.Opacity = core.Alpha(0.6)
				}
				return s
			},
		}, key))
	}
	items = append(items, lasso.Keys(), // Escape lets it go without a change
		behavior.LassoRect[string]{Lasso: lasso, Style: core.Style{BorderWidth: 1}})
	return lasso.Surface(core.View{TestID: "board", Style: core.Style{Width: core.Pt(240), Height: core.Pt(160)}, Children: items})
}

// Cells selects ranges of cells: Shift with the arrows or a press, a drag
// across cells, Shift+Space, Control+Space, Mod+A and Escape. Mod+C copies
// the range as tab-separated text.
func Cells(cx *core.Scope, cells [][]string) core.Node {
	r := behavior.NewCellRange(cx, behavior.CellRangeOptions{
		OnChange: func(c behavior.CellRangeChange) {}, // c.Area is nil when only the active cell is
	})
	read := func(p behavior.GridPosition) string { return cells[p.Row][p.Col] }
	var rows []core.Node
	for i, line := range cells {
		var row []core.Node
		for j, text := range line {
			p := behavior.GridPosition{Row: i, Col: j}
			row = append(row, r.Bind(cx, core.View{
				Role: core.RoleCell, Label: text, TestID: text, OnPress: func(core.PressEvent) {},
				StyleFunc: func() core.Style {
					s := core.Style{Width: core.Pt(60), Height: core.Pt(24), BorderWidth: 1}
					if r.Edges(p).Has(behavior.CellEdgeTop) { // or the "range-top" data state
						s.BorderColors.Top = core.RGB(0x0078ff)
					}
					return s
				},
				Children: []core.Node{core.Text{Content: text}},
			}, behavior.GridCell{Row: i, Col: j})) // Selected follows the range
		}
		rows = append(rows, core.View{Role: core.RoleRow, Style: core.Style{Direction: core.Row}, Children: row})
	}
	rows = append(rows, r.Keys(), core.Show{
		When: func() bool { return r.Grid().Focused() != nil },
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("mod+c", core.KeyOptions{When: core.KeyNotEditing}, func() { cx.SetClipboard(r.Text(read)) })
			return nil
		},
	})
	return core.View{Role: core.RoleGrid, Label: "Sheet", MultiSelectable: true, Children: rows}
}

func TestCanvasAndCells(t *testing.T) {
	var selected *core.Signal[[]string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		selected = core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
		return core.View{Children: []core.Node{
			Canvas(cx, map[string]core.Point{"x": {X: 10, Y: 10}, "y": {X: 120, Y: 10}}, selected),
			Cells(cx, [][]string{{"a1", "b1"}, {"a2", "b2"}}),
		}}
	}, contract.Desktop)
	app.DragAt("id:board", core.Point{X: 2, Y: 2}, core.Point{X: 80, Y: 80})
	if got := selected.GetUntracked(); !slices.Equal(got, []string{"x"}) {
		t.Fatalf("lasso selected %v", got)
	}
	contract.Announced(t, app, "1 item selected.")

	app.Focus("id:a1")
	app.Key("shift+right")
	app.Key("shift+down")
	contract.Announced(t, app, "Row 1, columns 1 to 2 selected.", "Rows 1 to 2, columns 1 to 2 selected.")
	if got := behavior.TextToCells("a1\tb1\na2\tb2"); len(got) != 2 || got[1][1] != "b2" {
		t.Fatalf("TextToCells %q", got)
	}
}
