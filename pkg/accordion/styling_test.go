package accordion_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/accordion"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestAccordionSlotsStatesAndVars(t *testing.T) {
	var (
		probe         *contract.DataProbe
		height, width func() float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		item := func(value string, disabled bool) core.Node {
			return accordion.Item{Value: value, View: probe.Bind(core.View{TestID: "i-" + value, Disabled: func() bool { return disabled }, Children: []core.Node{
				accordion.Header{View: probe.Bind(core.View{TestID: "h-" + value, Children: []core.Node{
					accordion.Trigger{View: probe.Bind(core.View{TestID: "t-" + value, Label: value, Children: text(value)})},
				}})},
				accordion.Content{View: probe.Bind(core.View{TestID: "c-" + value, Children: []core.Node{
					core.View{Style: core.Style{Height: core.Pt(48)}},
					core.Func(func(cx *core.Scope) core.Node {
						if value == "a" {
							height, width = primitive.Var(cx, "accordion-panel-height"), primitive.Var(cx, "accordion-panel-width")
						}
						return nil
					}),
				}})},
			}})}
		}
		return accordion.Root{View: probe.Bind(core.View{TestID: "root", Label: "FAQ", Style: core.Style{Width: core.Pt(200)},
			Children: []core.Node{item("a", false), item("b", true)}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=accordion"}, "disabled")
	probe.CheckData(t, app, "id:i-a", []string{"slot=accordion-item", "closed"}, "open", "disabled")
	probe.CheckData(t, app, "id:h-a", []string{"slot=accordion-header", "closed"}, "open")
	probe.CheckData(t, app, "id:t-a", []string{"slot=accordion-trigger", "closed"}, "open", "disabled")
	probe.CheckData(t, app, "id:i-b", []string{"disabled"})
	probe.CheckData(t, app, "id:h-b", []string{"disabled"})
	probe.CheckData(t, app, "id:t-b", []string{"disabled"})

	app.Press("id:t-a")
	probe.CheckData(t, app, "id:i-a", []string{"open"}, "closed")
	probe.CheckData(t, app, "id:h-a", []string{"open"}, "closed")
	probe.CheckData(t, app, "id:t-a", []string{"open"}, "closed")
	probe.CheckData(t, app, "id:c-a", []string{"slot=accordion-content", "open"}, "closed", "disabled")

	if height == nil || width == nil {
		t.Fatal("the Item provides no accordion-panel variables")
	}
	if got := height(); got != 48 || width() != 200 {
		t.Fatalf("accordion-panel-height = %v, -width = %v; want 48 and 200", got, width())
	}
}
