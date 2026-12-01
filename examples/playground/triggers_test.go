package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/contract"
)

func caption(app *nsgotest.App, sel string) string { return app.Find(sel).Text }

func TestTriggersSection(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggersSection(newTheme(cx))
	}, contract.Desktop, nsgotest.Size(600, 900))

	// @ lists people in groups; Enter inserts the highlighted one.
	app.Type("id:tm-input", "hi @gr")
	if !app.Exists("id:tm-item-grace") || app.Exists("id:tm-item-ada") {
		t.Fatal("@gr should list Grace alone")
	}
	app.Key("enter")
	if got := app.Find("id:tm-input").Text; got != "hi @Grace Hopper " {
		t.Fatalf("mention: %q", got)
	}

	// # loads channels as the query changes.
	app.Type("id:tm-input", "#de")
	for i := 0; i < 200 && !app.Exists("id:tm-item-design"); i++ {
		app.Advance(50 * time.Millisecond)
		time.Sleep(5 * time.Millisecond)
		app.Settle()
	}
	if !app.Exists("id:tm-item-design") || !app.Exists("id:tm-item-dev") {
		t.Fatalf("#de should load channels\n%s", app.Dump())
	}
	app.Key("escape")
	if app.Exists("id:tm-menu") {
		t.Fatal("escape closes the menu")
	}

	// / at the start takes a command and its arguments with hints.
	app.Clear("id:tm-input")
	app.Type("id:tm-input", "/sta")
	app.Key("tab")
	if !app.Exists("id:tm-hint") {
		t.Fatal("the command's arguments show a hint")
	}
	app.Type("id:tm-input", "bu")
	app.Key("enter")
	if got := caption(app, "id:tm-last"); got != "Last pick: /status status=busy (select)" {
		t.Fatalf("last pick: %q", got)
	}

	// A submitting command sends the message.
	app.Clear("id:tm-input")
	app.Type("id:tm-input", "/shr")
	app.Key("enter")
	if got := caption(app, "id:tm-sent"); got != "Sent: /shrug" {
		t.Fatalf("sent: %q", got)
	}

	// @ in the token input adds a pending token that resolves.
	app.Type("id:tm-tok-input", "@ad")
	app.Key("enter")
	if !app.Exists("id:tm-tok-Ada Lovelace") {
		t.Fatalf("a pending token shows\n%s", app.Dump())
	}
	app.Advance(400 * time.Millisecond)
	app.Settle()
	if !app.Exists("id:tm-tok-Ada Lovelace <ada@example.com>") {
		t.Fatalf("the token resolves\n%s", app.Dump())
	}
}
