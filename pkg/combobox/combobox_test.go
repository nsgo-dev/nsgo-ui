package combobox_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/combobox"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var fruits = []combobox.Item[string]{
	{Value: "apple", Label: "Apple"},
	{Value: "apricot", Label: "Apricot"},
	{Value: "banana", Label: "Banana", Disabled: true},
	{Value: "blueberry", Label: "Blueberry"},
	{Value: "cherry", Label: "Cherry"},
}

func parts() []core.Node {
	return []core.Node{
		combobox.Input{View: core.Input{TestID: "input"}},
		combobox.Trigger{View: core.View{TestID: "trigger", Label: "Show fruits", Children: []core.Node{core.Text{Content: "▾"}}}},
		combobox.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
			combobox.Empty{View: core.View{TestID: "empty", Children: []core.Node{core.Text{Content: "No fruit"}}}},
			combobox.List[string]{
				View: core.View{TestID: "list"},
				Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
					it := item()
					return combobox.Option[string]{Value: it.Value, View: core.View{
						TestID:   "opt-" + it.Value,
						Children: []core.Node{core.Text{Content: it.Label}},
					}}
				},
			},
		}}},
	}
}

func shown(app *nsgotest.App) []string {
	var out []string
	for _, f := range fruits {
		if app.Exists("id:opt-" + f.Value) {
			out = append(out, f.Value)
		}
	}
	return out
}

func TestSingleFilterKeyboardSelectAndDismiss(t *testing.T) {
	var (
		value   []string
		opens   []string
		inputs  []string
		bridge  *agent.Bridge
		openSig *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		openSig = core.NewSignal(cx, false)
		return combobox.Root[string]{
			Items:         fruits,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			Open:          openSig.Get,
			OnOpenChange: func(open bool, d *primitive.Details) {
				opens = append(opens, d.Reason.String())
				openSig.Set(open)
			},
			OnInputValueChange: func(text string, d *primitive.Details) {
				inputs = append(inputs, text+":"+d.Reason.String())
			},
			View: core.View{Label: "Fruit", TestID: "root", Children: parts()},
		}
	}, contract.Desktop)

	in := app.Find("id:input")
	if in.Props.Role != core.RoleCombobox || in.Props.Label != "Fruit" {
		t.Fatalf("input props = %+v", in.Props)
	}
	if app.Exists("id:content") {
		t.Fatal("content mounted while closed")
	}

	app.Type("id:input", "ap")
	if !openSig.Get() || !slices.Equal(shown(app), []string{"apple", "apricot"}) {
		t.Fatalf("typing should open and filter: open=%v shown=%v", openSig.Get(), shown(app))
	}
	if app.Find("id:list").Props.Role != core.RoleListbox {
		t.Fatal("list role")
	}
	app.Key("enter")
	if len(value) != 0 || !openSig.Get() {
		t.Fatalf("enter without a highlight should select nothing: %v", value)
	}
	// Down highlights the first match and stops at the last one.
	app.Key("down")
	app.Key("down")
	app.Key("down")
	app.Key("enter")
	if !slices.Equal(value, []string{"apricot"}) || openSig.Get() || app.Find("id:input").Text != "Apricot" {
		t.Fatalf("enter: value=%v open=%v text=%q", value, openSig.Get(), app.Find("id:input").Text)
	}
	if !app.Find("id:input").Focused {
		t.Fatal("focus should stay in the input")
	}

	// Reopening shows every item with the selection highlighted; Down skips
	// the disabled banana.
	app.Key("down")
	if !openSig.Get() || len(shown(app)) != len(fruits) {
		t.Fatalf("reopen: open=%v shown=%v", openSig.Get(), shown(app))
	}
	app.Key("down")
	app.Key("enter")
	if !slices.Equal(value, []string{"blueberry"}) {
		t.Fatalf("down from the selection: %v", value)
	}
	app.Key("up")
	app.Key("escape")
	if openSig.Get() || app.Exists("id:content") {
		t.Fatal("escape should close the popup")
	}

	app.Press("id:trigger")
	if !openSig.Get() {
		t.Fatal("trigger should open")
	}
	if !app.Find("id:opt-banana").Props.Disabled {
		t.Fatal("banana should be disabled")
	}
	app.Press("id:opt-cherry")
	if !slices.Equal(value, []string{"cherry"}) || openSig.Get() || app.Find("id:input").Text != "Cherry" {
		t.Fatalf("press: value=%v open=%v", value, openSig.Get())
	}

	app.Clear("id:input")
	app.Type("id:input", "zz")
	if !app.Exists("id:empty") || len(shown(app)) != 0 {
		t.Fatalf("no match should show Empty: %v", shown(app))
	}
	app.Clear("id:input")
	if app.Exists("id:empty") {
		t.Fatal("empty shown with matches")
	}

	app.Post(func() {
		c := bridge.Snapshot()[0]
		if c.Component != "combobox" || c.State["value"] != "cherry" || c.State["open"] != true || c.State["inputValue"] != "" {
			t.Fatalf("snapshot = %+v", c)
		}
	})
	app.Settle()

	wantOpens := []string{"inputChange", "itemPress", "triggerPress", "itemPress", "triggerPress", "escapeKey", "triggerPress", "itemPress", "inputChange"}
	if !slices.Equal(opens, wantOpens) {
		t.Fatalf("open reasons = %v, want %v", opens, wantOpens)
	}
	if inputs[0] != "a:inputChange" || !slices.Contains(inputs, "Apricot:itemPress") {
		t.Fatalf("input changes = %v", inputs)
	}
}

func TestMultipleToggleKeepsOpenAndAutoHighlight(t *testing.T) {
	var value []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return combobox.Root[string]{
			Items:         fruits,
			Multiple:      true,
			AutoHighlight: true,
			KeepQuery:     true,
			Loop:          true,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			View:          core.View{Label: "Fruit", Children: parts()},
		}
	}, contract.Desktop)

	app.Type("id:input", "b")
	if !slices.Equal(shown(app), []string{"banana", "blueberry"}) {
		t.Fatalf("shown=%v", shown(app))
	}
	if !app.Find("id:list").Props.MultiSelectable {
		t.Fatal("multiple list should be MultiSelectable")
	}
	app.Key("enter")
	if !slices.Equal(value, []string{"blueberry"}) || !app.Exists("id:content") || app.Find("id:input").Text != "b" {
		t.Fatalf("auto highlight should skip the disabled banana and keep the popup open: value=%v", value)
	}
	app.Clear("id:input")
	app.Key("down")
	app.Key("down")
	app.Key("enter")
	if !slices.Equal(value, []string{"blueberry", "apple"}) {
		t.Fatalf("down should loop from cherry to apple: %v", value)
	}
	app.Press("id:opt-cherry")
	app.Press("id:opt-cherry")
	app.Press("id:opt-apple")
	if !slices.Equal(value, []string{"blueberry"}) || !app.Find("id:opt-blueberry").Props.Selected {
		t.Fatalf("toggle: value=%v", value)
	}
}

func TestControlledInputAndValue(t *testing.T) {
	var (
		text  *core.Signal[string]
		value *core.Signal[[]string]
		veto  bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		text = core.NewSignal(cx, "ch")
		value = core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
		return combobox.Root[string]{
			Items:       fruits,
			DefaultOpen: true,
			InputValue:  text.Get,
			OnInputValueChange: func(v string, d *primitive.Details) {
				text.Set(v)
			},
			Value: value.Get,
			OnValueChange: func(v []string, d *primitive.Details) {
				if veto {
					d.Cancel()
					return
				}
				value.Set(v)
			},
			View: core.View{Label: "Fruit", Children: parts()},
		}
	}, contract.Desktop)

	if app.Find("id:input").Text != "ch" || !slices.Equal(shown(app), []string{"cherry"}) {
		t.Fatalf("controlled text: %q shown=%v", app.Find("id:input").Text, shown(app))
	}
	app.Post(func() { text.Set("") })
	app.Settle()
	if len(shown(app)) != len(fruits) {
		t.Fatalf("clearing the text should show every item: %v", shown(app))
	}
	veto = true
	app.Press("id:opt-apple")
	if len(value.Get()) != 0 || app.Find("id:input").Text != "" || !app.Exists("id:content") {
		t.Fatalf("canceled select applied: value=%v", value.Get())
	}
	veto = false
	app.Post(func() { value.Set([]string{"apple"}) })
	app.Settle()
	if !app.Find("id:opt-apple").Props.Selected {
		t.Fatal("controlled value not rendered")
	}
}

func TestAgentQuerySetValueAndClear(t *testing.T) {
	var (
		bridge *agent.Bridge
		value  []string
		text   string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return combobox.Root[string]{
			Items:              fruits,
			OnValueChange:      func(v []string, _ *primitive.Details) { value = v },
			OnInputValueChange: func(v string, _ *primitive.Details) { text = v },
			View:               core.View{Label: "Fruit", Children: parts()},
		}
	}, contract.Desktop)

	app.Post(func() {
		q := bridge.Query(agent.QueryParams{Within: "Fruit", Text: "b", Limit: 1})
		if len(q.Items) != 1 || q.Items[0].Value != "banana" || !q.Items[0].Disabled || q.More != 1 {
			t.Fatalf("query = %+v", q)
		}
		q = bridge.Query(agent.QueryParams{Within: "Fruit", Text: "b", From: 1, Limit: 1})
		if len(q.Items) != 1 || q.Items[0].Value != "blueberry" || q.More != 0 {
			t.Fatalf("query page 2 = %+v", q)
		}

		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "setValue", Args: []any{"Blueberry"}}})
		if !res.OK || !slices.Equal(value, []string{"blueberry"}) || text != "Blueberry" {
			t.Fatalf("setValue: %+v value=%v text=%q", res, value, text)
		}
		var keys []string
		for _, ch := range res.Changes {
			keys = append(keys, ch.Key+":"+ch.Source)
		}
		if !slices.Equal(keys, []string{"value:agent", "inputValue:agent"}) {
			t.Fatalf("changes = %v", keys)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "setValue", Args: []any{"banana"}}}); res.OK {
			t.Fatal("disabled item accepted")
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "setValue", Args: []any{"kiwi"}}}); res.OK {
			t.Fatal("unknown item accepted")
		}
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "clear"}})
		if !res.OK || len(value) != 0 || text != "" {
			t.Fatalf("clear: %+v value=%v text=%q", res, value, text)
		}
	})
	app.Settle()
	if app.Find("id:input").Text != "" {
		t.Fatal("cleared text not rendered")
	}
}

func TestAgentMultipleSetValue(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return combobox.Root[string]{Items: fruits, Multiple: true, View: core.View{Label: "Fruit", Children: parts()}}
	}, contract.Desktop)
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Fruit", Action: "setValue", Args: []any{[]any{"apple", "Cherry"}}},
			{Ref: "Fruit", Action: "toggle", Args: []any{"apple"}},
		})
		if !res.OK || !slices.Equal(bridge.Snapshot()[0].State["value"].([]string), []string{"cherry"}) {
			t.Fatalf("multiple setValue/toggle: %+v", res)
		}
	})
	app.Settle()
}

func TestOutsidePressBlurAndDisabled(t *testing.T) {
	var (
		opens    []string
		disabled *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		// The button comes first so the popup below the combobox does not
		// cover it.
		return core.View{Children: []core.Node{
			core.View{TestID: "outside", Role: core.RoleButton, OnPress: func(core.PressEvent) {},
				Children: []core.Node{core.Text{Content: "Elsewhere"}}},
			combobox.Root[string]{
				Items:        fruits,
				OnOpenChange: func(open bool, d *primitive.Details) { opens = append(opens, d.Reason.String()) },
				View:         core.View{Label: "Fruit", Disabled: disabled.Get, Children: parts()},
			},
		}}
	}, contract.Desktop)

	app.Type("id:input", "a")
	app.Press("id:outside")
	if app.Exists("id:content") {
		t.Fatal("outside press should close the popup")
	}
	app.Key("down")
	if !app.Exists("id:content") {
		t.Fatal("down should reopen")
	}
	app.Key("tab")
	app.Settle()
	if app.Exists("id:content") {
		t.Fatalf("moving the focus away should close the popup\n%s", app.Dump())
	}

	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if !app.Find("id:input").Props.Disabled || !app.Find("id:trigger").Props.Disabled {
		t.Fatal("parts should be disabled with the root")
	}
	if want := []string{"inputChange", "outsidePress", "triggerPress", "focusOut"}; !slices.Equal(opens, want) {
		t.Fatalf("open reasons = %v, want %v", opens, want)
	}
}

func TestPatternAndAgentReady(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return agent.Confirm{Message: "Change the fruit?", Children: []core.Node{
			combobox.Root[string]{Items: fruits, View: core.View{Label: "Fruit", Children: parts()}},
		}}
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternCombobox, contract.PatternOptions{
		Trigger:  "id:input",
		Content:  "id:content",
		Items:    []string{"id:opt-apple", "id:opt-apricot", "id:opt-banana", "id:opt-blueberry", "id:opt-cherry"},
		Disabled: []string{"id:opt-banana"},
	})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Fruit"},
		Components: []contract.ComponentCheck{{
			Ref: "Fruit", Kind: "combobox", State: map[string]any{"value": "apple", "open": false},
			Actions: []string{"clear", "setValue", "toggle"},
			Items:   []string{"apple", "apricot", "banana", "blueberry", "cherry"},
		}},
		ConfirmSteps: []agent.Step{
			{Ref: "Fruit", Action: "setValue", Args: []any{"apple"}},
			{Ref: "Fruit", Action: "clear"},
		},
	})
}
