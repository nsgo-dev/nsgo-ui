package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
)

func TestCalendarsSection(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return calendarsSection(newTheme(cx))
	}, contract.Desktop, nsgotest.Size(1024, 900), nsgotest.WallTime(time.Date(2026, 11, 25, 9, 0, 0, 0, time.Local)))

	// The due date picks with a press and clears with another.
	app.Press("id:due-2026-11-10")
	if !app.Find("id:due-2026-11-10").Props.Selected {
		t.Fatal("pressing a day did not pick it")
	}
	app.Press("id:due-2026-11-10")
	if app.Find("id:due-2026-11-10").Props.Selected {
		t.Fatal("a second press did not clear the deselectable date")
	}
	app.Press("id:due-month")
	app.Press("text:March")
	if !app.Exists("id:due-2026-03-14") {
		t.Fatal("the month select did not show March")
	}

	// The stay starts today and spans two months; too short ranges and
	// ranges over a Sunday cannot be picked.
	if !app.Find("id:stay-0-2026-11-24").Props.Disabled || !app.Exists("id:stay-1-2026-12-31") {
		t.Fatal("the stay shows days before today enabled, or not December")
	}
	app.Press("id:stay-0-2026-11-30")
	app.Press("id:stay-1-2026-12-01")
	app.Press("id:stay-1-2026-12-07")
	app.Press("id:stay-1-2026-12-05")
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Calendars > Due date", "Calendars > Stay"},
		Components: []contract.ComponentCheck{
			{Ref: "Stay", Kind: "calendar", State: map[string]any{"value": []string{"2026-11-30", "2026-12-05"}, "month": "2026-11", "mode": "range"}},
		},
	})
}
