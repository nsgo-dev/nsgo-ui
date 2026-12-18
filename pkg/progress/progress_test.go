package progress_test

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/progress"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func bar(p progress.Root) progress.Root {
	p.View.Style = core.Style{Width: core.Pt(200)}
	p.View.Children = []core.Node{
		progress.Indicator{View: core.View{TestID: p.View.TestID + "-fill", Style: core.Style{Width: core.Pt(30), Height: core.Pt(4)}}},
		progress.Value{Text: core.Text{TestID: p.View.TestID + "-text"}},
	}
	return p
}

func TestProgressDeterminate(t *testing.T) {
	var (
		bridge *agent.Bridge
		done   *core.Signal[float64]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		done = core.NewSignal(cx, 40.0)
		return core.View{Children: []core.Node{
			bar(progress.Root{Value: done.Get, View: core.View{TestID: "upload", Label: "Upload"}}),
			bar(progress.Root{
				Value:     func() float64 { return 3 },
				Max:       8,
				ValueText: func(value, max float64) string { return fmt.Sprintf("%g of %g files", value, max) },
				View:      core.View{TestID: "files", Label: "Files"},
			}),
		}}
	}, contract.Desktop)

	v := app.Find("id:upload")
	if v.Props.Role != core.RoleProgressBar {
		t.Fatalf("role = %v", v.Props.Role)
	}
	if got, want := v.Props.Value, (core.AccessibilityValue{Min: 0, Max: 100, Now: 40, Text: "40%"}); got != want {
		t.Fatalf("value = %+v, want %+v", got, want)
	}
	if w := app.Find("id:upload-fill").Frame.Size.Width; w != 80 {
		t.Fatalf("indicator width = %v, want 80", w)
	}
	if txt := app.Find("id:upload-text").Text; txt != "40%" {
		t.Fatalf("value text = %q", txt)
	}
	if txt := app.Find("id:files-text").Text; txt != "3 of 8 files" {
		t.Fatalf("custom value text = %q", txt)
	}
	contract.CheckPattern(t, app, contract.PatternProgress, contract.PatternOptions{Selector: "id:upload"})
	contract.CheckPattern(t, app, contract.PatternProgress, contract.PatternOptions{Selector: "id:files"})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Upload", Kind: "progress", Actions: []string{}, State: map[string]any{
				"value": 40, "max": 100, "valueText": "40%", "indeterminate": false, "status": "progressing",
			}},
			{Ref: "Files", Kind: "progress", Actions: []string{}, State: map[string]any{
				"value": 3, "max": 8, "valueText": "3 of 8 files",
			}},
		},
	})

	app.Post(func() { done.Set(120) })
	app.Settle()
	if txt := app.Find("id:upload-text").Text; txt != "100%" {
		t.Fatalf("value above Max should clamp, text = %q", txt)
	}
	if w := app.Find("id:upload-fill").Frame.Size.Width; w != 200 {
		t.Fatalf("indicator width = %v, want 200", w)
	}
	app.Post(func() {
		c := bridge.Query(agent.QueryParams{Text: "Upload"}).Components
		if len(c) != 1 || c[0].State["status"] != "complete" {
			t.Fatalf("status: %+v", c)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Upload", Action: "setValue", Args: []any{10}}}); res.OK {
			t.Fatal("progress must not take write actions")
		}
	})
}

func TestProgressIndeterminate(t *testing.T) {
	var (
		bridge *agent.Bridge
		value  *core.Signal[float64]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		value = core.NewSignal(cx, math.NaN())
		return core.View{Children: []core.Node{
			bar(progress.Root{View: core.View{TestID: "sync", Label: "Sync"}}),
			bar(progress.Root{Value: value.Get, View: core.View{TestID: "load", Label: "Load"}}),
		}}
	}, contract.Desktop)

	for _, id := range []string{"sync", "load"} {
		v := app.Find("id:" + id)
		if !v.Props.Value.NoNow || v.Props.Value.Text != "" {
			t.Fatalf("%s should be indeterminate: %+v", id, v.Props)
		}
		if w := app.Find("id:" + id + "-fill").Frame.Size.Width; w != 30 {
			t.Fatalf("indeterminate indicator should keep the caller's width, got %v", w)
		}
	}
	contract.CheckPattern(t, app, contract.PatternProgress, contract.PatternOptions{Selector: "id:sync"})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Sync", Kind: "progress", Actions: []string{},
			State: map[string]any{"value": nil, "indeterminate": true, "status": "indeterminate", "valueText": ""},
		}},
	})
	app.Post(func() { value.Set(25) })
	app.Settle()
	if v := app.Find("id:load"); v.Props.Value.NoNow || v.Props.Value.Text != "25%" {
		t.Fatalf("load should become determinate: %+v", v.Props)
	}
}

func TestProgressLabelTrackLocaleFractionAndRawValue(t *testing.T) {
	var (
		bridge *agent.Bridge
		done   *core.Signal[float64]
		state  progress.State
		seen   []float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		done = core.NewSignal(cx, 40.0)
		return progress.Root{
			Value:  done.Get,
			Max:    100,
			Locale: "fr-FR",
			GetValueLabel: func(formatted string, raw float64) string {
				seen = append(seen, raw)
				return fmt.Sprintf("%s (%g)", formatted, raw)
			},
			View: core.View{
				TestID: "backup",
				Style:  core.Style{Width: core.Pt(200)},
				Children: []core.Node{
					progress.Label{View: core.View{TestID: "backup-label", Children: []core.Node{core.Text{Content: "Backup"}}}},
					progress.Track{View: core.View{TestID: "backup-track", Style: core.Style{Width: core.Pt(200), Height: core.Pt(6)}, Children: []core.Node{
						progress.Indicator{View: core.View{TestID: "backup-fill", Style: core.Style{Height: core.Pt(6)}}},
					}}},
					progress.Value{Text: core.Text{TestID: "backup-text"}},
					core.Dynamic(func(cx *core.Scope) core.Node {
						state = progress.StateOf(cx)
						return core.Text{
							TestID: "backup-frac",
							ContentFunc: func() string {
								f := state.Fraction()
								if math.IsNaN(f) {
									return "indeterminate"
								}
								return fmt.Sprintf("%.2f:%s", f, state.Status())
							},
						}
					}),
				},
			},
		}
	}, contract.Desktop)

	// Label part names the progress bar for agents without Root.View.Label.
	contract.CheckPattern(t, app, contract.PatternProgress, contract.PatternOptions{Selector: "id:backup"})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Backup"},
		Components: []contract.ComponentCheck{{
			Ref: "Backup", Kind: "progress", Actions: []string{},
			State: map[string]any{
				"value": 40, "max": 100, "fraction": 0.4,
				"valueText": "40\u00a0% (40)", "indeterminate": false, "status": string(progress.Progressing),
			},
		}},
	})

	if app.Find("id:backup-track").Props.NoFocus != true {
		t.Fatal("Track must not take focus")
	}
	if txt := app.Find("id:backup-text").Text; txt != "40\u00a0% (40)" {
		t.Fatalf("localized GetValueLabel text = %q, want %q", txt, "40\u00a0% (40)")
	}
	if txt := app.Find("id:backup-frac").Text; txt != "0.40:progressing" {
		t.Fatalf("fraction signal text = %q, want %q", txt, "0.40:progressing")
	}
	if state.Status() != progress.Progressing || state.Max() != 100 {
		t.Fatalf("state = status:%s max:%v", state.Status(), state.Max())
	}

	// Raw value above Max: fill and fraction clamp, raw value is kept.
	app.Post(func() { done.Set(125) })
	app.Settle()
	if w := app.Find("id:backup-fill").Frame.Size.Width; w != 200 {
		t.Fatalf("clamped indicator width = %v, want 200", w)
	}
	if txt := app.Find("id:backup-text").Text; txt != "100\u00a0% (125)" {
		t.Fatalf("raw value in GetValueLabel = %q, want %q", txt, "100\u00a0% (125)")
	}
	if txt := app.Find("id:backup-frac").Text; txt != "1.00:complete" {
		t.Fatalf("fraction signal at 125 = %q, want %q", txt, "1.00:complete")
	}
	if state.Value() != 125 || state.Fraction() != 1 || state.Status() != progress.Complete {
		t.Fatalf("state at 125 = val:%v frac:%v status:%s", state.Value(), state.Fraction(), state.Status())
	}
	app.Post(func() {
		c := bridge.Query(agent.QueryParams{Text: "Backup"}).Components
		if len(c) != 1 || c[0].State["value"] != 125.0 || c[0].State["fraction"] != 1.0 || c[0].State["status"] != string(progress.Complete) {
			t.Fatalf("agent state at 125 = %+v", c)
		}
	})

	// Raw value below 0: fill and fraction clamp to 0, raw value is kept.
	app.Post(func() { done.Set(-15) })
	app.Settle()
	if w := app.Find("id:backup-track").Children[0].Frame.Size.Width; w != 0 {
		t.Fatalf("clamped indicator width at -15 = %v, want 0", w)
	}
	if txt := app.Find("id:backup-text").Text; txt != "0\u00a0% (-15)" {
		t.Fatalf("raw value in GetValueLabel at -15 = %q", txt)
	}
	if state.Value() != -15 || state.Fraction() != 0 || state.Status() != progress.Progressing {
		t.Fatalf("state at -15 = val:%v frac:%v status:%s", state.Value(), state.Fraction(), state.Status())
	}

	// Indeterminate: Fraction is NaN, Status is Indeterminate, GetValueLabel not called.
	beforeCalls := len(seen)
	app.Post(func() { done.Set(math.NaN()) })
	app.Settle()
	if !math.IsNaN(state.Fraction()) || state.Status() != progress.Indeterminate {
		t.Fatalf("indeterminate state = frac:%v status:%s", state.Fraction(), state.Status())
	}
	if txt := app.Find("id:backup-frac").Text; txt != "indeterminate" {
		t.Fatalf("indeterminate fraction text = %q", txt)
	}
	if len(seen) != beforeCalls {
		t.Fatal("GetValueLabel must not run while indeterminate")
	}
}
