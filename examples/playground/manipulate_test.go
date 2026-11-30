package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
)

func TestPlaygroundDirectManipulation(t *testing.T) {
	// The section lies below the other tests' window.
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Root(cx)
	}, contract.Desktop, nsgotest.Size(1180, 12000))
	changes := contract.Changes(app, bridge)
	act := func(ref, action string, args ...any) {
		t.Helper()
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Direct Manipulation > " + ref, Action: action, Args: args}}); !res.OK {
			t.Fatalf("%s %s: %+v", ref, action, res.Error)
		}
		app.Settle()
	}
	frame := func(id string) core.Bounds { return app.Find(id).Frame }
	// at is where a note is on the board, inside its 1-point border.
	at := func(id string) core.Point {
		o := frame(id).Origin
		return core.Point{X: o.X - 1, Y: o.Y - 1}
	}

	// Board: a drag lands on the grid; at 1.5× the same drag moves less.
	app.Drag("id:note-plan", core.Point{X: 43, Y: 21})
	if p := at("id:note-plan"); p != (core.Point{X: 50, Y: 30}) {
		t.Fatalf("plan dropped at %v", p)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Board", Key: "positions", Reason: "drag", Source: "touch"})
	app.Press("id:board-zoom")
	app.Drag("id:note-plan", core.Point{X: 45})
	if p := at("id:note-plan"); p.X != 120 {
		t.Fatalf("zoomed drop at %v, want 80 units at 1.5×", p)
	}
	app.Press("id:board-zoom")
	// Selected notes move together by Alt and the arrows.
	app.Press("id:note-plan")
	app.Press("id:note-draft")
	app.Focus("id:note-draft")
	app.Key("alt+down")
	changes.Expect(t, contract.ChangeCheck{Label: "Board", Key: "positions", Reason: "moveKey", Source: "keyboard"})
	contract.Announced(t, app, "Moved 2 items to 120, 40.")
	act("Board", "move", "Review", 0, 0)
	if p := at("id:note-review"); p != (core.Point{}) {
		t.Fatalf("agent move: %v", p)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Board", Key: "positions", Reason: "imperative", Source: "agent"})

	// Photo: the corner resizes on the grid, the lock keeps 3:2, the keys
	// move an edge.
	app.Drag("id:photo-se", core.Point{X: 32, Y: 12})
	if b := frame("id:photo"); b.Size != (core.Size{Width: 180, Height: 110}) {
		t.Fatalf("photo se: %v", b.Size)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Photo", Key: "box", Reason: "drag", Source: "touch"})
	app.Press("id:photo-lock")
	app.Focus("id:photo-e")
	app.Key("shift+right")
	if b := frame("id:photo"); b.Size.Width != 230 || b.Size.Width/b.Size.Height < 1.49 || b.Size.Width/b.Size.Height > 1.51 {
		t.Fatalf("locked e: %v", b.Size)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Photo", Key: "box", Reason: "resizeKey", Source: "keyboard"})
	app.Press("id:photo-lock")
	act("Photo", "resize", 100, 60)
	if b := frame("id:photo"); b.Size != (core.Size{Width: 100, Height: 60}) {
		t.Fatalf("agent resize: %v", b.Size)
	}

	// Inbox: Left opens a row's end actions and focuses Archive; a long
	// swipe deletes the next one.
	app.Focus("id:mail-invoice")
	app.Key("left")
	contract.CheckFocus(t, app, "id:mail-invoice-archive")
	changes.Expect(t, contract.ChangeCheck{Label: "Inbox", Key: "open", Reason: "keyboard", Source: "keyboard"})
	app.Key("escape")
	contract.CheckFocus(t, app, "id:mail-invoice")
	f := app.Touch("id:mail-standup", core.Point{X: 300, Y: 20})
	for x := core.Points(290); x >= 60; x -= 10 {
		f.Move(core.Point{X: x, Y: 20})
	}
	f.Lift()
	if app.Exists("id:mail-standup") || app.Find("id:inbox-status").Text != "Deleted Standup notes" {
		t.Fatalf("full swipe: %q", app.Find("id:inbox-status").Text)
	}
	act("Inbox", "open", "Lunch?", "start")
	if !app.Exists("id:mail-lunch-pin") {
		t.Fatal("agent open did not show Pin")
	}
	act("Inbox", "close")

	// Discard: a short press asks to hold; a held one discards.
	app.Press("id:discard")
	if got := app.Find("id:discard-status").Text; got != "Hold the button to discard" {
		t.Fatalf("short press: %q", got)
	}
	app.Focus("id:discard")
	app.KeyDown("space")
	app.Advance(500 * time.Millisecond)
	app.KeyUp("space")
	if got := app.Find("id:discard-status").Text; got != "Draft discarded" {
		t.Fatalf("held: %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Discard draft", Key: "discarded", Reason: "longPress", Source: "keyboard"})

	// Color: a press sets both axes, the keys step, agents set it.
	app.PressAt("id:color-area", core.Point{X: 40, Y: 40})
	// The press lands within a couple of points of where it is aimed.
	if got := app.Find("id:color-value").Text; !strings.HasPrefix(got, "Saturation 25%, Brightness 7") {
		t.Fatalf("color press: %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Color", Key: "value", Reason: "trackPress"})
	app.Key("shift+left")
	if got := app.Find("id:color-value").Text; !strings.HasPrefix(got, "Saturation 15%,") {
		t.Fatalf("color shift+left: %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Color", Key: "value", Reason: "stepKey", Source: "keyboard"})
	act("Color", "setValue", 1, 0.5)
	if got := app.Find("id:color-value").Text; got != "Saturation 100%, Brightness 50%" {
		t.Fatalf("agent color: %q", got)
	}

	// Rooms: a press books an hour, the keys move it to the other room.
	app.PressAt("id:room-atlas", core.Point{X: 70, Y: 61})
	if !app.Exists("id:booking-booking-1") {
		t.Fatal("press did not book")
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Rooms", Key: "bookings", Reason: "trackPress"})
	app.Focus("id:booking-booking-1")
	app.Key("right")
	if got := app.Find("id:booking-booking-1").Props.Label; !strings.HasSuffix(got, "in Borealis") {
		t.Fatalf("moved booking: %q", got)
	}
	contract.CheckFocus(t, app, "id:booking-booking-1")
	changes.Expect(t, contract.ChangeCheck{Label: "Rooms", Key: "bookings", Reason: "moveKey", Source: "keyboard"})
	app.Key("delete")
	if app.Exists("id:booking-booking-1") {
		t.Fatal("delete kept the booking")
	}
	act("Rooms", "book", "Atlas", 16, 17)
	if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Direct Manipulation > Rooms", Action: "book", Args: []any{"Atlas", 16.5, 17.5}}}); res.OK {
		t.Fatal("an overlapping booking went through")
	}

	// Theme: hovering previews, the keys preview and Enter chooses, all
	// mirrored right to left.
	app.Hover("id:theme-ocean")
	if got := app.Find("id:theme-current").Text; got != "Previewing Ocean" {
		t.Fatalf("hover: %q", got)
	}
	app.HoverOut()
	app.Focus("id:theme-paper")
	app.Key("right")
	app.Key("enter")
	if got := app.Find("id:theme-current").Text; got != "Theme: Ocean" {
		t.Fatalf("chose: %q", got)
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Theme", Key: "value", After: "Ocean", Reason: "itemPress", Source: "keyboard"})
	contract.CheckRTL(t, app, contract.PatternOptions{Items: ids("theme-paper", "theme-ocean", "theme-forest", "theme-night")})

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Direct Manipulation > Board", Kind: "board", Actions: []string{"move"}},
			{Ref: "Direct Manipulation > Photo", Kind: "frame", Actions: []string{"resize"}},
			{Ref: "Direct Manipulation > Inbox", Kind: "inbox", Actions: []string{"open", "close"}},
			{Ref: "Direct Manipulation > Discard draft", Kind: "holdbutton", Actions: []string{"hold"}},
			{Ref: "Direct Manipulation > Color", Kind: "area", Actions: []string{"setValue"}},
			{Ref: "Direct Manipulation > Rooms", Kind: "spans", Actions: []string{"book", "cancel"}},
			{Ref: "Direct Manipulation > Theme", Kind: "preview", Actions: []string{"choose"}},
		},
	})
}
