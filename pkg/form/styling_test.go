package form_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFormSlots(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return form.Root{View: probe.Bind(core.View{TestID: "form", Label: "Account", Children: []core.Node{
			form.Submit{View: probe.Bind(core.View{TestID: "submit", Label: "Create"})},
			form.ResetButton{View: probe.Bind(core.View{TestID: "reset", Label: "Reset"})},
		}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:form", []string{"slot=form"})
	probe.CheckData(t, app, "id:submit", []string{"slot=form-submit"})
	probe.CheckData(t, app, "id:reset", []string{"slot=form-reset"})
	for _, id := range []string{"id:submit", "id:reset"} {
		if v := app.FindMounted(id); v.Props.Role != core.RoleButton {
			t.Fatalf("%s role = %v, want a button", id, v.Props.Role)
		}
	}
}
