package main

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPlaygroundFloating(t *testing.T) {
	app, _ := mount(t, alone(floatingSection))
	state := func() string { return app.Find("id:floating-state").Text }
	// The pointer rests near the top of a view: Sheets' edge to pull a
	// sheet in from lies along the window's bottom, where views come into
	// view.
	hover := func(id string) { app.HoverAt("id:"+id, core.Point{X: 4, Y: 4}) }

	contract.CheckPattern(t, app, contract.PatternTooltip, contract.PatternOptions{Trigger: "id:copy-release", Content: "id:copy-release-tip"})
	contract.CheckPattern(t, app, contract.PatternHoverCard, contract.PatternOptions{Trigger: "id:person-grace", Content: "id:person-card"})
	contract.CheckPattern(t, app, contract.PatternPopover, contract.PatternOptions{Trigger: "id:notes-trigger", Content: "id:notes-panel"})

	// One tooltip moves along the alignment buttons, and the group opens
	// the next tooltip at once.
	hover("text-align-left")
	app.Advance(600 * time.Millisecond)
	if !slices.Contains(app.Texts(), "Align left") {
		t.Fatal("the alignment tooltip did not open")
	}
	hover("text-align-right")
	if !slices.Contains(app.Texts(), "Align right") {
		t.Fatal("the alignment tooltip did not move to the next button")
	}
	hover("format-italic")
	if !app.Exists("id:format-italic-tip") || app.Exists("id:text-align-tip") {
		t.Fatal("the warm group did not show the next tooltip alone at once")
	}

	// The release notes open on hover; Publish fails once, then closes.
	app.HoverOut()
	app.Advance(time.Second)
	hover("notes-trigger")
	app.Advance(299 * time.Millisecond)
	if app.Exists("id:notes-panel") {
		t.Fatal("the release notes opened before their delay")
	}
	app.Advance(time.Millisecond)
	if !app.Exists("id:notes-panel") {
		t.Fatal("the release notes did not open on hover")
	}
	hover("notes-panel")
	app.Press("id:notes-publish")
	app.Advance(time.Second)
	if !app.Exists("id:notes-panel") || state() != "publish failed" {
		t.Fatalf("after a failed publish: shown=%v state=%q", app.Exists("id:notes-panel"), state())
	}
	app.Press("id:notes-publish")
	app.Advance(time.Second)
	if app.Exists("id:notes-panel") || state() != "publish failed · published" {
		t.Fatalf("after publishing: shown=%v state=%q", app.Exists("id:notes-panel"), state())
	}

	// One card for every contributor, and Tab moves into it.
	hover("person-alan")
	app.Advance(time.Second)
	if !app.Exists("id:person-card") || !slices.Contains(app.Texts(), "Alan Turing") {
		t.Fatal("the card did not show Alan")
	}
	app.HoverOut()
	app.Advance(time.Second)
	// Tab moves the card along the people, then into it after the last.
	app.Focus("id:person-ada")
	if !slices.Contains(app.Texts(), "Ada Lovelace") {
		t.Fatal("focus did not show Ada's card")
	}
	app.Key("tab")
	app.Key("tab")
	if !slices.Contains(app.Texts(), "Grace Hopper") {
		t.Fatal("Tab did not move the card to Grace")
	}
	app.Key("tab")
	if !app.Find("id:person-follow").Focused {
		t.Fatal("Tab did not move into the card")
	}
	app.Key("enter")
	if state() != "publish failed · published · followed @grace" {
		t.Fatalf("state = %q", state())
	}
	app.Key("escape")

	// The tooltip names its icon button and shows its shortcut as the
	// platform writes it.
	bold := app.Find("id:format-bold")
	if bold.Props.Label != "Bold" || bold.Props.Description != "⌘B" {
		t.Fatalf("bold label=%q description=%q", bold.Props.Label, bold.Props.Description)
	}
	app.Focus("id:format-bold")
	if !app.Exists("id:format-bold-tip") || !slices.Contains(app.Texts(), "⌘B") {
		t.Fatalf("bold tip: shown=%v", app.Exists("id:format-bold-tip"))
	}
	contract.SetPlatform(app, contract.PlatformOther)
	if !slices.Contains(app.Texts(), "Ctrl+B") {
		t.Fatalf("other platforms: texts %q", app.Texts())
	}
	contract.SetPlatform(app, contract.PlatformApple)
	app.Key("escape")

	// On a phone a tap opens the toggleable tooltip.
	app.SetEnvironment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone})
	app.Press("id:sync-info")
	if !app.Exists("id:sync-tip") {
		t.Fatal("a tap did not open the sync tooltip")
	}
	app.Press("id:sync-info")
	if app.Exists("id:sync-tip") {
		t.Fatal("a second tap did not close the sync tooltip")
	}
}
