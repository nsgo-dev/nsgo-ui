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

func TestSelectSearchQueryPlacementPopupStyleAndShrinkingOptions(t *testing.T) {
	// 1. Uncontrolled DefaultQuery + OnQueryChange resets to DefaultQuery on reopen.
	var seenQueries []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v := core.NewSignal(cx, "")
		return core.View{Children: []core.Node{
			nsgoui.Select[string]{
				Label:         "Country",
				TestID:        "country",
				Value:         v.Get,
				OnChange:      v.Set,
				Searchable:    true,
				DefaultQuery:  "Al",
				OnQueryChange: func(q string) { seenQueries = append(seenQueries, q) },
				Options: []ui.Option[string]{
					{Value: "al", Label: "Albania"},
					{Value: "dz", Label: "Algeria"},
					{Value: "fr", Label: "France"},
				},
			},
		}}
	}, contract.Desktop)

	app.Press("id:country")
	if !app.Exists("id:country-0") || !app.Exists("id:country-1") || app.Exists("id:country-2") {
		t.Fatalf("DefaultQuery did not filter options on open\n%s", app.Dump())
	}
	app.Clear("label:Search")
	app.Type("label:Search", "Fran")
	if !app.Exists("id:country-2") || app.Exists("id:country-0") {
		t.Fatalf("typing query did not filter to France\n%s", app.Dump())
	}
	if len(seenQueries) == 0 || seenQueries[len(seenQueries)-1] != "Fran" {
		t.Fatalf("OnQueryChange = %v, want last \"Fran\"", seenQueries)
	}
	app.Key("escape")
	app.Press("id:country")
	if got := app.Find("label:Search").Text; got != "Al" {
		t.Fatalf("reopening did not reset query to DefaultQuery: got %q", got)
	}

	// 2. Controlled Query + Placement + Align + PopupStyle.
	var querySig *core.Signal[string]
	var controlledEvents []string
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v := core.NewSignal(cx, "b")
		querySig = core.NewSignal(cx, "Be")
		return core.View{Style: core.Style{Width: core.Pt(500), Height: core.Pt(500)}, Children: []core.Node{
			core.View{Style: core.Style{Height: core.Pt(300)}},
			nsgoui.Select[string]{
				Label:      "City",
				TestID:     "city",
				Value:      v.Get,
				OnChange:   v.Set,
				Searchable: true,
				Query: func() *string {
					s := querySig.Get()
					return &s
				},
				OnQueryChange: func(q string) {
					controlledEvents = append(controlledEvents, q)
					querySig.Set(q)
				},
				Placement:  core.PlaceTop,
				Align:      core.AlignEnd,
				PopupStyle: core.Style{Width: core.Pt(260)},
				Options: []ui.Option[string]{
					{Value: "a", Label: "Athens"},
					{Value: "b", Label: "Berlin"},
					{Value: "c", Label: "Bern"},
				},
			},
		}}
	}, contract.Desktop)

	app.Press("id:city")
	if app.Exists("id:city-0") || !app.Exists("id:city-1") || !app.Exists("id:city-2") {
		t.Fatalf("controlled Query did not filter options\n%s", app.Dump())
	}
	windowBounds := func(v *nsgotest.View) core.Bounds {
		b := v.Frame
		for p := v.Parent; p != nil; p = p.Parent {
			b.Origin.X += p.Frame.Origin.X
			b.Origin.Y += p.Frame.Origin.Y
		}
		return b
	}
	trig := windowBounds(app.Find("id:city"))
	popup := windowBounds(app.Find("role:listbox").Parent.Parent)
	if popup.Size.Width != 260 {
		t.Fatalf("PopupStyle width = %v, want 260", popup.Size.Width)
	}
	// Placement: PlaceTop disables item-align and places popup above trigger.
	if popup.Origin.Y+popup.Size.Height > trig.Origin.Y+1 {
		t.Fatalf("PlaceTop popup bottom %v not above trigger top %v", popup.Origin.Y+popup.Size.Height, trig.Origin.Y)
	}
	app.Clear("label:Search")
	app.Type("label:Search", "Ath")
	if !app.Exists("id:city-0") || app.Exists("id:city-1") {
		t.Fatalf("controlled OnQueryChange did not update filter\n%s", app.Dump())
	}
	if len(controlledEvents) == 0 || controlledEvents[len(controlledEvents)-1] != "Ath" {
		t.Fatalf("controlledEvents = %v", controlledEvents)
	}

	// 3. Shrinking OptionsFunc does not panic when selected index exceeds new length.
	var optsSig *core.Signal[[]ui.Option[string]]
	var valSig *core.Signal[string]
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		optsSig = core.NewSignalFunc(cx, []ui.Option[string]{
			{Value: "one", Label: "One"},
			{Value: "two", Label: "Two"},
			{Value: "three", Label: "Three"},
		}, func(_, _ []ui.Option[string]) bool { return false })
		valSig = core.NewSignal(cx, "three")
		return nsgoui.Select[string]{
			Label:       "Item",
			TestID:      "item",
			Placeholder: "Pick one",
			Value:       valSig.Get,
			OnChange:    valSig.Set,
			OptionsFunc: optsSig.Get,
		}
	}, contract.Desktop)

	app.Post(func() {
		optsSig.Set([]ui.Option[string]{{Value: "one", Label: "One"}})
	})
	app.Settle()
	if !app.Exists("text:Pick one") {
		t.Fatalf("shrinking OptionsFunc did not fall back to placeholder\n%s", app.Dump())
	}
}
