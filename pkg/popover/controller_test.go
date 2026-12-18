package popover_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTriggersSharePopoverAndSwitchPayloadWhileOpen(t *testing.T) {
	ctl := popover.NewController()
	var results []popover.Result
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			popover.Root{Label: "Row actions", Controller: ctl, Children: []core.Node{
				popover.Trigger{Payload: 1, View: core.View{TestID: "row-1", Children: text("Row 1")}},
				popover.Trigger{Payload: 2, View: core.View{TestID: "row-2", Children: text("Row 2")}},
				popover.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(120)}, Children: []core.Node{
					popover.Close{ReturnValue: "done", View: core.View{TestID: "close", Children: text("Done")}},
				}}},
			}},
		}}
	}, contract.Desktop)

	app.Press("id:row-1")
	if !ctl.IsOpen() || ctl.Payload() != 1 {
		t.Fatalf("row 1: open=%v payload=%v", ctl.IsOpen(), ctl.Payload())
	}
	app.Post(func() { _ = ctl.Open(ctl.Payload(), func(r popover.Result) { results = append(results, r) }) })
	app.Settle()
	app.Press("id:row-2")
	if !ctl.IsOpen() || ctl.Payload() != 2 || !app.Find("id:row-2").Props.Expanded || app.Find("id:row-1").Props.Expanded {
		t.Fatalf("row 2 while open: open=%v payload=%v", ctl.IsOpen(), ctl.Payload())
	}
	if len(results) != 0 {
		t.Fatalf("switching the payload does not close: %+v", results)
	}
	app.Press("id:close")
	if ctl.IsOpen() || len(results) != 1 || results[0].ReturnValue != "done" || results[0].Reason != behavior.ReasonClosePress {
		t.Fatalf("results = %+v", results)
	}
	if !app.Find("id:row-2").Focused {
		t.Fatal("focus returns to the trigger that opened the popover last")
	}
	app.Press("id:row-2")
	app.Press("id:row-2")
	if ctl.IsOpen() {
		t.Fatal("pressing the open trigger again closes the popover")
	}
}
