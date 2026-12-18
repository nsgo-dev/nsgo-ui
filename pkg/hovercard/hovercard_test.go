package hovercard_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/hovercard"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tooltip"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

type harness struct {
	app      *nsgotest.App
	bridge   *agent.Bridge
	changes  []string
	followed int
}

func (h *harness) card(root hovercard.Root) core.Node {
	root.Label = "Ada Lovelace"
	root.OnOpenChange = func(open bool, d *primitive.Details) {
		state := "closed"
		if open {
			state = "open"
		}
		h.changes = append(h.changes, state+":"+d.Reason.String()+":"+d.Source.String())
	}
	root.Children = []core.Node{
		hovercard.Trigger{View: core.View{TestID: "trigger", Children: []core.Node{
			nsgoui.Button{Label: "@ada", Text: "@ada", OnPress: func() {}},
		}}},
		hovercard.Content{View: core.View{TestID: "card", Style: core.Style{Width: core.Pt(160)}, Children: []core.Node{
			core.Text{Content: "Ada Lovelace"},
			nsgoui.Button{Label: "Follow", Text: "Follow", OnPress: func() { h.followed++ }},
		}}},
	}
	return root
}

func start(t *testing.T, body func(h *harness) core.Node) *harness {
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			body(h),
			core.View{TestID: "away", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, OnMouseEnter: func(core.MouseEvent) {},
				Style: core.Style{Margin: core.Edges{Top: 250}}, Children: text("Away")},
		}}
	}, contract.Desktop)
	return h
}

func (h *harness) shown() bool { return h.app.Exists("id:card") }

func TestHoverCardStaysOpenOverContent(t *testing.T) {
	h := start(t, func(h *harness) core.Node { return h.card(hovercard.Root{OpenDelay: 300 * time.Millisecond}) })
	app := h.app
	app.Hover("id:trigger")
	app.Advance(299 * time.Millisecond)
	if h.shown() {
		t.Fatal("card opened before its delay")
	}
	app.Advance(time.Millisecond)
	if !h.shown() {
		t.Fatal("card did not open after its delay")
	}
	if app.Find("label:@ada").Focused || app.Find("label:Follow").Focused {
		t.Fatal("opening the card moved focus")
	}
	app.Hover("id:card")
	app.Advance(2 * time.Second)
	if !h.shown() {
		t.Fatal("card closed while the pointer was on it")
	}
	app.Hover("id:away")
	app.Advance(300 * time.Millisecond)
	if h.shown() {
		t.Fatal("card did not close after the pointer left")
	}
	want := []string{"open:hover:mouse", "closed:hover:mouse"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestHoverCardEscapeOutsidePressAndFocus(t *testing.T) {
	h := start(t, func(h *harness) core.Node { return h.card(hovercard.Root{}) })
	app := h.app
	app.Focus("label:@ada")
	if !h.shown() {
		t.Fatal("focus did not open the card")
	}
	app.Key("escape")
	if h.shown() || !app.Find("label:@ada").Focused {
		t.Fatal("Escape did not close the card and keep focus on the trigger")
	}
	app.Focus("id:away")
	app.Hover("id:trigger")
	app.Advance(time.Second)
	if !h.shown() {
		t.Fatal("hover did not reopen the card")
	}
	app.PressAt("id:away", core.Point{X: 5, Y: 5})
	if h.shown() {
		t.Fatal("outside press did not close the card")
	}
	want := []string{"open:focus:keyboard", "closed:escapeKey:keyboard", "open:hover:mouse", "closed:outsidePress:touch"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestHoverCardSharesTooltipGroup(t *testing.T) {
	h := start(t, func(h *harness) core.Node {
		return tooltip.Group{Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
				h.card(hovercard.Root{}),
				tooltip.Root{Label: "Help tip", Children: []core.Node{
					tooltip.Trigger{View: core.View{TestID: "help", Children: text("Help")}},
					tooltip.Content{View: core.View{TestID: "tip", Children: text("Help tip")}},
				}},
			}},
		}}
	})
	app := h.app
	app.Hover("id:trigger")
	app.Advance(time.Second)
	app.Hover("id:help")
	if !app.Exists("id:tip") || h.shown() {
		t.Fatalf("group: tip shown=%v card shown=%v, want only the tooltip", app.Exists("id:tip"), h.shown())
	}
}

func TestHoverCardInsideDialogClosesFirstOnEscape(t *testing.T) {
	h := start(t, func(h *harness) core.Node {
		return dialog.Root{Label: "People", DefaultOpen: true, Children: []core.Node{
			dialog.Content{View: core.View{TestID: "panel", Children: []core.Node{h.card(hovercard.Root{})}}},
		}}
	})
	app := h.app
	app.Focus("label:@ada")
	if !h.shown() {
		t.Fatal("focus did not open the card inside the dialog")
	}
	app.Key("escape")
	if h.shown() || !app.Exists("id:panel") {
		t.Fatal("Escape did not close only the card")
	}
	app.Key("escape")
	if app.Exists("id:panel") {
		t.Fatal("second Escape did not close the dialog")
	}
}

func TestHoverCardPattern(t *testing.T) {
	h := start(t, func(h *harness) core.Node { return h.card(hovercard.Root{}) })
	contract.CheckPattern(t, h.app, contract.PatternHoverCard, contract.PatternOptions{Trigger: "label:@ada", Content: "id:card"})
	want := []string{"open:hover:mouse", "closed:hover:mouse", "open:focus:keyboard", "closed:escapeKey:keyboard"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestHoverCardAgentOpenCloseAndReveals(t *testing.T) {
	h := start(t, func(h *harness) core.Node { return h.card(hovercard.Root{}) })
	app := h.app
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"@ada", "Ada Lovelace"},
		HiddenLabels:   []string{"Follow"},
		Components: []contract.ComponentCheck{{
			Ref: "Ada Lovelace", Kind: "hovercard", State: map[string]any{"open": false},
			Actions: []string{"close", "open", "setOpen", "toggle"},
		}},
		Reveals: []contract.RevealCheck{{Step: agent.Step{Ref: "Follow", Action: "press"}, Shown: []string{"id:card"}}},
	})
	if h.followed != 1 {
		t.Fatalf("followed = %d after the reveal", h.followed)
	}
	app.Post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Ada Lovelace", Action: "close"}}); !res.OK {
			t.Fatalf("close: %+v", res)
		}
	})
	app.Settle()
	if h.shown() {
		t.Fatal("agent close did not hide the card")
	}
	app.Post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Ada Lovelace", Action: "open"}}); !res.OK {
			t.Fatalf("open: %+v", res)
		}
	})
	app.Settle()
	if !h.shown() {
		t.Fatal("agent open did not show the card")
	}
	want := []string{"open:imperative:agent", "closed:imperative:agent", "open:imperative:agent"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}
