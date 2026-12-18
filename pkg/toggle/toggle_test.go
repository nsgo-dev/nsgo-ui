package toggle_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/toggle"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func item(value, label string, disabled bool) core.Node {
	v := core.View{TestID: value, Label: label, Children: []core.Node{core.Text{Content: label}}}
	if disabled {
		v.Disabled = func() bool { return true }
	}
	return toggle.Item{Value: value, View: v}
}

func TestToggleRoot(t *testing.T) {
	var (
		bridge   *agent.Bridge
		disabled *core.Signal[bool]
		veto     bool
		seen     []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		disabled = core.NewSignal(cx, false)
		return toggle.Root{
			OnPressedChange: func(pressed bool, d *primitive.Details) {
				if veto {
					d.Cancel()
				}
				if pressed {
					seen = append(seen, "on:"+d.Reason.String())
				} else {
					seen = append(seen, "off:"+d.Reason.String())
				}
			},
			View: core.View{TestID: "mute", Label: "Mute", Disabled: disabled.Get, Children: []core.Node{core.Text{Content: "Mute"}}},
		}
	}, contract.Desktop)

	if v := app.Find("id:mute"); v.Props.Role != core.RoleButton || v.Props.Pressed {
		t.Fatalf("role = %v, pressed = %v", v.Props.Role, v.Props.Pressed)
	}
	app.Press("id:mute")
	if !app.Find("id:mute").Props.Pressed {
		t.Fatal("press should turn the toggle on")
	}
	app.Focus("id:mute")
	contract.CheckFocus(t, app, "id:mute")
	app.Key("space")
	if app.Find("id:mute").Props.Pressed {
		t.Fatal("Space should turn the toggle off")
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Mute", Kind: "toggle", Actions: []string{"toggle", "setPressed"}, State: map[string]any{"pressed": false},
		}},
	})

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Mute", Action: "setPressed", Args: []any{true}}})
		if !res.OK || len(res.Changes) != 1 || res.Changes[0].After != true || res.Changes[0].Source != "agent" {
			t.Fatalf("setPressed: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Mute", Action: "setPressed", Args: []any{true}}}); !res.OK {
			t.Fatalf("setPressed to the current state: %+v", res)
		}
		veto = true
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Mute", Action: "toggle"}}); res.OK {
			t.Fatal("canceled toggle reported OK")
		}
		veto = false
	})
	app.Settle()
	if !app.Find("id:mute").Props.Pressed {
		t.Fatal("agent change not rendered or canceled change applied")
	}
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if app.Enabled("id:mute") {
		t.Fatal("disabled toggle takes presses")
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Mute", Action: "toggle"}}); res.OK {
			t.Fatal("disabled toggle changed by agent")
		}
	})
	app.Settle()
	if !app.Find("id:mute").Props.Pressed {
		t.Fatal("disabled toggle changed")
	}
	want := []string{"on:triggerPress", "off:triggerPress", "on:imperative", "off:imperative"}
	if !slices.Equal(seen, want) {
		t.Fatalf("changes = %v, want %v", seen, want)
	}
}

func TestToggleGroupSingle(t *testing.T) {
	var (
		bridge  *agent.Bridge
		changes []agent.Change
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) { changes = append(changes, c) })
		return toggle.Group{
			DefaultValue: []string{"center"},
			View: core.View{TestID: "align", Label: "Alignment", Style: core.Style{Direction: core.Row}, Children: []core.Node{
				item("left", "Left", false),
				item("center", "Center", false),
				item("justify", "Justify", true),
				item("right", "Right", false),
			}},
		}
	}, contract.Desktop)

	if r := app.Find("id:align").Props.Role; r != core.RoleGroup {
		t.Fatalf("group role = %v", r)
	}
	if !app.Find("id:center").Props.Pressed || app.Find("id:left").Props.Pressed {
		t.Fatal("default item not pressed")
	}
	if !app.Find("id:center").Props.Focusable || app.Find("id:left").Props.Focusable {
		t.Fatal("the pressed item should be the only Tab stop")
	}

	opts := contract.PatternOptions{
		Items:    []string{"id:left", "id:center", "id:justify", "id:right"},
		Disabled: []string{"id:justify"},
	}
	contract.CheckRTL(t, app, opts)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Alignment"},
		Components: []contract.ComponentCheck{{
			Ref: "Alignment", Kind: "togglegroup", Actions: []string{"setValue"},
			Items: []string{"left", "center", "justify", "right"},
			State: map[string]any{"value": []string{"center"}, "multiple": false},
		}},
	})

	app.Focus("id:center")
	app.Key("right")
	contract.CheckFocus(t, app, "id:right")
	if !app.Find("id:center").Props.Pressed || app.Find("id:right").Props.Pressed {
		t.Fatal("arrow keys must move the focus without pressing, skipping the disabled item")
	}
	app.Key("right")
	contract.CheckFocus(t, app, "id:left")
	app.Key("end")
	contract.CheckFocus(t, app, "id:right")
	app.Key("home")
	contract.CheckFocus(t, app, "id:left")
	app.Key("enter")
	if !app.Find("id:left").Props.Pressed || app.Find("id:center").Props.Pressed {
		t.Fatal("pressing an item must release the pressed one")
	}
	app.Press("id:left")
	if !app.Find("id:left").Props.Pressed {
		t.Fatal("without Deselectable pressing the pressed item must keep it")
	}
	if app.Enabled("id:justify") {
		t.Fatal("disabled item takes presses")
	}

	app.Post(func() {
		changes = nil
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Alignment", Action: "setValue", Args: []any{"Right"}}})
		if !res.OK || len(changes) != 1 || changes[0].Source != "agent" {
			t.Fatalf("setValue: %+v %+v", res, changes)
		}
		for _, args := range [][]any{{"left", "right"}, {"justify"}, {"up"}} {
			if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Alignment", Action: "setValue", Args: args}}); res.OK {
				t.Fatalf("setValue %v should fail", args)
			}
		}
	})
	app.Settle()
	if !app.Find("id:right").Props.Pressed {
		t.Fatal("agent change not rendered")
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Alignment", Action: "setValue"}}); res.OK {
			t.Fatalf("setValue without values must keep one item pressed: %+v", res)
		}
	})
	app.Settle()
	if !app.Find("id:right").Props.Pressed {
		t.Fatal("a refused clear must keep the item")
	}
}

func TestToggleGroupMultipleControlledVertical(t *testing.T) {
	var (
		bridge   *agent.Bridge
		value    *core.Signal[[]string]
		disabled *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		value = core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
		disabled = core.NewSignal(cx, false)
		return toggle.Group{
			Multiple:      true,
			Orientation:   primitive.Vertical,
			Value:         value.Get,
			OnValueChange: func(next []string, _ *primitive.Details) { value.Set(next) },
			View: core.View{Label: "Format", Disabled: disabled.Get, Children: []core.Node{
				item("bold", "Bold", false),
				item("italic", "Italic", false),
				item("under", "Underline", false),
			}},
		}
	}, contract.Desktop)

	app.Focus("id:bold")
	contract.CheckFocus(t, app, "id:bold")
	app.Key("right")
	contract.CheckFocus(t, app, "id:bold")
	app.Key("down")
	contract.CheckFocus(t, app, "id:italic")
	app.Press("id:under")
	app.Press("id:bold")
	if got := value.GetUntracked(); !slices.Equal(got, []string{"bold", "under"}) {
		t.Fatalf("value = %v, want item order", got)
	}
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Format", Action: "setValue", Args: []any{[]any{"Underline", "italic"}}}})
		if !res.OK {
			t.Fatalf("setValue: %+v", res)
		}
	})
	app.Settle()
	if got := value.GetUntracked(); !slices.Equal(got, []string{"italic", "under"}) {
		t.Fatalf("value = %v", got)
	}
	if !app.Find("id:italic").Props.Pressed || app.Find("id:bold").Props.Pressed {
		t.Fatal("controlled value not rendered")
	}
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if app.Enabled("id:bold") || app.Enabled("id:under") {
		t.Fatal("disabled group must disable its items")
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Format", Action: "setValue", Args: []any{"bold"}}}); res.OK {
			t.Fatal("disabled group changed by agent")
		}
	})
}

func TestToggleContract(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			toggle.Root{View: core.View{TestID: "mute", Label: "Mute", Children: []core.Node{core.Text{Content: "Mute"}}}},
			toggle.Group{
				DefaultValue: []string{"center"},
				View: core.View{TestID: "align", Label: "Alignment", Style: core.Style{Direction: core.Row}, Children: []core.Node{
					item("left", "Left", false),
					item("center", "Center", false),
					item("justify", "Justify", true),
					item("right", "Right", false),
				}},
			},
		}}
	}, contract.Desktop)

	contract.CheckPattern(t, app, contract.PatternToggleButton, contract.PatternOptions{Selector: "id:mute"})
	opts := contract.PatternOptions{
		Selector: "id:align",
		Items:    []string{"id:left", "id:center", "id:justify", "id:right"},
		Disabled: []string{"id:justify"},
	}
	contract.CheckPattern(t, app, contract.PatternToggleGroup, opts)
	contract.CheckRTL(t, app, opts)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Mute", "Alignment"},
		Components: []contract.ComponentCheck{
			{Ref: "Mute", Kind: "toggle", Actions: []string{"toggle", "setPressed"}, State: map[string]any{"pressed": true}},
			{Ref: "Alignment", Kind: "togglegroup", Actions: []string{"setValue"}, State: map[string]any{"value": []string{"right"}}},
		},
	})
}
