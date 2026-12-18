package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
)

func TestPlaygroundPalettes(t *testing.T) {
	app, bridge := mount(t, alone(palettesSection))
	state := func() string { return app.Find("id:palettes-state").Text }
	status := func() string {
		var b strings.Builder
		for _, c := range app.Find("id:issues-status").Children {
			b.WriteString(c.Text)
		}
		return b.String()
	}

	// An empty query lists the recent commands.
	if !app.Exists("id:actions-recent-open") || app.Exists("id:actions-new-file") {
		t.Fatal("the empty query should list the recent commands alone")
	}
	app.Focus("id:actions-input")
	app.Type("id:actions-input", "them")
	app.Key("enter")
	if !app.Exists("id:actions-theme-dark") || app.Exists("id:actions-new-file") {
		t.Fatal("Theme should open its page")
	}
	app.Key("down")
	app.Key("enter")
	if !strings.HasSuffix(state(), "theme-dark · itemPress") {
		t.Fatalf("state %q", state())
	}
	app.Key("backspace")
	if app.Find("id:actions-input").Text != "them" || !app.Exists("id:actions-theme") {
		t.Fatal("Backspace should go back with the query restored")
	}
	app.Key("escape")
	if app.Find("id:actions-input").Text != "" {
		t.Fatal("Escape should clear the query")
	}

	// Shortcuts run whatever the page and the query.
	app.Type("id:actions-input", "zzz")
	app.Key("mod+alt+n")
	if !strings.HasSuffix(state(), "new-file · keyboard") {
		t.Fatalf("shortcut: state %q", state())
	}

	// Sync takes a second.
	app.Clear("id:actions-input")
	app.Type("id:actions-input", "sync")
	app.Key("enter")
	if !app.Find("id:actions-sync").Props.Busy {
		t.Fatal("sync should be pending")
	}
	app.Advance(1100 * time.Millisecond)
	app.Settle()
	if app.Find("id:actions-sync").Props.Busy || !strings.HasSuffix(state(), "sync · done") {
		t.Fatalf("sync finished: state %q", state())
	}

	// Agents run commands on any page.
	var res agent.ActResult
	app.Post(func() {
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Command list", Action: "run", Args: []any{"Theme > Light"}}})
	})
	app.Settle()
	if !res.OK || !strings.HasSuffix(state(), "theme-light · imperative") {
		t.Fatalf("agent run: %+v state %q", res.Error, state())
	}

	// Issues load as the query changes, a page at a time.
	app.Focus("id:issues-input")
	app.Type("id:issues-input", "1")
	if got := status(); got != "Loading…" || !app.Find("id:issues-list").Props.Busy {
		t.Fatalf("status while loading %q", got)
	}
	app.WaitUntil(2*time.Second, func() bool { return status() == "20 issues" })
	if !app.Exists("id:issue-1") || app.Exists("id:issue-2") {
		t.Fatal("the issues holding 1 list")
	}
	app.Key("end")
	app.WaitUntil(2*time.Second, func() bool { return status() == "40 issues" })
	app.Clear("id:issues-input")
	app.Type("id:issues-input", "offline")
	app.WaitUntil(2*time.Second, func() bool { return strings.Contains(status(), "Could not reach") })
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Issue search", Kind: "command", State: map[string]any{"loadError": "Could not reach the server"}}},
	})
}
