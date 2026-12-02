package progress_test

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/progress"
)

func TestProgressSlotsAndStates(t *testing.T) {
	var (
		probe   *contract.DataProbe
		done    *core.Signal[float64]
		percent func() float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		done = core.NewSignal(cx, 3.0)
		return progress.Root{Value: done.Get, Max: 4, View: probe.Bind(core.View{TestID: "root", Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{
			progress.Label{View: probe.Bind(core.View{TestID: "label", Children: []core.Node{core.Text{Content: "Upload"}}})},
			progress.Track{View: probe.Bind(core.View{TestID: "track", Children: []core.Node{
				progress.Indicator{View: probe.Bind(core.View{TestID: "ind", Style: core.Style{Height: core.Pt(4)}, Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						percent = primitive.Var(cx, "progress-value")
						return nil
					}),
				}})},
			}})},
		}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=progress", "progressing"}, "complete", "indeterminate")
	probe.CheckData(t, app, "id:label", []string{"slot=progress-label", "progressing"})
	probe.CheckData(t, app, "id:track", []string{"slot=progress-track", "progressing"})
	probe.CheckData(t, app, "id:ind", []string{"slot=progress-indicator", "progressing"})
	if v := app.Find("id:root"); v.Props.Role != core.RoleProgressBar || v.Props.Label != "Upload" {
		t.Fatalf("the root, a base.Progress, has role %v and label %q", v.Props.Role, v.Props.Label)
	}
	if got, want := app.Find("id:root").Props.Value, (core.AccessibilityValue{Min: 0, Max: 4, Now: 3, Text: "75%"}); got != want {
		t.Fatalf("value = %+v, want %+v: base.Progress over Max's range", got, want)
	}
	if percent == nil {
		t.Fatal("the Root provides no progress-value variable")
	}
	if percent() != 75 {
		t.Fatalf("progress-value = %v, want 75", percent())
	}

	done.Set(4)
	app.Settle()
	probe.CheckData(t, app, "id:ind", []string{"complete"}, "progressing")
	if percent() != 100 {
		t.Fatalf("progress-value = %v, want 100", percent())
	}

	done.Set(math.NaN())
	app.Settle()
	probe.CheckData(t, app, "id:root", []string{"indeterminate"}, "progressing")
	if percent() != 0 {
		t.Fatalf("progress-value while indeterminate = %v, want 0", percent())
	}
}
