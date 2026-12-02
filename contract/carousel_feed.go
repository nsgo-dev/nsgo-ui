package contract

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkCarousel(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternCarousel
	require(t, p, "Selector", opts.Selector)
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleRegion)
	if strings.TrimSpace(app.Find(opts.Selector).Props.Label) == "" {
		t.Errorf("CheckPattern(%s): carousel region %q has no name", p, opts.Selector)
	}
	if len(opts.Items) < 2 {
		t.Fatalf("CheckPattern(%s): need at least 2 slide Items, got %d", p, len(opts.Items))
	}
	total := len(opts.Items)
	for i, sel := range opts.Items {
		v := app.FindMounted(sel)
		if v.Props.Role != core.RoleGroup {
			t.Errorf("CheckPattern(%s): %q has role %v, want %v", p, sel, v.Props.Role, core.RoleGroup)
		}
		want := fmt.Sprintf("%d of %d", i+1, total)
		if !strings.Contains(v.Props.Label, want) && !strings.Contains(v.Props.Description, want) {
			t.Errorf("CheckPattern(%s): slide %q label %q / description %q does not identify %q", p, sel, v.Props.Label, v.Props.Description, want)
		}
	}

	checkInert := func(activeIdx int, after string) {
		t.Helper()
		v := app.FindMounted(opts.Items[activeIdx])
		if v.Props.ElementsHidden {
			t.Errorf("CheckPattern(%s): active slide %q is ElementsHidden after %s", p, opts.Items[activeIdx], after)
		}
		if v.Props.PointerEvents == core.PointerEventsNone {
			t.Errorf("CheckPattern(%s): active slide %q is PointerEventsNone after %s", p, opts.Items[activeIdx], after)
		}
		anyInert := false
		for i, sel := range opts.Items {
			if i == activeIdx {
				continue
			}
			s := app.FindMounted(sel)
			if s.Props.ElementsHidden && s.Props.PointerEvents == core.PointerEventsNone {
				anyInert = true
			}
		}
		if !anyInert {
			t.Errorf("CheckPattern(%s): expected off-screen slides to be inert (ElementsHidden + PointerEventsNone) after %s", p, after)
		}
	}

	checkInert(0, "initial render")

	if opts.Next != "" {
		checkRoles(t, app, p, []string{opts.Next}, core.RoleButton)
		app.Press(opts.Next)
		checkInert(1, "pressing Next")
	}
	if opts.Previous != "" {
		checkRoles(t, app, p, []string{opts.Previous}, core.RoleButton)
		if opts.Next != "" {
			app.Press(opts.Previous)
			checkInert(0, "pressing Previous")
		}
	}

	if opts.Content != "" {
		checkRoles(t, app, p, []string{opts.Content}, core.RoleTabList)
		if strings.TrimSpace(app.Find(opts.Content).Props.Label) == "" {
			t.Errorf("CheckPattern(%s): indicator tablist %q has no name", p, opts.Content)
		}
	}
	if len(opts.SubItems) >= 2 {
		checkRoles(t, app, p, opts.SubItems, core.RoleTab)
		stop := checkTabStops(t, app, p, opts.SubItems, opts.SubItems)
		app.Focus(opts.SubItems[stop])
		fwd, bwd := opts.keys("right", "left")
		checkLinear(t, app, p, PatternOptions{Items: opts.SubItems}, opts.SubItems, fwd, bwd)
		app.Key("home")
		if !app.Find(opts.SubItems[0]).Props.Selected {
			t.Errorf("CheckPattern(%s): Home did not select first indicator %q", p, opts.SubItems[0])
		}
		app.Key(fwd)
		if !app.Find(opts.SubItems[1]).Props.Selected {
			t.Errorf("CheckPattern(%s): %s did not select second indicator %q", p, fwd, opts.SubItems[1])
		}
		checkInert(1, fwd+" on indicator tablist")
		app.Key("home")
	}

	if opts.Trigger != "" {
		checkRoles(t, app, p, []string{opts.Trigger}, core.RoleButton)
		was := app.Find(opts.Trigger).Props.Pressed
		app.Press(opts.Trigger)
		if app.Find(opts.Trigger).Props.Pressed == was {
			t.Errorf("CheckPattern(%s): pressing play toggle %q did not flip Pressed", p, opts.Trigger)
		}
		app.Press(opts.Trigger)
		if app.Find(opts.Trigger).Props.Pressed != was {
			t.Errorf("CheckPattern(%s): pressing play toggle %q again did not restore Pressed", p, opts.Trigger)
		}
	}
}

func checkFeed(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternFeed
	require(t, p, "Selector", opts.Selector)
	root := app.Find(opts.Selector)
	if root.Props.Role != core.RoleRegion && root.Props.Role != core.RoleGroup {
		t.Errorf("CheckPattern(%s): %q has role %v, want RoleRegion or RoleGroup", p, opts.Selector, root.Props.Role)
	}
	if strings.TrimSpace(root.Props.Label) == "" {
		t.Errorf("CheckPattern(%s): feed %q has no name", p, opts.Selector)
	}
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	checkDisabledItems(t, app, p, opts)
	stop := checkTabStops(t, app, p, opts.Items, enabled)
	app.Focus(enabled[stop])

	fwd, bwd := opts.keys("down", "up")
	checkLinear(t, app, p, opts, enabled, fwd, bwd)

	app.Key("home")
	expectFocus(t, app, p, enabled[0], "home")
	app.Key("pagedown")
	afterDown := focusedIndex(app, enabled)
	if afterDown <= 0 {
		t.Errorf("CheckPattern(%s): PageDown from %q did not advance focus (index %d)", p, enabled[0], afterDown)
	}
	app.Key("pageup")
	afterUp := focusedIndex(app, enabled)
	if afterUp >= afterDown {
		t.Errorf("CheckPattern(%s): PageUp from %q did not move focus back (index %d -> %d)", p, enabled[afterDown], afterDown, afterUp)
	}
}

func focusedIndex(app *nsgotest.App, sels []string) int {
	return slices.IndexFunc(sels, func(sel string) bool { return app.Find(sel).Focused })
}
