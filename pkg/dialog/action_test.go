package dialog_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// slowClose renders a dialog whose Save button closes it once a save the
// test finishes succeeds.
type slowClose struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	ctl     *dialog.Controller
	done    []func(error)
	starts  []string
	changes []string
	results []dialog.Result
}

func startSlowClose(t *testing.T) *slowClose {
	h := &slowClose{ctl: dialog.NewController()}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			dialog.Root{Label: "Rename", Controller: h.ctl,
				OnOpenChange: func(open bool, d *primitive.Details) {
					if !open {
						h.changes = append(h.changes, d.Reason.String()+":"+d.Source.String())
					}
				},
				Children: []core.Node{
					dialog.Trigger{View: core.View{TestID: "trigger", Children: text("Rename")}},
					dialog.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(200), Height: core.Pt(100)}, Children: []core.Node{
						dialog.Title{View: core.View{Children: text("Rename file")}},
						dialog.Close{View: core.View{TestID: "save", Children: text("Save")}, ReturnValue: "saved",
							OnAction: func(d *primitive.Details, done func(error)) {
								h.starts = append(h.starts, d.Reason.String()+":"+d.Source.String())
								h.done = append(h.done, done)
							}},
						dialog.Close{View: core.View{TestID: "keep", Children: text("Keep")}},
					}}},
				}},
		}}
	}, contract.Desktop)
	return h
}

func (h *slowClose) open(t *testing.T) {
	t.Helper()
	h.app.Post(func() {
		if err := h.ctl.Open(nil, func(r dialog.Result) { h.results = append(h.results, r) }); err != nil {
			t.Errorf("Open: %v", err)
		}
	})
	h.app.Settle()
}

func (h *slowClose) finish(i int, err error) {
	h.app.Post(func() { h.done[i](err) })
	h.app.Settle()
}

func (h *slowClose) state(t *testing.T) map[string]any {
	t.Helper()
	var st map[string]any
	h.app.Post(func() {
		for _, c := range h.bridge.Snapshot() {
			if c.Component == "dialog" {
				st = c.State
			}
		}
	})
	h.app.Settle()
	return st
}

func TestSlowCloseKeepsDialogOpenUntilItSucceeds(t *testing.T) {
	h := startSlowClose(t)
	app := h.app
	h.open(t)

	app.Press("id:save")
	if !h.ctl.IsOpen() {
		t.Fatal("a slow Close closed its dialog before it finished")
	}
	save := app.Find("id:save")
	if !save.Props.Busy || save.Props.Disabled {
		t.Fatalf("pending Close props = %+v", save.Props)
	}
	if st := h.state(t); st["pending"] != true || st["open"] != true {
		t.Fatalf("dialog state = %v", st)
	}
	app.Press("id:save") // ignored while pending
	app.Advance(time.Second)
	if !slices.Equal(app.Announced, []string{"Loading"}) {
		t.Fatalf("announced = %v", app.Announced)
	}

	// A rejected save keeps the dialog open in the error state.
	h.finish(0, errors.New("name taken"))
	if !h.ctl.IsOpen() || len(h.results) != 0 {
		t.Fatalf("a failed Close closed the dialog: open=%v results=%v", h.ctl.IsOpen(), h.results)
	}
	if st := h.state(t); st["error"] != "name taken" || st["pending"] != nil {
		t.Fatalf("dialog state after the failure = %v", st)
	}

	// The keyboard retries; success closes with the Close's return value.
	app.Focus("id:save")
	app.Key("enter")
	if st := h.state(t); st["error"] != nil || st["pending"] != true {
		t.Fatalf("the retry kept the error: %v", st)
	}
	h.finish(1, nil)
	if h.ctl.IsOpen() {
		t.Fatal("a successful Close left the dialog open")
	}
	if len(h.results) != 1 || h.results[0].ReturnValue != "saved" {
		t.Fatalf("results = %+v", h.results)
	}
	if want := []string{"closePress:touch", "closePress:keyboard"}; !slices.Equal(h.starts, want) {
		t.Fatalf("starts = %v, want %v", h.starts, want)
	}
	if want := []string{"closePress:keyboard"}; !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestSlowCloseFinishingAfterReopenLeavesDialogOpen(t *testing.T) {
	h := startSlowClose(t)
	app := h.app
	h.open(t)
	app.Press("id:save")
	app.Key("escape")
	if h.ctl.IsOpen() {
		t.Fatal("Escape did not close the dialog")
	}
	h.open(t)
	h.finish(0, nil)
	if !h.ctl.IsOpen() {
		t.Fatal("an earlier opening's Close closed the dialog")
	}

	// An error from a past opening clears as the dialog opens again.
	app.Press("id:save")
	h.finish(1, errors.New("offline"))
	app.Press("id:keep")
	h.open(t)
	if st := h.state(t); st["error"] != nil {
		t.Fatalf("a reopened dialog kept the error: %v", st)
	}
}

func TestSlowCloseCanceledKeepsDialogOpen(t *testing.T) {
	var app *nsgotest.App
	ctl := dialog.NewController()
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return dialog.Root{Label: "Rename", Controller: ctl, Children: []core.Node{
			dialog.Content{View: core.View{Style: core.Style{Width: core.Pt(100), Height: core.Pt(50)}, Children: []core.Node{
				dialog.Close{View: core.View{TestID: "save", Children: text("Save")},
					OnAction: func(d *primitive.Details, done func(error)) { d.Cancel(); done(nil) }},
			}}},
		}}
	}, contract.Desktop)
	app.Post(func() { _ = ctl.Open(nil, nil) })
	app.Settle()
	app.Press("id:save")
	if !ctl.IsOpen() {
		t.Fatal("a canceled Close action closed the dialog")
	}
}

func TestSlowClosePatternAndAgentReady(t *testing.T) {
	h := startSlowClose(t)
	contract.CheckPattern(t, h.app, contract.PatternDialog, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Rename"},
		Components: []contract.ComponentCheck{{
			Ref: "Rename", Kind: "dialog", State: map[string]any{"open": false},
			Actions: []string{"close", "open", "setOpen", "toggle"},
		}},
	})
	// An agent closing the dialog does not run the Close part's action.
	h.open(t)
	var res agent.ActResult
	h.app.Post(func() { res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Rename", Action: "close"}}) })
	h.app.Settle()
	if !res.OK || h.ctl.IsOpen() || len(h.starts) != 0 {
		t.Fatalf("agent close = %+v open=%v starts=%v", res, h.ctl.IsOpen(), h.starts)
	}
}

func TestSlowCloseOfAControlledDialog(t *testing.T) {
	var (
		open *core.Signal[bool]
		done func(error)
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, true)
		return dialog.Root{Label: "Rename", Open: open.Get,
			OnOpenChange: func(o bool, _ *primitive.Details) { open.Set(o) },
			Children: []core.Node{
				dialog.Content{View: core.View{Style: core.Style{Width: core.Pt(100), Height: core.Pt(50)}, Children: []core.Node{
					dialog.Close{View: core.View{TestID: "save", Children: text("Save")},
						OnAction: func(_ *primitive.Details, d func(error)) { done = d }},
				}}},
			}}
	}, contract.Desktop)
	app.Press("id:save")
	if !open.GetUntracked() {
		t.Fatal("a slow Close closed the controlled dialog at once")
	}
	app.Post(func() { done(nil) })
	app.Settle()
	if open.GetUntracked() {
		t.Fatal("the controlled dialog's owner was not asked to close")
	}
}
