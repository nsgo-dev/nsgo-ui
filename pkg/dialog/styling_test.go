package dialog_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDialogSlotsAndStates(t *testing.T) {
	var (
		probe  *contract.DataProbe
		nested func() float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			dialog.Root{Label: "Outer", Children: []core.Node{
				dialog.Trigger{View: probe.Bind(core.View{TestID: "trigger", Children: text("Open")})},
				dialog.Backdrop{View: probe.Bind(core.View{TestID: "backdrop"})},
				dialog.Content{View: probe.Bind(core.View{TestID: "panel", Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						nested = primitive.Var(cx, "nested-dialogs")
						return nil
					}),
					dialog.Title{View: probe.Bind(core.View{TestID: "title", Children: text("Outer")})},
					dialog.Description{View: probe.Bind(core.View{TestID: "desc", Children: text("Text")})},
					dialog.Close{View: probe.Bind(core.View{TestID: "close", Children: text("Done")})},
					dialog.Root{Label: "Inner", Children: []core.Node{
						dialog.Trigger{View: core.View{TestID: "inner-trigger", Children: text("More")}},
						dialog.Content{View: probe.Bind(core.View{TestID: "inner", Children: text("Inner")})},
					}},
				}})},
			}},
		}}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:trigger", []string{"slot=dialog-trigger"}, "popup-open")
	if v := app.Find("id:trigger"); v.Props.Role != core.RoleButton {
		t.Fatalf("the trigger, a pressable button, has role %v", v.Props.Role)
	}
	app.Press("id:trigger")
	probe.CheckData(t, app, "id:trigger", []string{"popup-open"})
	probe.CheckData(t, app, "id:backdrop", []string{"slot=dialog-backdrop", "open"}, "closed")
	probe.CheckData(t, app, "id:panel", []string{"slot=dialog-content", "open"}, "closed", "nested", "nested-open")
	probe.CheckData(t, app, "id:title", []string{"slot=dialog-title"})
	probe.CheckData(t, app, "id:desc", []string{"slot=dialog-description"})
	probe.CheckData(t, app, "id:close", []string{"slot=dialog-close"})
	if nested == nil || nested() != 0 {
		t.Fatal("nested-dialogs is 0 with no dialog open inside")
	}

	app.Press("id:inner-trigger")
	probe.CheckData(t, app, "id:panel", []string{"nested-open"})
	probe.CheckData(t, app, "id:inner", []string{"nested", "open"})
	if nested() != 1 {
		t.Fatalf("nested-dialogs = %v, want 1", nested())
	}
	app.Key("escape")
	app.Press("id:close")
	probe.CheckData(t, app, "id:panel", []string{"closed"}, "open")
	probe.CheckData(t, app, "id:trigger", nil, "popup-open")
}
