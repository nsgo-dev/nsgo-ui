package nsgoui_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestSelectOnTheSelectPackage(t *testing.T) {
	var (
		bridge  *agent.Bridge
		values  primitive.FormValues
		cleared int
		size    *core.Signal[string]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		size = core.NewSignal(cx, "m")
		return form.Root{OnSubmit: func(v primitive.FormValues, _ *primitive.Details) { values = v }, View: core.View{Label: "Order", Children: []core.Node{
			field.Root{Name: "size", Label: "Size", View: core.View{Children: []core.Node{
				field.Label{View: core.View{Children: []core.Node{core.Text{Content: "Size"}}}},
				nsgoui.Select[string]{TestID: "size", Value: size.Get, OnChange: size.Set, OnClear: func() { cleared++; size.Set("") },
					Options: []ui.Option[string]{{Value: "s", Label: "Small"}, {Value: "m", Label: "Medium"},
						{Value: "l", Label: "Large", Disabled: func() bool { return true }}, {Value: "xl", Label: "Extra large"}}},
			}}},
			form.Submit{View: core.View{TestID: "submit", Children: []core.Node{core.Text{Content: "Submit"}}}},
		}}}
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternSelect, contract.PatternOptions{
		Trigger: "id:size", Content: "role:listbox",
		Items:    []string{"label:Small", "label:Large", "label:Extra large"},
		Disabled: []string{"label:Large"},
	})
	if size.GetUntracked() != "xl" {
		t.Fatalf("the pattern's choice left %q", size.GetUntracked())
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Size"},
		Components: []contract.ComponentCheck{{
			Ref: "Size", Kind: "select", Actions: []string{"setValue", "toggle", "clear", "open", "close", "setOpen"},
			State: map[string]any{"value": "xl"},
		}},
	})
	log := contract.Changes(app, bridge)
	act := func(steps ...agent.Step) agent.ActResult {
		var res agent.ActResult
		app.Post(func() { res = bridge.Act(context.Background(), steps) })
		app.Settle()
		return res
	}
	if res := act(agent.Step{Ref: "Size", Action: "setValue", Args: []any{"Small"}}); !res.OK || size.GetUntracked() != "s" {
		t.Fatalf("setValue: %+v", res)
	}
	log.Expect(t, contract.ChangeCheck{Label: "Size", Key: "value", After: "s", Reason: "imperative", Source: "agent"})
	if res := act(agent.Step{Ref: "Size", Action: "setValue", Args: []any{"Large"}}); res.OK {
		t.Fatal("an agent chose a disabled option")
	}
	// Letters on the closed trigger choose.
	app.Focus("id:size")
	app.Key("m")
	if size.GetUntracked() != "m" {
		t.Fatalf("typeahead left %q", size.GetUntracked())
	}
	app.Press("id:submit")
	if values.String("size") != "m" {
		t.Fatalf("submitted %+v", values)
	}
	if res := act(agent.Step{Ref: "Size", Action: "clear"}); !res.OK || cleared != 1 {
		t.Fatalf("clear: %+v %d", res, cleared)
	}
}

func TestSelectWithoutOnClearKeepsItsValue(t *testing.T) {
	var bridge *agent.Bridge
	var chosen []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		v := core.NewSignal(cx, "a")
		return nsgoui.Select[string]{Label: "Letter", TestID: "letter", Value: v.Get,
			OnChange: func(s string) { chosen = append(chosen, s); v.Set(s) },
			Options:  []ui.Option[string]{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}}
	}, contract.Desktop)
	app.Press("id:letter")
	app.Press("id:letter-1")
	if !slices.Equal(chosen, []string{"b"}) {
		t.Fatalf("chosen %v", chosen)
	}
	var res agent.ActResult
	app.Post(func() { res = bridge.Act(context.Background(), []agent.Step{{Ref: "Letter", Action: "clear"}}) })
	app.Settle()
	if res.OK {
		t.Fatal("clearing a select without OnClear succeeded")
	}
}
