package toast_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/toast"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type harness struct {
	app       *nsgotest.App
	bridge    *agent.Bridge
	m         *toast.Manager
	mounted   *core.Signal[bool]
	dismissed []string
	undone    int
}

func start(t *testing.T, toaster toast.Toaster) *harness {
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		h.m = toast.NewManager(cx)
		h.mounted = core.NewSignal(cx, true)
		toaster.Manager = h.m
		toaster.View.TestID = "region"
		toaster.Toast = func(cx *core.Scope, msg func() toast.Message) core.Node {
			id := msg().ID
			return toast.Toast{View: core.View{TestID: id, Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{
				toast.Title{View: core.View{TestID: id + "-title"}},
				toast.Description{View: core.View{TestID: id + "-desc"}},
				toast.Action{View: core.View{TestID: id + "-action"}},
				toast.Cancel{View: core.View{TestID: id + "-cancel"}},
				toast.Close{View: core.View{TestID: id + "-close", Children: []core.Node{core.Text{Content: "×"}}}},
			}}}
		}
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			core.View{TestID: "page", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, OnMouseEnter: func(core.MouseEvent) {},
				Children: []core.Node{core.Text{Content: "Page"}}},
			core.Show{When: h.mounted.Get, Then: func(*core.Scope) core.Node { return toaster }},
		}}
	}, contract.Desktop)
	return h
}

func (h *harness) add(msg toast.Message) string {
	var id string
	msg.OnDismiss = func(r behavior.Reason) { h.dismissed = append(h.dismissed, id+":"+r.String()) }
	h.app.Post(func() { id = h.m.Add(msg) })
	h.app.Settle()
	return id
}

func (h *harness) shown(id string) bool { return h.app.Exists("id:" + id) }

func TestToastShowsAndTimesOut(t *testing.T) {
	h := start(t, toast.Toaster{})
	app := h.app
	id := h.add(toast.Message{Title: "Saved", Description: "All changes saved."})
	if !h.shown(id) {
		t.Fatal("toast is not shown")
	}
	el := app.Find("id:" + id)
	if el.Props.Role != core.RoleStatus || el.Props.Label != "Saved" || el.Props.Description != "All changes saved." {
		t.Fatalf("toast props = %+v", el.Props)
	}
	if app.Find("id:region").Props.Role != core.RoleRegion || app.Find("id:region").Props.Label != "Notifications" {
		t.Fatalf("region props = %+v", app.Find("id:region").Props)
	}
	if h.shown(id + "-action") {
		t.Fatal("action shown for a toast without one")
	}
	app.Advance(5*time.Second - time.Millisecond)
	if !h.shown(id) {
		t.Fatal("toast closed before its duration")
	}
	app.Advance(time.Millisecond)
	if h.shown(id) {
		t.Fatal("toast did not close after its duration")
	}
	if want := []string{id + ":timeout"}; !slices.Equal(h.dismissed, want) {
		t.Fatalf("dismissed = %v, want %v", h.dismissed, want)
	}
}

func TestToastTimersPauseOnHoverAndFocus(t *testing.T) {
	h := start(t, toast.Toaster{Duration: 4 * time.Second})
	app := h.app
	id := h.add(toast.Message{Title: "Saved"})
	app.Advance(3 * time.Second)
	app.Hover("id:" + id)
	app.Advance(10 * time.Second)
	if !h.shown(id) {
		t.Fatal("toast closed while the pointer was on it")
	}
	app.Hover("id:page")
	app.Advance(999 * time.Millisecond)
	if !h.shown(id) {
		t.Fatal("pausing did not keep the time left")
	}

	// The shortcut moves focus to the toast, which pauses it too.
	app.Key("f6")
	if !app.Find("id:" + id).Focused {
		t.Fatal("F6 did not focus the newest toast")
	}
	app.Advance(10 * time.Second)
	if !h.shown(id) {
		t.Fatal("toast closed while focus was in the region")
	}
	app.Focus("id:page")
	app.Advance(time.Millisecond)
	if h.shown(id) {
		t.Fatal("toast did not close once focus left")
	}
}

func TestToastLimitQueuesOlderToasts(t *testing.T) {
	h := start(t, toast.Toaster{Limit: 2, Duration: time.Second})
	app := h.app
	a := h.add(toast.Message{Title: "A"})
	app.Advance(500 * time.Millisecond)
	b := h.add(toast.Message{Title: "B"})
	c := h.add(toast.Message{Title: "C"})
	if h.shown(a) || !h.shown(b) || !h.shown(c) {
		t.Fatalf("shown a=%v b=%v c=%v, want the newest two", h.shown(a), h.shown(b), h.shown(c))
	}
	app.Post(func() { h.m.Dismiss(c) })
	app.Settle()
	if !h.shown(a) {
		t.Fatal("a queued toast did not show once room freed")
	}
	// A kept the 500ms it had left while it waited.
	app.Advance(499 * time.Millisecond)
	if !h.shown(a) {
		t.Fatal("the queued toast lost its time")
	}
	app.Advance(time.Millisecond)
	if h.shown(a) || !h.shown(b) {
		t.Fatalf("after a's time: a=%v b=%v", h.shown(a), h.shown(b))
	}
	app.Advance(500 * time.Millisecond)
	if h.shown(b) {
		t.Fatal("b did not close after its time")
	}
	want := []string{c + ":imperative", a + ":timeout", b + ":timeout"}
	if got := h.dismissed; !slices.Equal(got, want) {
		t.Fatalf("dismissed = %v, want %v", h.dismissed, want)
	}
}

func TestToastUpdateRestartsTimer(t *testing.T) {
	h := start(t, toast.Toaster{Duration: time.Second})
	app := h.app
	id := h.add(toast.Message{Title: "Uploading"})
	app.Advance(900 * time.Millisecond)
	app.Post(func() {
		if !h.m.Update(id, toast.Message{Title: "Uploaded", Duration: 2 * time.Second}) {
			t.Error("Update did not find the toast")
		}
	})
	app.Settle()
	if got := app.Find("id:" + id + "-title").Props.Label; got != "" && got != "Uploaded" {
		t.Fatalf("title label = %q", got)
	}
	if app.Find("id:"+id).Props.Label != "Uploaded" {
		t.Fatalf("toast label = %q after the update", app.Find("id:"+id).Props.Label)
	}
	app.Advance(1999 * time.Millisecond)
	if !h.shown(id) {
		t.Fatal("update did not restart the timer")
	}
	app.Advance(time.Millisecond)
	if h.shown(id) {
		t.Fatal("updated toast did not close after its duration")
	}
}

func TestToastPersistentAndUnmountStopsTimers(t *testing.T) {
	h := start(t, toast.Toaster{Duration: time.Second})
	app := h.app
	keep := h.add(toast.Message{Title: "Offline", Duration: -1})
	gone := h.add(toast.Message{Title: "Saved"})
	app.Post(func() { h.mounted.Set(false) })
	app.Settle()
	app.Advance(time.Minute)
	if len(h.dismissed) != 0 {
		t.Fatalf("timers ran after the toaster unmounted: %v", h.dismissed)
	}
	app.Post(func() { h.mounted.Set(true) })
	app.Settle()
	app.Advance(time.Second)
	if !h.shown(keep) || h.shown(gone) {
		t.Fatalf("after remount: keep=%v gone=%v", h.shown(keep), h.shown(gone))
	}
}

func TestToastActionAndClose(t *testing.T) {
	h := start(t, toast.Toaster{})
	app := h.app
	id := h.add(toast.Message{Title: "Deleted", Action: &toast.MessageAction{Label: "Undo", OnPress: func() { h.undone++ }}})
	action := app.Find("id:" + id + "-action")
	if action.Props.Role != core.RoleButton || action.Props.Label != "Undo" {
		t.Fatalf("action props = %+v", action.Props)
	}
	app.Press("id:" + id + "-action")
	if h.undone != 1 || h.shown(id) {
		t.Fatalf("action: undone=%d shown=%v", h.undone, h.shown(id))
	}
	other := h.add(toast.Message{Title: "Saved"})
	if app.Find("id:"+other+"-close").Props.Label != "Dismiss" {
		t.Fatal("Close is not named Dismiss")
	}
	app.Press("id:" + other + "-close")
	if h.shown(other) {
		t.Fatal("Close did not dismiss the toast")
	}
	want := []string{id + ":select", other + ":closePress"}
	if !slices.Equal(h.dismissed, want) {
		t.Fatalf("dismissed = %v, want %v", h.dismissed, want)
	}
}

func TestToastRegionPattern(t *testing.T) {
	h := start(t, toast.Toaster{})
	first := h.add(toast.Message{Title: "Saved"})
	second := h.add(toast.Message{Title: "Moved", Description: "To Archive"})
	contract.CheckPattern(t, h.app, contract.PatternToastRegion, contract.PatternOptions{
		Selector: "id:region", Items: []string{"id:" + first, "id:" + second},
	})
	if len(h.dismissed) != 0 {
		t.Fatalf("dismissed = %v", h.dismissed)
	}
}

func TestToastAgents(t *testing.T) {
	h := start(t, toast.Toaster{Label: "Alerts"})
	app := h.app
	del := h.add(toast.Message{Title: "Deleted", Description: "3 files", Action: &toast.MessageAction{Label: "Undo", OnPress: func() { h.undone++ }}})
	saved := h.add(toast.Message{Title: "Saved"})
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Alerts", "Deleted", "Saved"},
		Components: []contract.ComponentCheck{
			{Ref: "Alerts", Kind: "toaster", State: map[string]any{"count": 2}, Items: []string{del, saved},
				Actions: []string{"act", "clear", "dismiss"}},
			{Ref: "Deleted", Kind: "toast", State: map[string]any{"description": "3 files", "action": "Undo"},
				Actions: []string{"act", "cancel", "dismiss"}},
		},
	})
	app.Post(func() {
		res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Alerts", Action: "act", Args: []any{"Deleted"}}})
		if !res.OK {
			t.Fatalf("act: %+v", res)
		}
		res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Saved", Action: "dismiss"}})
		if !res.OK {
			t.Fatalf("dismiss: %+v", res)
		}
	})
	app.Settle()
	if h.undone != 1 || h.shown(del) || h.shown(saved) {
		t.Fatalf("undone=%d del=%v saved=%v", h.undone, h.shown(del), h.shown(saved))
	}
	h.add(toast.Message{Title: "A"})
	h.add(toast.Message{Title: "B"})
	app.Post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Alerts", Action: "clear"}}); !res.OK {
			t.Fatalf("clear: %+v", res)
		}
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Alerts", Action: "dismiss", Args: []any{"nope"}}}); res.OK {
			t.Fatal("dismissing an unknown toast succeeded")
		}
	})
	app.Settle()
	if n := len(app.Query("role:status")); n != 0 {
		t.Fatalf("%d toasts left after clear", n)
	}
}

func TestToastSwipeToDismiss(t *testing.T) {
	h := start(t, toast.Toaster{Duration: 4 * time.Second})
	app := h.app
	id := h.add(toast.Message{Title: "Saved"})
	// A swipe toward the start edge snaps back.
	app.Drag("id:"+id, core.Point{X: -80})
	if !h.shown(id) {
		t.Fatal("swipe toward the start edge dismissed the toast")
	}
	// The timer holds while a swipe lasts.
	app.Advance(3 * time.Second)
	f := app.Touch("id:"+id, core.Point{X: 20, Y: 10})
	f.Move(core.Point{X: 35, Y: 10})
	f.Move(core.Point{X: 40, Y: 10})
	app.Advance(5 * time.Second)
	if !h.shown(id) {
		t.Fatal("toast timed out during a swipe")
	}
	f.Hold(200 * time.Millisecond)
	f.Lift()
	if !h.shown(id) {
		t.Fatal("short slow swipe dismissed the toast")
	}
	app.Drag("id:"+id, core.Point{X: 80})
	if h.shown(id) {
		t.Fatal("swipe toward the end edge did not dismiss the toast")
	}
	if want := []string{id + ":swipe"}; !slices.Equal(h.dismissed, want) {
		t.Fatalf("dismissed = %v, want %v", h.dismissed, want)
	}

	// In RTL the end edge is the left.
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
	id = h.add(toast.Message{Title: "Moved"})
	app.Drag("id:"+id, core.Point{X: 80})
	if !h.shown(id) {
		t.Fatal("RTL swipe right dismissed the toast")
	}
	app.Drag("id:"+id, core.Point{X: -80})
	if h.shown(id) {
		t.Fatal("RTL swipe left did not dismiss the toast")
	}
}

func TestToastSwipeDirectionsAndOptOut(t *testing.T) {
	h := start(t, toast.Toaster{SwipeDirections: behavior.SwipeDown})
	id := h.add(toast.Message{Title: "Saved"})
	h.app.Drag("id:"+id, core.Point{X: 80})
	if !h.shown(id) {
		t.Fatal("horizontal swipe dismissed a toast that swipes down")
	}
	h.app.Drag("id:"+id, core.Point{Y: 60})
	if h.shown(id) {
		t.Fatal("swipe down did not dismiss the toast")
	}
	h = start(t, toast.Toaster{NoSwipe: true})
	id = h.add(toast.Message{Title: "Saved"})
	h.app.Drag("id:"+id, core.Point{X: 80})
	if !h.shown(id) {
		t.Fatal("NoSwipe toast dismissed by a swipe")
	}
}
