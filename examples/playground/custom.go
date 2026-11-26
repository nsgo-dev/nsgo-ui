package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Rating is a component nsgo-ui does not ship, assembled the way its
// headless packages are: a primitive.State holds the controlled or
// uncontrolled score, a primitive.Component registers it with the agent
// bridge as a closed Choice of stars, behavior.RovingFocus gives the stars
// one Tab stop and arrow keys that pick as they move, and primitive.Part
// binds each star's role, label and states onto the caller's view. Stars up
// to the score fill.
type Rating struct {
	// View is the root element; View.Label names the control.
	View core.View
	// Max is the number of stars; 5 when 0.
	Max int
	// Value makes the control controlled; OnValueChange must store it. The
	// score is the number of stars as text, "" for none.
	Value         func() string
	DefaultValue  string
	OnValueChange func(value string, details *primitive.Details)
	// TestIDPrefix names each star's TestID after its score.
	TestIDPrefix string
}

// Render implements core.Node.
func (r Rating) Render(cx *core.Scope) core.Node {
	t := newTheme(cx)
	n := r.Max
	if n <= 0 {
		n = 5
	}
	stars := make([]agent.Item, n)
	for i := range stars {
		label := fmt.Sprintf("%d stars", i+1)
		if i == 0 {
			label = "1 star"
		}
		stars[i] = agent.Item{Value: strconv.Itoa(i + 1), Label: label}
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "rating",
		Label:     r.View.Label,
		LabelFunc: r.View.LabelFunc,
		Ref:       r.View.Ref,
		Role:      core.RoleRadioGroup,
		Disabled:  r.View.Disabled,
		Closed:    true,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    r.Value,
		Default:  r.DefaultValue,
		OnChange: r.OnValueChange,
	})
	choice := primitive.NewChoice(comp, state, func() []agent.Item { return stars })
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisHorizontal, HomeKeys: true})
	score := func() int { n, _ := strconv.Atoi(state.Get()); return n }

	v := r.View
	v.Style = core.Style{Direction: core.Row, Gap: 4}.Merge(v.Style)
	v.Children = slices.Clone(v.Children)
	for i, star := range stars {
		selected := func() bool { return choice.Is(star.Value) }
		pick := func() { choice.Select(star.Value, behavior.ReasonSelect) }
		v.Children = append(v.Children, rf.Bind(cx, primitive.Part{
			Role:     core.RoleRadio,
			Label:    star.Label,
			Selected: selected,
			Checked:  selected,
			OnPress:  func(core.PressEvent) { pick() },
		}.Bind(core.View{
			TestID: r.TestIDPrefix + star.Value,
			Style:  core.Style{Padding: core.Symmetric(2, 4), CornerRadius: 4, FocusVisible: t.focusRing()},
			Children: []core.Node{core.Text{
				ContentFunc: func() string {
					if i < score() {
						return "★"
					}
					return "☆"
				},
				Style: ui.TypeTitle.Merge(core.Style{Color: t.Accent()}),
			}},
		}), behavior.RovingItem{Current: selected, Activate: pick}))
	}
	v.Children = append(v.Children, rf.Keys())
	return comp.Root(v)
}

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
