package tabs_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tabs"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTabsSlotsAndStates(t *testing.T) {
	var (
		probe       *contract.DataProbe
		left, width func() float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		tab := func(value string, disabled bool) core.Node {
			v := core.View{TestID: "t-" + value, Label: value, Style: core.Style{Width: core.Pt(60), Height: core.Pt(30)},
				Children: []core.Node{tabs.TabIcon{View: probe.Bind(core.View{TestID: "icon-" + value})}}}
			if disabled {
				v.Disabled = func() bool { return true }
			}
			return tabs.Tab{Value: value, View: probe.Bind(v)}
		}
		return tabs.Root{DefaultValue: "a", Orientation: primitive.Horizontal, View: probe.Bind(core.View{TestID: "root", Label: "Views", Children: []core.Node{
			tabs.List{View: probe.Bind(core.View{TestID: "list", Style: core.Style{Direction: core.Row}, Children: []core.Node{
				tab("a", false), tab("b", false), tab("c", true),
				tabs.Indicator{View: probe.Bind(core.View{TestID: "ind", Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
					left, width = primitive.Var(cx, "active-tab-left"), primitive.Var(cx, "active-tab-width")
					return nil
				})}})},
			}})},
			tabs.Panel{Value: "a", View: probe.Bind(core.View{TestID: "p-a"})},
			tabs.Panel{Value: "b", View: probe.Bind(core.View{TestID: "p-b"})},
		}})}
	}, contract.Desktop)
	app.Settle()

	horizontal := "orientation=horizontal"
	probe.CheckData(t, app, "id:root", []string{"slot=tabs", horizontal, "activation-direction=none"})
	probe.CheckData(t, app, "id:list", []string{"slot=tabs-list", horizontal})
	probe.CheckData(t, app, "id:t-a", []string{"slot=tabs-tab", horizontal, "selected"}, "disabled", "highlighted")
	probe.CheckData(t, app, "id:t-c", []string{"disabled"}, "selected")
	probe.CheckData(t, app, "id:icon-a", []string{"slot=tabs-tab-icon", "selected"})
	probe.CheckData(t, app, "id:ind", []string{"slot=tabs-indicator", horizontal})
	probe.CheckData(t, app, "id:p-a", []string{"slot=tabs-panel", horizontal})

	app.Focus("id:t-a")
	app.Key("right")
	probe.CheckData(t, app, "id:t-b", []string{"selected", "highlighted"})
	probe.CheckData(t, app, "id:ind", []string{"activation-direction=right"})
	probe.CheckData(t, app, "id:p-b", []string{"activation-direction=right"})

	if left == nil || width == nil {
		t.Fatal("the Indicator provides no active-tab variables")
	}
	b := app.Find("id:t-b").Bounds()
	l := app.Find("id:list").Bounds()
	if got := left(); got != float64(b.Origin.X-l.Origin.X) || width() != 60 {
		t.Fatalf("active-tab-left = %v, width = %v; want %v and 60", got, width(), b.Origin.X-l.Origin.X)
	}
}
