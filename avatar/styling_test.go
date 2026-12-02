package avatar_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/avatar"
	"github.com/oneo-me/nsgo-ui/contract"
)

func TestAvatarSlotsAndStates(t *testing.T) {
	var (
		probe *contract.DataProbe
		name  *core.Signal[string]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		name = core.NewSignal(cx, "Ada Lovelace")
		size := core.Style{Width: core.Pt(40), Height: core.Pt(40)}
		return core.View{Children: []core.Node{
			avatar.Root{View: probe.Bind(core.View{TestID: "root", Label: "Ada Lovelace", Style: size, Children: []core.Node{
				avatar.Image{View: core.Image{TestID: "photo", Style: size}},
				avatar.Fallback{View: probe.Bind(core.View{TestID: "fallback", Children: []core.Node{core.Text{Content: "AL"}}})},
			}})},
			avatar.Root{View: core.View{TestID: "named", LabelFunc: name.Get, Style: size}},
		}}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=avatar", "idle"}, "loaded")
	probe.CheckData(t, app, "id:fallback", []string{"slot=avatar-fallback", "idle"})
	if v := app.Find("id:root"); v.Props.Role != core.RoleImage || v.Props.Label != "Ada Lovelace" {
		t.Fatalf("the root, a base.Avatar, has role %v and label %q", v.Props.Role, v.Props.Label)
	}
	if got := len(app.Find("id:root").Children); got != 1 {
		t.Fatalf("the root has %d children; base.Avatar's own picture and fallback are not dropped", got)
	}
	name.Set("Grace Hopper")
	app.Settle()
	if v := app.Find("id:named"); v.Props.Label != "Grace Hopper" || v.Props.Role != core.RoleImage {
		t.Fatalf("an avatar labelled by LabelFunc has role %v and label %q", v.Props.Role, v.Props.Label)
	}
}
