package main

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPlaygroundFocusAndKeys(t *testing.T) {
	app, bridge := mount(t, alone(focusSection))

	// Board: the arrows go by position, Home and End by order, and Tab
	// comes back to the card focused last.
	app.Focus("id:card-inbox")
	app.Key("down")
	contract.CheckFocus(t, app, "id:card-notes")
	app.Key("right")
	contract.CheckFocus(t, app, "id:card-design")
	app.Key("up") // the card above it, not the next in order
	contract.CheckFocus(t, app, "id:card-today")
	app.Key("end")
	contract.CheckFocus(t, app, "id:card-ship")
	app.Key("home")
	contract.CheckFocus(t, app, "id:card-inbox")
	app.Key("right")
	contract.CheckFocus(t, app, "id:card-today")
	app.Key("tab")
	app.Key("shift+tab")
	contract.CheckFocus(t, app, "id:card-today")

	// Sheet: Page Down renders rows further on, Shift extends a range.
	app.Focus("id:sheet-A1")
	app.Key("pagedown")
	contract.CheckFocus(t, app, "id:sheet-A7")
	if app.Exists("id:sheet-A1") {
		t.Fatal("the sheet renders only the rows in view")
	}
	app.Key("shift+right")
	app.Key("shift+down")
	contract.CheckFocus(t, app, "id:sheet-B8")
	if got := app.Find("id:sheet-range").Text; got != "A7:B8" {
		t.Fatalf("range = %q", got)
	}
	if !slices.Contains(app.Announced, "4 cells selected") {
		t.Fatalf("announced %v", app.Announced)
	}
	app.PressWith("id:sheet-D5", core.Modifiers{Shift: true})
	if got := app.Find("id:sheet-range").Text; got != "A5:D7" {
		t.Fatalf("shift press range = %q", got)
	}
	app.Key("mod+home")
	contract.CheckFocus(t, app, "id:sheet-A1")
	if got := app.Find("id:sheet-range").Text; got != "A1" {
		t.Fatalf("range after a move = %q", got)
	}

	// Tasks: the focus follows a task to the other list.
	app.Focus("id:task-todo-Review PR")
	app.Key("enter")
	contract.CheckFocus(t, app, "id:task-done-Review PR")
	if !slices.Contains(app.Announced, "Review PR moved to Done") {
		t.Fatalf("announced %v", app.Announced)
	}
	// An agent's press moves a task without taking the focus.
	res := bridge.Act(context.Background(), []agent.Step{{Ref: "Focus and Keys > Write spec", Action: "press"}})
	if !res.OK {
		t.Fatalf("agent press: %+v", res)
	}
	app.Settle()
	if !app.Exists("id:task-done-Write spec") || app.Find("id:task-done-Write spec").Focused {
		t.Fatal("the agent moves the task and the focus stays")
	}
	contract.CheckFocus(t, app, "id:task-done-Review PR")
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Focus and Keys > Update docs", "Focus and Keys > Review PR"},
	})
}
