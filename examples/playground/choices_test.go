package main

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestChoicesSection(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return choicesSection(newTheme(cx))
	}, contract.Desktop)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Toppings", Kind: "checkboxgroup", Items: []string{"cheese", "olives", "anchovies"}},
			{Ref: "All toppings", Kind: "checkbox", State: map[string]any{"indeterminate": true}},
			{Ref: "Consent", Kind: "switch", State: map[string]any{"checked": false}},
			{Ref: "Price", Kind: "slider", State: map[string]any{"min": 0.0, "max": 100.0}},
			{Ref: "Score", Kind: "rating"},
		},
	})
	contract.CheckPattern(t, app, contract.PatternMultiThumbSlider, contract.PatternOptions{Items: []string{"id:ch-price-min", "id:ch-price-max"}})
	contract.CheckPattern(t, app, contract.PatternSwitch, contract.PatternOptions{Selector: "id:ch-consent"})
	if v := app.Find("id:ch-average"); v.Props.Role != core.RoleImage || v.Props.Label != "Rated 4.5 out of 5" {
		t.Fatalf("the average is %v named %q", v.Props.Role, v.Props.Label)
	}

	// The parent checks the toppings that are not sold out.
	app.Press("id:ch-all")
	if !app.Find("id:ch-olives").Props.Checked || app.Find("id:ch-anchovies").Props.Checked || !app.Find("id:ch-all").Props.Checked {
		t.Fatal("the parent did not check the enabled toppings")
	}
	if app.Find("id:ch-consent").Props.Checked {
		app.Press("id:ch-consent")
	}
	app.Press("id:ch-send")
	if !strings.HasPrefix(app.Find("id:ch-sent").Text, "Nothing sent") {
		t.Fatalf("an order without consent was sent: %q", app.Find("id:ch-sent").Text)
	}
	app.Press("id:ch-consent")
	app.PressAt("id:ch-score-4", core.Point{X: 2, Y: 8})
	app.Press("id:ch-send")
	if got := app.Find("id:ch-sent").Text; !strings.Contains(got, "toppings [cheese olives]") || !strings.Contains(got, "consent true") || !strings.Contains(got, "score 3.5") {
		t.Fatalf("sent %q", got)
	}
}
