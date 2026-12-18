package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// dayIn selects the day iso of the grid grid by its label.
func dayIn(grid, iso string) string {
	return "id:" + grid + " >> label:" + date.FormatDate(date.MustParseISO(iso), "en-US", date.FormatOptions{Style: date.Full})
}

func TestCalendarsSection(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return calendarsSection(newTheme(cx))
	}, contract.Desktop, nsgotest.Size(1024, 900), nsgotest.WallTime(time.Date(2026, 11, 25, 9, 0, 0, 0, time.Local)))

	// The due date picks with a press and clears with another.
	app.Press(dayIn("due-grid-0", "2026-11-10"))
	if !app.Find(dayIn("due-grid-0", "2026-11-10")).Props.Selected {
		t.Fatal("pressing a day did not pick it")
	}
	app.Press(dayIn("due-grid-0", "2026-11-10"))
	if app.Find(dayIn("due-grid-0", "2026-11-10")).Props.Selected {
		t.Fatal("a second press did not clear the deselectable date")
	}
	app.Press("id:due-month")
	app.Press("text:March")
	if !app.Exists(dayIn("due-grid-0", "2026-03-14")) {
		t.Fatal("the month select did not show March")
	}

	// The stay starts today and spans two months; a pick that would make
	// too short a range, or one over a Sunday, starts a new one.
	if !app.Find(dayIn("stay-grid-0", "2026-11-24")).Props.Disabled || !app.Exists(dayIn("stay-grid-1", "2026-12-31")) {
		t.Fatal("the stay shows days before today enabled, or not December")
	}
	app.Press(dayIn("stay-grid-0", "2026-11-30"))
	app.Press(dayIn("stay-grid-1", "2026-12-01"))
	app.Press(dayIn("stay-grid-1", "2026-12-07"))
	app.Press(dayIn("stay-grid-1", "2026-12-09"))
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Calendars > Due date", "Calendars > Stay"},
		Components: []contract.ComponentCheck{
			{Ref: "Stay", Kind: "calendar", State: map[string]any{"value": []string{"2026-12-07", "2026-12-09"}, "month": "2026-11", "mode": "range"}},
		},
	})
}
