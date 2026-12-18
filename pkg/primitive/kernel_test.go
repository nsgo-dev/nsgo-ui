package primitive_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// counter is a custom control assembled on primitive: a button whose
// presses and keys count up.
type counter struct {
	sources *[]string
	ctl     *primitive.StateController[int]
	readOnly,
	disabled func() bool
	fwd      bool
	onCommit func(int, *primitive.Details)
}

func (c counter) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{Kind: "counter", Label: "Count", Role: core.RoleButton,
		Disabled: c.disabled, ReadOnly: c.readOnly, FocusableWhenDisabled: c.fwd})
	state := primitive.NewState(cx, primitive.StateOptions[int]{
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: func(_ int, d *primitive.Details) {
			*c.sources = append(*c.sources, d.Reason.String()+":"+d.Source.String())
		},
		OnCommit: c.onCommit,
	})
	c.ctl.Attach(cx, state)
	primitive.Expose(comp, "value", state)
	comp.Action("increment", func([]any) (any, error) {
		if !state.Set(state.Peek()+1, behavior.ReasonImperative) {
			return nil, primitive.Blocked(comp, state, behavior.ReasonImperative)
		}
		return nil, nil
	})
	return primitive.Part{
		Scope: cx,
		OnPress: func(core.PressEvent) {
			state.Set(state.Peek()+1, behavior.ReasonTriggerPress)
		},
		OnKeyDown: func(ev core.KeyEvent) bool {
			if ev.Key == "up" {
				return state.Set(state.Peek()+1, behavior.ReasonStepKey)
			}
			return false
		},
	}.Bind(comp.Root(core.View{TestID: "counter", Label: "Count", Style: core.Style{Height: core.Pt(20)}}))
}

func TestPartReportsEachInputSource(t *testing.T) {
	var (
		bridge  *agent.Bridge
		scope   *core.Scope
		sources []string
		ctl     = primitive.NewStateController[int]()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			counter{sources: &sources, ctl: ctl},
			core.View{TestID: "other", Label: "Other", Style: core.Style{Height: core.Pt(20)}, OnPress: func(core.PressEvent) {}},
		}}
	}, desktopEnv)

	app.Press("id:counter") // a pointer holding no mouse button: a finger
	app.Touch("id:counter", core.Point{X: 4, Y: 4}).Lift()
	app.MouseDown("id:counter", core.MouseButtonLeft)
	app.Press("id:counter")
	app.MouseUp("id:counter", core.MouseButtonLeft)
	app.Focus("id:counter")
	app.Key("enter")
	app.Key("up")
	app.AccessibilityAction("id:counter", core.ActionActivate)
	app.Post(func() {
		if err := ctl.SetValue(100); err != nil {
			t.Errorf("controller SetValue: %v", err)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Count", Action: "increment"}}); !res.OK {
			t.Errorf("agent increment: %+v", res)
		}
		if got := primitive.SourceOf(scope, core.KeyEvent{Key: "a"}); got != agent.SourceKeyboard {
			t.Errorf("SourceOf(KeyEvent) = %v", got)
		}
		if got := primitive.SourceOf(scope, core.MouseEvent{}); got != agent.SourceMouse {
			t.Errorf("SourceOf(MouseEvent) = %v", got)
		}
		if got := primitive.SourceOf(scope, core.TouchEvent{}); got != agent.SourceTouch {
			t.Errorf("SourceOf(TouchEvent) = %v", got)
		}
	})
	app.Settle()
	want := []string{
		"triggerPress:touch", "triggerPress:touch", "triggerPress:mouse",
		"triggerPress:keyboard", "stepKey:keyboard", "triggerPress:virtual",
		"imperative:programmatic", "imperative:agent",
	}
	if !slices.Equal(sources, want) {
		t.Fatalf("sources = %v, want %v", sources, want)
	}
}

func TestIsFocusFromKeyboard(t *testing.T) {
	var (
		scope   *core.Scope
		sources []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		return counter{sources: &sources}
	}, desktopEnv)
	check := func(want bool, when string) {
		t.Helper()
		app.Post(func() {
			if got := primitive.IsFocusFromKeyboard(scope); got != want {
				t.Errorf("%s: IsFocusFromKeyboard = %v, want %v", when, got, want)
			}
		})
		app.Settle()
	}
	check(true, "before any input")
	app.Press("id:counter")
	check(false, "after a pointer press")
	app.Focus("id:counter")
	app.Key("up")
	check(true, "after a key")
	app.MouseDown("id:counter", core.MouseButtonLeft)
	check(false, "while a mouse button is held")
	app.MouseUp("id:counter", core.MouseButtonLeft)
}

func TestStateCommitsOncePerInteraction(t *testing.T) {
	var (
		bridge   *agent.Bridge
		state    *primitive.State[int]
		commits  []string
		observed []string
		live     []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) {
			observed = append(observed, c.Reason+":"+toString(c.Before)+">"+toString(c.After))
		})
		bridge.ObserveWith(agent.ObserveOptions{Live: true}, func(c agent.Change) {
			if c.Live {
				live = append(live, toString(c.After))
			}
		})
		comp := primitive.New(cx, primitive.Spec{Kind: "level", Label: "Level"})
		state = primitive.NewState(cx, primitive.StateOptions[int]{
			OnCommit: func(v int, d *primitive.Details) {
				d.Cancel()
				if d.Canceled() || d.Cancelable() {
					t.Error("a commit cannot be canceled")
				}
				commits = append(commits, d.Reason.String()+":"+toString(v))
			},
		})
		primitive.Expose(comp, "value", state)
		return comp.Root(core.View{})
	}, desktopEnv)
	app.Post(func() {
		state.Set(1, behavior.ReasonItemPress)
		state.Begin()
		if !state.Interacting() {
			t.Error("Begin should start an interaction")
		}
		state.Set(2, behavior.ReasonIncrementPress)
		state.Set(3, behavior.ReasonIncrementPress)
		state.Begin() // already interacting
		if !state.Commit(behavior.ReasonIncrementPress) {
			t.Error("Commit should report the interaction's value")
		}
		state.Begin()
		state.Set(4, behavior.ReasonDrag)
		state.Set(3, behavior.ReasonDrag)
		if state.Commit(behavior.ReasonDrag) {
			t.Error("an interaction back where it started commits nothing")
		}
		if state.Commit(behavior.ReasonDrag) {
			t.Error("Commit outside an interaction commits nothing")
		}
	})
	app.Settle()
	if want := []string{"itemPress:1", "incrementPress:3"}; !slices.Equal(commits, want) {
		t.Fatalf("commits = %v, want %v", commits, want)
	}
	if want := []string{"itemPress:0>1", "incrementPress:1>3"}; !slices.Equal(observed, want) {
		t.Fatalf("observed = %v, want %v", observed, want)
	}
	if want := []string{"2", "3", "4", "3"}; !slices.Equal(live, want) {
		t.Fatalf("live = %v, want %v", live, want)
	}
}

func toString(v any) string {
	switch x := v.(type) {
	case int:
		return string(rune('0' + x))
	case nil:
		return "-"
	}
	return "?"
}

func TestDispatchCancels(t *testing.T) {
	var scope *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { scope = cx; return core.View{} }, desktopEnv)
	app.Post(func() {
		if !primitive.Dispatch(scope, behavior.ReasonItemPress, nil) {
			t.Error("a nil callback lets the action go on")
		}
		var got *primitive.Details
		if primitive.Dispatch(scope, behavior.ReasonClosePress, func(d *primitive.Details) { got = d; d.Cancel() }) {
			t.Error("a canceled action must report false")
		}
		if got.Reason != behavior.ReasonClosePress || !got.Cancelable() || !got.IsDismissal() {
			t.Errorf("details = %+v", got)
		}
		agent.WithSource(scope, agent.SourceAgent, func() {
			if !primitive.Dispatch(scope, behavior.ReasonItemPress, func(d *primitive.Details) {
				if d.Source != agent.SourceAgent {
					t.Errorf("source = %v", d.Source)
				}
			}) {
				t.Error("an uncanceled action must report true")
			}
		})
	})
	app.Settle()
}

func TestStateControllerBeforeDuringAndAfterMount(t *testing.T) {
	ctl := primitive.NewStateController[int]()
	if ctl.Mounted() || ctl.Value() != 0 || !errors.Is(ctl.SetValue(1), primitive.ErrNotMounted) {
		t.Fatal("an unmounted controller reads zero values and refuses writes")
	}
	var nilCtl *primitive.StateController[int]
	if nilCtl.Mounted() || nilCtl.Value() != 0 || !errors.Is(nilCtl.SetValue(1), primitive.ErrNotMounted) {
		t.Fatal("a nil controller behaves as an unmounted one")
	}
	var (
		mounted *core.Signal[bool]
		veto    bool
		seen    []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		mounted = core.NewSignal(cx, true)
		return core.Show{When: mounted.Get, Then: func(cx *core.Scope) core.Node {
			s := primitive.NewState(cx, primitive.StateOptions[int]{
				Default: 5,
				OnChange: func(v int, d *primitive.Details) {
					seen = append(seen, d.Reason.String()+":"+d.Source.String())
					if veto {
						d.Cancel()
					}
				},
			})
			ctl.Attach(cx, s)
			return core.View{}
		}}
	}, desktopEnv)
	app.Post(func() {
		if !ctl.Mounted() || ctl.Value() != 5 {
			t.Errorf("mounted controller: %v %d", ctl.Mounted(), ctl.Value())
		}
		if err := ctl.SetValue(6); err != nil || ctl.Value() != 6 {
			t.Errorf("SetValue: %v %d", err, ctl.Value())
		}
		if err := ctl.SetValue(6); err != nil {
			t.Errorf("setting the current value: %v", err)
		}
		veto = true
		if err := ctl.SetValue(7); !errors.Is(err, primitive.ErrCanceled) || ctl.Value() != 6 {
			t.Errorf("canceled SetValue: %v %d", err, ctl.Value())
		}
		mounted.Set(false)
	})
	app.Settle()
	if ctl.Mounted() || ctl.Value() != 0 {
		t.Fatal("the controller detaches as its component unmounts")
	}
	if want := []string{"imperative:programmatic", "imperative:programmatic"}; !slices.Equal(seen, want) {
		t.Fatalf("seen = %v, want %v", seen, want)
	}
}

func TestReadOnlyBlocksPeopleAndAgentsButNotTheApp(t *testing.T) {
	var (
		bridge  *agent.Bridge
		sources []string
		ctl     = primitive.NewStateController[int]()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return counter{sources: &sources, ctl: ctl, readOnly: func() bool { return true }}
	}, desktopEnv)
	app.Press("id:counter")
	app.Focus("id:counter")
	app.Key("up")
	if !app.Find("id:counter").Focused {
		t.Fatal("a read-only control stays focusable")
	}
	app.Post(func() {
		snap := bridge.Snapshot()
		if len(snap) != 1 || snap[0].State["readOnly"] != true {
			t.Errorf("snapshot = %+v", snap)
		}
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Count", Action: "increment"}})
		if res.OK || res.Error == nil || res.Error.Message != `counter "Count" is read-only` {
			t.Errorf("agent on read-only: %+v", res)
		}
		if err := ctl.SetValue(3); err != nil || ctl.Value() != 3 {
			t.Errorf("the app writes a read-only value: %v %d", err, ctl.Value())
		}
	})
	app.Settle()
	if want := []string{"imperative:programmatic"}; !slices.Equal(sources, want) {
		t.Fatalf("sources = %v, want %v", sources, want)
	}
}

func TestFocusableWhenDisabledKeepsTabStop(t *testing.T) {
	var sources []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			core.View{TestID: "before", Label: "Before", Style: core.Style{Height: core.Pt(20)}, OnPress: func(core.PressEvent) {}},
			counter{sources: &sources, disabled: func() bool { return true }, fwd: true},
		}}
	}, desktopEnv)
	app.Focus("id:before")
	app.Key("tab")
	if el := app.Find("id:counter"); !el.Focused || el.Props.Disabled {
		t.Fatalf("focusable disabled control: focused=%v props=%+v", el.Focused, el.Props)
	}
	app.Key("enter")
	app.Key("up")
	app.Press("id:counter")
	if len(sources) != 0 {
		t.Fatalf("a disabled control changed: %v", sources)
	}
}

func TestPartReadOnlyAndFocusableWhenDisabledStates(t *testing.T) {
	on := func() bool { return true }
	pressed := 0
	v := primitive.Part{ReadOnly: on, Disabled: on, FocusableWhenDisabled: true}.Bind(core.View{
		OnPress: func(core.PressEvent) { pressed++ },
	})
	ps := v.PartStates()
	if !slices.Contains(ps.Data, "readonly") || !ps.Disabled {
		t.Fatalf("states = %+v", ps)
	}
	if v.Disabled != nil || v.Focusable == nil || !v.Focusable() {
		t.Fatal("a part focusable when disabled stays a Tab stop")
	}
	v.OnPress(core.PressEvent{})
	if pressed != 0 {
		t.Fatal("a disabled part ignores presses")
	}
	if plain := (primitive.Part{Disabled: on}).Bind(core.View{}); plain.Disabled == nil || plain.Focusable != nil {
		t.Fatal("without FocusableWhenDisabled the platform disables the part")
	}
	in := primitive.Part{ReadOnly: on}.BindInput(core.Input{})
	if in.ReadonlyFunc == nil || !in.ReadonlyFunc() {
		t.Fatal("a read-only part makes its input read-only")
	}
}
