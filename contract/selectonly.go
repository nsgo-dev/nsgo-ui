package contract

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkSelect(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternSelect
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	checkRoles(t, app, p, []string{opts.Trigger}, core.RoleCombobox)
	trigger := app.Find(opts.Trigger)
	if strings.TrimSpace(trigger.Props.Label) == "" && (trigger.Props.LabelledBy == nil || len(*trigger.Props.LabelledBy) == 0) {
		t.Errorf("CheckPattern(%s): trigger %q has no name", p, opts.Trigger)
	}
	if !isFocusable(trigger) {
		t.Errorf("CheckPattern(%s): trigger %q is not a Tab stop", p, opts.Trigger)
	}
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	for _, key := range []string{"down", "up", "enter", "space"} {
		app.Focus(opts.Trigger)
		app.Key(key)
		if !app.Exists(opts.Content) {
			t.Fatalf("CheckPattern(%s): %s on %q did not open %q", p, key, opts.Trigger, opts.Content)
		}
		if !app.Find(opts.Trigger).Props.Expanded {
			t.Errorf("CheckPattern(%s): open trigger %q is not Expanded", p, opts.Trigger)
		}
		app.Key("escape")
		if app.Exists(opts.Content) {
			t.Fatalf("CheckPattern(%s): Escape did not close %q", p, opts.Content)
		}
		if !app.Find(opts.Trigger).Focused {
			t.Errorf("CheckPattern(%s): Escape left the focus off %q", p, opts.Trigger)
		}
	}
	app.Focus(opts.Trigger)
	app.Key("down")
	checkRoles(t, app, p, opts.Items, core.RoleOption)
	checkDisabledItems(t, app, p, opts)
	item := enabled[len(enabled)-1]
	label := app.Find(item).Props.Label
	app.Press(item)
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): pressing %q left %q open", p, item, opts.Content)
	}
	if got := app.Find(opts.Trigger).Props.Value.Text; label != "" && !strings.Contains(got, label) {
		t.Errorf("CheckPattern(%s): trigger's value is %q after choosing %q", p, got, label)
	}
	app.Focus(opts.Trigger)
	app.Key("down")
	if !app.Find(item).Props.Selected {
		t.Errorf("CheckPattern(%s): the chosen %q is not selected", p, item)
	}
	app.Key("escape")
}
