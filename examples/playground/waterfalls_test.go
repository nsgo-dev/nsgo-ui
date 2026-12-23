package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestWaterfallsSection(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return waterfallsSection(newTheme(cx))
	}, contract.Desktop, nsgotest.Size(1024, 600))

	// The document starts expanded: collapse it so the top-level rows
	// show, the first a collapsed branch.
	app.Press("id:waterfall-document-toggle")
	contract.CheckPattern(t, app, contract.PatternTreeGrid, contract.PatternOptions{
		Selector: "id:waterfall",
		Items:    ids("waterfall-document", "waterfall-hero", "waterfall-analytics", "waterfall-beacon"),
	})
	// The cells take the Tab stop once the focus moves into them.
	app.Key("down")
	app.Key("right")
	contract.CheckRTL(t, app, contract.PatternOptions{Items: ids("waterfall-hero-name", "waterfall-hero-time")})

	app.Press("id:waterfall-zoom-in")
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Waterfall > Page load", "Waterfall > Zoom in", "Waterfall > Fit"},
		Components: []contract.ComponentCheck{{
			Ref: "Page load", Kind: "waterfall",
			State:   map[string]any{"range": map[string]any{"start": 410.0, "end": 1230.0}},
			Actions: []string{"clear", "collapse", "collapseAll", "expand", "expandAll", "fit", "pan", "setRange", "setValue", "zoom"},
			Items:   []string{"document", "hero", "analytics", "beacon"},
		}},
	})
	if got := app.Find("id:waterfall-hero-bar").Props.Label; got != "Start 340 ms, duration 520 ms" {
		t.Fatalf("the hero bar reads %q", got)
	}
	if !app.Exists("id:waterfall-document-load") || !app.Exists("id:waterfall-hero-load") {
		t.Fatal("expected distinct per-row load mark TestIDs")
	}
	app.Press("id:waterfall-fit")
	if !app.Exists("id:waterfall-axis >> text:1.5 s") {
		t.Fatalf("the axis does not reach 1.5 s after Fit\n%s", app.Dump())
	}
}
