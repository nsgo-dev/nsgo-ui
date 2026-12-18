package primitive_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var desktopEnv = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

func TestStateUncontrolledControlledAndCancel(t *testing.T) {
	var (
		free, owned, ignored *primitive.State[string]
		list                 *primitive.State[[]string]
		disabled             *core.Signal[bool]
		store                *core.Signal[string]
		veto                 bool
		seen                 []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		store = core.NewSignal(cx, "a")
		free = primitive.NewState(cx, primitive.StateOptions[string]{
			Default:  "a",
			Disabled: disabled.Get,
			OnChange: func(next string, d *primitive.Details) {
				seen = append(seen, next+":"+d.Reason.String())
				if veto {
					d.Cancel()
				}
			},
		})
		owned = primitive.NewState(cx, primitive.StateOptions[string]{
			Value:    store.Get,
			OnChange: func(next string, _ *primitive.Details) { store.Set(next) },
		})
		ignored = primitive.NewState(cx, primitive.StateOptions[string]{
			Value: func() string { return "fixed" },
		})
		list = primitive.NewStateFunc(cx, primitive.StateOptions[[]string]{Default: []string{"x"}}, slices.Equal[[]string])
		return core.View{}
	}, desktopEnv)

	app.Post(func() {
		if free.Controlled() || !owned.Controlled() {
			t.Error("Controlled() mismatch")
		}
		if !free.Set("b", behavior.ReasonSelect) || free.Peek() != "b" || free.LastReason() != behavior.ReasonSelect {
			t.Errorf("uncontrolled Set failed: %q %v", free.Peek(), free.LastReason())
		}
		if free.Set("b", behavior.ReasonSelect) {
			t.Error("Set to the same value should return false")
		}
		veto = true
		if free.Set("c", behavior.ReasonSelect) || free.Peek() != "b" {
			t.Errorf("canceled Set applied: %q", free.Peek())
		}
		veto = false
		disabled.Set(true)
		if free.Set("c", behavior.ReasonSelect) {
			t.Error("disabled state accepted a user change")
		}
		if !free.Set("c", 0) || free.Peek() != "c" || free.LastReason() != behavior.ReasonProgrammatic {
			t.Errorf("programmatic Set while disabled failed: %q", free.Peek())
		}

		if !owned.Set("z", behavior.ReasonSelect) || store.GetUntracked() != "z" || owned.Peek() != "z" {
			t.Errorf("controlled Set failed: store=%q", store.GetUntracked())
		}
		if ignored.Set("other", behavior.ReasonSelect) || ignored.Peek() != "fixed" {
			t.Error("controlled state whose owner ignores changes must report false")
		}
		if !list.Update(func(v []string) []string { return append(slices.Clone(v), "y") }, 0) ||
			!slices.Equal(list.Peek(), []string{"x", "y"}) {
			t.Errorf("NewStateFunc Update = %v", list.Peek())
		}
		if list.Set([]string{"x", "y"}, 0) {
			t.Error("equal slice should not change")
		}
	})
	app.Settle()

	want := []string{"b:select", "c:select", "c:programmatic"}
	if !slices.Equal(seen, want) {
		t.Fatalf("OnChange calls = %v, want %v", seen, want)
	}
}

func TestPartBindMergesWithoutClobbering(t *testing.T) {
	var order []string
	partDisabled, userDisabled := false, false
	ref := new(core.Ref)
	v := primitive.Part{
		Ref:      ref,
		Role:     core.RoleRadio,
		Label:    "Part",
		TestID:   "part",
		Disabled: func() bool { return partDisabled },
		Selected: func() bool { return true },
		OnPress:  func(core.PressEvent) { order = append(order, "part") },
		OnKeyDown: func(core.KeyEvent) bool {
			order = append(order, "partKey")
			return true
		},
		OnFocus: func() { order = append(order, "partFocus") },
	}.Bind(core.View{
		Role:     core.RoleButton,
		Label:    "User",
		Disabled: func() bool { return userDisabled },
		Selected: func() bool { return false },
		OnPress:  func(core.PressEvent) { order = append(order, "user") },
		OnKeyDown: func(ev core.KeyEvent) bool {
			order = append(order, "userKey")
			return ev.Key == "x"
		},
	})

	if v.Ref != ref || v.Role != core.RoleButton || v.Label != "User" || v.TestID != "part" {
		t.Fatalf("defaults merged wrong: ref=%v role=%v label=%q id=%q", v.Ref == ref, v.Role, v.Label, v.TestID)
	}
	if !v.Selected() {
		t.Fatal("part-owned Selected should replace the caller's")
	}
	if v.Disabled() {
		t.Fatal("Disabled should be false while neither side is disabled")
	}
	userDisabled = true
	if !v.Disabled() {
		t.Fatal("caller Disabled should still apply")
	}
	userDisabled, partDisabled = false, true
	if !v.Disabled() {
		t.Fatal("part Disabled should apply")
	}
	v.OnPress(core.PressEvent{})
	v.OnFocus()
	v.OnKeyDown(core.KeyEvent{Key: "x"})
	v.OnKeyDown(core.KeyEvent{Key: "y"})
	want := []string{"part", "user", "partFocus", "userKey", "userKey", "partKey"}
	if !slices.Equal(order, want) {
		t.Fatalf("handler order = %v, want %v", order, want)
	}

	own := new(core.Ref)
	if got := (primitive.Part{Ref: ref}).Bind(core.View{Ref: own}); got.Ref != own {
		t.Fatal("caller Ref should win")
	}
	if primitive.RefOr(own) != own || primitive.RefOr(nil) == nil {
		t.Fatal("RefOr mismatch")
	}
	if blank := (primitive.Part{}).Bind(core.View{}); blank.Disabled != nil || blank.OnPress != nil || blank.OnKeyDown != nil {
		t.Fatal("empty parts should not install handlers")
	}
}

func TestComponentAgentRegistrationProvenanceAndCleanup(t *testing.T) {
	var (
		bridge  *agent.Bridge
		choice  *primitive.Choice
		comp    *primitive.Component
		mounted *core.Signal[bool]
		open    *core.Signal[bool]
		veto    bool
		changes []agent.Change
		sources []agent.ChangeSource
	)
	items := []agent.Item{
		{Value: "low", Label: "Low"},
		{Value: "mid", Label: "Medium"},
		{Value: "off", Label: "Off", Disabled: true},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) { changes = append(changes, c) })
		mounted = core.NewSignal(cx, true)
		open = core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			core.Show{When: mounted.Get, Then: func(cx *core.Scope) core.Node {
				comp = primitive.New(cx, primitive.Spec{Kind: "level", Label: "Level", Role: core.RoleRadioGroup, Closed: true})
				choice = primitive.NewChoice(comp, primitive.NewState(cx, primitive.StateOptions[string]{
					Default: "low",
					OnChange: func(_ string, d *primitive.Details) {
						sources = append(sources, d.Source)
						if veto {
							d.Cancel()
						}
					},
				}), func() []agent.Item { return items })
				comp.SetState(func() map[string]any { return map[string]any{"count": len(items)} })
				comp.Action("reset", func([]any) (any, error) {
					_, err := choice.Select("low", 0)
					return nil, err
				})
				comp.OnReveal(func(target string) bool {
					open.Set(true)
					return true
				})
				return comp.Root(core.View{TestID: "level", Style: core.Style{Height: core.Pt(20)}})
			}},
			core.Func(func(cx *core.Scope) core.Node {
				inner := primitive.New(cx, primitive.Spec{Kind: "panel", Label: "Inner", Visible: open.Get})
				inner.Action("press", func([]any) (any, error) { return nil, nil })
				return core.View{}
			}),
		}}
	}, desktopEnv)

	el := app.Find("id:level")
	if el.Props.Role != core.RoleRadioGroup {
		t.Fatalf("root role = %v", el.Props.Role)
	}

	app.Post(func() {
		if comp.ID() == "" {
			t.Fatal("expected an agent ID with a mounted Bridge")
		}
		snap := bridge.Snapshot()
		if len(snap) != 1 {
			t.Fatalf("snapshot = %+v, want only the visible level", snap)
		}
		c := snap[0]
		if c.Component != "level" || c.Label != "Level" || c.State["value"] != "low" || c.State["count"] != 3 ||
			len(c.Items) != 3 || !slices.Equal(c.Actions, []string{"reset", "setValue"}) {
			t.Fatalf("component = %+v", c)
		}

		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Level", Action: "setValue", Args: []any{"medium"}}})
		if !res.OK || choice.Value() != "mid" || len(res.Changes) != 1 {
			t.Fatalf("setValue by label: %+v", res)
		}
		ch := res.Changes[0]
		if ch.Key != "value" || ch.Before != "low" || ch.After != "mid" || ch.Reason != "imperative" || ch.Source != "agent" {
			t.Fatalf("change = %+v", ch)
		}

		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Level", Action: "setValue", Args: []any{"off"}}}); res.OK {
			t.Fatal("disabled item accepted")
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Level", Action: "setValue", Args: []any{"nope"}}}); res.OK {
			t.Fatal("unknown item accepted")
		}
		veto = true
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Level", Action: "select", Args: []any{"low"}}})
		if res.OK || res.Error == nil || res.Error.Message != primitive.ErrCanceled.Error() || choice.Value() != "mid" {
			t.Fatalf("canceled change: %+v value=%q", res, choice.Value())
		}
		veto = false

		if _, err := choice.Select("low", behavior.ReasonSelect); err != nil {
			t.Fatalf("user select: %v", err)
		}
		if _, err := choice.Select("mid", 0); err != nil {
			t.Fatalf("programmatic select: %v", err)
		}
		if _, err := choice.Select("mid", 0); err != nil {
			t.Fatalf("reselecting the current item should succeed: %v", err)
		}

		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Inner", Action: "press"}})
		if !open.GetUntracked() {
			t.Fatalf("expected OnReveal to open the hidden target: %+v", res)
		}
	})
	app.Settle()

	wantSources := []agent.ChangeSource{agent.SourceAgent, agent.SourceAgent, agent.SourceUser, agent.SourceProgrammatic}
	if !slices.Equal(sources, wantSources) {
		t.Fatalf("sources = %v, want %v", sources, wantSources)
	}
	var observed []string
	for _, c := range changes {
		observed = append(observed, c.Source+":"+c.Reason+":"+c.After.(string))
	}
	wantObserved := []string{"agent:imperative:mid", "user:select:low", "programmatic:programmatic:mid"}
	if !slices.Equal(observed, wantObserved) {
		t.Fatalf("observed = %v, want %v", observed, wantObserved)
	}

	app.Post(func() { mounted.Set(false) })
	app.Settle()
	app.Post(func() {
		for _, c := range bridge.Query(agent.QueryParams{}).Components {
			if c.Component == "level" && (!c.OffPage || len(c.Actions) != 0 || c.Ref != comp.ID()) {
				t.Fatalf("unmounted component should be remembered off page without actions: %+v", c)
			}
		}
	})
	app.Settle()
}

func TestComponentWithoutBridgeIsNoOp(t *testing.T) {
	var (
		comp   *primitive.Component
		choice *primitive.Choice
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		comp = primitive.New(cx, primitive.Spec{Kind: "level", Label: "Level"})
		choice = primitive.NewChoice(comp, primitive.NewState(cx, primitive.StateOptions[string]{Default: "a"}),
			func() []agent.Item { return []agent.Item{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}} })
		return comp.Root(core.View{TestID: "level"})
	}, desktopEnv)

	app.Post(func() {
		if comp.ID() != "" || comp.Ref() == nil {
			t.Fatalf("id=%q ref=%v", comp.ID(), comp.Ref())
		}
		if _, err := choice.Select("B", behavior.ReasonSelect); err != nil || !choice.Is("b") {
			t.Fatalf("select without bridge: %v value=%q", err, choice.Value())
		}
		if _, err := choice.Select("zzz", behavior.ReasonSelect); err == nil || errors.Is(err, primitive.ErrCanceled) {
			t.Fatalf("unknown option error = %v", err)
		}
	})
	app.Settle()
}

func TestOrientationLabelOfAndItemSet(t *testing.T) {
	if primitive.Horizontal.Axis() != behavior.AxisHorizontal || primitive.Vertical.Axis() != behavior.AxisVertical ||
		primitive.Vertical.String() != "vertical" {
		t.Fatal("Orientation mapping mismatch")
	}
	if primitive.LabelOf(core.View{}, "v")() != "v" || primitive.LabelOf(core.View{Label: "L"}, "v")() != "L" ||
		primitive.LabelOf(core.View{Label: "L", LabelFunc: func() string { return "F" }}, "v")() != "F" {
		t.Fatal("LabelOf precedence mismatch")
	}

	var (
		set   *primitive.ItemSet
		shown *core.Signal[bool]
	)
	a, b := new(core.Ref), new(core.Ref)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		set = primitive.NewItemSet(cx)
		shown = core.NewSignal(cx, true)
		return core.View{Children: []core.Node{
			core.View{Ref: a},
			core.Show{When: shown.Get, Then: func(cx *core.Scope) core.Node {
				set.Add(cx, b, "b", nil, func() bool { return true })
				return core.View{Ref: b}
			}},
			core.Func(func(cx *core.Scope) core.Node {
				set.Add(cx, a, "a", func() string { return "A" }, nil)
				return nil
			}),
		}}
	}, desktopEnv)

	app.Post(func() {
		want := []agent.Item{{Value: "a", Label: "A"}, {Value: "b", Label: "b", Disabled: true}}
		if got := set.Items(); !slices.Equal(got, want) || !slices.Equal(set.Values(), []string{"a", "b"}) {
			t.Fatalf("items = %+v", got)
		}
		shown.Set(false)
	})
	app.Settle()
	app.Post(func() {
		if !slices.Equal(set.Values(), []string{"a"}) {
			t.Fatalf("unmounted item kept: %v", set.Values())
		}
	})
	app.Settle()
}

func TestPartBindSelectionStatesAndInput(t *testing.T) {
	v := primitive.Part{
		SelectionItem:   func() bool { return true },
		MultiSelectable: true,
		NoFocus:         true,
		PartStates:      func() core.PartStates { return core.PartStates{Focused: true, Data: []string{"highlighted"}} },
	}.Bind(core.View{
		SelectionItem: func() bool { return false },
		PartStates:    func() core.PartStates { return core.PartStates{Selected: true, Data: []string{"user"}} },
	})
	ps := v.PartStates()
	if !v.SelectionItem() || !v.MultiSelectable || !v.NoFocus || !ps.Focused || !ps.Selected ||
		!slices.Equal(ps.Data, []string{"highlighted", "user"}) {
		t.Fatalf("bound view = %+v states=%+v", v, ps)
	}

	var order []string
	ref := new(core.Ref)
	in := primitive.Part{
		Ref:      ref,
		Role:     core.RoleCombobox,
		Label:    "Part",
		TestID:   "part",
		Disabled: func() bool { return true },
		Expanded: func() bool { return true },
		OnFocus:  func() { order = append(order, "part") },
	}.BindInput(core.Input{
		Label:   "User",
		OnFocus: func() { order = append(order, "user") },
	})
	in.OnFocus()
	if in.Ref != ref || in.Role != core.RoleCombobox || in.Label != "User" || in.TestID != "part" ||
		!in.Disabled() || !in.Expanded() || !slices.Equal(order, []string{"part", "user"}) {
		t.Fatalf("bound input = %+v order=%v", in, order)
	}
}

func TestExposeAsFindItemAndArgStrings(t *testing.T) {
	var (
		bridge  *agent.Bridge
		state   *primitive.State[int]
		changes []agent.Change
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) { changes = append(changes, c) })
		comp := primitive.New(cx, primitive.Spec{Kind: "counter", Label: "Count"})
		state = primitive.NewState(cx, primitive.StateOptions[int]{Default: 1})
		primitive.ExposeAs(comp, "value", state, func(n int) any { return fmt.Sprintf("#%d", n) })
		return comp.Root(core.View{})
	}, desktopEnv)
	app.Post(func() {
		if got := bridge.Snapshot()[0].State["value"]; got != "#1" {
			t.Fatalf("exposed = %v", got)
		}
		state.Set(2, behavior.ReasonSelect)
	})
	app.Settle()
	if len(changes) != 1 || changes[0].Before != "#1" || changes[0].After != "#2" {
		t.Fatalf("changes = %+v", changes)
	}

	items := []agent.Item{{Value: "a", Label: "Alpha"}, {Value: "B", Label: "Beta"}}
	if primitive.FindItem(items, "a") != 0 || primitive.FindItem(items, " beta ") != 1 ||
		primitive.FindItem(items, "b") != 1 || primitive.FindItem(items, "c") != -1 {
		t.Fatal("FindItem mismatch")
	}

	for _, args := range [][]any{{"x", "y"}, {[]any{"x", "y"}}, {[]string{"x", "y"}}} {
		if got, err := primitive.ArgStrings(args, "set"); err != nil || !slices.Equal(got, []string{"x", "y"}) {
			t.Fatalf("ArgStrings(%v) = %v, %v", args, got, err)
		}
	}
	if got, err := primitive.ArgStrings(nil, "set"); err != nil || len(got) != 0 {
		t.Fatalf("ArgStrings(nil) = %v, %v", got, err)
	}
	if _, err := primitive.ArgStrings([]any{"x", 1}, "set"); err == nil {
		t.Fatal("non-string argument accepted")
	}
}
