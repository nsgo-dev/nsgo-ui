package alertdialog_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/alertdialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

type harness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	changes []string
	deleted int
}

func start(t *testing.T, root alertdialog.Root, opts agent.Options) *harness {
	h := &harness{}
	root.Label = "Delete project"
	root.OnOpenChange = func(open bool, d *primitive.Details) {
		state := "closed"
		if open {
			state = "open"
		}
		h.changes = append(h.changes, state+":"+d.Reason.String()+":"+d.Source.String())
	}
	root.Children = []core.Node{
		alertdialog.Trigger{View: core.View{TestID: "trigger", Children: text("Delete")}},
		alertdialog.Backdrop{View: core.View{TestID: "backdrop"}},
		alertdialog.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(200), Height: core.Pt(100)}, Children: []core.Node{
			alertdialog.Title{View: core.View{Children: text("Delete project?")}},
			alertdialog.Description{View: core.View{Children: text("This cannot be undone.")}},
			alertdialog.Cancel{View: core.View{TestID: "cancel", Children: text("Keep")}},
			alertdialog.Action{View: core.View{TestID: "action", OnPress: func(core.PressEvent) { h.deleted++ }, Children: text("Delete")}},
		}}},
	}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, opts)
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{root}}
	}, contract.Desktop)
	return h
}

func (h *harness) shown() bool { return len(h.app.Query("id:panel")) == 1 }

func TestAlertDialogBlocksBackdropAndFocusesCancel(t *testing.T) {
	h := start(t, alertdialog.Root{}, agent.Options{})
	app := h.app

	app.Focus("id:trigger")
	app.Key("enter")
	if !h.shown() || app.Find("id:panel").Props.Role != core.RoleAlertDialog {
		t.Fatal("alert dialog did not open")
	}
	if !app.Find("id:cancel").Focused {
		t.Fatal("Cancel should take the focus as the dialog opens")
	}
	app.Key("escape")
	// Opened by touch, the panel takes the focus instead.
	app.Press("id:trigger")
	if !app.Find("id:panel").Focused {
		t.Fatal("a touch should focus the panel")
	}
	app.Press("id:backdrop")
	if !h.shown() {
		t.Fatal("backdrop press closed the alert dialog")
	}

	app.Press("id:cancel")
	if h.shown() || h.deleted != 0 || !app.Find("id:trigger").Focused {
		t.Fatalf("cancel: shown=%v deleted=%d", h.shown(), h.deleted)
	}

	app.Press("id:trigger")
	app.Press("id:action")
	if h.shown() || h.deleted != 1 {
		t.Fatalf("action: shown=%v deleted=%d", h.shown(), h.deleted)
	}

	app.Press("id:trigger")
	app.Key("escape")
	if h.shown() {
		t.Fatal("Escape did not cancel the alert dialog")
	}
	want := []string{
		"open:triggerPress:keyboard", "closed:escapeKey:keyboard", "open:triggerPress:touch", "closed:closePress:touch",
		"open:triggerPress:touch", "closed:select:touch",
		"open:triggerPress:touch", "closed:escapeKey:keyboard",
	}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestAlertDialogNoCloseOnEscape(t *testing.T) {
	h := start(t, alertdialog.Root{DefaultOpen: true, NoCloseOnEscape: true}, agent.Options{})
	h.app.Key("escape")
	if !h.shown() {
		t.Fatal("Escape closed the alert dialog")
	}
}

func TestAlertDialogAgentDecisions(t *testing.T) {
	h := start(t, alertdialog.Root{}, agent.Options{})
	app := h.app
	act := func(action string) agent.ActResult {
		return h.bridge.Act(context.Background(), []agent.Step{{Ref: "Delete project", Action: action}})
	}

	app.Post(func() {
		if res := act("confirm"); res.OK || h.deleted != 0 {
			t.Fatalf("confirm on a closed dialog: %+v", res)
		}
		if res := act("open"); !res.OK {
			t.Fatalf("open: %+v", res)
		}
	})
	app.Settle()
	app.Post(func() {
		if res := act("cancel"); !res.OK {
			t.Fatalf("cancel: %+v", res)
		}
	})
	app.Settle()
	if h.shown() || h.deleted != 0 {
		t.Fatal("agent cancel failed")
	}
	app.Post(func() { act("open") })
	app.Settle()
	app.Post(func() {
		if res := act("confirm"); !res.OK {
			t.Fatalf("confirm: %+v", res)
		}
	})
	app.Settle()
	if h.shown() || h.deleted != 1 {
		t.Fatalf("agent confirm: shown=%v deleted=%d", h.shown(), h.deleted)
	}
	want := []string{
		"open:imperative:agent", "closed:closePress:agent",
		"open:imperative:agent", "closed:select:agent",
	}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestAlertDialogAgentNeedsConfirmation(t *testing.T) {
	approve := false
	h := start(t, alertdialog.Root{DefaultOpen: true, Confirm: "Deletes the project"}, agent.Options{
		Allow: func(_ context.Context, a agent.Action) (bool, error) { return a.Confirm == "" || approve, nil },
	})
	h.app.Post(func() {
		res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Delete project", Action: "confirm"}})
		if res.OK || res.Error.Code != "refused" || !strings.Contains(res.Error.Message, "Deletes the project") {
			t.Fatalf("unapproved confirm: %+v", res)
		}
		approve = true
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Delete project", Action: "confirm"}}); !res.OK {
			t.Fatalf("approved confirm: %+v", res)
		}
	})
	h.app.Settle()
	if h.deleted != 1 || h.shown() {
		t.Fatalf("approved confirm: deleted=%d shown=%v", h.deleted, h.shown())
	}
}

func TestAlertDialogInsideAgentConfirm(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return agent.Confirm{Message: "Destructive", Children: []core.Node{
			alertdialog.Root{Label: "Reset", DefaultOpen: true, Children: []core.Node{
				alertdialog.Content{View: core.View{Children: []core.Node{
					alertdialog.Action{View: core.View{Children: text("Reset")}},
				}}},
			}},
		}}
	}, contract.Desktop)
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Reset", Action: "confirm"}})
		if res.OK || res.Error.Code != "needs_confirmation" {
			t.Fatalf("confirm inside agent.Confirm: %+v", res)
		}
	})
	app.Settle()
}

func TestAlertDialogPatternAndAgentReady(t *testing.T) {
	h := start(t, alertdialog.Root{Confirm: "Deletes the project"}, agent.Options{})
	contract.CheckPattern(t, h.app, contract.PatternAlertDialog, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Delete project"},
		Components: []contract.ComponentCheck{{
			Ref: "Delete project", Kind: "alertdialog", State: map[string]any{"open": false},
			Actions: []string{"cancel", "close", "confirm", "open", "setOpen", "toggle"},
		}},
		ConfirmSteps: []agent.Step{{Ref: "Delete project", Action: "confirm"}},
	})
}
