package input_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/dialog"
	"github.com/oneo-me/nsgo-ui/field"
	"github.com/oneo-me/nsgo-ui/form"
	"github.com/oneo-me/nsgo-ui/input"
	"github.com/oneo-me/nsgo-ui/primitive"
)

func yes() bool { return true }

func TestReasonsAndSources(t *testing.T) {
	var (
		bridge  *agent.Bridge
		commits []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return input.Group{View: core.View{Children: []core.Node{
			input.Root{View: core.Input{TestID: "name", Label: "Name"},
				OnValueCommit: func(v string, d *primitive.Details) {
					commits = append(commits, v+":"+d.Reason.String()+":"+d.Source.String())
				}},
			input.Clear{View: core.View{TestID: "clear", Children: []core.Node{core.Text{Content: "×"}}}},
		}}}
	}, contract.Desktop)
	changes := contract.Changes(app, bridge)

	app.Type("id:name", "Ad")
	app.Paste("id:name", core.PasteEvent{Text: "a"})
	app.Type("id:name", "a")
	app.Press("id:clear")
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Name", Action: "setValue", Args: []any{"Grace"}}}); !res.OK {
			t.Errorf("setValue: %+v", res.Error)
		}
	})
	app.Settle()
	changes.Expect(t,
		contract.ChangeCheck{Label: "Name", Key: "value", After: "A", Reason: "inputChange", Source: "keyboard"},
		contract.ChangeCheck{Label: "Name", Key: "value", After: "Ad", Reason: "inputChange", Source: "keyboard"},
		contract.ChangeCheck{Label: "Name", Key: "value", After: "Ada", Reason: "paste"},
		contract.ChangeCheck{Label: "Name", Key: "value", After: "Adaa", Reason: "inputChange", Source: "keyboard"},
		contract.ChangeCheck{Label: "Name", Key: "value", After: "", Reason: "clearPress", Source: "touch"},
		contract.ChangeCheck{Label: "Name", Key: "value", After: "Grace", Reason: "imperative", Source: "agent"},
	)
	if got := commits[len(commits)-1]; got != "Grace:imperative:agent" {
		t.Fatalf("last commit = %q", got)
	}
}

func TestCancelRestoresTextAndCaret(t *testing.T) {
	var value *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignal(cx, "")
		return core.View{Children: []core.Node{
			// Uncontrolled: digits are refused.
			input.Root{View: core.Input{TestID: "word", Label: "Word"}, DefaultValue: "hello",
				OnValueChange: func(v string, d *primitive.Details) {
					if strings.ContainsAny(v, "0123456789") {
						d.Cancel()
					}
				}},
			// Controlled: the app keeps the text upper case.
			input.Root{View: core.Input{TestID: "code", Label: "Code"}, Value: value.Get,
				OnValueChange: func(v string, _ *primitive.Details) { value.Set(strings.ToUpper(v)) }},
			// Controlled, not following: the text stays.
			input.Root{View: core.Input{TestID: "fixed", Label: "Fixed"}, Value: func() string { return "fixed" }},
		}}
	}, contract.Desktop)

	app.Select("id:word", 2, 2)
	app.Type("id:word", "1")
	app.Settle()
	if v := app.Find("id:word"); v.Text != "hello" || v.Selection != (core.TextRange{Start: 2, End: 2}) {
		t.Fatalf("a canceled edit left %q with the selection %v, want hello at 2", v.Text, v.Selection)
	}
	app.Type("id:word", "x")
	if v := app.Find("id:word"); v.Text != "hellox" {
		t.Fatalf("an accepted edit left %q", v.Text)
	}

	app.Type("id:code", "ab")
	if v := app.Find("id:code"); v.Text != "AB" || value.GetUntracked() != "AB" {
		t.Fatalf("a controlled input shows %q, value %q", v.Text, value.GetUntracked())
	}

	app.Select("id:fixed", 1, 3)
	app.Type("id:fixed", "z")
	app.Settle()
	if v := app.Find("id:fixed"); v.Text != "fixed" || v.Selection != (core.TextRange{Start: 1, End: 3}) {
		t.Fatalf("a controlled input that did not follow shows %q with %v", v.Text, v.Selection)
	}
}

func TestClear(t *testing.T) {
	var (
		probe    *contract.DataProbe
		readOnly *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		readOnly = core.NewSignal(cx, false)
		return input.Group{View: core.View{TestID: "group", Children: []core.Node{
			input.Root{View: core.Input{TestID: "q", Label: "Search"}, ReadOnly: readOnly.Get},
			input.Clear{View: probe.Bind(core.View{TestID: "clear", Children: []core.Node{core.Text{Content: "×"}}})},
		}}}
	}, contract.Desktop)

	if app.Exists("id:clear") {
		t.Fatal("Clear is shown while the input is empty")
	}
	app.Type("id:q", "nsgo")
	clear := app.Find("id:clear")
	if clear.Props.Role != core.RoleButton || clear.Props.Label != "Clear" {
		t.Fatalf("Clear has role %v and label %q", clear.Props.Role, clear.Props.Label)
	}
	probe.CheckData(t, app, "id:clear", []string{"slot=input-clear"})
	readOnly.Set(true)
	app.Settle()
	if app.Exists("id:clear") {
		t.Fatal("Clear is shown while the input is read-only")
	}
	readOnly.Set(false)
	app.Settle()
	app.Focus("id:clear")
	app.Key("enter")
	if v := app.Find("id:q"); v.Text != "" || !v.Focused {
		t.Fatalf("Clear left %q, focused=%v", v.Text, v.Focused)
	}
	if app.Exists("id:clear") {
		t.Fatal("Clear stayed after emptying the input")
	}
}

func TestEscapeBeforeDialog(t *testing.T) {
	var (
		open    *core.Signal[bool]
		reasons []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, true)
		return dialog.Root{Label: "Find", Open: open.Get,
			OnOpenChange: func(o bool, _ *primitive.Details) { open.Set(o) },
			Children: []core.Node{dialog.Content{View: core.View{Style: core.Style{Width: core.Pt(200), Height: core.Pt(100)}, Children: []core.Node{
				input.Root{View: core.Input{TestID: "q", Label: "Query"}, ClearOnEscape: true,
					OnValueChange: func(_ string, d *primitive.Details) {
						reasons = append(reasons, d.Reason.String()+":"+d.Source.String())
					}},
				input.Root{View: core.Input{TestID: "plain", Label: "Plain"}},
			}}}},
		}
	}, contract.Desktop)

	app.Type("id:q", "abc")
	app.Key("escape")
	if v := app.Find("id:q"); v.Text != "" || !open.GetUntracked() || !v.Focused {
		t.Fatalf("the first Escape left %q, open=%v focused=%v", v.Text, open.GetUntracked(), v.Focused)
	}
	if got := reasons[len(reasons)-1]; got != "escapeKey:keyboard" {
		t.Fatalf("Escape's change = %s", got)
	}
	app.Key("escape")
	if open.GetUntracked() {
		t.Fatal("Escape in an empty input did not close the dialog")
	}

	open.Set(true)
	app.Settle()
	app.Type("id:plain", "x")
	app.Key("escape")
	if open.GetUntracked() || app.FindMounted("id:plain").Text != "x" {
		t.Fatal("Escape cleared an input without ClearOnEscape")
	}
}

func TestGroupStates(t *testing.T) {
	var (
		probe    *contract.DataProbe
		disabled *core.Signal[bool]
		readOnly *core.Signal[bool]
		ctl      *form.Controller
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		disabled = core.NewSignal(cx, false)
		readOnly = core.NewSignal(cx, false)
		ctl = form.NewController()
		return form.Root{Controller: ctl, View: core.View{Label: "Signup", Children: []core.Node{
			field.Root{Label: "Email", Name: "email", Required: yes, Type: "email", Disabled: disabled.Get, View: core.View{Children: []core.Node{
				field.Label{},
				input.Group{View: probe.Bind(core.View{TestID: "group", Children: []core.Node{
					input.Root{View: core.Input{TestID: "email"}, ReadOnly: readOnly.Get},
				}})},
			}}},
		}}}
	}, contract.Desktop)

	probe.CheckData(t, app, "id:group", []string{"slot=input-group", primitive.DataRequired},
		primitive.DataFilled, primitive.DataFocused, primitive.DataInvalid, primitive.DataValid, primitive.DataDisabled, primitive.DataReadOnly)
	app.Post(func() { ctl.Submit() })
	app.Settle()
	probe.CheckData(t, app, "id:group", []string{primitive.DataInvalid, primitive.DataFocused}, primitive.DataValid)
	app.Type("id:email", "ada@example.com")
	probe.CheckData(t, app, "id:group", []string{primitive.DataFilled, primitive.DataValid}, primitive.DataInvalid)
	readOnly.Set(true)
	app.Settle()
	probe.CheckData(t, app, "id:group", []string{primitive.DataReadOnly})
	if v := app.Find("id:email"); !v.Input.Readonly {
		t.Fatal("a read-only input is editable")
	}
	disabled.Set(true)
	app.Settle()
	probe.CheckData(t, app, "id:group", []string{primitive.DataDisabled})
}

func TestFormEnterAndAgent(t *testing.T) {
	var (
		bridge    *agent.Bridge
		submitted []string
		ownSubmit []string
		ctl       = primitive.NewStateController[string]()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return form.Root{OnSubmit: func(v form.Values, d *primitive.Details) {
			submitted = append(submitted, v.String("city")+":"+d.Source.String())
		}, View: core.View{Label: "Address", Children: []core.Node{
			input.Root{Name: "city", Controller: ctl, View: core.Input{TestID: "city", Label: "City",
				OnSubmit: func(s string) { ownSubmit = append(ownSubmit, s) }}},
			input.Root{Name: "pin", View: core.Input{TestID: "pin", Label: "PIN", Masked: true}, DefaultValue: "1234"},
			input.Root{View: core.Input{TestID: "hint", Placeholder: "Nickname"}},
		}}}
	}, contract.Desktop)

	app.Type("id:city", "Oslo\n")
	if !slices.Equal(submitted, []string{"Oslo:keyboard"}) || !slices.Equal(ownSubmit, []string{"Oslo"}) {
		t.Fatalf("Enter submitted %v, OnSubmit %v", submitted, ownSubmit)
	}
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "City", Action: "clear"},
			{Ref: "City", Action: "setValue", Args: []any{"Bergen"}},
			{Ref: "City", Action: "submit"},
		})
		if !res.OK {
			t.Errorf("agent steps: %+v", res.Error)
		}
	})
	app.Settle()
	if got := submitted[len(submitted)-1]; got != "Bergen:agent" {
		t.Fatalf("the agent's submit sent %q", got)
	}
	app.Post(func() {
		if err := ctl.SetValue("Tromsø"); err != nil {
			t.Errorf("controller: %v", err)
		}
	})
	app.Settle()
	if v := app.Find("id:city"); v.Text != "Tromsø" {
		t.Fatalf("the controller set %q", v.Text)
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"City", "PIN", "Nickname"},
		SecretLabels:   []string{"PIN"},
		Components: []contract.ComponentCheck{
			{Ref: "City", Kind: "input", Actions: []string{"setValue", "clear", "submit"}, State: map[string]any{"value": "Tromsø", "filled": true}},
			{Ref: "Nickname", Kind: "input"},
		},
	})
}

func TestReadOnlyAndDisabledAgents(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			input.Root{View: core.Input{TestID: "ro", Label: "Locked"}, DefaultValue: "a", ReadOnly: yes},
			input.Root{View: core.Input{TestID: "native", Label: "Native", Readonly: true}, DefaultValue: "b"},
		}}
	}, contract.Desktop)
	for _, label := range []string{"Locked", "Native"} {
		var res agent.ActResult
		app.Post(func() {
			res = bridge.Act(context.Background(), []agent.Step{{Ref: label, Action: "setValue", Args: []any{"z"}}})
		})
		app.Settle()
		if res.OK || res.Error == nil || !strings.Contains(res.Error.Message, "read-only") {
			t.Fatalf("setValue on a read-only input %s = %+v", label, res)
		}
	}
	if v := app.Find("id:ro"); !v.Input.Readonly || v.Text != "a" {
		t.Fatalf("a read-only input is editable or lost its text %q", v.Text)
	}
}

func TestEscapeWhileComposing(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return input.Root{View: core.Input{TestID: "q", Label: "Query"}, ClearOnEscape: true}
	}, contract.Desktop)
	app.Type("id:q", "abc")
	app.Compose("id:q", "か")
	app.Key("escape")
	if v := app.Find("id:q"); v.Text != "abc" {
		t.Fatalf("Escape while an input method composes cleared the input to %q", v.Text)
	}
	app.Compose("id:q", "")
	app.Key("escape")
	if v := app.Find("id:q"); v.Text != "" {
		t.Fatalf("Escape after the composition left %q", v.Text)
	}
}

func TestStatesOnTheField(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return core.View{Children: []core.Node{
			input.Root{View: core.Input{TestID: "name", Label: "Name", ClassFunc: probe.Bind(core.View{}).ClassFunc}, ReadOnly: func() bool { return false }},
		}}
	}, contract.Desktop)
	probe.CheckData(t, app, "id:name", []string{"slot=input"}, primitive.DataFilled, primitive.DataFocused)
	app.Type("id:name", "Ada")
	probe.CheckData(t, app, "id:name", []string{primitive.DataFilled, primitive.DataFocused})
}
