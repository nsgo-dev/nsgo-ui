package main

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
)

func TestPlaygroundLassoAndRanges(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Root(cx)
	}, contract.Desktop, nsgotest.Size(1180, 8000))
	changes := contract.Changes(app, bridge)
	canvasText := func() string { return app.Find("id:canvas-selected").Text }

	// Canvas: a rectangle from empty space selects the shapes it touches
	// as it lifts, showing hits meanwhile.
	f := app.Touch("id:canvas", core.Point{X: 4, Y: 4})
	f.Move(core.Point{X: 230, Y: 100})
	f.Move(core.Point{X: 230, Y: 100})
	if !app.Exists("id:canvas-lasso") || canvasText() != "Nothing selected" {
		t.Fatalf("the rectangle shows and nothing changes yet: %q", canvasText())
	}
	f.Lift()
	if got := canvasText(); got != "Sun, Cloud" {
		t.Fatalf("lasso selected %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Canvas", Key: "selected", Reason: "lasso", Source: "touch"})
	contract.Announced(t, app, "2 items selected.")

	// Shift adds; the locked note is never selected.
	app.KeyDown("shift")
	app.DragAt("id:canvas", core.Point{X: 364, Y: 188}, core.Point{X: -120, Y: -180})
	app.KeyUp("shift")
	if got := canvasText(); got != "Sun, Cloud, Lake" {
		t.Fatalf("Shift lasso selected %q", got)
	}

	// Presses: Mod toggles, Shift selects from the anchor, Mod+Shift adds
	// that range.
	app.Press("id:shape-tree")
	app.PressWith("id:shape-sun", core.Modifiers{Platform: true})
	if got := canvasText(); got != "Tree, Sun" {
		t.Fatalf("Mod+press = %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Canvas", Key: "selected", Reason: "itemPress", Source: "touch"})
	app.PressWith("id:shape-house", core.Modifiers{Shift: true, Platform: true})
	if got := canvasText(); got != "Tree, Sun, Cloud, House" {
		t.Fatalf("Mod+Shift+press = %q", got)
	}
	app.PressWith("id:shape-cloud", core.Modifiers{Shift: true})
	if got := canvasText(); got != "Sun, Cloud" {
		t.Fatalf("Shift+press = %q", got)
	}

	// Keyboard: Mod+A selects every shape but the note, again none;
	// Escape clears.
	app.Focus("id:shape-sun")
	app.Key("mod+a")
	if got := canvasText(); got != "Sun, Cloud, Tree, House, Lake" {
		t.Fatalf("Mod+A = %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Canvas", Key: "selected", Reason: "keyboard", Source: "keyboard"})
	app.Key("mod+a")
	if got := canvasText(); got != "Nothing selected" {
		t.Fatalf("Mod+A again = %q", got)
	}
	app.Key("mod+a")
	app.Key("escape")
	if got := canvasText(); got != "Nothing selected" {
		t.Fatalf("Escape = %q", got)
	}

	// Agents select by label and cannot select the locked note.
	res := bridge.Act(context.Background(), []agent.Step{{Ref: "Lasso and Ranges > Canvas", Action: "select", Args: []any{"Lake", "house"}}})
	app.Settle()
	if !res.OK || canvasText() != "Lake, House" {
		t.Fatalf("agent select: %+v %q", res, canvasText())
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Canvas", Key: "selected", Reason: "imperative", Source: "agent"})
	if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Lasso and Ranges > Canvas", Action: "select", Args: []any{"Note (locked)"}}}); res.OK {
		t.Fatal("the locked note should be refused")
	}

	// Budget: Shift with the arrows selects a range, Mod+C copies it and
	// Mod+V pastes it at another cell.
	rangeText := func() string { return app.Find("id:budget-range").Text }
	cellText := func(name string) string { return app.Find("id:budget-" + name).Children[0].Text }
	app.Focus("id:budget-A1")
	app.Key("right")
	app.Key("shift+down")
	app.Key("shift+right")
	if got := rangeText(); got != "B1:C2" {
		t.Fatalf("range %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Budget", Key: "range", After: "B1:C2", Reason: "listNavigation", Source: "keyboard"})
	contract.Announced(t, app, "Rows 1 to 2, column 2 selected.", "Rows 1 to 2, columns 2 to 3 selected.")
	app.Key("mod+c")
	contract.Announced(t, app, "Copied 4 cells.")
	app.Press("id:budget-C4")
	if got := rangeText(); got != "C4" {
		t.Fatalf("a press drops the range: %q", got)
	}
	app.Key("mod+v")
	if got := cellText("C4"); got != "12" || cellText("D5") != "28" {
		t.Fatalf("pasted C4 %q D5 %q", got, cellText("D5"))
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Budget", Key: "cells", Reason: "paste", Source: "keyboard"})
	contract.Announced(t, app, "Pasted 4 cells.")

	// Shift+Space, Control+Space, Mod+A and Escape.
	app.Key("shift+space")
	if got := rangeText(); got != "A4:D4" {
		t.Fatalf("Shift+Space = %q", got)
	}
	app.Key("ctrl+space")
	if got := rangeText(); got != "A1:D5" {
		t.Fatalf("Control+Space over whole rows = %q", got)
	}
	app.Key("escape")
	if got := rangeText(); got != "C4" {
		t.Fatalf("Escape = %q", got)
	}
	app.Key("ctrl+space")
	if got := rangeText(); got != "C1:C5" {
		t.Fatalf("Control+Space = %q", got)
	}
	app.Key("mod+a")
	if got := rangeText(); got != "A1:D5" {
		t.Fatalf("Mod+A = %q", got)
	}

	// Dragging across cells.
	contract.Drag(app, "id:budget-A1", contract.To("id:budget-B3"))
	if got := rangeText(); got != "A1:B3" {
		t.Fatalf("drag = %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Budget", Key: "range", After: "A1:B3", Reason: "drag", Source: "touch"})

	// Agents select a range, read its text and paste.
	res = bridge.Act(context.Background(), []agent.Step{{Ref: "Lasso and Ranges > Budget", Action: "selectRange", Args: []any{"A2:B3"}}})
	app.Settle()
	if !res.OK || rangeText() != "A2:B3" {
		t.Fatalf("agent selectRange: %+v %q", res, rangeText())
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Budget", Key: "range", After: "A2:B3", Reason: "imperative", Source: "agent"})
	res = bridge.Act(context.Background(), []agent.Step{{Ref: "Lasso and Ranges > Budget", Action: "paste", Args: []any{"Ops\t1\nLegal\t2"}}})
	app.Settle()
	if !res.OK || cellText("A3") != "Legal" {
		t.Fatalf("agent paste: %+v", res)
	}
	snap := bridge.Snapshot()
	for _, c := range snap {
		if c.Label == "Budget" && c.State["text"] != "Ops\t1\nLegal\t2" {
			t.Fatalf("agents read the range's text: %v", c.State)
		}
	}

	app.Press("id:budget-A1")
	contract.CheckRTL(t, app, contract.PatternOptions{Items: ids("budget-A1", "budget-B1", "budget-C1")})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Lasso and Ranges > Canvas", Kind: "canvas", Actions: []string{"select", "selectAll", "clear"}},
			{Ref: "Lasso and Ranges > Budget", Kind: "grid", Actions: []string{"selectRange", "clear", "paste"}},
		},
	})
}
