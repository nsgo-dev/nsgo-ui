package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
)

// childIDs returns the test IDs of the children of selector with prefix.
func childIDs(app *nsgotest.App, selector, prefix string) []string {
	var out []string
	var walk func(v *nsgotest.View)
	walk = func(v *nsgotest.View) {
		for _, c := range v.Children {
			if id := c.Props.TestID; len(id) > len(prefix) && id[:len(prefix)] == prefix {
				out = append(out, id[len(prefix):])
				continue
			}
			walk(c)
		}
	}
	walk(app.Find(selector))
	return out
}

func TestPlaygroundDragAndDrop(t *testing.T) {
	// The section lies below the other tests' window.
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Root(cx)
	}, contract.Desktop, nsgotest.Size(1180, 6000))
	changes := contract.Changes(app, bridge)
	priorities := func() []string { return childIDs(app, "label:Priorities", "priority-") }

	// Keyboard: Space picks a task up, Down moves it past the pinned one,
	// which keeps its place, and Space drops it; the drop shows while the
	// order saves.
	app.Focus("id:priority-beta")
	app.Key("down")
	app.Key("space")
	app.Key("down")
	want := []string{"beta", "perf", "notes", "login", "docs"}
	if got := priorities(); !slices.Equal(got, want) {
		t.Fatalf("moving past the pinned task: %v, want %v", got, want)
	}
	app.Key("space")
	contract.CheckFocus(t, app, "id:priority-login")
	changes.Expect(t, contract.ChangeCheck{Label: "Priorities", Key: "order", Reason: "moveKey", Source: "keyboard"})
	app.Advance(saveDelay + 50*time.Millisecond)
	if got := priorities(); !slices.Equal(got, want) {
		t.Fatalf("saved order %v", got)
	}

	// Pointer: two selected tasks move together, with a preview.
	app.Press("id:priority-beta")
	app.Press("id:priority-perf")
	f := app.Touch("id:priority-beta", core.Point{X: 20, Y: 16})
	f.Move(core.Point{X: 20, Y: 176})
	if !app.Exists("id:priority-preview") {
		t.Fatal("a pointer drag shows a preview")
	}
	f.Lift()
	if got := priorities(); !slices.Equal(got, []string{"login", "docs", "notes", "beta", "perf"}) {
		t.Fatalf("group drop %v", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Priorities", Key: "order", Reason: "drag", Source: "touch"})

	// Agents move an item by index.
	res := bridge.Act(context.Background(), []agent.Step{{Ref: "Drag and Drop > Priorities", Action: "move", Args: []any{"docs", 0}}})
	if !res.OK {
		t.Fatalf("agent move: %+v", res)
	}
	app.Advance(saveDelay + 50*time.Millisecond)
	if got := priorities(); got[0] != "docs" {
		t.Fatalf("agent order %v", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Priorities", Key: "order", Reason: "imperative", Source: "agent"})

	// The shortcuts row mirrors right to left.
	contract.CheckRTL(t, app, contract.PatternOptions{Items: ids("shortcut-home", "shortcut-search", "shortcut-inbox", "shortcut-settings")})
	app.Focus("id:shortcut-home")
	app.Key("space")
	app.Key("right")
	app.Key("enter")
	if got := childIDs(app, "label:Shortcuts", "shortcut-"); !slices.Equal(got, []string{"search", "home", "inbox", "settings"}) {
		t.Fatalf("shortcuts %v", got)
	}

	// Photos: Down moves a tile a row.
	app.Focus("id:photo-lake")
	app.Key("space")
	app.Key("down")
	app.Key("space")
	if got := childIDs(app, "label:Photos", "photo-"); got[0] == "lake" {
		t.Fatalf("photos %v", got)
	}

	// Outline: Setup goes into Intro with its children.
	app.Focus("id:outline-intro")
	app.Key("down")
	app.Key("space")
	app.Key("right")
	app.Key("space")
	contract.Announced(t, app, "Dropped Setup at position 1 of 1 in Intro, level 2.")

	// Kanban: a blocked card skips Done.
	app.Focus("id:kanban-draft-plan")
	app.Key("down")
	app.Key("space")
	app.Key("right")
	app.Key("right")
	app.Key("space")
	if got := childIDs(app, "id:kanban-doing", "kanban-"); !slices.Contains(got, "pay-vendor") {
		t.Fatalf("doing %v", got)
	}
	contract.CheckFocus(t, app, "id:kanban-pay-vendor")
	contract.Drag(app, "id:kanban-draft-plan", contract.To("id:kanban-done"))
	if got := childIDs(app, "id:kanban-done", "kanban-"); !slices.Equal(got, []string{"draft-plan"}) {
		t.Fatalf("done %v", got)
	}

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Drag and Drop > Priorities", Kind: "list", Actions: []string{"move"}},
			{Ref: "Drag and Drop > Shortcuts", Kind: "list", Actions: []string{"move"}},
		},
	})
}
