package drawer_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/drawer"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestDrawerDragOnDevice runs under `nsgo test -target` (android, macos,
// ...): a real finger or mouse drags the sheet between its snap points and
// closed, pulls it in from the bottom edge and, on a phone, scrolls its
// list before the sheet moves.
func TestDrawerDragOnDevice(t *testing.T) {
	target := nsgotest.Target()
	if target == "" {
		t.Skip("drags with the platform's own touches and pans under -target")
	}
	var (
		root    *core.Scope
		snap    *core.Signal[drawer.SnapPoint]
		changes []string
	)
	var rows []core.Node
	for i := range 40 {
		rows = append(rows, core.View{Style: core.Style{Height: core.Pt(44)}, Children: text(fmt.Sprintf("Row %d", i+1))})
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		root = cx
		snap = core.NewSignal(cx, drawer.Fraction(0.3))
		return core.View{TestID: "root", Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.All(40)}, Children: []core.Node{
			drawer.Root{Label: "Sheet", SnapPoints: []drawer.SnapPoint{drawer.Fraction(0.3), drawer.Fraction(0.8)},
				SnapPoint: snap.Get,
				OnSnapPointChange: func(p drawer.SnapPoint, d *primitive.Details) {
					snap.Set(p)
					changes = append(changes, p.String()+":"+d.Reason.String())
				},
				OnOpenChange: func(open bool, d *primitive.Details) {
					changes = append(changes, fmt.Sprint(open)+":"+d.Reason.String())
				},
				Children: []core.Node{
					drawer.Trigger{View: core.View{TestID: "trigger", Style: core.Style{Height: core.Pt(44)}, Children: text("Open")}},
					drawer.SwipeArea{View: core.View{TestID: "edge", Style: core.Style{Bottom: core.Pt(60), Height: core.Pt(40)}}},
					drawer.Backdrop{View: core.View{Style: core.Style{Background: core.RGBA(0x000000, 0.3)}}},
					drawer.Content{Side: drawer.SideBottom, View: core.View{TestID: "panel",
						Style: core.Style{Height: core.Pct(80), Background: core.RGB(0xf0f0f0)}, Children: []core.Node{
							drawer.Handle{View: core.View{TestID: "handle", Style: core.Style{Height: core.Pt(44)}, Children: text("Handle")}},
							drawer.Title{View: core.View{Children: text("Sheet")}},
							core.Scroll{TestID: "list", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}, Children: rows},
						}}},
				}},
		}}
	})
	height := app.Find("id:root").Frame.Size.Height
	at := func() string {
		var s string
		app.Post(func() { s = core.Untracked(root, snap.Get).String() })
		app.Settle()
		return s
	}
	t.Logf("%s window %v points tall", target, height)

	app.Press("id:trigger")
	app.WaitFor("id:panel", 5*time.Second)
	if got := at(); got != "30%" {
		t.Fatalf("opened at %s", got)
	}
	// Up past the middle: the larger snap point.
	app.Drag("id:handle", core.Point{Y: -height * 0.4})
	app.Settle()
	if got := at(); got != "80%" {
		t.Fatalf("dragged up to %s, changes %v", got, changes)
	}
	if target == "android" || target == "ios_simulator" || target == "ios" {
		// The list scrolls first: down from its middle it scrolls back
		// rather than moving the sheet.
		app.Scroll("id:list", 400)
		app.Drag("id:list", core.Point{Y: 200})
		app.Settle()
		if !app.Exists("id:panel") || at() != "80%" {
			t.Fatalf("a drag the list could take moved the sheet: open %v at %s, changes %v", app.Exists("id:panel"), at(), changes)
		}
		if off := app.Find("id:list").Offset.Y; off >= 400 {
			t.Fatalf("the list did not scroll back: offset %v", off)
		}
	}
	// Down far: closed.
	app.Drag("id:handle", core.Point{Y: height * 0.7})
	app.WaitForGone("id:panel", 5*time.Second)
	// Pulled up from the edge: open again.
	app.Drag("id:edge", core.Point{Y: -height * 0.5})
	app.WaitFor("id:panel", 5*time.Second)
	t.Logf("changes %v", changes)
}
