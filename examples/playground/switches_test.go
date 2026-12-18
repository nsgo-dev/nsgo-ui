package main

import (
	"context"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
)

func TestPlaygroundSwitches(t *testing.T) {
	app, bridge := mount(t, alone(switchesSection))
	text := func(id string) string { return app.Find("id:" + id).Text }

	contract.CheckPattern(t, app, contract.PatternTabs, contract.PatternOptions{Items: ids("doc-readme", "doc-notes", "doc-todo", "doc-changelog")})
	contract.CheckPattern(t, app, contract.PatternRadioGroup, contract.PatternOptions{Items: ids("ship-standard", "ship-express", "ship-pickup")})

	// The underline sits under the selected tab.
	app.Press("id:doc-readme")
	app.Settle()
	if app.FindMounted("id:docs-underline").Bounds() != app.Find("id:doc-readme").Bounds() {
		t.Fatal("the underline is not under the selected tab")
	}

	// A draft survives an agent's switch, then closing the tab selects the
	// next one for itemRemoved.
	app.Type("id:draft-readme", "Intro")
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Switches > Documents", Action: "setValue", Args: []any{"todo"}}}); !res.OK {
			t.Fatalf("switch tabs: %+v", res)
		}
	})
	app.Settle()
	app.Press("id:doc-readme")
	if got := app.Find("id:draft-readme").Text; got != "Intro" {
		t.Fatalf("draft after the agent's switch = %q", got)
	}
	app.Press("id:docs-close")
	if !app.Find("id:doc-notes").Props.Selected || !strings.Contains(text("docs-log"), "notes (itemRemoved, programmatic)") {
		t.Fatalf("closing readme: %q", text("docs-log"))
	}

	// Toggle groups submit with the form and reset.
	app.Press("id:style-italic")
	app.Press("id:heading-h2")
	app.Press("id:heading-h2")
	app.Press("id:heading-h1")
	app.Press("id:text-style-submit")
	if got := text("text-style-state"); got != "style=bold,italic heading=h1" {
		t.Fatalf("submitted %q", got)
	}
	app.Press("id:text-style-reset")
	if app.Find("id:style-italic").Props.Pressed || app.Find("id:heading-h1").Props.Pressed || !app.Find("id:style-bold").Props.Pressed {
		t.Fatal("reset did not restore the defaults")
	}

	// The toolbar: arrows over the group, the find field and the font size,
	// Up stepping it, Down opening the menu, the disabled item reachable.
	app.Focus("id:bar-undo")
	for _, id := range []string{"bar-left", "bar-right", "bar-find", "bar-size"} {
		app.Key("right")
		contract.CheckFocus(t, app, "id:"+id)
	}
	app.Key("up")
	if !strings.HasPrefix(text("editor-state"), "font size 15") {
		t.Fatalf("Up did not step the size: %q", text("editor-state"))
	}
	app.Select("id:bar-size", 2, 2)
	app.Key("right")
	contract.CheckFocus(t, app, "id:bar-insert")
	app.Key("down")
	contract.CheckFocus(t, app, "id:insert-table")
	app.Key("enter")
	if !strings.Contains(text("editor-state"), `inserted "table"`) {
		t.Fatalf("menu: %q", text("editor-state"))
	}
	contract.CheckFocus(t, app, "id:bar-insert")
	app.Key("right")
	contract.CheckFocus(t, app, "id:bar-publish")

	// The lock makes the zoom and shipping read-only: arrows move the focus only.
	app.Press("id:switches-lock")
	app.Focus("id:zoom-100")
	app.Key("right")
	contract.CheckFocus(t, app, "id:zoom-150")
	if !app.Find("id:zoom-100").Props.Selected {
		t.Fatal("a read-only zoom changed")
	}
	app.Press("id:switches-lock")
	app.Focus("id:zoom-100")
	app.Key("left")
	if !app.Find("id:zoom-75").Props.Selected {
		t.Fatal("the unlocked zoom selects as the arrows move")
	}
}
