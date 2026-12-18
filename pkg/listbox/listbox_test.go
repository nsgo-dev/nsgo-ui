package listbox_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/listbox"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var fruits = []struct {
	id, label string
	disabled  bool
}{
	{"apple", "Apple", false},
	{"apricot", "Apricot", false},
	{"banana", "Banana", true},
	{"blueberry", "Blueberry", false},
	{"cherry", "Cherry", false},
}

func options() []core.Node {
	var out []core.Node
	for _, f := range fruits {
		disabled := f.disabled
		out = append(out, listbox.Option[string]{
			Value: f.id,
			View: core.View{
				Label:    f.label,
				Disabled: func() bool { return disabled },
				TestID:   "opt-" + f.id,
				Children: []core.Node{core.Text{Content: f.label}},
			},
		})
	}
	return out
}

var fruitOptions = contract.PatternOptions{
	Selector: "id:list",
	Items:    []string{"id:opt-apple", "id:opt-apricot", "id:opt-banana", "id:opt-blueberry", "id:opt-cherry"},
	Disabled: []string{"id:opt-banana"},
}

func TestSingleSelectionKeyboardAndTypeahead(t *testing.T) {
	var (
		value   *core.Signal[[]string]
		reasons []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignalFunc(cx, []string{"apricot"}, slices.Equal[[]string])
		return listbox.Root[string]{
			Value: value.Get,
			OnValueChange: func(v []string, d *primitive.Details) {
				reasons = append(reasons, d.Reason.String())
				value.Set(v)
			},
			View: core.View{Label: "Fruit", TestID: "list", Children: options()},
		}
	}, contract.Desktop)

	list := app.Find("id:list")
	if list.Props.Role != core.RoleListbox || list.Props.Label != "Fruit" {
		t.Fatalf("root props = %+v", list.Props)
	}
	if el := app.Find("id:opt-apricot"); el.Props.Role != core.RoleOption || !el.Props.Selected {
		t.Fatalf("apricot props = %+v", el.Props)
	}

	app.Key("tab")
	contract.CheckFocus(t, app, "id:opt-apricot")
	app.Key("down")
	contract.CheckFocus(t, app, "id:opt-blueberry")
	if !slices.Equal(value.Get(), []string{"blueberry"}) {
		t.Fatalf("selection should follow focus past the disabled option: %v", value.Get())
	}
	app.Key("end")
	contract.CheckFocus(t, app, "id:opt-cherry")
	app.Key("down")
	contract.CheckFocus(t, app, "id:opt-cherry")
	app.Key("home")
	contract.CheckFocus(t, app, "id:opt-apple")

	app.Key("b")
	contract.CheckFocus(t, app, "id:opt-blueberry")
	if !slices.Equal(value.Get(), []string{"blueberry"}) {
		t.Fatalf("typeahead select = %v", value.Get())
	}

	if !app.Find("id:opt-banana").Props.Disabled {
		t.Fatal("banana should be disabled")
	}
	app.Press("id:opt-cherry")
	if !slices.Equal(value.Get(), []string{"cherry"}) || app.Find("id:opt-blueberry").Props.Selected {
		t.Fatalf("press select = %v", value.Get())
	}
	for _, r := range reasons {
		if r != "listNavigation" && r != "select" && r != "itemPress" {
			t.Fatalf("reasons = %v", reasons)
		}
	}
}

func TestMultipleSelectionToggleRangeAndCancel(t *testing.T) {
	var (
		got  []string
		veto bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return listbox.Root[string]{
			Multiple: true,
			OnValueChange: func(v []string, d *primitive.Details) {
				if veto {
					d.Cancel()
					return
				}
				got = v
			},
			View: core.View{Label: "Fruit", TestID: "list", Children: options()},
		}
	}, contract.Desktop)

	if !app.Find("id:list").Props.MultiSelectable {
		t.Fatal("multiple listbox should be MultiSelectable")
	}
	app.Key("tab")
	contract.CheckFocus(t, app, "id:opt-apple")
	app.Key("down")
	contract.CheckFocus(t, app, "id:opt-apricot")
	if len(got) != 0 {
		t.Fatalf("focus should not select in multiple mode: %v", got)
	}
	app.Key("space")
	if !slices.Equal(got, []string{"apricot"}) {
		t.Fatalf("space toggle = %v", got)
	}
	app.Key("shift+down")
	contract.CheckFocus(t, app, "id:opt-blueberry")
	if !slices.Equal(got, []string{"apricot", "blueberry"}) {
		t.Fatalf("shift+down range = %v", got)
	}
	app.Key("shift+end")
	if !slices.Equal(got, []string{"apricot", "blueberry", "cherry"}) {
		t.Fatalf("shift+end range = %v", got)
	}
	app.Key("mod+a")
	if !slices.Equal(got, []string{"apple", "apricot", "blueberry", "cherry"}) {
		t.Fatalf("select all = %v", got)
	}
	app.Key("mod+a")
	if len(got) != 0 {
		t.Fatalf("mod+a again should clear: %v", got)
	}
	app.Key("mod+a")
	app.Press("id:opt-apple")
	if !slices.Equal(got, []string{"apricot", "blueberry", "cherry"}) {
		t.Fatalf("press toggle off = %v", got)
	}

	veto = true
	app.Press("id:opt-apple")
	veto = false
	if app.Find("id:opt-apple").Props.Selected {
		t.Fatal("canceled toggle applied")
	}
	app.Press("id:opt-apple")
	if !slices.Equal(got, []string{"apricot", "blueberry", "cherry", "apple"}) {
		t.Fatalf("toggle after cancel = %v", got)
	}
}

func TestDisabledRootBlocksSelection(t *testing.T) {
	var changed bool
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return listbox.Root[string]{
			OnValueChange: func([]string, *primitive.Details) { changed = true },
			View:          core.View{Label: "Fruit", Disabled: func() bool { return true }, Children: options()},
		}
	}, contract.Desktop)
	for _, f := range fruits {
		if !app.Find("id:opt-" + f.id).Props.Disabled {
			t.Fatalf("opt-%s should be disabled with its listbox", f.id)
		}
	}
	app.Key("tab")
	app.Key("down")
	if changed {
		t.Fatal("disabled listbox changed")
	}
}

func TestAgentItemsQueryAndActions(t *testing.T) {
	var (
		bridge *agent.Bridge
		value  []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return listbox.Root[string]{
			Multiple:      true,
			DefaultValue:  []string{"apple"},
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			View:          core.View{Label: "Fruit", Children: options()},
		}
	}, contract.Desktop)

	app.Post(func() {
		c := bridge.Snapshot()[0]
		if !c.Items[2].Disabled || !slices.Equal(c.State["value"].([]string), []string{"apple"}) || c.State["multiple"] != true {
			t.Fatalf("component = %+v", c)
		}

		q := bridge.Query(agent.QueryParams{Within: "Fruit", Text: "ap", Limit: 1})
		if len(q.Items) != 1 || q.Items[0].Value != "apple" || q.More != 1 {
			t.Fatalf("query = %+v", q)
		}
		q = bridge.Query(agent.QueryParams{Within: "Fruit", Text: "ap", From: 1})
		if len(q.Items) != 1 || q.Items[0].Value != "apricot" || q.More != 0 {
			t.Fatalf("query page 2 = %+v", q)
		}

		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "setValue", Args: []any{"Cherry", "blueberry"}}})
		if !res.OK || !slices.Equal(value, []string{"cherry", "blueberry"}) || len(res.Changes) != 1 ||
			res.Changes[0].Source != "agent" || res.Changes[0].Reason != "imperative" {
			t.Fatalf("setValue: %+v value=%v", res, value)
		}
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "toggle", Args: []any{"cherry"}}})
		if !res.OK || !slices.Equal(value, []string{"blueberry"}) {
			t.Fatalf("toggle: %+v value=%v", res, value)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "toggle", Args: []any{"banana"}}}); res.OK {
			t.Fatal("disabled option accepted")
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "setValue", Args: []any{"kiwi"}}}); res.OK {
			t.Fatal("unknown option accepted")
		}
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "clear"}})
		if !res.OK || len(value) != 0 {
			t.Fatalf("clear: %+v value=%v", res, value)
		}
	})
	app.Settle()
	if app.Find("id:opt-blueberry").Props.Selected {
		t.Fatal("cleared option still selected")
	}
}

func TestAgentSingleSetValue(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return listbox.Root[string]{View: core.View{Label: "Fruit", Children: options()}}
	}, contract.Desktop)
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "setValue", Args: []any{"apple", "cherry"}}}); res.OK {
			t.Fatal("single listbox accepted two values")
		}
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "setValue", Args: []any{"Apricot"}}})
		if !res.OK || bridge.Snapshot()[0].State["value"] != "apricot" {
			t.Fatalf("setValue: %+v", res)
		}
	})
	app.Settle()
	if !app.Find("id:opt-apricot").Props.Selected {
		t.Fatal("agent selection not rendered")
	}
}

func TestPatternAndAgentReady(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			listbox.Root[string]{View: core.View{TestID: "list", Label: "Fruit", Children: options()}},
			agent.Confirm{Message: "Change the plan?", Children: []core.Node{
				listbox.Root[string]{View: core.View{Label: "Plan", Children: []core.Node{
					listbox.Option[string]{Value: "free", View: core.View{Label: "Free", Children: []core.Node{core.Text{Content: "Free"}}}},
				}}},
			}},
		}}
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternListbox, fruitOptions)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Fruit", "Plan"},
		Components: []contract.ComponentCheck{{
			Ref: "Fruit", Kind: "listbox", State: map[string]any{"value": "apple", "multiple": false},
			Actions: []string{"clear", "setValue", "toggle"},
			Items:   []string{"apple", "apricot", "banana", "blueberry", "cherry"},
		}},
		ConfirmSteps: []agent.Step{{Ref: "Plan", Action: "setValue", Args: []any{"free"}}},
	})
}
