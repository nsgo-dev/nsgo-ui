package contract

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// hoverWait outlasts the open and close delays of tooltips and hover cards.
const hoverWait = 2 * time.Second

func checkHoverOverlay(t testing.TB, app *nsgotest.App, p Pattern, opts PatternOptions) {
	t.Helper()
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	if app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): %q must start closed", p, opts.Content)
	}
	app.Hover(opts.Trigger)
	app.Advance(hoverWait)
	if !app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): resting the pointer on %q did not show %q", p, opts.Trigger, opts.Content)
	}
	app.HoverOut()
	app.Advance(hoverWait)
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): %q stayed after the pointer left", p, opts.Content)
	}

	app.Focus(opts.Trigger)
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): focusing %q did not show %q", p, opts.Trigger, opts.Content)
	}
	expectFocus(t, app, p, opts.Trigger, "showing "+opts.Content)
	if hasFocus(app.Find(opts.Content)) {
		t.Errorf("CheckPattern(%s): %q took the focus", p, opts.Content)
	}
	if p == PatternTooltip {
		if !described(app.Find(opts.Trigger)) {
			t.Errorf("CheckPattern(%s): the tooltip does not describe %q", p, opts.Trigger)
		}
	} else {
		checkRoles(t, app, p, []string{opts.Content}, core.RoleGroup)
	}
	app.Key("escape")
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): Escape did not hide %q", p, opts.Content)
	}
	expectFocus(t, app, p, opts.Trigger, "escape")
	app.Hover(opts.Trigger)
	app.Advance(hoverWait)
	if app.Exists(opts.Content) {
		t.Errorf("CheckPattern(%s): %q reopened under the pointer after Escape", p, opts.Content)
	}
	app.HoverOut()
}

// described reports whether v, or the trigger view holding it, has an
// accessibility description.
func described(v *nsgotest.View) bool {
	for ; v != nil; v = v.Parent {
		if strings.TrimSpace(v.Props.Description) != "" {
			return true
		}
	}
	return false
}

// swipes are the swipes PatternDrawer tries on an open drawer.
var swipes = []core.Point{{X: 80}, {X: -80}, {Y: 80}, {Y: -80}}

func checkDrawer(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternDrawer
	checkDialog(t, app, p, core.RoleDialog, true, opts)
	app.Press(opts.Trigger)
	if !app.Exists(opts.Content) {
		t.Fatalf("CheckPattern(%s): pressing %q did not show %q", p, opts.Trigger, opts.Content)
	}
	for _, d := range swipes {
		app.Drag(opts.Content, d)
		if !app.Exists(opts.Content) {
			if !app.Find(opts.Trigger).Focused {
				t.Errorf("CheckPattern(%s): focus did not return to %q after a swipe", p, opts.Trigger)
			}
			return
		}
	}
	t.Errorf("CheckPattern(%s): no swipe closed %q", p, opts.Content)
	app.Key("escape")
}

func checkToastRegion(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternToastRegion
	require(t, p, "Selector", opts.Selector)
	if len(opts.Items) == 0 {
		t.Fatalf("CheckPattern(%s): need a shown toast", p)
	}
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleRegion)
	checkRoles(t, app, p, opts.Items, core.RoleStatus)
	if strings.TrimSpace(app.Find(opts.Selector).Props.Label) == "" {
		t.Errorf("CheckPattern(%s): region %q has no label", p, opts.Selector)
	}
	for _, sel := range opts.Items {
		if strings.TrimSpace(app.Find(sel).Props.Label) == "" {
			t.Errorf("CheckPattern(%s): toast %q has no label", p, sel)
		}
	}
	key := opts.Shortcut
	if key == "" {
		key = "f6"
	}
	app.Key(key)
	newest := opts.Items[len(opts.Items)-1]
	expectFocus(t, app, p, newest, key)
	app.Advance(time.Minute)
	for _, sel := range opts.Items {
		if !app.Exists(sel) {
			t.Errorf("CheckPattern(%s): toast %q closed while focus was in the region", p, sel)
		}
	}
}
