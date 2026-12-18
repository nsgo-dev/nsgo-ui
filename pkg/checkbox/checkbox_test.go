package checkbox_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/checkbox"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var sz = core.Style{Width: core.Pt(24), Height: core.Pt(24)}

func TestCheckboxKeysAndPresses(t *testing.T) {
	var (
		bridge *agent.Bridge
		seen   []string
		veto   bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return checkbox.Root{
			OnCheckedChange: func(checked bool, d *primitive.Details) {
				if veto {
					d.Cancel()
				}
				seen = append(seen, d.Reason.String()+":"+d.Source.String())
			},
			View: core.View{Style: sz, TestID: "terms", Label: "Accept terms", Children: []core.Node{
				checkbox.Indicator{View: core.View{TestID: "mark"}},
			}},
		}
	}, contract.Desktop)
	log := contract.Changes(app, bridge)

	contract.CheckPattern(t, app, contract.PatternCheckbox, contract.PatternOptions{Selector: "id:terms"})
	checked := func() bool { return app.Find("id:terms").Props.Checked }
	start := checked()

	app.Focus("id:terms")
	app.Key("enter")
	if checked() != start {
		t.Fatal("Enter toggled the checkbox")
	}
	app.Key("space")
	if checked() == start {
		t.Fatal("Space did not toggle the checkbox")
	}
	if app.Exists("id:mark") != checked() {
		t.Fatalf("the indicator is mounted %v while checked is %v", app.Exists("id:mark"), checked())
	}
	veto = true
	app.Press("id:terms")
	if checked() == start {
		t.Fatal("a canceled press changed the checkbox")
	}
	veto = false
	if got := seen[len(seen)-2]; got != "triggerPress:keyboard" {
		t.Fatalf("Space reported %q", got)
	}
	if got := seen[len(seen)-1]; got == "triggerPress:keyboard" || got[:13] != "triggerPress:" {
		t.Fatalf("a press reported %q", got)
	}

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Accept terms", Kind: "checkbox", Actions: []string{"toggle", "setChecked"}}},
	})
	app.Post(func() {
		want := !checked()
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Accept terms", Action: "setChecked", Args: []any{want}}}); !res.OK {
			t.Errorf("setChecked: %+v", res)
		}
	})
	app.Settle()
	log.Expect(t, contract.ChangeCheck{Label: "Accept terms", Key: "checked", Reason: "imperative", Source: "agent"})
}

func TestCheckboxIndeterminateAndStates(t *testing.T) {
	var (
		probe    *contract.DataProbe
		mixed    *core.Signal[bool]
		disabled *core.Signal[bool]
		checked  *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		mixed = core.NewSignal(cx, true)
		disabled = core.NewSignal(cx, false)
		checked = core.NewSignal(cx, false)
		return checkbox.Root{
			Checked:       checked.Get,
			Indeterminate: mixed.Get,
			OnCheckedChange: func(v bool, _ *primitive.Details) {
				checked.Set(v)
				mixed.Set(false)
			},
			View: probe.Bind(core.View{Style: sz, TestID: "all", Label: "Select all", Disabled: disabled.Get, Children: []core.Node{
				checkbox.Indicator{KeepMounted: true, View: probe.Bind(core.View{TestID: "mark"})},
			}}),
		}
	}, contract.Desktop)

	if v := app.Find("id:all"); !v.Props.Indeterminate || v.Props.Checked {
		t.Fatalf("indeterminate = %v, checked = %v", v.Props.Indeterminate, v.Props.Checked)
	}
	probe.CheckData(t, app, "id:all", []string{"slot=checkbox", "indeterminate"}, "checked", "unchecked", "disabled")
	probe.CheckData(t, app, "id:mark", []string{"slot=checkbox-indicator", "indeterminate"}, "checked")

	app.Press("id:all")
	if v := app.Find("id:all"); v.Props.Indeterminate || !v.Props.Checked {
		t.Fatalf("a press on an indeterminate checkbox left indeterminate = %v, checked = %v", v.Props.Indeterminate, v.Props.Checked)
	}
	probe.CheckData(t, app, "id:all", []string{"checked"}, "indeterminate", "unchecked")
	app.Press("id:all")
	probe.CheckData(t, app, "id:mark", []string{"unchecked"}, "checked")

	app.Post(func() { disabled.Set(true) })
	app.Settle()
	probe.CheckData(t, app, "id:all", []string{"disabled"})
	if app.Enabled("id:all") {
		t.Fatal("a disabled checkbox takes presses")
	}
}

func TestCheckboxTouchAndReadOnly(t *testing.T) {
	var readOnly *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		readOnly = core.NewSignal(cx, false)
		return checkbox.Root{ReadOnly: readOnly.Get, View: core.View{TestID: "c", Label: "Remember me",
			Style: core.Style{Width: core.Pt(40), Height: core.Pt(40)}}}
	}, contract.Desktop)
	f := app.Touch("id:c", core.Point{X: 10, Y: 10})
	f.Lift()
	app.Settle()
	if !app.Find("id:c").Props.Checked {
		t.Fatal("a tap did not check the checkbox")
	}
	app.Post(func() { readOnly.Set(true) })
	app.Settle()
	app.Press("id:c")
	if !app.Find("id:c").Props.Checked {
		t.Fatal("a read-only checkbox took a press")
	}
	app.Focus("id:c")
	contract.CheckFocus(t, app, "id:c")
}

func TestCheckboxGroupWithParent(t *testing.T) {
	var (
		bridge *agent.Bridge
		value  []string
		probe  *contract.DataProbe
	)
	box := func(v, label string, disabled bool) core.Node {
		view := core.View{Style: sz, TestID: v, Label: label}
		if disabled {
			view.Disabled = func() bool { return true }
		}
		return checkbox.Root{Value: v, View: view}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		probe = contract.NewDataProbe(cx)
		return checkbox.Group{
			DefaultValue:  []string{"cheese"},
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			View: probe.Bind(core.View{TestID: "toppings", Label: "Toppings", Children: []core.Node{
				checkbox.Root{Parent: true, View: probe.Bind(core.View{Style: sz, TestID: "all", Label: "All toppings"})},
				box("cheese", "Cheese", false),
				box("olives", "Olives", false),
				box("anchovies", "Anchovies", true),
			}}),
		}
	}, contract.Desktop)

	probe.CheckData(t, app, "id:toppings", []string{"slot=checkbox-group"})
	if v := app.Find("id:all"); !v.Props.Indeterminate {
		t.Fatal("the parent should be indeterminate while some are checked")
	}
	probe.CheckData(t, app, "id:all", []string{"indeterminate"})
	app.Press("id:all")
	if !slices.Equal(value, []string{"cheese", "olives"}) {
		t.Fatalf("the parent checked %v, want the enabled ones", value)
	}
	if v := app.Find("id:all"); v.Props.Indeterminate {
		t.Fatal("the parent is still indeterminate with the disabled one unchecked")
	}
	app.Press("id:cheese")
	if !slices.Equal(value, []string{"olives"}) || !app.Find("id:all").Props.Indeterminate {
		t.Fatalf("unchecking a checkbox left %v", value)
	}
	app.Press("id:olives")
	if len(value) != 0 || app.Find("id:all").Props.Indeterminate || app.Find("id:all").Props.Checked {
		t.Fatalf("unchecking the last left %v", value)
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Toppings", Kind: "checkboxgroup", Items: []string{"cheese", "olives", "anchovies"}},
			{Ref: "Olives", Kind: "checkbox"},
		},
	})
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Toppings", Action: "setValue", Args: []any{[]any{"Olives", "cheese"}}}}); !res.OK {
			t.Errorf("setValue: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Toppings", Action: "setValue", Args: []any{[]any{"anchovies"}}}}); res.OK {
			t.Error("setValue checked a disabled checkbox")
		}
	})
	app.Settle()
	if !slices.Equal(value, []string{"cheese", "olives"}) || !app.Find("id:all").Props.Checked {
		t.Fatalf("setValue left %v", value)
	}
}

func TestCheckboxForm(t *testing.T) {
	var got form.Values
	ctl := form.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{Controller: ctl, OnSubmit: func(v form.Values, _ *primitive.Details) { got = v },
			View: core.View{Children: []core.Node{
				field.Root{Label: "Terms", Name: "terms", Required: func() bool { return true }, View: core.View{Children: []core.Node{
					checkbox.Root{View: core.View{Style: sz, TestID: "terms"}},
				}}},
				checkbox.Root{Name: "news", Value: "yes", UncheckedValue: "no", DefaultChecked: true, View: core.View{Style: sz, TestID: "news", Label: "News"}},
				checkbox.Group{Name: "days", DefaultValue: []string{"mon"}, View: core.View{Label: "Days", Children: []core.Node{
					checkbox.Root{Value: "mon", View: core.View{Style: sz, TestID: "mon", Label: "Monday"}},
					checkbox.Root{Value: "tue", View: core.View{Style: sz, TestID: "tue", Label: "Tuesday"}},
				}}},
			}}}
	}, contract.Desktop)

	app.Post(func() { ctl.Submit() })
	app.Settle()
	if got != nil {
		t.Fatal("a form with an unchecked required checkbox submitted")
	}
	if !app.Find("id:terms").Props.Invalid {
		t.Fatal("the unchecked required checkbox is not invalid")
	}
	app.Press("id:terms")
	app.Press("id:news")
	app.Press("id:tue")
	app.Post(func() { ctl.Submit() })
	app.Settle()
	if got.Get("terms") != true || got.String("news") != "no" || !slices.Equal(got.All("days"), []any{"mon", "tue"}) {
		t.Fatalf("submitted %v", got)
	}
	app.Post(func() { ctl.Reset() })
	app.Settle()
	if app.Find("id:terms").Props.Checked || !app.Find("id:news").Props.Checked || app.Find("id:tue").Props.Checked {
		t.Fatal("reset did not restore the defaults")
	}
}
