package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPlaygroundSheets(t *testing.T) {
	app, bridge := mount(t, alone(sheetsSection), safetySection)
	state := func() string { return app.Find("id:sheets-state").Text }
	contract.CheckPattern(t, app, contract.PatternAlertDialog, contract.PatternOptions{Trigger: "id:close-document", Content: "id:unsaved-dialog"})
	app.Focus("id:close-document")
	app.Key("enter")
	if !app.Find("id:unsaved-discard").Focused {
		t.Fatal("Don't save, the first close part, did not take the focus")
	}
	app.Press("id:unsaved-discard")
	if !strings.HasSuffix(state(), "notes discarded") {
		t.Fatalf("after Don't save: state %q", state())
	}

	// The sheet opens at a third of the window, leaving the page usable.
	app.Press("id:comments")
	app.Settle()
	if !strings.HasPrefix(state(), "Sheet at 35%") {
		t.Fatalf("state %q", state())
	}
	app.Press("id:delete-project")
	if !app.Exists("id:delete-dialog") {
		t.Fatal("the page above the small sheet is not usable")
	}
	app.Press("id:delete-cancel")
	// The handle moves it up, where it is modal.
	app.Press("id:comments-handle")
	if !strings.HasPrefix(state(), "Sheet at 90%") {
		t.Fatalf("after the handle: state %q", state())
	}
	app.Key("escape")
	if app.Exists("id:comments-sheet") {
		t.Fatal("Escape did not close the sheet")
	}

	// The queued confirmations show one at a time.
	app.Press("id:delete-files")
	for _, ok := range []string{"id:confirm-ok", "id:confirm-cancel", "id:confirm-ok"} {
		if len(app.Query("id:confirm-dialog")) != 1 {
			t.Fatal("not exactly one confirmation shows")
		}
		app.Press(ok)
		app.Advance(500 * time.Millisecond)
	}
	if app.Exists("id:confirm-dialog") || !strings.Contains(state(), "a.txt done · b.txt kept · c.txt done") {
		t.Fatalf("after the queue: state %q", state())
	}

	// The slow publish keeps its dialog open, pending, for a second.
	app.Press("id:publish-release")
	var res agent.ActResult
	app.Post(func() {
		bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Publish the release?", Action: "confirm"}}, func(r agent.ActResult) { res = r })
	})
	app.Settle()
	if !app.Exists("id:confirm-dialog") || !app.Find("id:confirm-ok").Props.Busy {
		t.Fatal("the slow confirm is not pending")
	}
	app.Advance(1100 * time.Millisecond)
	app.Settle()
	if !res.OK || app.Exists("id:confirm-dialog") || !strings.HasSuffix(state(), "release done") {
		t.Fatalf("slow confirm: %+v, state %q", res, state())
	}

	// A pull from the bottom edge brings the sheet in: the test window is
	// 4000 points tall, so its smallest snap point shows 1400.
	app.Pan("id:comments-edge", core.Point{Y: -20}, core.Point{Y: -1200})
	if !app.Exists("id:comments-sheet") {
		t.Fatal("pulling from the edge did not open the sheet")
	}
}
