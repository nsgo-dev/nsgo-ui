package skilldocs

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/hovercard"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo-ui/pkg/tooltip"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Formatting is an icon button its tooltip names, with its shortcut, a
// row of alignment buttons sharing one tooltip, a popover the pointer
// opens, and one hover card for a list of people.
func Formatting(cx *core.Scope, people []string) core.Node {
	align := tooltip.NewController()
	icon := func(id, glyph string) core.View {
		return core.View{TestID: id, Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text(glyph)}
	}
	card := hovercard.NewController()
	var handles []core.Node
	for _, p := range people {
		handles = append(handles, hovercard.Trigger{Payload: p, View: core.View{TestID: p, Role: core.RoleLink, Label: "@" + p, OnPress: func(core.PressEvent) {}, Children: text("@" + p)}})
	}
	return core.View{Style: core.Style{Gap: 8, Padding: core.All(40)}, Children: []core.Node{
		tooltip.Group{Children: []core.Node{
			core.View{Class: "flex-row gap-1", Children: []core.Node{
				// The text names the icon button; Shortcut shows ⌘B or Ctrl+B.
				tooltip.Root{Label: "Bold", Type: tooltip.TypeLabel, Shortcut: "mod+b", Children: []core.Node{
					tooltip.Trigger{View: icon("bold", "B")},
					tooltip.Content{View: core.View{TestID: "bold-tip", Children: []core.Node{
						tooltip.Arrow{View: core.View{Class: "size-2 bg-black"}},
						core.Text{Content: "Bold "},
						tooltip.Shortcut{},
					}}},
				}},
				// One tooltip moves along the buttons, reading their payload.
				tooltip.Root{Label: "Alignment", Type: tooltip.TypeLabel, Controller: align, Children: []core.Node{
					tooltip.Trigger{Payload: "Align left", View: icon("left", "⇤")},
					tooltip.Trigger{Payload: "Align right", View: icon("right", "⇥")},
					tooltip.Content{View: core.View{TestID: "align-tip", Children: []core.Node{
						core.Text{ContentFunc: func() string { s, _ := align.Payload().(string); return s }},
					}}},
				}},
			}},
		}},
		// A tap opens it on touch screens, where nothing hovers.
		tooltip.Root{Label: "Synced a minute ago", Toggleable: true, Children: []core.Node{
			tooltip.Trigger{View: icon("sync", "ⓘ")},
			tooltip.Content{View: core.View{TestID: "sync-tip", Children: text("Synced a minute ago")}},
		}},
		popover.Root{Label: "Release notes", Children: []core.Node{
			popover.Trigger{OpenOnHover: true, Delay: 300 * time.Millisecond, View: core.View{TestID: "notes", Children: text("Notes")}},
			popover.Content{View: core.View{TestID: "notes-panel", Children: []core.Node{
				popover.Title{View: core.View{Children: text("v0.5")}},
				popover.Description{View: core.View{Children: text("What changed")}},
				popover.Close{ReturnValue: "read", View: core.View{Children: text("Got it")}},
				popover.Close{View: core.View{Children: text("Later")}},
			}}},
		}},
		hovercard.Root{Label: "Profile", Controller: card, Children: []core.Node{
			core.View{Class: "flex-row gap-2", Children: handles},
			// Tab from the last person moves into the card.
			hovercard.Content{View: core.View{TestID: "card", Children: []core.Node{
				core.Text{ContentFunc: func() string { s, _ := card.Payload().(string); return "Profile of " + s }},
				core.View{TestID: "follow", Role: core.RoleButton, Label: "Follow", OnPress: func(core.PressEvent) {}, Children: text("Follow")},
			}}},
		}},
	}}
}

func TestFormattingTooltipsAndCards(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Formatting(cx, []string{"ada", "alan"})
	}, contract.Desktop)
	if b := app.Find("id:bold"); b.Props.Label != "Bold" || b.Props.Description != "⌘B" {
		t.Fatalf("bold label=%q description=%q", b.Props.Label, b.Props.Description)
	}
	app.Focus("id:bold")
	if !slices.Contains(app.Texts(), "⌘B") {
		t.Fatalf("texts %q", app.Texts())
	}
	app.Key("escape")
	app.HoverAt("id:left", core.Point{X: 2, Y: 2})
	app.Advance(600 * time.Millisecond)
	app.HoverAt("id:right", core.Point{X: 2, Y: 2})
	if !slices.Contains(app.Texts(), "Align right") {
		t.Fatalf("texts %q", app.Texts())
	}
	app.HoverAt("id:notes", core.Point{X: 2, Y: 2})
	app.Advance(300 * time.Millisecond)
	if !app.Exists("id:notes-panel") || app.Find("id:notes-panel").Props.Label != "v0.5" {
		t.Fatal("the notes did not open on hover")
	}
	app.HoverOut()
	app.Advance(time.Second)
	app.Focus("id:alan")
	app.Key("tab")
	if !app.Find("id:follow").Focused || !slices.Contains(app.Texts(), "Profile of alan") {
		t.Fatal("Tab did not move into the card")
	}
	app.Key("escape")
	app.SetEnvironment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone})
	app.Press("id:sync")
	if !app.Exists("id:sync-tip") {
		t.Fatal("a tap did not open the sync tooltip")
	}
}
