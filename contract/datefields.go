package contract

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkSpinButtonSegments(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternSpinButtonSegments
	require(t, p, "Selector", opts.Selector)
	segs := opts.Items
	if len(segs) < 2 {
		t.Fatalf("CheckPattern(%s): need at least 2 segment Items, got %d", p, len(segs))
	}
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleGroup)
	if strings.TrimSpace(app.Find(opts.Selector).Props.Label) == "" {
		t.Errorf("CheckPattern(%s): %q has no name", p, opts.Selector)
	}
	checkRoles(t, app, p, segs, core.RoleSpinButton)
	val := func(sel string) core.AccessibilityValue { return app.Find(sel).Props.Value }
	for _, sel := range segs {
		v := app.Find(sel)
		if strings.TrimSpace(v.Props.Label) == "" {
			t.Errorf("CheckPattern(%s): segment %q has no name", p, sel)
		}
		if !v.Props.Value.IsRange() {
			t.Errorf("CheckPattern(%s): segment %q reports no finite range", p, sel)
		}
		if !isFocusable(v) {
			t.Errorf("CheckPattern(%s): segment %q is not a Tab stop", p, sel)
		}
	}
	// The arrows move between the segments.
	app.Focus(segs[0])
	expectFocus(t, app, p, segs[0], "focusing it")
	for i := 1; i < len(segs); i++ {
		app.Key("right")
		expectFocus(t, app, p, segs[i], "right")
	}
	for i := len(segs) - 2; i >= 0; i-- {
		app.Key("left")
		expectFocus(t, app, p, segs[i], "left")
	}
	// Up and Down step the focused segment, Down undoing Up.
	before := val(segs[0])
	app.Key("up")
	if val(segs[0]) == before {
		t.Errorf("CheckPattern(%s): Up left %q at %+v", p, segs[0], before)
	}
	app.Key("down")
	if got := val(segs[0]); got != before && !before.NoNow {
		t.Errorf("CheckPattern(%s): Down after Up left %q at %+v, want %+v", p, segs[0], got, before)
	}
	// Backspace empties a segment, then moves back.
	last := segs[len(segs)-1]
	app.Focus(last)
	app.Key("backspace")
	if v := val(last); !v.NoNow {
		t.Errorf("CheckPattern(%s): Backspace left %q at %+v", p, last, v)
	}
	app.Key("backspace")
	expectFocus(t, app, p, segs[len(segs)-2], "backspace on an empty segment")
	// Digits fill the segments, the focus moving on as each fills.
	if opts.Text != "" {
		app.Focus(segs[0])
		for _, r := range opts.Text {
			app.Key(string(r))
		}
		for _, sel := range segs {
			if v := val(sel); v.NoNow || strings.TrimSpace(v.Text) == "" {
				t.Errorf("CheckPattern(%s): typing %q left %q empty", p, opts.Text, sel)
			}
		}
		expectFocus(t, app, p, last, "typing "+opts.Text)
	}
}

func checkDatePickerDialog(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternDatePickerDialog
	require(t, p, "Selector", opts.Selector)
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	if len(opts.Items) == 0 {
		t.Fatalf("CheckPattern(%s): need a day Item to pick", p)
	}
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	if strings.TrimSpace(app.Find(opts.Trigger).Props.Label) == "" {
		t.Errorf("CheckPattern(%s): %q has no name", p, opts.Trigger)
	}
	checkRoles(t, app, p, []string{opts.Trigger}, core.RoleButton)
	open := func(how string) {
		t.Helper()
		if !app.Exists(opts.Content) {
			t.Fatalf("CheckPattern(%s): %s did not show %q", p, how, opts.Content)
		}
		checkRoles(t, app, p, []string{opts.Content}, core.RoleDialog)
		if strings.TrimSpace(app.Find(opts.Content).Props.Label) == "" {
			t.Errorf("CheckPattern(%s): the dialog %q has no name", p, opts.Content)
		}
		if !hasFocus(app.Find(opts.Content)) {
			t.Errorf("CheckPattern(%s): %s did not move the focus into %q", p, how, opts.Content)
		}
	}
	app.Press(opts.Trigger)
	open("pressing " + opts.Trigger)
	app.Key("escape")
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): Escape did not close %q", p, opts.Content)
	}
	expectFocus(t, app, p, opts.Trigger, "escape")
	app.Focus(opts.Selector)
	app.Key("alt+down")
	open("Alt+Down in " + opts.Selector)
	before := app.Find(opts.Selector).Text
	app.Press(opts.Items[0])
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): picking %q did not close %q", p, opts.Items[0], opts.Content)
	}
	if got := app.Find(opts.Selector).Text; strings.TrimSpace(got) == "" || got == before {
		t.Errorf("CheckPattern(%s): picking %q left %q at %q", p, opts.Items[0], opts.Selector, got)
	}
	if !hasFocus(app.Find(opts.Selector)) && !app.Find(opts.Trigger).Focused {
		t.Errorf("CheckPattern(%s): the focus did not come back to %q or %q", p, opts.Selector, opts.Trigger)
	}
}
