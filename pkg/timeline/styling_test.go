package timeline_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/timeline"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTimelineSlotsStatesAndVars(t *testing.T) {
	var (
		probe *contract.DataProbe
		busy  *core.Signal[bool]
		vars  = map[string][2]func() float64{}
	)
	item := func(value string) core.Node {
		return timeline.Item{Value: value, View: probe.Bind(core.View{TestID: value, Children: []core.Node{
			timeline.Marker{View: probe.Bind(core.View{TestID: value + "-marker"})},
			timeline.Connector{View: probe.Bind(core.View{TestID: value + "-connector"})},
			timeline.Title{View: probe.Bind(core.View{TestID: value + "-title", Children: []core.Node{core.Text{Content: value}}})},
			timeline.Time{View: probe.Bind(core.View{TestID: value + "-time"})},
			timeline.Description{View: probe.Bind(core.View{TestID: value + "-description"})},
			core.Func(func(cx *core.Scope) core.Node {
				vars[value] = [2]func() float64{primitive.Var(cx, "timeline-index"), primitive.Var(cx, "timeline-count")}
				return nil
			}),
		}})}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		busy = core.NewSignal(cx, false)
		return timeline.Root{Feed: true, Busy: busy.Get, DefaultValue: "b", View: probe.Bind(core.View{TestID: "root", Label: "Activity", Children: []core.Node{
			item("a"), item("b"), item("c"),
		}})}
	}, contract.Desktop)
	app.Settle()

	vertical := "orientation=vertical"
	probe.CheckData(t, app, "id:root", []string{"slot=timeline", vertical, "feed"}, "vertical", "busy", "loading")
	probe.CheckData(t, app, "id:a", []string{"slot=timeline-item", "complete", "first"}, "selected", "last")
	probe.CheckData(t, app, "id:b", []string{"slot=timeline-item", "current", "selected"}, "first", "last", "disabled")
	probe.CheckData(t, app, "id:c", []string{"slot=timeline-item", "upcoming", "last"})
	probe.CheckData(t, app, "id:b-marker", []string{"slot=timeline-marker", "current", "selected"})
	probe.CheckData(t, app, "id:c-connector", []string{"slot=timeline-connector", vertical, "upcoming", "last"}, "vertical")
	probe.CheckData(t, app, "id:a-title", []string{"slot=timeline-title", "complete"})
	probe.CheckData(t, app, "id:a-time", []string{"slot=timeline-time", "complete"}, "time")
	probe.CheckData(t, app, "id:a-description", []string{"slot=timeline-description", "complete"}, "description")

	for i, value := range []string{"a", "b", "c"} {
		v := vars[value]
		if v[0] == nil || v[1] == nil {
			t.Fatalf("item %s provides no timeline-index or timeline-count", value)
		}
		if v[0]() != float64(i) || v[1]() != 3 {
			t.Fatalf("item %s: timeline-index = %v, timeline-count = %v; want %d and 3", value, v[0](), v[1](), i)
		}
	}

	app.Post(func() { busy.Set(true) })
	app.Settle()
	probe.CheckData(t, app, "id:root", []string{"loading"})
}
