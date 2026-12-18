package behavior_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var desktopEnv = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

func TestRovingFocusNavigationAndRTL(t *testing.T) {
	var selected *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		selected = core.NewSignal(cx, "a")
		rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     behavior.AxisHorizontal,
			HomeKeys: true,
		})
		makeTab := func(id, title string, disabled bool) core.Node {
			return rf.Bind(cx, core.View{
				Role:     core.RoleTab,
				Label:    title,
				TestID:   "tab-" + id,
				Disabled: func() bool { return disabled },
				OnPress:  func(core.PressEvent) { selected.Set(id) },
				Children: []core.Node{core.Text{Content: title}},
			}, behavior.RovingItem{
				Current:  func() bool { return selected.Get() == id },
				Activate: func() { selected.Set(id) },
			})
		}
		return core.View{
			Role: core.RoleTabList,
			Children: []core.Node{
				makeTab("a", "Alpha", false),
				makeTab("b", "Beta", true),
				makeTab("c", "Gamma", false),
				makeTab("d", "Delta", false),
				rf.Keys(),
			},
		}
	}, desktopEnv)

	app.Key("tab")
	if !app.Find("id:tab-a").Focused {
		t.Fatal("expected tab-a focused on Tab")
	}
	app.Key("right")
	if !app.Find("id:tab-c").Focused || selected.Get() != "c" {
		t.Fatalf("after right: focused=%v selected=%q, want tab-c / c", app.Find("id:tab-c").Focused, selected.Get())
	}
	app.Key("end")
	if !app.Find("id:tab-d").Focused || selected.Get() != "d" {
		t.Fatalf("after end: focused=%v selected=%q", app.Find("id:tab-d").Focused, selected.Get())
	}
	app.Key("home")
	if !app.Find("id:tab-a").Focused || selected.Get() != "a" {
		t.Fatalf("after home: focused=%v selected=%q", app.Find("id:tab-a").Focused, selected.Get())
	}
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
	app.Key("left")
	if !app.Find("id:tab-c").Focused || selected.Get() != "c" {
		t.Fatalf("in RTL after left: focused=%v selected=%q, want tab-c / c", app.Find("id:tab-c").Focused, selected.Get())
	}
}

func TestFocusRecoveryOnRemovalAndFallback(t *testing.T) {
	var items *core.Signal[[]string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		items = core.NewSignalFunc(cx, []string{"one", "two", "three"}, slices.Equal[[]string])
		fallback := new(core.Ref)
		rec := behavior.NewFocusRecovery(cx, behavior.RecoveryOptions{
			Fallback: func() *core.Ref { return fallback },
		})
		return core.View{
			Children: []core.Node{
				core.View{
					Ref:     fallback,
					Role:    core.RoleButton,
					TestID:  "fallback",
					OnPress: func(core.PressEvent) {},
					Children: []core.Node{
						core.Text{Content: "Add"},
					},
				},
				core.Each(items.Get, func(s string) string { return s }, func(cx *core.Scope, s func() string, _ func() int) core.Node {
					id := s()
					return rec.Bind(cx, core.View{
						Role:    core.RoleButton,
						TestID:  "item-" + id,
						OnPress: func(core.PressEvent) {},
						Children: []core.Node{
							core.Text{Content: id},
						},
					})
				}),
			},
		}
	}, desktopEnv)

	app.Key("tab")
	app.Key("tab")
	app.Key("tab")
	if !app.Find("id:item-two").Focused {
		t.Fatal("expected item-two focused")
	}
	app.Post(func() { items.Set([]string{"one", "three"}) })
	app.Settle()
	if !app.Find("id:item-three").Focused {
		t.Fatal("expected focus to recover to item-three")
	}
	app.Post(func() { items.Set([]string{"one"}) })
	app.Settle()
	if !app.Find("id:item-one").Focused {
		t.Fatal("expected focus to recover to item-one")
	}
	app.Post(func() { items.Set(nil) })
	app.Settle()
	if !app.Find("id:fallback").Focused {
		t.Fatal("expected focus to recover to fallback")
	}
}

func TestTypeaheadCyclingAndTimeout(t *testing.T) {
	labels := []string{"Apple", "Apricot", "Banana", "Blueberry"}
	disabled := func(i int) bool { return i == 1 }
	clock := core.NewManualClock(time.Unix(1000, 0))
	root := core.NewRoot(core.RootOptions{Clock: clock})
	defer root.Dispose()

	ta := behavior.NewTypeahead(root, behavior.TypeaheadOptions{Timeout: 500 * time.Millisecond})
	idx, ok := ta.Match("b", len(labels), func(i int) string { return labels[i] }, disabled, -1)
	if !ok || idx != 2 {
		t.Fatalf("match 'b' = (%d, %v), want (2, true)", idx, ok)
	}
	idx, ok = ta.Match("b", len(labels), func(i int) string { return labels[i] }, disabled, idx)
	if !ok || idx != 3 {
		t.Fatalf("second 'b' = (%d, %v), want (3, true)", idx, ok)
	}
	clock.Advance(600 * time.Millisecond)
	idx, ok = ta.Match("a", len(labels), func(i int) string { return labels[i] }, disabled, 3)
	if !ok || idx != 0 {
		t.Fatalf("match 'a' after timeout = (%d, %v), want (0, true)", idx, ok)
	}
	idx, ok = ta.Match("p", len(labels), func(i int) string { return labels[i] }, disabled, 0)
	if !ok || idx != 0 {
		t.Fatalf("match 'ap' = (%d, %v), want (0, true)", idx, ok)
	}
}

func TestPopupLifecycleAndCancel(t *testing.T) {
	var opened, closed, cancelled int
	var lastReason behavior.Reason
	var pop *behavior.Popup

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		pop = behavior.NewPopup(cx, behavior.PopupOptions{
			OnOpenChange: func(_ bool, r behavior.Reason) { lastReason = r },
			OnOpen:       func() { opened++ },
			OnClose:      func() { closed++ },
			OnCancel:     func() { cancelled++ },
		})
		pop.Lifecycle(cx, pop.Open)
		return core.View{
			Children: []core.Node{
				core.Show{
					When: pop.Open,
					Then: func(*core.Scope) core.Node { return core.Text{Content: "Panel"} },
				},
			},
		}
	})

	app.Post(func() { pop.Set(true, behavior.ReasonTriggerPress) })
	app.Settle()
	if !pop.Open() || opened != 1 || lastReason != behavior.ReasonTriggerPress {
		t.Fatalf("open state=%v opened=%d reason=%v", pop.Open(), opened, lastReason)
	}
	app.Post(func() { pop.Cancel(behavior.ReasonCancel, true) })
	app.Settle()
	if !pop.Open() || cancelled != 1 {
		t.Fatalf("keepOpen cancel should stay open: open=%v cancelled=%d", pop.Open(), cancelled)
	}
	app.Post(func() { pop.Cancel(behavior.ReasonCancel, false) })
	app.Settle()
	if pop.Open() || closed != 1 || cancelled != 2 {
		t.Fatalf("cancel close failed: open=%v closed=%d cancelled=%d", pop.Open(), closed, cancelled)
	}
}

func TestGridFocus2DNavigation(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		grid := behavior.NewGridFocus(cx, behavior.GridOptions{})
		var cells []core.Node
		for r := range 2 {
			for c := range 3 {
				id := string(rune('A' + r*3 + c))
				disabled := r == 0 && c == 1
				cells = append(cells, grid.Bind(cx, core.View{
					Role:     core.RoleCell,
					TestID:   "cell-" + id,
					Disabled: func() bool { return disabled },
					OnPress:  func(core.PressEvent) {},
					Children: []core.Node{core.Text{Content: id}},
				}, behavior.GridCell{Row: r, Col: c}))
			}
		}
		cells = append(cells, grid.Keys())
		return core.View{Role: core.RoleGrid, Children: cells}
	}, desktopEnv)

	app.Key("tab")
	if !app.Find("id:cell-A").Focused {
		t.Fatal("expected cell-A focused")
	}
	app.Key("right")
	if !app.Find("id:cell-C").Focused {
		t.Fatal("expected cell-C focused after right")
	}
	app.Key("down")
	if !app.Find("id:cell-F").Focused {
		t.Fatal("expected cell-F focused after down")
	}
	app.Key("home")
	if !app.Find("id:cell-D").Focused {
		t.Fatal("expected cell-D focused after home")
	}
	app.Key("mod+home")
	if !app.Find("id:cell-A").Focused {
		t.Fatal("expected cell-A focused after mod+home")
	}
}

func TestInputHistoryAndSelection(t *testing.T) {
	h := behavior.NewInputHistory(behavior.HistoryOptions{Max: 3})
	h.Push("first")
	h.Push("second")
	h.Push("second")

	v, ok := h.Prev("drafting")
	if !ok || v != "second" {
		t.Fatalf("Prev 1 = (%q, %v), want (second, true)", v, ok)
	}
	v, ok = h.Prev("ignored")
	if !ok || v != "first" {
		t.Fatalf("Prev 2 = (%q, %v), want (first, true)", v, ok)
	}
	if _, ok := h.Prev("ignored"); ok {
		t.Fatal("Prev past start should return false")
	}
	v, ok = h.Next()
	if !ok || v != "second" {
		t.Fatalf("Next 1 = (%q, %v), want (second, true)", v, ok)
	}
	v, ok = h.Next()
	if !ok || v != "drafting" {
		t.Fatalf("Next 2 = (%q, %v), want (drafting, true)", v, ok)
	}

	root := core.NewRoot(core.RootOptions{})
	defer root.Dispose()
	sel := behavior.NewSelection[string](root, true)
	ordered := []string{"a", "b", "c", "d"}
	sel.Set("b")
	sel.SelectRange(ordered, "d")
	if got := sel.Keys(); !slices.Equal(got, []string{"b", "c", "d"}) {
		t.Fatalf("SelectRange keys = %v, want [b c d]", got)
	}
	sel.Toggle("c")
	if got := sel.Keys(); !slices.Equal(got, []string{"b", "d"}) {
		t.Fatalf("after Toggle(c) = %v, want [b d]", got)
	}
}

func TestRovingFocusFocusRef(t *testing.T) {
	var (
		rf   *behavior.RovingFocus
		refs = map[string]*core.Ref{}
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rf = behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisVertical})
		item := func(id string, disabled bool) core.Node {
			refs[id] = new(core.Ref)
			return rf.Bind(cx, core.View{
				Ref:      refs[id],
				Role:     core.RoleMenuItem,
				TestID:   id,
				Disabled: func() bool { return disabled },
				OnPress:  func(core.PressEvent) {},
				Children: []core.Node{core.Text{Content: id}},
			}, behavior.RovingItem{})
		}
		return core.View{Children: []core.Node{item("a", false), item("b", true), item("c", false), rf.Keys()}}
	}, desktopEnv)

	app.Post(func() {
		if !rf.Focus(refs["c"]) {
			t.Error("Focus(c) = false")
		}
		if rf.Focus(refs["b"]) {
			t.Error("Focus on a disabled item = true")
		}
		if rf.Focus(new(core.Ref)) {
			t.Error("Focus on a foreign ref = true")
		}
	})
	app.Settle()
	if !app.Find("id:c").Focused || rf.Focused() != refs["c"] {
		t.Fatal("Focus did not move focus to c")
	}
	app.Key("up")
	if !app.Find("id:a").Focused {
		t.Fatal("arrow keys did not continue from the focused item")
	}
}
