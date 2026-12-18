package toast_test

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
	"github.com/nsgo-dev/nsgo-ui/pkg/toast"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestToastTypesAndLoading(t *testing.T) {
	h := start(t, toast.Toaster{Duration: time.Second})
	app := h.app
	id := h.add(toast.Message{Title: "Uploading", Type: toast.TypeLoading})
	if !app.Find("id:" + id).Props.Busy {
		t.Fatal("a loading toast is not busy")
	}
	app.Advance(10 * time.Second)
	if !h.shown(id) {
		t.Fatal("a loading toast timed out")
	}
	app.Post(func() { h.m.Update(id, toast.Message{Title: "Uploaded", Type: toast.TypeSuccess}) })
	app.Settle()
	if app.Find("id:" + id).Props.Busy {
		t.Fatal("a success toast is busy")
	}
	app.Advance(2 * time.Second)
	if h.shown(id) {
		t.Fatal("the updated toast did not time out")
	}
}

func TestToastPromise(t *testing.T) {
	h := start(t, toast.Toaster{Duration: time.Second})
	app := h.app
	var (
		done      []func(error)
		id, other string
		dismissed []string
	)
	work := func(fn func(error)) { done = append(done, fn) }
	msgs := toast.PromiseMessages{
		Loading: toast.Message{Title: "Saving", OnDismiss: func(r behavior.Reason) { dismissed = append(dismissed, r.String()) }},
		Success: toast.Message{Title: "Saved"},
		Error:   func(err error) toast.Message { return toast.Message{Title: "Not saved", Description: err.Error()} },
	}
	app.Post(func() { id = h.m.Promise(msgs, work) })
	app.Settle()
	if !app.Find("id:"+id).Props.Busy || app.Find("id:"+id+"-title").Props.Label == "Saved" {
		t.Fatal("the promise toast is not loading")
	}
	// done may come from another goroutine.
	go done[0](nil)
	app.WaitUntil(3*time.Second, func() bool { return !app.Find("id:" + id).Props.Busy })
	msg := func(id string) (m toast.Message) {
		app.Post(func() { m, _ = h.m.Get(id) })
		app.Settle()
		return m
	}
	if m := msg(id); m.Title != "Saved" || m.Type != toast.TypeSuccess {
		t.Fatalf("after success: %+v", m)
	}
	app.Advance(2 * time.Second)
	if h.shown(id) || !slices.Equal(dismissed, []string{"timeout"}) {
		t.Fatalf("the success toast stayed, or lost the loading's OnDismiss: %v", dismissed)
	}

	// A failure is a high priority error, read out at once.
	app.Announced = nil
	app.Post(func() { id = h.m.Promise(msgs, work) })
	app.Settle()
	app.Post(func() { done[1](errors.New("disk full")) })
	app.Settle()
	if m := msg(id); m.Title != "Not saved" || m.Type != toast.TypeError {
		t.Fatalf("after failure: %+v", m)
	}
	contract.Announced(t, app, "Not saved, disk full")

	// Dismissed while loading, it stays dismissed.
	app.Post(func() { other = h.m.Promise(toast.PromiseMessages{Loading: toast.Message{Title: "Syncing"}}, work) })
	app.Settle()
	app.Post(func() { h.m.Dismiss(other) })
	app.Settle()
	app.Post(func() { done[2](errors.New("late")) })
	app.Settle()
	if h.shown(other) {
		t.Fatal("a dismissed promise toast came back")
	}
}

func TestToastPriority(t *testing.T) {
	h := start(t, toast.Toaster{Limit: 2})
	app := h.app
	failed := h.add(toast.Message{Title: "Failed", Type: toast.TypeError})
	if app.Find("id:"+failed).Props.LiveRegion != core.LiveRegionAssertive {
		t.Fatal("an error toast is not an assertive live region")
	}
	a := h.add(toast.Message{Title: "A"})
	if app.Find("id:"+a).Props.LiveRegion != core.LiveRegionPolite {
		t.Fatal("a default toast is not a polite live region")
	}
	b := h.add(toast.Message{Title: "B"})
	// The older error keeps its place ahead of the newer low toasts.
	if !h.shown(failed) || h.shown(a) || !h.shown(b) {
		t.Fatalf("shown: failed=%v a=%v b=%v", h.shown(failed), h.shown(a), h.shown(b))
	}
	// A low toast raised to high priority takes a place at once.
	// A low error waits like the others.
	low := h.add(toast.Message{Title: "Quota", Priority: toast.PriorityLow, Type: toast.TypeError})
	if !h.shown(low) || !h.shown(failed) || h.shown(b) {
		t.Fatal("a low priority error did not show as the newest low toast")
	}
	app.Post(func() { h.m.Update(a, toast.Message{Title: "A failed", Priority: toast.PriorityHigh}) })
	app.Settle()
	if !h.shown(a) || !h.shown(failed) || h.shown(low) {
		t.Fatalf("raised: a=%v failed=%v low=%v", h.shown(a), h.shown(failed), h.shown(low))
	}
}

func TestToastCancelDismissibleAndEscape(t *testing.T) {
	h := start(t, toast.Toaster{})
	app := h.app
	var canceled int
	id := h.add(toast.Message{Title: "Update ready", Cancel: &toast.MessageCancel{Label: "Later", OnCancel: func() { canceled++ }}})
	app.Press("label:Later")
	if h.shown(id) || canceled != 1 || !slices.Equal(h.dismissed, []string{id + ":cancel"}) {
		t.Fatalf("cancel: shown=%v canceled=%d dismissed=%v", h.shown(id), canceled, h.dismissed)
	}

	// An agent cancels too.
	id = h.add(toast.Message{Title: "Install", Cancel: &toast.MessageCancel{Label: "Skip", OnCancel: func() { canceled++ }}})
	app.Post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Install", Action: "cancel"}}); !res.OK {
			t.Errorf("agent cancel: %+v", res)
		}
	})
	app.Settle()
	if h.shown(id) || canceled != 2 {
		t.Fatal("agent cancel")
	}

	// A toast people may not dismiss has no Close, ignores swipes and
	// Escape, and still closes from the app.
	h.dismissed = nil
	locked := h.add(toast.Message{Title: "Syncing", Dismissible: func() bool { return false }})
	if app.Exists("id:" + locked + "-close") {
		t.Fatal("a toast that is not dismissible shows its Close")
	}
	app.Drag("id:"+locked, core.Point{X: 80})
	app.Focus("id:" + locked)
	app.Key("escape")
	if !h.shown(locked) {
		t.Fatal("a toast that is not dismissible was dismissed")
	}
	app.Post(func() { h.m.Dismiss(locked) })
	app.Settle()

	id = h.add(toast.Message{Title: "Saved"})
	app.Focus("id:" + id)
	app.Key("escape")
	if h.shown(id) || !slices.Equal(h.dismissed, []string{locked + ":imperative", id + ":escapeKey"}) {
		t.Fatalf("escape: shown=%v dismissed=%v", h.shown(id), h.dismissed)
	}
}

func TestToastCloseActionHoldsTheToast(t *testing.T) {
	var done func(error)
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.m = toast.NewManager(cx)
		return toast.Toaster{Manager: h.m, Duration: time.Second, Toast: func(cx *core.Scope, msg func() toast.Message) core.Node {
			return toast.Toast{View: core.View{TestID: msg().ID, Children: []core.Node{
				toast.Title{},
				toast.Close{
					View:     core.View{TestID: "close", Label: "Archive", Children: []core.Node{core.Text{Content: "Archive"}}},
					OnAction: func(_ *primitive.Details, fn func(error)) { done = fn },
				},
			}}}
		}}
	}, contract.Desktop)
	id := h.add(toast.Message{Title: "Mail"})
	h.app.Press("id:close")
	h.app.Advance(3 * time.Second)
	if !h.shown(id) || !h.app.Find("id:close").Props.Busy {
		t.Fatal("the toast went while its Close action ran")
	}
	h.app.Post(func() { done(errors.New("offline")) })
	h.app.Settle()
	if !h.shown(id) {
		t.Fatal("a failed Close action dismissed the toast")
	}
	h.app.Press("id:close")
	h.app.Post(func() { done(nil) })
	h.app.Settle()
	if h.shown(id) || !slices.Equal(h.dismissed, []string{id + ":closePress"}) {
		t.Fatalf("after the Close action: shown=%v dismissed=%v", h.shown(id), h.dismissed)
	}
}

func TestToastPausesWhileTheWindowIsInactive(t *testing.T) {
	h := start(t, toast.Toaster{Duration: 2 * time.Second})
	app := h.app
	id := h.add(toast.Message{Title: "Saved"})
	app.Advance(time.Second)
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleInactive})
	app.Advance(10 * time.Second)
	if !h.shown(id) {
		t.Fatal("the toast timed out while the window was inactive")
	}
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive})
	app.Advance(500 * time.Millisecond)
	if !h.shown(id) {
		t.Fatal("the time left was not kept")
	}
	app.Advance(time.Second)
	if h.shown(id) {
		t.Fatal("the toast did not time out once the window was active")
	}
}

func TestToastStackState(t *testing.T) {
	type snap struct {
		index, count           int
		front, expanded        bool
		height, offset         core.Points
		frontHeight, stackSize core.Points
	}
	states := map[string]*snap{}
	var m *toast.Manager
	var stackHeight core.Points
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		m = toast.NewManager(cx)
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			core.View{TestID: "page", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, OnMouseEnter: func(core.MouseEvent) {}, Children: []core.Node{core.Text{Content: "Page"}}},
			toast.Toaster{Manager: m, Gap: 8, View: core.View{TestID: "region", Class: "data-expanded:opacity-50", Children: []core.Node{
				core.Func(func(cx *core.Scope) core.Node {
					s := toast.StackOf(cx)
					cx.Effect(func() { stackHeight = s.StackHeight() })
					return nil
				}),
			}}, Toast: func(cx *core.Scope, msg func() toast.Message) core.Node {
				id := msg().ID
				st := toast.StateOf(cx)
				states[id] = &snap{}
				cx.Effect(func() {
					*states[id] = snap{st.Index(), st.Count(), st.Front(), st.Expanded(), st.Height(), st.Offset(), st.FrontHeight(), st.StackHeight()}
				})
				height := core.Pt(30)
				if id == "big" {
					height = core.Pt(50)
				}
				return toast.Toast{View: core.View{TestID: id, Class: "data-front:opacity-75", Style: core.Style{Width: core.Pt(200), Height: height}, Children: []core.Node{toast.Title{}}}}
			}},
		}}
	}, contract.Desktop)
	add := func(msg toast.Message) {
		app.Post(func() { m.Add(msg) })
		app.Settle()
	}
	add(toast.Message{ID: "old", Title: "Old"})
	add(toast.Message{ID: "big", Title: "Big"})
	add(toast.Message{ID: "new", Title: "New"})
	want := map[string]snap{
		"new": {0, 3, true, false, 30, 0, 30, 126},
		"big": {1, 3, false, false, 50, 38, 30, 126},
		"old": {2, 3, false, false, 30, 96, 30, 126},
	}
	for id, w := range want {
		if *states[id] != w {
			t.Errorf("%s: %+v, want %+v", id, *states[id], w)
		}
	}
	if stackHeight != 126 || app.Find("id:new").Style.Opacity != 0.75 || app.Find("id:old").Style.Opacity == 0.75 {
		t.Fatalf("stack height %v, front data state", stackHeight)
	}
	app.Hover("id:new")
	if !states["old"].expanded || app.Find("id:region").Style.Opacity != 0.5 {
		t.Fatal("hovering the region did not expand the stack")
	}
	app.Hover("id:page")
	if states["old"].expanded {
		t.Fatal("the stack stayed expanded once the pointer left")
	}
}

func TestToastPlacementAndSwipe(t *testing.T) {
	h := start(t, toast.Toaster{Side: behavior.SideTop, Align: core.AlignStart, Expanded: true})
	app := h.app
	older := h.add(toast.Message{Title: "Older"})
	newer := h.add(toast.Message{Title: "Newer"})
	o, n := app.Find("id:"+older).Frame, app.Find("id:"+newer).Frame
	if r := app.Find("id:region").Frame; n.Origin.Y >= o.Origin.Y || n.Origin.Y != 0 || r.Origin != (core.Point{}) {
		t.Fatalf("top start: region %v, newer %v, older %v", r, n, o)
	}
	// It swipes toward its side and its aligned edge.
	app.Drag("id:"+newer, core.Point{X: 80})
	if !h.shown(newer) {
		t.Fatal("a start-aligned toast swiped away toward the end")
	}
	app.Drag("id:"+newer, core.Point{Y: -60})
	app.Drag("id:"+older, core.Point{X: -80})
	if h.shown(newer) || h.shown(older) {
		t.Fatal("swipes toward the side and the aligned edge did not dismiss")
	}

	h = start(t, toast.Toaster{Align: core.AlignCenter})
	id := h.add(toast.Message{Title: "Centered"})
	if f := h.app.Find("id:region").Frame; f.Origin.X*2+f.Size.Width != 390 || f.Origin.Y+f.Size.Height != 844 {
		t.Fatalf("bottom center: %v", f)
	}
	h.app.Drag("id:"+id, core.Point{X: 80})
	h.app.Drag("id:"+id, core.Point{X: -80})
	if !h.shown(id) {
		t.Fatal("a centered toast swiped away sideways")
	}
	h.app.Drag("id:"+id, core.Point{Y: 60})
	if h.shown(id) {
		t.Fatal("a centered toast did not swipe down")
	}
}
