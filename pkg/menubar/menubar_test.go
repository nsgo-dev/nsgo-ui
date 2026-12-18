package menubar_test

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/menubar"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func disabled() bool { return true }

func barItem(id, label string) core.View {
	return core.View{TestID: id, Label: label, Style: core.Style{Width: core.Pt(80), Height: core.Pt(28)},
		Children: []core.Node{core.Text{Content: label}}}
}

func row(id, label string) core.View {
	return core.View{TestID: id, Label: label, Style: core.Style{Width: core.Pt(120), Height: core.Pt(24)},
		Children: []core.Node{core.Text{Content: label}}}
}

func sampleMenubar(cx *core.Scope, opts menubar.Root, wrap *core.Signal[bool], onSelect func(string, *primitive.Details)) core.Node {
	if wrap == nil {
		wrap = core.NewSignal(cx, false)
	}
	v := opts.View
	if v.TestID == "" {
		v.TestID = "bar"
	}
	if v.Label == "" {
		v.Label = "App"
	}
	dir := core.Row
	if opts.Orientation == primitive.Vertical {
		dir = core.Column
	}
	v.Style = core.Style{Direction: dir, Gap: 4}
	v.Children = []core.Node{
		menu.Root{Label: "File", OnSelect: onSelect, Children: []core.Node{
			menu.Trigger{View: barItem("file", "File")},
			menu.Content{View: core.View{TestID: "file-menu", Children: []core.Node{
				menu.Item{Value: "new", View: row("file-new", "New")},
				menu.Sub{Label: "Recent", Children: []core.Node{
					menu.SubTrigger{Value: "recent", View: row("file-recent", "Recent")},
					menu.SubContent{View: core.View{TestID: "recent-menu", Children: []core.Node{
						menu.Item{Value: "doc1", View: row("recent-doc1", "Doc 1")},
					}}},
				}},
				menu.Item{Value: "quit", View: row("file-quit", "Quit")},
			}}},
		}},
		menu.Root{Label: "Disabled", Children: []core.Node{
			menu.Trigger{View: core.View{TestID: "dis", Label: "Disabled", Disabled: disabled,
				Style:    core.Style{Width: core.Pt(80), Height: core.Pt(28)},
				Children: []core.Node{core.Text{Content: "Disabled"}}}},
			menu.Content{View: core.View{TestID: "dis-menu", Children: []core.Node{
				menu.Item{Value: "none", View: row("dis-none", "None")},
			}}},
		}},
		menu.Root{Label: "Edit", OnSelect: onSelect, Children: []core.Node{
			menu.Trigger{View: barItem("edit", "Edit")},
			menu.Content{View: core.View{TestID: "edit-menu", Children: []core.Node{
				menu.Item{Value: "undo", View: row("edit-undo", "Undo")},
				menu.CheckboxItem{Value: "wrap", Checked: wrap.Get,
					OnCheckedChange: func(v bool, _ *primitive.Details) { wrap.Set(v) },
					View:            row("edit-wrap", "Word wrap")},
			}}},
		}},
		menu.Root{Label: "View", OnSelect: onSelect, Children: []core.Node{
			menu.Trigger{View: barItem("view-trigger", "View")},
			menu.Content{View: core.View{TestID: "view-menu", Children: []core.Node{
				menu.Item{Value: "zoom", View: row("view-zoom", "Zoom")},
			}}},
		}},
	}
	opts.View = v
	return opts
}

func TestMenubarContractAndRTL(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return sampleMenubar(cx, menubar.Root{}, nil, nil)
	}, contract.Desktop)

	contract.CheckPattern(t, app, contract.PatternMenubar, contract.PatternOptions{
		Selector:   "bar",
		Items:      []string{"file", "dis", "edit", "view-trigger"},
		Disabled:   []string{"dis"},
		Content:    "file-menu",
		SubItems:   []string{"file-new", "file-recent", "file-quit"},
		SubContent: "edit-menu",
	})

	contract.CheckRTL(t, app, contract.PatternOptions{
		Items:    []string{"file", "dis", "edit", "view-trigger"},
		Disabled: []string{"dis"},
	})
}

func TestMenubarKeyboardHoverAndSubmenu(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return sampleMenubar(cx, menubar.Root{}, nil, nil)
	}, contract.Desktop)

	// Hovering while closed does not open a menu.
	app.Hover("file")
	if app.Exists("file-menu") {
		t.Fatal("hovering a trigger while menubar is closed should not open menu")
	}

	// Up opens at the last item.
	app.Focus("file")
	app.Key("up")
	if !app.Exists("file-menu") {
		t.Fatal("Up on trigger did not open menu")
	}
	contract.CheckFocus(t, app, "file-quit")

	// Hovering another trigger while open switches menus immediately.
	app.Hover("edit")
	if app.Exists("file-menu") || !app.Exists("edit-menu") {
		t.Fatalf("hover switch: file=%v edit=%v, want false/true", app.Exists("file-menu"), app.Exists("edit-menu"))
	}

	// Escape closes Edit and returns focus to Edit trigger.
	app.Key("escape")
	if app.Exists("edit-menu") {
		t.Fatal("Escape did not close Edit menu")
	}
	contract.CheckFocus(t, app, "edit")

	// Submenu interaction inside menubar: Right opens submenu, Left closes submenu only,
	// second Left switches to previous menubar menu (View, wrapping around).
	app.Key("left")
	contract.CheckFocus(t, app, "file")
	app.Key("down")
	contract.CheckFocus(t, app, "file-new")
	app.Key("down")
	contract.CheckFocus(t, app, "file-recent")
	app.Key("right")
	if !app.Exists("recent-menu") {
		t.Fatal("Right on SubTrigger did not open submenu")
	}
	contract.CheckFocus(t, app, "recent-doc1")

	// Left inside submenu closes only the submenu.
	app.Key("left")
	if app.Exists("recent-menu") || !app.Exists("file-menu") {
		t.Fatalf("Left in submenu: recent=%v file=%v, want false/true", app.Exists("recent-menu"), app.Exists("file-menu"))
	}
	contract.CheckFocus(t, app, "file-recent")

	// Right inside submenu on a regular item switches to next menubar menu (Edit).
	app.Key("right")
	contract.CheckFocus(t, app, "recent-doc1")
	app.Key("right")
	if app.Exists("file-menu") || app.Exists("recent-menu") || !app.Exists("edit-menu") {
		t.Fatalf("Right on submenu item: file=%v recent=%v edit=%v, want false/false/true",
			app.Exists("file-menu"), app.Exists("recent-menu"), app.Exists("edit-menu"))
	}
	contract.CheckFocus(t, app, "edit-undo")

	// Left on top-level Edit switches back to File.
	app.Key("left")
	if app.Exists("edit-menu") || !app.Exists("file-menu") {
		t.Fatalf("Left on Edit: edit=%v file=%v, want false/true", app.Exists("edit-menu"), app.Exists("file-menu"))
	}
	contract.CheckFocus(t, app, "file-new")
}

func TestMenubarVerticalAndNoLoop(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return sampleMenubar(cx, menubar.Root{Orientation: primitive.Vertical, NoLoop: true}, nil, nil)
	}, contract.Desktop)

	contract.CheckPattern(t, app, contract.PatternMenubar, contract.PatternOptions{
		Selector:    "bar",
		Items:       []string{"file", "dis", "edit", "view-trigger"},
		Disabled:    []string{"dis"},
		ForwardKey:  "down",
		BackwardKey: "up",
		Content:     "file-menu",
		SubItems:    []string{"file-new", "file-recent", "file-quit"},
	})

	// NoLoop stops at the ends.
	app.Focus("file")
	app.Key("up")
	contract.CheckFocus(t, app, "file")

	// Right opens menu, Left closes it back to trigger.
	app.Key("right")
	if !app.Exists("file-menu") {
		t.Fatal("Right did not open vertical menubar menu")
	}
	app.Key("left")
	if app.Exists("file-menu") {
		t.Fatal("Left did not close vertical menubar menu")
	}
	contract.CheckFocus(t, app, "file")
}

func TestMenubarControlledReasonsAndSources(t *testing.T) {
	var fileOpen, editOpen *core.Signal[bool]
	var reasons []behavior.Reason
	var sources []agent.ChangeSource

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		fileOpen = core.NewSignal(cx, false)
		editOpen = core.NewSignal(cx, false)
		return menubar.Root{View: core.View{TestID: "bar", Label: "App", Style: core.Style{Direction: core.Row}, Children: []core.Node{
			menu.Root{
				Label: "File",
				Open:  fileOpen.Get,
				OnOpenChange: func(open bool, d *primitive.Details) {
					reasons = append(reasons, d.Reason)
					sources = append(sources, d.Source)
					fileOpen.Set(open)
				},
				Children: []core.Node{
					menu.Trigger{View: barItem("file", "File")},
					menu.Content{View: core.View{TestID: "file-menu", Children: []core.Node{
						menu.Item{Value: "new", View: row("file-new", "New")},
					}}},
				},
			},
			menu.Root{
				Label: "Edit",
				Open:  editOpen.Get,
				OnOpenChange: func(open bool, d *primitive.Details) {
					reasons = append(reasons, d.Reason)
					sources = append(sources, d.Source)
					editOpen.Set(open)
				},
				Children: []core.Node{
					menu.Trigger{View: barItem("edit", "Edit")},
					menu.Content{View: core.View{TestID: "edit-menu", Children: []core.Node{
						menu.Item{Value: "undo", View: row("edit-undo", "Undo")},
					}}},
				},
			},
		}}}
	}, contract.Desktop)

	app.Press("file")
	if !fileOpen.GetUntracked() || editOpen.GetUntracked() {
		t.Fatal("pressing File should open File alone")
	}
	if len(reasons) == 0 || reasons[len(reasons)-1] != behavior.ReasonTriggerPress {
		t.Fatalf("open reason = %v, want ReasonTriggerPress", reasons)
	}

	// Hovering Edit closes File and opens Edit with ReasonHover.
	app.Hover("edit")
	if fileOpen.GetUntracked() || !editOpen.GetUntracked() {
		t.Fatalf("after hover Edit: file=%v edit=%v", fileOpen.GetUntracked(), editOpen.GetUntracked())
	}
	if reasons[len(reasons)-1] != behavior.ReasonHover {
		t.Fatalf("hover reason = %v, want ReasonHover", reasons[len(reasons)-1])
	}

	// Escape closes Edit with ReasonEscapeKey and SourceKeyboard.
	app.Key("escape")
	if editOpen.GetUntracked() {
		t.Fatal("Escape did not close Edit")
	}
	if reasons[len(reasons)-1] != behavior.ReasonEscapeKey || sources[len(sources)-1] != agent.SourceKeyboard {
		t.Fatalf("escape got (%v, %v), want (ReasonEscapeKey, SourceKeyboard)", reasons[len(reasons)-1], sources[len(sources)-1])
	}
}

func TestMenubarAgentAndReveals(t *testing.T) {
	var bridge *agent.Bridge
	var wrap *core.Signal[bool]

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		wrap = core.NewSignal(cx, false)
		return sampleMenubar(cx, menubar.Root{}, wrap, nil)
	}, contract.Desktop)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"App", "App > File", "App > Edit", "App > View"},
		Components: []contract.ComponentCheck{
			{
				Ref:     "App",
				Kind:    "menubar",
				Actions: []string{"open", "close"},
				State:   map[string]any{"orientation": "horizontal", "open": false},
				Items:   []string{"File", "Disabled", "Edit", "View"},
			},
		},
		Reveals: []contract.RevealCheck{
			{
				Step:  agent.Step{Ref: "App > Word wrap", Action: "toggle"},
				Shown: []string{"edit-menu"},
			},
		},
	})
	if !wrap.GetUntracked() {
		t.Fatal("Reveals toggle on Word wrap did not check it")
	}

	// Menubar open / close actions.
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "App", Action: "open", Args: []any{"File"}},
		})
		if !res.OK {
			t.Fatalf("menubar open failed: %+v", res.Error)
		}
	})
	app.Settle()
	if !app.Exists("file-menu") || app.Exists("edit-menu") {
		t.Fatalf("after open File: file=%v edit=%v", app.Exists("file-menu"), app.Exists("edit-menu"))
	}

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "App", Action: "close"},
		})
		if !res.OK {
			t.Fatalf("menubar close failed: %+v", res.Error)
		}
	})
	app.Settle()
	if app.Exists("file-menu") {
		t.Fatal("menubar close did not close File")
	}
}
