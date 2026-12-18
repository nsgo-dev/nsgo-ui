package skilldocs

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Layout picks a layout, publishes slowly, moves a splitter and shows the
// shortcut that opens search.
func Layout(cx *core.Scope, publish primitive.AsyncAction, moved *[]core.Point) core.Node {
	split := behavior.NewMove(cx, behavior.MoveOptions{OnEnd: func(e behavior.MoveEvent) { *moved = append(*moved, e.Offset) }})
	return core.View{Style: core.Style{Gap: 8, Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
		segmented.Root{DefaultValue: "list", View: core.View{Label: "Layout", Style: core.Style{Direction: core.Row}, Children: []core.Node{
			segmented.Item{Value: "list", View: core.View{TestID: "list", Label: "List", Children: text("List")}},
			segmented.Item{Value: "grid", View: core.View{TestID: "grid", Label: "Grid", Children: text("Grid")}},
		}}},
		nsgoui.Button{TestID: "publish", Text: "Publish", PendingAnnouncement: "Publishing", OnAction: publish},
		split.Bind(core.View{TestID: "splitter", Label: "Splitter", Style: core.Style{Width: core.Pt(8), Height: core.Pt(40)}}),
		core.Text{TestID: "search-hint", ContentFunc: func() string { return "Search " + behavior.FormatShortcut(cx, "mod+k") }},
	}}
}

func TestLayoutHelpers(t *testing.T) {
	var (
		bridge *agent.Bridge
		done   func(error)
		moved  []core.Point
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Layout(cx, func(_ *primitive.Details, d func(error)) { done = d }, &moved)
	}, contract.Desktop)

	// Changes checks each committed change's reason and source, in order.
	changes := contract.Changes(app, bridge)
	app.Focus("id:list")
	app.Key("right")
	changes.Expect(t, contract.ChangeCheck{Label: "Layout", Key: "value", After: "grid", Reason: "listNavigation", Source: "keyboard"})

	// Announced checks what screen readers heard since the last call.
	app.Press("id:publish")
	contract.Announced(t, app) // nothing yet: pending for under a second
	app.Advance(time.Second)
	contract.Announced(t, app, "Publishing")
	app.Post(func() { done(nil) })
	app.Settle()

	// Drag moves a view By a distance or To another view.
	contract.Drag(app, "id:splitter", contract.By(core.Point{X: 40}))
	if len(moved) != 1 || moved[0] != (core.Point{X: 40}) {
		t.Fatalf("moved %v", moved)
	}

	// Shortcuts read ⌘K on Apple platforms and Ctrl+K on the others.
	contract.SetPlatform(app, contract.PlatformOther)
	if got := app.Find("id:search-hint").Text; got != "Search Ctrl+K" {
		t.Fatalf("hint = %q", got)
	}
}
