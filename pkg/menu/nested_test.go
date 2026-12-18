package menu_test

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A menu inside a popover inside a dialog closes strictly top-down.
func TestNestedOverlaysDismissTopDown(t *testing.T) {
	var (
		bridge    *agent.Bridge
		activated []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(600), Height: core.Pt(600)}, Children: []core.Node{
			dialog.Root{Label: "Settings", Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "dialog-trigger", Children: text("Settings")}},
				dialog.Backdrop{View: core.View{TestID: "backdrop"}},
				dialog.Content{View: core.View{TestID: "dialog", Style: core.Style{Width: core.Pt(300), Height: core.Pt(300)}, Children: []core.Node{
					popover.Root{Label: "Options", Children: []core.Node{
						popover.Trigger{View: core.View{TestID: "popover-trigger", Children: text("Options")}},
						popover.Content{View: core.View{TestID: "popover", Children: []core.Node{
							menu.Root{Label: "Actions", OnSelect: func(v string, _ *primitive.Details) { activated = append(activated, v) }, Children: []core.Node{
								menu.Trigger{View: core.View{TestID: "menu-trigger", Children: text("Actions")}},
								menu.Content{View: core.View{TestID: "menu", Children: []core.Node{
									menu.Item{Value: "copy", View: core.View{TestID: "copy", Label: "Copy", Children: text("Copy")}},
									menu.Item{Value: "paste", View: core.View{TestID: "paste", Label: "Paste", Children: text("Paste")}},
								}}},
							}},
						}}},
					}},
					core.View{TestID: "dialog-body", Style: core.Style{Height: core.Pt(100)}, Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Body")},
				}}},
			}},
		}}
	}, contract.Desktop)
	shown := func(id string) bool { return len(app.Query("id:"+id)) == 1 }
	open := func() {
		t.Helper()
		app.Press("id:dialog-trigger")
		app.Press("id:popover-trigger")
		app.Focus("id:menu-trigger")
		app.Key("enter")
		if !shown("dialog") || !shown("popover") || !shown("menu") {
			t.Fatalf("open: dialog=%v popover=%v menu=%v", shown("dialog"), shown("popover"), shown("menu"))
		}
	}

	open()
	app.Key("escape")
	if !shown("dialog") || !shown("popover") || shown("menu") {
		t.Fatalf("1st Escape: dialog=%v popover=%v menu=%v", shown("dialog"), shown("popover"), shown("menu"))
	}
	if !app.Find("id:menu-trigger").Focused {
		t.Fatal("focus did not return to the menu trigger")
	}
	app.Key("escape")
	if !shown("dialog") || shown("popover") {
		t.Fatalf("2nd Escape: dialog=%v popover=%v", shown("dialog"), shown("popover"))
	}
	app.Key("escape")
	if shown("dialog") {
		t.Fatal("3rd Escape did not close the dialog")
	}
	if !app.Find("id:dialog-trigger").Focused {
		t.Fatal("focus did not return to the dialog trigger")
	}

	// A press inside the dialog but outside the popover and its menu closes
	// both of them and leaves the dialog open.
	open()
	app.PressAt("id:dialog-body", core.Point{X: 5, Y: 50})
	if !shown("dialog") || shown("popover") || shown("menu") {
		t.Fatalf("press in dialog: dialog=%v popover=%v menu=%v", shown("dialog"), shown("popover"), shown("menu"))
	}
	app.Key("escape")
	if shown("dialog") {
		t.Fatal("Escape did not close the dialog")
	}

	// The menu passes its pattern inside the open popover: Escape closes
	// it alone.
	app.Press("id:dialog-trigger")
	app.Press("id:popover-trigger")
	contract.CheckPattern(t, app, contract.PatternNestedMenu, contract.PatternOptions{
		Trigger: "id:menu-trigger", Content: "id:menu", Parent: "id:popover",
		Items: []string{"id:copy", "id:paste"},
	})
	app.Key("escape")
	app.Key("escape")
	if shown("dialog") {
		t.Fatal("Escape did not close the popover and the dialog")
	}

	// Agents reach the menu inside the closed overlays: activating it
	// reveals the dialog and the popover.
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Actions", Action: "activate", Args: []any{"Copy"}}})
		if !res.OK {
			t.Fatalf("activate nested menu item: %+v", res)
		}
	})
	app.Settle()
	if len(activated) != 1 || !shown("dialog") || !shown("popover") || shown("menu") {
		t.Fatalf("agent activate: %v dialog=%v popover=%v menu=%v", activated, shown("dialog"), shown("popover"), shown("menu"))
	}
}
