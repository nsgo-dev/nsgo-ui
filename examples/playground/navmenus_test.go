package main

import (
	"context"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
)

func TestPlaygroundNavMenus(t *testing.T) {
	app, bridge := mount(t, alone(navMenusSection))
	status := func() string { return app.Find("id:navmenus-state").Text }

	contract.CheckPattern(t, app, contract.PatternMenubar, contract.PatternOptions{
		Selector:   "id:app-menubar",
		Items:      ids("mb-file", "mb-edit", "mb-help"),
		Content:    "id:mb-file-menu",
		SubItems:   ids("mb-new", "mb-autosave"),
		SubContent: "id:mb-edit-menu",
	})

	contract.CheckPattern(t, app, contract.PatternNavigationDisclosure, contract.PatternOptions{
		Selector: "id:site-nav",
		Trigger:  "id:nav-docs",
		Content:  "id:nav-docs-panel",
		Items:    ids("nav-docs", "nav-guides", "nav-pricing"),
		SubItems: ids("nav-start", "nav-api"),
	})

	contract.CheckPattern(t, app, contract.PatternNavigationDisclosure, contract.PatternOptions{
		Selector: "id:side-nav",
		Trigger:  "id:side-ws",
		Content:  "id:side-ws-panel",
		Items:    ids("side-ws"),
		SubItems: ids("side-members"),
	})

	// Agent reveals a checkbox inside the menubar and a link inside the navigation menu.
	app.Post(func() {
		act := func(steps ...agent.Step) agent.ActResult { return bridge.Act(context.Background(), steps) }
		for _, s := range []agent.Step{
			{Ref: "App bar > Auto save", Action: "toggle"},
			{Ref: "Site nav > Getting started", Action: "press"},
		} {
			if res := act(s); !res.OK {
				t.Errorf("%s.%s: %+v", s.Ref, s.Action, res)
			}
		}
	})
	app.Settle()
	if !strings.Contains(status(), "page:start") {
		t.Fatalf("status = %q, want page:start", status())
	}
}
