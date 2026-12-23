package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
)

func TestPlaygroundMenus(t *testing.T) {
	app, bridge := mount(t, alone(menusSection))
	state := func() string { return app.Find("id:menus-state").Text }
	editItems := ids("edit-undo", "edit-share", "edit-wrap", "edit-small", "edit-medium", "edit-large", "edit-delete")

	contract.CheckPattern(t, app, contract.PatternMenu, contract.PatternOptions{Trigger: "id:edit-menu", Content: "id:edit-list", Items: editItems})
	contract.CheckPattern(t, app, contract.PatternSubmenu, contract.PatternOptions{
		Trigger: "id:edit-menu", Content: "id:edit-list", Items: editItems,
		SubTrigger: "id:edit-share", SubContent: "id:edit-share-list", SubItems: ids("edit-email", "edit-link", "edit-apps"),
	})
	contract.CheckPattern(t, app, contract.PatternMenuCheckItems, contract.PatternOptions{
		Trigger: "id:edit-menu", Content: "id:edit-list",
		Checkboxes: ids("edit-wrap"), Radios: ids("edit-small", "edit-medium", "edit-large"),
	})
	contract.CheckPattern(t, app, contract.PatternSheetMenu, contract.PatternOptions{Trigger: "id:send-menu", Content: "id:send-list", Items: ids("send-airdrop", "send-people")})

	// The pointer opens nested submenus.
	app.Press("id:edit-menu")
	app.Hover("id:edit-share")
	app.Advance(menu.DefaultSubOpenDelay)
	app.Hover("id:edit-apps")
	app.Advance(menu.DefaultSubOpenDelay)
	app.Press("id:edit-notes")
	if app.Exists("id:edit-list") || !strings.HasSuffix(state(), "notes · itemPress") {
		t.Fatalf("nested submenu item: state %q", state())
	}

	// The slow delete keeps the menu open until it finishes.
	app.Press("id:edit-menu")
	app.Press("id:edit-delete")
	if !app.Exists("id:edit-list") || !app.Find("id:edit-delete").Props.Busy {
		t.Fatal("the slow delete closed the menu at once")
	}
	app.Advance(1100 * time.Millisecond)
	app.Settle()
	if app.Exists("id:edit-list") {
		t.Fatal("the menu stayed open after the delete")
	}

	// View's shortcuts work while it is closed; its submenu comes from data.
	app.Focus("id:view-menu")
	app.Key("mod+shift+r")
	if !strings.Contains(state(), "ruler") {
		t.Fatalf("the ruler shortcut: state %q", state())
	}
	app.Press("id:view-menu")
	app.Press("id:view-layout")
	app.Press("id:view-grid")
	if !strings.HasSuffix(state(), "grid · itemPress") {
		t.Fatalf("data submenu: state %q", state())
	}

	// Each file opens the context menu with its own name.
	app.RightClick("id:ctx-file-Budget.xlsx")
	app.Press("id:file-trash")
	if !strings.HasSuffix(state(), "trash Budget.xlsx · itemPress") {
		t.Fatalf("context menu: state %q", state())
	}
	app.LongPress("id:ctx-file-Notes.txt")
	app.Press("id:file-rename")
	if !strings.HasSuffix(state(), "rename Notes.txt") {
		t.Fatalf("long press: state %q", state())
	}

	// The sheet's submenu takes its place.
	app.Press("id:send-menu")
	app.Press("id:send-people")
	if !app.Exists("id:send-people-list") || app.Exists("id:send-airdrop") {
		t.Fatal("the sheet's submenu did not replace its level")
	}
	app.Press("id:send-ben")
	if app.Exists("id:send-list") || !strings.HasSuffix(state(), "ben · itemPress") {
		t.Fatalf("sheet submenu item: state %q", state())
	}

	// Agents reach the toggles and the submenus' items.
	app.Post(func() {
		act := func(steps ...agent.Step) agent.ActResult { return bridge.Act(context.Background(), steps) }
		for _, s := range []agent.Step{
			{Ref: "Word wrap", Action: "setChecked", Args: []any{false}},
			{Ref: "Text size", Action: "setValue", Args: []any{"Large"}},
			{Ref: "Edit", Action: "activate", Args: []any{"Messages"}},
		} {
			if res := act(s); !res.OK {
				t.Errorf("%s.%s: %+v", s.Ref, s.Action, res)
			}
		}
	})
	app.Settle()
	if got := state(); !strings.HasPrefix(got, "wrap off · large") || !strings.HasSuffix(got, "messages · imperative") {
		t.Fatalf("agent: state %q", got)
	}
}

func TestPlaygroundFileMenuWithoutPayload(t *testing.T) {
	app, bridge := mount(t, alone(menusSection))
	state := func() string { return app.Find("id:menus-state").Text }

	// Triggering File menu items via Agent Bridge without opening from a
	// ContextTrigger leaves ctl.Payload() nil; each item must handle it
	// gracefully instead of panicking.
	for _, tc := range []struct {
		item string
		want string
	}{
		{"Rename", "rename"},
		{"Duplicate", "duplicate"},
		{"Move to trash", "trash · imperative"},
	} {
		app.Post(func() {
			res := bridge.Act(context.Background(), []agent.Step{
				{Ref: "File", Action: "activate", Args: []any{tc.item}},
			})
			if !res.OK {
				t.Errorf("File.activate(%q): %+v", tc.item, res)
			}
		})
		app.Settle()
		if got := state(); !strings.HasSuffix(got, "· "+tc.want) {
			t.Fatalf("after File.activate(%q): state = %q, want suffix %q", tc.item, got, "· "+tc.want)
		}
	}
}
