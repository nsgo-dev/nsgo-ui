package menu_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestControllerOpensMenuAndReturnsTheActivatedItem(t *testing.T) {
	ctl := menu.NewController()
	var (
		results []menu.Result
		reasons []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			menu.Root{Label: "Row", Controller: ctl,
				OnSelect: func(v string, d *primitive.Details) {
					reasons = append(reasons, v+":"+d.Reason.String()+":"+d.Source.String())
				},
				Children: []core.Node{
					menu.Trigger{Payload: "row-1", View: core.View{TestID: "t1", Children: text("Row 1")}},
					menu.Trigger{Payload: "row-2", View: core.View{TestID: "t2", Children: text("Row 2")}},
					menu.Content{View: core.View{TestID: "menu", Style: core.Style{Width: core.Pt(120)}, Children: []core.Node{
						menu.Item{Value: "rename", View: core.View{TestID: "rename", Label: "Rename", Children: text("Rename")}},
						menu.Item{Value: "delete", View: core.View{TestID: "delete", Label: "Delete", Children: text("Delete")}},
					}}},
				}},
		}}
	}, contract.Desktop)

	app.Press("id:t2")
	if ctl.Payload() != "row-2" || !ctl.IsOpen() {
		t.Fatalf("payload = %v open = %v", ctl.Payload(), ctl.IsOpen())
	}
	app.Post(func() { _ = ctl.Open(ctl.Payload(), func(r menu.Result) { results = append(results, r) }) })
	app.Settle()
	app.Press("id:delete")
	if ctl.IsOpen() || len(results) != 1 || results[0].ReturnValue != "delete" || results[0].Reason != behavior.ReasonItemPress {
		t.Fatalf("results = %+v", results)
	}
	if len(reasons) != 1 || reasons[0] != "delete:itemPress:touch" {
		t.Fatalf("reasons = %v", reasons)
	}
	if !app.Find("id:t2").Focused {
		t.Fatal("focus returns to the trigger that opened the menu")
	}
}
