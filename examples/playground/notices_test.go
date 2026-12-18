package main

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPlaygroundNotices(t *testing.T) {
	app, _ := mount(t, noticesSection)
	text := func(id string) string { return app.Find("id:" + id).Text }

	// The notes open all at once; the pinned draft refuses to close.
	app.Press("id:notes-open-all")
	app.Advance(300 * time.Millisecond)
	for _, id := range []string{"relnote-v1-content", "relnote-v2-content", "relnote-draft-content"} {
		if !app.Exists("id:" + id) {
			t.Fatalf("Expand all left %s closed", id)
		}
	}
	if h := app.Find("id:relnote-v1-header"); h.Props.Role != core.RoleHeader || h.Props.Level != 3 {
		t.Fatal("the trigger is not inside a heading")
	}
	app.Press("id:notes-close-all")
	app.Advance(300 * time.Millisecond)
	if app.Exists("id:relnote-v1-content") || !app.Exists("id:relnote-draft-content") {
		t.Fatal("Collapse all should close all but the pinned draft")
	}
	app.Press("id:draft-pinned")
	app.Press("id:relnote-draft")
	app.Advance(300 * time.Millisecond)
	if app.Exists("id:relnote-draft-content") || text("notes-state") != "Draft closed" {
		t.Fatalf("draft: shown=%v state=%q", app.Exists("id:relnote-draft-content"), text("notes-state"))
	}

	// A save shows loading, then saved; a sync fails as an error.
	app.Press("id:notice-save")
	if !app.Find("id:toast-t1").Props.Busy {
		t.Fatal("the save toast is not loading")
	}
	app.Press("id:notice-sync")
	app.Advance(noticeDelay)
	if app.Find("id:toast-t1").Props.Busy || app.Find("id:toast-t2").Props.Busy {
		t.Fatal("the save and the sync are still loading")
	}
	if got := app.Find("id:toast-t2").Props.Label; !strings.Contains(got, "Sync failed") {
		t.Fatalf("sync toast %q", got)
	}
	contract.Announced(t, app, "Sync failed, the server did not answer")

	// The update offers Later; the quota notice has no Dismiss.
	app.Press("id:notice-update")
	app.Press("id:notice-quota")
	if app.Exists("id:toast-quota") && len(app.Query("id:toast-quota label:Dismiss")) != 0 {
		t.Fatal("the quota notice can be dismissed")
	}
	app.Press("id:toasts-expanded")
	app.Press("label:Later")
	if app.Exists("id:toast-update") {
		t.Fatal("Later did not close the update")
	}

	// On top, the newest toast is the highest.
	app.Press("id:toasts-top")
	if r := app.Find("id:toasts").Frame; r.Origin.Y > 20 {
		t.Fatalf("toasts on top at %v", r)
	}
}
