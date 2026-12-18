package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
)

func TestPlaygroundPopups(t *testing.T) {
	app, _ := mount(t, popupSection)

	contract.CheckPattern(t, app, contract.PatternPopover, contract.PatternOptions{Trigger: "id:share-link", Content: "id:share-panel"})
	contract.CheckPattern(t, app, contract.PatternSheetMenu, contract.PatternOptions{Trigger: "id:quick", Content: "id:quick-sheet", Items: ids("quick-pin", "quick-copy-id")})
	app.Press("id:share-link")
	contract.CheckPattern(t, app, contract.PatternNestedMenu, contract.PatternOptions{
		Trigger: "id:share-access", Content: "id:share-access-menu", Parent: "id:share-panel", Items: ids("access-anyone", "access-members"),
	})
	app.Key("escape")

	// The shortcut hint follows the platform.
	hint := func() string { return app.Find("id:share-link").Children[0].Text }
	if got := hint(); got != "Share link (⇧⌘L)" {
		t.Fatalf("Apple hint = %q", got)
	}
	contract.SetPlatform(app, contract.PlatformOther)
	if got := hint(); got != "Share link (Ctrl+Shift+L)" {
		t.Fatalf("other hint = %q", got)
	}
	contract.SetPlatform(app, contract.PlatformApple)
	contract.CheckPattern(t, app, contract.PatternDialog, contract.PatternOptions{Trigger: "id:note", Content: "id:note-dialog"})

	// The trap-focus popover opens on its shortcut, beside its trigger with
	// its arrow.
	app.Focus("id:note")
	app.Key("mod+shift+l")
	if !app.Exists("id:share-panel") || !app.Exists("id:share-arrow") {
		t.Fatal("the shortcut did not open the share popover")
	}
	for range 4 {
		app.Key("tab")
		if app.Find("id:share-link").Focused {
			t.Fatal("Tab left the trap-focus popover")
		}
	}
	app.Key("escape")
	if !app.Find("id:note").Focused {
		t.Fatal("focus did not return to where the shortcut was pressed")
	}

	// The sheet menu picks an item.
	app.Press("id:quick")
	app.Press("id:quick-pin")
	if got := app.Find("id:popup-state").Text; got != "Note closed · sheet chose pin" {
		t.Fatalf("state = %q", got)
	}

	// An unsaved note refuses Escape; the nested discard dialog closes
	// alone, then the note closes.
	app.Press("id:note")
	app.Type("id:note-text", "Ship on Friday")
	app.Key("escape")
	if !app.Exists("id:note-dialog") {
		t.Fatal("an unsaved note was dismissed")
	}
	app.Press("id:note-discard")
	app.Press("id:discard-confirm")
	if app.Exists("id:discard-dialog") || !app.Exists("id:note-dialog") {
		t.Fatal("discarding closed the wrong dialog")
	}
	app.Key("escape")
	if app.Exists("id:note-dialog") {
		t.Fatal("a discarded note was not dismissed")
	}
	if got := app.Find("id:popup-state").Text; got != "Note closed · refused escapeKey · sheet chose pin" {
		t.Fatalf("state = %q", got)
	}
}
