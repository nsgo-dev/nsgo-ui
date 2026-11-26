package toolbar_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/toolbar"
)

var desktopEnv = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

func TestToolbarPatternRTLAndAgent(t *testing.T) {
	var (
		bridge  *agent.Bridge
		pressed []string
	)
	press := func(name string) func(core.PressEvent) {
		return func(core.PressEvent) { pressed = append(pressed, name) }
	}
	item := func(id, label string, disabled bool) core.Node {
		v := core.View{TestID: id, Label: label, OnPress: press(id), Children: []core.Node{core.Text{Content: label}}}
		if disabled {
			v.Disabled = func() bool { return true }
		}
		return toolbar.Item{View: v}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			toolbar.Root{View: core.View{TestID: "fmt", Label: "Formatting", Children: []core.Node{
				item("bold", "Bold", false),
				item("italic", "Italic", true),
				item("under", "Underline", false),
			}}},
			toolbar.Root{View: core.View{Label: "Alignment", Children: []core.Node{
				item("left", "Bold", false),
				item("right", "Right", false),
			}}},
		}}
	}, desktopEnv)

	if r := app.Find("id:fmt").Props.Role; r != core.RoleToolbar {
		t.Fatalf("root role = %v", r)
	}
	opts := contract.PatternOptions{
		Items:    []string{"id:bold", "id:italic", "id:under"},
		Disabled: []string{"id:italic"},
	}
	contract.CheckPattern(t, app, contract.PatternToolbar, opts)
	contract.CheckRTL(t, app, opts)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Formatting", "Alignment", "Underline"},
	})

	app.Focus("id:bold")
	app.Key("end")
	if !app.Find("id:under").Focused {
		t.Fatal("End should focus the last enabled item")
	}
	app.Focus("id:left")
	if app.Find("id:bold").Props.Focusable == app.Find("id:under").Props.Focusable {
		t.Fatal("toolbar must keep exactly one Tab stop")
	}
	if !app.Find("id:under").Props.Focusable {
		t.Fatal("toolbar should remember the last focused item as its Tab stop")
	}

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Bold", Action: "press"}})
		if res.OK || res.Error == nil || res.Error.Code != "ambiguous" {
			t.Fatalf("duplicate labels should be ambiguous: %+v", res)
		}
		res = bridge.Act(context.Background(), []agent.Step{
			{Ref: "Formatting > Bold", Action: "press"},
			{Ref: "Alignment > Bold", Action: "press"},
		})
		if !res.OK {
			t.Fatalf("section-qualified press: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Italic", Action: "press"}}); res.OK || res.Error.Code != "disabled" {
			t.Fatalf("disabled item pressed: %+v", res)
		}
		for _, c := range bridge.Snapshot() {
			if c.Label == "Underline" && (c.Component != "button" || c.Section != "Formatting") {
				t.Fatalf("item component = %+v", c)
			}
		}
	})
	app.Settle()
	if !slices.Equal(pressed, []string{"bold", "left"}) {
		t.Fatalf("pressed = %v", pressed)
	}
}

func TestToolbarVerticalAndDisabled(t *testing.T) {
	var disabled *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		return toolbar.Root{
			Orientation: primitive.Vertical,
			View: core.View{Label: "Tools", Disabled: disabled.Get, Children: []core.Node{
				toolbar.Item{View: core.View{TestID: "a", Label: "A", Children: []core.Node{core.Text{Content: "A"}}}},
				toolbar.Item{View: core.View{TestID: "b", Label: "B", Children: []core.Node{core.Text{Content: "B"}}}},
			}},
		}
	}, desktopEnv)

	app.Focus("id:a")
	app.Key("right")
	if !app.Find("id:a").Focused {
		t.Fatal("vertical toolbar must ignore Right")
	}
	app.Key("down")
	if !app.Find("id:b").Focused {
		t.Fatal("Down should move focus")
	}
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if app.Enabled("id:a") || app.Enabled("id:b") {
		t.Fatal("disabled root must disable its items")
	}
}
