package menu_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// startSheet renders a menu presented as a sheet, with a Shortcut on its
// trigger.
func startSheet(t *testing.T) (*harness, *primitive.PopupState) {
	h := &harness{}
	var st primitive.PopupState
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			menu.Root{
				Label: "Share",
				OnOpenChange: func(open bool, d *primitive.Details) {
					state := "closed"
					if open {
						state = "open"
					}
					h.changes = append(h.changes, state+":"+d.Reason.String())
				},
				OnSelect: func(v string, d *primitive.Details) { h.selected = append(h.selected, v+":"+d.Reason.String()) },
				Children: []core.Node{
					menu.Trigger{Shortcut: "mod+shift+s", View: core.View{TestID: "trigger", Children: text("Share")}},
					menu.Content{Presentation: behavior.PresentSheet, View: core.View{TestID: "menu", Children: []core.Node{
						core.Dynamic(func(cx *core.Scope) core.Node { st = menu.StateOf(cx); return nil }),
						item(h, "copy", "Copy link", false),
						item(h, "mail", "Mail", false),
						item(h, "print", "Print", false),
					}}},
				},
			},
			core.View{TestID: "page", Style: core.Style{Margin: core.Edges{Top: 250}}, Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Page")},
		}}
	}, contract.Desktop)
	return h, &st
}

func TestSheetMenu(t *testing.T) {
	h, st := startSheet(t)
	app := h.app
	opts := contract.PatternOptions{Trigger: "id:trigger", Content: "id:menu", Items: []string{"id:copy", "id:mail", "id:print"}}
	contract.CheckPattern(t, app, contract.PatternSheetMenu, opts)
	app.Press("id:trigger")
	contract.CheckRTL(t, app, contract.PatternOptions{Trigger: "id:trigger", Content: "id:menu"})
	app.Key("escape")

	app.Focus("id:page")
	app.Key("mod+shift+s")
	if !app.Exists("id:menu") || !(*st).Sheet() {
		t.Fatal("the shortcut did not open the sheet menu")
	}
	menuView := app.Find("id:menu")
	if f, host := menuView.Frame, menuView.Parent.Frame; f.Origin.Y+f.Size.Height != host.Size.Height || f.Size.Width != host.Size.Width {
		t.Fatalf("sheet frame %+v in %+v", f, host)
	}
	app.Key("down")
	if !app.Find("id:mail").Focused {
		t.Fatal("Down did not move through the sheet's items")
	}
	app.Key("enter")
	if app.Exists("id:menu") || !app.Find("id:page").Focused {
		t.Fatal("activating an item did not close the sheet and return focus")
	}
	app.Press("id:trigger")
	app.Drag("id:menu", core.Point{Y: 80})
	if app.Exists("id:menu") {
		t.Fatal("a swipe down did not close the sheet")
	}
	if got := h.changes[len(h.changes)-1]; got != "closed:swipe" {
		t.Fatalf("last change = %q", got)
	}
	if !slices.Contains(h.selected, "mail:itemPress") && !slices.Contains(h.selected, "mail:keyboard") {
		t.Fatalf("selected = %v", h.selected)
	}
}

func TestSheetMenuAgentReady(t *testing.T) {
	h, _ := startSheet(t)
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Share"},
		Components: []contract.ComponentCheck{{
			Ref: "Share", Kind: "menu", State: map[string]any{"open": false},
			Actions: []string{"activate", "close", "open", "setOpen", "toggle"},
			Items:   []string{"copy", "mail", "print"},
		}},
	})
	h.app.Post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Share", Action: "activate", Args: []any{"print"}}}); !res.OK {
			t.Errorf("activate: %+v", res)
		}
	})
	h.app.Settle()
	if !slices.Equal(h.selected, []string{"print:imperative"}) {
		t.Fatalf("selected = %v", h.selected)
	}
}
