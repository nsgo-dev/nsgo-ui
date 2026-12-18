package primitive_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var densities = []string{"comfortable", "compact"}

// densityPicker is a radio group bound to a density preference.
func densityPicker(p *primitive.Preference[string]) core.Node {
	var items []core.Node
	for _, d := range densities {
		items = append(items, radiogroup.Item{Value: d, View: core.View{TestID: d, Label: d, Style: core.Style{Height: core.Pt(20)}}})
	}
	return radiogroup.Root{
		View:          core.View{Label: "Density", Children: items},
		Value:         p.Get,
		OnValueChange: p.Change,
	}
}

func TestPreferenceRestoresAndStores(t *testing.T) {
	var log []string
	var p *primitive.Preference[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		p = primitive.NewPreference(cx, primitive.PreferenceOptions[string]{
			Values: densities, Default: "comfortable", Key: "density",
			OnValueChange: func(v string, d *primitive.Details) {
				log = append(log, v+":"+d.Reason.String()+":"+d.Source.String())
			},
		})
		return densityPicker(p)
	}, contract.Desktop, nsgotest.Storage(map[string]string{"density": `"compact"`}))

	// The stored choice is restored as the preference is made.
	if p.Peek() != "compact" || !slices.Equal(log, []string{"compact:restore:user"}) {
		t.Fatalf("restore: %q %v", p.Peek(), log)
	}
	if !app.Find("id:compact").Props.Checked {
		t.Fatal("the radio does not show the restored choice")
	}

	// A press goes through the radio group to the preference and the
	// storage, with the press's source.
	log = nil
	app.Press("id:comfortable")
	if p.Peek() != "comfortable" || !slices.Equal(log, []string{"comfortable:itemPress:touch"}) {
		t.Fatalf("press: %q %v", p.Peek(), log)
	}
	if raw, _ := app.Storage().GetItem("density"); raw != `"comfortable"` {
		t.Fatalf("stored %q", raw)
	}

	// A value outside Values, or the current one, is refused.
	if p.Set("tiny", 0) || p.Set("comfortable", 0) {
		t.Fatal("Set took a value it should refuse")
	}

	// Reset goes back to the default and forgets the entry.
	p.Set("compact", 0)
	log = nil
	if !p.Reset() || p.Peek() != "comfortable" || p.Stored() || !slices.Equal(log, []string{"comfortable:reset:user"}) {
		t.Fatalf("reset: %q stored %v %v", p.Peek(), p.Stored(), log)
	}
}

func TestPreferenceCancel(t *testing.T) {
	var p *primitive.Preference[string]
	locked := true
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		p = primitive.NewPreference(cx, primitive.PreferenceOptions[string]{
			Values: densities, Default: "comfortable", Key: "density",
			OnValueChange: func(v string, d *primitive.Details) {
				if locked {
					d.Cancel()
				}
			},
		})
		return densityPicker(p)
	}, contract.Desktop, nsgotest.Storage(map[string]string{"density": `"compact"`}))

	// A canceled restore keeps the default and leaves the entry.
	if p.Peek() != "comfortable" {
		t.Fatalf("canceled restore: %q", p.Peek())
	}
	if raw, _ := app.Storage().GetItem("density"); raw != `"compact"` {
		t.Fatalf("a canceled restore changed the entry: %q", raw)
	}
	// A canceled press keeps the radio where it was.
	app.Press("id:compact")
	if p.Peek() != "comfortable" || app.Find("id:compact").Props.Checked {
		t.Fatal("a canceled press changed the choice")
	}
	locked = false
	app.Press("id:compact")
	if p.Peek() != "compact" {
		t.Fatalf("press: %q", p.Peek())
	}
}

func TestPreferenceFollowsOtherWindows(t *testing.T) {
	var main, other *primitive.Preference[string]
	var otherLog []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		main = primitive.NewPreference(cx, primitive.PreferenceOptions[string]{Values: densities, Default: "comfortable", Key: "density"})
		cx.OpenWindow(core.WindowOptions{Title: "Other"}, func(cx *core.Scope) core.Node {
			other = primitive.NewPreference(cx, primitive.PreferenceOptions[string]{
				Values: densities, Default: "comfortable", Key: "density",
				OnValueChange: func(v string, d *primitive.Details) { otherLog = append(otherLog, v+":"+d.Reason.String()) },
			})
			return core.View{}
		})
		return densityPicker(main)
	}, contract.Desktop)

	app.Press("id:compact")
	if other.Peek() != "compact" || !slices.Equal(otherLog, []string{"compact:storageSync"}) {
		t.Fatalf("other window: %q %v", other.Peek(), otherLog)
	}
	// Removing the entry elsewhere takes both back to the default.
	app.Post(func() { other.Reset() })
	app.Settle()
	if main.Peek() != "comfortable" {
		t.Fatalf("main after the other's reset: %q", main.Peek())
	}
	// An entry that does not read as a value is the default.
	app.Post(func() { app.Storage().SetItem("density", `"huge"`) })
	app.Settle()
	if main.Peek() != "comfortable" || other.Peek() != "comfortable" {
		t.Fatal("a bad entry was taken")
	}
}

func TestPreferenceThroughAgent(t *testing.T) {
	var p *primitive.Preference[string]
	var bridge *agent.Bridge
	var log []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		p = primitive.NewPreference(cx, primitive.PreferenceOptions[string]{
			Values: densities, Default: "comfortable", Key: "density",
			OnValueChange: func(v string, d *primitive.Details) { log = append(log, d.Reason.String()+":"+d.Source.String()) },
		})
		return densityPicker(p)
	}, contract.Desktop)
	changes := contract.Changes(app, bridge)
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Density", Action: "setValue", Args: []any{"compact"}}}); !res.OK {
			t.Errorf("act: %+v", res.Error)
		}
	})
	app.Settle()
	if p.Peek() != "compact" || !slices.Contains(log, behavior.ReasonImperative.String()+":agent") {
		t.Fatalf("agent: %q %v", p.Peek(), log)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Density", After: "compact", Source: "agent"})
}

func TestPreferenceSaveFailureKeepsTheChoice(t *testing.T) {
	var p *primitive.Preference[string]
	big := string(make([]byte, core.StorageQuota))
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		p = primitive.NewPreference(cx, primitive.PreferenceOptions[string]{Values: []string{"a", big}, Default: "a", Key: "k"})
		return core.View{}
	})
	if !p.Set(big, 0) || p.Peek() != big || p.SaveErr() == nil {
		t.Fatalf("a choice that does not fit: err %v", p.SaveErr())
	}
	p.Set("a", 0)
	if p.SaveErr() != nil {
		t.Fatalf("a choice that fits: %v", p.SaveErr())
	}
}

func TestColorScheme(t *testing.T) {
	var c *primitive.ColorScheme
	var root *core.Scope
	var system []primitive.ColorSchemeValue
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		root = cx
		c = primitive.NewColorScheme(cx, primitive.ColorSchemeOptions{
			Key: "scheme", Apply: true,
			OnSystemChange: func(v primitive.ColorSchemeValue) { system = append(system, v) },
		})
		return core.View{}
	}, nsgotest.Environment(env))

	if c.Peek() != primitive.ColorSchemeSystem || c.System() != primitive.ColorSchemeDark || c.Resolved() != primitive.ColorSchemeDark {
		t.Fatalf("start: %q %q %q", c.Peek(), c.System(), c.Resolved())
	}
	// The platform turning light is followed while the choice is system.
	env.Dark = false
	app.SetEnvironment(env)
	if c.Resolved() != primitive.ColorSchemeLight || !slices.Equal(system, []primitive.ColorSchemeValue{primitive.ColorSchemeLight}) {
		t.Fatalf("system light: %q %v", c.Resolved(), system)
	}
	// Choosing dark shows dark, forcing the app's appearance, and stays.
	app.Post(func() { c.Set(primitive.ColorSchemeDark, behavior.ReasonItemPress) })
	app.Settle()
	var appearance core.Appearance
	var dark bool
	app.Post(func() { appearance, dark = root.Env().Appearance(), root.Env().Dark() })
	app.Settle()
	if c.Resolved() != primitive.ColorSchemeDark || appearance != core.AppearanceDark || !dark {
		t.Fatalf("dark: %q appearance %v dark %v", c.Resolved(), appearance, dark)
	}
	if raw, _ := app.Storage().GetItem("scheme"); raw != `"dark"` {
		t.Fatalf("stored %q", raw)
	}
	// Back to system follows the platform again.
	app.Post(func() { c.Set(primitive.ColorSchemeSystem, 0) })
	app.Settle()
	app.Post(func() { appearance = root.Env().Appearance() })
	app.Settle()
	if appearance != core.AppearanceSystem || c.Resolved() != primitive.ColorSchemeLight {
		t.Fatalf("system again: %v %q", appearance, c.Resolved())
	}
}
