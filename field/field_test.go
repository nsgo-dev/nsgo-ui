package field_test

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/accordion"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/field"
	"github.com/oneo-me/nsgo-ui/primitive"
)

var desktopEnv = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

func textOf(v *nsgotest.View) string {
	if len(v.Children) == 0 {
		return ""
	}
	return v.Children[0].Text
}

func TestFieldNamesAndStatesNestedControls(t *testing.T) {
	var (
		bridge   *agent.Bridge
		email    *core.Signal[string]
		invalid  *core.Signal[bool]
		disabled *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		email = core.NewSignal(cx, "")
		invalid = core.NewSignal(cx, false)
		disabled = core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			field.Root{
				Label:       "Email",
				Description: "Work address",
				Error:       "Enter a valid address",
				Invalid:     invalid.Get,
				Required:    func() bool { return true },
				Disabled:    disabled.Get,
				View: core.View{Children: []core.Node{
					field.Label{View: core.View{TestID: "label"}},
					nsgoui.Input{TestID: "input", Value: email.Get, OnChange: email.Set},
					field.Description{View: core.View{TestID: "description"}},
					field.Error{View: core.View{TestID: "error"}},
				}},
			},
			field.Root{
				Label: "Subscribe",
				View: core.View{Children: []core.Node{
					field.Label{View: core.View{TestID: "sub-label"}},
					nsgoui.Switch{TestID: "switch", Checked: func() bool { return false }},
				}},
			},
		}}
	}, desktopEnv)

	in := app.Find("id:input")
	if in.Props.Label != "Email" || in.Props.Invalid || in.Props.Disabled {
		t.Fatalf("input props = %+v", in.Props)
	}
	if textOf(app.Find("id:label")) != "Email" || textOf(app.Find("id:description")) != "Work address" || app.Exists("id:error") {
		t.Fatal("parts should render Root's text, and Error only while invalid")
	}
	if sw := app.Find("id:switch"); sw.Props.Label != "Subscribe" {
		t.Fatalf("switch label = %q", sw.Props.Label)
	}

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{RequiredLabels: []string{"Email", "Subscribe"}})

	app.Press("id:label")
	if !app.Find("id:input").Focused {
		t.Fatal("pressing the label should focus its control")
	}

	app.Post(func() {
		snap := bridge.Snapshot()
		if len(snap) != 2 || snap[0].Label != "Email" || snap[0].State["required"] != true || snap[0].State["invalid"] != nil ||
			snap[1].Label != "Subscribe" || snap[1].Component != "switch" {
			t.Fatalf("snapshot = %+v", snap)
		}
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Email", Action: "setValue", Args: []any{"x"}}})
		if !res.OK || email.GetUntracked() != "x" {
			t.Fatalf("setValue by field label: %+v", res)
		}
		invalid.Set(true)
	})
	app.Settle()
	if !app.Find("id:input").Props.Invalid || textOf(app.Find("id:error")) != "Enter a valid address" {
		t.Fatal("invalid field should mark the input and show its error")
	}

	app.Post(func() {
		if st := bridge.Snapshot()[0].State; st["invalid"] != true {
			t.Fatalf("state = %v", st)
		}
		disabled.Set(true)
	})
	app.Settle()
	if !app.Find("id:input").Props.Disabled {
		t.Fatal("disabled field should disable the input")
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Email", Action: "setValue", Args: []any{"y"}}}); res.OK || res.Error.Code != "disabled" {
			t.Fatalf("disabled setValue: %+v", res)
		}
	})
	app.Settle()
}

func TestFieldReachesHeadlessComponents(t *testing.T) {
	var (
		bridge   *agent.Bridge
		comp     *primitive.Component
		state    *primitive.State[string]
		disabled *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		disabled = core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			field.Root{
				Label:       "Plan",
				Description: "Billed monthly",
				Error:       "Pick a plan",
				Invalid:     func() bool { return true },
				Disabled:    disabled.Get,
				View: core.View{Children: []core.Node{
					field.Label{},
					field.Root{
						// A nested field inherits the outer field's disabled state.
						Label: "Tier",
						View: core.View{Children: []core.Node{
							field.Label{},
							core.Func(func(cx *core.Scope) core.Node {
								comp = primitive.New(cx, primitive.Spec{Kind: "picker", Role: core.RoleRadioGroup})
								state = primitive.NewState(cx, primitive.StateOptions[string]{Default: "a", Disabled: comp.Disabled})
								primitive.Expose(comp, "value", state)
								return comp.Root(core.View{TestID: "picker", Style: core.Style{Height: core.Pt(20)}})
							}),
						}},
					},
				}},
			},
			field.Root{
				Label:       "FAQ",
				Description: "Common questions",
				Error:       "Unanswered",
				Invalid:     func() bool { return true },
				View: core.View{Children: []core.Node{
					field.Label{},
					accordion.Root{View: core.View{TestID: "faq", Children: []core.Node{
						accordion.Item{Value: "q", View: core.View{Children: []core.Node{
							accordion.Trigger{View: core.View{Children: []core.Node{core.Text{Content: "Question"}}}},
						}}},
					}}},
				}},
			},
		}}
	}, desktopEnv)

	p := app.Find("id:picker")
	if p.Props.Label != "Tier" || p.Props.Disabled || p.Props.Invalid {
		t.Fatalf("picker props = %+v", p.Props)
	}
	if faq := app.Find("id:faq"); faq.Props.Label != "FAQ" || !faq.Props.Invalid || faq.Props.Description != "Common questions\nUnanswered" {
		t.Fatalf("accordion props = %+v", faq.Props)
	}
	app.Post(func() {
		snap := bridge.Snapshot()
		if len(snap) != 2 || snap[0].Label != "Tier" || snap[1].Label != "FAQ" || snap[1].Component != "accordion" {
			t.Fatalf("snapshot = %+v", snap)
		}
		disabled.Set(true)
	})
	app.Settle()
	app.Post(func() {
		if !comp.Disabled() || state.Set("b", behavior.ReasonSelect) {
			t.Fatal("outer field's disabled state should reach the nested component")
		}
	})
	app.Settle()
	if !app.Find("id:picker").Props.Disabled {
		t.Fatal("picker root should be disabled")
	}
}
