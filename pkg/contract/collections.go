package contract

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkCommand(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternCommand
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	checkRoles(t, app, p, []string{opts.Trigger}, core.RoleCombobox)
	checkRoles(t, app, p, []string{opts.Content}, core.RoleListbox)
	checkRoles(t, app, p, opts.Items, core.RoleOption)
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	highlight := func(want, after string) {
		t.Helper()
		for _, sel := range opts.Items {
			on := app.Exists(sel) && app.Find(sel).Props.Selected
			if on != (sel == want) {
				t.Errorf("CheckPattern(%s): %q highlighted=%v after %s, want %q", p, sel, on, after, want)
			}
		}
		expectFocus(t, app, p, opts.Trigger, after)
	}
	app.Focus(opts.Trigger)
	app.Key("home")
	highlight(enabled[0], "home")
	app.Key("down")
	highlight(enabled[1], "down")
	app.Key("up")
	highlight(enabled[0], "up")
	app.Key("end")
	highlight(enabled[len(enabled)-1], "end")

	last := enabled[len(enabled)-1]
	app.Type(opts.Trigger, app.Find(last).Props.Label)
	if !app.Exists(last) || !app.Find(last).Props.Selected {
		t.Errorf("CheckPattern(%s): typing the label of %q did not highlight it", p, last)
	}
	app.Clear(opts.Trigger)
	for _, sel := range opts.Items {
		if !app.Exists(sel) {
			t.Errorf("CheckPattern(%s): %q stayed hidden after clearing the query", p, sel)
		}
	}
}

func checkTree(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternTree
	require(t, p, "Selector", opts.Selector)
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleTree)
	checkRoles(t, app, p, opts.Items, core.RoleTreeItem)
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	start := checkTabStops(t, app, p, opts.Items, enabled)
	branch := enabled[0]
	if b := app.Find(branch).Props; !b.Expandable || b.Expanded {
		t.Fatalf("CheckPattern(%s): the first item %q must be a collapsed branch", p, branch)
	}
	app.Focus(enabled[start])
	checkLinear(t, app, p, opts, enabled, "down", "up")

	app.Key("home")
	app.Key("right")
	if !app.Find(branch).Props.Expanded {
		t.Errorf("CheckPattern(%s): Right did not expand %q", p, branch)
	}
	expectFocus(t, app, p, branch, "expanding it")
	level := app.Find(branch).Props.Level
	app.Key("right")
	if f := focusedIn(app.Find(opts.Selector)); f == nil || f.Props.Role != core.RoleTreeItem || f.Props.Level != level+1 {
		t.Errorf("CheckPattern(%s): Right on the expanded %q did not focus its first child", p, branch)
	}
	app.Key("left")
	expectFocus(t, app, p, branch, "left from its child")
	app.Key("left")
	if app.Find(branch).Props.Expanded {
		t.Errorf("CheckPattern(%s): Left did not collapse %q", p, branch)
	}
	expectFocus(t, app, p, branch, "collapsing it")
	if len(opts.Checkboxes) > 0 {
		checkTreeChecks(t, app, opts)
	}
	if opts.Reorder {
		checkTreeReorder(t, app, opts, branch)
	}
}

// checkTreeChecks checks and unchecks each checkable item with Space,
// leaving the selection as it was, going down from the first.
func checkTreeChecks(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternTree
	app.Key("home")
	for i, item := range opts.Checkboxes {
		if i > 0 {
			app.Key("down")
		}
		expectFocus(t, app, p, item, "going down to it")
		before := app.Find(item).Props
		app.Key("space")
		after := app.Find(item).Props
		if after.Checked == before.Checked {
			t.Errorf("CheckPattern(%s): Space did not check %q", p, item)
		}
		if after.Selected != before.Selected {
			t.Errorf("CheckPattern(%s): Space on the checkable %q changed its selection", p, item)
		}
		app.Key("space")
		if app.Find(item).Props.Checked != before.Checked {
			t.Errorf("CheckPattern(%s): Space again did not uncheck %q", p, item)
		}
		expectFocus(t, app, p, item, "checking it")
	}
}

// checkTreeReorder picks item up with the keyboard, puts it back with
// Escape, and moves it with Down and Enter.
func checkTreeReorder(t testing.TB, app *nsgotest.App, opts PatternOptions, item string) {
	t.Helper()
	const p = PatternTree
	place := func() []string {
		var out []string
		for _, v := range findRole(app.Find(opts.Selector), core.RoleTreeItem) {
			out = append(out, v.Props.Label)
		}
		return out
	}
	before := place()
	app.Key("space")
	app.Key("down")
	app.Key("escape")
	if got := place(); !slices.Equal(got, before) {
		t.Errorf("CheckPattern(%s): Escape did not cancel the move: %v, want %v", p, got, before)
	}
	expectFocus(t, app, p, item, "canceling a move")
	app.Key("space")
	app.Key("down")
	app.Key("enter")
	if got := place(); slices.Equal(got, before) {
		t.Errorf("CheckPattern(%s): Space, Down and Enter did not move %q", p, item)
	}
	expectFocus(t, app, p, item, "moving it")
}
