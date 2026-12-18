package accordion_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/accordion"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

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
			}, contract.Desktop)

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
	}, contract.Desktop)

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
	}, contract.Desktop)

	app.Key("tab")
	contract.CheckFocus(t, app, "id:t-a")
	app.Key("end")
	app.Key("down")
	contract.CheckFocus(t, app, "id:t-a") // wraps to the first
	app.Key("up")
	contract.CheckFocus(t, app, "id:t-d") // wraps to the last
	if app.Exists("id:c-a") || app.Exists("id:c-d") {
		t.Fatal("arrow keys must not open items")
	}

	// The pattern ends with Space opening the first closed item.
	contract.CheckPattern(t, app, contract.PatternAccordion, contract.PatternOptions{
		Items:    []string{"id:t-a", "id:t-b", "id:t-c", "id:t-d"},
		Disabled: []string{"id:t-b"},
	})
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
	}, contract.Desktop)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		HiddenLabels: []string{"Email", "Wipe"},
		Components: []contract.ComponentCheck{{
			Ref: "Settings", Kind: "accordion", Items: []string{"account", "locked", "about"},
			Actions: []string{"close", "open", "setValue", "toggle"},
		}},
	})

	app.Post(func() {
		if items := bridge.Snapshot()[0].Items; !items[1].Disabled || items[2].Label != "About" {
			t.Fatalf("items = %+v", items)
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

		bridge.Act(context.Background(), []agent.Step{{Ref: "Wipe", Action: "press"}})
	})
	app.Settle()
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Email", Action: "setValue", Args: []any{"a@b.c"}},
			Shown: []string{"id:c-account"},
		}},
	})
	if email.GetUntracked() != "a@b.c" {
		t.Fatalf("email = %q after the reveal", email.GetUntracked())
	}
	if app.Exists("id:c-locked") {
		t.Fatal("reveal opened a disabled item")
	}
}

func TestContentAnimatesAndReturnsFocus(t *testing.T) {
	grow := core.Style{Transition: core.Transition{Duration: 200 * time.Millisecond, Properties: core.TransitionLayout}}
	ctl := accordion.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		item := func(value, title string) core.Node {
			return accordion.Item{Value: value, View: core.View{Children: []core.Node{
				accordion.Trigger{View: core.View{TestID: "t-" + value, Label: title, Children: text(title)}},
				accordion.Content{View: core.View{TestID: "c-" + value, Style: grow, Children: []core.Node{
					core.View{TestID: "f-" + value, Label: title + " field", Focusable: func() bool { return true }, OnPress: func(core.PressEvent) {},
						Style: core.Style{Height: core.Pt(40)}},
				}}},
			}}}
		}
		return accordion.Root{Controller: ctl, DefaultValue: []string{"a"}, View: core.View{Style: core.Style{Width: core.Pt(300)}, Children: []core.Node{
			item("a", "Alpha"), item("b", "Beta"),
		}}}
	}, contract.Desktop, nsgotest.Offscreen())

	// Opening b outside a step: b grows while a shrinks, both shown.
	app.Post(func() { _ = ctl.SetValue([]string{"b"}) })
	app.Settle()
	if !app.Exists("id:c-a") || !app.Exists("id:c-b") || !app.Find("id:c-a").Style.Clip || !app.Find("id:c-a").Props.ElementsHidden {
		t.Fatal("a closing item left before its exit ended, or is not clipped and hidden")
	}
	app.Advance(300 * time.Millisecond)
	if app.Exists("id:c-a") || app.Find("id:c-b").Frame.Size.Height != 40 || app.Find("id:c-b").Style.Clip {
		t.Fatalf("after the transitions: a shown=%v, b frame=%v", app.Exists("id:c-a"), app.Find("id:c-b").Frame)
	}

	// Closing b with the focus inside sends it to b's trigger.
	app.Focus("id:f-b")
	app.Post(func() { _ = ctl.SetValue([]string{"a"}) })
	app.Settle()
	if !app.Find("id:t-b").Focused {
		t.Fatal("closing with the focus inside did not focus the item's trigger")
	}
}

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }
