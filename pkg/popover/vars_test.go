package popover_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPopoverContentVarsAndStates(t *testing.T) {
	var (
		probe        *contract.DataProbe
		anchor, room func() float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			popover.Root{Label: "Info", Children: []core.Node{
				popover.Trigger{View: probe.Bind(core.View{TestID: "trigger", Style: core.Style{Width: core.Pt(120), Height: core.Pt(30)}})},
				popover.Content{View: probe.Bind(core.View{TestID: "panel", Style: core.Style{Width: core.Pt(100), Height: core.Pt(50)}, Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						anchor, room = primitive.Var(cx, "anchor-width"), primitive.Var(cx, "available-height")
						return nil
					}),
				}})},
			}},
		}}
	}, contract.Desktop)
	app.Press("id:trigger")
	app.Settle()
	probe.CheckData(t, app, "id:trigger", []string{"popup-open"})
	probe.CheckData(t, app, "id:panel", []string{"open", "side=bottom", "align=center"}, "closed")
	if anchor == nil || anchor() != 120 || room() <= 0 {
		t.Fatalf("anchor-width = %v, available-height = %v", anchor(), room())
	}
}
