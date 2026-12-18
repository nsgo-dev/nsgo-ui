package switchctl_test

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	switchctl "github.com/nsgo-dev/nsgo-ui/pkg/switch"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var sz = core.Style{Width: core.Pt(40), Height: core.Pt(24)}

func TestSwitchPressesKeysAndAgent(t *testing.T) {
	var (
		bridge *agent.Bridge
		probe  *contract.DataProbe
		seen   []string
		veto   bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		probe = contract.NewDataProbe(cx)
		return switchctl.Root{
			OnCheckedChange: func(on bool, d *primitive.Details) {
				if veto {
					d.Cancel()
				}
				seen = append(seen, d.Reason.String()+":"+d.Source.String())
			},
			View: probe.Bind(core.View{TestID: "wifi", Label: "Wi-Fi", Style: sz, Children: []core.Node{
				switchctl.Thumb{View: probe.Bind(core.View{TestID: "knob"})},
			}}),
		}
	}, contract.Desktop)
	log := contract.Changes(app, bridge)

	contract.CheckPattern(t, app, contract.PatternSwitch, contract.PatternOptions{Selector: "id:wifi"})
	on := func() bool { return app.Find("id:wifi").Props.Checked }
	if on() {
		app.Press("id:wifi")
	}

	app.Press("id:wifi")
	if !on() {
		t.Fatal("a press did not turn the switch on")
	}
	probe.CheckData(t, app, "id:wifi", []string{"slot=switch", "checked"}, "unchecked")
	probe.CheckData(t, app, "id:knob", []string{"slot=switch-thumb", "checked"}, "unchecked")
	app.Focus("id:wifi")
	app.Key("space")
	if on() {
		t.Fatal("Space did not turn the switch off")
	}
	if got := seen[len(seen)-1]; got != "triggerPress:keyboard" {
		t.Fatalf("Space reported %q", got)
	}
	probe.CheckData(t, app, "id:knob", []string{"unchecked"}, "checked")
	veto = true
	app.Press("id:wifi")
	if on() {
		t.Fatal("a canceled press turned the switch on")
	}
	veto = false

	f := app.Touch("id:wifi", core.Point{X: 10, Y: 10})
	f.Lift()
	app.Settle()
	if !on() || seen[len(seen)-1] != "triggerPress:touch" {
		t.Fatalf("a tap left on = %v and reported %q", on(), seen[len(seen)-1])
	}

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Wi-Fi", Kind: "switch", Actions: []string{"toggle", "setChecked"}, State: map[string]any{"checked": true}}},
	})
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Wi-Fi", Action: "toggle"}}); !res.OK {
			t.Errorf("toggle: %+v", res)
		}
	})
	app.Settle()
	if on() {
		t.Fatal("the agent's toggle left the switch on")
	}
	log.Expect(t, contract.ChangeCheck{Label: "Wi-Fi", Key: "checked", After: false, Reason: "imperative", Source: "agent"})
}

func TestSwitchControlledReadOnlyAndDisabled(t *testing.T) {
	var (
		probe            *contract.DataProbe
		on               *core.Signal[bool]
		readOnly, locked *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		on = core.NewSignal(cx, true)
		readOnly = core.NewSignal(cx, false)
		locked = core.NewSignal(cx, false)
		return switchctl.Root{
			Checked:         on.Get,
			OnCheckedChange: func(v bool, _ *primitive.Details) { on.Set(v) },
			ReadOnly:        readOnly.Get,
			View:            probe.Bind(core.View{TestID: "s", Label: "Sync", Style: sz, Disabled: locked.Get}),
		}
	}, contract.Desktop)
	app.Post(func() { on.Set(false) })
	app.Settle()
	if app.Find("id:s").Props.Checked {
		t.Fatal("the switch does not follow its controlled value")
	}
	app.Post(func() { readOnly.Set(true) })
	app.Settle()
	probe.CheckData(t, app, "id:s", []string{"readonly"})
	app.Press("id:s")
	if on.GetUntracked() {
		t.Fatal("a read-only switch took a press")
	}
	app.Post(func() { readOnly.Set(false); locked.Set(true) })
	app.Settle()
	probe.CheckData(t, app, "id:s", []string{"disabled"}, "readonly")
	if app.Enabled("id:s") {
		t.Fatal("a disabled switch takes presses")
	}
}

func TestSwitchForm(t *testing.T) {
	var got form.Values
	ctl := form.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{Controller: ctl, OnSubmit: func(v form.Values, _ *primitive.Details) { got = v },
			View: core.View{Children: []core.Node{
				field.Root{Label: "Consent", Name: "consent", Required: func() bool { return true }, View: core.View{Children: []core.Node{
					switchctl.Root{View: core.View{TestID: "consent", Style: sz}},
				}}},
				switchctl.Root{Name: "dark", Value: "yes", UncheckedValue: "no", DefaultChecked: true, View: core.View{TestID: "dark", Label: "Dark", Style: sz}},
			}}}
	}, contract.Desktop)
	app.Post(func() { ctl.Submit() })
	app.Settle()
	if got != nil || !app.Find("id:consent").Props.Invalid {
		t.Fatal("a required switch that is off did not stop the submit")
	}
	app.Press("id:consent")
	app.Press("id:dark")
	app.Post(func() { ctl.Submit() })
	app.Settle()
	if got.Get("consent") != true || got.String("dark") != "no" {
		t.Fatalf("submitted %v", got)
	}
	app.Post(func() { ctl.Reset() })
	app.Settle()
	if app.Find("id:consent").Props.Checked || !app.Find("id:dark").Props.Checked {
		t.Fatal("reset did not restore the defaults")
	}
}
