package meter_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/meter"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMeterValueAndAgent(t *testing.T) {
	var (
		bridge *agent.Bridge
		used   *core.Signal[float64]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		used = core.NewSignal(cx, 128.0)
		return meter.Root{
			Value:   used.Get,
			Max:     512,
			Low:     new(256.0),
			High:    new(448.0),
			Optimum: new(0.0),
			View: core.View{TestID: "disk", Label: "Storage", Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{
				meter.Indicator{View: core.View{TestID: "fill", Style: core.Style{Height: core.Pt(4)}}},
				meter.Value{Text: core.Text{TestID: "text"}},
			}},
		}
	}, contract.Desktop)

	v := app.Find("id:disk")
	if v.Props.Role != core.RoleProgressBar {
		t.Fatalf("role = %v", v.Props.Role)
	}
	if got, want := v.Props.Value, (core.AccessibilityValue{Min: 0, Max: 512, Now: 128, Text: "25%"}); got != want {
		t.Fatalf("value = %+v, want %+v", got, want)
	}
	if w := app.Find("id:fill").Frame.Size.Width; w != 50 {
		t.Fatalf("indicator width = %v, want 50", w)
	}
	if txt := app.Find("id:text").Text; txt != "25%" {
		t.Fatalf("value text = %q", txt)
	}
	contract.CheckPattern(t, app, contract.PatternMeter, contract.PatternOptions{Selector: "id:disk"})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Storage", Kind: "meter", Actions: []string{}, State: map[string]any{
				"value": 128, "min": 0, "max": 512, "low": 256, "high": 448, "optimum": 0,
				"valueText": "25%", "level": "optimum",
			},
		}},
	})

	for _, c := range []struct {
		used  float64
		level string
	}{{300, "suboptimal"}, {500, "critical"}, {900, "critical"}} {
		app.Post(func() { used.Set(c.used) })
		app.Settle()
		app.Post(func() {
			got := bridge.Query(agent.QueryParams{Text: "Storage"}).Components
			if len(got) != 1 || got[0].State["level"] != c.level {
				t.Fatalf("used %v: %+v, want level %s", c.used, got, c.level)
			}
		})
	}
	if now := app.Find("id:disk").Props.Value.Now; now != 512 {
		t.Fatalf("value above Max should clamp, now = %v", now)
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Storage", Action: "setValue", Args: []any{1}}}); res.OK {
			t.Fatal("meter must not take write actions")
		}
	})
}

func TestMeterLevels(t *testing.T) {
	for _, c := range []struct {
		name  string
		m     meter.Root
		value float64
		want  string
	}{
		{"defaults are optimum", meter.Root{}, 0, "optimum"},
		{"defaults at max", meter.Root{}, 100, "optimum"},
		{"medium optimum, low value", meter.Root{Low: new(30.0), High: new(70.0)}, 10, "suboptimal"},
		{"medium optimum, high value", meter.Root{Low: new(30.0), High: new(70.0)}, 90, "suboptimal"},
		{"high optimum, low value", meter.Root{Low: new(30.0), High: new(70.0), Optimum: new(100.0)}, 10, "critical"},
		{"high optimum, at High", meter.Root{Low: new(30.0), High: new(70.0), Optimum: new(100.0)}, 70, "suboptimal"},
		{"High below Low is raised to Low", meter.Root{Low: new(60.0), High: new(40.0)}, 60, "suboptimal"},
		{"custom range", meter.Root{Min: -10, Max: 10, Low: new(-5.0)}, -8, "suboptimal"},
	} {
		if got := c.m.Level(c.value); got != c.want {
			t.Errorf("%s: Level(%v) = %s, want %s", c.name, c.value, got, c.want)
		}
	}
}

func TestMeterLabelTrackLocaleFractionAndRawValue(t *testing.T) {
	var (
		bridge *agent.Bridge
		temp   *core.Signal[float64]
		state  meter.State
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		temp = core.NewSignal(cx, 50.0)
		return meter.Root{
			Value:   temp.Get,
			Min:     0,
			Max:     100,
			Low:     new(20.0),
			High:    new(80.0),
			Optimum: new(50.0),
			Locale:  "fr-FR",
			GetValueLabel: func(formatted string, raw float64) string {
				return fmt.Sprintf("%s / %g°C", formatted, raw)
			},
			View: core.View{
				TestID: "thermal",
				Style:  core.Style{Width: core.Pt(200)},
				Children: []core.Node{
					meter.Label{View: core.View{TestID: "thermal-label", Children: []core.Node{core.Text{Content: "CPU Temperature"}}}},
					meter.Track{View: core.View{TestID: "thermal-track", Style: core.Style{Width: core.Pt(200), Height: core.Pt(6)}, Children: []core.Node{
						meter.Indicator{View: core.View{TestID: "thermal-fill", Style: core.Style{Height: core.Pt(6)}}},
					}}},
					meter.Value{Text: core.Text{TestID: "thermal-text"}},
					core.Dynamic(func(cx *core.Scope) core.Node {
						state = meter.StateOf(cx)
						return core.Text{
							TestID: "thermal-frac",
							ContentFunc: func() string {
								return fmtFloat(state.Fraction()*100) + ":" + state.Level()
							},
						}
					}),
				},
			},
		}
	}, contract.Desktop)

	contract.CheckPattern(t, app, contract.PatternMeter, contract.PatternOptions{Selector: "id:thermal"})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"CPU Temperature"},
		Components: []contract.ComponentCheck{{
			Ref: "CPU Temperature", Kind: "meter", Actions: []string{},
			State: map[string]any{
				"value": 50, "min": 0, "max": 100, "fraction": 0.5,
				"valueText": "50\u00a0% / 50°C", "level": "optimum",
			},
		}},
	})

	if !app.Find("id:thermal-track").Props.NoFocus {
		t.Fatal("Track must not take focus")
	}
	if txt := app.Find("id:thermal-frac").Text; txt != "50:optimum" {
		t.Fatalf("fraction signal text = %q, want %q", txt, "50:optimum")
	}

	// Raw value above Max: fill clamps to 100%, raw value 120 is preserved.
	app.Post(func() { temp.Set(120) })
	app.Settle()
	if w := app.Find("id:thermal-fill").Frame.Size.Width; w != 200 {
		t.Fatalf("clamped indicator width = %v, want 200", w)
	}
	if txt := app.Find("id:thermal-text").Text; txt != "100\u00a0% / 120°C" {
		t.Fatalf("raw value in GetValueLabel = %q, want %q", txt, "100\u00a0% / 120°C")
	}
	if state.Value() != 120 || state.Fraction() != 1 || state.Level() != "suboptimal" {
		t.Fatalf("state at 120 = val:%v frac:%v level:%s", state.Value(), state.Fraction(), state.Level())
	}
	app.Post(func() {
		c := bridge.Query(agent.QueryParams{Text: "CPU Temperature"}).Components
		if len(c) != 1 || c[0].State["value"] != 120.0 || c[0].State["fraction"] != 1.0 {
			t.Fatalf("agent state at 120 = %+v", c)
		}
	})

	// Raw value below Min: fill clamps to 0%, raw value -10 is preserved.
	app.Post(func() { temp.Set(-10) })
	app.Settle()
	if w := app.Find("id:thermal-track").Children[0].Frame.Size.Width; w != 0 {
		t.Fatalf("clamped indicator width at -10 = %v, want 0", w)
	}
	if txt := app.Find("id:thermal-text").Text; txt != "0\u00a0% / -10°C" {
		t.Fatalf("raw value in GetValueLabel at -10 = %q", txt)
	}
	if state.Value() != -10 || state.Fraction() != 0 {
		t.Fatalf("state at -10 = val:%v frac:%v", state.Value(), state.Fraction())
	}
}

func fmtFloat(v float64) string { return fmt.Sprintf("%g", v) }
