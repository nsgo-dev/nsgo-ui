package contract

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkTriggerMenu(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternTriggerMenu
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	require(t, p, "Text", opts.Text)
	enabled := opts.enabled()
	if len(enabled) == 0 {
		t.Fatalf("CheckPattern(%s): need an enabled item", p)
	}
	shortcut := opts.Shortcut
	if shortcut == "" {
		shortcut = "ctrl+space"
	}
	in := app.Find(opts.Trigger)
	if r := in.Props.Role; r != core.RoleCombobox && r != core.RoleTextField {
		t.Errorf("CheckPattern(%s): %q has role %v, want a combobox or a text field", p, opts.Trigger, r)
	}
	combobox := in.Props.Role == core.RoleCombobox
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	app.Type(opts.Trigger, opts.Text)
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): typing %q did not open %q", p, opts.Text, opts.Content)
	}
	if combobox && !app.Find(opts.Trigger).Props.Expanded {
		t.Errorf("CheckPattern(%s): open input %q is not Expanded", p, opts.Trigger)
	}
	if list := findRole(app.Find(opts.Content), core.RoleListbox); len(list) == 0 {
		t.Errorf("CheckPattern(%s): %q holds no RoleListbox", p, opts.Content)
	}
	checkRoles(t, app, p, opts.Items, core.RoleOption)
	if !app.Find(enabled[0]).Props.Selected {
		t.Errorf("CheckPattern(%s): the first enabled item %q is not highlighted", p, enabled[0])
	}
	for _, sel := range enabled[1:] {
		app.Key("down")
		if !app.Find(sel).Props.Selected {
			t.Errorf("CheckPattern(%s): Down did not highlight %q", p, sel)
		}
		if !app.Find(opts.Trigger).Focused {
			t.Errorf("CheckPattern(%s): Down moved the focus out of %q", p, opts.Trigger)
		}
	}
	app.Key("escape")
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): Escape did not close %q", p, opts.Content)
	}
	if !app.Find(opts.Trigger).Focused {
		t.Errorf("CheckPattern(%s): focus left the input %q", p, opts.Trigger)
	}
	before := app.Find(opts.Trigger).Text
	app.Key(shortcut)
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %s did not reopen the dismissed match", p, shortcut)
	}
	app.Press(enabled[0])
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): pressing %q did not close %q", p, enabled[0], opts.Content)
	}
	if app.Find(opts.Trigger).Text == before {
		t.Errorf("CheckPattern(%s): pressing %q did not insert it", p, enabled[0])
	}
	if !app.Find(opts.Trigger).Focused {
		t.Errorf("CheckPattern(%s): pressing %q moved the focus out of %q", p, enabled[0], opts.Trigger)
	}
}
