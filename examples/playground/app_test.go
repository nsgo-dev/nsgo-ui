package main

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
)

// The tests use a window tall enough to show the whole workspace.
var desktopOpts = []nsgotest.Option{contract.Desktop, nsgotest.Size(1180, 2400)}

func start(t *testing.T) (*nsgotest.App, *agent.Bridge) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Root(cx)
	}, desktopOpts...)
	return app, bridge
}

func ids(names ...string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "id:" + n
	}
	return out
}

func TestPlaygroundComponentPatterns(t *testing.T) {
	app, _ := start(t)

	cases := []struct {
		pattern contract.Pattern
		opts    contract.PatternOptions
		rtl     bool
	}{
		{contract.PatternSwitch, contract.PatternOptions{Selector: "id:billing-renew"}, false},
		{contract.PatternToolbar, contract.PatternOptions{
			Items: ids("tool-bold", "tool-italic", "tool-underline"), Disabled: ids("tool-italic"),
		}, true},
		{contract.PatternRadioGroup, contract.PatternOptions{
			Items: ids("plan-free", "plan-team", "plan-pro"), Disabled: ids("plan-team"),
		}, true},
		{contract.PatternTabs, contract.PatternOptions{
			Items: ids("tab-general", "tab-billing", "tab-security"), Disabled: ids("tab-billing"),
		}, true},
		{contract.PatternDisclosure, contract.PatternOptions{Trigger: "id:advanced", Content: "id:advanced-content"}, false},
		{contract.PatternAccordion, contract.PatternOptions{
			Items: ids("step-build", "step-runtime", "step-enterprise"), Disabled: ids("step-enterprise"),
		}, false},
		{contract.PatternListbox, contract.PatternOptions{
			Selector: "id:region",
			Items:    ids("region-us-east", "region-eu-west", "region-eu-central", "region-ap-south", "region-sa-east"),
			Disabled: ids("region-ap-south"),
		}, false},
		{contract.PatternCombobox, contract.PatternOptions{
			Trigger:  "id:framework",
			Content:  "id:framework-popup",
			Items:    ids("framework-next", "framework-nuxt", "framework-remix", "framework-svelte", "framework-astro", "framework-gatsby"),
			Disabled: ids("framework-gatsby"),
		}, false},
		{contract.PatternDialog, contract.PatternOptions{Trigger: "id:rename", Content: "id:rename-dialog"}, false},
		{contract.PatternPopover, contract.PatternOptions{Trigger: "id:filters", Content: "id:filters-panel"}, false},
		{contract.PatternMenu, contract.PatternOptions{
			Trigger:  "id:actions",
			Content:  "id:actions-menu",
			Items:    ids("action-duplicate", "action-archive", "action-export-json", "action-export-csv", "action-transfer"),
			Disabled: ids("action-transfer"),
		}, false},
		{contract.PatternAlertDialog, contract.PatternOptions{Trigger: "id:delete-project", Content: "id:delete-dialog"}, false},
		{contract.PatternRadioGroup, contract.PatternOptions{
			Items:    ids("priority-low", "priority-medium", "priority-urgent", "priority-high"),
			Disabled: ids("priority-urgent"),
		}, true},
	}
	// The App belongs to this goroutine, so the cases run in turn rather
	// than as subtests; each failure names its pattern.
	for _, c := range cases {
		contract.CheckPattern(t, app, c.pattern, c.opts)
		if c.rtl {
			contract.CheckRTL(t, app, c.opts)
		}
	}
	if got := app.Find("id:framework").Text; got != "Next.js" {
		t.Errorf("combobox input = %q after picking the first option", got)
	}
	if !app.Find("id:region-us-east").Props.Selected {
		t.Error("listbox pattern should leave the first region selected")
	}
}

func TestPlaygroundCustomBehaviors(t *testing.T) {
	app, _ := start(t)

	app.Focus("id:chip-accessible")
	app.Key("enter")
	contract.CheckFocus(t, app, "id:chip-agent")
	app.Key("enter")
	contract.CheckFocus(t, app, "id:chip-native")
	app.Key("enter")
	contract.CheckFocus(t, app, "id:add-tag")

	app.Focus("id:grid-A")
	app.Key("right")
	contract.CheckFocus(t, app, "id:grid-C")
	app.Key("down")
	contract.CheckFocus(t, app, "id:grid-F")
}

func TestPlaygroundAgentReady(t *testing.T) {
	app, bridge := start(t)
	open := map[string]any{"open": false}
	disclosure := []string{"close", "open", "setOpen", "toggle"}
	picks := []string{"clear", "setValue", "toggle"}

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{
			"Project name", "API key", "Visibility", "Rate limit", "Billing > Auto renew", "Alerts > Auto renew",
			"Formatting", "Formatting > Bold", "Settings", "Plan", "Advanced", "Deployment", "Region", "Framework",
			"Rename project", "Filters", "Actions", "Priority", "Delete project",
		},
		SecretLabels: []string{"API key"},
		HiddenLabels: []string{
			"Copy recovery code",                                                               // agent.Hidden
			"Two-factor auth", "Webhook URL", "Cache dependencies", "Only failing", "New name", // closed containers
		},
		ConfirmSteps: []agent.Step{
			{Ref: "Delete project", Action: "open"},
			{Ref: "Delete project", Action: "confirm"},
		},
		Components: []contract.ComponentCheck{
			{Ref: "Project name", Kind: "input", State: map[string]any{"value": "Starter", "required": true}},
			{Ref: "Formatting", Kind: "toolbar"},
			{Ref: "Settings", Kind: "tabs", State: map[string]any{"value": "general"}, Items: []string{"general", "billing", "security"}},
			{Ref: "Plan", Kind: "radiogroup", State: map[string]any{"value": "free"}, Items: []string{"free", "team", "pro"}},
			{Ref: "Advanced", Kind: "collapsible", State: open, Actions: disclosure},
			{Ref: "Deployment", Kind: "accordion", Items: []string{"build", "runtime", "enterprise"}},
			{Ref: "Region", Kind: "listbox", State: map[string]any{"value": "us-east"}, Actions: picks},
			{Ref: "Framework", Kind: "combobox", State: open, Actions: picks},
			{Ref: "Rename project", Kind: "dialog", State: open, Actions: disclosure},
			{Ref: "Filters", Kind: "popover", State: open, Actions: disclosure},
			{Ref: "Actions", Kind: "menu", State: open, Items: []string{"duplicate", "archive", "export-json", "export-csv", "transfer"}},
			{Ref: "Priority", Kind: "segmented", State: map[string]any{"value": "medium"}, Actions: []string{"setValue"}},
			{Ref: "Delete project", Kind: "alertdialog", State: open, Actions: []string{"cancel", "close", "confirm", "open", "setOpen", "toggle"}},
		},
		Reveals: []contract.RevealCheck{
			{Step: agent.Step{Ref: "Two-factor auth", Action: "setChecked", Args: []any{true}}, Shown: ids("panel-security")},
			{Step: agent.Step{Ref: "Webhook URL", Action: "setValue", Args: []any{"https://example.com"}}, Shown: ids("advanced-content")},
			{Step: agent.Step{Ref: "Cache dependencies", Action: "setChecked", Args: []any{true}}, Shown: ids("step-build-content")},
			{Step: agent.Step{Ref: "Only failing", Action: "setChecked", Args: []any{true}}, Shown: ids("filters-panel")},
		},
	})
}

func TestPlaygroundConsoleScenarios(t *testing.T) {
	app := nsgotest.Start(t, Root, desktopOpts...)
	status := func() string { return app.Find("id:agent-status").Text }
	result := func() string { return app.Find("id:agent-result").Text }
	expectStatus := func(want string) {
		t.Helper()
		if !strings.Contains(status(), want) {
			t.Fatalf("status = %q, want it to contain %q", status(), want)
		}
	}

	// Snapshot: secrets, agent.Hidden and closed containers stay out.
	app.Press("id:scenario-snapshot")
	expectStatus("Snapshot:")
	snap := app.Find("id:snapshot-json").Text
	for _, leak := range []string{"sk-demo-initial-key", "Copy recovery code", "Two-factor auth", "Agent Console", "Configure project"} {
		if strings.Contains(snap, leak) {
			t.Fatalf("snapshot leaks %q:\n%s", leak, snap)
		}
	}

	// Query(Within) filters a component's items.
	app.Press("id:scenario-query")
	expectStatus("2 items")
	if r := result(); !strings.Contains(r, "eu-west") || !strings.Contains(r, "eu-central") || strings.Contains(r, "us-east") {
		t.Fatalf("query result:\n%s", r)
	}

	// Act across nsgoui controls, headless components and the custom one.
	app.Press("id:scenario-configure")
	expectStatus("Configure project: ok")
	if got := app.Find("id:project-name").Text; got != "Atlas" {
		t.Fatalf("project name = %q", got)
	}
	if !app.Find("id:billing-renew").Props.Checked || app.Find("id:alerts-renew").Props.Checked {
		t.Fatal("only Billing > Auto renew should be on")
	}
	checks := map[string]bool{
		"plan-pro":       app.Find("id:plan-pro").Props.Checked,
		"region-eu-west": app.Find("id:region-eu-west").Props.Selected,
		"priority-high":  app.Find("id:priority-high").Props.Selected,
		"framework":      app.Find("id:framework").Text == "SvelteKit",
		"last-action":    app.Find("id:last-action").Text == "Last action: duplicate",
	}
	for name, ok := range checks {
		if !ok {
			t.Errorf("configure did not update %s", name)
		}
	}
	if log := app.Find("id:observe-log").Text; !strings.Contains(log, `[agent] segmented "Priority".value`) {
		t.Fatalf("observe log:\n%s", log)
	}

	// Reveals: targets inside an inactive tab, a closed collapsible, a
	// closed accordion item and a closed popover.
	app.Press("id:scenario-reveal")
	expectStatus("Reveal: ok")
	if !app.Find("id:two-factor").Props.Checked || !app.Find("id:tab-security").Props.Selected {
		t.Fatal("two-factor auth not revealed")
	}
	if app.Find("id:webhook").Text != "https://hooks.example.com/deploy" || !app.Find("id:advanced").Props.Expanded {
		t.Fatal("webhook not revealed")
	}
	if !app.Find("id:cache").Props.Checked {
		t.Fatal("cache dependencies not revealed")
	}
	if app.Exists("id:filters-panel") || !app.FindMounted("id:only-failing").Props.Checked {
		t.Fatal("only failing should be on with the popover closed again")
	}

	// Secret: written, never read back or logged.
	app.Press("id:scenario-secret")
	expectStatus("reading it back refused")
	for _, sel := range []string{"id:observe-log", "id:agent-result", "id:snapshot-json"} {
		if strings.Contains(app.Find(sel).Text, "sk-rotated-by-agent") {
			t.Fatalf("%s leaks the secret", sel)
		}
	}

	// Hidden: agents cannot reach controls inside agent.Hidden.
	app.Press("id:scenario-hidden")
	expectStatus("Try hidden: not_found")

	// Confirm: refused until a person approves, denied, then approved.
	app.Press("id:scenario-delete")
	expectStatus("needs_confirmation")
	app.Press("id:confirm-deny")
	expectStatus("denied")
	if app.Exists("id:confirm-banner") || app.Find("id:delete-state").Text != "Project active" {
		t.Fatal("deny should keep the project")
	}
	app.Press("id:scenario-delete")
	app.Press("id:confirm-approve")
	expectStatus("Delete project (approved): ok")
	if app.Exists("id:confirm-banner") || app.Find("id:delete-state").Text != "Project deleted" || app.Exists("id:delete-dialog") {
		t.Fatalf("approval should delete the project and close the dialog; status %q", status())
	}

	// Commands go through the same bridge.
	app.Type("id:agent-command", "query Framework = kit")
	app.Submit("id:agent-command")
	if r := result(); !strings.Contains(r, "svelte") || strings.Contains(r, "next") {
		t.Fatalf("command query result:\n%s", r)
	}
	app.Type("id:agent-command", "set Alerts > Auto renew = true")
	app.Submit("id:agent-command")
	if !app.Find("id:alerts-renew").Props.Checked {
		t.Fatalf("set command failed: %q", status())
	}
}
