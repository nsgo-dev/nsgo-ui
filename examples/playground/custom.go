package main

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// tagChips removes a tag on press and moves the focus to the next chip, or
// to Add tag after the last one, with behavior.FocusRecovery.
func tagChips(cx *core.Scope, tags *core.Signal[[]string]) core.Node {
	t := newTheme(cx)
	next := 1
	addRef := new(core.Ref)
	rec := behavior.NewFocusRecovery(cx, behavior.RecoveryOptions{
		Fallback: func() *core.Ref { return addRef },
	})
	removeTag := func(target string) {
		tags.Set(slices.DeleteFunc(slices.Clone(tags.GetUntracked()), func(s string) bool { return s == target }))
	}
	return core.View{
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignCenter},
		Children: []core.Node{
			core.Each(tags.Get, func(s string) string { return s }, func(cx *core.Scope, item func() string, _ func() int) core.Node {
				tag := item()
				return rec.Bind(cx, core.View{
					Role:     core.RoleButton,
					Label:    "Remove tag " + tag,
					TestID:   "chip-" + tag,
					OnPress:  func(core.PressEvent) { removeTag(tag) },
					Style:    t.control().Merge(core.Style{Padding: core.Symmetric(4, 10), CornerRadius: 999}),
					Children: []core.Node{core.Text{Content: tag + " ×", Style: ui.TypeCaption}},
				})
			}),
			nsgoui.Button{
				Ref:     addRef,
				TestID:  "add-tag",
				Text:    "Add tag",
				Label:   "Add tag",
				Variant: ui.ButtonOutline,
				Size:    ui.SizeSmall,
				OnPress: func() {
					tags.Set(append(slices.Clone(tags.GetUntracked()), fmt.Sprintf("tag-%d", next)))
					next++
				},
			},
		},
	}
}

// quickMatrix is a 2×3 grid moved through with arrow keys by
// behavior.GridFocus; the disabled cell is skipped.
func quickMatrix(cx *core.Scope) core.Node {
	t := newTheme(cx)
	grid := behavior.NewGridFocus(cx, behavior.GridOptions{})
	active := core.NewSignal(cx, "A")
	var rows []core.Node
	for r := range 2 {
		var cols []core.Node
		for c := range 3 {
			id := string(rune('A' + r*3 + c))
			disabled := r == 0 && c == 1
			cols = append(cols, grid.Bind(cx, core.View{
				Role:     core.RoleCell,
				Label:    "Cell " + id,
				TestID:   "grid-" + id,
				Disabled: func() bool { return disabled },
				Selected: func() bool { return active.Get() == id },
				OnPress:  func(core.PressEvent) { active.Set(id) },
				Style: t.control().Merge(core.Style{
					Width:          core.Pt(56),
					Height:         core.Pt(34),
					JustifyContent: core.JustifyCenter,
				}),
				Children: []core.Node{core.Text{Content: id, Style: ui.TypeBody}},
			}, behavior.GridCell{
				Row:      r,
				Col:      c,
				Current:  func() bool { return active.Get() == id },
				Activate: func() { active.Set(id) },
			}))
		}
		rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: cols})
	}
	rows = append(rows, grid.Keys())
	return core.View{Role: core.RoleGrid, Label: "Quick matrix", Style: core.Style{Gap: 8}, Children: rows}
}
