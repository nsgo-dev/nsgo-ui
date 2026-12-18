package slider_test

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/slider"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// layout is a 200-point slider: a Control holding a positioned Track with
// the Indicator and a Thumb per value.
func layout(probe *contract.DataProbe, thumbs int, vertical bool) []core.Node {
	bind := func(v core.View) core.View {
		if probe != nil {
			return probe.Bind(v)
		}
		return v
	}
	control := core.Style{Width: core.Pt(200), Height: core.Pt(20)}
	track := core.Style{Position: core.Relative, FlexGrow: 1}
	if vertical {
		control = core.Style{Width: core.Pt(20), Height: core.Pt(200)}
	}
	kids := []core.Node{slider.Indicator{View: bind(core.View{TestID: "fill"})}}
	for i := range thumbs {
		kids = append(kids, slider.Thumb{Index: i, View: bind(core.View{TestID: []string{"t0", "t1", "t2"}[i], Style: core.Style{Width: core.Pt(10), Height: core.Pt(10)}})})
	}
	return []core.Node{
		slider.Value{View: bind(core.View{TestID: "value"})},
		slider.Control{View: bind(core.View{TestID: "control", Style: control, Children: []core.Node{
			slider.Track{View: bind(core.View{TestID: "track", Style: track, Children: kids})},
		}})},
	}
}

func now(app *nsgotest.App, sel string) float32 { return app.Find(sel).Props.Value.Now }

func TestSliderKeysAndPattern(t *testing.T) {
	var (
		bridge  *agent.Bridge
		commits []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return slider.Root{
			DefaultValue: []float64{50},
			Step:         5,
			LargeStep:    20,
			OnValueCommit: func(v []float64, d *primitive.Details) {
				commits = append(commits, d.Reason.String()+":"+d.Source.String())
			},
			View: core.View{Label: "Volume", Children: layout(nil, 1, false)},
		}
	}, contract.Desktop)
	log := contract.Changes(app, bridge)

	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{Selector: "id:t0"})
	app.Focus("id:t0")
	app.Key("home")
	app.Key("shift+right")
	if got := now(app, "id:t0"); got != 20 {
		t.Fatalf("Shift+Right from 0 went to %v, want the large step 20", got)
	}
	app.Key("pageup")
	if got := now(app, "id:t0"); got != 40 {
		t.Fatalf("Page Up went to %v, want 40", got)
	}
	app.Key("up")
	if got := now(app, "id:t0"); got != 45 {
		t.Fatalf("Up went to %v, want 45", got)
	}
	if got := commits[len(commits)-1]; got != "stepKey:keyboard" {
		t.Fatalf("a key committed %q", got)
	}
	if got := app.Find("id:t0").Props.Value.Text; got != "45" {
		t.Fatalf("value text %q", got)
	}
	if got := app.Find("id:value").Props.Label; got != "45" && !app.Exists("text:45") {
		t.Fatalf("the Value part does not show 45")
	}

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Volume", Kind: "slider", Actions: []string{"setValue", "increment", "decrement"},
			State: map[string]any{"value": 45.0, "min": 0.0, "max": 100.0, "step": 5.0}}},
	})
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Volume", Action: "setValue", Args: []any{72}}}); !res.OK {
			t.Errorf("setValue: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Volume", Action: "increment"}}); !res.OK {
			t.Errorf("increment: %+v", res)
		}
	})
	app.Settle()
	if got := now(app, "id:t0"); got != 75 {
		t.Fatalf("setValue 72 then increment left %v, want 70 + 5", got)
	}
	log.Expect(t, contract.ChangeCheck{Label: "Volume", Key: "value", After: 75, Reason: "imperative", Source: "agent"})
}

func TestSliderPointer(t *testing.T) {
	var (
		value   []float64
		commits int
		probe   *contract.DataProbe
		start   func() float64
		size    func() float64
		pos     func() float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		kids := append(layout(probe, 2, false), core.Func(func(cx *core.Scope) core.Node {
			start, size = primitive.Var(cx, "slider-indicator-start"), primitive.Var(cx, "slider-indicator-size")
			pos = primitive.Var(cx, "slider-thumb-position")
			return nil
		}))
		return slider.Root{
			DefaultValue:  []float64{20, 80},
			OnValueChange: func(v []float64, _ *primitive.Details) { value = v },
			OnValueCommit: func([]float64, *primitive.Details) { commits++ },
			View:          probe.Bind(core.View{TestID: "root", Label: "Price", Children: kids}),
		}
	}, contract.Desktop)

	if start() != 20 || size() != 60 || pos() != 20 {
		t.Fatalf("indicator %v + %v, first thumb at %v; want 20 + 60 and 20", start(), size(), pos())
	}
	probe.CheckData(t, app, "id:root", []string{"slot=slider", "orientation=horizontal"}, "dragging")
	probe.CheckData(t, app, "id:t1", []string{"slot=slider-thumb"})
	probe.CheckData(t, app, "id:fill", []string{"slot=slider-indicator"})
	probe.CheckData(t, app, "id:control", []string{"slot=slider-control"})
	probe.CheckData(t, app, "id:track", []string{"slot=slider-track"})
	probe.CheckData(t, app, "id:value", []string{"slot=slider-value"})

	// The end thumb is nearer 140 points (70).
	app.PressAt("id:control", core.Point{X: 140, Y: 10})
	if !slices.Equal(value, []float64{20, 70}) || commits != 1 {
		t.Fatalf("a track press gave %v after %d commits", value, commits)
	}
	if !app.Find("id:t1").Focused {
		t.Fatal("the moved thumb is not focused")
	}
	// From the start thumb's side, then past the end thumb: it stops there.
	app.DragAt("id:control", core.Point{X: 30, Y: 10}, core.Point{X: 60, Y: 10}, core.Point{X: 190, Y: 10})
	if !slices.Equal(value, []float64{70, 70}) {
		t.Fatalf("a drag past the other thumb gave %v", value)
	}
	if commits != 2 {
		t.Fatalf("a drag committed %d times", commits-1)
	}
	probe.CheckData(t, app, "id:t0", nil, "dragging")
	// A finger takes the start thumb, now below the pointer.
	f := app.Touch("id:control", core.Point{X: 20, Y: 10})
	f.Move(core.Point{X: 60, Y: 10})
	f.Move(core.Point{X: 100, Y: 10})
	probe.CheckData(t, app, "id:t0", []string{"dragging"})
	probe.CheckData(t, app, "id:t1", nil, "dragging")
	f.Lift()
	app.Settle()
	if !slices.Equal(value, []float64{50, 70}) || commits != 3 {
		t.Fatalf("a touch drag gave %v after %d commits", value, commits)
	}
}

func TestSliderThumbsKeepTheirDistance(t *testing.T) {
	var value []float64
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return slider.Root{
			DefaultValue:          []float64{10, 30, 60},
			MinStepsBetweenThumbs: 10,
			OnValueChange:         func(v []float64, _ *primitive.Details) { value = v },
			View:                  core.View{Label: "Stops", Children: layout(nil, 3, false)},
		}
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternMultiThumbSlider, contract.PatternOptions{Items: []string{"id:t0", "id:t1", "id:t2"}})
	app.Focus("id:t1")
	app.Key("home")
	if got := now(app, "id:t1"); got != now(app, "id:t0")+10 {
		t.Fatalf("Home took the middle thumb to %v, want 10 above %v", got, now(app, "id:t0"))
	}
	app.Key("end")
	if got := now(app, "id:t1"); got != now(app, "id:t2")-10 {
		t.Fatalf("End took the middle thumb to %v, want 10 below %v", got, now(app, "id:t2"))
	}
	if v := app.Find("id:t1").Props.Value; v.Min != now(app, "id:t0")+10 || v.Max != now(app, "id:t2")-10 {
		t.Fatalf("the middle thumb reports [%v, %v]", v.Min, v.Max)
	}
	if got := app.Find("id:t1").Props.Label; got != "Stops 2" {
		t.Fatalf("the middle thumb is named %q", got)
	}
	if len(value) != 3 || value[1]-value[0] < 10 || value[2]-value[1] < 10 {
		t.Fatalf("value %v keeps no 10 between the thumbs", value)
	}
}

func TestSliderVerticalAndFormat(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			slider.Root{
				DefaultValue: []float64{0.5}, Max: 1, Step: 0.01, Orientation: primitive.Vertical,
				Format: number.FormatOptions{Percent: true},
				View:   core.View{TestID: "v", Label: "Opacity", Children: layout(nil, 1, true)},
			},
		}}
	}, contract.Desktop)
	if got := app.Find("id:t0").Props.Value.Text; got != "50%" {
		t.Fatalf("formatted value %q", got)
	}
	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{Selector: "id:t0", ForwardKey: "up", BackwardKey: "down"})
	// Min is at the bottom: a press near the top is near the maximum.
	app.PressAt("id:control", core.Point{X: 10, Y: 20})
	if got := now(app, "id:t0"); math.Abs(float64(got)-0.9) > 0.001 {
		t.Fatalf("a press 20 points from the top gave %v, want 0.9", got)
	}
}

func TestSliderHorizontalRTL(t *testing.T) {
	var value []float64
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return slider.Root{DefaultValue: []float64{50}, OnValueChange: func(v []float64, _ *primitive.Details) { value = v },
			View: core.View{Label: "Balance", Children: layout(nil, 1, false)}}
	}, contract.Desktop)
	contract.CheckRTL(t, app, contract.PatternOptions{Selector: "id:t0"})
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
	app.Settle()
	app.PressAt("id:control", core.Point{X: 40, Y: 10})
	if !slices.Equal(value, []float64{80}) {
		t.Fatalf("a press 40 points from the left in RTL gave %v, want 80", value)
	}
}

func TestSliderInvertedAndTrackPress(t *testing.T) {
	var (
		value   []float64
		reasons []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return slider.Root{DefaultValue: []float64{50}, Inverted: true,
			OnValueChange: func(v []float64, d *primitive.Details) { value, reasons = v, append(reasons, d.Reason.String()) },
			View:          core.View{Label: "Balance", Children: layout(nil, 1, false)}}
	}, contract.Desktop)
	// Min is on the right: 40 points from the left is 80.
	app.PressAt("id:control", core.Point{X: 40, Y: 10})
	if !slices.Equal(value, []float64{80}) || reasons[len(reasons)-1] != "trackPress" {
		t.Fatalf("a press 40 points from the left of an inverted slider gave %v for %v, want 80 for trackPress", value, reasons)
	}
	if left := app.Find("id:t0").Bounds().Origin.X; left > 50 {
		t.Fatalf("the thumb of 80 sits %v points from the left, want near 40", left)
	}
	// Right goes toward Min.
	app.Key("right")
	if !slices.Equal(value, []float64{79}) {
		t.Fatalf("Right on an inverted slider gave %v, want 79", value)
	}
}

func TestSliderReadOnlyDisabledAndForm(t *testing.T) {
	var (
		got      form.Values
		readOnly *core.Signal[bool]
		value    []float64
	)
	ctl := form.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		readOnly = core.NewSignal(cx, false)
		return form.Root{Controller: ctl, OnSubmit: func(v form.Values, _ *primitive.Details) { got = v },
			View: core.View{Children: []core.Node{
				slider.Root{Name: "range", DefaultValue: []float64{10, 90}, ReadOnly: readOnly.Get,
					OnValueChange: func(v []float64, _ *primitive.Details) { value = v },
					View:          core.View{Label: "Range", Children: layout(nil, 2, false)}},
			}}}
	}, contract.Desktop)
	app.Focus("id:t0")
	app.Key("right")
	app.Post(func() { ctl.Submit() })
	app.Settle()
	if !slices.Equal(got.All("range"), []any{11.0, 90.0}) {
		t.Fatalf("submitted %v", got.All("range"))
	}
	app.Post(func() { readOnly.Set(true) })
	app.Settle()
	app.Key("right")
	app.PressAt("id:control", core.Point{X: 190, Y: 10})
	if !slices.Equal(value, []float64{11, 90}) {
		t.Fatalf("a read-only slider moved to %v", value)
	}
	app.Post(func() { readOnly.Set(false); ctl.Reset() })
	app.Settle()
	if now(app, "id:t0") != 10 {
		t.Fatal("reset did not restore the default")
	}
}
