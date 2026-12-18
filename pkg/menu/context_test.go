package menu_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// startContext renders a list row whose context menu opens on a secondary
// click, a long press and Shift+F10.
func startContext(t *testing.T) *harness {
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(390), Height: core.Pt(400)}, Children: []core.Node{
			menu.Root{
				Label: "Row actions",
				OnOpenChange: func(open bool, d *primitive.Details) {
					if open {
						h.changes = append(h.changes, d.Reason.String()+":"+source(d))
					}
				},
				OnSelect: func(v string, d *primitive.Details) { h.selected = append(h.selected, v) },
				Children: []core.Node{
					menu.ContextTrigger{View: core.View{TestID: "row", Style: core.Style{Height: core.Pt(100)}, Children: []core.Node{
						core.View{TestID: "open-row", Role: core.RoleButton, OnPress: func(core.PressEvent) { h.selected = append(h.selected, "row-press") }, Children: text("Notes.txt")},
					}}},
					menu.Content{View: core.View{TestID: "menu", Style: core.Style{Width: core.Pt(120)}, Children: []core.Node{
						item(h, "rename", "Rename", false),
						item(h, "delete", "Delete", false),
					}}},
				},
			},
		}}
	}, contract.Desktop)
	return h
}

func TestContextTrigger(t *testing.T) {
	h := startContext(t)
	app := h.app

	// A secondary click opens the menu at the pointer, its first item
	// focused.
	app.RightClick("id:row")
	if !h.shown() {
		t.Fatal("a secondary click did not open the menu")
	}
	contract.CheckFocus(t, app, "id:rename")
	row := app.Find("id:row")
	at := windowX(app, "id:menu")
	if mid := windowX(app, "id:row") + row.Frame.Size.Width/2; at < mid-1 || at > mid+1 {
		t.Fatalf("the context menu lies at x %v, want the pointer's %v", at, mid)
	}
	app.Key("escape")
	if h.shown() {
		t.Fatal("Escape did not close the context menu")
	}

	// A long press opens it too, and a plain press is the row's.
	app.LongPress("id:row")
	if !h.shown() {
		t.Fatal("a long press did not open the menu")
	}
	app.Press("id:delete")
	app.Press("id:open-row")
	if h.shown() {
		t.Fatal("a press opened the context menu")
	}

	// Shift+F10 with the focus inside the area.
	app.Focus("id:open-row")
	app.Key("shift+f10")
	if !h.shown() {
		t.Fatal("Shift+F10 did not open the menu")
	}
	contract.CheckFocus(t, app, "id:rename")
	app.Key("escape")
	contract.CheckFocus(t, app, "id:open-row")
	app.Focus("id:open-row")
	app.Key("f10")
	if h.shown() {
		t.Fatal("F10 alone opened the menu")
	}

	want := []string{"contextMenu:pointer", "longPress:pointer", "contextMenu:keyboard"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("opens = %v, want %v", h.changes, want)
	}
	if !slices.Equal(h.selected, []string{"delete", "row-press"}) {
		t.Fatalf("selected = %v", h.selected)
	}
}

func TestContextTriggerAgentReady(t *testing.T) {
	h := startContext(t)
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Row actions", Kind: "menu", State: map[string]any{"open": false},
			Actions: []string{"activate", "close", "open", "setOpen", "toggle"},
			Items:   []string{"rename", "delete"},
		}},
	})
}

// startAsync renders a menu whose Delete item finishes later.
func startAsync(t *testing.T, fail *bool, finish *func(error)) *harness {
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(390), Height: core.Pt(400)}, Children: []core.Node{
			menu.Root{Label: "File", Children: []core.Node{
				menu.Trigger{View: core.View{TestID: "trigger", Children: text("File")}},
				menu.Content{View: core.View{TestID: "menu", Children: []core.Node{
					menu.Item{Value: "delete", Destructive: true,
						OnSelect: func(v string, _ *primitive.Details) { h.selected = append(h.selected, v) },
						OnAction: func(_ *primitive.Details, done func(error)) {
							*finish = func(err error) {
								if *fail {
									err = errors.New("disk full")
								}
								done(err)
							}
						},
						View: core.View{TestID: "delete", Label: "Delete", Class: "data-pending:opacity-50 data-error:opacity-25", Children: text("Delete")}},
					item(h, "keep", "Keep", false),
				}}},
			}},
		}}
	}, contract.Desktop)
	return h
}

func TestAsyncItem(t *testing.T) {
	var (
		fail   bool
		finish func(error)
	)
	h := startAsync(t, &fail, &finish)
	app := h.app
	app.Press("id:trigger")
	app.Press("id:delete")
	if !h.shown() || !app.Find("id:delete").Props.Busy || app.Find("id:delete").Style.Opacity != 0.5 {
		t.Fatal("a pending item did not keep the menu open and show busy")
	}
	app.Press("id:delete") // ignored while pending
	if len(h.selected) != 1 {
		t.Fatalf("a press on a pending item ran it again: %v", h.selected)
	}
	app.Post(func() { finish(nil) })
	app.Settle()
	if h.shown() {
		t.Fatal("the menu stayed open after the action succeeded")
	}

	fail = true
	app.Press("id:trigger")
	app.Press("id:delete")
	app.Post(func() { finish(nil) })
	app.Settle()
	if !h.shown() || app.Find("id:delete").Style.Opacity != 0.25 {
		t.Fatal("a failed action closed the menu or left no error state")
	}
	app.Post(func() {
		for _, c := range h.bridge.Snapshot() {
			if c.Label == "File" && c.Error != "disk full" {
				t.Errorf("menu error = %q", c.Error)
			}
		}
	})
	app.Settle()

	// An agent's activate waits for the action.
	fail = false
	app.Key("escape")
	var res agent.ActResult
	app.Post(func() {
		h.bridge.ActAsync(context.Background(), []agent.Step{{Ref: "File", Action: "activate", Args: []any{"delete"}}}, func(r agent.ActResult) { res = r })
	})
	app.Settle()
	if res.OK || res.Error != nil {
		t.Fatalf("activate finished before the action: %+v", res)
	}
	app.Post(func() { finish(nil) })
	app.Settle()
	if !res.OK {
		t.Fatalf("activate after the action: %+v", res)
	}
}

// startData renders a menu declared as data, with shortcuts.
func startData(t *testing.T, entries bool) (*harness, *core.Signal[bool]) {
	h := &harness{}
	var ruler *core.Signal[bool]
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		ruler = core.NewSignal(cx, false)
		sel := func(v string, d *primitive.Details) {
			h.selected = append(h.selected, v+":"+d.Reason.String()+":"+source(d))
		}
		items := []menu.Entry{
			{Value: "save", Label: "Save", Shortcut: "mod+s", OnSelect: sel},
			{Value: "ruler", Label: "Ruler", Shortcut: "mod+r", Checked: ruler.Get, OnCheckedChange: func(v bool, _ *primitive.Details) { ruler.Set(v) }},
			{Separator: true},
			{Value: "export", Label: "Export", Children: []menu.Entry{
				{Value: "pdf", Label: "PDF", Shortcut: "mod+shift+e", OnSelect: sel},
				{Value: "png", Label: "PNG", Disabled: true, Shortcut: "mod+shift+p", OnSelect: sel},
			}},
		}
		var content []core.Node
		if entries {
			content = []core.Node{menu.Entries{
				Item: func(e menu.Entry) core.View {
					return core.View{TestID: e.Value, Children: []core.Node{
						core.Text{Content: e.Label},
						menu.Shortcut{View: core.View{TestID: e.Value + "-keys"}},
					}}
				},
				Sub: func(e menu.Entry) core.View { return core.View{TestID: e.Value + "-menu"} },
			}}
		}
		return core.View{Style: core.Style{Width: core.Pt(390), Height: core.Pt(400)}, Children: []core.Node{
			menu.Root{Label: "File", Items: items, Children: []core.Node{
				menu.Trigger{View: core.View{TestID: "trigger", Children: text("File")}},
				menu.Content{View: core.View{TestID: "menu", Children: content}},
			}},
			core.View{TestID: "page", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Page")},
		}}
	}, contract.Desktop)
	return h, ruler
}

func TestDataItems(t *testing.T) {
	h, ruler := startData(t, true)
	app := h.app
	app.Focus("id:page")
	app.Key("mod+s")
	app.Key("mod+r")
	app.Key("mod+shift+e")
	app.Key("mod+shift+p") // disabled
	if h.shown() || !ruler.GetUntracked() {
		t.Fatalf("shortcuts while closed: shown=%v ruler=%v", h.shown(), ruler.GetUntracked())
	}
	if !slices.Equal(h.selected, []string{"save:keyboard:keyboard", "pdf:keyboard:keyboard"}) {
		t.Fatalf("selected = %v", h.selected)
	}

	app.Press("id:trigger")
	if v := app.Find("id:ruler"); v.Props.Role != core.RoleMenuItemCheckbox || !v.Props.Checked {
		t.Fatalf("checkbox entry: role %v checked %v", v.Props.Role, v.Props.Checked)
	}
	if got := app.Find("id:save-keys").Children[0].Text; got != "⌘S" && got != "Ctrl+S" {
		t.Fatalf("save shortcut shows %q", got)
	}
	app.Press("id:export")
	if !app.Exists("id:export-menu") || !app.Find("id:png").Props.Disabled {
		t.Fatal("the submenu entry did not open or lost its disabled item")
	}
	app.Press("id:pdf")
	if h.shown() || h.selected[len(h.selected)-1] != "pdf:itemPress:pointer" {
		t.Fatalf("shown=%v selected=%v", h.shown(), h.selected)
	}
	// A shortcut while the menu is open runs the rendered item and closes it.
	app.Press("id:trigger")
	app.Key("mod+s")
	if h.shown() {
		t.Fatal("an item's shortcut left the menu open")
	}
}

func TestDataItemsAgentWithoutEntries(t *testing.T) {
	h, ruler := startData(t, false)
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "File", Kind: "menu", Items: []string{"save", "ruler"}}},
	})
	h.app.Post(func() {
		for _, want := range []string{"Save", "ruler", "PDF"} {
			if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "File", Action: "activate", Args: []any{want}}}); !res.OK {
				t.Errorf("activate %q: %+v", want, res)
			}
		}
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "File", Action: "activate", Args: []any{"png"}}}); res.OK {
			t.Error("a disabled declared item activated")
		}
	})
	h.app.Settle()
	if !ruler.GetUntracked() || !slices.Equal(h.selected, []string{"save:imperative:agent", "pdf:imperative:agent"}) {
		t.Fatalf("ruler=%v selected=%v", ruler.GetUntracked(), h.selected)
	}
}

func TestSubmenuNoWrap(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(390), Height: core.Pt(400)}, Children: []core.Node{
			menu.Root{Label: "View", NoWrap: true, Children: []core.Node{
				menu.Trigger{View: core.View{TestID: "trigger", Children: text("View")}},
				menu.Content{View: core.View{TestID: "menu", Children: []core.Node{
					menu.Sub{Children: []core.Node{
						menu.SubTrigger{View: core.View{TestID: "zoom", Label: "Zoom", Children: text("Zoom")}},
						menu.SubContent{View: core.View{TestID: "zoom-menu", Children: []core.Node{
							menu.Item{Value: "in", View: core.View{TestID: "in", Label: "In", Children: text("In")}},
							menu.Item{Value: "out", View: core.View{TestID: "out", Label: "Out", Children: text("Out")}},
						}}},
					}},
				}}},
			}},
		}}
	}, contract.Desktop)
	app.Focus("id:trigger")
	app.Key("enter")
	app.Key("right")
	app.Key("down")
	app.Key("down")
	contract.CheckFocus(t, app, "id:out")
	app.Key("home")
	contract.CheckFocus(t, app, "id:in")
	app.Key("up")
	contract.CheckFocus(t, app, "id:in")
}
