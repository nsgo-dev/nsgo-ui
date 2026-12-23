package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// saveDelay is how long the priorities take to save, as a server would.
const saveDelay = 300 * time.Millisecond

// dragSection shows the drag pieces: a list, a row and a grid reordered,
// an outline moved between levels and a board whose cards move between
// columns, each by pointer, touch and keyboard.
func dragSection(t theme) core.Node {
	return agent.Section{
		Label: "Drag and Drop",
		Style: t.card(),
		Children: []core.Node{
			title("Drag and Drop"),
			labelled(t, "Priorities — behavior.Reorder, Selected, a pinned item, DragPreview, SettleDraft", core.Func(priorities)),
			labelled(t, "Shortcuts — behavior.Reorder in a row with RovingFocus", core.Func(shortcuts)),
			labelled(t, "Photos — behavior.Reorder in a grid", core.Func(photos)),
			labelled(t, "Outline — behavior.TreeReorder, MaxDepth 3", core.Func(outlineView)),
			labelled(t, "Kanban — behavior.Transfer, Accepts", core.Func(kanban)),
		},
	}
}

// reorderAgent registers a "list" component whose "order" agents read and
// whose "move" action (the item and its new 0-based index) moves an item.
func reorderAgent(cx *core.Scope, label string, ref *core.Ref, r *behavior.Reorder[string]) *primitive.Component {
	comp := primitive.New(cx, primitive.Spec{Kind: "list", Label: label, Ref: ref, Role: core.RoleGroup})
	comp.SetState(func() map[string]any { return map[string]any{"order": r.Order()} })
	comp.Action("move", func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("move takes the item and its new index")
		}
		item, err := primitive.ArgString(args[:1], "move")
		if err != nil {
			return nil, err
		}
		to, err := primitive.ArgFloat(args[1:], "move")
		if err != nil {
			return nil, err
		}
		if !slices.Contains(core.Untracked(cx, r.Order), item) {
			return nil, fmt.Errorf("no item %q", item)
		}
		r.Move([]string{item}, int(to))
		return core.Untracked(cx, r.Order), nil
	})
	return comp
}

// emitOrder reports a committed reorder to agents with its reason and
// source.
func emitOrder(cx *core.Scope, comp *primitive.Component, before []string, c behavior.ReorderChange[string]) {
	comp.Emit("order", before, c.Order, primitive.NewDetails(cx, c.Reason))
}

// priorities is a controlled list saved a moment after each drop: the
// dropped order shows meanwhile. A press selects a task; dragging a
// selected one moves every selected task. The pinned task keeps its place.
func priorities(cx *core.Scope) core.Node {
	t := newTheme(cx)
	labels := map[string]string{
		"beta": "Ship beta", "login": "Fix login", "notes": "Release notes (pinned)",
		"perf": "Speed up search", "docs": "Write guides",
	}
	saved := core.NewSignalFunc(cx, []string{"beta", "login", "notes", "perf", "docs"}, slices.Equal[[]string])
	selected := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	ref := new(core.Ref)
	var comp *primitive.Component
	r := behavior.NewReorder(cx, behavior.ReorderOptions[string]{
		Value:    saved.Get,
		Label:    func(k string) string { return labels[k] },
		Selected: selected.Get,
		OnChange: func(c behavior.ReorderChange[string]) {
			emitOrder(cx, comp, saved.GetUntracked(), c)
			cx.AfterFunc(saveDelay, func() { saved.Set(c.Order) })
		},
	})
	comp = reorderAgent(cx, "Priorities", ref, r)
	toggle := func(k string) {
		sel := slices.Clone(selected.GetUntracked())
		if i := slices.Index(sel, k); i >= 0 {
			sel = slices.Delete(sel, i, i+1)
		} else {
			sel = append(sel, k)
		}
		selected.Set(sel)
	}
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisVertical, HomeKeys: true, NoWrap: true})
	return comp.Root(core.View{
		Ref:   ref,
		Label: "Priorities",
		Style: core.Style{Gap: 4, Width: core.Pt(280)},
		Children: []core.Node{
			core.Each(r.Order, func(k string) string { return k }, func(cx *core.Scope, k func() string, _ func() int) core.Node {
				key := k()
				pinned := key == "notes"
				v := rf.Bind(cx, core.View{
					TestID:   "priority-" + key,
					Label:    labels[key],
					Selected: func() bool { return slices.Contains(selected.Get(), key) },
					OnPress:  func(core.PressEvent) { toggle(key) },
					StyleFunc: func() core.Style {
						s := t.control().Merge(core.Style{Height: core.Pt(32), FocusVisible: t.focusRing()})
						switch {
						case r.IsDragging(key):
							s.Opacity = core.Alpha(0.4)
						case slices.Contains(selected.Get(), key):
							s.Background = t.Accent().Faded(0.15)
						}
						return s
					},
					Children: []core.Node{core.Text{Content: labels[key], Style: ui.TypeBody}},
				}, behavior.RovingItem{})
				return primitive.TrackInput(cx, r.Bind(cx, v, key, behavior.ReorderItem{Disabled: func() bool { return pinned }}))
			}),
			rf.Keys(),
			r.Keys(),
			behavior.DragPreview{
				Drag:   r.Drag(),
				TestID: "priority-preview",
				Style:  t.control().Merge(core.Style{Background: t.Accent().Faded(0.25)}),
				Content: func(cx *core.Scope) core.Node {
					keys, _ := r.Dragging()
					if len(keys) == 0 {
						return core.Text{Style: ui.TypeBody}
					}
					text := labels[keys[0]]
					if len(keys) > 1 {
						text = fmt.Sprintf("%d tasks", len(keys))
					}
					return core.Text{Content: text, Style: ui.TypeBody}
				},
			},
		},
	})
}

// shortcuts is a row of chips whose order Left and Right change after
// Space picks one up, mirrored right to left.
func shortcuts(cx *core.Scope) core.Node {
	t := newTheme(cx)
	ref := new(core.Ref)
	var comp *primitive.Component
	var before []string
	r := behavior.NewReorder(cx, behavior.ReorderOptions[string]{
		Layout:  behavior.ReorderHorizontal,
		Default: []string{"Home", "Search", "Inbox", "Settings"},
		OnChange: func(c behavior.ReorderChange[string]) {
			emitOrder(cx, comp, before, c)
			before = c.Order
		},
	})
	before = core.Untracked(cx, r.Order)
	comp = reorderAgent(cx, "Shortcuts", ref, r)
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisHorizontal, HomeKeys: true, NoWrap: true})
	return comp.Root(core.View{
		Ref:   ref,
		Label: "Shortcuts",
		Style: core.Style{Direction: core.Row, Gap: 6},
		Children: []core.Node{
			core.Each(r.Order, func(k string) string { return k }, func(cx *core.Scope, k func() string, _ func() int) core.Node {
				key := k()
				v := rf.Bind(cx, core.View{
					TestID:  "shortcut-" + strings.ToLower(key),
					Label:   key,
					OnPress: func(core.PressEvent) {},
					StyleFunc: func() core.Style {
						s := t.control().Merge(core.Style{Width: core.Pt(80), Height: core.Pt(30), JustifyContent: core.JustifyCenter, FocusVisible: t.focusRing()})
						if r.IsDragging(key) {
							s.Background = t.Accent().Faded(0.15)
						}
						return s
					},
					Children: []core.Node{core.Text{Content: key, Style: ui.TypeCaption}},
				}, behavior.RovingItem{})
				return primitive.TrackInput(cx, r.Bind(cx, v, key, behavior.ReorderItem{}))
			}),
			rf.Keys(),
			r.Keys(),
		},
	})
}

// photos is a wrapped grid of tiles: Up and Down move a picked-up tile by
// a row.
func photos(cx *core.Scope) core.Node {
	t := newTheme(cx)
	r := behavior.NewReorder(cx, behavior.ReorderOptions[string]{
		Layout:  behavior.ReorderGrid,
		Default: []string{"Lake", "Dune", "Fjord", "Mesa", "Delta", "Reef", "Butte"},
	})
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Move: behavior.SpatialMove(behavior.SpatialOptions{})})
	return core.View{
		Role:  core.RoleGroup,
		Label: "Photos",
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6, Width: core.Pt(270)},
		Children: []core.Node{
			core.Each(r.Order, func(k string) string { return k }, func(cx *core.Scope, k func() string, _ func() int) core.Node {
				key := k()
				v := rf.Bind(cx, core.View{
					TestID:  "photo-" + strings.ToLower(key),
					Label:   key,
					OnPress: func(core.PressEvent) {},
					StyleFunc: func() core.Style {
						s := t.control().Merge(core.Style{Width: core.Pt(84), Height: core.Pt(56), JustifyContent: core.JustifyCenter, FocusVisible: t.focusRing()})
						if r.IsDragging(key) {
							s.Opacity = core.Alpha(0.4)
						}
						return s
					},
					Children: []core.Node{core.Text{Content: key, Style: ui.TypeCaption}},
				}, behavior.RovingItem{})
				return primitive.TrackInput(cx, r.Bind(cx, v, key, behavior.ReorderItem{}))
			}),
			rf.Keys(),
			r.Keys(),
		},
	}
}

// outlineView is an outline whose rows move up and down and between
// levels, with the rows under them; it is three levels deep at most.
func outlineView(cx *core.Scope) core.Node {
	t := newTheme(cx)
	const indent = 20
	tr := behavior.NewTreeReorder(cx, behavior.TreeReorderOptions[string]{
		Indent:   indent,
		MaxDepth: 3,
		Default: []behavior.TreeReorderRow[string]{
			{Key: "Intro", Depth: 0}, {Key: "Setup", Depth: 0}, {Key: "Install", Depth: 1}, {Key: "Configure", Depth: 1},
			{Key: "Usage", Depth: 0}, {Key: "Recipes", Depth: 1}, {Key: "FAQ", Depth: 0},
		},
	})
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisVertical, HomeKeys: true, NoWrap: true})
	return core.View{
		Role:  core.RoleGroup,
		Label: "Outline",
		Style: core.Style{Gap: 2, Width: core.Pt(280)},
		Children: []core.Node{
			core.Each(tr.Rows, func(r behavior.TreeReorderRow[string]) string { return r.Key }, func(cx *core.Scope, row func() behavior.TreeReorderRow[string], _ func() int) core.Node {
				key := row().Key
				v := rf.Bind(cx, core.View{
					TestID:  "outline-" + strings.ToLower(key),
					Label:   key,
					OnPress: func(core.PressEvent) {},
					StyleFunc: func() core.Style {
						s := t.control().Merge(core.Style{Height: core.Pt(28), FocusVisible: t.focusRing()})
						s.Margin = core.Edges{Left: core.Points(indent * max(0, tr.Depth(key)))}
						if tr.IsDragging(key) {
							s.Background = t.Accent().Faded(0.15)
						}
						return s
					},
					Children: []core.Node{core.Text{Content: key, Style: ui.TypeBody}},
				}, behavior.RovingItem{})
				return primitive.TrackInput(cx, tr.Bind(cx, v, key, behavior.ReorderItem{}))
			}),
			rf.Keys(),
			tr.Keys(),
		},
	}
}

// kanban is a board of three columns; a blocked card cannot be done.
func kanban(cx *core.Scope) core.Node {
	t := newTheme(cx)
	names := map[string]string{"todo": "To do", "doing": "Doing", "done": "Done"}
	tr := behavior.NewTransfer(cx, behavior.TransferOptions[string, string]{
		Default: []behavior.TransferList[string, string]{
			{List: "todo", Items: []string{"Draft plan", "Blocked: Pay vendor"}},
			{List: "doing", Items: []string{"Fix tests"}},
			{List: "done", Items: nil},
		},
		ListLabel: func(l string) string { return names[l] },
		Accepts:   func(item, list string) bool { return list != "done" || !strings.HasPrefix(item, "Blocked") },
	})
	var cols []core.Node
	for _, list := range []string{"todo", "doing", "done"} {
		rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisVertical, HomeKeys: true, NoWrap: true})
		cols = append(cols, tr.BindList(cx, core.View{
			Role:   core.RoleGroup,
			Label:  names[list],
			TestID: "kanban-" + list,
			StyleFunc: func() core.Style {
				s := t.list().Merge(core.Style{Gap: 4, Width: core.Pt(150), MinHeight: core.Pt(120), Padding: core.All(6)})
				if l, _, ok := tr.Target(); ok && l == list {
					s.Background = t.Accent().Faded(0.1)
				}
				return s
			},
			Children: []core.Node{
				core.Text{Content: names[list], Style: t.caption()},
				core.Each(func() []string { return tr.Items(list) }, func(k string) string { return k }, func(cx *core.Scope, k func() string, _ func() int) core.Node {
					card := k()
					v := rf.Bind(cx, core.View{
						TestID:  "kanban-" + strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(card, "Blocked: "), " ", "-")),
						Label:   card,
						OnPress: func(core.PressEvent) {},
						StyleFunc: func() core.Style {
							s := t.control().Merge(core.Style{Height: core.Pt(30), FocusVisible: t.focusRing()})
							if tr.IsDragging(card) {
								s.Opacity = core.Alpha(0.4)
							}
							return s
						},
						Children: []core.Node{core.Text{Content: card, Style: ui.TypeCaption}},
					}, behavior.RovingItem{Current: func() bool { return tr.IsDragging(card) }}) // the stop follows a card the keys move here
					return primitive.TrackInput(cx, tr.Bind(cx, v, card, behavior.ReorderItem{}))
				}),
				rf.Keys(),
			},
		}, list))
	}
	cols = append(cols,
		tr.Keys(),
		behavior.DragPreview{Drag: tr.Drag(), Style: t.control(), Content: func(cx *core.Scope) core.Node {
			keys, _ := tr.Dragging()
			if len(keys) == 0 {
				return core.Text{Style: ui.TypeCaption}
			}
			return core.Text{Content: keys[0], Style: ui.TypeCaption}
		}},
	)
	return core.View{Label: "Kanban", Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignStart}, Children: cols}
}
