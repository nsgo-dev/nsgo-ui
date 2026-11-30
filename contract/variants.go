package contract

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkNestedMenu(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternNestedMenu
	require(t, p, "Parent", opts.Parent)
	require(t, p, "Trigger", opts.Trigger)
	if !app.Exists(opts.Parent) {
		t.Fatalf("CheckPattern(%s): the parent overlay %q must be open", p, opts.Parent)
	}
	if !inside(app, opts.Trigger, app.Find(opts.Parent)) {
		t.Errorf("CheckPattern(%s): the trigger %q is not inside %q", p, opts.Trigger, opts.Parent)
	}
	checkMenuAs(t, app, p, opts)
	if !app.Exists(opts.Parent) {
		t.Errorf("CheckPattern(%s): Escape on the menu also closed %q", p, opts.Parent)
	}
}

func checkSheetMenu(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternSheetMenu
	checkMenuAs(t, app, p, opts)
	app.Focus(opts.Trigger)
	app.Key("down")
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): Down on %q did not open %q again", p, opts.Trigger, opts.Content)
	}
	if !modalMarked(app.Find(opts.Content)) {
		t.Errorf("CheckPattern(%s): the sheet %q is not marked modal (no dialog role on or around it)", p, opts.Content)
	}
	for range 3 {
		app.Key("tab")
	}
	if !hasFocus(app.Find(opts.Content)) {
		t.Errorf("CheckPattern(%s): Tab moved focus out of the sheet %q", p, opts.Content)
	}
	app.Drag(opts.Content, core.Point{Y: 80})
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): a swipe down did not close the sheet %q", p, opts.Content)
		app.Key("escape")
		return
	}
	expectFocus(t, app, p, opts.Trigger, "swiping the sheet closed")
}

func checkFormControl(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternFormControl
	require(t, p, "Selector", opts.Selector)
	require(t, p, "Trigger", opts.Trigger)
	ctl := app.Find(opts.Selector)
	if strings.TrimSpace(ctl.Props.Label) == "" {
		t.Errorf("CheckPattern(%s): %q has no name", p, opts.Selector)
	}
	input := ctl.Kind == nsgotest.KindInput
	if input && opts.Text == "" {
		t.Fatalf("CheckPattern(%s): Text is required for the input %q", p, opts.Selector)
	}
	if ctl.Props.Invalid {
		t.Errorf("CheckPattern(%s): %q shows invalid before any submit", p, opts.Selector)
	}
	app.Press(opts.Trigger)
	if !app.Find(opts.Selector).Props.Invalid {
		t.Fatalf("CheckPattern(%s): a submit left %q valid; its value must start invalid", p, opts.Selector)
	}
	if !hasFocus(app.Find(opts.Selector)) {
		t.Errorf("CheckPattern(%s): a blocked submit did not focus %q", p, opts.Selector)
	}
	switch {
	case input:
		app.Type(opts.Selector, opts.Text)
	case len(opts.Items) > 0:
		app.Press(opts.Items[0])
	default:
		app.Press(opts.Selector)
	}
	if app.Find(opts.Selector).Props.Invalid {
		t.Errorf("CheckPattern(%s): %q stayed invalid after taking a valid value", p, opts.Selector)
	}
}

// inside reports whether sel locates v or a view inside it.
func inside(app *nsgotest.App, sel string, v *nsgotest.View) bool {
	target := app.Find(sel)
	for w := target; w != nil; w = w.Parent {
		if w == v {
			return true
		}
	}
	return false
}
