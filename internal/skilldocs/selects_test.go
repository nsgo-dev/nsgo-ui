package skilldocs

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/autocomplete"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	selectctl "github.com/nsgo-dev/nsgo-ui/pkg/select"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var (
	picked   form.Values
	tripForm = form.NewController()
)

// Trip is a form with a select of one fruit, a select of several
// toppings and an autocomplete of a city typed freely.
func Trip(cx *core.Scope) core.Node {
	row := func(cx *core.Scope) core.Node {
		it := core.Untracked(cx, selectctl.ItemOf[string](cx))
		return selectctl.Item{View: core.View{TestID: it.Value, Class: "data-highlighted:bg-blue-500", Children: []core.Node{
			selectctl.ItemText{},
			selectctl.ItemIndicator{View: core.View{Children: text("✓")}},
		}}}
	}
	return form.Root{
		Controller: tripForm,
		OnSubmit:   func(v form.Values, _ *primitive.Details) { picked = v },
		View: core.View{Label: "Trip", Children: []core.Node{
			selectctl.Root[string]{Name: "fruit", Items: []selectctl.Option[string]{
				{Value: "apple", Label: "Apple", Group: "Pome"}, {Value: "plum", Label: "Plum", Group: "Stone"},
			}, View: core.View{Label: "Fruit", Children: []core.Node{
				selectctl.Trigger{View: core.View{TestID: "fruit", Class: "data-placeholder:opacity-50", Children: []core.Node{
					selectctl.Value{Placeholder: "Pick a fruit"},
					selectctl.ValueIcon{View: core.View{Class: "data-popup-open:rotate-180", Children: text("▾")}},
				}}},
				selectctl.Content{View: core.View{TestID: "fruits", Children: []core.Node{
					selectctl.Input{View: core.Input{Placeholder: "Search"}},
					selectctl.List{Item: row},
					selectctl.Empty{View: core.View{Children: text("No fruit")}},
				}}},
			}}},
			selectctl.Root[string]{Name: "toppings", Multiple: true, Items: []selectctl.Option[string]{
				{Value: "cheese", Label: "Cheese"}, {Value: "olives", Label: "Olives"}, {Value: "basil", Label: "Basil"},
			}, View: core.View{Label: "Toppings", Children: []core.Node{
				selectctl.Trigger{View: core.View{TestID: "toppings", Children: []core.Node{
					selectctl.Value{Placeholder: "None", MaxLabels: 2},
				}}},
				selectctl.Content{View: core.View{Children: []core.Node{
					selectctl.SelectAll{View: core.View{TestID: "all", Children: text("All")}},
					selectctl.List{Item: row},
				}}},
			}}},
			autocomplete.Root{Name: "city", InlineComplete: true, Items: []autocomplete.Option{
				{Value: "Berlin"}, {Value: "Boston"}, {Value: "Lisbon"},
			}, View: core.View{Label: "City", Children: []core.Node{
				autocomplete.Input{View: core.Input{TestID: "city", Placeholder: "Type a city"}},
				autocomplete.Content{View: core.View{Children: []core.Node{
					autocomplete.List{},
					autocomplete.Empty{View: core.View{Children: text("Any city")}},
				}}},
			}}},
		}},
	}
}

func TestTripSelects(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Trip(cx)
	}, contract.Desktop)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Fruit", Kind: "select"}, {Ref: "Toppings", Kind: "select"}, {Ref: "City", Kind: "autocomplete"},
		},
	})
	contract.CheckPattern(t, app, contract.PatternSelect, contract.PatternOptions{
		Trigger: "id:fruit", Content: "id:fruits", Items: []string{"id:apple", "id:plum"}})
	app.Press("id:toppings")
	app.Press("id:all")
	app.Key("escape")
	app.Type("id:city", "l")
	app.Key("end")
	app.Post(func() { tripForm.Submit() })
	app.Settle()
	if picked.String("fruit") != "plum" || len(picked.All("toppings")) != 3 || picked.String("city") != "lisbon" {
		t.Fatalf("picked %+v", picked)
	}
}
