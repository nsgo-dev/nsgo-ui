package separator_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/separator"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSeparator(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			separator.Root{View: core.View{TestID: "semantic", Label: "Billing", OnPress: func(core.PressEvent) {}, Style: core.Style{Height: core.Pt(1)}}},
			separator.Root{
				Orientation: primitive.Vertical,
				Decorative:  true,
				View:        core.View{TestID: "line", Label: "Line", Style: core.Style{Width: core.Pt(1), Height: core.Pt(10)}},
			},
		}}
	}, contract.Desktop)

	if v := app.Find("id:semantic"); v.Props.Label != "Billing" || v.Props.ElementsHidden || !v.Props.NoFocus {
		t.Fatalf("semantic separator props = %+v", v.Props)
	}
	if v := app.Find("id:line"); !v.Props.ElementsHidden || v.Props.Label != "" || !v.Props.NoFocus {
		t.Fatalf("decorative separator props = %+v", v.Props)
	}
	app.Post(func() {
		if snap := bridge.Snapshot(); len(snap) != 0 {
			t.Fatalf("separators must not register agent components: %+v", snap)
		}
	})
}
