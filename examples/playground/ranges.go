package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// rangesSection shows selecting areas: shapes on a canvas a rectangle
// selects, and a table whose cells are selected in ranges, copied and
// pasted.
func rangesSection(t theme) core.Node {
	return agent.Section{
		Label: "Lasso and Ranges",
		Style: t.card(),
		Children: []core.Node{
			title("Lasso and Ranges"),
			labelled(t, "Canvas — behavior.Lasso, Selection AddRange, ToggleAll, Selectable", core.Func(canvas)),
			labelled(t, "Budget — behavior.CellRange, CellsToText, TextToCells", core.Func(budget)),
		},
	}
}

type shape struct {
	key, label string
	x, y       core.Points
	locked     bool
}

var shapes = []shape{
	{"sun", "Sun", 16, 16, false},
	{"cloud", "Cloud", 128, 24, false},
	{"note", "Note (locked)", 256, 16, true},
	{"tree", "Tree", 24, 112, false},
	{"house", "House", 136, 120, false},
	{"lake", "Lake", 256, 112, false},
}

func shapeKeys() []string {
	out := make([]string, len(shapes))
	for i, s := range shapes {
		out[i] = s.key
	}
	return out
}

func shapeLabel(k string) string {
	for _, s := range shapes {
		if s.key == k {
			return s.label
		}
	}
	return k
}

// canvas is a board of shapes. A rectangle drawn from its empty space
// selects the shapes it touches as it is let go, Shift adding them; a
// press selects a shape, Mod toggles it, Shift selects from the last
// shape pressed, Mod+Shift adds that range. Mod+A selects every shape or
// none, Escape clears. The locked note is never selected.
func canvas(cx *core.Scope) core.Node {
	t := newTheme(cx)
	order := shapeKeys()
	locked := func(k string) bool { return k == "note" }
	sel := behavior.NewSelectionWith(cx, behavior.SelectionOptions[string]{
		Multiple:   true,
		Selectable: func(k string) bool { return !locked(k) },
	})
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "canvas", Label: "Canvas", Ref: ref, Role: core.RoleListbox})
	labels := func(keys []string) []string {
		out := make([]string, len(keys))
		for i, k := range keys {
			out[i] = shapeLabel(k)
		}
		return out
	}
	// change applies fn to the selection and reports what it changed.
	change := func(reason behavior.Reason, fn func()) {
		before := core.Untracked(cx, sel.Keys)
		fn()
		after := core.Untracked(cx, sel.Keys)
		if !slices.Equal(before, after) {
			comp.Emit("selected", labels(before), labels(after), primitive.NewDetails(cx, reason))
		}
	}
	lasso := behavior.NewLasso(cx, behavior.LassoOptions[string]{
		Selected:   sel.Keys,
		Selectable: func(k string) bool { return !locked(k) },
		OnChange: func(c behavior.LassoChange[string]) {
			change(c.Reason, func() {
				if len(c.Keys) == 0 {
					sel.Clear()
				} else {
					sel.Set(c.Keys...)
				}
			})
		},
	})
	comp.SetState(func() map[string]any { return map[string]any{"selected": labels(sel.Keys())} })
	find := func(name string) (string, error) {
		for _, s := range shapes {
			if strings.EqualFold(name, s.key) || strings.EqualFold(name, s.label) {
				if s.locked {
					return "", fmt.Errorf("%s is locked", s.label)
				}
				return s.key, nil
			}
		}
		return "", fmt.Errorf("no shape %q", name)
	}
	comp.Action("select", func(args []any) (any, error) {
		names, err := primitive.ArgStrings(args, "select")
		if err != nil {
			return nil, err
		}
		var keys []string
		for _, n := range names {
			k, err := find(n)
			if err != nil {
				return nil, err
			}
			keys = append(keys, k)
		}
		change(behavior.ReasonImperative, func() { sel.Set(keys...) })
		return labels(core.Untracked(cx, sel.Keys)), nil
	})
	comp.Action("selectAll", func([]any) (any, error) {
		change(behavior.ReasonImperative, func() {
			if !core.Untracked(cx, func() bool { return sel.AllSelected(order) }) {
				sel.ToggleAll(order)
			}
		})
		return labels(core.Untracked(cx, sel.Keys)), nil
	})
	comp.Action("clear", func([]any) (any, error) {
		change(behavior.ReasonImperative, sel.Clear)
		return []string{}, nil
	})

	focused := core.NewSignal(cx, 0)
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Move: behavior.SpatialMove(behavior.SpatialOptions{})})
	var items []core.Node
	for _, s := range shapes {
		key := s.key
		v := rf.Bind(cx, core.View{
			Role:     core.RoleOption,
			Label:    s.label,
			TestID:   "shape-" + key,
			Selected: func() bool { return sel.Has(key) },
			OnFocus:  func() { focused.Update(func(n int) int { return n + 1 }) },
			OnBlur:   func() { focused.Update(func(n int) int { return n - 1 }) },
			OnPress: func(ev core.PressEvent) {
				if s.locked {
					return
				}
				mod := ev.Modifiers.Control || ev.Modifiers.Platform
				change(behavior.ReasonItemPress, func() {
					switch {
					case ev.Modifiers.Shift && mod:
						sel.AddRange(order, key)
					case ev.Modifiers.Shift:
						sel.SelectRange(order, key)
					case mod:
						sel.Toggle(key)
					default:
						sel.Set(key)
					}
				})
			},
			StyleFunc: func() core.Style {
				st := t.control().Merge(core.Style{
					Position: core.Absolute, Left: core.Pt(s.x), Top: core.Pt(s.y),
					Width: core.Pt(96), Height: core.Pt(64), JustifyContent: core.JustifyCenter,
				})
				if lasso.Hit(key) && !sel.Has(key) {
					st.Background = t.Accent().Faded(0.2)
					st.BorderColor = t.Accent()
				}
				if s.locked {
					st.BorderStyle = core.BorderDashed
				}
				return st
			},
			Children: []core.Node{core.Text{Content: s.label, Style: ui.TypeCaption}},
		}, behavior.RovingItem{})
		items = append(items, primitive.TrackInput(cx, lasso.Bind(cx, v, key)))
	}
	items = append(items,
		rf.Keys(),
		lasso.Keys(),
		behavior.LassoRect[string]{Lasso: lasso, TestID: "canvas-lasso", Style: core.Style{
			Background: t.Accent().Faded(0.12), BorderWidth: 1, BorderColor: t.Accent(),
		}},
		core.Show{
			When: func() bool { return focused.Get() > 0 },
			Then: func(cx *core.Scope) core.Node {
				opts := core.KeyOptions{When: core.KeyNotEditing}
				cx.OnKeyWith("mod+a", opts, func() { change(behavior.ReasonKeyboard, func() { sel.ToggleAll(order) }) })
				cx.OnKeyWith("escape", opts, func() { change(behavior.ReasonEscapeKey, sel.Clear) })
				return nil
			},
		},
	)
	surface := lasso.Surface(core.View{
		Ref:             ref,
		TestID:          "canvas",
		Label:           "Canvas",
		Role:            core.RoleListbox,
		MultiSelectable: true,
		Focusable:       func() bool { return false },
		// A press on the empty canvas clears the selection.
		OnPress: func(core.PressEvent) { change(behavior.ReasonOutsidePress, sel.Clear) },
		Style: core.Style{
			Width: core.Pt(368), Height: core.Pt(192),
			Background: t.Background(), BorderWidth: 1, BorderColor: t.Border(), CornerRadius: 8,
		},
		Children: items,
	})
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		comp.Root(primitive.TrackInput(cx, surface)),
		core.Text{TestID: "canvas-selected", Style: t.caption(), ContentFunc: func() string {
			if n := sel.Len(); n > 0 {
				return strings.Join(labels(sel.Keys()), ", ")
			}
			return "Nothing selected"
		}},
	}}
}

const (
	budgetRows = 5
	budgetCols = 4
)

var budgetHeads = [budgetCols]string{"Team", "Q1", "Q2", "Q3"}

// cellName names a budget cell as a sheet does: A1 is the first.
func cellName(p behavior.GridPosition) string { return fmt.Sprintf("%c%d", 'A'+p.Col, p.Row+1) }

// parseCell reads a cell name such as "B3".
func parseCell(s string) (behavior.GridPosition, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	var p behavior.GridPosition
	var col rune
	if _, err := fmt.Sscanf(s, "%c%d", &col, &p.Row); err != nil || col < 'A' || col >= 'A'+budgetCols || p.Row < 1 || p.Row > budgetRows {
		return p, fmt.Errorf("no cell %q", s)
	}
	p.Col, p.Row = int(col-'A'), p.Row-1
	return p, nil
}

// rangeName writes the selected bounds as "A1" or "A1:C3".
func rangeName(b behavior.CellBounds) string {
	lo := cellName(behavior.GridPosition{Row: b.Top, Col: b.Start})
	hi := cellName(behavior.GridPosition{Row: b.Bottom, Col: b.End})
	if lo == hi {
		return lo
	}
	return lo + ":" + hi
}

// budget is a table whose cells are selected in ranges by Shift with the
// arrows or a press, a drag across them, Shift+Space for rows,
// Control+Space for columns and Mod+A for all. Mod+C copies the range as
// tab-separated text and Mod+V pastes text from its top-left cell.
func budget(cx *core.Scope) core.Node {
	t := newTheme(cx)
	data := core.NewSignalFunc(cx, [][]string{
		{"Brand", "12", "14", "15"},
		{"Platform", "30", "28", "33"},
		{"Support", "8", "9", "11"},
		{"Sales", "21", "25", "24"},
		{"Research", "5", "7", "6"},
	}, func(a, b [][]string) bool { return slices.EqualFunc(a, b, slices.Equal[[]string]) })
	read := func(p behavior.GridPosition) string { return data.GetUntracked()[p.Row][p.Col] }
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "grid", Label: "Budget", Ref: ref, Role: core.RoleGrid})
	name := func(a *behavior.CellArea) string {
		if a == nil {
			return ""
		}
		return rangeName(a.Bounds())
	}
	var r *behavior.CellRange
	r = behavior.NewCellRange(cx, behavior.CellRangeOptions{
		OnChange: func(c behavior.CellRangeChange) {
			comp.Emit("range", name(core.Untracked(cx, r.Area)), name(c.Area), primitive.NewDetails(cx, c.Reason))
		},
	})
	bounds := func() (b behavior.CellBounds, ok bool) {
		cx.Untrack(func() { b, ok = r.Bounds() })
		return b, ok
	}
	selected := func() string {
		if b, ok := r.Bounds(); ok {
			return rangeName(b)
		}
		return ""
	}
	// paste writes text's cells from the selection's top-left cell,
	// leaving out what falls outside the table.
	paste := func(text string, reason behavior.Reason) int {
		b, ok := bounds()
		if !ok {
			return 0
		}
		before := data.GetUntracked()
		next := make([][]string, len(before))
		for i, row := range before {
			next[i] = slices.Clone(row)
		}
		n := 0
		for i, row := range behavior.TextToCells(text) {
			for j, cell := range row {
				p := behavior.GridPosition{Row: b.Top + i, Col: b.Start + j}
				if p.Row < budgetRows && p.Col < budgetCols {
					next[p.Row][p.Col] = cell
					n++
				}
			}
		}
		if n > 0 {
			data.Set(next)
			comp.Emit("cells", behavior.CellsToText(before), behavior.CellsToText(next), primitive.NewDetails(cx, reason))
			behavior.Announce(cx, fmt.Sprintf("Pasted %d cells.", n), behavior.Polite)
		}
		return n
	}
	comp.SetState(func() map[string]any {
		data.Get()
		return map[string]any{"range": selected(), "text": r.Text(read)}
	})
	comp.Action("selectRange", func(args []any) (any, error) {
		s, err := primitive.ArgString(args, "selectRange")
		if err != nil {
			return nil, err
		}
		from, to, _ := strings.Cut(s, ":")
		if to == "" {
			to = from
		}
		a, err := parseCell(from)
		if err != nil {
			return nil, err
		}
		b, err := parseCell(to)
		if err != nil {
			return nil, err
		}
		r.Select(&behavior.CellArea{Anchor: a, End: b})
		return core.Untracked(cx, selected), nil
	})
	comp.Action("clear", func([]any) (any, error) {
		r.Clear()
		return core.Untracked(cx, selected), nil
	})
	comp.Action("paste", func(args []any) (any, error) {
		s, err := primitive.ArgString(args, "paste")
		if err != nil {
			return nil, err
		}
		if paste(s, behavior.ReasonPaste) == 0 {
			return nil, fmt.Errorf("nothing to paste")
		}
		return r.Text(read), nil
	})

	cellStyle := func(p behavior.GridPosition) core.Style {
		s := core.Style{
			Width: core.Pt(80), Height: core.Pt(28), Padding: core.Symmetric(0, 8),
			JustifyContent: core.JustifyCenter, BorderWidth: 1, BorderColor: t.Border(),
			Color: t.Text(), FocusVisible: &core.Style{Background: t.Accent().Faded(0.3)},
		}
		if r.Selected(p) {
			s.Background = t.Accent().Faded(0.12)
		}
		// The range's outline: its edge cells color their outer sides.
		e := r.Edges(p)
		if _, ok := r.Bounds(); ok && r.Area() != nil {
			var c core.EdgeColors
			if e.Has(behavior.CellEdgeTop) {
				c.Top = t.Accent()
			}
			if e.Has(behavior.CellEdgeBottom) {
				c.Bottom = t.Accent()
			}
			if e.Has(behavior.CellEdgeStart) {
				c.Left = t.Accent()
			}
			if e.Has(behavior.CellEdgeEnd) {
				c.Right = t.Accent()
			}
			s.BorderColors = c
		}
		return s
	}
	header := []core.Node{}
	for _, h := range budgetHeads {
		header = append(header, core.View{Role: core.RoleColumnHeader, Style: core.Style{Width: core.Pt(80), Padding: core.Symmetric(4, 8)},
			Children: []core.Node{core.Text{Content: h, Style: t.caption()}}})
	}
	rows := []core.Node{core.View{Role: core.RoleRow, Style: core.Style{Direction: core.Row}, Children: header}}
	for row := range budgetRows {
		var cells []core.Node
		for col := range budgetCols {
			p := behavior.GridPosition{Row: row, Col: col}
			cells = append(cells, primitive.TrackInput(cx, r.Bind(cx, core.View{
				Role:      core.RoleCell,
				Label:     cellName(p),
				TestID:    "budget-" + cellName(p),
				OnPress:   func(core.PressEvent) {},
				StyleFunc: func() core.Style { return cellStyle(p) },
				Children: []core.Node{core.Text{Style: ui.TypeBody, ContentFunc: func() string {
					return data.Get()[p.Row][p.Col]
				}}},
			}, behavior.GridCell{Row: row, Col: col})))
		}
		rows = append(rows, core.View{Role: core.RoleRow, Style: core.Style{Direction: core.Row}, Children: cells})
	}
	rows = append(rows, r.Keys(), core.Show{
		When: func() bool { return r.Grid().Focused() != nil },
		Then: func(cx *core.Scope) core.Node {
			opts := core.KeyOptions{When: core.KeyNotEditing}
			cx.OnKeyWith("mod+c", opts, func() {
				b, ok := bounds()
				if !ok {
					return
				}
				cx.SetClipboard(r.Text(read))
				behavior.Announce(cx, fmt.Sprintf("Copied %d cells.", b.Rows()*b.Cols()), behavior.Polite)
			})
			cx.OnKeyWith("mod+v", opts, func() {
				cx.ReadClipboard(func(text string) { paste(text, behavior.ReasonPaste) })
			})
			return nil
		},
	})
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		comp.Root(core.View{Ref: ref, Role: core.RoleGrid, Label: "Budget", MultiSelectable: true, Children: rows}),
		core.Text{TestID: "budget-range", Style: t.caption(), ContentFunc: selected},
	}}
}
