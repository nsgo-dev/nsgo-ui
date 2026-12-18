package toolbar_test

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/toolbar"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func button(id, label string) core.View {
	return core.View{TestID: id, Label: label, OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: label}}}
}

type editorBar struct {
	app      *nsgotest.App
	bridge   *agent.Bridge
	locked   *core.Signal[bool]
	size     *core.Signal[float64]
	selected []string
}

func startEditorBar(t *testing.T) *editorBar {
	t.Helper()
	e := &editorBar{}
	e.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		e.bridge = agent.New(cx, agent.Options{})
		e.locked = core.NewSignal(cx, false)
		e.size = core.NewSignal(cx, 12.0)
		return core.View{Style: core.Style{Width: core.Pt(600), Height: core.Pt(400), AlignItems: core.AlignStart}, Children: []core.Node{
			toolbar.Root{View: core.View{Label: "Editor", Style: core.Style{Direction: core.Row}, Children: []core.Node{
				toolbar.Item{View: button("bold", "Bold")},
				toolbar.Group{View: core.View{TestID: "align", Label: "Align", Disabled: e.locked.Get, Style: core.Style{Direction: core.Row}, Children: []core.Node{
					toolbar.Item{View: button("left", "Left")},
					toolbar.Item{View: button("right", "Right")},
				}}},
				toolbar.Separator{View: core.View{TestID: "sep", Style: core.Style{Width: core.Pt(1)}}},
				toolbar.Link{URL: "https://example.com/help", View: core.View{TestID: "help", Label: "Help", Children: []core.Node{core.Text{Content: "Help"}}}},
				toolbar.Input{View: core.Input{TestID: "find", Label: "Find", Style: core.Style{Width: core.Pt(80)}}},
				numberinput.Root{Value: e.size.Get, OnValueChange: func(v float64, _ *primitive.Details) { e.size.Set(v) }, View: core.View{Label: "Size", Children: []core.Node{
					toolbar.Input{Steps: true, View: core.Input{TestID: "size", Style: core.Style{Width: core.Pt(40)}}, As: func(in core.Input) core.Node {
						return numberinput.Input{View: in}
					}},
				}}},
				menu.Root{
					Label:    "More",
					OnSelect: func(v string, _ *primitive.Details) { e.selected = append(e.selected, v) },
					Children: []core.Node{
						toolbar.Item{View: button("more", "More"), As: func(v core.View) core.Node { return menu.Trigger{View: v} }},
						menu.Content{View: core.View{TestID: "menu", Style: core.Style{Width: core.Pt(100)}, Children: []core.Node{
							menu.Item{Value: "print", View: core.View{TestID: "print", Label: "Print", Style: core.Style{Height: core.Pt(20)}, Children: []core.Node{core.Text{Content: "Print"}}}},
						}}},
					},
				},
			}}},
		}}
	}, contract.Desktop)
	return e
}

func TestToolbarPartsAndKeys(t *testing.T) {
	e := startEditorBar(t)
	app := e.app
	if app.Find("id:align").Props.Role != core.RoleGroup || app.Find("id:help").Props.Role != core.RoleLink {
		t.Fatal("Group is a RoleGroup and Link a RoleLink")
	}
	if v := app.FindMounted("id:sep"); !v.Props.NoFocus {
		t.Fatal("the separator stays out of the focus order")
	}

	app.Focus("id:bold")
	for _, id := range []string{"left", "right", "help", "find"} {
		app.Key("right")
		contract.CheckFocus(t, app, "id:"+id)
	}
	// In the input the arrows move the caret until it reaches an edge.
	app.Type("id:find", "ab")
	app.Key("left")
	contract.CheckFocus(t, app, "id:find")
	app.Select("id:find", 0, 0)
	app.Key("left")
	contract.CheckFocus(t, app, "id:help")
	app.Key("right")
	contract.CheckFocus(t, app, "id:find")
	app.Select("id:find", 1, 1)
	app.Key("right")
	contract.CheckFocus(t, app, "id:find")
	app.Select("id:find", 0, 2)
	app.Key("right")
	contract.CheckFocus(t, app, "id:find")
	app.Select("id:find", 2, 2)
	app.Key("right")
	contract.CheckFocus(t, app, "id:size")

	// Up and Down step the number input inside the toolbar.
	app.Key("up")
	app.Key("up")
	app.Key("down")
	if got := e.size.GetUntracked(); got != 13 {
		t.Fatalf("size = %v, want 13", got)
	}
	contract.CheckFocus(t, app, "id:size")
	app.Select("id:size", 2, 2)
	app.Key("right")
	contract.CheckFocus(t, app, "id:more")

	// Down opens the menu on its trigger.
	app.Key("down")
	if !app.Exists("id:menu") {
		t.Fatal("Down opens a toolbar item's menu")
	}
	contract.CheckFocus(t, app, "id:print")
	app.Key("enter")
	if len(e.selected) != 1 || e.selected[0] != "print" {
		t.Fatalf("selected %v", e.selected)
	}

	// A disabled group's items leave the arrow key order.
	app.Key("escape")
	contract.CheckFocus(t, app, "id:more")
	app.Post(func() { e.locked.Set(true) })
	app.Settle()
	app.Key("home")
	contract.CheckFocus(t, app, "id:bold")
	app.Key("right")
	contract.CheckFocus(t, app, "id:help")
}

func TestToolbarAgentsAndRTL(t *testing.T) {
	e := startEditorBar(t)
	app := e.app
	contract.CheckAgentReady(t, app, e.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Editor", "Bold", "Help"},
		Components: []contract.ComponentCheck{
			{Ref: "Editor > Help", Kind: "link", Actions: []string{"press"}},
			{Ref: "Editor > Bold", Kind: "button", Actions: []string{"press"}},
		},
	})
	app.Post(func() {
		if res := e.bridge.Act(context.Background(), []agent.Step{{Ref: "Editor > Help", Action: "press"}}); !res.OK {
			t.Fatalf("press link: %+v", res)
		}
	})
	app.Settle()

	rtl := contract.PlatformApple.Env()
	rtl.RTL = true
	app.SetEnvironment(rtl)
	app.Focus("id:bold")
	for _, id := range []string{"left", "right", "help", "find"} {
		app.Key("left")
		contract.CheckFocus(t, app, "id:"+id)
	}
	app.Type("id:find", "ab")
	app.Select("id:find", 0, 0)
	app.Key("right")
	contract.CheckFocus(t, app, "id:help")
}

func TestToolbarVerticalFocusableWhenDisabled(t *testing.T) {
	var size *core.Signal[float64]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		size = core.NewSignal(cx, 1.0)
		off := core.View{TestID: "cut", Label: "Cut", Disabled: func() bool { return true }, OnPress: func(core.PressEvent) { t.Error("a disabled item took a press") }, Children: []core.Node{core.Text{Content: "Cut"}}}
		return toolbar.Root{Orientation: primitive.Vertical, FocusableWhenDisabled: true, View: core.View{Label: "Tools", Children: []core.Node{
			toolbar.Item{View: button("copy", "Copy")},
			toolbar.Item{View: off},
			toolbar.Separator{View: core.View{TestID: "sep", Class: "[&[data-orientation=horizontal]]:opacity-50", Style: core.Style{Height: core.Pt(1)}}},
			toolbar.Input{View: core.Input{TestID: "note", Label: "Note"}},
			numberinput.Root{Value: size.Get, OnValueChange: func(v float64, _ *primitive.Details) { size.Set(v) }, View: core.View{Label: "Zoom", Children: []core.Node{
				toolbar.Input{Steps: true, View: core.Input{TestID: "zoom"}, As: func(in core.Input) core.Node { return numberinput.Input{View: in} }},
			}}},
		}}}
	}, contract.Desktop)
	if app.FindMounted("id:sep").Style.Opacity != 0.5 {
		t.Fatal("a vertical toolbar's separator is horizontal")
	}
	app.Focus("id:copy")
	app.Key("down")
	contract.CheckFocus(t, app, "id:cut")
	app.Key("enter")
	app.Key("down")
	contract.CheckFocus(t, app, "id:note")
	app.Key("down")
	contract.CheckFocus(t, app, "id:zoom")
	app.Key("down")
	app.Key("down")
	contract.CheckFocus(t, app, "id:zoom")
	if got := size.GetUntracked(); got != -1 {
		t.Fatalf("a number input in a vertical toolbar keeps Up and Down: %v", got)
	}
	app.Focus("id:note")
	app.Type("id:note", "x")
	app.Select("id:note", 0, 0)
	app.Key("up")
	contract.CheckFocus(t, app, "id:cut")
}
