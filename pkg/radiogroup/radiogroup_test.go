package radiogroup_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func item(value, label string, disabled bool) core.Node {
	v := core.View{TestID: value, Label: label, Children: []core.Node{core.Text{Content: label}}}
	if disabled {
		v.Disabled = func() bool { return true }
	}
	return radiogroup.Item{Value: value, View: v}
}

func items() []core.Node {
	return []core.Node{item("free", "Free", false), item("team", "Team", true), item("pro", "Pro", false)}
}

func TestRadioGroupPatternRTLAndAgent(t *testing.T) {
	var (
		bridge  *agent.Bridge
		changes []agent.Change
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) { changes = append(changes, c) })
		return radiogroup.Root{
			DefaultValue: "free",
			View:         core.View{TestID: "plan", Label: "Plan", Children: items()},
		}
	}, contract.Desktop)

	if r := app.Find("id:plan").Props.Role; r != core.RoleRadioGroup {
		t.Fatalf("root role = %v", r)
	}
	if !app.Find("id:free").Props.Checked || app.Find("id:pro").Props.Checked {
		t.Fatal("default radio not checked")
	}

	opts := contract.PatternOptions{
		Items:    []string{"id:free", "id:team", "id:pro"},
		Disabled: []string{"id:team"},
	}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, opts)
	contract.CheckRTL(t, app, opts)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Plan"},
		Components: []contract.ComponentCheck{{
			Ref: "Plan", Kind: "radiogroup", Actions: []string{"setValue"}, Items: []string{"free", "team", "pro"},
		}},
	})

	app.Focus("id:free")
	app.Key("down")
	if !app.Find("id:pro").Focused || !app.Find("id:pro").Props.Checked || app.Find("id:free").Props.Checked {
		t.Fatal("Down should skip the disabled radio and check the next one")
	}

	app.Post(func() {
		changes = nil
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Plan", Action: "setValue", Args: []any{"Free"}}})
		if !res.OK || len(res.Changes) != 1 || res.Changes[0].After != "free" || res.Changes[0].Source != "agent" {
			t.Fatalf("setValue: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Plan", Action: "setValue", Args: []any{"team"}}}); res.OK {
			t.Fatal("disabled radio checked by agent")
		}
		got := bridge.Query(agent.QueryParams{Within: "Plan"}).Items
		want := []agent.Item{{Value: "free", Label: "Free"}, {Value: "team", Label: "Team", Disabled: true}, {Value: "pro", Label: "Pro"}}
		if !slices.Equal(got, want) {
			t.Fatalf("items = %+v", got)
		}
	})
	app.Settle()
	if !app.Find("id:free").Props.Checked {
		t.Fatal("agent change not rendered")
	}
}

func TestRadioGroupControlledCancelAndEmpty(t *testing.T) {
	var (
		value    *core.Signal[string]
		disabled *core.Signal[bool]
		veto     bool
		seen     []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignal(cx, "")
		disabled = core.NewSignal(cx, false)
		return radiogroup.Root{
			Value: value.Get,
			OnValueChange: func(next string, d *primitive.Details) {
				seen = append(seen, next+":"+d.Reason.String())
				if veto {
					d.Cancel()
					return
				}
				value.Set(next)
			},
			View: core.View{Label: "Plan", Disabled: disabled.Get, Children: items()},
		}
	}, contract.Desktop)

	if app.Find("id:free").Props.Checked || app.Find("id:pro").Props.Checked {
		t.Fatal("empty value must check nothing")
	}
	app.Focus("id:free")
	if !app.Find("id:free").Focused {
		t.Fatal("first enabled radio should be the Tab stop when nothing is checked")
	}
	app.Key("right")
	if value.GetUntracked() != "pro" {
		t.Fatalf("arrow should check the next radio, value = %q", value.GetUntracked())
	}
	veto = true
	app.Press("id:free")
	if value.GetUntracked() != "pro" || app.Find("id:free").Props.Checked {
		t.Fatal("canceled change applied")
	}
	veto = false
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if app.Enabled("id:free") || app.Enabled("id:pro") {
		t.Fatal("disabled root must disable its radios")
	}
	want := []string{"pro:listNavigation", "free:itemPress"}
	if !slices.Equal(seen, want) {
		t.Fatalf("changes = %v, want %v", seen, want)
	}
}
