package separator_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/separator"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSeparatorSlotAndOrientation(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return core.View{Children: []core.Node{
			separator.Root{View: probe.Bind(core.View{TestID: "h", Style: core.Style{Height: core.Pt(1)}})},
			separator.Root{Orientation: primitive.Vertical, Decorative: true, View: probe.Bind(core.View{TestID: "v", Style: core.Style{Width: core.Pt(1), Height: core.Pt(10)}})},
		}}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:h", []string{"slot=separator", "orientation=horizontal"}, "horizontal", "orientation=vertical")
	probe.CheckData(t, app, "id:v", []string{"slot=separator", "orientation=vertical"}, "vertical")
}
