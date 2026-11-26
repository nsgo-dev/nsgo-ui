package progress_test

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/progress"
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
