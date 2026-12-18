package skilldocs

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Rename is a dialog whose Save closes it only once save succeeds, and a
// Sync button whose work runs in the background.
func Rename(cx *core.Scope, save func(done func(error)), sync func() error) core.Node {
	return core.View{Style: core.Style{Gap: 8, Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
		nsgoui.Button{TestID: "sync", Text: "Sync", PendingAnnouncement: "Syncing",
			OnAction: primitive.Go(sync)}, // runs off the UI goroutine
		dialog.Root{Label: "Rename", Children: []core.Node{
			dialog.Trigger{View: core.View{TestID: "rename", Children: text("Rename")}},
			dialog.Content{View: core.View{TestID: "rename-panel", Children: []core.Node{
				dialog.Title{View: core.View{Children: text("Rename file")}},
				// Pending until save calls done; an error keeps the dialog open.
				dialog.Close{ReturnValue: "saved", View: core.View{TestID: "save", Class: "data-error:text-red-600", Children: text("Save")},
					OnAction: func(_ *primitive.Details, done func(error)) { save(done) }},
				dialog.Close{View: core.View{Children: text("Cancel")}},
			}}},
		}},
	}}
}

func TestRenameWaitsForSave(t *testing.T) {
	var (
		bridge *agent.Bridge
		done   func(error)
		synced = make(chan struct{})
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Rename(cx, func(d func(error)) { done = d }, func() error { <-synced; return nil })
	}, contract.Desktop)

	app.Press("id:rename")
	app.Press("id:save")
	app.Advance(time.Second) // pending for a second: "Loading" is announced
	if !app.Find("id:save").Props.Busy || !slices.Equal(app.Announced, []string{"Loading"}) {
		t.Fatalf("busy=%v announced=%v", app.Find("id:save").Props.Busy, app.Announced)
	}
	app.Post(func() { done(errors.New("name taken")) })
	app.Settle()
	if !app.Exists("id:rename-panel") {
		t.Fatal("a failed save closed the dialog")
	}

	var res *agent.ActResult
	app.Post(func() { // ActAsync waits for the action an agent's press starts
		bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Sync", Action: "press"}},
			func(r agent.ActResult) { res = &r })
	})
	app.Settle()
	close(synced)
	app.WaitUntil(time.Second, func() bool { return res != nil })
	if !res.OK {
		t.Fatalf("sync: %+v", res)
	}
}

// Upload is a custom control whose action finishes later: it is pending
// while the upload runs and in the error state after a failure.
type Upload struct {
	View     core.View
	OnUpload primitive.AsyncAction
}

// Render implements core.Node.
func (u Upload) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{Kind: "upload", Label: u.View.Label, Ref: u.View.Ref, Role: core.RoleButton})
	act := primitive.NewAction(cx, primitive.ActionOptions{Run: u.OnUpload, PendingAnnouncement: "Uploading"})
	// Agents read "pending" and "error"; ActAsync waits for "upload".
	comp.SetState(func() map[string]any { return act.State(map[string]any{}) })
	comp.Action("upload", func([]any) (any, error) { return act.Agent(behavior.ReasonTriggerPress, nil) })
	// Bind: busy while pending, presses ignored, data-pending: and data-error: styles.
	return act.Bind(primitive.Part{Scope: cx, OnPress: func(core.PressEvent) {
		act.Start(behavior.ReasonTriggerPress, nil)
	}}.Bind(comp.Root(u.View)))
}

func TestUploadReportsPendingAndError(t *testing.T) {
	var (
		bridge *agent.Bridge
		done   func(error)
		res    agent.ActResult
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Upload{View: core.View{TestID: "upload", Label: "Upload", Children: text("Upload")},
			OnUpload: func(_ *primitive.Details, d func(error)) { done = d }}
	}, contract.Desktop)
	app.Press("id:upload")
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Upload", Kind: "upload", State: map[string]any{"pending": true}}},
	})
	app.Post(func() { done(errors.New("quota")) })
	app.Settle()
	app.Post(func() { res = bridge.Act(context.Background(), []agent.Step{{Ref: "Upload", Action: "upload"}}) })
	app.Settle()
	if res.OK || res.Error.Code != "pending" {
		t.Fatalf("Act of a slow upload = %+v", res)
	}
	app.Post(func() { done(nil) })
	app.Settle()
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Upload", Kind: "upload", Actions: []string{"upload"}}},
	})
}
