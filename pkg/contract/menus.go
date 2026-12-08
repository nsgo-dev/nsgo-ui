package contract

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// checkMenuItemRoles reports the items of sels that are not menu items:
// RoleMenuItem, RoleMenuItemCheckbox or RoleMenuItemRadio.
func checkMenuItemRoles(t testing.TB, app *nsgotest.App, p Pattern, sels []string) {
	t.Helper()
	for _, sel := range sels {
		switch r := app.Find(sel).Props.Role; r {
		case core.RoleMenuItem, core.RoleMenuItemCheckbox, core.RoleMenuItemRadio:
		default:
			t.Errorf("CheckPattern(%s): %q has role %v, want a menu item role", p, sel, r)
		}
	}
}

// openMenu opens the menu of p with Down on its Trigger.
func openMenu(t testing.TB, app *nsgotest.App, p Pattern, opts PatternOptions) {
	t.Helper()
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	app.Focus(opts.Trigger)
	app.Key("down")
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): Down on %q did not open %q", p, opts.Trigger, opts.Content)
	}
}

// reach moves the focus to sel with Down, as a person does in a menu.
func reach(t testing.TB, app *nsgotest.App, p Pattern, sel string) {
	t.Helper()
	for range 50 {
		if app.Find(sel).Focused {
			return
		}
		app.Key("down")
	}
	expectFocus(t, app, p, sel, "moving down to it")
}

func checkSubmenu(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternSubmenu
	require(t, p, "SubTrigger", opts.SubTrigger)
	require(t, p, "SubContent", opts.SubContent)
	enabled := (PatternOptions{Items: opts.SubItems, Disabled: opts.Disabled}).enabled()
	needEnabled(t, p, enabled)
	openMenu(t, app, p, opts)
	checkRoles(t, app, p, []string{opts.SubTrigger}, core.RoleMenuItem)
	if app.Exists(opts.SubContent) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.SubContent)
	}
	reach(t, app, p, opts.SubTrigger)
	if app.Find(opts.SubTrigger).Props.Expanded {
		t.Errorf("CheckPattern(%s): the closed submenu's trigger %q is Expanded", p, opts.SubTrigger)
	}
	app.Key("right")
	if !app.Exists(opts.SubContent) {
		t.Fatalf("CheckPattern(%s): Right on %q did not open %q", p, opts.SubTrigger, opts.SubContent)
	}
	checkRoles(t, app, p, []string{opts.SubContent}, core.RoleMenu)
	checkMenuItemRoles(t, app, p, opts.SubItems)
	if !app.Find(opts.SubTrigger).Props.Expanded {
		t.Errorf("CheckPattern(%s): the open submenu's trigger %q is not Expanded", p, opts.SubTrigger)
	}
	expectFocus(t, app, p, enabled[0], "Right opened the submenu")
	app.Key("down")
	expectFocus(t, app, p, enabled[1], "Down in the submenu")
	app.Key("left")
	if app.Exists(opts.SubContent) {
		t.Errorf("CheckPattern(%s): Left did not close %q", p, opts.SubContent)
	}
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): Left in the submenu closed the menu %q", p, opts.Content)
	}
	expectFocus(t, app, p, opts.SubTrigger, "Left closed the submenu")
	app.Key("enter")
	if !app.Exists(opts.SubContent) {
		t.Fatalf("CheckPattern(%s): Enter on %q did not open %q", p, opts.SubTrigger, opts.SubContent)
	}
	expectFocus(t, app, p, enabled[0], "Enter opened the submenu")
	app.Key("escape")
	if app.Exists(opts.SubContent) || !app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): Escape in the submenu: submenu shown=%v, menu shown=%v; want only the menu", p, app.Exists(opts.SubContent), app.Exists(opts.Content))
	}
	expectFocus(t, app, p, opts.SubTrigger, "Escape closed the submenu")
	app.Key("escape")
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): Escape did not close %q", p, opts.Content)
	}
	expectFocus(t, app, p, opts.Trigger, "Escape closed the menu")
}

func checkMenuCheckItems(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternMenuCheckItems
	if len(opts.Checkboxes) == 0 && len(opts.Radios) < 2 {
		t.Fatalf("CheckPattern(%s): need Checkboxes or at least 2 Radios", p)
	}
	openMenu(t, app, p, opts)
	checkRoles(t, app, p, opts.Checkboxes, core.RoleMenuItemCheckbox)
	checkRoles(t, app, p, opts.Radios, core.RoleMenuItemRadio)
	for _, sel := range opts.Checkboxes {
		was := app.Find(sel).Props.Checked
		app.Press(sel)
		if !app.Exists(opts.Content) {
			t.Fatalf("CheckPattern(%s): pressing %q closed %q", p, sel, opts.Content)
		}
		if app.Find(sel).Props.Checked == was {
			t.Errorf("CheckPattern(%s): pressing %q left Checked %v", p, sel, was)
		}
		reach(t, app, p, sel)
		app.Key("enter")
		if !app.Exists(opts.Content) {
			t.Fatalf("CheckPattern(%s): Enter on %q closed %q", p, sel, opts.Content)
		}
		if app.Find(sel).Props.Checked != was {
			t.Errorf("CheckPattern(%s): Enter on %q did not flip it back to %v", p, sel, was)
		}
	}
	for i, sel := range opts.Radios {
		app.Press(sel)
		if !app.Exists(opts.Content) {
			t.Fatalf("CheckPattern(%s): pressing %q closed %q", p, sel, opts.Content)
		}
		for j, other := range opts.Radios {
			if got := app.Find(other).Props.Checked; got != (i == j) {
				t.Errorf("CheckPattern(%s): after pressing %q, %q Checked = %v", p, sel, other, got)
			}
		}
	}
	app.Key("escape")
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): Escape did not close %q", p, opts.Content)
	}
}
