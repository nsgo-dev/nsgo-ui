package timeline_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/timeline"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type fixture struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	ctl     *primitive.StateController[string]
	busy    *core.Signal[bool]
	reasons []string
	sources []agent.ChangeSource
	commits []string
	states  map[string]timeline.ItemState
	deny    bool
}

func start(t *testing.T, root timeline.Root, disableSecond bool) *fixture {
	t.Helper()
	f := &fixture{
		ctl:    primitive.NewStateController[string](),
		states: map[string]timeline.ItemState{},
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.bridge = agent.New(cx, agent.Options{})
		f.busy = core.NewSignal(cx, false)
		if root.Busy == nil {
			root.Busy = f.busy.Get
		}
		root.Controller = f.ctl
		if root.OnValueChange == nil {
			root.OnValueChange = func(_ string, d *primitive.Details) {
				f.reasons = append(f.reasons, d.Reason.String())
				f.sources = append(f.sources, d.Source)
				if f.deny {
					d.Cancel()
				}
			}
		}
		if root.OnValueCommit == nil {
			root.OnValueCommit = func(v string, _ *primitive.Details) {
				f.commits = append(f.commits, v)
			}
		}
		dir := core.Column
		if root.Orientation == timeline.Horizontal {
			dir = core.Row
		}
		specs := []struct {
			id, val, title, ts, desc string
			status                   timeline.Status
			disabled                 bool
		}{
			{"i0", "plan", "Plan", "09:00", "Define scope", timeline.StatusComplete, false},
			{"i1", "build", "Build", "10:00", "Implement packages", timeline.StatusCurrent, disableSecond},
			{"i2", "test", "Test", "11:00", "Run test suite", timeline.StatusUpcoming, false},
			{"i3", "ship", "Ship", "12:00", "Release v0.7", timeline.StatusUpcoming, false},
		}
		var children []core.Node
		for _, sp := range specs {
			sp := sp
			var dis func() bool
			if sp.disabled {
				dis = func() bool { return true }
			}
			children = append(children, timeline.Item{
				Value:  sp.val,
				Status: sp.status,
				View: core.View{
					TestID:   sp.id,
					Disabled: dis,
					Style:    core.Style{Width: core.Pt(100), Height: core.Pt(40)},
					Children: []core.Node{
						core.Func(func(cx *core.Scope) core.Node {
							f.states[sp.val] = timeline.ItemStateOf(cx)
							return nil
						}),
						timeline.Marker{View: core.View{TestID: sp.id + "-marker", Style: core.Style{Width: core.Pt(8), Height: core.Pt(8)}}},
						timeline.Connector{View: core.View{TestID: sp.id + "-conn", Style: core.Style{Width: core.Pt(2), Height: core.Pt(16)}}},
						timeline.Title{View: core.View{TestID: sp.id + "-title", Children: []core.Node{core.Text{Content: sp.title}}}},
						timeline.Time{View: core.View{TestID: sp.id + "-time", Children: []core.Node{core.Text{Content: sp.ts}}}},
						timeline.Description{View: core.View{TestID: sp.id + "-desc", Children: []core.Node{core.Text{Content: sp.desc}}}},
					},
				},
			})
		}
		root.View = core.View{
			TestID:   "tl",
			Label:    "Release timeline",
			Style:    core.Style{Direction: dir},
			Children: children,
		}
		return root
	}, contract.Desktop)
	return f
}

func TestTimelineFeedPatternAndBusy(t *testing.T) {
	f := start(t, timeline.Root{Feed: true, PageSize: 2, DefaultValue: "build"}, true)
	contract.CheckPattern(t, f.app, contract.PatternFeed, contract.PatternOptions{
		Selector: "id:tl",
		Items:    []string{"id:i0", "id:i1", "id:i2", "id:i3"},
		Disabled: []string{"id:i1"},
	})

	// Busy state reflects on Root.
	if f.app.Find("id:tl").Props.Busy {
		t.Fatal("timeline should not start busy")
	}
	f.app.Post(func() { f.busy.Set(true) })
	f.app.Settle()
	if !f.app.Find("id:tl").Props.Busy {
		t.Fatal("timeline should report Busy while loading")
	}

	// Marker and Connector are decorative (hidden from AT).
	if !f.app.Find("id:i0-marker").Props.ElementsHidden || !f.app.Find("id:i0-conn").Props.ElementsHidden {
		t.Fatal("Marker and Connector must be hidden from assistive technology")
	}
	// Title has RoleHeader.
	if f.app.Find("id:i0-title").Props.Role != core.RoleHeader {
		t.Fatalf("Title role = %v, want RoleHeader", f.app.Find("id:i0-title").Props.Role)
	}
}

func TestTimelineHorizontalRTL(t *testing.T) {
	f := start(t, timeline.Root{Orientation: timeline.Horizontal, DefaultValue: "plan"}, false)
	contract.CheckRTL(t, f.app, contract.PatternOptions{
		Selector: "id:tl",
		Items:    []string{"id:i0", "id:i1", "id:i2", "id:i3"},
	})
}

func TestTimelineAutoStatusSelectionAndAgent(t *testing.T) {
	var states map[string]timeline.ItemState
	var bridge *agent.Bridge
	var reasons []string
	var sources []agent.ChangeSource
	ctl := primitive.NewStateController[string]()

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		states = map[string]timeline.ItemState{}
		return timeline.Root{
			DefaultValue: "step2",
			Feed:         true,
			PageSize:     2,
			Controller:   ctl,
			OnValueChange: func(_ string, d *primitive.Details) {
				reasons = append(reasons, d.Reason.String())
				sources = append(sources, d.Source)
			},
			View: core.View{
				TestID: "tl",
				Label:  "Steps",
				Children: []core.Node{
					timeline.Item{Value: "step1", View: core.View{TestID: "s1", Label: "Step 1", Style: core.Style{Width: core.Pt(100), Height: core.Pt(30)}, Children: []core.Node{
						core.Func(func(cx *core.Scope) core.Node { states["step1"] = timeline.ItemStateOf(cx); return nil }),
					}}},
					timeline.Item{Value: "step2", View: core.View{TestID: "s2", Label: "Step 2", Style: core.Style{Width: core.Pt(100), Height: core.Pt(30)}, Children: []core.Node{
						core.Func(func(cx *core.Scope) core.Node { states["step2"] = timeline.ItemStateOf(cx); return nil }),
					}}},
					timeline.Item{Value: "step3", View: core.View{TestID: "s3", Label: "Step 3", Style: core.Style{Width: core.Pt(100), Height: core.Pt(30)}, Children: []core.Node{
						core.Func(func(cx *core.Scope) core.Node { states["step3"] = timeline.ItemStateOf(cx); return nil }),
					}}},
				},
			},
		}
	}, contract.Desktop)

	// Automatic status derivation: step1 complete, step2 current, step3 upcoming.
	app.Post(func() {
		if states["step1"].Status() != timeline.StatusComplete || !states["step1"].First() {
			t.Fatalf("step1 status=%v first=%v", states["step1"].Status(), states["step1"].First())
		}
		if states["step2"].Status() != timeline.StatusCurrent || !states["step2"].Selected() {
			t.Fatalf("step2 status=%v selected=%v", states["step2"].Status(), states["step2"].Selected())
		}
		if states["step3"].Status() != timeline.StatusUpcoming || !states["step3"].Last() {
			t.Fatalf("step3 status=%v last=%v", states["step3"].Status(), states["step3"].Last())
		}
	})
	app.Settle()

	// Press step3 updates status.
	app.Press("id:s3")
	app.Post(func() {
		if states["step2"].Status() != timeline.StatusComplete || states["step3"].Status() != timeline.StatusCurrent {
			t.Fatalf("after press: step2=%v step3=%v", states["step2"].Status(), states["step3"].Status())
		}
	})
	app.Settle()

	// Agent ready & actions.
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{
				Ref:     "Steps",
				Kind:    "timeline",
				Actions: []string{"setValue", "focusItem", "pageDown", "pageUp"},
				Items:   []string{"step1", "step2", "step3"},
				State:   map[string]any{"orientation": "vertical", "feed": true, "busy": false, "count": 3, "value": "step3"},
			},
		},
	})

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Steps", Action: "setValue", Args: []any{"step1"}},
			{Ref: "Steps", Action: "focusItem", Args: []any{"step1"}},
			{Ref: "Steps", Action: "pageDown"},
		})
		if !res.OK {
			t.Fatalf("agent actions failed: %+v", res.Error)
		}
	})
	app.Settle()

	if v := ctl.Value(); v != "step1" {
		t.Fatalf("value after agent = %q, want step1", v)
	}
	if !app.Find("id:s3").Focused {
		t.Fatal("pageDown from step1 with PageSize=2 should focus step3")
	}
	if !slices.Contains(reasons, behavior.ReasonItemPress.String()) || !slices.Contains(reasons, behavior.ReasonImperative.String()) {
		t.Fatalf("reasons = %v", reasons)
	}
	if !slices.Contains(sources, agent.SourceAgent) {
		t.Fatalf("sources = %v, want SourceAgent", sources)
	}
}

func TestTimelineControlledAndCancel(t *testing.T) {
	var sig *core.Signal[string]
	deny := false
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		sig = core.NewSignal(cx, "a")
		return timeline.Root{
			Value: sig.Get,
			OnValueChange: func(next string, d *primitive.Details) {
				if deny {
					d.Cancel()
					return
				}
				sig.Set(next)
			},
			View: core.View{
				Label: "Controlled",
				Children: []core.Node{
					timeline.Item{Value: "a", View: core.View{TestID: "a", Label: "A", Style: core.Style{Width: core.Pt(100), Height: core.Pt(30)}}},
					timeline.Item{Value: "b", View: core.View{TestID: "b", Label: "B", Style: core.Style{Width: core.Pt(100), Height: core.Pt(30)}}},
				},
			},
		}
	}, contract.Desktop)

	app.Press("id:b")
	app.Post(func() {
		if sig.Get() != "b" {
			t.Fatalf("controlled value = %q, want b", sig.Get())
		}
	})
	app.Settle()

	deny = true
	app.Press("id:a")
	app.Post(func() {
		if sig.Get() != "b" {
			t.Fatalf("canceled press changed value to %q", sig.Get())
		}
	})
	app.Settle()
}
