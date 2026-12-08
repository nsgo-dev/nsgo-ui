package contract

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkMenubar(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternMenubar
	require(t, p, "Selector", opts.Selector)
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleMenu)
	checkRoles(t, app, p, opts.Items, core.RoleMenuItem)
	checkDisabledItems(t, app, p, opts)
	stop := checkTabStops(t, app, p, opts.Items, enabled)
	app.Focus(enabled[stop])

	fwd, bwd := opts.keys("right", "left")
	checkLinear(t, app, p, opts, enabled, fwd, bwd)

	// Remember the last focused trigger as the sole Tab stop.
	app.Key("home")
	app.Key(fwd)
	expectFocus(t, app, p, enabled[1], fwd+" moved to second trigger")
	if !isFocusable(app.Find(enabled[1])) || isFocusable(app.Find(enabled[0])) {
		t.Errorf("CheckPattern(%s): menubar did not remember %q as its Tab stop", p, enabled[1])
	}

	if opts.Content == "" {
		return
	}
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	app.Key(bwd)
	expectFocus(t, app, p, enabled[0], bwd+" moved back to first trigger")
	openKey := "down"
	if fwd == "down" {
		openKey = "right"
	}
	app.Key(openKey)
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %s on %q did not open %q", p, openKey, enabled[0], opts.Content)
	}
	checkRoles(t, app, p, []string{opts.Content}, core.RoleMenu)
	if len(opts.SubItems) > 0 {
		checkMenuItemRoles(t, app, p, opts.SubItems)
		expectFocus(t, app, p, opts.SubItems[0], openKey+" opened "+opts.Content)
	}

	returnTo := enabled[0]
	openContent := opts.Content
	if opts.SubContent != "" && fwd == "right" {
		app.Key("right")
		if app.Exists(opts.Content) {
			t.Errorf("CheckPattern(%s): Right did not close %q", p, opts.Content)
		}
		if !app.Exists(opts.SubContent) {
			t.Fatalf("CheckPattern(%s): Right did not switch to %q", p, opts.SubContent)
		}
		checkRoles(t, app, p, []string{opts.SubContent}, core.RoleMenu)
		returnTo = enabled[1]
		openContent = opts.SubContent
	}

	app.Key("escape")
	if app.Exists(openContent) {
		t.Errorf("CheckPattern(%s): Escape did not close %q", p, openContent)
	}
	expectFocus(t, app, p, returnTo, "Escape closed "+openContent)
}

func checkNavigationDisclosure(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternNavigationDisclosure
	require(t, p, "Selector", opts.Selector)
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleNavigation)
	checkRoles(t, app, p, []string{opts.Trigger}, core.RoleButton)

	// In disclosure-navigation every enabled top-level item is a Tab stop.
	for _, sel := range opts.enabled() {
		if !isFocusable(app.Find(sel)) {
			t.Errorf("CheckPattern(%s): top-level item %q must be a Tab stop", p, sel)
		}
	}

	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	if app.Find(opts.Trigger).Props.Expanded {
		t.Errorf("CheckPattern(%s): closed trigger %q is Expanded", p, opts.Trigger)
	}

	app.Focus(opts.Trigger)
	app.Key("enter")
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): Enter on %q did not open %q", p, opts.Trigger, opts.Content)
	}
	if !app.Find(opts.Trigger).Props.Expanded {
		t.Errorf("CheckPattern(%s): open trigger %q is not Expanded", p, opts.Trigger)
	}
	for _, sel := range opts.SubItems {
		v := app.Find(sel)
		if v.Props.Role != core.RoleLink {
			t.Errorf("CheckPattern(%s): %q has role %v, want RoleLink", p, sel, v.Props.Role)
		}
		if !isFocusable(v) {
			t.Errorf("CheckPattern(%s): link %q inside open %q is not focusable", p, sel, opts.Content)
		}
	}

	app.Key("escape")
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): Escape did not close %q", p, opts.Content)
	}
	if app.Find(opts.Trigger).Props.Expanded {
		t.Errorf("CheckPattern(%s): trigger %q stayed Expanded after Escape", p, opts.Trigger)
	}
	expectFocus(t, app, p, opts.Trigger, "Escape closed "+opts.Content)

	app.Press(opts.Trigger)
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): pressing %q did not open %q", p, opts.Trigger, opts.Content)
	}
	app.Press(opts.Trigger)
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): pressing %q again did not close %q", p, opts.Trigger, opts.Content)
	}
}
