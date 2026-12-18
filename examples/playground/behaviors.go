package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	textmatch "github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// behaviorsSection shows the behavior primitives the shipped components
// are built on, each driving a small control of its own: a disclosure, a
// popup that Escape and outside presses dismiss, typeahead, shortcuts, a
// stepper that repeats while held, hover hints of which one is open at a
// time, a filter, pagination ranges, a list reordered by drag and drop
// that shows its new order while it saves, and a splitter moved by
// pointer and keys.
func behaviorsSection(t theme) core.Node {
	return agent.Section{
		Label: "Behaviors",
		Style: t.card(),
		Children: []core.Node{
			title("Behaviors"),
			hstack(24,
				labelled(t, "Details — behavior.Disclosure", core.Func(disclosureDemo)),
				labelled(t, "Quick note — behavior.Popup, Dismiss, LayersOf", core.Func(popupDemo)),
			),
			hstack(24,
				labelled(t, "Fruit — behavior.Typeahead", core.Func(typeaheadDemo)),
				labelled(t, "Shortcuts — behavior.NewShortcut, ShortcutsOf scopes", core.Func(shortcutsDemo)),
			),
			hstack(24,
				labelled(t, "Budget — behavior.Repeat, NumberRange, NumberFormat, value/number", core.Func(budgetDemo)),
				labelled(t, "Hints — behavior.HoverIntent, HoverGroup", core.Func(hintsDemo)),
			),
			hstack(24,
				labelled(t, "Languages — behavior.Filter, MatchRanges", core.Func(filterDemo)),
				labelled(t, "Pages — behavior.PageRange, PageCount", core.Func(pagesDemo)),
			),
			hstack(24,
				labelled(t, "Queue — behavior.DragDrop, AutoScroll, SettleDraft", core.Func(queueDemo)),
				labelled(t, "Splitter — behavior.Move", core.Func(splitterDemo)),
			),
		},
	}
}

// disclosureDemo shows a trigger and the panel it expands, mounted only
// while open.
func disclosureDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	d := behavior.NewDisclosure(cx, behavior.DisclosureOptions{})
	return core.View{Style: core.Style{Gap: 6, Width: core.Pt(240)}, Children: []core.Node{
		d.BindTrigger(core.View{TestID: "details-trigger", Label: "Release details", Style: t.control(), Children: text("Release details")}),
		d.Panel(func(*core.Scope) core.Node {
			return d.BindPanel(core.View{TestID: "details-panel", Style: t.caption(), Children: text("Version 2.4 ships the new canvas.")})
		}),
	}}
}

// popupDemo shows a popup on Popup and Dismiss: the trigger toggles it,
// Escape and a press outside close it and give the focus back, and the
// caption says why it closed and how many layers are open.
func popupDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	closed := core.NewSignal(cx, "")
	trigger, panel, first := new(core.Ref), new(core.Ref), new(core.Ref)
	pop := behavior.NewPopup(cx, behavior.PopupOptions{
		OnOpenChange: func(open bool, r behavior.Reason) {
			if !open {
				closed.Set(r.String())
			}
		},
	})
	dismiss := behavior.NewDismiss(cx, behavior.DismissOptions{
		Popup: pop, Trigger: trigger, Panel: panel,
		InitialFocus: func() *core.Ref { return first },
	})
	layers := behavior.LayersOf(cx)
	return core.View{Style: core.Style{Gap: 6, Width: core.Pt(260)}, Children: []core.Node{
		dismiss.BindTrigger(core.View{
			Ref: trigger, TestID: "note-trigger", Label: "Quick note", Role: core.RoleButton,
			Expanded: pop.Open, ShowsExpanded: true, Style: t.control(), Children: text("Quick note"),
			OnPress: func(core.PressEvent) { pop.Toggle(behavior.ReasonTriggerPress) },
		}),
		core.Show{When: pop.Open, Then: func(cx *core.Scope) core.Node {
			// The overlay reports presses outside it to the layer stack.
			return dismiss.BindOverlay(core.Overlay{Ref: new(core.Ref), Placement: core.PlaceBottom, Offset: 4, Children: []core.Node{
				dismiss.BindPanel(cx, core.View{
					Ref: panel, TestID: "note-panel", Role: core.RoleDialog, Label: "Quick note",
					Style: t.panel().Merge(core.Style{Width: core.Pt(240)}),
					Children: []core.Node{
						core.Text{Content: "Escape or a press outside closes this note.", Style: t.caption()},
						core.View{Ref: first, TestID: "note-done", Label: "Done", Role: core.RoleButton, Style: t.control(), Children: text("Done"),
							OnPress: func(core.PressEvent) { pop.Set(false, behavior.ReasonClosePress) }},
					},
				}),
			}})
		}},
		core.Text{TestID: "note-state", Style: t.caption(), ContentFunc: func() string {
			if pop.Open() {
				return fmt.Sprintf("Open, %d layer(s)", layers.Len())
			}
			if r := closed.Get(); r != "" {
				return "Closed by " + r
			}
			return "Closed"
		}},
	}}
}

var fruits = []string{"Apple", "Apricot", "Banana", "Blueberry", "Cherry", "Grape", "Mango"}

// typeaheadDemo is a list whose highlight moves with the arrows and to the
// fruit whose name starts with the letters typed; typing the same letter
// again cycles through the fruits starting with it.
func typeaheadDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	active := core.NewSignal(cx, 0)
	ta := behavior.NewTypeahead(cx, behavior.TypeaheadOptions{})
	var options []core.Node
	for i, f := range fruits {
		options = append(options, core.View{
			TestID: "fruit-" + f, Label: f, Role: core.RoleOption,
			Selected: func() bool { return active.Get() == i },
			StyleFunc: func() core.Style {
				s := t.row()
				if active.Get() == i {
					s.Background = t.Accent().Faded(0.15)
				}
				return s
			},
			Children: text(f),
		})
	}
	return core.View{
		TestID: "fruits", Label: "Fruit", Role: core.RoleListbox, Focusable: always,
		Style: t.list().Merge(core.Style{Width: core.Pt(180), FocusVisible: t.focusRing()}),
		OnKeyDown: func(ev core.KeyEvent) bool {
			switch ev.Key {
			case "down":
				active.Set(min(active.GetUntracked()+1, len(fruits)-1))
				return true
			case "up":
				active.Set(max(active.GetUntracked()-1, 0))
				return true
			}
			ch, ok := behavior.IsTypeaheadKey(ev)
			if !ok {
				return false
			}
			if i, found := ta.Match(ch, len(fruits), func(i int) string { return fruits[i] }, nil, active.GetUntracked()); found {
				active.Set(i)
			}
			return true
		},
		Children: options,
	}
}

// shortcutsDemo registers Mod+J everywhere and Mod+Shift+E only while the
// editor scope is on.
func shortcutsDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	jumps := core.NewSignal(cx, 0)
	exports := core.NewSignal(cx, 0)
	editing := core.NewSignal(cx, false)
	jump := behavior.NewShortcut(cx, behavior.ShortcutOptions{
		Key: "mod+j", Description: "Jump to the latest build",
		OnTrigger: func() { jumps.Set(jumps.GetUntracked() + 1) },
	})
	export := behavior.NewShortcut(cx, behavior.ShortcutOptions{
		Key: "mod+shift+e", Scope: "editor", Description: "Export the document",
		OnTrigger: func() { exports.Set(exports.GetUntracked() + 1) },
	})
	registry := behavior.ShortcutsOf(cx)
	return core.View{Style: core.Style{Gap: 6, Width: core.Pt(260)}, Children: []core.Node{
		core.View{
			TestID: "editor-scope", Label: "Editor scope", Role: core.RoleSwitch,
			Checked: editing.Get, Style: t.control(), Children: text("Editor scope"),
			OnPress: func(core.PressEvent) {
				on := !editing.GetUntracked()
				editing.Set(on)
				registry.SetScope("editor", on)
			},
		},
		core.Text{TestID: "shortcut-counts", Style: t.caption(), ContentFunc: func() string {
			return fmt.Sprintf("%s jumped %d, %s exported %d", jump.Label(cx), jumps.Get(), export.Label(cx), exports.Get())
		}},
	}}
}

// budgetRange is the Budget stepper's range: whole steps of 250 up to 10,000.
var budgetRange = behavior.NumberRange{Min: 0, Max: 10000, Step: 250}

// budgetDemo is a stepper whose buttons step once on a press and repeat
// while held, showing the value locale-neutrally and in German.
func budgetDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	value := core.NewSignal(cx, 1000.0)
	step := func(by int) *behavior.Repeat {
		return behavior.NewRepeat(cx, behavior.RepeatOptions{
			OnStep: func() bool {
				next := budgetRange.StepBy(value.GetUntracked(), by)
				value.Set(next)
				return next > budgetRange.Min && next < budgetRange.Max
			},
		})
	}
	dec, inc := step(-1), step(1)
	button := func(r *behavior.Repeat, id, label, glyph string) core.Node {
		return r.Bind(core.View{TestID: id, Label: label, Role: core.RoleButton, Style: t.control(), Children: text(glyph)})
	}
	plain := behavior.NumberFormat{Decimals: 2}
	return core.View{Style: core.Style{Gap: 6, Width: core.Pt(300)}, Children: []core.Node{
		hstack(6,
			button(dec, "budget-dec", "Lower budget", "−"),
			core.Text{TestID: "budget", Style: core.Style{Width: core.Pt(64), TextAlign: core.TextAlignCenter}, ContentFunc: func() string {
				return plain.Format(value.Get())
			}},
			button(inc, "budget-inc", "Raise budget", "+"),
		),
		core.Text{TestID: "budget-de", Style: t.caption(), ContentFunc: func() string {
			v := value.Get()
			return fmt.Sprintf("%s € · %s of the cap", number.FormatNumber(v, "de", number.FormatOptions{Decimals: 2}),
				number.FormatNumber(budgetRange.Fraction(v), "de", number.FormatOptions{Percent: true}))
		}},
	}}
}

// hintsDemo gives two buttons hints that open after the pointer rests on
// them; once one is open, the other opens at once in its place.
func hintsDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	group := behavior.NewHoverGroup(cx, behavior.HoverGroupOptions{})
	hinted := func(id, label, hint string) core.Node {
		h := behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{Group: group, CloseDelay: -1})
		return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
			h.BindTrigger(core.View{TestID: id, Label: label, Role: core.RoleButton, Style: t.control(), Children: text(label), OnPress: func(core.PressEvent) {}}),
			core.Show{When: h.Open, Then: func(*core.Scope) core.Node {
				return h.BindContent(core.View{TestID: id + "-hint", Style: t.panel().Merge(core.Style{Padding: core.Symmetric(4, 8)}), Children: []core.Node{
					core.Text{Content: hint, Style: t.caption()},
				}})
			}},
			h.Keys(),
		}}
	}
	return hstack(8,
		hinted("hint-copy", "Copy", "Copies the selection"),
		hinted("hint-paste", "Paste", "Pastes the clipboard"),
	)
}

var languages = []struct {
	name     string
	keywords []string
}{
	{"Go", []string{"golang"}},
	{"Python", []string{"py"}},
	{"TypeScript", []string{"ts", "javascript"}},
	{"Rust", nil},
	{"Kotlin", []string{"android"}},
	{"Swift", []string{"ios"}},
}

// filterDemo narrows the languages to those whose name or keywords match
// every word typed, bolding what matched in each name.
func filterDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	query := core.NewSignal(cx, "")
	f := behavior.NewFilter(cx, behavior.FilterOptions{
		Query:    query.Get,
		Count:    func() int { return len(languages) },
		Label:    func(i int) string { return languages[i].name },
		Keywords: func(i int) []string { return languages[i].keywords },
	})
	return core.View{Style: core.Style{Gap: 6, Width: core.Pt(240)}, Children: []core.Node{
		ui.Input{TestID: "language-query", Placeholder: "Filter languages", Value: query.Get, OnChange: query.Set},
		core.Each(f.Matches, func(i int) int { return i }, func(cx *core.Scope, i func() int, _ func() int) core.Node {
			name := languages[i()].name
			return core.View{TestID: "language-" + name, Label: name, Style: t.row(), Children: []core.Node{
				core.Text{SpansFunc: func() []core.Span {
					var spans []core.Span
					for _, seg := range textmatch.MatchSegments(name, behavior.MatchRanges(query.Get(), name, behavior.FilterContains)) {
						span := core.Span{Content: seg.Text}
						if seg.Match {
							span.Style = core.Style{FontWeight: core.FontWeightBold, Color: t.Accent()}
						}
						spans = append(spans, span)
					}
					return spans
				}},
			}}
		}),
		core.Show{When: f.Empty, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "language-empty", Content: "No language matches", Style: t.caption()}
		}},
	}}
}

// pagesDemo shows the pages of 240 results, 12 to a page, the way a
// pagination control lists them: the ends, the pages beside the current
// one and an ellipsis for each gap.
func pagesDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	count := behavior.PageCount(240, 12)
	page := core.NewSignal(cx, 1)
	turn := func(id, label string, by int) core.Node {
		return core.View{TestID: id, Label: label, Role: core.RoleButton, Style: t.control(), Children: text(label),
			OnPress: func(core.PressEvent) { page.Set(min(max(page.GetUntracked()+by, 1), count)) }}
	}
	return core.View{Style: core.Style{Gap: 6, Width: core.Pt(260)}, Children: []core.Node{
		hstack(6, turn("pages-prev", "Previous", -1), turn("pages-next", "Next", 1)),
		core.Text{TestID: "pages", Style: t.mono(), ContentFunc: func() string {
			var out []string
			for _, it := range behavior.PageRange(page.Get(), count, 1, 1) {
				switch {
				case it.Ellipsis:
					out = append(out, "…")
				case it.Page == page.Get():
					out = append(out, "["+strconv.Itoa(it.Page)+"]")
				default:
					out = append(out, strconv.Itoa(it.Page))
				}
			}
			return strings.Join(out, " ")
		}},
	}}
}

// queueSave is how long the queue takes to store a new order.
const queueSave = 400 * time.Millisecond

// queueDemo is a queue of jobs reordered by drag and drop, by pointer or by
// Space and the arrows: the target is marked while dragging, and the list
// shows the dropped order at once while it takes queueSave to store.
func queueDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	stored := core.NewSignalFunc(cx, []string{"Build", "Test", "Lint", "Deploy"}, slices.Equal[[]string])
	draft := behavior.NewSettleDraft(cx, behavior.SettleDraftOptions[[]string]{
		Value: stored.Get, Equal: slices.Equal[[]string], Timeout: 2 * time.Second,
	})
	scroll := new(core.Ref)
	dd := behavior.NewDragDrop(cx, behavior.DragDropOptions[string]{
		// A drag held near the list's top or bottom scrolls it (AutoScroll).
		Scroll: scroll,
		OnDrop: func(d behavior.Drop[string]) {
			order := slices.DeleteFunc(slices.Clone(draft.Get()), func(k string) bool { return k == d.From })
			at := slices.Index(order, d.To.Key)
			if d.To.Position == behavior.DropAfter {
				at++
			}
			order = slices.Insert(order, at, d.From)
			draft.Set(order)
			cx.AfterFunc(queueSave, func() { stored.Set(order) })
		},
	})
	return core.View{Style: core.Style{Gap: 6, Width: core.Pt(200)}, Children: []core.Node{
		core.Scroll{Ref: scroll, Style: core.Style{MaxHeight: core.Pt(120)}, Children: []core.Node{core.View{Label: "Queue", Role: core.RoleGroup, Style: t.list(), Children: []core.Node{
			core.Each(draft.Get, func(k string) string { return k }, func(cx *core.Scope, k func() string, _ func() int) core.Node {
				job := k()
				return dd.Bind(cx, core.View{
					TestID: "job-" + job, Label: job, Focusable: always,
					StyleFunc: func() core.Style {
						s := t.row().Merge(core.Style{FocusVisible: t.focusRing()})
						if p := dd.TargetAt(job); p != 0 {
							s.BorderColor = t.Accent()
						}
						return s
					},
					Children: text(job),
				}, behavior.DragItem[string]{Key: job})
			}),
			dd.Keys(),
		}}}},
		core.Text{TestID: "queue-state", Style: t.caption(), ContentFunc: func() string {
			if draft.Settling() {
				return "Saving…"
			}
			return "Saved: " + strings.Join(stored.Get(), ", ")
		}},
	}}
}

// splitterDemo is a pane whose width a handle changes, dragged or moved
// with the arrow keys (Shift for larger steps), kept between 80 and 240.
func splitterDemo(cx *core.Scope) core.Node {
	t := newTheme(cx)
	width := core.NewSignal(cx, 140.0)
	start := 0.0
	clamp := func(w float64) float64 { return min(max(w, 80), 240) }
	m := behavior.NewMove(cx, behavior.MoveOptions{
		Axis:     behavior.AxisHorizontal,
		OnStart:  func(behavior.Reason) { start = width.GetUntracked() },
		OnMove:   func(ev behavior.MoveEvent) { width.Set(clamp(start + float64(ev.Offset.X))) },
		OnCancel: func(behavior.MoveEvent) { width.Set(start) },
	})
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Height: core.Pt(56), Width: core.Pt(300)}, Children: []core.Node{
			core.View{TestID: "split-left", StyleFunc: func() core.Style {
				return t.codeBox().Merge(core.Style{Width: core.Pt(core.Points(width.Get()))})
			}},
			m.Bind(core.View{
				TestID: "splitter", Label: "Resize sidebar", Role: core.RoleAdjustable, Focusable: always,
				Style: core.Style{Width: core.Pt(8), Background: t.Border(), FocusVisible: t.focusRing()},
			}),
			core.View{Style: t.codeBox().Merge(core.Style{FlexGrow: 1})},
			m.Keys(),
		}},
		core.Text{TestID: "split-width", Style: t.caption(), ContentFunc: func() string {
			return fmt.Sprintf("Sidebar %.0f pt", width.Get())
		}},
	}}
}
