package segmented_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func item(value, label string, disabled bool) core.Node {
	v := core.View{TestID: value, Label: label, Children: []core.Node{core.Text{Content: label}}}
	if disabled {
		v.Disabled = func() bool { return true }
	}
	return segmented.Item{Value: value, View: v}
}

func items() []core.Node {
	return []core.Node{item("list", "List", false), item("grid", "Grid", true), item("board", "Board", false), item("table", "Table", false)}
}

func TestSegmentedKeyboardRTLAndAgent(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return segmented.Root{
			DefaultValue: "board",
			View:         core.View{TestID: "view", Label: "View", Style: core.Style{Direction: core.Row}, Children: items()},
		}
	}, contract.Desktop)

	if r := app.Find("id:view").Props.Role; r != core.RoleRadioGroup {
		t.Fatalf("root role = %v", r)
	}
	if v := app.Find("id:board"); v.Props.Role != core.RoleRadio || !v.Props.Selected || !v.Props.Checked || !v.Props.Focusable {
		t.Fatalf("selected segment props = %+v", v.Props)
	}
	if app.Find("id:list").Props.Focusable {
		t.Fatal("only the selected segment should be a Tab stop")
	}

	opts := contract.PatternOptions{
		Selector: "id:view",
		Items:    []string{"id:list", "id:grid", "id:board", "id:table"},
		Disabled: []string{"id:grid"},
	}
	contract.CheckRTL(t, app, opts)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"View"},
		Components: []contract.ComponentCheck{{
			Ref: "View", Kind: "segmented", Actions: []string{"setValue"},
			Items: []string{"list", "grid", "board", "table"},
			State: map[string]any{"orientation": "horizontal"},
		}},
	})

	changes := contract.Changes(app, bridge)
	app.Focus("id:board")
	app.Key("end")
	contract.CheckFocus(t, app, "id:table")
	app.Key("home")
	contract.CheckFocus(t, app, "id:list")
	if !app.Find("id:list").Props.Selected || app.Find("id:board").Props.Selected {
		t.Fatal("Home should select the first segment")
	}
	app.Key("right")
	contract.CheckFocus(t, app, "id:board")
	if !app.Find("id:board").Props.Selected {
		t.Fatal("Right should skip the disabled segment and select the next one")
	}
	app.Key("left")
	contract.CheckFocus(t, app, "id:list")
	app.Key("left")
	contract.CheckFocus(t, app, "id:table")
	var keyed []contract.ChangeCheck
	for _, v := range []string{"table", "list", "board", "list", "table"} {
		keyed = append(keyed, contract.ChangeCheck{Label: "View", Key: "value", After: v, Reason: "listNavigation", Source: "keyboard"})
	}
	changes.Expect(t, keyed...)
	app.Press("id:table")
	if !app.Find("id:table").Props.Selected {
		t.Fatal("pressing the selected segment must keep it selected")
	}
	changes.Expect(t)
	app.Press("id:list")
	changes.Expect(t, contract.ChangeCheck{Label: "View", After: "list", Reason: "itemPress", Source: "touch"})
	app.MouseDown("id:table", core.MouseButtonLeft)
	app.Press("id:table")
	changes.Expect(t, contract.ChangeCheck{Label: "View", After: "table", Reason: "itemPress", Source: "mouse"})

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "View", Action: "setValue", Args: []any{"List"}}})
		if !res.OK {
			t.Errorf("setValue: %+v", res)
		}
		for _, arg := range []string{"", "grid", "chart"} {
			if res := bridge.Act(context.Background(), []agent.Step{{Ref: "View", Action: "setValue", Args: []any{arg}}}); res.OK {
				t.Fatalf("setValue %q should fail", arg)
			}
		}
	})
	app.Settle()
	changes.Expect(t, contract.ChangeCheck{Label: "View", Key: "value", After: "list", Source: "agent"})
	if !app.Find("id:list").Props.Selected {
		t.Fatal("agent change not rendered")
	}
	contract.CheckPattern(t, app, contract.PatternSegmented, opts)
}

func TestSegmentedVerticalControlledCancel(t *testing.T) {
	var (
		value    *core.Signal[string]
		disabled *core.Signal[bool]
		veto     bool
		seen     []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignal(cx, "")
		disabled = core.NewSignal(cx, false)
		return segmented.Root{
			Orientation: primitive.Vertical,
			Value:       value.Get,
			OnValueChange: func(next string, d *primitive.Details) {
				seen = append(seen, next+":"+d.Reason.String())
				if veto {
					d.Cancel()
					return
				}
				value.Set(next)
			},
			View: core.View{Label: "View", Disabled: disabled.Get, Children: items()},
		}
	}, contract.Desktop)

	app.Focus("id:list")
	contract.CheckFocus(t, app, "id:list")
	app.Key("right")
	if value.GetUntracked() != "" {
		t.Fatal("vertical control must ignore Right")
	}
	app.Key("down")
	contract.CheckFocus(t, app, "id:board")
	if value.GetUntracked() != "board" {
		t.Fatalf("Down should select the next segment, value = %q", value.GetUntracked())
	}
	veto = true
	app.Press("id:list")
	if value.GetUntracked() != "board" || app.Find("id:list").Props.Selected {
		t.Fatal("canceled change applied")
	}
	veto = false
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if app.Enabled("id:list") || app.Enabled("id:table") {
		t.Fatal("disabled root must disable its segments")
	}
	if want := []string{"board:listNavigation", "list:itemPress"}; !slices.Equal(seen, want) {
		t.Fatalf("changes = %v, want %v", seen, want)
	}
}
