package drawer_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/drawer"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDrawerSlowClose(t *testing.T) {
	var (
		bridge *agent.Bridge
		done   []func(error)
		open   bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			drawer.Root{Label: "Settings", OnOpenChange: func(o bool, _ *primitive.Details) { open = o }, Children: []core.Node{
				drawer.Trigger{View: core.View{TestID: "trigger", Children: text("Settings")}},
				drawer.Content{Side: drawer.SideEnd, View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(120)}, Children: []core.Node{
					drawer.Title{View: core.View{Children: text("App settings")}},
					drawer.Close{View: core.View{TestID: "close", Children: text("Apply")}, NoPendingAnnouncement: true,
						OnAction: func(_ *primitive.Details, d func(error)) { done = append(done, d) }},
				}}},
			}},
		}}
	}, contract.Desktop)
	finish := func(err error) {
		app.Post(func() { done[len(done)-1](err) })
		app.Settle()
	}
	app.Press("id:trigger")
	app.Press("id:close")
	app.Advance(2 * time.Second)
	if !open || !app.Find("id:close").Props.Busy || len(app.Announced) != 0 {
		t.Fatalf("open=%v busy=%v announced=%v", open, app.Find("id:close").Props.Busy, app.Announced)
	}
	finish(errors.New("invalid"))
	var st map[string]any
	app.Post(func() {
		for _, c := range bridge.Snapshot() {
			if c.Component == "drawer" {
				st = c.State
			}
		}
	})
	app.Settle()
	if !open || st["error"] != "invalid" {
		t.Fatalf("after a failure open=%v state=%v", open, st)
	}
	app.Press("id:close")
	finish(nil)
	if open || len(done) != 2 {
		t.Fatalf("after success open=%v runs=%d", open, len(done))
	}
	contract.CheckPattern(t, app, contract.PatternDrawer, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	if !slices.Equal(app.Announced, nil) {
		t.Fatalf("a silenced Close announced %v", app.Announced)
	}
}
