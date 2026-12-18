package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDateTimesSection(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return dateTimesSection(newTheme(cx))
	}, nsgotest.Environment(core.Environment{Locale: "en-US", OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1024, 900), nsgotest.WallTime(time.Date(2026, 11, 25, 9, 0, 0, 0, time.Local)))

	// The birthday takes its digits a segment at a time; a date after
	// today is invalid.
	month := "id:birthday-segments >> label:Month"
	app.Focus(month)
	for _, k := range []string{"0", "3", "1", "4", "1", "9", "9", "0"} {
		app.Key(k)
	}
	if v := app.Find("id:birthday-segments >> label:Year").Props.Value; v.Text != "1990" {
		t.Fatalf("the birthday's year shows %q", v.Text)
	}
	app.Focus("id:birthday-segments >> label:Year")
	app.Key("end")
	if !app.Find("id:birthday-segments >> label:Year").Props.Invalid {
		t.Fatal("a birthday after today is valid")
	}

	// The alarm is a 12-hour clock: P sets the afternoon.
	app.Focus("id:alarm-segments >> label:Hour")
	app.Key("p")
	if v := app.Find("id:alarm-segments >> label:AM/PM").Props.Value; v.Text != "PM" {
		t.Fatalf("the alarm's period shows %q", v.Text)
	}

	// Check-in: typed, then picked from the calendar.
	app.Clear("id:checkin-input")
	app.Type("id:checkin-input", "12/24/2026")
	app.Key("enter")
	app.Press("id:checkin-trigger")
	app.Press(dayIn("checkin-cal-grid-0", "2026-12-28"))
	if app.Exists("id:checkin-content") || app.Find("id:checkin-input").Text != "12/28/2026" {
		t.Fatalf("picking a day left %q", app.Find("id:checkin-input").Text)
	}

	// The stay stays open after its start.
	app.Press("id:staypicker-trigger")
	app.Press(dayIn("staypicker-cal-grid-0", "2026-11-27"))
	if !app.Exists("id:staypicker-content") {
		t.Fatal("the stay closed after its start")
	}
	app.Press(dayIn("staypicker-cal-grid-0", "2026-11-29"))
	if app.Find("id:staypicker-end").Text != "11/29/2026" {
		t.Fatalf("the stay ends %q", app.Find("id:staypicker-end").Text)
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Dates and times > Birthday", "Dates and times > Alarm", "Dates and times > Check-in", "Dates and times > Stay"},
		Components: []contract.ComponentCheck{
			{Ref: "Check-in", Kind: "datepicker", State: map[string]any{"value": []string{"2026-12-28"}}},
			{Ref: "Stay", Kind: "datepicker", State: map[string]any{"value": []string{"2026-11-27", "2026-11-29"}, "mode": "range"}},
			{Ref: "Alarm", Kind: "timeinput", State: map[string]any{"value": "19:30:00"}},
		},
	})
}
