package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
)

func TestPlaygroundBehaviors(t *testing.T) {
	app, bridge := mount(t, alone(behaviorsSection))
	text := func(id string) string { t.Helper(); return app.Find("id:" + id).Text }
	expect := func(id, want string) {
		t.Helper()
		if got := text(id); got != want {
			t.Fatalf("%s = %q, want %q", id, got, want)
		}
	}

	// Disclosure: the panel mounts while the trigger is expanded.
	if app.Exists("id:details-panel") {
		t.Fatal("details start closed")
	}
	app.Press("id:details-trigger")
	if !app.Exists("id:details-panel") || !app.Find("id:details-trigger").Props.Expanded {
		t.Fatal("the trigger expands the details")
	}
	app.Press("id:details-trigger")
	if app.Exists("id:details-panel") {
		t.Fatal("the trigger collapses the details")
	}

	// Popup and Dismiss: the panel takes the focus, Escape closes it and
	// gives the focus back, and an outside press closes it too.
	app.Focus("id:note-trigger")
	app.Press("id:note-trigger")
	contract.CheckFocus(t, app, "id:note-done")
	expect("note-state", "Open, 1 layer(s)")
	app.Key("escape")
	if app.Exists("id:note-panel") {
		t.Fatal("Escape closes the note")
	}
	contract.CheckFocus(t, app, "id:note-trigger")
	expect("note-state", "Closed by escapeKey")
	app.Press("id:note-trigger")
	app.Press("id:details-trigger")
	if app.Exists("id:note-panel") {
		t.Fatal("a press outside closes the note")
	}
	expect("note-state", "Closed by outsidePress")

	// Typeahead: letters jump to a fruit, the same letter again cycles.
	selected := func(f string) bool { return app.Find("id:fruit-" + f).Props.Selected }
	app.Focus("id:fruits")
	app.Key("c")
	if !selected("Cherry") {
		t.Fatal("c jumps to Cherry")
	}
	app.Advance(2 * time.Second)
	app.Key("b")
	app.Key("b")
	if !selected("Blueberry") {
		t.Fatal("b again cycles to Blueberry")
	}
	app.Advance(2 * time.Second)
	for _, k := range []string{"a", "p", "r"} {
		app.Key(k)
	}
	if !selected("Apricot") {
		t.Fatal("apr jumps to Apricot")
	}
	app.Key("down")
	if !selected("Banana") {
		t.Fatal("the arrows move on from Apricot")
	}

	// Shortcuts: Mod+J runs everywhere, Mod+Shift+E only in its scope.
	app.Focus("id:editor-scope")
	app.Key("mod+j")
	app.Key("mod+shift+e")
	expect("shortcut-counts", "⌘J jumped 1, ⇧⌘E exported 0")
	app.Press("id:editor-scope")
	app.Key("mod+shift+e")
	expect("shortcut-counts", "⌘J jumped 1, ⇧⌘E exported 1")

	// Repeat: a press steps once; a held key steps, waits, then repeats.
	app.Press("id:budget-inc")
	expect("budget", "1250.00")
	expect("budget-de", "1.250,00 € · 12\u00a0% of the cap")
	app.Focus("id:budget-dec")
	app.KeyDown("space")
	app.Advance(300 * time.Millisecond)
	expect("budget", "1000.00")
	app.Advance(time.Second)
	app.KeyUp("space")
	expect("budget", "0.00") // stops at the bound

	// Hover intent: a hint opens after a rest, then the other at once.
	app.Hover("id:hint-copy")
	if app.Exists("id:hint-copy-hint") {
		t.Fatal("the hint waits for the pointer to rest")
	}
	app.Advance(700 * time.Millisecond)
	if !app.Exists("id:hint-copy-hint") {
		t.Fatal("the copy hint opens")
	}
	app.Hover("id:hint-paste")
	if app.Exists("id:hint-copy-hint") || !app.Exists("id:hint-paste-hint") {
		t.Fatal("the paste hint takes over at once")
	}
	app.HoverOut()

	// Filter: names and keywords match, every word has to.
	app.Type("id:language-query", "script")
	if !app.Exists("id:language-TypeScript") || app.Exists("id:language-Go") {
		t.Fatal("script matches TypeScript alone")
	}
	app.Clear("id:language-query")
	app.Type("id:language-query", "golang")
	if !app.Exists("id:language-Go") || app.Exists("id:language-Rust") {
		t.Fatal("a keyword matches Go")
	}
	app.Clear("id:language-query")
	app.Type("id:language-query", "cobol")
	if !app.Exists("id:language-empty") {
		t.Fatal("nothing matches cobol")
	}

	// Page ranges keep their length as the page moves.
	expect("pages", "[1] 2 3 4 5 … 20")
	for range 5 {
		app.Press("id:pages-next")
	}
	expect("pages", "1 … 5 [6] 7 … 20")

	// Drag and drop by keys: the new order shows while it saves.
	app.Focus("id:job-Build")
	app.Key("space")
	app.Key("down")
	app.Key("down")
	app.Key("space")
	expect("queue-state", "Saving…")
	app.Advance(queueSave)
	expect("queue-state", "Saved: Test, Lint, Build, Deploy")

	// Move: arrows move the splitter, Shift by ten steps, within bounds.
	app.Focus("id:splitter")
	app.Key("right")
	expect("split-width", "Sidebar 150 pt")
	app.Key("shift+right")
	expect("split-width", "Sidebar 240 pt")
	app.Key("shift+left")
	app.Key("shift+left")
	expect("split-width", "Sidebar 80 pt")

	// The demos are bare behaviors, which register nothing with the
	// bridge; every control is still named.
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{})
}
