package skilldocs

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// QuickNote opens a note under its trigger: Escape or a press outside
// closes it and gives the focus back to the trigger.
func QuickNote(cx *core.Scope) core.Node {
	trigger, panel, done := new(core.Ref), new(core.Ref), new(core.Ref)
	pop := behavior.NewPopup(cx, behavior.PopupOptions{})
	dismiss := behavior.NewDismiss(cx, behavior.DismissOptions{
		Popup: pop, Trigger: trigger, Panel: panel,
		InitialFocus: func() *core.Ref { return done },
	})
	return core.View{Children: []core.Node{
		dismiss.BindTrigger(core.View{Ref: trigger, Role: core.RoleButton, Label: "Quick note",
			Expanded: pop.Open, ShowsExpanded: true, Children: text("Note"),
			OnPress: func(core.PressEvent) { pop.Toggle(behavior.ReasonTriggerPress) }}),
		core.Show{When: pop.Open, Then: func(cx *core.Scope) core.Node {
			return dismiss.BindOverlay(core.Overlay{Ref: new(core.Ref), Placement: core.PlaceBottom, Children: []core.Node{
				dismiss.BindPanel(cx, core.View{Ref: panel, Role: core.RoleDialog, Label: "Quick note", Children: []core.Node{
					core.View{Ref: done, Role: core.RoleButton, Label: "Done", Children: text("Done"),
						OnPress: func(core.PressEvent) { pop.Set(false, behavior.ReasonClosePress) }},
				}}),
			}})
		}},
	}}
}

func TestQuickNoteDismisses(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 8, Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			core.Func(QuickNote),
			core.View{TestID: "outside", Role: core.RoleButton, Label: "Outside", OnPress: func(core.PressEvent) {}, Children: text("Outside")},
		}}
	}, contract.Desktop)
	open := func() bool { return app.Exists("role:dialog") }

	app.Focus("label:Quick note")
	app.Press("label:Quick note")
	if !open() {
		t.Fatal("the trigger opens the note")
	}
	contract.CheckFocus(t, app, "label:Done")
	app.Key("escape")
	if open() {
		t.Fatal("Escape closes the note")
	}
	contract.CheckFocus(t, app, "label:Quick note")

	app.Press("label:Quick note")
	app.Press("id:outside")
	if open() {
		t.Fatal("a press outside closes the note")
	}
	app.Press("label:Quick note")
	app.Press("label:Done")
	if open() {
		t.Fatal("Done closes the note")
	}
}
