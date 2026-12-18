package resizable_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/resizable"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestResizableSlotsAndStates(t *testing.T) {
	var (
		probe *contract.DataProbe
		size  func() float64
		ctl   = resizable.NewController()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return resizable.Root{Controller: ctl, View: probe.Bind(core.View{TestID: "root", Label: "Editor", Style: core.Style{Width: core.Pt(410), Height: core.Pt(100)}, Children: []core.Node{
			resizable.Panel{ID: "files", DefaultSize: resizable.Percent(30), MinSize: resizable.Percent(20), Collapsible: true,
				View: probe.Bind(core.View{TestID: "files", Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
					size = primitive.Var(cx, "resizable-panel-size")
					return nil
				})}})},
			resizable.Handle{View: probe.Bind(core.View{TestID: "handle", Style: core.Style{Width: core.Pt(10)}})},
			resizable.Panel{ID: "code", View: probe.Bind(core.View{TestID: "code"})},
		}})}
	}, contract.Desktop)
	app.Settle()

	horizontal := "orientation=horizontal"
	probe.CheckData(t, app, "id:root", []string{"slot=resizable", horizontal}, "dragging")
	probe.CheckData(t, app, "id:files", []string{"slot=resizable-panel", horizontal, "expanded"}, "collapsed")
	probe.CheckData(t, app, "id:handle", []string{"slot=resizable-handle", horizontal}, "dragging", "disabled")
	if size == nil {
		t.Fatal("the Panel provides no resizable-panel-size variable")
	}
	if size() != 30 {
		t.Fatalf("resizable-panel-size = %v, want 30", size())
	}

	if err := ctl.Collapse("files"); err != nil {
		t.Fatal(err)
	}
	app.Settle()
	probe.CheckData(t, app, "id:files", []string{"collapsed"}, "expanded")
	if size() != 0 {
		t.Fatalf("resizable-panel-size = %v once collapsed, want 0", size())
	}
}
