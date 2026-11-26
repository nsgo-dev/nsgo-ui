package menu_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/menu"
	"github.com/oneo-me/nsgo-ui/primitive"
)

var desktopEnv = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

type harness struct {
	app      *nsgotest.App
	bridge   *agent.Bridge
	selected []string
	changes  []string
	keepOpen bool
}

func item(h *harness, value, label string, disabled bool) menu.Item {
	it := menu.Item{Value: value, Label: label, View: core.View{TestID: value, Children: text(label)}}
	if disabled {
		it.Disabled = func() bool { return true }
	}
	return it
}

func start(t *testing.T) *harness {
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			menu.Root{
				Label: "File",
				OnOpenChange: func(open bool, d *primitive.Details) {
					state := "closed"
					if open {
						state = "open"
					}
					h.changes = append(h.changes, state+":"+d.Reason.String()+":"+d.Source.String())
				},
				OnSelect: func(v string, d *primitive.Details) {
					h.selected = append(h.selected, v+":"+d.Source.String())
					if h.keepOpen {
						d.Cancel()
					}
				},
				Children: []core.Node{
					menu.Trigger{View: core.View{TestID: "trigger", Children: text("File")}},
					menu.Content{View: core.View{TestID: "menu", Style: core.Style{Width: core.Pt(120)}, Children: []core.Node{
						item(h, "new", "New", false),
						item(h, "open", "Open…", false),
						menu.Separator{View: core.View{TestID: "sep", Style: core.Style{Height: core.Pt(1)}}},
						menu.Group{Label: "Recent", View: core.View{TestID: "recent", Children: []core.Node{
							item(h, "notes", "Notes.txt", false),
							item(h, "news", "News.md", true),
							item(h, "numbers", "Numbers.csv", false),
						}}},
						item(h, "quit", "Quit", true),
					}}},
				},
			},
			core.View{TestID: "page", Style: core.Style{Margin: core.Edges{Top: 250}}, Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Page")},
		}}
	}, desktopEnv)
	return h
}

func (h *harness) shown() bool { return len(h.app.Query("id:menu")) == 1 }

func (h *harness) focused(t *testing.T, id string) {
	t.Helper()
	if !h.app.Find("id:" + id).Focused {
		var got []string
		for _, v := range h.app.Query("role:menuitem") {
			if v.Focused {
				got = append(got, v.Props.TestID)
			}
		}
		t.Fatalf("focused = %v, want %s", got, id)
	}
}

func TestMenuKeyboardNavigation(t *testing.T) {
	h := start(t)
	app := h.app

	if h.shown() {
		t.Fatal("closed menu is shown")
	}
	app.Focus("id:trigger")
	app.Key("down")
	if !h.shown() || app.Find("id:menu").Props.Role != core.RoleMenu {
		t.Fatal("Down did not open the menu")
	}
	h.focused(t, "new")
	app.Key("down")
	h.focused(t, "open")
	app.Key("down")
	h.focused(t, "notes")
	app.Key("down") // skips the disabled News.md
	h.focused(t, "numbers")
	app.Key("down") // skips the disabled Quit and wraps
	h.focused(t, "new")
	app.Key("up")
	h.focused(t, "numbers")
	app.Key("home")
	h.focused(t, "new")
	app.Key("end")
	h.focused(t, "numbers")

	app.Key("escape")
	if h.shown() {
		t.Fatal("Escape did not close the menu")
	}
	if !app.Find("id:trigger").Focused {
		t.Fatal("focus did not return to the trigger")
	}

	app.Key("up")
	if !h.shown() {
		t.Fatal("Up did not open the menu")
	}
	h.focused(t, "numbers")
}

func TestMenuTypeahead(t *testing.T) {
	h := start(t)
	app := h.app
	app.Focus("id:trigger")
	app.Key("enter")
	h.focused(t, "new")

	app.Key("o")
	h.focused(t, "open")
	app.Advance(2 * time.Second)
	app.Key("n")
	h.focused(t, "notes") // after Open…, skipping nothing
	app.Key("n")
	h.focused(t, "numbers") // News.md is disabled
	app.Key("n")
	h.focused(t, "new") // cycles
	app.Advance(2 * time.Second)
	app.Key("n")
	app.Key("u")
	h.focused(t, "numbers") // "nu" prefix
}

func TestMenuActivationClosesAndCancel(t *testing.T) {
	h := start(t)
	app := h.app
	app.Focus("id:trigger")
	app.Key("enter")
	app.Key("down")
	app.Key("enter")
	if h.shown() || !slices.Equal(h.selected, []string{"open:user"}) {
		t.Fatalf("Enter on an item: shown=%v selected=%v", h.shown(), h.selected)
	}
	if !app.Find("id:trigger").Focused {
		t.Fatal("focus did not return to the trigger after activation")
	}

	app.Press("id:trigger")
	app.Press("id:new")
	if h.shown() || !slices.Equal(h.selected, []string{"open:user", "new:user"}) {
		t.Fatalf("press on an item: shown=%v selected=%v", h.shown(), h.selected)
	}

	h.keepOpen = true
	app.Press("id:trigger")
	app.Press("id:notes")
	if !h.shown() {
		t.Fatal("canceled activation closed the menu")
	}
	h.keepOpen = false

	if len(h.selected) != 3 {
		t.Fatalf("selected = %v", h.selected)
	}

	want := []string{
		"open:triggerPress:user", "closed:select:user",
		"open:triggerPress:user", "closed:select:user",
		"open:triggerPress:user",
	}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestMenuOutsidePress(t *testing.T) {
	h := start(t)
	app := h.app
	app.Focus("id:trigger")
	app.Key("enter")
	app.PressAt("id:page", core.Point{X: 5, Y: 5})
	if h.shown() {
		t.Fatal("outside press did not close the menu")
	}
	if app.Find("id:trigger").Focused {
		t.Fatal("outside press returned focus to the trigger")
	}
}

func TestMenuParts(t *testing.T) {
	h := start(t)
	app := h.app
	app.Press("id:trigger")
	if app.Find("id:recent").Props.Role != core.RoleGroup || app.Find("id:recent").Props.Label != "Recent" {
		t.Fatal("group role or label")
	}
	if app.Find("id:new").Props.Role != core.RoleMenuItem || app.Find("id:new").Props.Label != "New" {
		t.Fatal("item role or label")
	}
	if !app.Find("id:quit").Props.Disabled {
		t.Fatal("disabled item is not disabled")
	}
}

func TestMenuAgentItemsAndActivate(t *testing.T) {
	h := start(t)
	app := h.app
	act := func(steps ...agent.Step) agent.ActResult { return h.bridge.Act(context.Background(), steps) }

	app.Post(func() {
		snap := h.bridge.Snapshot()
		if len(snap) != 1 {
			t.Fatalf("snapshot = %+v", snap)
		}
		m := snap[0]
		if m.Component != "menu" || m.Label != "File" || m.State["open"] != false ||
			!slices.Equal(m.Actions, []string{"activate", "setOpen"}) {
			t.Fatalf("menu = %+v", m)
		}
		var values []string
		for _, it := range m.Items {
			values = append(values, it.Value)
		}
		if !slices.Equal(values, []string{"new", "open", "notes", "news", "numbers", "quit"}) || !m.Items[3].Disabled {
			t.Fatalf("items = %+v", m.Items)
		}

		if res := act(agent.Step{Ref: "File", Action: "activate", Args: []any{"Notes.txt"}}); !res.OK {
			t.Fatalf("activate by label while closed: %+v", res)
		}
		if res := act(agent.Step{Ref: "File", Action: "activate", Args: []any{"quit"}}); res.OK {
			t.Fatal("disabled item activated")
		}
		if res := act(agent.Step{Ref: "File", Action: "activate", Args: []any{"zzz"}}); res.OK {
			t.Fatal("unknown item activated")
		}
		if res := act(agent.Step{Ref: "File", Action: "open"}); !res.OK {
			t.Fatalf("open: %+v", res)
		}
	})
	app.Settle()
	if !h.shown() {
		t.Fatal("agent open did not show the menu")
	}
	app.Post(func() {
		res := act(agent.Step{Ref: "File", Action: "activate", Args: []any{"new"}})
		if !res.OK {
			t.Fatalf("activate: %+v", res)
		}
		var keys []string
		for _, c := range res.Changes {
			keys = append(keys, c.Key+":"+c.Source)
		}
		if !slices.Equal(keys, []string{"activated:agent", "open:agent"}) {
			t.Fatalf("changes = %v", keys)
		}
	})
	app.Settle()
	if h.shown() || !slices.Equal(h.selected, []string{"notes:agent", "new:agent"}) {
		t.Fatalf("shown=%v selected=%v", h.shown(), h.selected)
	}
}

func TestMenuAgentReady(t *testing.T) {
	h := start(t)
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{RequiredLabels: []string{"File"}})
}
