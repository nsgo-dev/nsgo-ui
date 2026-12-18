package field_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFieldSlotsAndStates(t *testing.T) {
	var (
		probe    *contract.DataProbe
		invalid  *core.Signal[bool]
		disabled *core.Signal[bool]
	)
	yes := func() bool { return true }
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		invalid = core.NewSignal(cx, false)
		disabled = core.NewSignal(cx, false)
		return field.FieldSet{Label: "Account", Disabled: disabled.Get, View: probe.Bind(core.View{TestID: "set", Children: []core.Node{
			field.Legend{View: probe.Bind(core.View{TestID: "legend"})},
			field.Root{Label: "Email", Description: "Work address", Error: "Enter an address", Invalid: invalid.Get, Required: yes,
				View: probe.Bind(core.View{TestID: "field", Children: []core.Node{
					field.Label{View: probe.Bind(core.View{TestID: "label"})},
					nsgoui.Input{TestID: "input"},
					field.Description{View: probe.Bind(core.View{TestID: "description"})},
					field.Error{View: probe.Bind(core.View{TestID: "error"})},
				}})},
			field.Root{Label: "Seats", View: core.View{Children: []core.Node{
				field.Group{View: probe.Bind(core.View{TestID: "group"})},
				field.Control{Value: func() any { return 2 }, View: probe.Bind(core.View{TestID: "control", Focusable: yes})},
			}}},
		}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:set", []string{"slot=fieldset"}, "disabled")
	probe.CheckData(t, app, "id:legend", []string{"slot=fieldset-legend"}, "disabled")
	probe.CheckData(t, app, "id:field", []string{"slot=field", "required", "valid"}, "invalid", "disabled", "filled", "focused")
	probe.CheckData(t, app, "id:label", []string{"slot=field-label", "required"})
	probe.CheckData(t, app, "id:description", []string{"slot=field-description"})
	probe.CheckData(t, app, "id:group", []string{"slot=field-group"})
	probe.CheckData(t, app, "id:control", []string{"slot=field-control", "filled"})

	app.Focus("id:input")
	app.Settle()
	probe.CheckData(t, app, "id:field", []string{"focused"})

	app.Post(func() { invalid.Set(true); disabled.Set(true) })
	app.Settle()
	probe.CheckData(t, app, "id:set", []string{"disabled"})
	probe.CheckData(t, app, "id:legend", []string{"disabled"})
	probe.CheckData(t, app, "id:field", []string{"invalid", "disabled"}, "valid")
	probe.CheckData(t, app, "id:error", []string{"slot=field-error", "invalid"})
}
