package main

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSelectsSection(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return selectsSection(newTheme(cx))
	}, contract.Desktop, nsgotest.Size(1024, 900))

	contract.CheckPattern(t, app, contract.PatternSelect, contract.PatternOptions{
		Trigger: "id:sel-fruit", Content: "id:sel-fruit-content",
		Items:    ids("sel-fruit-apple", "sel-fruit-quince", "sel-fruit-plum"),
		Disabled: ids("sel-fruit-quince"),
	})
	if got := app.Find("id:sel-fruit-value").Text; got != "Plum" {
		t.Fatalf("the fruit shows %q", got)
	}
	// The search filters the fruit.
	app.Press("id:sel-fruit")
	app.Type("id:sel-fruit-search", "ch")
	if app.Exists("id:sel-fruit-apple") || !app.Exists("id:sel-fruit-cherry") {
		t.Fatal("the search did not filter the fruit")
	}
	app.Key("escape")

	// Several toppings, two labels shown.
	app.Press("id:sel-toppings")
	app.Press("id:sel-toppings-all")
	if got := app.Find("id:sel-toppings-value").Text; got != "Cheese, Olives +2" {
		t.Fatalf("the toppings show %q", got)
	}
	app.Key("escape")

	// The countries load as the list first opens.
	app.Press("id:sel-country")
	if !app.Exists("id:sel-country-status") {
		t.Fatal("the countries show no loading status")
	}
	app.Advance(time.Second)
	if app.Exists("id:sel-country-status") || !app.Exists("id:sel-country-1") {
		t.Fatal("the countries did not load")
	}
	app.Press("id:sel-country-2")

	// The city completes inline.
	app.Type("id:ac-city", "t")
	if got := app.Find("id:ac-city").Text; !strings.HasPrefix(got, "t") || len(got) < 2 {
		t.Fatalf("the city shows %q, not a completion", got)
	}
	app.Key("end")
	app.Key("escape")

	app.Press("id:sel-submit")
	sent := app.Find("text:Sent fruit").Text
	for _, want := range []string{"fruit plum", "toppings [cheese olives basil chili]", "country 2", "size m"} {
		if !strings.Contains(sent, want) {
			t.Fatalf("sent %q, missing %q", sent, want)
		}
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Selects > Fruit", "Selects > Toppings", "Selects > Country", "Selects > City", "Selects > Size"},
		Components: []contract.ComponentCheck{
			{Ref: "Fruit", Kind: "select", State: map[string]any{"value": "plum"}},
			{Ref: "Toppings", Kind: "select", Actions: []string{"setValue", "toggle", "clear", "selectAll", "open", "close", "setOpen"}, State: map[string]any{"multiple": true}},
			{Ref: "City", Kind: "autocomplete", Actions: []string{"setValue", "clear", "open", "close", "setOpen"}},
		},
	})
}
