package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	valuetext "github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// listsSection shows the list and tree behaviors: a filtered, virtualized
// picker, a log that sticks to its end, wheel pickers, a name edited in
// place and a file tree with checkboxes.
func listsSection(t theme) core.Node {
	return agent.Section{
		Label: "Lists",
		Style: t.card(),
		Children: []core.Node{
			title("Lists"),
			core.View{Style: core.Style{Direction: core.Row, Gap: 24, AlignItems: core.AlignStart, Wrap: core.Wrap}, Children: []core.Node{
				labelled(t, "Tasks — behavior.Listbox (virtual focus, fuzzy), Virtualizer", core.Func(taskPicker)),
				labelled(t, "Log — behavior.StickToBottom", core.Func(logView)),
			}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 24, AlignItems: core.AlignStart, Wrap: core.Wrap}, Children: []core.Node{
				labelled(t, "Meeting — behavior.ScrollPicker", core.Func(meetingTime)),
				labelled(t, "Board — behavior.InlineEdit", core.Func(boardName)),
				labelled(t, "Upload — TreeFromPaths, VisibleRows, ToggleTreeChecked", core.Func(fileTree)),
			}},
		},
	}
}

const taskCount = 600

var taskAreas = []string{"Design", "Build", "Ship"}

// taskItems are taskCount tasks in three groups, every 7th done and
// disabled, with separators between the groups.
func taskItems() []behavior.ListItem[string] {
	var out []behavior.ListItem[string]
	per := taskCount / len(taskAreas)
	for a, area := range taskAreas {
		if a > 0 {
			out = append(out, behavior.ListItem[string]{Key: "sep-" + area, Separator: true})
		}
		for i := range per {
			n := a*per + i + 1
			out = append(out, behavior.ListItem[string]{
				Key:      fmt.Sprintf("task-%03d", n),
				Label:    fmt.Sprintf("%s task %d", area, n),
				Group:    area,
				Disabled: n%7 == 0,
			})
		}
	}
	return out
}

// taskPicker filters 600 tasks as you type: the focus stays in the input,
// the keys move the highlight through every row, rendered or not, and
// Enter or a press picks one. Agents set it as a listbox.
func taskPicker(cx *core.Scope) core.Node {
	t := newTheme(cx)
	items := taskItems()
	var agentItems []agent.Item
	for _, it := range items {
		if !it.Separator {
			agentItems = append(agentItems, agent.Item{Value: it.Key, Label: it.Label, Disabled: it.Disabled})
		}
	}
	comp := primitive.New(cx, primitive.Spec{Kind: "listbox", Label: "Task", Role: core.RoleListbox, Closed: true})
	picked := primitive.NewState(cx, primitive.StateOptions[string]{})
	primitive.NewChoice(comp, picked, func() []agent.Item { return agentItems })

	query := core.NewSignal(cx, "")
	var v *behavior.Virtualizer
	lb := behavior.NewListbox(cx, behavior.ListboxOptions[string]{
		Items:         func() []behavior.ListItem[string] { return items },
		Query:         query.Get,
		Mode:          behavior.FilterFuzzy,
		Focus:         behavior.ListFocusVirtual,
		AutoHighlight: true,
		Announce:      true,
		Reveal:        func(i int) { v.ScrollToIndex(i, core.ScrollAlignNearest, false) },
		OnSelect:      func(key string, reason behavior.Reason) { picked.Set(key, reason) },
		KeyHandler:    primitive.KeyHandler,
	})
	v = behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
		Count: func() int { return len(lb.Rows()) },
		Key: func(i int) any {
			rows := lb.Rows()
			if i < 0 || i >= len(rows) {
				return i
			}
			return rows[i].ID()
		},
		EstimatedSize: 28,
		Keep:          func() []int { return []int{lb.HighlightedIndex()} },
		Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
			rows := lb.Rows()
			i := row.Index()
			if i < 0 || i >= len(rows) {
				return core.View{}
			}
			r := rows[i]
			switch r.Kind {
			case behavior.ListRowGroup:
				return core.Text{Content: r.Label, Style: t.caption().Merge(core.Style{Padding: core.Symmetric(6, 8)})}
			case behavior.ListRowSeparator:
				return core.View{Style: core.Style{Height: core.Pt(1), Margin: core.Symmetric(4, 0), Background: t.Border()}}
			}
			key := r.Key
			id := key
			if row.Kept {
				id += "-kept"
			}
			return primitive.TrackInput(cx, lb.Item(cx, core.View{
				TestID:   id,
				Label:    r.Label,
				Selected: func() bool { return picked.Get() == key },
				StyleFunc: func() core.Style {
					s := core.Style{Padding: core.Symmetric(5, 8), CornerRadius: 6}
					if lb.IsHighlighted(key) {
						s.Background = t.Accent().Faded(0.15)
					}
					if r.Disabled {
						s.Color = t.Muted()
					}
					return s
				},
				Children: []core.Node{matched(r.Label, r.Matches)},
			}, key))
		},
	})
	return comp.Root(core.View{Style: core.Style{Width: core.Pt(320), Gap: 6}, Children: []core.Node{
		lb.HostInput(cx, core.Input{
			TestID: "task-search", Label: "Search tasks", Placeholder: "Search 600 tasks",
			Value: query.Get, OnChange: query.Set,
			Style: t.control(),
		}),
		v.List(core.List{TestID: "task-list", Style: t.list().Merge(core.Style{Height: core.Pt(220)})}),
		core.Show{When: lb.Empty, Then: func(*core.Scope) core.Node { return core.Text{Content: "No task matches", Style: t.caption()} }},
		core.Text{TestID: "picked-task", Style: t.caption(), ContentFunc: func() string {
			if picked.Get() == "" {
				return "Nothing picked"
			}
			for _, it := range items {
				if it.Key == picked.Get() {
					return "Picked " + it.Label
				}
			}
			return ""
		}},
		lb.Keys(),
	}})
}

// matched renders label with the ranges a query matched in bold.
func matched(label string, ranges []valuetext.Range) core.Node {
	var spans []core.Span
	for _, seg := range valuetext.MatchSegments(label, ranges) {
		span := core.Span{Content: seg.Text}
		if seg.Match {
			span.Style.FontWeight = core.FontWeightBold
		}
		spans = append(spans, span)
	}
	return core.Text{Spans: spans, Style: ui.TypeBody}
}

// logView is a build log that follows new lines while at its end;
// scrolled up, it counts them on a button that jumps back down.
func logView(cx *core.Scope) core.Node {
	t := newTheme(cx)
	lines := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	next := 1
	add := func(n int) {
		out := slices.Clone(lines.GetUntracked())
		for range n {
			out = append(out, fmt.Sprintf("step %d done", next))
			next++
		}
		lines.Set(out)
	}
	add(30)
	stick := behavior.NewStickToBottom(cx, behavior.StickToBottomOptions{})
	return core.View{Style: core.Style{Width: core.Pt(260), Gap: 6}, Children: []core.Node{
		stick.List(core.List{
			TestID: "log",
			Style:  t.list().Merge(core.Style{Height: core.Pt(180)}),
			Count:  func() int { return len(lines.Get()) },
			Key: func(i int) any {
				cur := lines.Get()
				if i < 0 || i >= len(cur) {
					return i
				}
				return cur[i]
			},
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				return core.Text{Style: t.mono().Merge(core.Style{Padding: core.Symmetric(2, 8)}), ContentFunc: func() string {
					cur := lines.Get()
					if i := row.Index(); i >= 0 && i < len(cur) {
						return cur[i]
					}
					return ""
				}}
			},
		}),
		core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
			nsgoui.Button{TestID: "log-add", Label: "Add 3 lines", Text: "Add 3 lines", Variant: ui.ButtonOutline, Size: ui.SizeSmall, OnPress: func() { add(3) }},
			core.Show{
				When: func() bool { return stick.Unseen() > 0 },
				Then: func(*core.Scope) core.Node {
					return nsgoui.Button{
						TestID: "log-jump", Label: "Jump to latest", Size: ui.SizeSmall, OnPress: stick.ScrollToBottom,
						TextFunc: func() string { return fmt.Sprintf("%d new ↓", stick.Unseen()) },
					}
				},
			},
		}},
	}}
}

// wheel is a ScrollPicker column registered with agents as a closed
// choice of labels.
func wheel(cx *core.Scope, label, id string, labels []string, disabled func(int) bool, value *core.Signal[int]) core.Node {
	t := newTheme(cx)
	var items []agent.Item
	for i, l := range labels {
		items = append(items, agent.Item{Value: l, Label: l, Disabled: disabled != nil && disabled(i)})
	}
	comp := primitive.New(cx, primitive.Spec{Kind: "scrollpicker", Label: label, Role: core.RoleAdjustable, Closed: true})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value: func() string {
			i := value.Get()
			if i < 0 || i >= len(labels) {
				return ""
			}
			return labels[i]
		},
		OnChange: func(v string, _ *primitive.Details) {
			if idx := slices.Index(labels, v); idx >= 0 {
				value.Set(idx)
			}
		},
	})
	primitive.NewChoice(comp, state, func() []agent.Item { return items })
	p := behavior.NewScrollPicker(cx, behavior.ScrollPickerOptions{
		Count: func() int { return len(labels) },
		Label: func(i int) string {
			if i < 0 || i >= len(labels) {
				return ""
			}
			return labels[i]
		},
		Disabled: disabled,
		Value:    value.Get,
		OnValueChange: func(i int, reason behavior.Reason) {
			if i >= 0 && i < len(labels) {
				state.Set(labels[i], reason)
			}
		},
		ItemSize: 28,
	})
	var options []core.Node
	for i, l := range labels {
		options = append(options, p.Option(core.View{
			TestID: id + "-" + l,
			Label:  l,
			StyleFunc: func() core.Style {
				// Options fade and shrink with their distance from the middle.
				d := math.Abs(p.Offset(i))
				s := core.Style{JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter,
					Opacity: core.Alpha(float32(1 - min(d*0.3, 0.8)))}
				if disabled != nil && disabled(i) {
					s.Color = t.Muted()
				}
				return s
			},
			Children: []core.Node{core.Text{Content: l, Style: ui.TypeBody}},
		}, i))
	}
	return comp.Root(p.Root(core.View{
		TestID: id, Label: label,
		Style: t.control().Merge(core.Style{Width: core.Pt(64), Padding: core.Edges{}, FocusVisible: t.focusRing()}),
		Children: []core.Node{
			p.Scroll(core.Scroll{TestID: id + "-scroll", Children: options}),
			// The middle line.
			core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(4), Right: core.Pt(4), Top: core.Pt(56), Height: core.Pt(28),
				CornerRadius: 6, Background: t.Accent().Faded(0.12)}, PointerEvents: core.PointerEventsNone},
		},
	}))
}

// meetingTime picks an hour and a minute on two wheels; lunch hour is
// taken.
func meetingTime(cx *core.Scope) core.Node {
	t := newTheme(cx)
	hours := make([]string, 24)
	for i := range hours {
		hours[i] = fmt.Sprintf("%02d", i)
	}
	minutes := make([]string, 12)
	for i := range minutes {
		minutes[i] = fmt.Sprintf("%02d", i*5)
	}
	hour, minute := core.NewSignal(cx, 9), core.NewSignal(cx, 6)
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
			wheel(cx, "Hour", "hour", hours, func(i int) bool { return i == 12 }, hour),
			wheel(cx, "Minute", "minute", minutes, nil, minute),
		}},
		core.Text{TestID: "meeting-time", Style: t.caption(), ContentFunc: func() string {
			return fmt.Sprintf("Meet at %s:%s", hours[hour.Get()], minutes[minute.Get()])
		}},
	}}
}

// boardName is a name edited in place: Enter, F2 or a double press edit
// it, a blank name is refused. Agents set it as a text value.
func boardName(cx *core.Scope) core.Node {
	t := newTheme(cx)
	comp := primitive.New(cx, primitive.Spec{Kind: "inlineedit", Label: "Board name", Role: core.RoleButton})
	name := primitive.NewState(cx, primitive.StateOptions[string]{Default: "Roadmap"})
	primitive.Expose(comp, "value", name)
	errBlank := errors.New("a board needs a name")
	comp.Action("setValue", func(args []any) (any, error) {
		v, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(v) == "" {
			return nil, errBlank
		}
		name.Set(v, behavior.ReasonImperative)
		return v, nil
	})
	edit := behavior.NewInlineEdit(cx, behavior.InlineEditOptions{
		Value:      name.Get,
		KeyHandler: primitive.KeyHandler,
		OnCommit: func(text string, reason behavior.Reason) bool {
			if strings.TrimSpace(text) == "" {
				behavior.Announce(cx, errBlank.Error(), behavior.Assertive)
				return false
			}
			name.Set(strings.TrimSpace(text), reason)
			return true
		},
	})
	return core.View{Style: core.Style{Width: core.Pt(200), Gap: 6}, Children: []core.Node{
		edit.Node(
			comp.Root(core.View{
				TestID: "board-name", Label: "Board name",
				Hint:     "Press Enter or F2 to rename",
				Style:    t.control().Merge(core.Style{FocusVisible: t.focusRing()}),
				Children: []core.Node{core.Text{ContentFunc: name.Get, Style: ui.TypeBody}},
			}),
			core.Input{TestID: "board-name-input", Label: "Board name", Style: t.control()},
		),
		core.Text{Content: "Enter saves, Escape cancels, Tab saves and moves on", Style: t.caption()},
	}}
}

var projectFiles = []string{
	"src/app/main.go", "src/app/routes.go", "src/ui/button.go", "src/ui/menu.go",
	"docs/guide.md", "docs/api.md", "go.mod",
}

// fileTree checks files with cascading checkboxes: a folder checks every
// file in it and shows mixed while some are. Rows come from VisibleRows;
// the arrows move between them and Right and Left open and close folders.
// Agents toggle a path.
func fileTree(cx *core.Scope) core.Node {
	t := newTheme(cx)
	tree := behavior.NewTreeCollection(behavior.TreeFromPaths(projectFiles, "/"))
	open := core.NewSignalFunc(cx, map[string]bool{"src": true, "src/ui": true}, func(a, b map[string]bool) bool { return false })
	comp := primitive.New(cx, primitive.Spec{Kind: "tree", Label: "Upload files", Role: core.RoleTree})
	checked := primitive.NewStateFunc(cx, primitive.StateOptions[[]string]{Default: []string{"go.mod"}}, slices.Equal[[]string])
	primitive.Expose(comp, "checked", checked)
	toggle := func(key string, reason behavior.Reason) {
		checked.Set(behavior.ToggleTreeChecked(tree, checked.Peek(), key, behavior.TreeCheckLeaf), reason)
	}
	comp.Action("toggle", func(args []any) (any, error) {
		key, err := primitive.ArgString(args, "toggle")
		if err != nil {
			return nil, err
		}
		if !tree.Has(key) {
			return nil, fmt.Errorf("no file or folder %q", key)
		}
		toggle(key, behavior.ReasonImperative)
		return checked.Peek(), nil
	})
	states := func() map[string]behavior.TreeCheck {
		return behavior.TreeCheckedStates(tree, checked.Get(), behavior.TreeCheckLeaf)
	}
	setOpen := func(key string, on bool) {
		m := maps(open.GetUntracked())
		m[key] = on
		open.Set(m)
	}
	rows := func() []behavior.TreeRow[string] {
		o := open.Get()
		return tree.VisibleRows(func(k string) bool { return o[k] })
	}
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisVertical, HomeKeys: true, NoWrap: true, Remember: true})
	return comp.Root(core.View{Style: core.Style{Width: core.Pt(240), Gap: 2}, Children: []core.Node{
		core.Each(rows, func(r behavior.TreeRow[string]) string { return r.Key }, func(cx *core.Scope, row func() behavior.TreeRow[string], _ func() int) core.Node {
			r := row()
			item, _ := tree.Item(r.Key)
			glyph := func() string {
				switch states()[r.Key] {
				case behavior.TreeChecked:
					return "☑"
				case behavior.TreeIndeterminate:
					return "⊟"
				}
				return "☐"
			}
			chevron := ""
			if r.Branch {
				chevron = "▸ "
			}
			v := core.View{
				Role:               core.RoleTreeItem,
				TestID:             "file-" + r.Key + "-row",
				Label:              item.Label,
				AccessibilityLevel: func() int { return r.Level },
				Checked:            func() bool { return states()[r.Key] == behavior.TreeChecked },
				Indeterminate:      func() bool { return states()[r.Key] == behavior.TreeIndeterminate },
				OnPress:            func(core.PressEvent) { toggle(r.Key, behavior.ReasonItemPress) },
				OnKeyDown: func(ev core.KeyEvent) bool {
					if !r.Branch {
						return false
					}
					switch ev.Key {
					case "right":
						setOpen(r.Key, true)
					case "left":
						setOpen(r.Key, false)
					default:
						return false
					}
					return true
				},
				Style: core.Style{Direction: core.Row, Gap: 6, Padding: core.Edges{Left: core.Points(r.Level-1) * 16, Top: 3, Bottom: 3},
					CornerRadius: 4, FocusVisible: t.focusRing()},
				Children: []core.Node{
					core.Text{ContentFunc: glyph, Style: ui.TypeBody},
					core.Text{ContentFunc: func() string {
						if r.Branch && open.Get()[r.Key] {
							return "▾ " + item.Label
						}
						return chevron + item.Label
					}, Style: ui.TypeBody},
				},
			}
			if r.Branch {
				v.Expanded = func() bool { return open.Get()[r.Key] }
			}
			return primitive.TrackInput(cx, rf.Bind(cx, v, behavior.RovingItem{}))
		}),
		rf.Keys(),
		core.Text{TestID: "checked-files", Style: t.caption(), ContentFunc: func() string {
			c := checked.Get()
			if len(c) == 0 {
				return "No file checked"
			}
			return fmt.Sprintf("%d checked: %s", len(c), strings.Join(c, ", "))
		}},
	}})
}

func maps(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	return out
}
