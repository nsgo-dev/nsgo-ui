package main

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/contract"
)

func TestPlaygroundReleaseChangeModel(t *testing.T) {
	app := nsgotest.Start(t, Root, desktopOpts...)
	log := func() string { return app.Find("id:change-log").Text }
	expectLog := func(want string) {
		t.Helper()
		if first, _, _ := strings.Cut(log(), "\n"); first != want {
			t.Fatalf("latest change = %q, want %q", first, want)
		}
	}

	// Each change logs its reason and the device that made it.
	app.MouseDown("id:channel-beta", core.MouseButtonLeft)
	app.Press("id:channel-beta")
	app.MouseUp("id:channel-beta", core.MouseButtonLeft)
	expectLog("channel beta · itemPress · mouse")
	app.Focus("id:channel-beta")
	app.Key("left")
	expectLog("channel stable · listNavigation · keyboard")

	// Locked, the channel stays focusable but refuses people and agents.
	app.Press("id:channel-lock")
	expectLog("locked true · triggerPress · touch")
	app.Focus("id:channel-stable")
	app.Key("right")
	app.Press("id:scenario-channel")
	if !strings.Contains(app.Find("id:agent-status").Text, "read-only") || !app.Find("id:channel-stable").Props.Selected {
		t.Fatalf("locked channel: status %q", app.Find("id:agent-status").Text)
	}
	app.Press("id:channel-lock")
	app.Press("id:scenario-channel")
	expectLog("channel nightly · imperative · agent")

	// A held stepper commits once, as it is released.
	app.PressDown("id:workers-inc")
	app.Advance(500 * time.Millisecond)
	app.PressUp("id:workers-inc")
	if got := log(); strings.Count(got, "workers") != 1 || !strings.HasPrefix(got, "workers ") {
		t.Fatalf("held stepper log:\n%s", got)
	}

	// The disabled toolbar item stays reachable from the keyboard.
	app.Focus("id:promote")
	app.Key("right")
	contract.CheckFocus(t, app, "id:rollback")
	app.Key("enter")
	if got := app.Find("id:restarted").Text; got != "Nothing restarted" {
		t.Fatalf("a disabled item acted: %q", got)
	}

	// Rows share one dialog by payload; the controller opens it from outside.
	app.Press("id:restart-web")
	if got := app.Find("id:restart-question").Text; got != "Restart web?" {
		t.Fatalf("question = %q", got)
	}
	app.Press("id:restart-cancel")
	app.Press("label:Restart everything")
	if got := app.Find("id:restart-question").Text; got != "Restart every service?" {
		t.Fatalf("question = %q", got)
	}
	app.Press("id:restart-confirm")
	if got := app.Find("id:restarted").Text; got != "Restarted every service" {
		t.Fatalf("restarted = %q", got)
	}
	app.Press("label:Restart everything")
	app.Key("escape")
	if got := app.Find("id:restarted").Text; got != "Restart canceled (escapeKey)" {
		t.Fatalf("restarted = %q", got)
	}

	channel := contract.PatternOptions{Selector: "id:channel", Items: []string{"id:channel-stable", "id:channel-beta", "id:channel-nightly"}}
	contract.CheckPattern(t, app, contract.PatternSegmented, channel)
	contract.CheckRTL(t, app, channel)
	contract.CheckPattern(t, app, contract.PatternDialog, contract.PatternOptions{Trigger: "id:restart-api", Content: "id:restart-dialog"})
}
