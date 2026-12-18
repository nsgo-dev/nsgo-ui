package main

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTextControlsSection(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return textControlsSection(newTheme(cx))
	}, contract.Desktop)

	// The search input clears with its Clear button and with Escape.
	app.Type("id:tc-search", "nsgo")
	app.Press("id:tc-search-clear")
	if v := app.Find("id:tc-search"); v.Text != "" || !v.Focused {
		t.Fatalf("Clear left %q, focused=%v", v.Text, v.Focused)
	}
	app.Type("id:tc-search", "ui")
	app.Key("escape")
	if app.Find("id:tc-search").Text != "" {
		t.Fatal("Escape did not clear the search")
	}

	// The city input refuses digits and keeps the caret.
	app.Press("id:tc-city-label")
	if !app.Find("id:tc-city").Focused {
		t.Fatal("the city's label did not focus it")
	}
	app.Select("id:tc-city", 2, 2)
	app.Type("id:tc-city", "7")
	app.Settle()
	if v := app.Find("id:tc-city"); v.Text != "Oslo" || v.Selection != (core.TextRange{Start: 2, End: 2}) {
		t.Fatalf("a refused digit left %q with %v", v.Text, v.Selection)
	}

	// An empty message blocks the send; Mod+Enter sends a written one.
	app.Press("id:tc-send")
	app.Advance(400 * time.Millisecond)
	if !strings.Contains(app.Find("id:tc-sent").Text, "Nothing") {
		t.Fatal("an empty message was sent")
	}
	app.Type("id:tc-message", "Hello\nthere")
	app.Key("mod+enter")
	if got := app.Find("id:tc-sent").Text; !strings.Contains(got, `"Hello\nthere" from Oslo (keyboard)`) {
		t.Fatalf("sent = %q", got)
	}
	app.Press("id:tc-reset")
	if app.Find("id:tc-message").Text != "" {
		t.Fatal("Reset kept the message")
	}

	// The archive button stays a Tab stop while disabled.
	app.Focus("id:tc-reset")
	app.Key("tab")
	if !app.Find("id:tc-archive").Focused {
		t.Fatal("the disabled archive button is not a Tab stop")
	}

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Text controls > Search", Kind: "input", Actions: []string{"setValue", "clear", "submit"}},
			{Ref: "Text controls > City (letters only)", Kind: "input"},
			{Ref: "Text controls > Message", Kind: "textarea", Actions: []string{"setValue", "clear", "submit"}},
			{Ref: "Text controls > Send", Kind: "button", Actions: []string{"press"}, State: map[string]any{"type": "submit"}},
		},
	})
}
