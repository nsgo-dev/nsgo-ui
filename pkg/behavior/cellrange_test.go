package behavior_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func cellID(p behavior.GridPosition) string { return fmt.Sprintf("%c%d", 'A'+p.Col, p.Row+1) }

// cellSheet is a 4 by 3 grid of 40 by 20 cells named A1 to C4.
var cellParts = map[string]func() core.PartStates{}

func cellSheet(opts behavior.CellRangeOptions, changes *[]behavior.CellRangeChange, out **behavior.CellRange) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		user := opts.OnChange
		opts.OnChange = func(c behavior.CellRangeChange) {
			*changes = append(*changes, c)
			if user != nil {
				user(c)
			}
		}
		r := behavior.NewCellRange(cx, opts)
		*out = r
		var rows []core.Node
		for row := range 4 {
			var cells []core.Node
			for col := range 3 {
				p := behavior.GridPosition{Row: row, Col: col}
				v := r.Bind(cx, core.View{
					Role: core.RoleCell, TestID: cellID(p), Label: cellID(p), OnPress: func(core.PressEvent) {},
					Style: core.Style{Width: core.Pt(40), Height: core.Pt(20)},
				}, behavior.GridCell{Row: row, Col: col})
				cellParts[cellID(p)] = v.PartStates
				cells = append(cells, v)
			}
			rows = append(rows, core.View{Role: core.RoleRow, Style: core.Style{Direction: core.Row}, Children: cells})
		}
		rows = append(rows, r.Keys())
		return core.View{Role: core.RoleGrid, Label: "Sheet", Children: rows}
	}
}

func bounds(t *testing.T, r *behavior.CellRange) string {
	t.Helper()
	b, ok := r.Bounds()
	if !ok {
		return ""
	}
	lo, hi := cellID(behavior.GridPosition{Row: b.Top, Col: b.Start}), cellID(behavior.GridPosition{Row: b.Bottom, Col: b.End})
	if lo == hi {
		return lo
	}
	return lo + ":" + hi
}

func TestCellRangeKeyboard(t *testing.T) {
	var (
		changes []behavior.CellRangeChange
		r       *behavior.CellRange
	)
	app := nsgotest.Start(t, cellSheet(behavior.CellRangeOptions{}, &changes, &r), contract.Desktop)
	app.Focus("id:A1")
	app.Key("right")
	if got := bounds(t, r); got != "B1" || r.Area() != nil {
		t.Fatalf("the active cell alone is selected: %q %v", got, r.Area())
	}
	app.Key("shift+down")
	app.Key("shift+right")
	contract.CheckFocus(t, app, "id:C2")
	if got := bounds(t, r); got != "B1:C2" {
		t.Fatalf("Shift+arrows = %q, want B1:C2", got)
	}
	if a := r.Area(); a == nil || a.Anchor != (behavior.GridPosition{Col: 1}) || a.End != (behavior.GridPosition{Row: 1, Col: 2}) {
		t.Fatalf("area = %+v", a)
	}
	if len(changes) != 2 || changes[1].Reason != behavior.ReasonListNavigation {
		t.Fatalf("changes = %+v", changes)
	}
	contract.Announced(t, app, "Rows 1 to 2, column 2 selected.", "Rows 1 to 2, columns 2 to 3 selected.")

	// Selected and edge states.
	if !app.Find("id:B1").Props.Selected || app.Find("id:A1").Props.Selected {
		t.Fatal("cells report Selected")
	}
	if e := r.Edges(behavior.GridPosition{Row: 0, Col: 1}); e.String() != "top start" {
		t.Fatalf("B1 edges = %q", e)
	}
	if e := r.Edges(behavior.GridPosition{Row: 1, Col: 2}); !e.Has(behavior.CellEdgeBottom | behavior.CellEdgeEnd) {
		t.Fatalf("C2 edges = %q", e)
	}
	if got := cellParts["B1"]().Data; !slices.Equal(got, []string{"range-top", "range-start"}) {
		t.Fatalf("B1 data states = %v", got)
	}
	if r.Edges(behavior.GridPosition{Row: 3}) != 0 {
		t.Fatal("a cell outside has no edges")
	}

	// Shift+Space widens to rows, Control+Space to columns.
	app.Key("shift+space")
	if got := bounds(t, r); got != "A1:C2" || changes[len(changes)-1].Reason != behavior.ReasonKeyboard {
		t.Fatalf("Shift+Space = %q", got)
	}
	contract.Announced(t, app, "Rows 1 to 2, columns 1 to 3 selected.")
	app.Key("escape")
	if r.Area() != nil || bounds(t, r) != "C2" || changes[len(changes)-1].Reason != behavior.ReasonEscapeKey {
		t.Fatalf("Escape should drop the range, got %q", bounds(t, r))
	}
	app.Key("ctrl+space")
	if got := bounds(t, r); got != "C1:C4" {
		t.Fatalf("Control+Space = %q", got)
	}
	app.Key("mod+a")
	if got := bounds(t, r); got != "A1:C4" {
		t.Fatalf("Mod+A = %q", got)
	}
	contract.CheckFocus(t, app, "id:C2")

	// A move without Shift drops the range.
	app.Key("left")
	if r.Area() != nil || bounds(t, r) != "B2" {
		t.Fatalf("a plain move should drop the range, got %q", bounds(t, r))
	}
	// Shift with Home and Page keys extends too.
	app.Key("shift+home")
	if got := bounds(t, r); got != "A2:B2" {
		t.Fatalf("Shift+Home = %q", got)
	}
	// Back onto the anchor is the cell alone.
	app.Key("shift+right")
	if r.Area() != nil {
		t.Fatalf("back on the anchor = %+v", r.Area())
	}
	if behavior.CellRangeMessage(behavior.CellBounds{Top: 2, Bottom: 2, Start: 0, End: 0}) != "Row 3, column 1 selected." {
		t.Fatal("CellRangeMessage for one cell")
	}
}

func TestCellRangePointerAndTouch(t *testing.T) {
	var (
		changes []behavior.CellRangeChange
		r       *behavior.CellRange
	)
	app := nsgotest.Start(t, cellSheet(behavior.CellRangeOptions{}, &changes, &r), contract.Desktop)
	app.Press("id:A2")
	app.PressWith("id:C3", core.Modifiers{Shift: true})
	contract.CheckFocus(t, app, "id:C3")
	if got := bounds(t, r); got != "A2:C3" || changes[len(changes)-1].Reason != behavior.ReasonItemPress {
		t.Fatalf("Shift+press = %q %+v", got, changes)
	}
	app.Press("id:B1")
	if r.Area() != nil {
		t.Fatal("a press drops the range")
	}

	// Dragging across cells selects from where it started, the focus
	// following, and Escape keeps what it reached.
	f := app.Touch("id:A1", core.Point{X: 10, Y: 10})
	f.Move(core.Point{X: 50, Y: 10})
	f.Move(core.Point{X: 90, Y: 50})
	f.Move(core.Point{X: 90, Y: 50})
	if got := bounds(t, r); got != "A1:C3" {
		t.Fatalf("drag = %q", got)
	}
	contract.CheckFocus(t, app, "id:C3")
	if changes[len(changes)-1].Reason != behavior.ReasonDrag {
		t.Fatalf("drag reason = %v", changes[len(changes)-1].Reason)
	}
	f.Lift()
	if got := bounds(t, r); got != "A1:C3" {
		t.Fatalf("after lift = %q", got)
	}
	// Then Shift+arrows go on from the drag's anchor.
	app.Key("shift+up")
	if got := bounds(t, r); got != "A1:C2" {
		t.Fatalf("Shift+Up after a drag = %q", got)
	}
	// A tap selects the cell alone.
	app.Touch("id:B4", core.Point{X: 2, Y: 2}).Lift()
	if r.Area() != nil || bounds(t, r) != "B4" {
		t.Fatalf("tap = %q", bounds(t, r))
	}
}

func TestCellRangeNoDrag(t *testing.T) {
	var (
		changes []behavior.CellRangeChange
		r       *behavior.CellRange
	)
	app := nsgotest.Start(t, cellSheet(behavior.CellRangeOptions{NoDrag: true}, &changes, &r), contract.Desktop)
	contract.Drag(app, "id:A1", contract.To("id:C3"))
	if r.Area() != nil || len(changes) != 0 {
		t.Fatalf("NoDrag selected %q", bounds(t, r))
	}
}

func TestCellRangeControlledAndImperative(t *testing.T) {
	var (
		changes []behavior.CellRangeChange
		r       *behavior.CellRange
		value   *core.Signal[*behavior.CellArea]
		accept  = true
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignal[*behavior.CellArea](cx, &behavior.CellArea{End: behavior.GridPosition{Row: 1, Col: 1}})
		return cellSheet(behavior.CellRangeOptions{
			Value: value.Get,
			OnChange: func(c behavior.CellRangeChange) {
				if accept {
					value.Set(c.Area)
				}
			},
		}, &changes, &r)(cx)
	}, contract.Desktop)
	if got := bounds(t, r); got != "A1:B2" || !app.Find("id:B2").Props.Selected {
		t.Fatalf("controlled start = %q", got)
	}
	accept = false
	app.Focus("id:A1")
	app.Key("mod+a")
	if got := bounds(t, r); got != "A1:B2" || len(changes) != 1 {
		t.Fatalf("a refused change shows the value: %q %+v", got, changes)
	}
	accept = true
	value.Set(&behavior.CellArea{Anchor: behavior.GridPosition{Row: 3, Col: 2}, End: behavior.GridPosition{Row: 2, Col: 1}})
	if got := bounds(t, r); got != "B3:C4" {
		t.Fatalf("value set by the app = %q", got)
	}
	r.SelectRows(1, 2)
	if got := bounds(t, r); got != "A2:C3" || changes[len(changes)-1].Reason != behavior.ReasonImperative {
		t.Fatalf("SelectRows = %q", got)
	}
	r.SelectColumns(2, 2)
	if got := bounds(t, r); got != "C1:C4" {
		t.Fatalf("SelectColumns = %q", got)
	}
	r.SelectAll()
	if got := bounds(t, r); got != "A1:C4" {
		t.Fatalf("SelectAll = %q", got)
	}
	r.Select(&behavior.CellArea{Anchor: behavior.GridPosition{Row: 1}, End: behavior.GridPosition{Row: 2, Col: 1}})
	text := r.Text(func(p behavior.GridPosition) string { return cellID(p) })
	if text != "A2\tB2\nA3\tB3" {
		t.Fatalf("Text = %q", text)
	}
	r.Clear()
	if r.Area() != nil || bounds(t, r) != "A1" {
		t.Fatalf("Clear leaves the active cell: %q", bounds(t, r))
	}
}

func TestCellRangeUncontrolledDefaultAndRTL(t *testing.T) {
	var (
		changes []behavior.CellRangeChange
		r       *behavior.CellRange
	)
	app := nsgotest.Start(t, cellSheet(behavior.CellRangeOptions{
		Default: &behavior.CellArea{End: behavior.GridPosition{Col: 1}},
		Message: func(behavior.CellBounds) string { return "" },
	}, &changes, &r), contract.Desktop)
	if got := bounds(t, r); got != "A1:B1" {
		t.Fatalf("default = %q", got)
	}
	contract.CheckRTL(t, app, contract.PatternOptions{Items: []string{"id:A1", "id:B1", "id:C1"}})
	contract.Announced(t, app)

	// Shift+Left extends toward the end side right to left.
	env := contract.PlatformApple.Env()
	env.RTL = true
	app.SetEnvironment(env)
	app.Focus("id:A1")
	app.Key("escape")
	if r.Area() != nil {
		t.Fatal("Escape drops the default range")
	}
	app.Key("shift+left")
	if got := bounds(t, r); got != "A1:B1" {
		t.Fatalf("Shift+Left in RTL = %q", got)
	}
}

func TestCellsText(t *testing.T) {
	rows := [][]string{{"a", "b\tc"}, {"say \"hi\"", "two\nlines"}, {"", "x"}}
	text := behavior.CellsToText(rows)
	if text != "a\t\"b\tc\"\n\"say \"\"hi\"\"\"\t\"two\nlines\"\n\tx" {
		t.Fatalf("CellsToText = %q", text)
	}
	if got := behavior.TextToCells(text); !slices.EqualFunc(got, rows, slices.Equal[[]string]) {
		t.Fatalf("round trip = %q", got)
	}
	for _, c := range []struct {
		in   string
		want [][]string
	}{
		{"", nil},
		{"a\tb\r\nc\td\r\n", [][]string{{"a", "b"}, {"c", "d"}}},
		{"a\n\nb", [][]string{{"a"}, {""}, {"b"}}},
		{"a\t", [][]string{{"a", ""}}},
		{"5\" tall\tx", [][]string{{"5\" tall", "x"}}},
		{"\"open", [][]string{{"\"open"}}},
		{"\"a\"b\tc", [][]string{{"\"a\"b", "c"}}},
		{"\n", [][]string{{""}}},
	} {
		if got := behavior.TextToCells(c.in); !slices.EqualFunc(got, c.want, slices.Equal[[]string]) {
			t.Errorf("TextToCells(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
