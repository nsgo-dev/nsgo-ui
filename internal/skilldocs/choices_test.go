package skilldocs

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/checkbox"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/rating"
	"github.com/nsgo-dev/nsgo-ui/pkg/slider"
	switchctl "github.com/nsgo-dev/nsgo-ui/pkg/switch"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var (
	ordered   form.Values
	orderForm = form.NewController()
)

// Order is a form of headless choice controls: toppings with a select-all
// checkbox, a switch, a price range whose thumbs stay 10 apart and a
// half-star score whose stars fill by rating-fill.
func Order(cx *core.Scope) core.Node {
	star := func(i int) core.Node {
		return rating.Item{Index: i, View: core.View{TestID: "star", Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
			fill := primitive.Var(cx, "rating-fill")
			return core.Text{ContentFunc: func() string { return []string{"☆", "⯪", "★"}[int(fill()*2)] }}
		})}}}
	}
	return form.Root{
		Controller: orderForm,
		OnSubmit:   func(v form.Values, _ *primitive.Details) { ordered = v },
		View: core.View{Label: "Order", Children: []core.Node{
			checkbox.Group{Name: "toppings", View: core.View{Label: "Toppings", Children: []core.Node{
				checkbox.Root{Parent: true, View: core.View{TestID: "all", Label: "All toppings", Children: text("All")}},
				checkbox.Root{Value: "cheese", View: core.View{Label: "Cheese", Children: []core.Node{
					checkbox.Indicator{View: core.View{Class: "data-indeterminate:opacity-50", Children: text("✓")}},
				}}},
				checkbox.Root{Value: "olives", View: core.View{Label: "Olives"}},
			}}},
			switchctl.Root{Name: "gift", View: core.View{Label: "Gift wrap", Class: "data-checked:opacity-100 opacity-50",
				Children: []core.Node{switchctl.Thumb{}}}},
			slider.Root{Name: "price", DefaultValue: []float64{20, 80}, MinStepsBetweenThumbs: 10, LargeStep: 10,
				View: core.View{Label: "Price", Children: []core.Node{
					slider.Value{},
					slider.Control{View: core.View{Style: core.Style{Width: core.Pt(200), Height: core.Pt(20)}, Children: []core.Node{
						slider.Track{View: core.View{Style: core.Style{Position: core.Relative, FlexGrow: 1}, Children: []core.Node{
							slider.Indicator{},
							slider.Thumb{Index: 0, View: core.View{TestID: "min", Class: "size-3 data-dragging:scale-125"}},
							slider.Thumb{Index: 1, View: core.View{TestID: "max", Class: "size-3"}},
						}}},
					}}},
				}}},
			rating.Root{Name: "score", AllowHalf: true, Deselectable: true, View: core.View{Label: "Score",
				Style: core.Style{Direction: core.Row}, Children: []core.Node{star(1), star(2), star(3), star(4), star(5)}}},
		}},
	}
}

func TestOrderChoices(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Order(cx)
	}, contract.Desktop)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Toppings", Kind: "checkboxgroup"}, {Ref: "Gift wrap", Kind: "switch"},
			{Ref: "Price", Kind: "slider"}, {Ref: "Score", Kind: "rating"},
		},
	})
	contract.CheckPattern(t, app, contract.PatternMultiThumbSlider, contract.PatternOptions{Items: []string{"id:min", "id:max"}})
	app.Press("id:all")
	app.Post(func() { orderForm.Submit() })
	app.Settle()
	if got := ordered.All("toppings"); len(got) != 2 {
		t.Fatalf("toppings %v", got)
	}
}
