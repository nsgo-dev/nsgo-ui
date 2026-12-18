package resizable_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/resizable"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type commit struct {
	layout []float64
	reason behavior.Reason
	source agent.ChangeSource
}

type fixture struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	ctl     *resizable.Controller
	commits []commit
	changes int
	shown   *core.Signal[bool]
}

// start mounts a 400-point group: a collapsible "files" panel (20% to
// 50%, collapsing to 0), a handle, and a "code" panel of at least 100
// points (25%).
func start(t *testing.T, root resizable.Root, opts ...nsgotest.Option) *fixture {
	f := &fixture{ctl: resizable.NewController()}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.bridge = agent.New(cx, agent.Options{})
		f.shown = core.NewSignal(cx, true)
		root.Controller = f.ctl
		root.OnLayoutChange = func([]float64, *primitive.Details) { f.changes++ }
		root.OnLayoutCommit = func(l []float64, d *primitive.Details) {
			f.commits = append(f.commits, commit{l, d.Reason, d.Source})
		}
		long := root.Orientation == primitive.Vertical
		size := core.Style{Width: core.Pt(400), Height: core.Pt(100)}
		if long {
			size = core.Style{Width: core.Pt(100), Height: core.Pt(400)}
		}
		v := root.View
		v.TestID, v.Label, v.Style = "group", "Editor", size
		v.Children = []core.Node{
			resizable.Panel{ID: "files", DefaultSize: resizable.Percent(30),
				MinSize: resizable.Percent(20), MaxSize: resizable.Percent(50), Collapsible: true,
				View: core.View{TestID: "files", Label: "Files"}},
			resizable.Handle{View: core.View{TestID: "handle"}},
			resizable.Panel{ID: "code", MinSize: resizable.Points(100), View: core.View{TestID: "code", Label: "Code"}},
		}
		root.View = v
		return core.Show{When: f.shown.Get, Then: func(*core.Scope) core.Node { return root }}
	}, append([]nsgotest.Option{contract.Desktop}, opts...)...)
	return f
}

func (f *fixture) layout() []float64 {
	var out []float64
	f.app.Post(func() { out = f.ctl.Layout() })
	f.app.Settle()
	return out
}

func near(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > 0.01 {
			return false
		}
	}
	return true
}

func (f *fixture) want(t *testing.T, after string, want ...float64) {
	t.Helper()
	if got := f.layout(); !near(got, want) {
		t.Fatalf("layout after %s = %v, want %v", after, got, want)
	}
}

func TestResizableWindowSplitterPatternAndRTL(t *testing.T) {
	f := start(t, resizable.Root{})
	app := f.app
	f.want(t, "mounting", 30, 70)
	if w := app.Find("files").Frame.Size.Width; math.Abs(float64(w)-120) > 0.5 {
		t.Fatalf("files width = %v, want 120", w)
	}
	h := app.Find("handle")
	if h.Props.Role != core.RoleAdjustable || h.Props.Label != "Resize" {
		t.Fatalf("handle props = %+v", h.Props)
	}
	if v := h.Props.Value; v.Now != 30 || v.Min != 0 || v.Max != 50 || v.Text != "30%" {
		t.Fatalf("handle value = %+v", v)
	}
	contract.CheckPattern(t, app, contract.PatternWindowSplitter, contract.PatternOptions{
		Selector:    "handle",
		Items:       []string{"files", "code"},
		Collapsible: true,
	})
	contract.CheckRTL(t, app, contract.PatternOptions{Selector: "handle", Items: []string{"files", "code"}})
}

func TestResizableVerticalPattern(t *testing.T) {
	f := start(t, resizable.Root{Orientation: primitive.Vertical})
	contract.CheckPattern(t, f.app, contract.PatternWindowSplitter, contract.PatternOptions{
		Selector:    "handle",
		Items:       []string{"files", "code"},
		ForwardKey:  "down",
		BackwardKey: "up",
		Collapsible: true,
	})
	f.app.Focus("handle")
	f.app.Key("home")
	f.app.Key("enter")
	f.app.Key("right")
	f.want(t, "Right in a vertical group", 50, 50)
}

func TestResizableKeyboard(t *testing.T) {
	// A 20-point step is 5% of the 400-point group.
	f := start(t, resizable.Root{Step: 20})
	app := f.app
	app.Focus("handle")
	app.Key("right")
	f.want(t, "Right", 35, 65)
	app.Key("shift+right")
	f.want(t, "Shift+Right", 50, 50) // MaxSize stops it
	app.Key("pagedown")
	f.want(t, "Page Down", 30, 70)
	app.Key("left")
	app.Key("left")
	f.want(t, "Left twice", 20, 80)
	app.Key("left")
	f.want(t, "Left at the minimum", 0, 100)
	app.Key("right")
	f.want(t, "Right from collapsed", 20, 80)
	app.Key("end")
	f.want(t, "End", 50, 50)
	app.Key("enter")
	f.want(t, "Enter", 0, 100)
	app.Key("enter")
	f.want(t, "Enter again", 50, 50)
	last := f.commits[len(f.commits)-1]
	if last.reason != behavior.ReasonKeyboard || last.source != agent.SourceKeyboard {
		t.Fatalf("Enter commit = %+v, want keyboard", last)
	}
	if n := len(f.commits); n != 10 {
		t.Fatalf("%d commits, want one a key", n)
	}
	app.AccessibilityAction("handle", core.ActionDecrement)
	f.want(t, "decrement", 45, 55)
	app.DoublePress("handle")
	f.want(t, "a double press", 0, 100)
	if last := f.commits[len(f.commits)-1]; last.reason != behavior.ReasonTriggerPress {
		t.Fatalf("double press reason = %v", last.reason)
	}
}

func TestResizablePointerDragAndEscape(t *testing.T) {
	f := start(t, resizable.Root{})
	app := f.app
	contract.Drag(app, "handle", contract.By(core.Point{X: 40}))
	f.want(t, "a drag", 40, 60)
	if len(f.commits) != 1 || f.commits[0].reason != behavior.ReasonDrag || f.changes < 2 {
		t.Fatalf("drag commits %+v after %d changes, want one drag commit after the moves", f.commits, f.changes)
	}
	if !near(f.commits[0].layout, []float64{40, 60}) {
		t.Fatalf("committed %v", f.commits[0].layout)
	}

	// Escape puts the layout back mid drag, committing nothing.
	finger := app.Touch("handle", core.Point{X: 1, Y: 50})
	for _, x := range []core.Points{-10, -20, -30} {
		finger.Move(core.Point{X: x, Y: 50}) // past the slop, reported a frame later
	}
	if got := f.layout(); near(got, []float64{40, 60}) {
		t.Fatalf("the drag did not move the layout: %v", got)
	}
	if !app.Find("group").Props.Disabled && app.Find("handle").Props.Value.Now >= 40 {
		t.Fatalf("handle value %v while dragged left", app.Find("handle").Props.Value.Now)
	}
	app.Key("escape")
	finger.Lift()
	f.want(t, "Escape", 40, 60)
	if len(f.commits) != 1 {
		t.Fatalf("Escape committed: %+v", f.commits)
	}

	// Dragging past half way below the minimum collapses the panel.
	contract.Drag(app, "handle", contract.By(core.Point{X: -140}))
	f.want(t, "a drag to the start", 0, 100)
}

func TestResizablePointsLimitAndDefaultLayout(t *testing.T) {
	f := start(t, resizable.Root{DefaultLayout: []float64{45, 55}})
	f.want(t, "a default layout", 45, 55)
	f.app.Focus("handle")
	f.app.Key("end")
	f.want(t, "End", 50, 50)
	f.app.Post(func() { _ = f.ctl.SetLayout([]float64{90, 10}) })
	f.app.Settle()
	f.want(t, "a layout past the limits", 50, 50)
}

func TestResizableControlledLayout(t *testing.T) {
	var layout *core.Signal[[]float64]
	var calls int
	f := &fixture{ctl: resizable.NewController()}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		layout = core.NewSignalFunc(cx, []float64{60, 40}, func(a, b []float64) bool { return near(a, b) })
		return resizable.Root{
			Controller: f.ctl,
			Layout:     layout.Get,
			OnLayoutChange: func(l []float64, d *primitive.Details) {
				calls++
				if l[0] > 70 {
					d.Cancel()
					return
				}
				layout.Set(l)
			},
			// A 10-point step is 5% of the 200-point group.
			View: core.View{Style: core.Style{Width: core.Pt(200), Height: core.Pt(50)}, Children: []core.Node{
				resizable.Panel{View: core.View{TestID: "a"}},
				resizable.Handle{View: core.View{TestID: "h"}},
				resizable.Panel{View: core.View{TestID: "b"}},
			}},
		}
	}, contract.Desktop)
	f.want(t, "mounting", 60, 40)
	f.app.Focus("h")
	f.app.Key("right")
	f.want(t, "Right", 65, 35)
	f.app.Key("right")
	f.app.Key("right")
	f.want(t, "Right past the canceled size", 70, 30)
	f.app.Post(func() { layout.Set([]float64{20, 80}) })
	f.app.Settle()
	f.want(t, "the owner's change", 20, 80)
	if w := f.app.Find("a").Frame.Size.Width; math.Abs(float64(w)-40) > 0.5 {
		t.Fatalf("a width = %v, want 40", w)
	}
	if calls != 3 {
		t.Fatalf("%d change calls, want 3", calls)
	}
}

func TestResizableAutoSave(t *testing.T) {
	f := start(t, resizable.Root{AutoSaveID: "editor", Step: 20})
	app := f.app
	app.Focus("handle")
	app.Key("right")
	f.want(t, "Right", 35, 65)
	app.Post(func() { f.shown.Set(false) })
	app.Settle()
	app.Post(func() { f.shown.Set(true) })
	app.Settle()
	f.want(t, "mounting again", 35, 65)
	if raw, ok := app.Storage().GetItem("nsgo.resizable.editor"); !ok || raw != `{"sizes":[35,65],"collapsed":[false,false]}` {
		t.Fatalf("stored %q %v", raw, ok)
	}
}

// TestResizableAutoSaveMigratesTheEarlierLayout restores a layout an
// earlier nsgo-ui saved under AutoSaveID, and keeps it as base does from
// then on.
func TestResizableAutoSaveMigratesTheEarlierLayout(t *testing.T) {
	for _, tc := range []struct {
		name      string
		layout    []float64
		want      []float64
		collapsed bool
	}{
		{"sized", []float64{42, 58}, []float64{42, 58}, false},
		{"collapsed", []float64{0, 100}, []float64{0, 100}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// What the group kept before, through a primitive.Preference
			// of the layout's JSON: a JSON string of it.
			layout, _ := json.Marshal(map[string]any{"ids": []string{"files", "code"}, "layout": tc.layout})
			saved, _ := json.Marshal(string(layout))
			storage := map[string]string{"nsgo-ui/resizable/editor": string(saved)}
			f := start(t, resizable.Root{AutoSaveID: "editor"}, nsgotest.Storage(storage))
			f.want(t, "mounting over the earlier layout", tc.want...)
			store := f.app.Storage()
			if _, ok := store.GetItem("nsgo-ui/resizable/editor"); ok {
				t.Error("the earlier layout is still kept after it was written again")
			}
			raw, ok := store.GetItem("nsgo.resizable.editor")
			want := fmt.Sprintf(`{"sizes":[%v,%v],"collapsed":[%v,false]}`, tc.want[0], tc.want[1], tc.collapsed)
			if !ok || raw != want {
				t.Fatalf("stored %q %v, want %s", raw, ok, want)
			}

			// Mounted again, the group restores the layout it now keeps.
			f.app.Post(func() { f.shown.Set(false) })
			f.app.Settle()
			f.app.Post(func() { f.shown.Set(true) })
			f.app.Settle()
			f.want(t, "mounting again", tc.want...)
		})
	}
}

func TestResizableAgentAndController(t *testing.T) {
	f := start(t, resizable.Root{})
	app := f.app
	log := contract.Changes(app, f.bridge)
	contract.CheckAgentReady(t, app, f.bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Editor", Kind: "resizable", Items: []string{"files", "code"},
			Actions: []string{"setLayout", "resize", "collapse", "expand"},
			State:   map[string]any{"layout": "[30 70]", "orientation": "horizontal", "collapsed": "[]"},
		}},
	})
	act := func(action string, args ...any) agent.ActResult {
		var res agent.ActResult
		app.Post(func() {
			res = f.bridge.Act(context.Background(), []agent.Step{{Ref: "Editor", Action: action, Args: args}})
		})
		app.Settle()
		return res
	}
	if res := act("setLayout", 40.0, 60.0); !res.OK {
		t.Fatalf("setLayout: %+v", res.Error)
	}
	f.want(t, "setLayout", 40, 60)
	if res := act("collapse", "files"); !res.OK {
		t.Fatalf("collapse: %+v", res.Error)
	}
	f.want(t, "collapse", 0, 100)
	if res := act("expand", "Files"); !res.OK {
		t.Fatalf("expand: %+v", res.Error)
	}
	f.want(t, "expand", 40, 60)
	if res := act("resize", "code", 55.0); !res.OK {
		t.Fatalf("resize: %+v", res.Error)
	}
	f.want(t, "resize", 45, 55)
	if res := act("collapse", "code"); res.OK {
		t.Fatal("collapsing a panel that is not collapsible must fail")
	}
	if res := act("setLayout", 10.0); res.OK {
		t.Fatal("a layout of the wrong length must fail")
	}
	log.Expect(t,
		contract.ChangeCheck{Label: "Editor", Key: "layout", Reason: "imperative", Source: "agent"},
	)
	last := f.commits[len(f.commits)-1]
	if last.source != agent.SourceAgent || last.reason != behavior.ReasonImperative {
		t.Fatalf("agent commit = %+v", last)
	}

	app.Post(func() {
		if err := f.ctl.Collapse("files"); err != nil || !f.ctl.Collapsed("files") {
			t.Errorf("Collapse: %v collapsed %v", err, f.ctl.Collapsed("files"))
		}
		if err := f.ctl.Expand("files"); err != nil || f.ctl.Collapsed("files") {
			t.Errorf("Expand: %v", err)
		}
		if err := f.ctl.Resize("files", resizable.Points(100)); err != nil {
			t.Errorf("Resize: %v", err)
		}
		if err := f.ctl.Collapse("nope"); err == nil {
			t.Error("Collapse of an unknown panel must fail")
		}
	})
	app.Settle()
	f.want(t, "the controller", 25, 75)
	if last := f.commits[len(f.commits)-1]; last.source != agent.SourceProgrammatic {
		t.Fatalf("controller commit = %+v", last)
	}
	if err := resizable.NewController().SetLayout([]float64{50, 50}); err != primitive.ErrNotMounted {
		t.Fatalf("unmounted SetLayout = %v", err)
	}
}

func TestResizableDisabled(t *testing.T) {
	f := start(t, resizable.Root{View: core.View{Disabled: func() bool { return true }}})
	f.app.Post(func() {
		res := f.bridge.Act(context.Background(), []agent.Step{{Ref: "Editor", Action: "setLayout", Args: []any{40.0, 60.0}}})
		if res.OK {
			t.Error("a disabled group must refuse agents")
		}
	})
	f.app.Settle()
	f.want(t, "a refused change", 30, 70)
	if f.app.Enabled("handle") {
		t.Fatal("the handle of a disabled group must be disabled")
	}
}

func TestResizableFirstChangeReportsTheLayoutBefore(t *testing.T) {
	f := start(t, resizable.Root{AutoSaveID: "first", Step: 20})
	log := contract.Changes(f.app, f.bridge)
	f.app.Focus("handle")
	f.app.Key("right")
	log.Expect(t, contract.ChangeCheck{Label: "Editor", Key: "layout", After: "[35 65]", Reason: "stepKey", Source: "keyboard"})
	for _, ch := range log.All() {
		if fmt.Sprint(ch.Before) != "[30 70]" {
			t.Fatalf("first change before = %v, want [30 70]", ch.Before)
		}
	}
}
