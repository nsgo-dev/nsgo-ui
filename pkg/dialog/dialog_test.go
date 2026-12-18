package dialog_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

type harness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	changes []string
	saved   int
}

func start(t *testing.T, root dialog.Root) *harness {
	h := &harness{}
	root.OnOpenChange = func(open bool, d *primitive.Details) {
		state := "closed"
		if open {
			state = "open"
		}
		h.changes = append(h.changes, state+":"+d.Reason.String()+":"+d.Source.String())
	}
	root.Label = "Rename"
	root.Children = []core.Node{
		dialog.Trigger{View: core.View{TestID: "trigger", Children: text("Rename")}},
		dialog.Backdrop{View: core.View{TestID: "backdrop"}},
		dialog.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(200), Height: core.Pt(100)}, Children: []core.Node{
			dialog.Title{View: core.View{TestID: "title", Children: text("Rename file")}},
			dialog.Description{View: core.View{TestID: "desc", Children: text("Pick a new name.")}},
			nsgoui.Button{Label: "Save", Text: "Save", OnPress: func() { h.saved++ }},
			dialog.Close{View: core.View{TestID: "close", Children: text("Done")}},
		}}},
	}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			core.View{TestID: "page", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Page")},
			root,
		}}
	}, contract.Desktop)
	return h
}

func (h *harness) shown(id string) bool {
	return len(h.app.Query("id:"+id)) == 1
}

func TestDialogOpensFocusesAndClosesOnEscape(t *testing.T) {
	h := start(t, dialog.Root{})
	app := h.app

	if h.shown("panel") {
		t.Fatal("closed dialog content is shown")
	}
	trigger := app.Find("id:trigger")
	if trigger.Props.Role != core.RoleButton || trigger.Props.Expanded {
		t.Fatalf("trigger props = %+v", trigger.Props)
	}

	app.Focus("id:trigger")
	app.Press("id:trigger")
	if !h.shown("panel") || !app.Find("id:trigger").Props.Expanded {
		t.Fatal("dialog did not open")
	}
	panel := app.Find("id:panel")
	if panel.Props.Role != core.RoleDialog || !panel.Focused {
		t.Fatalf("panel role=%v focused=%v", panel.Props.Role, panel.Focused)
	}

	// Focus stays inside the modal panel.
	app.Key("tab")
	app.Key("tab")
	app.Key("tab")
	if app.Find("id:page").Focused {
		t.Fatal("focus escaped the modal dialog")
	}

	app.Key("escape")
	if h.shown("panel") {
		t.Fatal("Escape did not close the dialog")
	}
	if !app.Find("id:trigger").Focused {
		t.Fatal("focus did not return to the trigger")
	}
	want := []string{"open:triggerPress:touch", "closed:escapeKey:keyboard"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestDialogBackdropAndClose(t *testing.T) {
	h := start(t, dialog.Root{})
	app := h.app

	app.Press("id:trigger")
	app.Press("id:backdrop")
	if h.shown("panel") {
		t.Fatal("backdrop press did not close the dialog")
	}
	app.Press("id:trigger")
	app.Press("id:close")
	if h.shown("panel") {
		t.Fatal("Close did not close the dialog")
	}
	want := []string{"open:triggerPress:touch", "closed:backdropPress:touch", "open:triggerPress:touch", "closed:closePress:touch"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestDialogNoCloseOptions(t *testing.T) {
	h := start(t, dialog.Root{DefaultOpen: true, NoCloseOnEscape: true, NoCloseOnBackdropPress: true})
	app := h.app
	app.Key("escape")
	app.Press("id:backdrop")
	if !h.shown("panel") || len(h.changes) != 0 {
		t.Fatalf("dialog closed: changes=%v", h.changes)
	}
}

func TestDialogCancelKeepsItOpen(t *testing.T) {
	h := &harness{}
	var app *nsgotest.App
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return dialog.Root{
			DefaultOpen:  true,
			OnOpenChange: func(_ bool, d *primitive.Details) { d.Cancel() },
			Children: []core.Node{
				dialog.Content{View: core.View{TestID: "panel", Children: text("Body")}},
			},
		}
	}, contract.Desktop)
	h.app = app
	app.Key("escape")
	if !h.shown("panel") {
		t.Fatal("canceled change closed the dialog")
	}
}

func TestDialogControlled(t *testing.T) {
	var open *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, false)
		return dialog.Root{
			Open:         open.Get,
			OnOpenChange: func(v bool, _ *primitive.Details) { open.Set(v) },
			Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "trigger", Children: text("Open")}},
				dialog.Content{View: core.View{TestID: "panel", Children: text("Body")}},
			},
		}
	}, contract.Desktop)
	app.Press("id:trigger")
	if !open.Get() || len(app.Query("id:panel")) != 1 {
		t.Fatal("controlled dialog did not open")
	}
	app.Post(func() { open.Set(false) })
	app.Settle()
	if len(app.Query("id:panel")) != 0 {
		t.Fatal("controlled dialog did not close")
	}
}

func TestDialogAgentOpenCloseAndReveals(t *testing.T) {
	h := start(t, dialog.Root{})
	app := h.app

	app.Post(func() {
		res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Rename", Action: "open"}})
		if !res.OK || len(res.Changes) != 1 || res.Changes[0].Key != "open" || res.Changes[0].Source != "agent" {
			t.Fatalf("open: %+v", res)
		}
	})
	app.Settle()
	if !h.shown("panel") {
		t.Fatal("agent open did not show the dialog")
	}
	app.Post(func() {
		res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Rename", Action: "close"}})
		if !res.OK {
			t.Fatalf("close: %+v", res)
		}
	})
	app.Settle()
	if h.shown("panel") {
		t.Fatal("agent close did not hide the dialog")
	}

	// Pressing a button inside the closed dialog reveals it first.
	app.Post(func() {
		res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}})
		if !res.OK {
			t.Fatalf("press inside closed dialog: %+v", res)
		}
	})
	app.Settle()
	if !h.shown("panel") || h.saved != 1 {
		t.Fatalf("reveal: shown=%v saved=%d", h.shown("panel"), h.saved)
	}
	want := []string{"open:imperative:agent", "closed:imperative:agent", "open:imperative:agent"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestDialogTitleLabelsPanel(t *testing.T) {
	h := start(t, dialog.Root{DefaultOpen: true})
	panel := h.app.Find("id:panel")
	if panel.Props.Label != "Rename file" {
		t.Fatalf("panel label = %q, want the title", panel.Props.Label)
	}
	if h.app.Find("id:title").Props.Role != core.RoleHeader {
		t.Fatal("title role")
	}
}

func TestDialogPatternAndAgentReady(t *testing.T) {
	h := start(t, dialog.Root{})
	contract.CheckPattern(t, h.app, contract.PatternDialog, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Rename"},
		HiddenLabels:   []string{"Save"},
		Components: []contract.ComponentCheck{{
			Ref: "Rename", Kind: "dialog", State: map[string]any{"open": false},
			Actions: []string{"close", "open", "setOpen", "toggle"},
		}},
		Reveals: []contract.RevealCheck{{Step: agent.Step{Ref: "Save", Action: "press"}, Shown: []string{"id:panel"}}},
	})
	if h.saved != 1 {
		t.Fatalf("saved = %d after the reveal", h.saved)
	}
}
