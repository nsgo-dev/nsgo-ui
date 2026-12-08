package contract

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkDateGrid(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternDateGrid
	require(t, p, "Selector", opts.Selector)
	if len(opts.Items) < 14 {
		t.Fatalf("CheckPattern(%s): need at least 14 day Items (two weeks), got %d", p, len(opts.Items))
	}
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleGrid)
	checkRoles(t, app, p, opts.Items, core.RoleButton)
	label := func() string { return app.Find(opts.Selector).Props.Label }
	month := label()
	if strings.TrimSpace(month) == "" {
		t.Errorf("CheckPattern(%s): %q has no name", p, opts.Selector)
	}
	stops := func(after string) {
		t.Helper()
		n := 0
		for _, sel := range opts.Items {
			if isFocusable(app.Find(sel)) {
				n++
			}
		}
		if n > 1 {
			t.Errorf("CheckPattern(%s): %d days are Tab stops after %s, want at most 1", p, n, after)
		}
	}
	stops("mounting")
	items := opts.Items
	app.Press(items[0])
	if !app.Find(items[0]).Props.Selected {
		t.Errorf("CheckPattern(%s): pressing %q did not select it", p, items[0])
	}
	stops("pressing a day")
	app.Focus(items[0])
	expectFocus(t, app, p, items[0], "focusing it")
	for _, step := range []struct {
		key  string
		want int
	}{{"right", 1}, {"left", 0}, {"down", 7}, {"up", 0}, {"end", 6}, {"home", 0}, {"down", 7}, {"right", 8}} {
		app.Key(step.key)
		expectFocus(t, app, p, items[step.want], step.key)
		if !isFocusable(app.Find(items[step.want])) {
			t.Errorf("CheckPattern(%s): %q is not the Tab stop after %s", p, items[step.want], step.key)
		}
		stops(step.key)
	}
	app.Key("enter")
	if !app.Find(items[8]).Props.Selected {
		t.Errorf("CheckPattern(%s): Enter did not select %q", p, items[8])
	}
	app.Key("pagedown")
	if label() == month {
		t.Errorf("CheckPattern(%s): Page Down left %q named %q", p, opts.Selector, month)
	}
	app.Key("pageup")
	if label() != month {
		t.Errorf("CheckPattern(%s): Page Up named %q %q, want %q", p, opts.Selector, label(), month)
	}
	expectFocus(t, app, p, items[8], "pageup")
	if opts.Next != "" && opts.Previous != "" {
		app.Press(opts.Next)
		if label() == month {
			t.Errorf("CheckPattern(%s): %q left %q named %q", p, opts.Next, opts.Selector, month)
		}
		app.Press(opts.Previous)
		if label() != month {
			t.Errorf("CheckPattern(%s): %q named %q %q, want %q", p, opts.Previous, opts.Selector, label(), month)
		}
	}
}
