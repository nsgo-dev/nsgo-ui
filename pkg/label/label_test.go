package label_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/button"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/input"
	"github.com/nsgo-dev/nsgo-ui/pkg/label"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/textarea"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

func TestPressDoesWhatTheControlDoes(t *testing.T) {
	var (
		bridge   *agent.Bridge
		probe    *contract.DataProbe
		checked  *core.Signal[bool]
		disabled *core.Signal[bool]
		presses  int
	)
	name, notes, terms, send, off := new(core.Ref), new(core.Ref), new(core.Ref), new(core.Ref), new(core.Ref)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		probe = contract.NewDataProbe(cx)
		checked = core.NewSignal(cx, false)
		disabled = core.NewSignal(cx, true)
		return core.View{Children: []core.Node{
			label.Root{For: name, Text: "Name", View: probe.Bind(core.View{TestID: "name-label"})},
			input.Root{View: core.Input{Ref: name, TestID: "name"}},
			label.Root{For: notes, Text: "Notes", View: core.View{TestID: "notes-label"}},
			textarea.Root{View: core.Input{Ref: notes, TestID: "notes"}},
			label.Root{For: terms, Text: "Accept the terms", View: core.View{TestID: "terms-label"}},
			nsgoui.Checkbox{Ref: terms, TestID: "terms", Label: "Terms", Checked: checked.Get, OnChange: checked.Set},
			label.Root{For: send, View: core.View{TestID: "send-label", Label: "Send it", Children: text("Send it")}},
			button.Root{View: core.View{Ref: send, TestID: "send", Children: text("→"),
				OnPress: func(core.PressEvent) { presses++ }}},
			label.Root{For: off, Text: "Archive", View: core.View{TestID: "off-label"}},
			button.Root{View: core.View{Ref: off, TestID: "off", Disabled: disabled.Get, Children: text("⌫"),
				OnPress: func(core.PressEvent) { presses += 100 }}},
		}}
	}, contract.Desktop)

	probe.CheckData(t, app, "id:name-label", []string{"slot=label"})
	app.Press("id:name-label")
	if !app.Find("id:name").Focused {
		t.Fatal("pressing an input's label did not focus it")
	}
	app.Press("id:notes-label")
	if !app.Find("id:notes").Focused {
		t.Fatal("pressing a textarea's label did not focus it")
	}
	app.Press("id:terms-label")
	if !checked.GetUntracked() {
		t.Fatal("pressing a checkbox's label did not check it")
	}
	app.Press("id:send-label")
	if presses != 1 {
		t.Fatalf("pressing a button's label pressed it %d times", presses)
	}
	if !app.FindMounted("id:off-label").Props.Disabled || app.Enabled("id:off-label") {
		t.Fatal("the label of a disabled button is enabled")
	}
	disabled.Set(false)
	app.Settle()
	app.Press("id:off-label")
	if presses != 101 {
		t.Fatalf("pressing the label of a button enabled again: presses = %d", presses)
	}

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Name", Kind: "input"},
			{Ref: "Notes", Kind: "textarea"},
			{Ref: "Send it", Kind: "button"},
		},
	})
}

func TestInField(t *testing.T) {
	var (
		probe    *contract.DataProbe
		disabled *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		disabled = core.NewSignal(cx, false)
		return field.Root{Label: "City", Required: func() bool { return true }, Disabled: disabled.Get, View: core.View{Children: []core.Node{
			label.Root{View: probe.Bind(core.View{TestID: "label", Children: text("City")})},
			input.Root{View: core.Input{TestID: "city"}, DefaultValue: "Oslo"},
		}}}
	}, contract.Desktop)

	app.Press("id:label")
	if !app.Find("id:city").Focused {
		t.Fatal("a label in a field did not focus its control")
	}
	if got := app.Find("id:city").Props.Label; got != "City" {
		t.Fatalf("the control is named %q", got)
	}
	probe.CheckData(t, app, "id:label", []string{"slot=label", primitive.DataRequired, primitive.DataFilled}, primitive.DataDisabled)
	disabled.Set(true)
	app.Settle()
	probe.CheckData(t, app, "id:label", []string{primitive.DataDisabled})
}
