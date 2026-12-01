package contract

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkWindowSplitter(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternWindowSplitter
	require(t, p, "Selector", opts.Selector)
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleAdjustable)
	if !isFocusable(app.Find(opts.Selector)) {
		t.Fatalf("CheckPattern(%s): %q is not a Tab stop", p, opts.Selector)
	}
	if strings.TrimSpace(app.Find(opts.Selector).Props.Label) == "" {
		t.Errorf("CheckPattern(%s): %q has no name", p, opts.Selector)
	}
	val := func(after string) core.AccessibilityValue {
		t.Helper()
		v := app.Find(opts.Selector).Props.Value
		if !(v.Max > v.Min) {
			t.Fatalf("CheckPattern(%s): %q reports no range after %s (min %v, max %v)", p, opts.Selector, after, v.Min, v.Max)
		}
		if v.Now < v.Min-0.01 || v.Now > v.Max+0.01 {
			t.Errorf("CheckPattern(%s): %q value %v outside [%v, %v] after %s", p, opts.Selector, v.Now, v.Min, v.Max, after)
		}
		if strings.TrimSpace(v.Text) == "" {
			t.Errorf("CheckPattern(%s): %q has no value text after %s", p, opts.Selector, after)
		}
		return v
	}
	fwd, bwd := opts.keys("right", "left")
	vertical := fwd == "down" || fwd == "up"
	size := func(sel string) core.Points {
		f := app.Find(sel).Frame.Size
		if vertical {
			return f.Height
		}
		return f.Width
	}
	var shared core.Points
	if len(opts.Items) >= 2 {
		shared = size(opts.Items[0]) + size(opts.Items[1])
	}
	app.Focus(opts.Selector)
	expectFocus(t, app, p, opts.Selector, "focusing it")

	app.Key("home")
	lo := val("Home")
	if abs32(lo.Now-lo.Min) > 0.01 {
		t.Errorf("CheckPattern(%s): Home set %v, want the minimum %v", p, lo.Now, lo.Min)
	}
	if opts.Collapsible {
		app.Key("enter")
		if v := val("Enter"); v.Now <= lo.Now {
			t.Errorf("CheckPattern(%s): Enter at the minimum left %v, want the pane expanded", p, v.Now)
		}
		app.Key("enter")
		if v := val("Enter again"); abs32(v.Now-v.Min) > 0.01 {
			t.Errorf("CheckPattern(%s): Enter again set %v, want the pane collapsed to %v", p, v.Now, v.Min)
		}
	}
	app.Key(fwd)
	up := val(fwd)
	if up.Now <= lo.Now {
		t.Errorf("CheckPattern(%s): %s from the minimum left %v", p, fwd, up.Now)
	}
	var before core.Points
	if len(opts.Items) >= 2 {
		before = size(opts.Items[0])
	}
	app.Key(fwd)
	again := val(fwd + " again")
	if again.Now < up.Now {
		t.Errorf("CheckPattern(%s): %s lowered the value from %v to %v", p, fwd, up.Now, again.Now)
	}
	if len(opts.Items) >= 2 && again.Now > up.Now {
		if size(opts.Items[0]) <= before {
			t.Errorf("CheckPattern(%s): %s raised the value but %q did not grow (%v to %v)", p, fwd, opts.Items[0], before, size(opts.Items[0]))
		}
		if got := size(opts.Items[0]) + size(opts.Items[1]); abs(got-shared) > 1 {
			t.Errorf("CheckPattern(%s): the panes take %v, want the %v they shared", p, got, shared)
		}
	}
	app.Key(bwd)
	if v := val(bwd); v.Now >= again.Now {
		t.Errorf("CheckPattern(%s): %s left %v, want it below %v", p, bwd, v.Now, again.Now)
	}
	app.Key("end")
	if hi := val("End"); abs32(hi.Now-hi.Max) > 0.01 {
		t.Errorf("CheckPattern(%s): End set %v, want the maximum %v", p, hi.Now, hi.Max)
	}
	expectFocus(t, app, p, opts.Selector, "the keys")
}

// checkSplitterRTL verifies, in RTL, that Left raises the window splitter
// sel and Right lowers it.
func checkSplitterRTL(t testing.TB, app *nsgotest.App, sel string) {
	t.Helper()
	now := func() float32 { return app.Find(sel).Props.Value.Now }
	app.Focus(sel)
	app.Key("home")
	app.Key("right")
	if now() > app.Find(sel).Props.Value.Min+0.01 {
		t.Errorf("CheckRTL: Right at the minimum raised %q to %v in RTL", sel, now())
	}
	start := now()
	app.Key("left")
	if now() <= start {
		t.Errorf("CheckRTL: Left left %q at %v in RTL, want it raised from %v", sel, now(), start)
	}
	raised := now()
	app.Key("right")
	if now() >= raised {
		t.Errorf("CheckRTL: Right left %q at %v in RTL, want it lowered from %v", sel, now(), raised)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
