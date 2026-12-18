package popover_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

type harness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	changes []string
	applied int
}

func start(t *testing.T, root popover.Root) *harness {
	h := &harness{}
	root.Label = "Filters"
	root.OnOpenChange = func(open bool, d *primitive.Details) {
		state := "closed"
		if open {
			state = "open"
		}
		h.changes = append(h.changes, state+":"+d.Reason.String()+":"+d.Source.String())
	}
	root.Children = []core.Node{
		popover.Trigger{View: core.View{TestID: "trigger", Children: text("Filters")}},
		popover.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(120)}, Children: []core.Node{
			nsgoui.Button{Label: "Apply", Text: "Apply", OnPress: func() { h.applied++ }},
			popover.Close{View: core.View{TestID: "close", Children: text("Done")}},
		}}},
	}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			root,
			core.View{TestID: "page", Style: core.Style{Margin: core.Edges{Top: 200}}, Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Elsewhere")},
		}}
	}, contract.Desktop)
	return h
}

func (h *harness) shown() bool { return len(h.app.Query("id:panel")) == 1 }

func TestPopoverToggleEscapeAndFocusReturn(t *testing.T) {
	h := start(t, popover.Root{})
	app := h.app

	if h.shown() {
		t.Fatal("closed popover is shown")
	}
	app.Focus("id:trigger")
	app.Press("id:trigger")
	if !h.shown() || !app.Find("id:panel").Focused || app.Find("id:panel").Props.Role != core.RoleDialog {
		t.Fatal("popover did not open with the panel focused")
	}
	app.Key("escape")
	if h.shown() || !app.Find("id:trigger").Focused {
		t.Fatal("Escape did not close the popover and return focus")
	}
	app.Press("id:trigger")
	app.Press("id:trigger")
	if h.shown() {
		t.Fatal("second trigger press did not close the popover")
	}
	app.Press("id:trigger")
	app.Press("id:close")
	if h.shown() || !app.Find("id:trigger").Focused {
		t.Fatal("Close did not close the popover and return focus")
	}
	want := []string{
		"open:triggerPress:touch", "closed:escapeKey:keyboard", "open:triggerPress:touch", "closed:triggerPress:touch", "open:triggerPress:touch", "closed:closePress:touch",
	}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestPopoverOutsidePressKeepsFocus(t *testing.T) {
	h := start(t, popover.Root{})
	app := h.app
	app.Focus("id:trigger")
	app.Press("id:trigger")
	app.Focus("id:page")
	app.PressAt("id:page", core.Point{X: 5, Y: 5})
	if h.shown() {
		t.Fatal("outside press did not close the popover")
	}
	if app.Find("id:trigger").Focused {
		t.Fatal("outside press returned focus to the trigger")
	}
	if got := h.changes[len(h.changes)-1]; got != "closed:outsidePress:touch" {
		t.Fatalf("last change = %q", got)
	}
}

func TestPopoverNoCloseOptions(t *testing.T) {
	h := start(t, popover.Root{DefaultOpen: true, NoCloseOnEscape: true, NoCloseOnOutsidePress: true})
	h.app.Key("escape")
	h.app.PressAt("id:page", core.Point{X: 5, Y: 5})
	if !h.shown() {
		t.Fatal("popover closed")
	}
}

func TestPopoverAgentOpenAndReveals(t *testing.T) {
	h := start(t, popover.Root{})
	app := h.app
	app.Post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Apply", Action: "press"}}); !res.OK {
			t.Fatalf("press inside closed popover: %+v", res)
		}
	})
	app.Settle()
	if !h.shown() || h.applied != 1 {
		t.Fatalf("reveal: shown=%v applied=%d", h.shown(), h.applied)
	}
	app.Post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Filters", Action: "close"}, {Ref: "Filters", Action: "expect", Args: []any{false}}}); !res.OK {
			t.Fatalf("close: %+v", res)
		}
	})
	app.Settle()
	if h.shown() {
		t.Fatal("agent close did not hide the popover")
	}
}

func TestPopoverPatternAndAgentReady(t *testing.T) {
	h := start(t, popover.Root{})
	contract.CheckPattern(t, h.app, contract.PatternPopover, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Filters"},
		HiddenLabels:   []string{"Apply"},
		Components: []contract.ComponentCheck{{
			Ref: "Filters", Kind: "popover", State: map[string]any{"open": false},
			Actions: []string{"close", "open", "setOpen", "toggle"},
		}},
		Reveals: []contract.RevealCheck{{Step: agent.Step{Ref: "Apply", Action: "press"}, Shown: []string{"id:panel"}}},
	})
	if h.applied != 1 {
		t.Fatalf("applied = %d after the reveal", h.applied)
	}
}

func TestPopoverOnlyHidesItsContentFromAgents(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return popover.Root{Label: "Share", Children: []core.Node{
			popover.Trigger{View: core.View{Children: text("Share")}},
			nsgoui.Button{Label: "Beside", Text: "Beside", OnPress: func() {}},
			popover.Content{View: core.View{Children: []core.Node{
				nsgoui.Button{Label: "Inside", Text: "Inside", OnPress: func() {}},
			}}},
		}}
	}, contract.Desktop)
	app.Post(func() {
		var labels []string
		for _, c := range bridge.Snapshot() {
			labels = append(labels, c.Label)
		}
		if !slices.Equal(labels, []string{"Share", "Beside"}) {
			t.Fatalf("snapshot = %v, want [Share Beside]", labels)
		}
	})
	app.Settle()
}
