package skilldocs

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/waterfall"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Requests shows a trace's spans on a shared time axis: a name column and
// a timeline whose bars sit where their start and duration put them.
func Requests(spans []waterfall.Item[string], ctl *waterfall.Controller[string]) core.Node {
	bar := core.Func(func(cx *core.Scope) core.Node {
		start, size := primitive.Var(cx, "waterfall-start"), primitive.Var(cx, "waterfall-size")
		return core.View{Class: "absolute inset-y-1 rounded bg-blue-500", StyleFunc: func() core.Style {
			return core.Style{Left: core.Pct(float32(start())), Width: core.Pct(float32(size()))}
		}}
	})
	return waterfall.Root[string]{
		Controller: ctl,
		Items:      func() []waterfall.Item[string] { return spans },
		List:       core.List{Style: core.Style{Height: core.Pt(240)}},
		View: core.View{Label: "Trace", Children: []core.Node{
			waterfall.HeaderRow{View: core.View{Children: []core.Node{
				waterfall.ColumnHeader{View: core.View{Class: "w-40", Children: text("Span")}},
				waterfall.ColumnHeader{View: core.View{Class: "w-96", Children: []core.Node{
					waterfall.Axis{View: core.View{Class: "relative h-5 overflow-hidden"}},
				}}},
			}}},
		}},
		Row: func(row waterfall.RowData[string]) core.Node {
			return waterfall.Row{View: core.View{TestID: row.Item.Key, Class: "data-selected:bg-blue-50", Children: []core.Node{
				waterfall.RowHeader{View: core.View{Class: "w-40 flex-row gap-1", Children: []core.Node{
					waterfall.Indicator{View: core.View{Class: "w-3 [&[data-branch]]:after:content-['▸'] data-expanded:rotate-90"}},
					core.Text{Content: row.Item.Label},
				}}},
				waterfall.Cell{View: core.View{Class: "relative w-96 h-6 overflow-hidden", Children: []core.Node{
					waterfall.Bar{View: core.View{Class: "absolute inset-0 data-outside:hidden", Children: []core.Node{bar}}},
				}}},
			}}}
		},
	}
}

func TestRequestsWaterfall(t *testing.T) {
	spans := []waterfall.Item[string]{
		{Key: "checkout", Label: "POST /checkout", Start: 0, Duration: 900, Children: []waterfall.Item[string]{
			{Key: "auth", Label: "auth", Start: 20, Duration: 80},
			{Key: "charge", Label: "charge card", Start: 120, Duration: 700},
		}},
		{Key: "email", Label: "send receipt", Start: 950, Duration: 150},
	}
	ctl := waterfall.NewController[string]()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return Requests(spans, ctl) }, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternTreeGrid, contract.PatternOptions{Selector: "label:Trace", Items: []string{"id:checkout", "id:email"}})
	app.Post(func() {
		// Zoom in on the card charge.
		_ = ctl.SetRange(waterfall.Range{Start: 100, End: 850})
	})
	app.Settle()
	if r := ctl.Range(); r != (waterfall.Range{Start: 100, End: 850}) {
		t.Fatalf("range %v", r)
	}
	if n := ctl.RowCount(); n != 2 {
		t.Fatalf("rows %d", n)
	}
}
