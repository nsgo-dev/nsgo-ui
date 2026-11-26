package main

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
)

var desktopOpts = []nsgotest.Option{
	nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}),
	nsgotest.Size(1080, 760),
}

func TestPlaygroundAgentScenariosAndConfirmGate(t *testing.T) {
	app := nsgotest.Start(t, Root, desktopOpts...)

	snapText := app.Find("id:snapshot-json").Text
	if strings.Contains(snapText, "Copy recovery code") {
		t.Fatalf("hidden recovery button leaked into snapshot:\n%s", snapText)
	}
	if strings.Contains(snapText, "sk-demo-initial-key") {
		t.Fatalf("secret API key leaked into snapshot:\n%s", snapText)
	}

	app.Press("id:scenario-configure")
	if got := app.Find("id:project-name").Text; got != "Atlas" {
		t.Fatalf("project name = %q, want Atlas", got)
	}
	if !app.Find("id:billing-renew").Props.Checked {
		t.Fatal("expected Billing > Auto renew to be checked")
	}
	if app.Find("id:alerts-renew").Props.Checked {
		t.Fatal("expected Alerts > Auto renew to remain unchecked")
	}
	if !app.Find("id:priority-high").Props.Selected {
		t.Fatal("expected Priority to be High")
	}
	logText := app.Find("id:observe-log").Children[0].Text
	if !strings.Contains(logText, "[agent]") {
		t.Fatalf("expected [agent] source in observe log:\n%s", logText)
	}
	if strings.Contains(logText, "sk-rotated-by-agent") {
		t.Fatalf("secret key leaked into observe log:\n%s", logText)
	}

	app.Press("id:scenario-delete")
	if got := app.Find("id:delete-state").Text; got != "Project active" {
		t.Fatalf("delete should be blocked before approval, got %q", got)
	}
	app.Find("id:confirm-banner")
	app.Press("id:confirm-approve")
	if got := app.Find("id:delete-state").Text; got != "Project deleted" {
		t.Fatalf("after approval delete state = %q, want Project deleted", got)
	}
}

func TestPlaygroundBehaviorsAndContracts(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Root(cx)
	}, desktopOpts...)

	priorityOpts := contract.PatternOptions{
		Items:    []string{"id:priority-low", "id:priority-medium", "id:priority-urgent", "id:priority-high"},
		Disabled: []string{"id:priority-urgent"},
	}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, priorityOpts)
	contract.CheckRTL(t, app, priorityOpts)

	app.Focus("id:chip-accessible")
	app.Key("enter")
	if !app.Find("id:chip-agent").Focused {
		t.Fatal("expected focus to recover to chip-agent")
	}
	app.Key("enter")
	if !app.Find("id:chip-native").Focused {
		t.Fatal("expected focus to recover to chip-native")
	}
	app.Key("enter")
	if !app.Find("id:add-tag").Focused {
		t.Fatal("expected focus to recover to add-tag fallback")
	}

	app.Focus("id:grid-A")
	app.Key("right")
	if !app.Find("id:grid-C").Focused {
		t.Fatal("expected grid-C focused after right")
	}
	app.Key("down")
	if !app.Find("id:grid-F").Focused {
		t.Fatal("expected grid-F focused after down")
	}

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Project name", "API key", "Visibility", "Rate limit", "Priority", "Delete project"},
		SecretLabels:   []string{"API key"},
		HiddenLabels:   []string{"Copy recovery code", "Configure Project"},
		ConfirmSteps:   []agent.Step{{Ref: "Delete project", Action: "press"}},
	})
}
