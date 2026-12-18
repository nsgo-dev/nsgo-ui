package preferences_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/preferences"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPreferenceUncontrolledPersistCancelAndController(t *testing.T) {
	ctl := preferences.NewController[string]()
	var (
		bridge  *agent.Bridge
		state   preferences.State[string]
		reasons []string
		sources []agent.ChangeSource
		commits []string
		deny    bool
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return preferences.Preference[string]{
			Values:     []string{"compact", "comfortable", "spacious"},
			Default:    "comfortable",
			Key:        "ui.density",
			Controller: ctl,
			OnValueChange: func(next string, d *primitive.Details) {
				reasons = append(reasons, d.Reason.String())
				sources = append(sources, d.Source)
				if deny {
					d.Cancel()
				}
			},
			OnValueCommit: func(v string, _ *primitive.Details) {
				commits = append(commits, v)
			},
			View: core.View{
				TestID: "pref",
				Label:  "Density",
				Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						state = preferences.Of[string](cx)
						return nil
					}),
					preferences.Reset{View: core.View{TestID: "reset", Style: core.Style{Width: core.Pt(80), Height: core.Pt(24)}}},
				},
			},
		}
	}, contract.Desktop)

	// Initial state.
	app.Post(func() {
		if got := state.Get(); got != "comfortable" {
			t.Fatalf("initial = %q, want comfortable", got)
		}
		if state.Stored() {
			t.Fatal("should not be stored initially")
		}
	})
	app.Settle()

	// Controller Set.
	app.Post(func() {
		if err := ctl.Set("compact"); err != nil {
			t.Fatalf("ctl.Set: %v", err)
		}
	})
	app.Settle()

	if v, err := ctl.Value(); err != nil || v != "compact" {
		t.Fatalf("ctl.Value = %q, %v", v, err)
	}
	app.Post(func() {
		if !state.Stored() {
			t.Fatal("should be stored after Set")
		}
		// Reject value outside Values.
		if state.Set("invalid", behavior.ReasonImperative) {
			t.Fatal("allowed value outside Values")
		}
	})
	app.Settle()

	// Cancel change.
	deny = true
	app.Post(func() {
		if err := ctl.Set("spacious"); err != primitive.ErrCanceled {
			t.Fatalf("canceled ctl.Set err = %v, want ErrCanceled", err)
		}
	})
	app.Settle()
	if v, _ := ctl.Value(); v != "compact" {
		t.Fatalf("value changed despite cancel: %q", v)
	}
	deny = false

	// Agent ready + actions.
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{
				Ref:     "Density",
				Kind:    "preference",
				Actions: []string{"setValue", "reset"},
				Items:   []string{"compact", "comfortable", "spacious"},
				State:   map[string]any{"value": "compact", "default": "comfortable", "stored": true},
			},
		},
	})

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Density", Action: "setValue", Args: []any{"spacious"}}})
		if !res.OK {
			t.Fatalf("agent setValue failed: %+v", res.Error)
		}
	})
	app.Settle()
	if v, _ := ctl.Value(); v != "spacious" {
		t.Fatalf("value after agent setValue = %q", v)
	}
	if len(sources) == 0 || sources[len(sources)-1] != agent.SourceAgent {
		t.Fatalf("last source = %v, want SourceAgent", sources)
	}

	// Reset button restores default and clears storage.
	app.Press("id:reset")
	if v, _ := ctl.Value(); v != "comfortable" {
		t.Fatalf("value after reset = %q, want comfortable", v)
	}
	app.Post(func() {
		if state.Stored() {
			t.Fatal("Reset should clear storage")
		}
	})
	app.Settle()

	if !slices.Contains(reasons, behavior.ReasonImperative.String()) || !slices.Contains(reasons, behavior.ReasonReset.String()) {
		t.Fatalf("reasons = %v", reasons)
	}
	if !slices.Equal(commits, []string{"compact", "spacious", "comfortable"}) {
		t.Fatalf("commits = %v", commits)
	}
}

func TestPreferenceControlled(t *testing.T) {
	var sig *core.Signal[int]
	var state preferences.State[int]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		sig = core.NewSignal(cx, 1)
		return preferences.Preference[int]{
			Values:  []int{1, 2, 3},
			Default: 1,
			Value:   sig.Get,
			OnValueChange: func(next int, _ *primitive.Details) {
				sig.Set(next)
			},
			View: core.View{
				Label: "Scale",
				Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						state = preferences.Of[int](cx)
						return nil
					}),
				},
			},
		}
	}, contract.Desktop)

	app.Post(func() {
		if !state.Set(3, behavior.ReasonImperative) {
			t.Fatal("controlled Set returned false")
		}
		if got := state.Get(); got != 3 {
			t.Fatalf("controlled value = %d, want 3", got)
		}
		if !state.Reset() {
			t.Fatal("controlled Reset returned false")
		}
		if got := state.Get(); got != 1 {
			t.Fatalf("after Reset = %d, want 1", got)
		}
	})
	app.Settle()
}

func TestColorSchemeToggleSubtreeSystemAndAgent(t *testing.T) {
	ctl := preferences.NewColorSchemeController()
	var (
		bridge        *agent.Bridge
		cs            preferences.ColorSchemeState
		childCx       *core.Scope
		systemChanges []preferences.ColorSchemeValue
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return preferences.ColorScheme{
			Default:      preferences.ColorSchemeSystem,
			Key:          "app.scheme",
			ApplySubtree: true,
			Controller:   ctl,
			OnSystemChange: func(sys preferences.ColorSchemeValue) {
				systemChanges = append(systemChanges, sys)
			},
			View: core.View{
				TestID: "scheme",
				Label:  "Theme",
				Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						childCx = cx
						cs = preferences.ColorSchemeOf(cx)
						return nil
					}),
					preferences.ColorSchemeToggle{View: core.View{TestID: "toggle", Style: core.Style{Width: core.Pt(80), Height: core.Pt(24)}}},
					preferences.ColorSchemeToggle{IncludeSystem: true, View: core.View{TestID: "cycle", Style: core.Style{Width: core.Pt(80), Height: core.Pt(24)}}},
					preferences.Reset{View: core.View{TestID: "reset", Style: core.Style{Width: core.Pt(80), Height: core.Pt(24)}}},
				},
			},
		}
	}, contract.Desktop)

	// Starts following system (light in Desktop env).
	app.Post(func() {
		if cs.Get() != preferences.ColorSchemeSystem || cs.Resolved() != preferences.ColorSchemeLight || cs.Dark() {
			t.Fatalf("initial: get=%q resolved=%q dark=%v", cs.Get(), cs.Resolved(), cs.Dark())
		}
	})
	app.Settle()

	// Platform switches to dark: Resolved follows and OnSystemChange fires.
	darkEnv := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true}
	app.SetEnvironment(darkEnv)
	app.Post(func() {
		if cs.Resolved() != preferences.ColorSchemeDark || !cs.Dark() {
			t.Fatalf("after platform dark: resolved=%q dark=%v", cs.Resolved(), cs.Dark())
		}
	})
	app.Settle()
	if !slices.Equal(systemChanges, []preferences.ColorSchemeValue{preferences.ColorSchemeDark}) {
		t.Fatalf("systemChanges = %v", systemChanges)
	}

	// Toggle button flips dark -> light.
	app.Press("id:toggle")
	if v, _ := ctl.Value(); v != preferences.ColorSchemeLight {
		t.Fatalf("after toggle = %q, want light", v)
	}
	app.Post(func() {
		if childCx.Dark() {
			t.Fatal("subtree should show light after ApplySubtree")
		}
	})
	app.Settle()

	// Cycle button: light -> dark -> system.
	app.Press("id:cycle")
	if v, _ := ctl.Value(); v != preferences.ColorSchemeDark {
		t.Fatalf("after cycle 1 = %q, want dark", v)
	}
	app.Press("id:cycle")
	if v, _ := ctl.Value(); v != preferences.ColorSchemeSystem {
		t.Fatalf("after cycle 2 = %q, want system", v)
	}

	// Agent ready + setValue + reset.
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{
				Ref:     "Theme",
				Kind:    "colorscheme",
				Actions: []string{"setValue", "reset"},
				Items:   []string{"system", "light", "dark"},
				State:   map[string]any{"value": "system", "resolved": "dark", "dark": true},
			},
		},
	})

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Theme", Action: "setValue", Args: []any{"light"}}})
		if !res.OK {
			t.Fatalf("agent setValue light failed: %+v", res.Error)
		}
	})
	app.Settle()
	if r, _ := ctl.Resolved(); r != preferences.ColorSchemeLight {
		t.Fatalf("resolved after agent = %q", r)
	}

	app.Press("id:reset")
	if v, _ := ctl.Value(); v != preferences.ColorSchemeSystem {
		t.Fatalf("after reset = %q, want system", v)
	}
}
