package fileinput_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/fileinput"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFileInputSlotsAndStates(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return fileinput.Root{Multiple: true, View: probe.Bind(core.View{TestID: "root", Label: "Attachments", Children: []core.Node{
			fileinput.Trigger{View: probe.Bind(core.View{TestID: "trigger", Children: text("Choose")})},
			fileinput.Dropzone{Paste: true, View: probe.Bind(core.View{TestID: "zone", Label: "Drop files", Style: core.Style{Height: core.Pt(20)}})},
			fileinput.List{Horizontal: true, View: probe.Bind(core.View{TestID: "list"}), Row: func(cx *core.Scope, file func() fileinput.File) core.Node {
				name := fileinput.RelativePath(file())
				return fileinput.Item{View: probe.Bind(core.View{TestID: "item-" + name, Style: core.Style{Height: core.Pt(20)}, Children: []core.Node{
					fileinput.ItemRemove{View: probe.Bind(core.View{TestID: "rm-" + name, Label: "Remove " + name})},
				}})}
			}},
		}}), DefaultValue: many(t)}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=file-input"}, "empty", "dragging")
	probe.CheckData(t, app, "id:trigger", []string{"slot=file-input-trigger"})
	probe.CheckData(t, app, "id:zone", []string{"slot=file-input-dropzone"}, "focused", "dragging")
	probe.CheckData(t, app, "id:list", []string{"slot=file-input-list", "orientation=horizontal"})
	probe.CheckData(t, app, "id:item-a.txt", []string{"slot=file-input-item"}, "disabled")
	probe.CheckData(t, app, "id:rm-a.txt", []string{"slot=file-input-item-remove"})
	for _, id := range []string{"id:trigger", "id:rm-a.txt"} {
		if v := app.FindMounted(id); v.Props.Role != core.RoleButton {
			t.Fatalf("%s role = %v, want a button", id, v.Props.Role)
		}
	}

	app.Focus("id:item-a.txt")
	app.Settle()
	probe.CheckData(t, app, "id:item-a.txt", []string{"selected"})
	app.Focus("id:zone")
	app.Settle()
	probe.CheckData(t, app, "id:zone", []string{"focused"})
}
