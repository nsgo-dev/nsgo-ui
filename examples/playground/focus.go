package main

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// focusSection shows the focus and key behaviors: moving by position,
// a virtualized sheet with ranges, focus kept through a rebuild and
// announcements.
func focusSection(t theme) core.Node {
	return agent.Section{
		Label: "Focus and Keys",
		Style: t.card(),
		Children: []core.Node{
			title("Focus and Keys"),
			labelled(t, "Board — behavior.SpatialMove, Remember", core.Func(board)),
			labelled(t, "Sheet — behavior.GridFocus PageSize, Reveal, Shift ranges", core.Func(sheet)),
			labelled(t, "Tasks — behavior.KeepFocus, Announce", core.Func(tasks)),
		},
	}
}

// board is a wrapped set of cards of different widths the arrow keys move
// through by position on screen; Tab comes back to the card focused last.
func board(cx *core.Scope) core.Node {
	t := newTheme(cx)
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{
		Remember: true,
		Move:     behavior.SpatialMove(behavior.SpatialOptions{}),
	})
	cards := []struct {
		id    string
		width core.Points
	}{{"inbox", 140}, {"today", 90}, {"later", 120}, {"notes", 90}, {"design", 160}, {"review", 110}, {"ship", 80}}
	var children []core.Node
	for _, c := range cards {
		children = append(children, rf.Bind(cx, core.View{
			Role:    core.RoleButton,
			Label:   "Card " + c.id,
			TestID:  "card-" + c.id,
			OnPress: func(core.PressEvent) {},
			Style: t.control().Merge(core.Style{
				Width: core.Pt(c.width), Height: core.Pt(48), JustifyContent: core.JustifyCenter,
				FocusVisible: t.focusRing(),
			}),
			Children: []core.Node{core.Text{Content: c.id, Style: ui.TypeBody}},
		}, behavior.RovingItem{}))
	}
	children = append(children, rf.Keys())
	return core.View{Label: "Board", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, MaxWidth: core.Pt(420)}, Children: children}
}

const (
	sheetRows    = 200
	sheetCols    = 4
	sheetVisible = 6
)

// sheet renders sheetVisible of its sheetRows rows. The keys move through
// every row, Page Up and Page Down by a screen, and the rows scroll as the
// focus leaves them; Shift with a key or a press extends a range.
func sheet(cx *core.Scope) core.Node {
	t := newTheme(cx)
	first := core.NewSignal(cx, 0)
	anchor := core.NewSignal(cx, behavior.GridPosition{})
	active := core.NewSignal(cx, behavior.GridPosition{})
	grid := behavior.NewGridFocus(cx, behavior.GridOptions{
		Rows:     func() int { return sheetRows },
		Cols:     func() int { return sheetCols },
		PageSize: func() int { return sheetVisible },
		Reveal: func(p behavior.GridPosition) {
			switch f := first.GetUntracked(); {
			case p.Row < f:
				first.Set(p.Row)
			case p.Row >= f+sheetVisible:
				first.Set(p.Row - sheetVisible + 1)
			}
		},
		OnMove: func(cell behavior.GridPosition, d behavior.GridMove) {
			if !d.Shift {
				anchor.Set(cell)
			}
			active.Set(cell)
			if a := anchor.GetUntracked(); a != cell {
				behavior.Announce(cx, fmt.Sprintf("%d cells selected", (abs(a.Row-cell.Row)+1)*(abs(a.Col-cell.Col)+1)), behavior.Polite)
			}
		},
	})
	inRange := func(p behavior.GridPosition) bool {
		a, b := anchor.Get(), active.Get()
		return between(p.Row, a.Row, b.Row) && between(p.Col, a.Col, b.Col)
	}
	rows := func() []int {
		var out []int
		for r := first.Get(); r < min(first.Get()+sheetVisible, sheetRows); r++ {
			out = append(out, r)
		}
		return out
	}
	name := func(p behavior.GridPosition) string { return fmt.Sprintf("%c%d", 'A'+p.Col, p.Row+1) }
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		core.View{Role: core.RoleGrid, Label: "Sheet", Style: core.Style{Gap: 4}, Children: []core.Node{
			core.Each(rows, func(r int) int { return r }, func(cx *core.Scope, r func() int, _ func() int) core.Node {
				row := r()
				var cells []core.Node
				for c := range sheetCols {
					p := behavior.GridPosition{Row: row, Col: c}
					cells = append(cells, grid.Bind(cx, core.View{
						Role:     core.RoleCell,
						Label:    name(p),
						TestID:   "sheet-" + name(p),
						Selected: func() bool { return inRange(p) },
						StyleFunc: func() core.Style {
							s := t.control().Merge(core.Style{Width: core.Pt(64), Height: core.Pt(26), JustifyContent: core.JustifyCenter, FocusVisible: t.focusRing()})
							if inRange(p) {
								s.Background = t.Accent().Faded(0.15)
							}
							return s
						},
						OnPress:  func(core.PressEvent) {},
						Children: []core.Node{core.Text{Content: name(p), Style: ui.TypeCaption}},
					}, behavior.GridCell{Row: row, Col: c}))
				}
				return core.View{Role: core.RoleRow, Style: core.Style{Direction: core.Row, Gap: 4}, Children: cells}
			}),
			grid.Keys(),
		}},
		core.Text{TestID: "sheet-range", Style: t.caption(), ContentFunc: func() string {
			a, b := anchor.Get(), active.Get()
			lo := behavior.GridPosition{Row: min(a.Row, b.Row), Col: min(a.Col, b.Col)}
			hi := behavior.GridPosition{Row: max(a.Row, b.Row), Col: max(a.Col, b.Col)}
			if lo == hi {
				return name(lo)
			}
			return name(lo) + ":" + name(hi)
		}},
	}}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func between(n, a, b int) bool { return n >= min(a, b) && n <= max(a, b) }

// tasks moves a task between To do and Done on press: each list renders
// its own button, so KeepFocus moves the focus to the new one, and the
// move is announced.
func tasks(cx *core.Scope) core.Node {
	t := newTheme(cx)
	todo := core.NewSignalFunc(cx, []string{"Write spec", "Review PR", "Update docs"}, slices.Equal[[]string])
	done := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	refs := map[string]*core.Ref{}
	headings := map[string]string{"todo": "To do", "done": "Done"}
	move := func(task string, from, to *core.Signal[[]string], where string) {
		behavior.KeepFocus(cx, func() *core.Ref { return refs[where+task] })
		from.Set(slices.DeleteFunc(slices.Clone(from.GetUntracked()), func(s string) bool { return s == task }))
		to.Set(append(slices.Clone(to.GetUntracked()), task))
		behavior.Announce(cx, fmt.Sprintf("%s moved to %s", task, headings[where]), behavior.Polite)
	}
	list := func(where string, items, other *core.Signal[[]string], back string) core.Node {
		heading := headings[where]
		return core.View{Label: heading, Style: core.Style{Gap: 6, FlexGrow: 1}, Children: []core.Node{
			core.Text{Content: heading, Style: t.caption()},
			core.Each(items.Get, func(s string) string { return s }, func(cx *core.Scope, s func() string, _ func() int) core.Node {
				task := s()
				ref := new(core.Ref)
				refs[where+task] = ref
				cx.Cleanup(func() {
					if refs[where+task] == ref {
						delete(refs, where+task)
					}
				})
				return nsgoui.Button{
					Ref: ref, TestID: "task-" + where + "-" + task, Label: task, Text: task,
					Variant: ui.ButtonOutline, Size: ui.SizeSmall,
					OnPress: func() { move(task, items, other, back) },
				}
			}),
		}}
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 16, AlignItems: core.AlignStart}, Children: []core.Node{
		list("todo", todo, done, "done"),
		list("done", done, todo, "todo"),
	}}
}
