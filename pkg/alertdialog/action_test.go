package alertdialog_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/alertdialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// slowDelete renders an alert dialog whose Delete action and Keep cancel
// finish when the test says.
type slowDelete struct {
	app    *nsgotest.App
	bridge *agent.Bridge
	ctl    *alertdialog.Controller
	done   map[string][]func(error)
	starts []string
}

func startSlowDelete(t *testing.T) *slowDelete {
	h := &slowDelete{ctl: alertdialog.NewController(), done: map[string][]func(error){}}
	run := func(name string) primitive.AsyncAction {
		return func(d *primitive.Details, done func(error)) {
			h.starts = append(h.starts, name+":"+d.Reason.String()+":"+d.Source.String())
			h.done[name] = append(h.done[name], done)
		}
	}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			alertdialog.Root{Label: "Delete project", Controller: h.ctl, Children: []core.Node{
				alertdialog.Trigger{View: core.View{TestID: "trigger", Children: text("Delete")}},
				alertdialog.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(200), Height: core.Pt(100)}, Children: []core.Node{
					alertdialog.Title{View: core.View{Children: text("Delete project?")}},
					alertdialog.Cancel{View: core.View{TestID: "cancel", Children: text("Keep")}, OnAction: run("keep")},
					alertdialog.Action{View: core.View{TestID: "action", Children: text("Delete")}, OnAction: run("delete"),
						PendingAnnouncement: "Deleting"},
				}}},
			}},
		}}
	}, contract.Desktop)
	return h
}

func (h *slowDelete) finish(name string, err error) {
	list := h.done[name]
	h.app.Post(func() { list[len(list)-1](err) })
	h.app.Settle()
}

func (h *slowDelete) open() {
	h.app.Post(func() { _ = h.ctl.Open(nil, nil) })
	h.app.Settle()
}

func TestAlertDialogSlowActionByPointerAndKeyboard(t *testing.T) {
	h := startSlowDelete(t)
	app := h.app
	h.open()
	app.Press("id:action")
	if !h.ctl.IsOpen() || !app.Find("id:action").Props.Busy {
		t.Fatal("a slow Action closed the dialog or is not busy")
	}
	app.Advance(1100 * time.Millisecond)
	if !slices.Equal(app.Announced, []string{"Deleting"}) {
		t.Fatalf("announced = %v", app.Announced)
	}
	h.finish("delete", errors.New("in use"))
	if !h.ctl.IsOpen() || app.Find("id:action").Props.Busy {
		t.Fatal("a failed Action closed the dialog or stayed busy")
	}
	// Cancel is pending on its own and closes once it finishes.
	app.Focus("id:cancel")
	app.Key("space")
	if !h.ctl.IsOpen() || !app.Find("id:cancel").Props.Busy || app.Find("id:action").Props.Busy {
		t.Fatal("the slow Cancel is not pending on its own")
	}
	h.finish("keep", nil)
	if h.ctl.IsOpen() {
		t.Fatal("a successful Cancel left the dialog open")
	}
	if want := []string{"delete:select:touch", "keep:closePress:keyboard"}; !slices.Equal(h.starts, want) {
		t.Fatalf("starts = %v, want %v", h.starts, want)
	}
}

func TestAlertDialogAgentConfirmWaitsForTheAction(t *testing.T) {
	h := startSlowDelete(t)
	app := h.app
	var got *agent.ActResult
	app.Post(func() {
		h.bridge.ActAsync(context.Background(), []agent.Step{
			{Ref: "Delete project", Action: "open"},
			{Ref: "Delete project", Action: "confirm"},
		}, func(r agent.ActResult) { got = &r })
	})
	app.Settle()
	if got != nil || !h.ctl.IsOpen() {
		t.Fatalf("confirm finished before its action: %+v", got)
	}
	h.finish("delete", errors.New("in use"))
	if got == nil || got.OK || got.Error.Code != "failed" || got.Error.Message != "in use" || !h.ctl.IsOpen() {
		t.Fatalf("confirm = %+v open=%v", got, h.ctl.IsOpen())
	}
	var st map[string]any
	app.Post(func() {
		for _, c := range h.bridge.Snapshot() {
			if c.Component == "alertdialog" {
				st = c.State
			}
		}
	})
	app.Settle()
	if st["error"] != "in use" {
		t.Fatalf("alertdialog state = %v", st)
	}

	got = nil
	app.Post(func() {
		h.bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Delete project", Action: "cancel"}}, func(r agent.ActResult) { got = &r })
	})
	app.Settle()
	h.finish("keep", nil)
	if got == nil || !got.OK || h.ctl.IsOpen() {
		t.Fatalf("cancel = %+v open=%v", got, h.ctl.IsOpen())
	}
	if want := []string{"delete:select:agent", "keep:closePress:agent"}; !slices.Equal(h.starts, want) {
		t.Fatalf("starts = %v, want %v", h.starts, want)
	}
}

func TestAlertDialogSlowActionPattern(t *testing.T) {
	h := startSlowDelete(t)
	contract.CheckPattern(t, h.app, contract.PatternAlertDialog, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Delete project"},
		Components: []contract.ComponentCheck{{
			Ref: "Delete project", Kind: "alertdialog", State: map[string]any{"open": false},
			Actions: []string{"cancel", "close", "confirm", "open", "setOpen", "toggle"},
		}},
	})
}
