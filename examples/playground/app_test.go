package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// The tests use a window tall enough to show the sections they mount, and
// start a window tall enough to show the whole workspace, so that its
// popups open under triggers in view.
var (
	desktopOpts   = []nsgotest.Option{contract.Desktop, nsgotest.Size(1180, 4000)}
	workspaceOpts = []nsgotest.Option{contract.Desktop, nsgotest.Size(1180, 20000)}
)

func start(t *testing.T) (*nsgotest.App, *agent.Bridge) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		// The whole workspace fits in one snapshot.
		bridge = agent.New(cx, agent.Options{MaxSnapshot: 400})
		return Root(cx)
	}, workspaceOpts...)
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
	app, _ := mount(t, billingPart, navigationSection, disclosureSection, selectionSection, overlaySection, safetySection, customSection)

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
			Items: ids("rating-1", "rating-2", "rating-3", "rating-4", "rating-5"),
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

func TestPlaygroundV02Patterns(t *testing.T) {
	app, _ := mount(t, controlsSection, inputsSection, feedbackSection, commandSection)

	app.Press("id:command-open")
	cases := []struct {
		pattern contract.Pattern
		opts    contract.PatternOptions
		rtl     bool
	}{
		{contract.PatternToggleButton, contract.PatternOptions{Selector: "id:pin"}, false},
		{contract.PatternToggleGroup, contract.PatternOptions{
			Selector: "id:alignment",
			Items:    ids("align-left", "align-center", "align-justify", "align-right"),
			Disabled: ids("align-justify"),
		}, true},
		{contract.PatternSegmented, contract.PatternOptions{
			Selector: "id:priority",
			Items:    ids("priority-low", "priority-medium", "priority-urgent", "priority-high"),
			Disabled: ids("priority-urgent"),
		}, true},
		{contract.PatternProgress, contract.PatternOptions{Selector: "id:deploy-progress"}, false},
		{contract.PatternMeter, contract.PatternOptions{Selector: "id:storage"}, false},
		{contract.PatternPagination, contract.PatternOptions{
			Selector: "id:deployments", Items: ids("page-1", "page-2", "page-3"), Next: "id:page-next", Previous: "id:page-prev", LayoutOnly: true,
		}, true},
		{contract.PatternSpinButton, contract.PatternOptions{Selector: "id:replicas", Next: "id:replicas-inc", Previous: "id:replicas-dec"}, false},
		{contract.PatternOTP, contract.PatternOptions{Items: ids("code-0", "code-1", "code-2", "code-3", "code-4", "code-5")}, true},
		{contract.PatternTokenInput, contract.PatternOptions{Trigger: "id:domain-input", Content: "id:domains", Text: "docs.example.com"}, false},
		{contract.PatternTooltip, contract.PatternOptions{Trigger: "id:copy-url", Content: "id:copy-url-tip"}, false},
		{contract.PatternHoverCard, contract.PatternOptions{Trigger: "id:owner", Content: "id:owner-card"}, false},
		{contract.PatternDrawer, contract.PatternOptions{Trigger: "id:environment", Content: "id:environment-panel"}, false},
		{contract.PatternTree, contract.PatternOptions{
			Selector: "id:files", Items: ids("file-docs", "file-src", "file-README.md"), Reorder: true,
		}, false},
	}
	// The palette's dialog is open, so check the palette before the rest.
	contract.CheckPattern(t, app, contract.PatternCommand, contract.PatternOptions{
		Trigger:  "id:command-input",
		Content:  "id:command-list",
		Items:    ids("cmd-duplicate", "cmd-archive", "cmd-transfer", "cmd-environment", "cmd-theme"),
		Disabled: ids("cmd-transfer"),
	})
	app.Key("escape")
	contract.CheckPattern(t, app, contract.PatternDialog, contract.PatternOptions{Trigger: "id:command-open", Content: "id:command-dialog"})
	for _, c := range cases {
		contract.CheckPattern(t, app, c.pattern, c.opts)
		if c.rtl {
			contract.CheckRTL(t, app, c.opts)
		}
	}
	app.Press("id:environment")
	contract.CheckRTL(t, app, contract.PatternOptions{Content: "id:environment-panel"})
	app.Key("escape")

	if got := app.Find("id:code-state").Text; got != "Code verified" {
		t.Errorf("code state = %q after filling the code", got)
	}
}

// TestPlaygroundToastRegion mounts only the section with the Deploy
// button: the check runs the clock for a minute, laying out every mounted
// view each frame.
func TestPlaygroundToastRegion(t *testing.T) {
	app, _ := mount(t, feedbackSection)
	app.Press("id:deploy")
	toastID := app.Find("id:toasts").Children[0].Props.TestID
	contract.CheckPattern(t, app, contract.PatternToastRegion, contract.PatternOptions{Selector: "id:toasts", Items: ids(toastID)})
}

func TestPlaygroundCustomBehaviors(t *testing.T) {
	app, _ := mount(t, customSection)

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
	hidden := []string{
		"Copy recovery code",                                                               // agent.Hidden
		"Two-factor auth", "Webhook URL", "Cache dependencies", "Only failing", "New name", // closed containers
		"Preview deployments", "Message owner", "Copies the deploy URL",
	}

	// Forms is active on startup, along with the Catalog tabs, Color scheme
	// switcher, and window-level Notifications toaster.
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{
			"Catalog", "Color scheme", "Notifications",
			"Project name", "API key", "Visibility", "Rate limit", "Billing > Auto renew", "Alerts > Auto renew",
			"Replicas", "Database password", "Verification code", "Domains",
		},
		SecretLabels: []string{"API key", "Database password", "Verification code"},
		HiddenLabels: hidden,
		ConfirmSteps: []agent.Step{
			{Ref: "Delete project", Action: "open"},
			{Ref: "Delete project", Action: "confirm"},
		},
		Components: []contract.ComponentCheck{
			{Ref: "Catalog", Kind: "tabs", State: map[string]any{"value": "forms"}, Items: []string{"forms", "navigation", "overlays", "collections", "dates", "display", "specialist", "behaviors"}},
			{Ref: "Color scheme", Kind: "segmented", Items: []string{"light", "dark", "system"}},
			{Ref: "Project name", Kind: "input", State: map[string]any{"value": "Starter", "required": true}},
			{Ref: "Replicas", Kind: "numberinput", State: map[string]any{"value": 2, "min": 1, "max": 10}},
			{Ref: "Database password", Kind: "passwordinput", State: map[string]any{"visible": false}},
			{Ref: "Verification code", Kind: "otpinput", State: map[string]any{"length": 6, "complete": false}, Actions: []string{"setValue", "clear"}},
			{Ref: "Domains", Kind: "tokeninput", State: map[string]any{"value": []string{"example.com"}}},
			{Ref: "Notifications", Kind: "toaster", State: map[string]any{"count": 0}, Actions: []string{"act", "clear", "dismiss"}},
		},
	})

	// Switching to each of the other catalog groups exposes its controls with
	// accessible labels and the expected agent-ready shape.
	groups := []struct {
		id   string
		opts contract.AgentReadyOptions
	}{
		{
			id: "navigation",
			opts: contract.AgentReadyOptions{
				RequiredLabels: []string{"Formatting", "Formatting > Bold", "Settings", "Plan"},
				HiddenLabels:   hidden,
				Components: []contract.ComponentCheck{
					{Ref: "Formatting", Kind: "toolbar"},
					{Ref: "Settings", Kind: "tabs", State: map[string]any{"value": "general"}, Items: []string{"general", "billing", "security"}},
					{Ref: "Plan", Kind: "radiogroup", State: map[string]any{"value": "free"}, Items: []string{"free", "team", "pro"}},
				},
			},
		},
		{
			id: "overlays",
			opts: contract.AgentReadyOptions{
				RequiredLabels: []string{
					"Rename project", "Filters", "Actions", "Delete project",
					"Deploy", "Copy URL", "Ada Lovelace", "Environment",
				},
				HiddenLabels: hidden,
				Components: []contract.ComponentCheck{
					{Ref: "Rename project", Kind: "dialog", State: open, Actions: disclosure},
					{Ref: "Filters", Kind: "popover", State: open, Actions: disclosure},
					{Ref: "Actions", Kind: "menu", State: open, Items: []string{"duplicate", "archive", "export-json", "export-csv", "transfer"}},
					{Ref: "Ada Lovelace", Kind: "hovercard", State: open, Actions: disclosure},
					{Ref: "Environment", Kind: "drawer", State: open, Actions: disclosure},
					{Ref: "Delete project", Kind: "alertdialog", State: open, Actions: []string{"cancel", "close", "confirm", "open", "setOpen", "toggle"}},
				},
			},
		},
		{
			id: "collections",
			opts: contract.AgentReadyOptions{
				RequiredLabels: []string{"Region", "Framework", "Commands", "Command palette", "Files"},
				HiddenLabels:   hidden,
				Components: []contract.ComponentCheck{
					{Ref: "Region", Kind: "listbox", State: map[string]any{"value": "us-east"}, Actions: picks},
					{Ref: "Framework", Kind: "combobox", State: open, Actions: picks},
					{Ref: "Commands", Kind: "command", Actions: []string{"back", "run"}},
					{Ref: "Files", Kind: "tree", Actions: []string{"setValue", "toggle", "clear", "expand", "collapse", "expandAll", "collapseAll", "move"}},
					{Ref: "Upload", Kind: "tree", State: map[string]any{"checked": []string{}}, Actions: []string{"setValue", "toggle", "clear", "expand", "collapse", "expandAll", "collapseAll", "check", "setChecked"}},
					{Ref: "Documentation", Kind: "tree", State: map[string]any{"current": "guide/install"}, Actions: []string{"expand", "collapse", "expandAll", "collapseAll", "activate"}},
					{Ref: "Server", Kind: "tree", Items: []string{"/srv", "/logs", "/README"}},
				},
			},
		},
		{
			id:   "dates",
			opts: contract.AgentReadyOptions{HiddenLabels: hidden},
		},
		{
			id: "display",
			opts: contract.AgentReadyOptions{
				RequiredLabels: []string{"Advanced", "Deployment", "Priority", "Pin project", "Alignment", "Deploy progress", "Storage", "Deployments"},
				HiddenLabels:   hidden,
				Components: []contract.ComponentCheck{
					{Ref: "Advanced", Kind: "collapsible", State: open, Actions: disclosure},
					{Ref: "Deployment", Kind: "accordion", Items: []string{"build", "runtime", "enterprise"}},
					{Ref: "Priority", Kind: "segmented", State: map[string]any{"value": "medium"}, Actions: []string{"setValue"}},
					{Ref: "Pin project", Kind: "toggle", State: map[string]any{"pressed": false}, Actions: []string{"toggle", "setPressed"}},
					{Ref: "Alignment", Kind: "togglegroup", State: map[string]any{"value": []string{"left"}}, Items: []string{"left", "center", "justify", "right"}},
					{Ref: "Deploy progress", Kind: "progress", State: map[string]any{"value": 60, "status": "progressing"}, Actions: []string{}},
					{Ref: "Storage", Kind: "meter", State: map[string]any{"value": 18, "level": "optimum"}, Actions: []string{}},
					{Ref: "Deployments", Kind: "pagination", State: map[string]any{"page": 1, "count": 12}, Actions: []string{"setPage", "next", "previous", "first", "last"}},
				},
			},
		},
		{
			id:   "specialist",
			opts: contract.AgentReadyOptions{HiddenLabels: hidden},
		},
		{
			id: "behaviors",
			opts: contract.AgentReadyOptions{
				RequiredLabels: []string{"Rating"},
				HiddenLabels:   hidden,
				Components: []contract.ComponentCheck{
					{Ref: "Rating", Kind: "rating", State: map[string]any{"value": "3"}, Items: []string{"1", "2", "3", "4", "5"}},
				},
			},
		},
	}
	for _, g := range groups {
		app.Press("id:catalog-tab-" + g.id)
		contract.CheckAgentReady(t, app, bridge, g.opts)
	}

	// Return to Forms and verify cross-group Reveals through nested containers.
	app.Press("id:catalog-tab-forms")
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Reveals: []contract.RevealCheck{
			{Step: agent.Step{Ref: "Two-factor auth", Action: "setChecked", Args: []any{true}}, Shown: ids("catalog-panel-navigation", "panel-security")},
			{Step: agent.Step{Ref: "Webhook URL", Action: "setValue", Args: []any{"https://example.com"}}, Shown: ids("catalog-panel-display", "advanced-content")},
			{Step: agent.Step{Ref: "Cache dependencies", Action: "setChecked", Args: []any{true}}, Shown: ids("catalog-panel-display", "step-build-content")},
			{Step: agent.Step{Ref: "Only failing", Action: "setChecked", Args: []any{true}}, Shown: ids("catalog-panel-overlays", "filters-panel")},
			{Step: agent.Step{Ref: "Message owner", Action: "press"}, Shown: ids("catalog-panel-overlays", "owner-card")},
			{Step: agent.Step{Ref: "Preview deployments", Action: "setChecked", Args: []any{true}}, Shown: ids("catalog-panel-overlays", "environment-panel")},
		},
	})
}

func TestPlaygroundConsoleScenarios(t *testing.T) {
	app, _ := mountConsole(t, consoleParts...)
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
	snapView := app.Find("id:snapshot-json")
	snap := snapView.Text
	if snapView.Frame.Size.Height > 1000 {
		t.Fatalf("snapshot-json height = %.1f pt, want <= 1000 pt (capped by MaxLines)", snapView.Frame.Size.Height)
	}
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
	more := map[string]bool{
		"rating-5":     app.Find("id:rating-5").Props.Checked,
		"pin":          app.Find("id:pin").Props.Pressed,
		"align-center": app.Find("id:align-center").Props.Pressed,
		"page-3":       app.Find("id:page-3").Props.Selected,
		"replicas":     app.Find("id:replicas").Text == "4",
		"domains":      len(app.Find("id:domains").Children) == 2,
	}
	for name, ok := range more {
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

	// Run a command by its label: it opens the drawer, whose switch the
	// next step sets before closing it.
	app.Press("id:scenario-command")
	expectStatus("Run command: ok")
	if got := app.Find("id:last-command").Text; got != "Last command: View > Open environment" {
		t.Fatalf("last command = %q", got)
	}
	if app.Exists("id:environment-panel") || !app.FindMounted("id:previews").Props.Checked {
		t.Fatal("preview deployments should be on with the drawer closed")
	}

	// Set the one-time code, a secret agents write but never read.
	app.Press("id:scenario-code")
	expectStatus("Enter code: ok")
	if got := app.Find("id:code-state").Text; got != "Code verified" {
		t.Fatalf("code state = %q", got)
	}
	for _, sel := range []string{"id:observe-log", "id:agent-result", "id:snapshot-json"} {
		if strings.Contains(app.Find(sel).Text, "482913") {
			t.Fatalf("%s leaks the code", sel)
		}
	}

	// Move a tree node.
	app.Press("id:scenario-move")
	expectStatus("Move file: ok")
	if got := app.Find("id:readme-place").Text; got != "README.md is in docs" {
		t.Fatalf("readme place = %q", got)
	}
	if !app.Exists("id:file-README.md") {
		t.Fatal("the moved file should show inside its expanded folder")
	}

	// Act on a toast: deploy, then undo through the toaster.
	app.Press("id:scenario-toast")
	expectStatus("Undo deploy: ok")
	if got := app.Find("id:deploy-state").Text; got != "Deploy undone" || len(app.Query("id:toasts")) != 0 {
		t.Fatalf("deploy state = %q, toasts shown = %d", got, len(app.Query("id:toasts")))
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

	// Approval prompt: each step on the confirmed dialog waits in the
	// banner for a person, who denies the first and then approves both.
	waitFor := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s; status %q", what, status())
			}
			time.Sleep(2 * time.Millisecond)
			app.Settle()
		}
	}
	prompt := func(action string) {
		t.Helper()
		waitFor("the approval banner", func() bool {
			return app.Exists("id:confirm-message") && strings.Contains(app.Find("id:confirm-message").Text, action+` "Delete project"`)
		})
		if msg := app.Find("id:confirm-message").Text; !strings.Contains(msg, "Deletes the project") {
			t.Fatalf("banner = %q", msg)
		}
	}
	app.Press("id:scenario-delete")
	prompt("open")
	app.Press("id:confirm-deny")
	waitFor("the refusal", func() bool { return strings.Contains(status(), "Delete project: refused") })
	if app.Exists("id:confirm-banner") || app.Find("id:delete-state").Text != "Project active" || app.Exists("id:delete-dialog") {
		t.Fatal("deny should keep the project and the dialog closed")
	}
	app.Press("id:scenario-delete")
	prompt("open")
	app.Press("id:confirm-approve")
	prompt("confirm")
	app.Press("id:confirm-approve")
	waitFor("the approved delete", func() bool { return strings.Contains(status(), "Delete project: ok") })
	if app.Exists("id:confirm-banner") || app.Find("id:delete-state").Text != "Project deleted" || app.Exists("id:delete-dialog") {
		t.Fatalf("approval should delete the project and close the dialog; status %q", status())
	}

	// Undo by source: the agent's changes go back, a person's stay.
	app.Type("id:project-name", "!")
	app.Press("id:scenario-undo")
	expectStatus("Undo agent changes:")
	if got := app.Find("id:project-name").Text; got != "Atlas!" {
		t.Fatalf("a person's edit should stay: project name %q", got)
	}
	if app.Find("id:billing-renew").Props.Checked || app.Find("id:priority-high").Props.Selected {
		t.Fatal("the agent's switch and priority should be back")
	}

	// Staged changes: tried on the real controls, then reverted.
	app.Press("id:scenario-stage")
	expectStatus("Stage changes: 3 staged")
	if !app.Find("id:billing-renew").Props.Checked {
		t.Fatal("staged switch should be on")
	}
	app.Press("id:scenario-revert")
	expectStatus("Revert staged: 3 put back, 0 not restored")
	if app.Find("id:billing-renew").Props.Checked {
		t.Fatal("reverted switch should be off")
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

func TestPlaygroundCommandHighlight(t *testing.T) {
	app, _ := mount(t, commandSection)
	app.Press("id:command-open")
	app.Type("id:command-input", "ENV")
	label := app.Find("id:cmd-environment").Children[0]
	var bold []string
	for _, sp := range label.Spans {
		if sp.Style.Font.Weight == core.FontWeightBold {
			bold = append(bold, label.Text[sp.Start:sp.End])
		}
	}
	if label.Text != "Open environment" || len(bold) != 1 || bold[0] != "env" {
		t.Fatalf("highlighted %q in %q, want env", bold, label.Text)
	}
}

func TestPlaygroundConsoleHistory(t *testing.T) {
	app, _ := mountConsole(t, consoleParts...)
	status := func() string { return app.Find("id:agent-status").Text }
	log := func() string { return app.Find("id:history-log").Text }
	at := func(pos, of int) string { return fmt.Sprintf("Position %d of %d", pos, of) }
	// The workspace may record changes of its own as it starts.
	base := 0
	fmt.Sscanf(log(), "Position %d", &base)

	// A person's typing and an agent's switch are two entries.
	app.Type("id:project-name", " app")
	app.Type("id:agent-command", "set Billing > Auto renew = true")
	app.Submit("id:agent-command")
	if !strings.HasPrefix(log(), at(base+2, base+2)) ||
		!strings.Contains(log(), `→ Agent set "Auto renew" checked to true`) ||
		!strings.Contains(log(), `Keyboard set "Project name" to "Starter app"`) {
		t.Fatalf("history log:\n%s", log())
	}

	// Step back puts the switch back, then the name; forward redoes both.
	app.Press("id:scenario-back")
	if app.Find("id:billing-renew").Props.Checked || !strings.Contains(status(), fmt.Sprintf("position %d → %d", base+2, base+1)) {
		t.Fatalf("step back: status %q", status())
	}
	app.Press("id:scenario-back")
	if got := app.Find("id:project-name").Text; got != "Starter" {
		t.Fatalf("project name after two steps back = %q", got)
	}
	if !strings.HasPrefix(log(), at(base, base+2)) {
		t.Fatalf("history log:\n%s", log())
	}
	app.Press("id:scenario-forward")
	app.Press("id:scenario-forward")
	if app.Find("id:project-name").Text != "Starter app" || !app.Find("id:billing-renew").Props.Checked {
		t.Fatalf("step forward: status %q", status())
	}
	app.Press("id:scenario-forward")
	if !strings.Contains(status(), fmt.Sprintf("position %d → %d", base+2, base+2)) {
		t.Fatalf("stepping forward past the end: status %q", status())
	}

	// A change made after stepping back drops the entries after it.
	app.Press("id:scenario-back")
	app.Press("id:scenario-channel")
	if !strings.HasPrefix(log(), at(base+2, base+2)) || strings.Contains(log(), `"Auto renew"`) {
		t.Fatalf("history log after a new change:\n%s", log())
	}
}
