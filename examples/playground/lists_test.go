package main

import (
	"context"
	"testing"

	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
)

func actOK(t *testing.T, bridge *agent.Bridge, steps ...agent.Step) agent.ActResult {
	t.Helper()
	res := bridge.Act(context.Background(), steps)
	if !res.OK {
		t.Fatalf("agent %+v: %+v", steps, res)
	}
	return res
}

func TestPlaygroundLists(t *testing.T) {
	app, bridge := mount(t, alone(listsSection))
	changes := contract.Changes(app, bridge)

	// Tasks: the keys move a highlight through 600 rows from the input,
	// skipping done tasks, and Enter picks.
	app.Focus("id:task-search")
	app.Key("down")
	app.Key("down")
	app.Key("pagedown")
	app.Key("enter")
	contract.CheckFocus(t, app, "id:task-search")
	if got := app.Find("id:picked-task").Text; got != "Picked Design task 13" { // Page Down moves ten rows, as base.ListNav
		t.Fatalf("picked %q", got)
	}
	if app.Exists("id:task-500") {
		t.Fatal("rows far from the viewport do not render")
	}
	app.Type("id:task-search", "ship 599")
	if !app.Exists(`text:"Ship"`) || app.Exists(`text:"Design"`) {
		t.Fatalf("filtered groups\n%s", app.Dump())
	}
	app.Key("enter")
	if got := app.Find("id:picked-task").Text; got != "Picked Ship task 599" {
		t.Fatalf("picked %q", got)
	}
	app.Clear("id:task-search")
	actOK(t, bridge, agent.Step{Ref: "Lists > Task", Action: "setValue", Args: []any{"Build task 300"}})
	app.Settle()
	if got := app.Find("id:picked-task").Text; got != "Picked Build task 300" {
		t.Fatalf("agent picked %q", got)
	}

	// Log: scrolled up, new lines are counted until the jump.
	app.Scroll("id:log", -120)
	app.Press("id:log-add")
	if !app.Exists("text:3 new ↓") {
		t.Fatalf("no unseen count\n%s", app.Dump())
	}
	actOK(t, bridge, agent.Step{Ref: "Lists > Jump to latest", Action: "press"})
	app.Settle()
	if app.Exists("id:log-jump") {
		t.Fatal("the jump button goes at the bottom")
	}

	// Meeting: the keys turn the wheels past the taken lunch hour.
	app.Focus("id:hour")
	for range 3 {
		app.Key("down")
	}
	app.Focus("id:minute")
	app.Key("end")
	if got := app.Find("id:meeting-time").Text; got != "Meet at 13:55" {
		t.Fatalf("meeting %q", got)
	}
	actOK(t, bridge, agent.Step{Ref: "Lists > Minute", Action: "setValue", Args: []any{"15"}})
	app.Settle()
	if got := app.Find("id:meeting-time").Text; got != "Meet at 13:15" {
		t.Fatalf("agent meeting %q", got)
	}
	if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Lists > Hour", Action: "setValue", Args: []any{"12"}}}); res.OK {
		t.Fatal("the agent picked the taken hour")
	}

	// Board: rename in place; a blank name is refused and announced.
	app.Focus("id:board-name")
	app.Key("f2")
	app.Clear("id:board-name-input")
	app.Submit("id:board-name-input")
	contract.CheckFocus(t, app, "id:board-name-input")
	contract.Announced(t, app, "a board needs a name")
	app.Type("id:board-name-input", "Launch")
	app.Submit("id:board-name-input")
	contract.CheckFocus(t, app, "id:board-name")
	if !app.Exists("text:Launch") {
		t.Fatal("renamed")
	}
	actOK(t, bridge, agent.Step{Ref: "Lists > Board name", Action: "setValue", Args: []any{"Q3"}})
	app.Settle()
	if !app.Exists("text:Q3") {
		t.Fatal("agent renamed")
	}

	// Files: checking a folder checks its files; Right opens a folder.
	app.Press("id:file-src/ui-row")
	if got := app.Find("id:checked-files").Text; got != "3 checked: src/ui/button.go, src/ui/menu.go, go.mod" {
		t.Fatalf("checked %q", got)
	}
	if !app.Find("id:file-src-row").Props.Indeterminate {
		t.Fatal("src shows mixed")
	}
	app.Focus("id:file-src-row")
	app.Key("down")
	app.Key("right")
	if !app.Exists("id:file-src/app/main.go-row") {
		t.Fatal("Right opens the folder")
	}
	actOK(t, bridge, agent.Step{Ref: "Lists > Upload files", Action: "toggle", Args: []any{"src"}})
	app.Settle()
	if !app.Find("id:file-src-row").Props.Checked {
		t.Fatal("agent checked src")
	}

	changes.Expect(t,
		contract.ChangeCheck{Label: "Task", Key: "value", After: "task-013", Reason: "select", Source: "keyboard"},
		contract.ChangeCheck{Label: "Task", Key: "value", After: "task-300", Reason: "imperative", Source: "agent"},
		contract.ChangeCheck{Label: "Hour", Key: "value", After: "13", Reason: "stepKey", Source: "keyboard"},
		contract.ChangeCheck{Label: "Minute", Key: "value", After: "15", Source: "agent"},
		contract.ChangeCheck{Label: "Board name", Key: "value", After: "Launch", Reason: "keyboard"},
		contract.ChangeCheck{Label: "Upload files", Key: "checked", Reason: "itemPress", Source: "touch"},
	)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Lists > Task", "Lists > Hour", "Lists > Minute", "Lists > Board name", "Lists > Upload files", "Lists > Add 3 lines"},
	})
}
