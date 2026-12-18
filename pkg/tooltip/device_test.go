package tooltip_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tooltip"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestToggleableTooltipOnDevice runs under `nsgo test -target` (android,
// ios_simulator, ...): the platform's own taps open and close a
// toggleable tooltip, and one outside closes it.
func TestToggleableTooltipOnDevice(t *testing.T) {
	if nsgotest.Target() == "" {
		t.Skip("taps with the platform's own touches under -target")
	}
	var changes []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.Edges{Top: 160, Left: 40}, Gap: 200}, Children: []core.Node{
			tooltip.Root{Label: "Synced a minute ago", Toggleable: true,
				OnOpenChange: func(open bool, d *primitive.Details) {
					state := "closed"
					if open {
						state = "open"
					}
					changes = append(changes, state+":"+d.Reason.String()+":"+d.Source.String())
				},
				Children: []core.Node{
					tooltip.Trigger{View: core.View{TestID: "info", Role: core.RoleButton, Label: "Sync status", OnPress: func(core.PressEvent) {},
						Style: core.Style{Width: core.Pt(80), Height: core.Pt(44)}, Children: text("Info")}},
					tooltip.Content{View: core.View{TestID: "tip", Style: core.Style{Background: core.RGB(0x202020)}, Children: []core.Node{
						core.Text{Content: "Synced a minute ago", Style: core.Style{Color: core.RGB(0xffffff)}},
					}}},
				}},
			core.View{TestID: "away", Role: core.RoleButton, Label: "Away", OnPress: func(core.PressEvent) {},
				Style: core.Style{Width: core.Pt(80), Height: core.Pt(44)}, Children: text("Away")},
		}}
	})
	app.Press("id:info")
	app.Advance(time.Second)
	if !app.Exists("id:tip") {
		t.Fatalf("a tap did not open the tooltip: %v", changes)
	}
	app.Press("id:info")
	if app.Exists("id:tip") {
		t.Fatalf("a second tap did not close the tooltip: %v", changes)
	}
	app.Press("id:info")
	app.Press("id:away")
	if app.Exists("id:tip") {
		t.Fatalf("a tap outside did not close the tooltip: %v", changes)
	}
	want := []string{"open:triggerPress:touch", "closed:triggerPress:touch", "open:triggerPress:touch", "closed:outsidePress:touch"}
	if !slices.Equal(changes, want) {
		t.Fatalf("changes = %v, want %v", changes, want)
	}
}
