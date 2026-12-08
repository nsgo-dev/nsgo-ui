package contract

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkTreeGrid(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternTreeGrid
	require(t, p, "Selector", opts.Selector)
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleTreeGrid)
	if strings.TrimSpace(app.Find(opts.Selector).Props.Label) == "" {
		t.Errorf("CheckPattern(%s): %q has no name", p, opts.Selector)
	}
	checkRoles(t, app, p, opts.Items, core.RoleRow)
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	if n := app.Find(opts.Selector).Props.Position.RowCount; n < len(opts.Items) {
		t.Errorf("CheckPattern(%s): %q reports %d rows, want %d or more", p, opts.Selector, n, len(opts.Items))
	}
	for i, sel := range opts.Items {
		props := app.Find(sel).Props
		if props.Level != 1 {
			t.Errorf("CheckPattern(%s): the top-level row %q has level %d, want 1", p, sel, props.Level)
		}
		if at := props.Position; at.RowIndex < 1 || at.PosInSet != i+1 || at.SetSize != len(opts.Items) {
			t.Errorf("CheckPattern(%s): %q reports row %d, %d of %d; want a row index and %d of %d", p, sel, at.RowIndex, at.PosInSet, at.SetSize, i+1, len(opts.Items))
		}
	}
	start := checkTabStops(t, app, p, opts.Items, enabled)
	branch := enabled[0]
	if b := app.Find(branch).Props; !b.Expandable || b.Expanded {
		t.Fatalf("CheckPattern(%s): the first row %q must be a collapsed branch", p, branch)
	}
	app.Focus(enabled[start])
	checkLinear(t, app, p, opts, enabled, "down", "up")
	app.Key("mod+home")
	expectFocus(t, app, p, enabled[0], "mod+home")
	app.Key("mod+end")
	expectFocus(t, app, p, enabled[len(enabled)-1], "mod+end")

	app.Key("home")
	app.Key("right")
	if !app.Find(branch).Props.Expanded {
		t.Errorf("CheckPattern(%s): Right did not expand %q", p, branch)
	}
	expectFocus(t, app, p, branch, "expanding it")
	app.Key("down")
	if f := focusedIn(app.Find(opts.Selector)); f == nil || f.Props.Role != core.RoleRow || f.Props.Level != 2 {
		t.Errorf("CheckPattern(%s): Down from the expanded %q did not focus its first child row, at level 2", p, branch)
	}
	app.Key("left")
	expectFocus(t, app, p, branch, "left from its child")
	app.Key("right")
	if f := focusedIn(app.Find(branch)); f == nil || f.Props.Role != core.RoleCell && f.Props.Role != core.RoleRowHeader {
		t.Errorf("CheckPattern(%s): Right on the expanded %q did not focus its first cell", p, branch)
	}
	if !app.Find(branch).Props.Expanded {
		t.Errorf("CheckPattern(%s): entering the cells of %q collapsed it", p, branch)
	}
	app.Key("left")
	expectFocus(t, app, p, branch, "left from its first cell")
	app.Key("left")
	if app.Find(branch).Props.Expanded {
		t.Errorf("CheckPattern(%s): Left did not collapse %q", p, branch)
	}
	expectFocus(t, app, p, branch, "collapsing it")
	if n := len(findRole(app.Find(opts.Selector), core.RoleRow)); n < len(opts.Items) {
		t.Errorf("CheckPattern(%s): %d rows show after collapsing %q, want %d or more", p, n, branch, len(opts.Items))
	}
}
