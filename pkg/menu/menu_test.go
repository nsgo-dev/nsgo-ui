package menu_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

type harness struct {
	app      *nsgotest.App
	bridge   *agent.Bridge
	selected []string
	changes  []string
	keepOpen bool
}

func item(h *harness, value, label string, disabled bool) menu.Item {
	it := menu.Item{Value: value, View: core.View{TestID: value, Label: label, Children: text(label)}}
	if disabled {
		it.View.Disabled = func() bool { return true }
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
						menu.Group{View: core.View{TestID: "recent", Label: "Recent", Children: []core.Node{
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
	}, contract.Desktop)
	return h
}

func (h *harness) shown() bool { return len(h.app.Query("id:menu")) == 1 }

var menuItems = contract.PatternOptions{
	Trigger:  "id:trigger",
	Content:  "id:menu",
	Items:    []string{"id:new", "id:open", "id:notes", "id:news", "id:numbers", "id:quit"},
	Disabled: []string{"id:news", "id:quit"},
}

func TestMenuKeyboardNavigation(t *testing.T) {
	h := start(t)
	app := h.app
	contract.CheckPattern(t, app, contract.PatternMenu, menuItems)

	app.Key("up")
	if !h.shown() {
		t.Fatal("Up did not open the menu")
	}
	contract.CheckFocus(t, app, "id:numbers")
	app.Key("down") // skips the disabled Quit and wraps
	contract.CheckFocus(t, app, "id:new")
	app.Key("up")
	contract.CheckFocus(t, app, "id:numbers")
}

func TestMenuTypeahead(t *testing.T) {
	h := start(t)
	app := h.app
	app.Focus("id:trigger")
	app.Key("enter")
	contract.CheckFocus(t, app, "id:new")

	app.Key("o")
	contract.CheckFocus(t, app, "id:open")
	app.Advance(2 * time.Second)
	app.Key("n")
	contract.CheckFocus(t, app, "id:notes") // after Open…, skipping nothing
	app.Key("n")
	contract.CheckFocus(t, app, "id:numbers") // News.md is disabled
	app.Key("n")
	contract.CheckFocus(t, app, "id:new") // cycles
	app.Advance(2 * time.Second)
	app.Key("n")
	app.Key("u")
	contract.CheckFocus(t, app, "id:numbers") // "nu" prefix
}

func TestMenuActivationClosesAndCancel(t *testing.T) {
	h := start(t)
	app := h.app
	app.Focus("id:trigger")
	app.Key("enter")
	app.Key("down")
	app.Key("enter")
	if h.shown() || !slices.Equal(h.selected, []string{"open:keyboard"}) {
		t.Fatalf("Enter on an item: shown=%v selected=%v", h.shown(), h.selected)
	}
	if !app.Find("id:trigger").Focused {
		t.Fatal("focus did not return to the trigger after activation")
	}

	app.Press("id:trigger")
	app.Press("id:new")
	if h.shown() || !slices.Equal(h.selected, []string{"open:keyboard", "new:touch"}) {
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
		"open:triggerPress:keyboard", "closed:itemPress:keyboard", "open:triggerPress:touch", "closed:itemPress:touch", "open:triggerPress:touch",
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
		if items := h.bridge.Snapshot()[0].Items; !items[3].Disabled {
			t.Fatalf("items = %+v", items)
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
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"File"},
		Components: []contract.ComponentCheck{{
			Ref: "File", Kind: "menu", State: map[string]any{"open": false},
			Actions: []string{"activate", "close", "open", "setOpen", "toggle"},
			Items:   []string{"new", "open", "notes", "news", "numbers", "quit"},
		}},
	})
}
