package main

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var catalogGroupIDs = []string{
	"forms",
	"navigation",
	"overlays",
	"collections",
	"dates",
	"display",
	"specialist",
	"behaviors",
}

func TestPlaygroundThreePaneLayoutAndSidebar(t *testing.T) {
	checkGeometry := func(t *testing.T, width, height core.Points) *nsgotest.App {
		t.Helper()
		app := nsgotest.Start(t, Root, contract.Desktop, nsgotest.Size(width, height))
		sidebar := app.Find("id:catalog-sidebar")
		workspace := app.Find("id:catalog-workspace")
		console := app.Find("id:agent-console")

		if sidebar.Frame.Size.Width != 220 {
			t.Fatalf("at width %.0f: sidebar width = %.1f, want 220", width, sidebar.Frame.Size.Width)
		}
		if console.Frame.Size.Width != 400 {
			t.Fatalf("at width %.0f: console width = %.1f, want 400", width, console.Frame.Size.Width)
		}
		wantCenter := width - 220 - 400
		if workspace.Frame.Size.Width != wantCenter {
			t.Fatalf("at width %.0f: workspace width = %.1f, want %.1f", width, workspace.Frame.Size.Width, wantCenter)
		}
		if !(sidebar.Frame.Origin.X < workspace.Frame.Origin.X && workspace.Frame.Origin.X < console.Frame.Origin.X) {
			t.Fatalf("panes not ordered left-to-right: sidebar=%.1f workspace=%.1f console=%.1f",
				sidebar.Frame.Origin.X, workspace.Frame.Origin.X, console.Frame.Origin.X)
		}
		return app
	}

	// Narrow window (MinWidth) must never squeeze sidebar or Agent Console.
	checkGeometry(t, 900, 600)

	// Standard desktop window: verify click switching, keyboard navigation,
	// and color scheme switching.
	app := checkGeometry(t, 1180, 800)

	// Starts on Forms.
	if !app.Find("id:catalog-tab-forms").Props.Selected || !app.Exists("id:catalog-panel-forms") {
		t.Fatal("playground should start on the Forms group")
	}
	if app.Exists("id:catalog-panel-navigation") {
		t.Fatal("inactive Navigation panel should be hidden on startup")
	}

	// Click navigation across all 8 catalog groups.
	for _, id := range catalogGroupIDs {
		app.Press("id:catalog-tab-" + id)
		if !app.Find("id:catalog-tab-" + id).Props.Selected {
			t.Fatalf("tab %q not selected after press", id)
		}
		if !app.Exists("id:catalog-panel-" + id) {
			t.Fatalf("panel %q not shown after selecting its tab", id)
		}
		for _, other := range catalogGroupIDs {
			if other != id && app.Exists("id:catalog-panel-"+other) {
				t.Fatalf("panel %q still visible after switching to %q", other, id)
			}
		}
	}

	// Keyboard navigation (vertical tabs pattern: Down/Up/Home/End).
	tabSelectors := make([]string, len(catalogGroupIDs))
	for i, id := range catalogGroupIDs {
		tabSelectors[i] = "id:catalog-tab-" + id
	}
	app.Press("id:catalog-tab-forms")
	contract.CheckPattern(t, app, contract.PatternTabs, contract.PatternOptions{
		Items:       tabSelectors,
		ForwardKey:  "down",
		BackwardKey: "up",
	})

	// Explicit Home/End/Down check updating the center panel.
	app.Focus("id:catalog-tab-forms")
	app.Key("down")
	if !app.Find("id:catalog-tab-navigation").Props.Selected || !app.Exists("id:catalog-panel-navigation") {
		t.Fatal("Down from Forms did not switch to Navigation")
	}
	app.Key("end")
	if !app.Find("id:catalog-tab-behaviors").Props.Selected || !app.Exists("id:catalog-panel-behaviors") {
		t.Fatal("End did not jump to Behaviors")
	}
	app.Key("home")
	if !app.Find("id:catalog-tab-forms").Props.Selected || !app.Exists("id:catalog-panel-forms") {
		t.Fatal("Home did not return to Forms")
	}

	// Color scheme switcher updates appearance and persists under playground.scheme.
	app.Press("id:sidebar-scheme-dark")
	if raw, _ := app.Storage().GetItem("playground.scheme"); raw != `"dark"` {
		t.Fatalf("stored scheme = %q, want %q", raw, `"dark"`)
	}
	if got := app.Find("id:window").Style.Background; got != darkTokens.paper {
		t.Fatalf("dark window background = %#x, want %#x", got, darkTokens.paper)
	}
	if got := app.Find("id:catalog-sidebar").Style.Background; got != darkTokens.surface1 {
		t.Fatalf("dark sidebar background = %#x, want %#x", got, darkTokens.surface1)
	}
	if got := app.Find("id:agent-console").Style.Background; got != darkTokens.surface1 {
		t.Fatalf("dark console background = %#x, want %#x", got, darkTokens.surface1)
	}

	app.Press("id:sidebar-scheme-light")
	if raw, _ := app.Storage().GetItem("playground.scheme"); raw != `"light"` {
		t.Fatalf("stored scheme = %q, want %q", raw, `"light"`)
	}
	if got := app.Find("id:window").Style.Background; got != lightTokens.paper {
		t.Fatalf("light window background = %#x, want %#x", got, lightTokens.paper)
	}

	app.Press("id:sidebar-scheme-system")
	if raw, _ := app.Storage().GetItem("playground.scheme"); raw != `"system"` {
		t.Fatalf("stored scheme = %q, want %q", raw, `"system"`)
	}
}

func TestPlaygroundCrossGroupConsoleScenarios(t *testing.T) {
	app, _ := start(t)
	status := func() string { return app.Find("id:agent-status").Text }
	result := func() string { return app.Find("id:agent-result").Text }
	expectStatus := func(want string) {
		t.Helper()
		if !strings.Contains(status(), want) {
			t.Fatalf("status = %q, want it to contain %q", status(), want)
		}
	}

	// Starting on Forms, Query regions switches to Collections and returns EU regions.
	app.Press("id:scenario-query")
	expectStatus("2 items")
	if r := result(); !strings.Contains(r, "eu-west") || !strings.Contains(r, "eu-central") {
		t.Fatalf("query result:\n%s", r)
	}
	if !app.Find("id:catalog-tab-collections").Props.Selected {
		t.Fatal("Query regions should reveal Collections")
	}

	// Return to Forms and run Configure project across Forms, Navigation,
	// Collections, Overlays, and Display and layout.
	app.Press("id:catalog-tab-forms")
	app.Press("id:scenario-configure")
	expectStatus("Configure project: ok")
	if got := app.FindMounted("id:project-name").Text; got != "Atlas" {
		t.Fatalf("project name = %q, want Atlas", got)
	}
	if !app.FindMounted("id:plan-pro").Props.Checked {
		t.Fatal("Plan should be Pro after Configure project")
	}
	if !app.FindMounted("id:region-eu-west").Props.Selected {
		t.Fatal("Region should be EU West after Configure project")
	}
	if !app.FindMounted("id:pin").Props.Pressed {
		t.Fatal("Pin project should be pressed after Configure project")
	}

	// Return to Forms and reveal nested hidden controls in Navigation,
	// Display and layout, and Overlays.
	app.Press("id:catalog-tab-forms")
	app.Press("id:scenario-reveal")
	expectStatus("Reveal: ok")
	if !app.FindMounted("id:two-factor").Props.Checked {
		t.Fatal("Two-factor auth not checked after cross-group Reveal")
	}
	if got := app.FindMounted("id:webhook").Text; got != "https://hooks.example.com/deploy" {
		t.Fatalf("Webhook URL = %q after cross-group Reveal", got)
	}
	if !app.FindMounted("id:cache").Props.Checked {
		t.Fatal("Cache dependencies not checked after cross-group Reveal")
	}
	if !app.FindMounted("id:only-failing").Props.Checked {
		t.Fatal("Only failing not checked after cross-group Reveal")
	}

	// Run command (Collections -> Overlays drawer) and Move file (Collections).
	app.Press("id:catalog-tab-forms")
	app.Press("id:scenario-command")
	expectStatus("Run command: ok")
	if !app.FindMounted("id:previews").Props.Checked {
		t.Fatal("Preview deployments not checked after cross-group Run command")
	}

	app.Press("id:catalog-tab-forms")
	app.Press("id:scenario-move")
	expectStatus("Move file: ok")
	if !app.Find("id:catalog-tab-collections").Props.Selected {
		t.Fatal("Move file should reveal Collections")
	}

	// Switch channel reveals Behaviors.
	app.Press("id:catalog-tab-forms")
	app.Press("id:scenario-channel")
	expectStatus("Switch channel: ok")
	if !app.Find("id:catalog-tab-behaviors").Props.Selected {
		t.Fatal("Switch channel should reveal Behaviors")
	}

	// Confirmed Delete project from Forms reveals Overlays after approval.
	app.Press("id:catalog-tab-forms")
	app.Press("id:scenario-delete")
	settleUntil(t, app, "open approval banner", func() bool {
		return app.Exists("id:confirm-message") && strings.Contains(app.Find("id:confirm-message").Text, `open "Delete project"`)
	})
	app.Press("id:confirm-approve")
	settleUntil(t, app, "confirm approval banner", func() bool {
		return app.Exists("id:confirm-message") && strings.Contains(app.Find("id:confirm-message").Text, `confirm "Delete project"`)
	})
	app.Press("id:confirm-approve")
	settleUntil(t, app, "approved delete", func() bool {
		return strings.Contains(status(), "Delete project: ok")
	})
	if !app.Find("id:catalog-tab-overlays").Props.Selected {
		t.Fatal("Delete project should reveal Overlays")
	}
	if got := app.Find("id:delete-state").Text; got != "Project deleted" {
		t.Fatalf("delete state = %q, want Project deleted", got)
	}
}

func TestPlaygroundWorkspaceScrollResetsOnGroupSwitch(t *testing.T) {
	app := nsgotest.Start(t, Root, contract.Desktop, nsgotest.Size(1180, 800))

	// Scroll down inside Forms.
	app.ScrollTo("id:catalog-workspace", core.Point{Y: 600})
	if got := app.Find("id:catalog-workspace").Offset.Y; got <= 0 {
		t.Fatalf("expected Forms workspace to scroll down, got offset Y=%.1f", got)
	}

	// Switching groups via tab press resets the workspace scroll offset to 0.
	app.Press("id:catalog-tab-dates")
	if got := app.Find("id:catalog-workspace").Offset; got != (core.Point{}) {
		t.Fatalf("workspace offset after switching to Dates = %+v, want {0 0}", got)
	}

	// Scroll down inside Behaviors and switch via keyboard (Home -> Forms).
	app.Press("id:catalog-tab-behaviors")
	app.ScrollTo("id:catalog-workspace", core.Point{Y: 400})
	if got := app.Find("id:catalog-workspace").Offset.Y; got <= 0 {
		t.Fatalf("expected Behaviors workspace to scroll down, got offset Y=%.1f", got)
	}
	app.Focus("id:catalog-tab-behaviors")
	app.Key("home")
	if got := app.Find("id:catalog-workspace").Offset; got != (core.Point{}) {
		t.Fatalf("workspace offset after Home to Forms = %+v, want {0 0}", got)
	}
}

func TestPlaygroundNoDuplicateTestIDs(t *testing.T) {
	app := nsgotest.Start(t, Root, contract.Desktop, nsgotest.Size(1180, 800))
	ownerByPanel := map[string]string{}
	for _, group := range catalogGroupIDs {
		app.Press("id:catalog-tab-" + group)
		seen := map[string]int{}
		var walk func(*nsgotest.View)
		walk = func(v *nsgotest.View) {
			if v.Style.Hidden {
				return
			}
			if id := v.Props.TestID; id != "" {
				seen[id]++
			}
			for _, c := range v.Children {
				walk(c)
			}
		}
		walk(app.Find("id:window"))
		var dups []string
		for id, n := range seen {
			if n > 1 {
				dups = append(dups, id)
			}
		}
		if len(dups) > 0 {
			t.Fatalf("group %q has duplicate visible TestIDs: %v", group, dups)
		}

		// Also verify no two catalog panels share a TestID.
		panelSeen := map[string]bool{}
		var walkPanel func(*nsgotest.View)
		walkPanel = func(v *nsgotest.View) {
			if v.Style.Hidden {
				return
			}
			if id := v.Props.TestID; id != "" && !panelSeen[id] {
				panelSeen[id] = true
				if prev, ok := ownerByPanel[id]; ok {
					t.Fatalf("TestID %q collides across groups %q and %q", id, prev, group)
				}
				ownerByPanel[id] = group
			}
			for _, c := range v.Children {
				walkPanel(c)
			}
		}
		walkPanel(app.Find("id:catalog-panel-" + group))
	}
}
