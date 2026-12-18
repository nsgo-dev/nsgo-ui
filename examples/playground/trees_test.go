package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
)

func TestPlaygroundTrees(t *testing.T) {
	app, bridge := mount(t, alone(treesSection))
	text := func(id string) string { return app.Find("id:" + id).Text }

	contract.CheckPattern(t, app, contract.PatternTree, contract.PatternOptions{
		Selector:   "id:upload-tree",
		Items:      ids("upload-src", "upload-docs", "upload-go.mod"),
		Checkboxes: ids("upload-src", "upload-docs", "upload-go.mod"),
	})

	// Checking a folder checks its files; unchecking one leaves it mixed.
	app.Press("id:upload-src-check")
	if got := text("upload-state"); got != "upload: src/main.go, src/ui/view.go, src/ui/theme.go" {
		t.Fatalf("checking src: %q", got)
	}
	app.Press("id:upload-reveal")
	if !app.Exists("id:upload-src/ui/theme.go") {
		t.Fatal("Reveal did not show theme.go")
	}
	app.Press("id:upload-src/ui/theme.go-check")
	if !app.Find("id:upload-src").Props.Indeterminate {
		t.Fatal("src should be mixed")
	}
	app.Press("id:upload-collapse")
	if app.Exists("id:upload-src/main.go") {
		t.Fatal("Collapse all left src open")
	}
	app.Press("id:upload-expand")
	if !app.Exists("id:upload-docs/api.md") || !app.Exists("id:upload-src/ui/view.go") {
		t.Fatal("Expand all did not show every file")
	}

	// The docs tree selects nothing, marks the current page and opens a
	// page after a moment.
	if p := app.Find("id:docs-guide/install").Props; p.SelectionItem {
		t.Fatalf("docs items are not selectable: %+v", p)
	}
	app.Press("id:docs-reference-row")
	if !app.Exists("id:docs-reference/core") {
		t.Fatal("a press should expand reference")
	}
	app.Press("id:docs-reference/core-row")
	if !app.Find("id:docs-reference/core").Props.Busy {
		t.Fatal("the page should be opening")
	}
	app.Advance(500 * time.Millisecond)
	app.Settle()
	if got := text("docs-state"); got != "page: reference/core · opened reference/core · itemPress" {
		t.Fatalf("docs state %q", got)
	}

	// The server tree loads folders as they expand; logs fails once.
	app.Press("id:server-/logs-toggle")
	if !app.Find("id:server-/logs").Props.Busy {
		t.Fatal("logs should be loading")
	}
	app.WaitUntil(3*time.Second, func() bool { return !app.Find("id:server-/logs").Props.Busy })
	if app.Exists("id:server-/logs/dir1") {
		t.Fatal("logs should have failed")
	}
	app.Press("id:server-/logs-toggle")
	app.Press("id:server-/logs-toggle")
	app.WaitUntil(3*time.Second, func() bool { return app.Exists("id:server-/logs/dir1") })

	// Agents expand, check and open through the same paths.
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Upload", Action: "setChecked", Args: []any{"go.mod"}},
			{Ref: "Server", Action: "expand", Args: []any{"srv"}},
		})
		if !res.OK {
			t.Errorf("act: %+v", res)
		}
	})
	app.Settle()
	if got := text("upload-state"); got != "upload: go.mod" {
		t.Fatalf("setChecked: %q", got)
	}
	app.WaitUntil(3*time.Second, func() bool { return app.Exists("id:server-/srv/file1.txt") })
	var res agent.ActResult
	app.Post(func() {
		bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Documentation", Action: "activate", Args: []any{"guide/first-app"}}}, func(r agent.ActResult) { res = r })
	})
	app.Advance(500 * time.Millisecond)
	app.Settle()
	if !res.OK || !strings.HasPrefix(text("docs-state"), "page: guide/first-app") {
		t.Fatalf("activate: %+v, %q", res, text("docs-state"))
	}
}
