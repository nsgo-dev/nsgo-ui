package main

import (
	"strings"
	"testing"
	"time"

	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/contract"
)

func TestPlaygroundPicking(t *testing.T) {
	app, bridge := mount(t, alone(pickingSection))
	changes := contract.Changes(app, bridge)

	// Size: the focus stays on the row while Right moves the selection.
	app.Focus("id:sizes")
	app.Key("right")
	contract.CheckFocus(t, app, "id:sizes")
	if got := app.Find("id:size-picked").Text; got != "Size L" {
		t.Fatalf("size = %q", got)
	}
	app.Key("space")
	if got := app.Find("id:size-picked").Text; got != "No size" {
		t.Fatalf("space on the selected size = %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Size", Key: "value", Reason: "listNavigation", Source: "keyboard"})

	// Members: End reaches the last of 400, mod+A selects every enabled one.
	// Its options are the rows base.List makes around each Option.
	app.Key("tab")
	if !app.Find("id:m000").Parent.Focused {
		t.Fatalf("tab should focus m000\n%s", app.Dump())
	}
	if p := app.Find("id:m000").Parent.Props.Position; p.PosInSet != 1 || p.SetSize != 400 {
		t.Fatalf("position = %+v", p)
	}
	app.Key("end")
	app.Settle()
	if !app.Find("id:m398").Parent.Focused { // m399 is disabled
		t.Fatalf("end should focus m398\n%s", app.Dump())
	}
	app.Key("mod+a")
	if got := app.Find("id:member-count").Text; got != "384 selected" {
		t.Fatalf("mod+a = %q", got)
	}
	app.Key("mod+a")
	app.Key("shift+pageup")
	if got := app.Find("id:member-count").Text; got != "11 selected" {
		t.Fatalf("shift+pageup = %q", got)
	}

	// Labels: Backspace removes the last chip, a group's heading selects it
	// and new text is created.
	app.Focus("id:labels")
	app.KeyPress("id:labels", "Backspace")
	if app.Exists("id:chip-bug") {
		t.Fatal("backspace kept the bug chip")
	}
	app.Key("down")
	app.Press("id:labels-all-Priority")
	for _, k := range []string{"p0", "p1", "p2"} {
		if !app.Exists("id:chip-" + k) {
			t.Fatalf("chip %s missing\n%s", k, app.Dump())
		}
	}
	app.Type("id:labels", "Needs review")
	app.Key("enter")
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if !app.Exists("id:chip-label-needs-review") {
		t.Fatalf("created label missing\n%s", app.Dump())
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Labels", Key: "value", Reason: "create"})
	app.Key("escape")
	app.Focus("id:city")
	if app.Exists("id:chips-more") == false {
		t.Fatal("four chips past a limit of three are counted while blurred")
	}

	// City: recent cities while empty, then matches load as the text changes.
	app.Key("down")
	if !app.Exists("id:city-lisbon") {
		t.Fatal("recent cities should list while the text is empty")
	}
	app.Type("id:city", "kyo")
	if !strings.Contains(app.Find("id:city-status").Text+app.Dump(), "Loading") {
		t.Fatal("no loading status")
	}
	app.Advance(behavior.DefaultAsyncDebounce)
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:city-kyoto") })
	app.Key("enter")
	if got := app.Find("id:city").Text; got != "Kyoto" {
		t.Fatalf("city = %q", got)
	}
	actOK(t, bridge, agent.Step{Ref: "Picking > City", Action: "clear"})
	actOK(t, bridge, agent.Step{Ref: "Picking > Labels", Action: "selectAll"})
	actOK(t, bridge, agent.Step{Ref: "Picking > Members", Action: "setValue", Args: []any{"Member 007"}})
	app.Settle()
	if got := app.Find("id:member-count").Text; got != "1 selected" {
		t.Fatalf("agent members = %q", got)
	}
}
