package collapsible_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/collapsible"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/primitive"
)

var desktopEnv = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

func TestUncontrolledPressAndDisabled(t *testing.T) {
	var (
		disabled *core.Signal[bool]
		seen     []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		return collapsible.Root{
			OnOpenChange: func(open bool, d *primitive.Details) {
				seen = append(seen, d.Reason.String()+":"+d.Source.String())
			},
			View: core.View{Disabled: disabled.Get, Children: []core.Node{
				collapsible.Trigger{View: core.View{TestID: "trigger", Label: "Details", Children: text("Details")}},
				collapsible.Content{View: core.View{TestID: "content", Children: text("Body")}},
			}},
		}
	}, desktopEnv)

	trig := app.Find("id:trigger")
	if trig.Props.Role != core.RoleButton || trig.Props.Expanded || !trig.Props.Expandable {
		t.Fatalf("closed trigger props = %+v", trig.Props)
	}
	if app.Exists("id:content") {
		t.Fatal("closed content should be hidden")
	}

	app.Press("id:trigger")
	if !app.Find("id:trigger").Props.Expanded || !app.Exists("id:content") {
		t.Fatal("press should open the collapsible")
	}
	if c := app.Find("id:content"); c.Props.Role != core.RoleRegion || c.Props.Label != "Details" {
		t.Fatalf("content role=%v label=%q, want region labelled by the trigger", c.Props.Role, c.Props.Label)
	}

	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if trig := app.Find("id:trigger"); !trig.Props.Disabled || !trig.Props.Expanded {
		t.Fatalf("disabled trigger props = %+v", trig.Props)
	}
	if want := []string{"triggerPress:user"}; !slices.Equal(seen, want) {
		t.Fatalf("changes = %v, want %v", seen, want)
	}
}

func TestControlledCancelAndUnmount(t *testing.T) {
	var (
		open    *core.Signal[bool]
		veto    bool
		mounted int
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, false)
		return collapsible.Root{
			Open: open.Get,
			OnOpenChange: func(next bool, d *primitive.Details) {
				if veto {
					d.Cancel()
					return
				}
				open.Set(next)
			},
			View: core.View{Children: []core.Node{
				collapsible.Trigger{View: core.View{TestID: "trigger", Children: text("More")}},
				collapsible.Content{Lazy: true, View: core.View{TestID: "content", Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
					mounted++
					return core.Text{Content: "Body"}
				})}}},
			}},
		}
	}, desktopEnv)

	if app.Exists("id:content") {
		t.Fatal("Unmount content should not mount while closed")
	}
	app.Press("id:trigger")
	if !open.GetUntracked() || !app.Exists("id:content") || mounted != 1 {
		t.Fatalf("controlled open=%v mounted=%d", open.GetUntracked(), mounted)
	}
	veto = true
	app.Press("id:trigger")
	if !open.GetUntracked() || !app.Find("id:trigger").Props.Expanded {
		t.Fatal("canceled change applied")
	}
	veto = false
	app.Post(func() { open.Set(false) })
	app.Settle()
	if app.Exists("id:content") || app.Find("id:trigger").Props.Expanded {
		t.Fatal("controlled close not reflected")
	}
}

func TestAgentActionsAndReveals(t *testing.T) {
	var (
		bridge  *agent.Bridge
		name    *core.Signal[string]
		changes []agent.Change
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) { changes = append(changes, c) })
		name = core.NewSignal(cx, "")
		return core.View{Children: []core.Node{
			collapsible.Root{View: core.View{Children: []core.Node{
				collapsible.Trigger{View: core.View{TestID: "outer", Label: "Advanced", Children: text("Advanced")}},
				collapsible.Content{View: core.View{Children: []core.Node{
					collapsible.Root{View: core.View{Label: "Network", Children: []core.Node{
						collapsible.Trigger{View: core.View{TestID: "inner", Children: text("Network")}},
						collapsible.Content{View: core.View{TestID: "inner-content", Children: []core.Node{
							nsgoui.Input{Label: "Proxy", Value: name.Get, OnChange: name.Set},
						}}},
					}}},
				}}},
			}}},
		}}
	}, desktopEnv)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Advanced"},
		HiddenLabels:   []string{"Network", "Proxy"},
	})

	app.Post(func() {
		snap := bridge.Snapshot()
		if len(snap) != 1 || snap[0].Component != "collapsible" || snap[0].Label != "Advanced" ||
			snap[0].State["open"] != false || !slices.Equal(snap[0].Actions, []string{"close", "open", "setOpen", "toggle"}) {
			t.Fatalf("snapshot = %+v", snap)
		}

		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Advanced", Action: "open"}})
		if !res.OK || len(res.Changes) != 1 || res.Changes[0].Key != "open" || res.Changes[0].After != true ||
			res.Changes[0].Source != "agent" {
			t.Fatalf("open: %+v", res)
		}
		res = bridge.Act(context.Background(), []agent.Step{
			{Ref: "Advanced", Action: "setOpen", Args: []any{false}},
			{Ref: "Advanced", Action: "toggle"},
			{Ref: "Advanced", Action: "close"},
			{Ref: "Advanced", Action: "expect", Args: []any{false}},
		})
		if !res.OK || len(res.Changes) != 3 {
			t.Fatalf("setOpen/toggle/close: %+v", res)
		}
	})
	app.Settle()

	// Targeting the input inside both closed collapsibles opens both.
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Proxy", Action: "setValue", Args: []any{"socks"}}})
		if !res.OK || name.GetUntracked() != "socks" {
			t.Fatalf("setValue through reveal: %+v", res)
		}
	})
	app.Settle()
	if !app.Find("id:outer").Props.Expanded || !app.Find("id:inner").Props.Expanded || !app.Exists("id:inner-content") {
		t.Fatal("reveal should open every enclosing collapsible")
	}
	var opened []string
	for _, c := range changes {
		if c.Key == "open" && c.After == true {
			opened = append(opened, c.Label+":"+c.Reason+":"+c.Source)
		}
	}
	if want := []string{"Advanced:triggerPress:agent", "Advanced:triggerPress:agent", "Advanced:focus:agent", "Network:focus:agent"}; !slices.Equal(opened, want) {
		t.Fatalf("opened = %v, want %v", opened, want)
	}
}

func TestDisabledRejectsAgent(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return collapsible.Root{View: core.View{Label: "Locked", Disabled: func() bool { return true }, Children: []core.Node{
			collapsible.Trigger{View: core.View{TestID: "locked", Children: text("Locked")}},
			collapsible.Content{View: core.View{Children: []core.Node{nsgoui.Button{Label: "Inside"}}}},
		}}}
	}, desktopEnv)
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Locked", Action: "open"}}); res.OK || res.Error.Code != "disabled" {
			t.Fatalf("disabled open: %+v", res)
		}
		bridge.Act(context.Background(), []agent.Step{{Ref: "Inside", Action: "press"}})
	})
	app.Settle()
	if app.Find("id:locked").Props.Expanded {
		t.Fatal("disabled collapsible opened through reveal")
	}
}
