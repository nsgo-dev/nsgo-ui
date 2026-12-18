package alertdialog_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/alertdialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestAlertDialogClosePartsAndFirstFocus(t *testing.T) {
	var results []alertdialog.Result
	ctrl := alertdialog.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return alertdialog.Root{Label: "Unsaved changes", Controller: ctrl, Children: []core.Node{
			alertdialog.Trigger{View: core.View{TestID: "trigger", Children: text("Close")}},
			alertdialog.Content{View: core.View{TestID: "panel", Children: []core.Node{
				alertdialog.Title{View: core.View{Children: text("Save changes?")}},
				alertdialog.Action{View: core.View{TestID: "save", Children: text("Save")}, ReturnValue: "save"},
				alertdialog.Close{View: core.View{TestID: "discard", Children: text("Don't save")}, ReturnValue: "discard"},
				alertdialog.Cancel{View: core.View{TestID: "cancel", Children: text("Cancel")}, ReturnValue: "cancel"},
			}}},
		}}
	}, contract.Desktop)
	open := func() {
		app.Post(func() {
			if err := ctrl.Open(nil, func(r alertdialog.Result) { results = append(results, r) }); err != nil {
				t.Error(err)
			}
		})
		app.Settle()
	}
	open()
	// The first Close part, before the Cancel, takes the focus; never the Action.
	if !app.Find("id:discard").Focused {
		t.Fatal("the first Close part did not take the focus")
	}
	if app.Find("id:discard").Props.Role != core.RoleButton {
		t.Fatal("Close is not a button")
	}
	app.Press("id:discard")
	open()
	app.Press("id:save")
	open()
	app.Key("escape")
	want := []alertdialog.Result{
		{Reason: behavior.ReasonClosePress, ReturnValue: "discard"},
		{Reason: behavior.ReasonSelect, ReturnValue: "save"},
		{Reason: behavior.ReasonEscapeKey},
	}
	if !slices.Equal(results, want) {
		t.Fatalf("results = %+v, want %+v", results, want)
	}
}

func TestAlertDialogTrapFocusLeavesPageUsable(t *testing.T) {
	pressed := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			core.View{TestID: "page", Role: core.RoleButton, OnPress: func(core.PressEvent) { pressed++ }, Children: text("Page")},
			alertdialog.Root{Label: "Heads up", DefaultOpen: true, Modal: behavior.ModalityTrapFocus, Children: []core.Node{
				alertdialog.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(100), Height: core.Pt(60)}, Children: []core.Node{
					alertdialog.Title{View: core.View{Children: text("Heads up")}},
					alertdialog.Cancel{View: core.View{TestID: "cancel", Children: text("OK")}},
				}}},
			}},
		}}
	}, contract.Desktop)
	app.Press("id:page")
	if pressed != 1 || !app.Exists("id:panel") {
		t.Fatalf("page press under a focus-trapping alert dialog: pressed %d, open %v", pressed, app.Exists("id:panel"))
	}
	app.Focus("id:cancel")
	app.Key("tab")
	if !app.Find("id:cancel").Focused {
		t.Fatal("Tab left a focus-trapping alert dialog")
	}
}

type confirmHarness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	c       *alertdialog.Confirmer
	answers []string
}

func startConfirm(t *testing.T, dialog func(*core.Scope, alertdialog.Request) core.Node) *confirmHarness {
	h := &confirmHarness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		h.c = alertdialog.NewConfirmer(cx)
		return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Children: []core.Node{
			core.View{TestID: "page", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Page")},
			alertdialog.Confirmations{Confirmer: h.c, Dialog: dialog},
		}}
	}, contract.Desktop)
	return h
}

func (h *confirmHarness) ask(req alertdialog.Request) {
	h.app.Post(func() {
		h.c.Confirm(req, func(ok bool) {
			h.answers = append(h.answers, req.Title+":"+map[bool]string{true: "yes", false: "no"}[ok])
		})
	})
	h.app.Settle()
}

func styled(cx *core.Scope, req alertdialog.Request) core.Node {
	return core.Group{
		alertdialog.Backdrop{View: core.View{TestID: "backdrop"}},
		alertdialog.Content{View: core.View{TestID: "panel", Children: []core.Node{
			alertdialog.Title{View: core.View{TestID: "title", Children: text(req.Title)}},
			alertdialog.Description{View: core.View{TestID: "description", Children: text(req.Description)}},
			alertdialog.Cancel{View: core.View{TestID: "cancel", Children: text(req.CancelLabel)}},
			alertdialog.Action{View: core.View{TestID: "confirm", Children: text(req.ConfirmLabel)}, OnAction: req.OnConfirm},
		}}},
	}
}

func TestConfirmerQueuesOneAtATime(t *testing.T) {
	h := startConfirm(t, styled)
	app := h.app
	h.ask(alertdialog.Request{Title: "Delete a.txt?", Description: "It goes to the trash.", ConfirmLabel: "Delete", CancelLabel: "Keep"})
	h.ask(alertdialog.Request{Title: "Delete b.txt?"})
	if got := label(app, "id:title"); got != "Delete a.txt?" {
		t.Fatalf("title = %q", got)
	}
	if len(app.Query("id:panel")) != 1 {
		t.Fatal("more than one confirmation shows")
	}
	if label(app, "id:confirm") != "Delete" || label(app, "id:cancel") != "Keep" || label(app, "id:description") != "It goes to the trash." {
		t.Fatal("the request's texts are not shown")
	}
	if !app.Find("id:cancel").Focused {
		t.Fatal("Cancel did not take the focus")
	}
	app.Press("id:confirm")
	// The second opens with the default labels.
	if label(app, "id:title") != "Delete b.txt?" || label(app, "id:confirm") != "OK" || label(app, "id:cancel") != "Cancel" {
		t.Fatalf("second confirmation: %q %q %q", label(app, "id:title"), label(app, "id:confirm"), label(app, "id:cancel"))
	}
	app.Key("escape")
	h.ask(alertdialog.Request{Title: "Empty the trash?"})
	app.Press("id:cancel")
	if app.Exists("id:panel") {
		t.Fatal("a confirmation is still shown with none queued")
	}
	want := []string{"Delete a.txt?:yes", "Delete b.txt?:no", "Empty the trash?:no"}
	if !slices.Equal(h.answers, want) {
		t.Fatalf("answers = %v, want %v", h.answers, want)
	}
}

func TestConfirmerAsyncConfirmAndAgent(t *testing.T) {
	var finish func(error)
	h := startConfirm(t, nil)
	app := h.app
	h.ask(alertdialog.Request{Title: "Publish?", ConfirmLabel: "Publish",
		OnConfirm: func(_ *primitive.Details, done func(error)) { finish = done }})
	h.ask(alertdialog.Request{Title: "Notify followers?"})
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Publish?"},
		Components: []contract.ComponentCheck{{
			Ref: "Publish?", Kind: "alertdialog", State: map[string]any{"open": true},
			Actions: []string{"cancel", "close", "confirm", "open", "setOpen", "toggle"},
		}},
	})
	var res agent.ActResult
	app.Post(func() {
		h.bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Publish?", Action: "confirm"}}, func(r agent.ActResult) { res = r })
	})
	app.Settle()
	if finish == nil || !app.Exists("text:Publish?") {
		t.Fatal("confirm did not start the action, or the dialog closed early")
	}
	// The Action is pending while the second waits.
	var pending bool
	app.Post(func() { pending = pendingIn(h.bridge.Snapshot(), "Publish?") })
	app.Settle()
	if !pending {
		t.Fatal("the confirmation does not report pending")
	}
	app.Post(func() { finish(errors.New("offline")) })
	app.Settle()
	if res.OK || !app.Exists("text:Publish?") {
		t.Fatalf("a failed confirm: %+v, shown %v", res, app.Exists("text:Publish?"))
	}
	app.Post(func() {
		h.bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Publish?", Action: "confirm"}}, func(r agent.ActResult) { res = r })
	})
	app.Settle()
	app.Post(func() { finish(nil) })
	app.Settle()
	if !res.OK {
		t.Fatalf("confirm: %+v", res)
	}
	app.Post(func() {
		if r := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Notify followers?", Action: "cancel"}}); !r.OK {
			t.Errorf("cancel: %+v", r)
		}
	})
	app.Settle()
	want := []string{"Publish?:yes", "Notify followers?:no"}
	if !slices.Equal(h.answers, want) {
		t.Fatalf("answers = %v, want %v", h.answers, want)
	}
}

func pendingIn(snap []agent.Component, label string) bool {
	for _, c := range snap {
		if c.Label == label && c.State["pending"] == true {
			return true
		}
	}
	return false
}

// label returns the text inside the view selector matches.
func label(app *nsgotest.App, selector string) string {
	v := app.Find(selector)
	for len(v.Children) > 0 && v.Kind != nsgotest.KindText {
		v = v.Children[0]
	}
	return v.Text
}
