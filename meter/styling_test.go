package meter_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/meter"
	"github.com/oneo-me/nsgo-ui/primitive"
)

func TestMeterSlotsAndStates(t *testing.T) {
	var (
		probe   *contract.DataProbe
		used    *core.Signal[float64]
		percent func() float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		used = core.NewSignal(cx, 128.0)
		return meter.Root{Value: used.Get, Max: 512, High: new(400.0), Optimum: new(0.0), View: probe.Bind(core.View{TestID: "root", Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{
			meter.Label{View: probe.Bind(core.View{TestID: "label", Children: []core.Node{core.Text{Content: "Storage"}}})},
			meter.Track{View: probe.Bind(core.View{TestID: "track", Children: []core.Node{
				meter.Indicator{View: probe.Bind(core.View{TestID: "ind", Style: core.Style{Height: core.Pt(4)}, Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						percent = primitive.Var(cx, "meter-value")
						return nil
					}),
				}})},
			}})},
		}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=meter", "optimum"}, "critical")
	probe.CheckData(t, app, "id:label", []string{"slot=meter-label", "optimum"})
	probe.CheckData(t, app, "id:track", []string{"slot=meter-track"})
	probe.CheckData(t, app, "id:ind", []string{"slot=meter-indicator", "optimum"})
	if v := app.Find("id:root"); v.Props.Role != core.RoleProgressBar || v.Props.Label != "Storage" {
		t.Fatalf("the root, a base.Progress, has role %v and label %q", v.Props.Role, v.Props.Label)
	}
	if percent == nil {
		t.Fatal("the Root provides no meter-value variable")
	}
	if percent() != 25 {
		t.Fatalf("meter-value = %v, want 25", percent())
	}

	used.Set(480)
	app.Settle()
	probe.CheckData(t, app, "id:ind", []string{"suboptimal"}, "optimum")
	if percent() != 93.75 {
		t.Fatalf("meter-value = %v, want 93.75", percent())
	}
}
