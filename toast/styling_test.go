package toast_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/toast"
)

func TestToastSlotsAndStates(t *testing.T) {
	var (
		probe *contract.DataProbe
		m     *toast.Manager
		vars  = map[string]primitive.Vars{}
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		m = toast.NewManager(cx)
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			toast.Toaster{Manager: m, Gap: 10, View: probe.Bind(core.View{TestID: "region"}), Toast: func(cx *core.Scope, msg func() toast.Message) core.Node {
				id := msg().ID
				return toast.Toast{View: probe.Bind(core.View{TestID: id, Style: core.Style{Width: core.Pt(200), Height: core.Pt(40)}, Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						vars[id] = primitive.Vars{}
						for _, name := range []string{"toast-index", "toast-offset-y", "toast-height", "toast-swipe-movement-x", "toast-swipe-movement-y"} {
							vars[id][name] = primitive.Var(cx, name)
						}
						return nil
					}),
					toast.Title{View: probe.Bind(core.View{TestID: id + "-title"})},
					toast.Description{View: probe.Bind(core.View{TestID: id + "-desc"})},
					toast.Action{View: probe.Bind(core.View{TestID: id + "-action"})},
					toast.Cancel{View: probe.Bind(core.View{TestID: id + "-cancel"})},
					toast.Close{View: probe.Bind(core.View{TestID: id + "-close", Children: []core.Node{core.Text{Content: "×"}}})},
				}})}
			}},
		}}
	}, contract.Desktop)
	var older, newer string
	app.Post(func() {
		older = m.Add(toast.Message{Title: "Saved", Description: "All changes saved.", Type: toast.TypeSuccess,
			Action: &toast.MessageAction{Label: "Undo", OnPress: func() {}}, Cancel: &toast.MessageCancel{Label: "Keep"}})
		newer = m.Add(toast.Message{Title: "Copied"})
	})
	app.Settle()

	probe.CheckData(t, app, "id:region", []string{"slot=toaster"})
	probe.CheckData(t, app, "id:"+older, []string{"slot=toast", "type-success"}, "front", "swiping")
	probe.CheckData(t, app, "id:"+newer, []string{"slot=toast", "front"})
	probe.CheckData(t, app, "id:"+older+"-title", []string{"slot=toast-title"})
	probe.CheckData(t, app, "id:"+older+"-desc", []string{"slot=toast-description"})
	probe.CheckData(t, app, "id:"+older+"-action", []string{"slot=toast-action"})
	probe.CheckData(t, app, "id:"+older+"-cancel", []string{"slot=toast-cancel"})
	probe.CheckData(t, app, "id:"+older+"-close", []string{"slot=toast-close"})
	for _, part := range []string{"-action", "-cancel", "-close"} {
		if v := app.Find("id:" + older + part); v.Props.Role != core.RoleButton {
			t.Fatalf("%s, a base.Button, has role %v", part, v.Props.Role)
		}
	}
	read := func(id, name string) (v float64) {
		app.Post(func() { v = vars[id][name]() })
		app.Settle()
		return v
	}
	if got := []float64{read(older, "toast-index"), read(older, "toast-offset-y"), read(older, "toast-height")}; got[0] != 1 || got[1] != 50 || got[2] != 40 {
		t.Fatalf("toast-index, -offset-y and -height = %v, want [1 50 40]", got)
	}
	if read(newer, "toast-index") != 0 || read(newer, "toast-offset-y") != 0 {
		t.Fatal("the newest toast is not first in the stack")
	}

	f := app.Touch("id:"+newer, core.Point{X: 20, Y: 10})
	f.Move(core.Point{X: 40, Y: 10})
	f.Move(core.Point{X: 60, Y: 10})
	probe.CheckData(t, app, "id:"+newer, []string{"swiping"})
	if x, y := read(newer, "toast-swipe-movement-x"), read(newer, "toast-swipe-movement-y"); x != 40 || y != 0 {
		t.Fatalf("toast-swipe-movement = %v, %v; want 40, 0", x, y)
	}
	f.Move(core.Point{X: 20, Y: 10})
	f.Lift()
	app.Settle()
	probe.CheckData(t, app, "id:"+newer, nil, "swiping")
	if read(newer, "toast-swipe-movement-x") != 0 {
		t.Fatal("toast-swipe-movement-x stays after the swipe")
	}
}
