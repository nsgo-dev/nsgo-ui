package toast_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/toast"
)

func TestToastSlowActionHoldsTheToast(t *testing.T) {
	h := start(t, toast.Toaster{Duration: 2 * time.Second})
	app := h.app
	var (
		done   []func(error)
		starts []string
	)
	id := h.add(toast.Message{Title: "Deleted", Action: &toast.MessageAction{Label: "Undo",
		OnPress: func() { h.undone++ },
		OnAction: func(d *primitive.Details, fn func(error)) {
			starts = append(starts, d.Reason.String()+":"+d.Source.String())
			done = append(done, fn)
		}}})
	finish := func(err error) {
		app.Post(func() { done[len(done)-1](err) })
		app.Settle()
	}
	state := func() map[string]any {
		var st map[string]any
		app.Post(func() {
			for _, c := range h.bridge.Snapshot() {
				if c.Component == "toast" {
					st = c.State
				}
			}
		})
		app.Settle()
		return st
	}

	app.Press("id:" + id + "-action")
	if !h.shown(id) || !app.Find("id:"+id+"-action").Props.Busy || state()["pending"] != true {
		t.Fatalf("pending toast: shown=%v state=%v", h.shown(id), state())
	}
	// The timer holds while the action runs, and the announcement comes.
	app.Advance(3 * time.Second)
	if !h.shown(id) || !slices.Equal(app.Announced, []string{"Loading"}) {
		t.Fatalf("shown=%v announced=%v", h.shown(id), app.Announced)
	}
	app.Press("id:" + id + "-action") // ignored while pending
	finish(errors.New("gone"))
	if !h.shown(id) || state()["error"] != "gone" || h.undone != 1 {
		t.Fatalf("after a failure: shown=%v state=%v undone=%d", h.shown(id), state(), h.undone)
	}

	// An agent's act waits for the retry, which dismisses the toast.
	var got *agent.ActResult
	app.Post(func() {
		h.bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Notifications", Action: "act", Args: []any{"Deleted"}}},
			func(r agent.ActResult) { got = &r })
	})
	app.Settle()
	if got != nil {
		t.Fatalf("act finished before its action: %+v", got)
	}
	finish(nil)
	if got == nil || !got.OK || h.shown(id) {
		t.Fatalf("act = %+v shown=%v", got, h.shown(id))
	}
	if want := []string{"select:touch", "select:agent"}; !slices.Equal(starts, want) {
		t.Fatalf("starts = %v, want %v", starts, want)
	}
	if want := []string{id + ":select"}; !slices.Equal(h.dismissed, want) {
		t.Fatalf("dismissed = %v", h.dismissed)
	}

	// A toast dismissed while its action runs ends the agent's wait, and
	// the timers of the others run again.
	other := h.add(toast.Message{Title: "Moved", Action: &toast.MessageAction{Label: "Undo",
		OnAction: func(_ *primitive.Details, fn func(error)) { done = append(done, fn) }}})
	got = nil
	app.Post(func() {
		h.bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Moved", Action: "act"}}, func(r agent.ActResult) { got = &r })
	})
	app.Settle()
	app.Post(func() { h.m.Dismiss(other) })
	app.Settle()
	if got == nil || got.OK || got.Error.Message != primitive.ErrNotMounted.Error() {
		t.Fatalf("act of a dismissed toast = %+v", got)
	}
	last := h.add(toast.Message{Title: "Saved"})
	app.Advance(3 * time.Second)
	if h.shown(last) {
		t.Fatal("the timers stayed held after the pending toast went")
	}
}
