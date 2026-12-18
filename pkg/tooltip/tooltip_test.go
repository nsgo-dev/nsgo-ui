package tooltip_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tooltip"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

type harness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	changes []string
}

func (h *harness) record(open bool, d *primitive.Details) {
	state := "closed"
	if open {
		state = "open"
	}
	h.changes = append(h.changes, state+":"+d.Reason.String()+":"+d.Source.String())
}

func (h *harness) tip(name string) core.Node {
	return tooltip.Root{Label: name + " tip", OnOpenChange: h.record, Children: []core.Node{
		tooltip.Trigger{View: core.View{TestID: name, Children: []core.Node{
			nsgoui.Button{Label: name, Text: name, OnPress: func() {}},
		}}},
		tooltip.Content{View: core.View{TestID: name + "-tip", Children: text(name + " tip")}},
	}}
}

func start(t *testing.T, body func(h *harness) core.Node) *harness {
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300), Padding: core.Edges{Top: 60, Left: 60}}, Children: []core.Node{
			body(h),
			core.View{TestID: "away", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Style: core.Style{Margin: core.Edges{Top: 100}}, OnMouseEnter: func(core.MouseEvent) {}, Children: text("Away")},
		}}
	}, contract.Desktop)
	return h
}

func (h *harness) shown(id string) bool { return h.app.Exists("id:" + id) }

func TestTooltipHoverDelays(t *testing.T) {
	h := start(t, func(h *harness) core.Node { return h.tip("bold") })
	app := h.app
	if h.shown("bold-tip") {
		t.Fatal("closed tooltip is shown")
	}
	app.Hover("id:bold")
	app.Advance(599 * time.Millisecond)
	if h.shown("bold-tip") {
		t.Fatal("tooltip opened before its delay")
	}
	app.Advance(time.Millisecond)
	if !h.shown("bold-tip") {
		t.Fatal("tooltip did not open after its delay")
	}
	if app.Find("id:bold-tip").Props.Label != "bold tip" {
		t.Fatalf("content label = %q", app.Find("id:bold-tip").Props.Label)
	}
	// The pointer may cross to the tooltip.
	app.Hover("id:bold-tip")
	app.Advance(time.Second)
	if !h.shown("bold-tip") {
		t.Fatal("hovering the tooltip closed it")
	}
	app.Hover("id:away")
	app.Advance(299 * time.Millisecond)
	if !h.shown("bold-tip") {
		t.Fatal("tooltip closed before its close delay")
	}
	app.Advance(time.Millisecond)
	if h.shown("bold-tip") {
		t.Fatal("tooltip did not close after leaving")
	}
	want := []string{"open:hover:mouse", "closed:hover:mouse"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestTooltipFocusPressAndEscape(t *testing.T) {
	h := start(t, func(h *harness) core.Node { return h.tip("bold") })
	app := h.app
	app.Focus("label:bold")
	if !h.shown("bold-tip") {
		t.Fatal("focus did not open the tooltip at once")
	}
	if app.Find("label:bold").Focused != true {
		t.Fatal("tooltip took focus from its trigger")
	}
	app.Key("escape")
	if h.shown("bold-tip") {
		t.Fatal("Escape did not close the tooltip")
	}
	app.Focus("id:away")
	app.Hover("id:bold")
	app.Advance(time.Second)
	app.MouseDown("label:bold", core.MouseButtonLeft)
	app.MouseUp("label:bold", core.MouseButtonLeft)
	if h.shown("bold-tip") {
		t.Fatalf("pressing the trigger did not close the tooltip: %v", h.changes)
	}
	app.Advance(time.Second)
	if h.shown("bold-tip") {
		t.Fatal("the tooltip reopened while the pointer stayed after a press")
	}
	want := []string{"open:focus:keyboard", "closed:escapeKey:keyboard", "open:hover:mouse", "closed:triggerPress:mouse"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestTooltipGroupShowsOneAndSkipsDelay(t *testing.T) {
	h := start(t, func(h *harness) core.Node {
		return tooltip.Group{Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{h.tip("bold"), h.tip("italic")}},
		}}
	})
	app := h.app
	app.Hover("id:bold")
	app.Advance(600 * time.Millisecond)
	if !h.shown("bold-tip") {
		t.Fatal("first tooltip did not open")
	}
	app.Hover("id:italic")
	if !h.shown("italic-tip") {
		t.Fatal("warm group did not open the next tooltip at once")
	}
	if h.shown("bold-tip") {
		t.Fatal("two tooltips of a group are open")
	}
}

func TestTooltipInsideDialogClosesFirstOnEscape(t *testing.T) {
	h := start(t, func(h *harness) core.Node {
		return dialog.Root{Label: "Edit", DefaultOpen: true, Children: []core.Node{
			dialog.Content{View: core.View{TestID: "panel", Children: []core.Node{
				h.tip("bold"),
				nsgoui.Button{Label: "Save", Text: "Save", OnPress: func() {}},
			}}},
		}}
	})
	app := h.app
	app.Focus("label:bold")
	if !h.shown("bold-tip") {
		t.Fatal("focus did not open the tooltip inside the dialog")
	}
	app.Key("escape")
	if h.shown("bold-tip") || !h.shown("panel") {
		t.Fatalf("Escape: tooltip shown=%v dialog shown=%v, want only the tooltip closed", h.shown("bold-tip"), h.shown("panel"))
	}
	app.Key("escape")
	if h.shown("panel") {
		t.Fatal("second Escape did not close the dialog")
	}
}

func TestTooltipPattern(t *testing.T) {
	h := start(t, func(h *harness) core.Node { return h.tip("bold") })
	contract.CheckPattern(t, h.app, contract.PatternTooltip, contract.PatternOptions{Trigger: "label:bold", Content: "id:bold-tip"})
	want := []string{"open:hover:mouse", "closed:hover:mouse", "open:focus:keyboard", "closed:escapeKey:keyboard"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestTooltipDescribesTriggerForAgents(t *testing.T) {
	h := start(t, func(h *harness) core.Node { return h.tip("bold") })
	app := h.app
	if got := app.Find("id:bold").Props.Description; got != "bold tip" {
		t.Fatalf("trigger description = %q", got)
	}
	app.Post(func() {
		snap := h.bridge.Snapshot()
		if len(snap) != 1 || snap[0].Label != "bold" || snap[0].Description != "bold tip" {
			t.Fatalf("closed snapshot = %+v, want the described button alone", snap)
		}
	})
	app.Settle()
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"bold"},
		HiddenLabels:   []string{"bold tip"},
	})

	app.Focus("label:bold")
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "bold tip", Kind: "tooltip", State: map[string]any{"open": true},
			Actions: []string{"close", "open", "setOpen", "toggle"},
		}},
	})
	app.Post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "bold tip", Action: "close"}}); !res.OK {
			t.Fatalf("close: %+v", res)
		}
	})
	app.Settle()
	if h.shown("bold-tip") {
		t.Fatal("agent close did not hide the tooltip")
	}
}

func TestTooltipDisabledAndControlled(t *testing.T) {
	var open *core.Signal[bool]
	var off *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, false)
		off = core.NewSignal(cx, true)
		return core.View{Style: core.Style{Padding: core.Edges{Top: 60}}, Children: []core.Node{
			tooltip.Root{Label: "Tip", Open: open.Get, Disabled: off.Get,
				OnOpenChange: func(v bool, _ *primitive.Details) { open.Set(v) },
				Children: []core.Node{
					tooltip.Trigger{View: core.View{TestID: "t", Children: text("T")}},
					tooltip.Content{View: core.View{TestID: "tip", Children: text("Tip")}},
				}},
		}}
	}, contract.Desktop)
	app.Hover("id:t")
	app.Advance(time.Second)
	if app.Exists("id:tip") {
		t.Fatal("disabled tooltip opened")
	}
	app.Post(func() { off.Set(false) })
	app.HoverOut()
	app.Hover("id:t")
	app.Advance(time.Second)
	if !open.Get() || !app.Exists("id:tip") {
		t.Fatal("controlled tooltip did not open")
	}
	app.Post(func() { open.Set(false) })
	app.Settle()
	if app.Exists("id:tip") {
		t.Fatal("controlled tooltip did not close")
	}
}

func TestTooltipBeforeDialogKeepsItsFocusTrap(t *testing.T) {
	h := start(t, func(h *harness) core.Node {
		return core.View{Children: []core.Node{
			h.tip("bold"),
			dialog.Root{Label: "Rename", Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "trigger", Children: text("Rename")}},
				dialog.Content{View: core.View{TestID: "panel", Children: []core.Node{
					dialog.Close{View: core.View{Children: text("Done")}},
				}}},
			}},
		}}
	})
	// Tab past the dialog's last control reaches the tooltip's trigger,
	// which opens the tooltip; the dialog still takes the focus back.
	contract.CheckPattern(t, h.app, contract.PatternDialog, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	if h.shown("bold-tip") {
		t.Fatal("the tooltip stayed open")
	}
}

func TestTooltipArrowSideAndComplete(t *testing.T) {
	var complete []bool
	var st primitive.PopupState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300), Padding: core.Edges{Top: 100, Left: 100}}, Children: []core.Node{
			tooltip.Root{Label: "Tip", OnOpenChangeComplete: func(open bool) { complete = append(complete, open) }, Children: []core.Node{
				tooltip.Trigger{View: core.View{TestID: "t", Style: core.Style{Width: core.Pt(40), Height: core.Pt(20)}, Children: text("T")}},
				tooltip.Content{SideOffset: 6, View: core.View{TestID: "tip", Style: core.Style{Width: core.Pt(60), Height: core.Pt(20)}, Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node { st = tooltip.StateOf(cx); return nil }),
					tooltip.Arrow{View: core.View{TestID: "arrow", Style: core.Style{Width: core.Pt(8), Height: core.Pt(4)}}},
				}}},
			}},
		}}
	}, contract.Desktop)
	app.Focus("id:t")
	if !app.Exists("id:tip") {
		t.Fatal("focus did not open the tooltip")
	}
	pos := st.Position()
	if pos.Side != behavior.SideTop || pos.ArrowOffset != 26 || pos.ArrowClamped {
		t.Fatalf("position = %+v", pos)
	}
	tip, arrow := app.Find("id:tip").Bounds(), app.Find("id:arrow").Bounds()
	if arrow.Origin.Y != tip.Origin.Y+tip.Size.Height || arrow.Origin.X != tip.Origin.X+26 {
		t.Fatalf("arrow %+v under tip %+v", arrow, tip)
	}
	app.Key("escape")
	if !slices.Equal(complete, []bool{true, false}) {
		t.Fatalf("OnOpenChangeComplete = %v", complete)
	}
}
