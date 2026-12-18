package collapsible_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/collapsible"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCollapsibleSlotsStatesAndVars(t *testing.T) {
	var (
		probe         *contract.DataProbe
		disabled      *core.Signal[bool]
		height, width func() float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		disabled = core.NewSignal(cx, false)
		return collapsible.Root{View: probe.Bind(core.View{TestID: "root", Label: "More", Disabled: disabled.Get, Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{
			collapsible.Trigger{View: probe.Bind(core.View{TestID: "trigger", Children: []core.Node{core.Text{Content: "More"}}})},
			collapsible.Content{View: probe.Bind(core.View{TestID: "content", Children: []core.Node{
				core.View{Style: core.Style{Height: core.Pt(30)}},
			}})},
			core.Func(func(cx *core.Scope) core.Node {
				height, width = primitive.Var(cx, "collapsible-panel-height"), primitive.Var(cx, "collapsible-panel-width")
				return nil
			}),
		}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=collapsible", "closed"}, "open", "disabled")
	probe.CheckData(t, app, "id:trigger", []string{"slot=collapsible-trigger", "closed"}, "open", "disabled")

	app.Press("id:trigger")
	probe.CheckData(t, app, "id:root", []string{"open"}, "closed")
	probe.CheckData(t, app, "id:trigger", []string{"open"}, "closed")
	probe.CheckData(t, app, "id:content", []string{"slot=collapsible-content", "open"}, "closed")

	if height == nil || width == nil {
		t.Fatal("the Root provides no collapsible-panel variables")
	}
	if got := height(); got != 30 || width() != 200 {
		t.Fatalf("collapsible-panel-height = %v, -width = %v; want 30 and 200", got, width())
	}

	app.Post(func() { disabled.Set(true) })
	app.Settle()
	probe.CheckData(t, app, "id:root", []string{"disabled"})
	probe.CheckData(t, app, "id:trigger", []string{"disabled"})
	probe.CheckData(t, app, "id:content", []string{"disabled"})
}
