package accordion_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/accordion"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/primitive"
)

var desktopEnv = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

type section struct {
	value, title string
	disabled     bool
	body         core.Node
}

func sections(list ...section) []core.Node {
	var out []core.Node
	for _, s := range list {
		body := s.body
		if body == nil {
			body = core.Text{Content: s.title + " body"}
		}
		out = append(out, accordion.Item{
			Value: s.value,
			View: core.View{Disabled: func() bool { return s.disabled }, Children: []core.Node{
				accordion.Trigger{View: core.View{TestID: "t-" + s.value, Label: s.title, Children: []core.Node{core.Text{Content: s.title}}}},
				accordion.Content{View: core.View{TestID: "c-" + s.value, Children: []core.Node{body}}},
			}},
		})
	}
	return out
}

var abc = []section{{value: "a", title: "Alpha"}, {value: "b", title: "Beta", disabled: true}, {value: "c", title: "Gamma"}}

func TestSingleModeAndCollapsible(t *testing.T) {
	for _, collapsible := range []bool{false, true} {
		t.Run(fmt.Sprint("collapsible=", collapsible), func(t *testing.T) {
			var seen [][]string
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return accordion.Root{
					DefaultValue:  []string{"a"},
					Collapsible:   collapsible,
					OnValueChange: func(v []string, _ *primitive.Details) { seen = append(seen, v) },
					View:          core.View{Children: sections(abc...)},
				}
			}, desktopEnv)

			if !app.Find("id:t-a").Props.Expanded || !app.Exists("id:c-a") || app.Exists("id:c-c") {
				t.Fatal("default item a should be the only open one")
			}
			if !app.Find("id:t-b").Props.Disabled {
				t.Fatal("item b should be disabled")
			}
			app.Press("id:t-c")
			if app.Exists("id:c-a") || !app.Exists("id:c-c") || app.Find("id:t-a").Props.Expanded {
				t.Fatal("opening c should close a in single mode")
			}
			app.Press("id:t-c")
			if got := app.Exists("id:c-c"); got == collapsible {
				t.Fatalf("pressing the open item: still open=%v, collapsible=%v", got, collapsible)
			}
			want := [][]string{{"c"}}
			if collapsible {
				want = append(want, []string{})
			}
			if !slices.EqualFunc(seen, want, func(a, b []string) bool { return slices.Equal(a, b) }) {
				t.Fatalf("changes = %v, want %v", seen, want)
			}
		})
	}
}

func TestMultipleControlledAndCancel(t *testing.T) {
	var (
		value *core.Signal[[]string]
		veto  bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
		return accordion.Root{
			Multiple: true,
			Value:    value.Get,
			OnValueChange: func(v []string, d *primitive.Details) {
				if veto {
					d.Cancel()
					return
				}
				value.Set(v)
			},
			View: core.View{Children: sections(abc...)},
		}
	}, desktopEnv)

	app.Press("id:t-a")
	app.Press("id:t-c")
	if got := value.GetUntracked(); !slices.Equal(got, []string{"a", "c"}) || !app.Exists("id:c-a") || !app.Exists("id:c-c") {
		t.Fatalf("multiple value = %v", got)
	}
	veto = true
	app.Press("id:t-a")
	if !app.Exists("id:c-a") {
		t.Fatal("canceled close applied")
	}
	veto = false
	app.Press("id:t-a")
	if got := value.GetUntracked(); !slices.Equal(got, []string{"c"}) || app.Exists("id:c-a") {
		t.Fatalf("after closing a value = %v", got)
	}
	app.Post(func() { value.Set([]string{"a"}) })
	app.Settle()
	if !app.Exists("id:c-a") || app.Exists("id:c-c") {
		t.Fatal("controlled value not reflected")
	}
}

func TestKeyboardNavigatesTriggers(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return accordion.Root{
			View: core.View{Children: sections(append(slices.Clone(abc), section{value: "d", title: "Delta"})...)},
		}
	}, desktopEnv)

	focused := func(id string) bool { return app.Find("id:" + id).Focused }
	app.Key("tab")
	if !focused("t-a") {
		t.Fatal("Tab should focus the first trigger")
	}
	app.Key("down")
	if !focused("t-c") {
		t.Fatal("Down should skip the disabled trigger")
	}
	app.Key("end")
	if !focused("t-d") {
		t.Fatal("End should focus the last trigger")
	}
	app.Key("down")
	if !focused("t-a") {
		t.Fatal("Down on the last trigger should wrap to the first")
	}
	app.Key("up")
	if !focused("t-d") {
		t.Fatal("Up on the first trigger should wrap to the last")
	}
	app.Key("home")
	if !focused("t-a") {
		t.Fatal("Home should focus the first trigger")
	}
	if app.Exists("id:c-a") || app.Exists("id:c-d") {
		t.Fatal("arrow keys must not open items")
	}
	app.Key("space")
	if !app.Exists("id:c-a") {
		t.Fatal("Space on a trigger should open its item")
	}
}

func TestAgentActionsItemsAndReveals(t *testing.T) {
	var (
		bridge *agent.Bridge
		email  *core.Signal[string]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		email = core.NewSignal(cx, "")
		return accordion.Root{
			Multiple: true,
			View: core.View{Label: "Settings", Children: sections(
				section{value: "account", title: "Account", body: nsgoui.Input{Label: "Email", Value: email.Get, OnChange: email.Set}},
				section{value: "locked", title: "Locked", disabled: true, body: nsgoui.Button{Label: "Wipe"}},
				section{value: "about", title: "About"},
			)},
		}
	}, desktopEnv)

	app.Post(func() {
		snap := bridge.Snapshot()
		if len(snap) != 1 {
			t.Fatalf("hidden item controls should not be visible: %+v", snap)
		}
		c := snap[0]
		wantItems := []agent.Item{{Value: "account", Label: "Account"}, {Value: "locked", Label: "Locked", Disabled: true}, {Value: "about", Label: "About"}}
		if c.Component != "accordion" || c.Label != "Settings" || !slices.Equal(c.Items, wantItems) ||
			!slices.Equal(c.Actions, []string{"close", "open", "setValue", "toggle"}) {
			t.Fatalf("component = %+v", c)
		}

		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Settings", Action: "open", Args: []any{"About"}},
			{Ref: "Settings", Action: "toggle", Args: []any{"account"}},
		})
		if !res.OK || len(res.Changes) != 2 || res.Changes[1].Source != "agent" ||
			fmt.Sprint(res.Changes[1].After) != "[about account]" {
			t.Fatalf("open/toggle: %+v", res)
		}
		res = bridge.Act(context.Background(), []agent.Step{
			{Ref: "Settings", Action: "close", Args: []any{"about"}},
			{Ref: "Settings", Action: "setValue", Args: []any{""}},
			{Ref: "Settings", Action: "expect", Args: []any{"[]"}},
		})
		if !res.OK {
			t.Fatalf("close/setValue: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Settings", Action: "open", Args: []any{"locked"}}}); res.OK {
			t.Fatal("disabled item opened")
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Settings", Action: "open", Args: []any{"nope"}}}); res.OK {
			t.Fatal("unknown item opened")
		}

		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Email", Action: "setValue", Args: []any{"a@b.c"}}})
		if !res.OK || email.GetUntracked() != "a@b.c" {
			t.Fatalf("reveal account: %+v", res)
		}
		bridge.Act(context.Background(), []agent.Step{{Ref: "Wipe", Action: "press"}})
	})
	app.Settle()
	if !app.Exists("id:c-account") {
		t.Fatal("reveal should open the item holding the target")
	}
	if app.Exists("id:c-locked") {
		t.Fatal("reveal opened a disabled item")
	}
}
