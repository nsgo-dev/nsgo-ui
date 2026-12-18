package passwordinput_test

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/passwordinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const password = "hunter2-secret"

func TestToggleAndSecrecy(t *testing.T) {
	var (
		bridge  *agent.Bridge
		value   *core.Signal[string]
		changes []agent.Change
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) { changes = append(changes, c) })
		value = core.NewSignal(cx, "")
		return passwordinput.Root{
			Value:         value.Get,
			OnValueChange: func(v string, _ *primitive.Details) { value.Set(v) },
			View: core.View{Label: "Password", Children: []core.Node{
				passwordinput.Input{View: core.Input{TestID: "input"}},
				passwordinput.Toggle{View: core.View{TestID: "toggle", Label: "Show password", Children: []core.Node{core.Text{Content: "show"}}}},
			}},
		}
	}, contract.Desktop)

	in := app.Find("id:input")
	if !in.Input.Masked || in.Props.Label != "Password" || in.Input.AutoComplete != core.AutoCompletePassword {
		t.Fatalf("input: masked=%v label=%q autocomplete=%v", in.Input.Masked, in.Props.Label, in.Input.AutoComplete)
	}
	app.Type("id:input", "abc")
	if app.Find("id:input").Text != "abc" {
		t.Fatalf("text %q", app.Find("id:input").Text)
	}

	app.Press("id:toggle")
	in = app.Find("id:input")
	if in.Input.Masked || in.Text != "abc" || !app.Find("id:toggle").Props.Pressed {
		t.Fatalf("shown: masked=%v text=%q pressed=%v", in.Input.Masked, in.Text, app.Find("id:toggle").Props.Pressed)
	}
	if !in.Focused {
		t.Fatal("the input should keep the focus across the toggle")
	}
	app.Type("id:input", "d")
	if app.Find("id:input").Text != "abcd" {
		t.Fatalf("typing after toggling: %q", app.Find("id:input").Text)
	}

	// Shown or not, agents never read the password but can set it.
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		SecretLabels: []string{"Password"},
		Components: []contract.ComponentCheck{{
			Ref:     "Password",
			Kind:    "passwordinput",
			Actions: []string{"setValue", "clear", "setVisible"},
			State:   map[string]any{"visible": true},
		}},
	})
	var res agent.ActResult
	app.Post(func() {
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Password", Action: "setValue", Args: []any{password}}})
	})
	app.Settle()
	if !res.OK || app.Find("id:input").Text != password {
		t.Fatalf("setValue: %+v text %q", res, app.Find("id:input").Text)
	}
	app.Post(func() {
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Password", Action: "expect", Args: []any{password}}})
	})
	app.Settle()
	if res.OK {
		t.Fatal("expect must not reveal a secret")
	}
	app.Post(func() {
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Password", Action: "setVisible", Args: []any{false}}})
	})
	app.Settle()
	if !res.OK || !app.Find("id:input").Input.Masked {
		t.Fatalf("setVisible false: %+v", res)
	}
	if len(changes) == 0 {
		t.Fatal("changes should be observed")
	}
	for _, c := range changes {
		if c.Before != nil || c.After != nil {
			t.Fatalf("observed change leaked a value: %+v", c)
		}
	}
	app.Post(func() {
		for _, c := range bridge.Snapshot() {
			for k, v := range c.State {
				if s, ok := v.(string); ok && (s == password || s == "abcd") {
					t.Errorf("snapshot state %s leaked the password", k)
				}
			}
		}
	})
	app.Settle()
}

func TestFieldAndDisabled(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return field.Root{
			Label:    "New password",
			Invalid:  func() bool { return true },
			Disabled: func() bool { return true },
			View: core.View{Children: []core.Node{
				field.Label{},
				passwordinput.Root{View: core.View{Children: []core.Node{
					passwordinput.Input{View: core.Input{TestID: "input"}},
					passwordinput.Toggle{View: core.View{TestID: "toggle", Label: "Show", Children: []core.Node{core.Text{Content: "show"}}}},
				}}},
			}},
		}
	}, contract.Desktop)
	in := app.Find("id:input")
	if in.Props.Label != "New password" || !in.Props.Invalid || !in.Props.Disabled || !app.Find("id:toggle").Props.Disabled {
		t.Fatalf("field states: %+v", in.Props)
	}
}
