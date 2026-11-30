package main

import (
	"context"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
)

func TestPlaygroundPlatformAndCanvas(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Root(cx)
	}, contract.Desktop, nsgotest.Size(1180, 14000))
	changes := contract.Changes(app, bridge)
	act := func(ref, action string, args ...any) {
		t.Helper()
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Platform and Canvas > " + ref, Action: action, Args: args}}); !res.OK {
			t.Fatalf("%s %s: %+v", ref, action, res.Error)
		}
		app.Settle()
	}
	text := func(id string) string { return app.Find(id).Text }

	// The pickers are a segmented control and a radio group, mirrored
	// right to left; they end on the defaults.
	scheme := contract.PatternOptions{Selector: "id:scheme", Items: []string{"id:scheme-system", "id:scheme-light", "id:scheme-dark"}}
	contract.CheckPattern(t, app, contract.PatternSegmented, scheme)
	contract.CheckRTL(t, app, scheme)
	density := contract.PatternOptions{Items: []string{"id:density-comfortable", "id:density-compact"}}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, density)
	contract.CheckRTL(t, app, density)
	app.Press("id:density-comfortable")
	changes.All()

	// Appearance: Dark forces the app dark and is kept.
	app.Press("id:scheme-dark")
	if got := text("id:scheme-resolved"); got != "Showing dark, chosen here" {
		t.Fatalf("scheme %q", got)
	}
	if raw, _ := app.Storage().GetItem("playground.scheme"); raw != `"dark"` {
		t.Fatalf("scheme stored %q", raw)
	}
	app.Press("id:scheme-system")
	if got := text("id:scheme-resolved"); got != "Showing light, following the system" {
		t.Fatalf("scheme %q", got)
	}

	// Density: a second window follows the first.
	app.Press("id:density-window")
	other := app.Surface("title:Density")
	app.Press("id:density-compact")
	if !other.Find("id:density-other-compact").Props.Checked {
		t.Fatal("the other window did not follow")
	}
	other.Press("id:density-other-comfortable")
	if !app.Find("id:density-comfortable").Props.Checked {
		t.Fatal("the first window did not follow")
	}

	// Composer: the pointer of a desktop hovers.
	if got := text("id:composer-status-text"); got != "Pointer mouse, can hover · keyboard hidden" {
		t.Fatalf("composer %q", got)
	}

	// Flow: the zoom keys zoom and announce.
	app.Focus("id:flow")
	app.Key("=")
	if got := text("id:flow-zoom"); got != "125%" {
		t.Fatalf("zoom %q", got)
	}
	contract.Announced(t, app, "Flow at 125 percent")
	changes.Expect(t, contract.ChangeCheck{Label: "Flow", Key: "zoom", After: 1.25, Reason: "zoomKey", Source: "keyboard"})
	app.Key("0")
	// Connect Prompt to Summary by keyboard, undo it and redo it.
	app.Focus("id:flow-prompt")
	app.Key("c")
	app.Key("right")
	app.Key("down")
	app.Key("enter")
	contract.Announced(t, app, "Connected Prompt output to Summary input")
	if got := app.Find("id:flow-prompt").Props.Label; got != "Prompt, connected to Answer and Summary" {
		t.Fatalf("prompt label %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Flow", Key: "edges", Reason: "keyboard"})
	app.Key("mod+z")
	if got := app.Find("id:flow-prompt").Props.Label; got != "Prompt, connected to Answer" {
		t.Fatalf("after undo %q", got)
	}
	contract.Announced(t, app, "Undo Connect Prompt output to Summary input")
	app.Press("id:flow-redo")
	if got := app.Find("id:flow-prompt").Props.Label; !strings.HasSuffix(got, "Answer and Summary") {
		t.Fatalf("after redo %q", got)
	}
	// A pointer drags from Answer's output to Summary's input.
	app.DragTo("id:flow-answer-out", "id:flow-summary-in")
	if got := app.Find("id:flow-answer").Props.Label; got != "Answer, connected to Summary" {
		t.Fatalf("answer %q", got)
	}
	// A node dragged moves, and the move undoes.
	before := app.Find("id:flow-summary").Frame.Origin
	app.Drag("id:flow-summary", core.Point{X: 40, Y: 10})
	if after := app.Find("id:flow-summary").Frame.Origin; after.X != before.X+40 {
		t.Fatalf("summary moved from %v to %v", before, after)
	}
	app.Press("id:flow-undo")
	if after := app.Find("id:flow-summary").Frame.Origin; after != before {
		t.Fatalf("undo move: %v", after)
	}

	// Agents fit, zoom, connect and undo.
	act("Flow", "fit")
	if got := text("id:flow-zoom"); got == "100%" {
		t.Fatalf("fit kept %q", got)
	}
	act("Flow", "zoomTo", 2)
	changes.All()
	act("Flow", "connect", "Answer", "Review")
	changes.Expect(t, contract.ChangeCheck{Label: "Flow", Key: "edges", Reason: "imperative", Source: "agent"})
	act("Flow", "undo")
	act("Flow", "fit")
	if got := app.Find("id:flow-answer").Props.Label; got != "Answer, connected to Summary" {
		t.Fatalf("agent undo %q", got)
	}
	if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Platform and Canvas > Flow", Action: "connect", Args: []any{"Summary", "Prompt"}}}); res.OK {
		t.Fatal("connected an input-only node")
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Platform and Canvas > Flow", Kind: "canvas", Actions: []string{"fit", "zoomTo", "connect", "undo", "redo"}}},
	})
}
