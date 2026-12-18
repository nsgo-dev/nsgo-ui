package primitive_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// saver is a custom control assembled on primitive: a Save button whose
// action finishes when the test calls the done it holds.
type saver struct {
	opts primitive.ActionOptions
	h    *saveHarness
}

type saveHarness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	scope   *core.Scope
	action  *primitive.Action
	view    core.View
	done    []func(error)
	starts  []string
	results []string
}

func (s saver) Render(cx *core.Scope) core.Node {
	h := s.h
	comp := primitive.New(cx, primitive.Spec{Kind: "saver", Label: "Save", Role: core.RoleButton})
	if s.opts.Run == nil {
		s.opts.Run = func(d *primitive.Details, done func(error)) {
			h.starts = append(h.starts, d.Reason.String()+":"+d.Source.String())
			h.done = append(h.done, done)
		}
	}
	act := primitive.NewAction(cx, s.opts)
	h.action = act
	then := func(_ *primitive.Details, err error) {
		h.results = append(h.results, errText(err))
	}
	comp.SetState(func() map[string]any { return act.State(map[string]any{}) })
	comp.Action("press", func([]any) (any, error) { return act.Agent(behavior.ReasonTriggerPress, then) })
	h.view = act.Bind(primitive.Part{
		Scope:   cx,
		OnPress: func(core.PressEvent) { act.Start(behavior.ReasonTriggerPress, then) },
	}.Bind(comp.Root(core.View{TestID: "save", Style: core.Style{Width: core.Pt(60), Height: core.Pt(20)}})))
	return h.view
}

func errText(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

func startSaver(t *testing.T, opts primitive.ActionOptions) *saveHarness {
	h := &saveHarness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.scope = cx
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			saver{opts: opts, h: h},
			core.View{TestID: "other", Label: "Other", Style: core.Style{Height: core.Pt(20)}, OnPress: func(core.PressEvent) {}},
		}}
	}, contract.Desktop)
	return h
}

// finish calls the done of the action the test holds, i, from another
// goroutine as background work does.
func (h *saveHarness) finish(i int, err error) {
	ch := make(chan struct{})
	go func() {
		h.done[i](err)
		close(ch)
	}()
	<-ch
	h.app.Settle()
}

func (h *saveHarness) snapshot(t *testing.T) map[string]any {
	t.Helper()
	var st map[string]any
	h.app.Post(func() {
		for _, c := range h.bridge.Snapshot() {
			if c.Component == "saver" {
				st = c.State
			}
		}
	})
	h.app.Settle()
	return st
}

func (h *saveHarness) data(t *testing.T) []string {
	t.Helper()
	var data []string
	h.app.Post(func() { data = h.view.PartStates().Data })
	h.app.Settle()
	return data
}

func TestActionHoldsPendingIgnoresPressesAndStaysFocusable(t *testing.T) {
	h := startSaver(t, primitive.ActionOptions{})
	app := h.app

	app.Press("id:save") // a finger
	if len(h.starts) != 1 || !app.Find("id:save").Props.Busy {
		t.Fatalf("starts = %v busy = %v", h.starts, app.Find("id:save").Props.Busy)
	}
	if got := h.data(t); !slices.Equal(got, []string{"pending"}) {
		t.Fatalf("data states = %v", got)
	}
	if st := h.snapshot(t); st["pending"] != true {
		t.Fatalf("agent state = %v", st)
	}

	// Presses of any device are ignored while pending; the part keeps focus.
	app.Press("id:save")
	app.Focus("id:save")
	app.Key("enter")
	app.AccessibilityAction("id:save", core.ActionActivate)
	if len(h.starts) != 1 {
		t.Fatalf("a pending part started again: %v", h.starts)
	}
	if !app.Find("id:save").Focused {
		t.Fatal("the pending part lost focus")
	}

	h.finish(0, nil)
	if app.Find("id:save").Props.Busy || len(h.data(t)) != 0 || len(h.snapshot(t)) != 0 {
		t.Fatalf("the finished part is still pending: busy=%v data=%v state=%v", app.Find("id:save").Props.Busy, h.data(t), h.snapshot(t))
	}

	// The keyboard, a mouse and assistive technology each start it now.
	app.Key("enter")
	h.finish(1, nil)
	app.MouseDown("id:save", core.MouseButtonLeft)
	app.Press("id:save")
	app.MouseUp("id:save", core.MouseButtonLeft)
	h.finish(2, nil)
	app.AccessibilityAction("id:save", core.ActionActivate)
	h.finish(3, nil)
	want := []string{"triggerPress:touch", "triggerPress:keyboard", "triggerPress:mouse", "triggerPress:virtual"}
	if !slices.Equal(h.starts, want) {
		t.Fatalf("starts = %v, want %v", h.starts, want)
	}
	if want := []string{"ok", "ok", "ok", "ok"}; !slices.Equal(h.results, want) {
		t.Fatalf("results = %v", h.results)
	}
}

func TestActionAnnouncesAfterASecond(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts primitive.ActionOptions
		want []string
	}{
		{"default", primitive.ActionOptions{}, []string{"Loading"}},
		{"custom", primitive.ActionOptions{PendingAnnouncement: "Saving"}, []string{"Saving"}},
		{"silent", primitive.ActionOptions{NoPendingAnnouncement: true}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := startSaver(t, tc.opts)
			app := h.app
			app.Press("id:save")
			app.Advance(900 * time.Millisecond)
			if len(app.Announced) != 0 {
				t.Fatalf("announced early: %v", app.Announced)
			}
			app.Advance(200 * time.Millisecond)
			if !slices.Equal(app.Announced, tc.want) {
				t.Fatalf("announced = %v, want %v", app.Announced, tc.want)
			}
			h.finish(0, nil)

			// A quick action says nothing.
			app.Announced = nil
			app.Press("id:save")
			h.finish(1, nil)
			app.Advance(2 * time.Second)
			if len(app.Announced) != 0 {
				t.Fatalf("a quick action announced %v", app.Announced)
			}
		})
	}
}

func TestActionFailureSetsErrorUntilNextPress(t *testing.T) {
	h := startSaver(t, primitive.ActionOptions{})
	app := h.app
	app.Press("id:save")
	h.finish(0, errors.New("disk full"))
	if st := h.snapshot(t); st["error"] != "disk full" || st["pending"] != nil {
		t.Fatalf("agent state = %v", st)
	}
	if got := h.data(t); !slices.Equal(got, []string{"error"}) {
		t.Fatalf("data states = %v", got)
	}
	var errNow error
	app.Post(func() { errNow = h.action.Error() })
	app.Settle()
	if errNow == nil || errNow.Error() != "disk full" {
		t.Fatalf("Error() = %v", errNow)
	}

	app.Press("id:save")
	if st := h.snapshot(t); st["error"] != nil || st["pending"] != true {
		t.Fatalf("the next press kept the error: %v", st)
	}
	h.finish(1, nil)
	if want := []string{"disk full", "ok"}; !slices.Equal(h.results, want) {
		t.Fatalf("results = %v", h.results)
	}

	// Clear drops the error state.
	app.Press("id:save")
	h.finish(2, errors.New("again"))
	app.Post(func() { h.action.Clear() })
	app.Settle()
	if st := h.snapshot(t); len(st) != 0 {
		t.Fatalf("state after Clear = %v", st)
	}
}

func TestActionFinishingAtOnceAndGo(t *testing.T) {
	calls := 0
	h := startSaver(t, primitive.ActionOptions{Run: func(_ *primitive.Details, done func(error)) {
		calls++
		done(nil)
		done(errors.New("ignored")) // only the first call counts
	}})
	h.app.Press("id:save")
	if calls != 1 || h.app.Find("id:save").Props.Busy || !slices.Equal(h.results, []string{"ok"}) {
		t.Fatalf("calls=%d busy=%v results=%v", calls, h.app.Find("id:save").Props.Busy, h.results)
	}

	ran := make(chan struct{})
	g := startSaver(t, primitive.ActionOptions{Run: primitive.Go(func() error {
		<-ran
		return errors.New("offline")
	})})
	g.app.Press("id:save")
	if !g.app.Find("id:save").Props.Busy {
		t.Fatal("a Go action is not pending while it runs")
	}
	close(ran)
	g.app.WaitUntil(time.Second, func() bool { return len(g.results) == 1 })
	if g.results[0] != "offline" {
		t.Fatalf("results = %v", g.results)
	}
}

func TestAgentActWaitsForAsyncActions(t *testing.T) {
	h := startSaver(t, primitive.ActionOptions{})
	app := h.app

	// Act cannot wait on the graph goroutine: it reports the step pending.
	var res agent.ActResult
	app.Post(func() { res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}}) })
	app.Settle()
	if res.OK || res.Error.Code != "pending" {
		t.Fatalf("Act = %+v", res)
	}
	if st := h.snapshot(t); st["pending"] != true {
		t.Fatalf("agent state = %v", st)
	}
	// A press while pending fails.
	app.Post(func() { res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}}) })
	app.Settle()
	if res.OK || res.Error.Code != "failed" {
		t.Fatalf("Act while pending = %+v", res)
	}
	h.finish(0, nil)

	// ActAsync waits for the action before the next step.
	var got *agent.ActResult
	app.Post(func() {
		h.bridge.ActAsync(context.Background(), []agent.Step{
			{Ref: "Save", Action: "press"},
			{Ref: "Save", Action: "press"},
		}, func(r agent.ActResult) { got = &r })
	})
	app.Settle()
	if got != nil || len(h.starts) != 2 {
		t.Fatalf("ActAsync finished before the action: %+v starts=%v", got, h.starts)
	}
	h.finish(1, nil)
	if got != nil || len(h.starts) != 3 {
		t.Fatalf("ActAsync did not go on to the next step: %+v starts=%v", got, h.starts)
	}
	h.finish(2, errors.New("rejected"))
	if got == nil || got.OK || got.Error.Code != "failed" || got.Error.Message != "rejected" || got.Error.Step != 1 {
		t.Fatalf("ActAsync = %+v", got)
	}
	if want := "triggerPress:agent"; h.starts[1] != want || h.starts[2] != want {
		t.Fatalf("agent starts = %v", h.starts)
	}
	if st := h.snapshot(t); st["error"] != "rejected" {
		t.Fatalf("agent state after the failure = %v", st)
	}

	// A canceled context stops the wait; the action goes on.
	ctx, cancel := context.WithCancel(context.Background())
	got = nil
	app.Post(func() {
		h.bridge.ActAsync(ctx, []agent.Step{{Ref: "Save", Action: "press"}}, func(r agent.ActResult) { got = &r })
	})
	app.Settle()
	cancel()
	app.WaitUntil(time.Second, func() bool { return got != nil })
	if got.OK || got.Error.Code != "canceled" {
		t.Fatalf("canceled ActAsync = %+v", got)
	}
	if st := h.snapshot(t); st["pending"] != true {
		t.Fatalf("the action stopped with the wait: %v", st)
	}
	h.finish(3, nil)

	// Act reports an action that finished at once as Act always did.
	s := startSaver(t, primitive.ActionOptions{Run: func(_ *primitive.Details, done func(error)) { done(errors.New("nope")) }})
	s.app.Post(func() { res = s.bridge.Act(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}}) })
	s.app.Settle()
	if res.OK || res.Error.Code != "failed" || res.Error.Message != "nope" {
		t.Fatalf("Act of a failing action = %+v", res)
	}
}

func TestActionUnmountingEndsTheAgentWait(t *testing.T) {
	h := &saveHarness{}
	shown := (*core.Signal[bool])(nil)
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		shown = core.NewSignal(cx, true)
		return core.Show{When: shown.Get, Then: func(*core.Scope) core.Node { return saver{h: h} }}
	}, contract.Desktop)
	var got *agent.ActResult
	h.app.Post(func() {
		h.bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}}, func(r agent.ActResult) { got = &r })
	})
	h.app.Settle()
	h.app.Post(func() { shown.Set(false) })
	h.app.Settle()
	if got == nil || got.OK || got.Error.Message != primitive.ErrNotMounted.Error() {
		t.Fatalf("ActAsync after unmount = %+v", got)
	}
	h.finish(0, nil) // a late done does nothing
	if len(h.results) != 0 {
		t.Fatalf("an unmounted action finished: %v", h.results)
	}
}
