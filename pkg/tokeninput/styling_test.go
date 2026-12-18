package tokeninput_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTokenInputSlotsAndStates(t *testing.T) {
	var (
		probe    *contract.DataProbe
		disabled *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		disabled = core.NewSignal(cx, false)
		return tokeninput.Root{DefaultValue: []string{"a", "b"}, View: probe.Bind(core.View{TestID: "root", Label: "Tags", Disabled: disabled.Get, Children: []core.Node{
			tokeninput.List{View: probe.Bind(core.View{TestID: "list"}), Row: func(cx *core.Scope, token func() string) core.Node {
				tok := token()
				return tokeninput.Token{View: probe.Bind(core.View{TestID: "tok-" + tok, Children: []core.Node{
					core.Text{ContentFunc: token},
					tokeninput.Remove{View: probe.Bind(core.View{TestID: "rm-" + tok, Label: "Remove " + tok})},
				}})}
			}},
			tokeninput.Input{View: core.Input{TestID: "input"}},
		}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=token-input"})
	probe.CheckData(t, app, "id:list", []string{"slot=token-input-list"})
	probe.CheckData(t, app, "id:tok-a", []string{"slot=token-input-token"}, "selected", "disabled", "pending", "invalid")
	probe.CheckData(t, app, "id:rm-a", []string{"slot=token-input-remove"})
	if v := app.FindMounted("id:rm-a"); v.Props.Role != core.RoleButton {
		t.Fatalf("Remove role = %v, want a button", v.Props.Role)
	}

	app.Press("id:tok-a")
	app.Settle()
	probe.CheckData(t, app, "id:tok-a", []string{"selected"})
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	probe.CheckData(t, app, "id:tok-b", []string{"disabled"})
}
