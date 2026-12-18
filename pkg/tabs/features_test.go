package tabs_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tabs"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// marks shows data states as opacities the tests read.
const marks = "[&[data-activation-direction=left]]:opacity-10 [&[data-activation-direction=right]]:opacity-20 [&[data-hovering]]:opacity-30 data-mirror:opacity-40"

func opacity(app *nsgotest.App, id string) float32 { return app.FindMounted("id:" + id).Style.Opacity }

func wideTab(value string) core.Node {
	return tabs.Tab{Value: value, View: core.View{
		TestID: "t-" + value, Label: value,
		Style:    core.Style{Width: core.Pt(80), Height: core.Pt(30)},
		Children: []core.Node{tabs.TabIcon{Mirror: true, View: core.View{TestID: "icon-" + value, Class: marks, Style: core.Style{Width: core.Pt(8), Height: core.Pt(8)}}}},
	}}
}

func TestTabsIndicatorFollowsSelectionAndHover(t *testing.T) {
	var ind *primitive.Indicator
	probe := func(cx *core.Scope) core.Node {
		ind = primitive.IndicatorOf(cx)
		return nil
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return tabs.Root{DefaultValue: "a", View: core.View{Label: "Views", Children: []core.Node{
			tabs.List{View: core.View{TestID: "list", Style: core.Style{Direction: core.Row}, Children: []core.Node{
				wideTab("a"), wideTab("b"), wideTab("c"),
				tabs.Indicator{FollowHover: true, View: core.View{TestID: "ind", Class: marks, Children: []core.Node{core.Func(probe)}}},
			}}},
			tabs.Panel{Value: "a", View: core.View{TestID: "p-a", Class: marks}},
			tabs.Panel{Value: "c", View: core.View{TestID: "p-c", Class: marks}},
		}}}
	}, contract.Desktop)
	app.Settle()

	at := func(tab string) {
		t.Helper()
		app.Settle()
		got, want := app.FindMounted("id:ind").Bounds(), app.Find("id:t-"+tab).Bounds()
		if got != want {
			t.Fatalf("indicator at %+v, want %s's %+v", got, tab, want)
		}
	}
	at("a")
	if v := app.FindMounted("id:ind"); !v.Props.ElementsHidden || !v.Props.NoFocus || opacity(app, "ind") != 1 {
		t.Fatalf("indicator must be hidden, unfocusable and show no direction yet: %+v", v.Props)
	}
	if ind == nil || !ind.Shown() || ind.Rect().Size.Width != 80 {
		t.Fatalf("indicator state = %+v", ind)
	}

	app.Press("id:t-c")
	at("c")
	if opacity(app, "ind") != 0.2 || opacity(app, "p-c") != 0.2 || ind.Direction() != primitive.ActivationRight {
		t.Fatalf("moving right: opacity %v, direction %v", opacity(app, "ind"), ind.Direction())
	}
	app.Press("id:t-a")
	at("a")
	if opacity(app, "ind") != 0.1 || ind.Direction().String() != "left" {
		t.Fatal("moving left must show activation-direction=left")
	}

	app.Hover("id:t-b")
	at("b")
	if opacity(app, "ind") != 0.3 || !ind.Hovered() {
		t.Fatal("FollowHover must follow the hovered tab with data-hovering")
	}
	app.HoverOut()
	at("a")

	// TabIcon is decorative and mirrors in RTL.
	if v := app.FindMounted("id:icon-a"); !v.Props.ElementsHidden || opacity(app, "icon-a") == 0.4 {
		t.Fatal("TabIcon is hidden from assistive technology and not mirrored left to right")
	}
	rtl := contract.PlatformApple.Env()
	rtl.RTL = true
	app.SetEnvironment(rtl)
	if opacity(app, "icon-a") != 0.4 || app.FindMounted("id:icon-a").Style.Transform.ScaleX != -1 {
		t.Fatal("TabIcon with Mirror flips in RTL")
	}
}

func TestTabsRemovingSelectedTab(t *testing.T) {
	var (
		shown   *core.Signal[[]string]
		changes []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		shown = core.NewSignalFunc(cx, []string{"a", "b", "c", "d"}, slices.Equal[[]string])
		return tabs.Root{
			DefaultValue: "b",
			OnValueChange: func(v string, d *primitive.Details) {
				changes = append(changes, v+":"+d.Reason.String()+":"+d.Source.String())
			},
			View: core.View{Label: "Files", Children: []core.Node{
				tabs.List{View: core.View{Children: []core.Node{
					core.Each(shown.Get, func(v string) string { return v }, func(cx *core.Scope, v func() string, _ func() int) core.Node {
						value := v()
						view := core.View{TestID: "t-" + value, Label: value}
						if value == "c" {
							view.Disabled = func() bool { return true }
						}
						return tabs.Tab{Value: value, View: view}
					}),
				}}},
			}},
		}
	}, contract.Desktop)

	remove := func(v string) {
		app.Post(func() {
			shown.Set(slices.DeleteFunc(slices.Clone(shown.GetUntracked()), func(s string) bool { return s == v }))
		})
		app.Settle()
	}
	remove("b")
	if !app.FindMounted("id:t-d").Props.Selected || !slices.Equal(changes, []string{"d:itemRemoved:programmatic"}) {
		t.Fatalf("removing b must select the next enabled tab d: %v", changes)
	}
	remove("a")
	if len(changes) != 1 {
		t.Fatalf("removing an unselected tab changes nothing: %v", changes)
	}
	remove("d")
	if !slices.Equal(changes[1:], []string{":itemRemoved:programmatic"}) {
		t.Fatalf("removing the last enabled tab leaves none selected: %v", changes)
	}
}

func TestTabsLazyPanelKeepsDraftAcrossAgentSwitch(t *testing.T) {
	for _, controlled := range []bool{false, true} {
		t.Run(map[bool]string{false: "uncontrolled", true: "controlled"}[controlled], func(t *testing.T) {
			lazyDraft(t, controlled)
		})
	}
}

// lazyDraft types in a Lazy panel, lets an agent switch away and back.
// A controlled owner stores the value inside OnValueChange.
func lazyDraft(t *testing.T, controlled bool) {
	var (
		bridge *agent.Bridge
		draft  *core.Signal[string]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		root := tabs.Root{DefaultValue: "note"}
		if controlled {
			value := core.NewSignal(cx, "note")
			root.Value = value.Get
			root.OnValueChange = func(v string, _ *primitive.Details) { value.Set(v) }
		}
		root.View = core.View{Label: "Editor", Children: []core.Node{
			tabs.List{View: core.View{Children: []core.Node{
				tabs.Tab{Value: "note", View: core.View{TestID: "t-note", Label: "Note", Children: []core.Node{core.Text{Content: "Note"}}}},
				tabs.Tab{Value: "preview", View: core.View{TestID: "t-preview", Label: "Preview", Children: []core.Node{core.Text{Content: "Preview"}}}},
			}}},
			tabs.Panel{Value: "note", Lazy: true, View: core.View{TestID: "p-note", Children: []core.Node{
				core.Func(func(cx *core.Scope) core.Node {
					// State owned by the panel: lost if it unmounts.
					draft = core.NewSignal(cx, "")
					return core.Input{TestID: "draft", Label: "Draft", Value: draft.Get, OnChange: draft.Set}
				}),
			}}},
			tabs.Panel{Value: "preview", Lazy: true, View: core.View{TestID: "p-preview"}},
		}}
		return root
	}, contract.Desktop)

	app.Type("id:draft", "Hello")
	first := draft
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Editor", Action: "setValue", Args: []any{"Preview"}}}); !res.OK {
			t.Fatalf("setValue: %+v", res)
		}
	})
	app.Settle()
	if app.Exists("id:p-note") || len(app.QueryMounted("id:p-note")) != 1 || len(app.QueryMounted("id:p-preview")) != 1 {
		t.Fatalf("an agent's switch keeps the left lazy panel mounted but hidden: %v %d %v", app.Exists("id:p-note"), len(app.QueryMounted("id:p-note")), app.Exists("id:p-preview"))
	}
	if draft != first || draft.GetUntracked() != "Hello" {
		t.Fatalf("after the agent's switch: %v %q", draft == first, draft.GetUntracked())
	}
	app.Press("id:t-note")
	if draft != first || draft.GetUntracked() != "Hello" {
		t.Fatalf("the draft must survive the agent's switch: %v %q", draft == first, draft.GetUntracked())
	}
	app.Press("id:t-preview")
	if len(app.QueryMounted("id:p-note")) != 0 {
		t.Fatal("a person's switch unmounts a lazy panel as before")
	}
}
