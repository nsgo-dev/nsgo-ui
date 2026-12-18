package main

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// pictures counts the images in v: an avatar keeps its previous picture
// under the new one while that loads.
func pictures(v *nsgotest.View) int {
	n := 0
	if v.Kind == nsgotest.KindImage {
		n++
	}
	for _, c := range v.Children {
		n += pictures(c)
	}
	return n
}

func TestPlaygroundLayouts(t *testing.T) {
	app, bridge := mount(t, alone(layoutsSection))

	// The photo loads; changing it keeps it shown until the new one loads.
	app.Load("id:avatar-ada-photo", core.Size{Width: 32, Height: 32})
	if got := app.Find("id:avatar-status").Text; got != "loaded" {
		t.Fatalf("avatar status = %q", got)
	}
	app.Press("id:avatar-swap")
	if got := app.Find("id:avatar-status").Text; got != "loading" || pictures(app.Find("id:avatar-ada")) != 2 {
		t.Fatalf("after a change: status %q pictures %v", got, pictures(app.Find("id:avatar-ada")))
	}
	app.Load("id:avatar-ada-photo", core.Size{Width: 32, Height: 32})
	if pictures(app.Find("id:avatar-ada")) != 1 {
		t.Fatal("the previous photo must go once the new one loads")
	}

	contract.CheckPattern(t, app, contract.PatternWindowSplitter, contract.PatternOptions{
		Selector:    "id:grip-files",
		Items:       ids("pane-files", "pane-code"),
		Collapsible: true,
	})
	contract.CheckRTL(t, app, contract.PatternOptions{Selector: "id:grip-files", Items: ids("pane-files", "pane-code")})
	app.Press("id:editor-reset")
	if got := app.Find("id:editor-layout").Text; got != "25 / 45 / 30 · imperative" {
		t.Fatalf("layout = %q", got)
	}

	// The log starts at its end; back at the top the latest-lines button
	// shows and an agent scrolls to the end again.
	if app.Exists("id:build-log-latest") {
		t.Fatal("the log must open at its end")
	}
	app.Press("id:build-log-top")
	if !app.Exists("id:build-log-latest") {
		t.Fatal("the latest-lines button must show away from the end")
	}
	app.Post(func() {
		for _, s := range []agent.Step{
			{Ref: "Layout > Build log", Action: "scrollToEnd"},
			{Ref: "Layout > Editor panes", Action: "collapse", Args: []any{"files"}},
		} {
			if res := bridge.Act(context.Background(), []agent.Step{s}); !res.OK {
				t.Errorf("%s.%s: %+v", s.Ref, s.Action, res.Error)
			}
		}
	})
	app.Settle()
	if app.Exists("id:build-log-latest") {
		t.Fatal("scrollToEnd must bring the log back to its end")
	}
	if w := app.FindMounted("id:pane-files").Frame.Size.Width; w != 0 {
		t.Fatalf("collapsed files pane is %v wide", w)
	}
}
