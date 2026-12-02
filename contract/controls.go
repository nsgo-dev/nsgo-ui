package contract

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func checkToggleButton(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternToggleButton
	require(t, p, "Selector", opts.Selector)
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleButton)
	flip := func(how string, act func()) {
		t.Helper()
		before := app.Find(opts.Selector).Props.Pressed
		act()
		if app.Find(opts.Selector).Props.Pressed == before {
			t.Errorf("CheckPattern(%s): %s on %q left Pressed at %v", p, how, opts.Selector, before)
		}
	}
	flip("press", func() { app.Press(opts.Selector) })
	app.Focus(opts.Selector)
	expectFocus(t, app, p, opts.Selector, "focusing it")
	flip("Space", func() { app.Key("space") })
	flip("Enter", func() { app.Key("enter") })
}

func checkToggleGroup(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternToggleGroup
	require(t, p, "Selector", opts.Selector)
	fwd, bwd := opts.keys("right", "left")
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleGroup)
	checkRoles(t, app, p, opts.Items, core.RoleButton)
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	start := checkTabStops(t, app, p, opts.Items, enabled)
	pressed := func() []bool {
		out := make([]bool, len(opts.Items))
		for i, sel := range opts.Items {
			out[i] = app.Find(sel).Props.Pressed
		}
		return out
	}
	before := pressed()
	app.Focus(enabled[start])
	checkLinear(t, app, p, opts, enabled, fwd, bwd)
	for i, on := range pressed() {
		if on != before[i] {
			t.Errorf("CheckPattern(%s): moving the focus changed Pressed of %q", p, opts.Items[i])
		}
	}
	last := enabled[len(enabled)-1]
	was := app.Find(last).Props.Pressed
	app.Key("enter")
	if app.Find(last).Props.Pressed == was {
		t.Errorf("CheckPattern(%s): Enter on %q left Pressed at %v", p, last, was)
	}
}

func checkSegmented(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternSegmented
	require(t, p, "Selector", opts.Selector)
	fwd, bwd := opts.keys("right", "left")
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleRadioGroup)
	checkRoles(t, app, p, opts.Items, core.RoleRadio)
	enabled := opts.enabled()
	needEnabled(t, p, enabled)
	start := checkTabStops(t, app, p, opts.Items, enabled)
	selected := func(sel, after string) {
		t.Helper()
		expectFocus(t, app, p, sel, after)
		v := app.Find(sel)
		if !v.Props.Selected || !v.Props.Checked {
			t.Errorf("CheckPattern(%s): %q not selected after %s", p, sel, after)
		}
		for _, other := range opts.Items {
			if other != sel && app.Find(other).Props.Selected {
				t.Errorf("CheckPattern(%s): %q still selected after %s", p, other, after)
			}
		}
	}
	app.Focus(enabled[start])
	app.Key("home")
	selected(enabled[0], "home")
	app.Key(fwd)
	selected(enabled[1], fwd)
	checkDisabledItems(t, app, p, opts)
	app.Key(bwd)
	selected(enabled[0], bwd)
	app.Key("end")
	selected(enabled[len(enabled)-1], "end")
	app.Press(enabled[len(enabled)-1])
	if !app.Find(enabled[len(enabled)-1]).Props.Selected {
		t.Errorf("CheckPattern(%s): pressing the selected %q cleared the choice", p, enabled[len(enabled)-1])
	}
}

func checkRange(t testing.TB, app *nsgotest.App, p Pattern, opts PatternOptions) {
	t.Helper()
	require(t, p, "Selector", opts.Selector)
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleProgressBar)
	v := app.Find(opts.Selector)
	if isFocusable(v) {
		t.Errorf("CheckPattern(%s): %q must not take focus", p, opts.Selector)
	}
	val := v.Props.Value
	if !(val.Max > val.Min) {
		t.Errorf("CheckPattern(%s): %q reports no range (min %v, max %v)", p, opts.Selector, val.Min, val.Max)
	}
	if val.NoNow {
		if p == PatternMeter {
			t.Errorf("CheckPattern(%s): a meter must report its value", p)
		}
	} else if val.Now < val.Min || val.Now > val.Max {
		t.Errorf("CheckPattern(%s): %q value %v outside [%v, %v]", p, opts.Selector, val.Now, val.Min, val.Max)
	}
	if !val.NoNow && strings.TrimSpace(val.Text) == "" {
		t.Errorf("CheckPattern(%s): %q has no value text", p, opts.Selector)
	}
}

func checkPagination(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternPagination
	require(t, p, "Selector", opts.Selector)
	require(t, p, "Next", opts.Next)
	require(t, p, "Previous", opts.Previous)
	if len(opts.Items) < 3 {
		t.Fatalf("CheckPattern(%s): need at least 3 page Items, got %d", p, len(opts.Items))
	}
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleNavigation)
	checkRoles(t, app, p, append([]string{opts.Next, opts.Previous}, opts.Items...), core.RoleButton)
	current := func(want int, after string) {
		t.Helper()
		for i, sel := range opts.Items {
			v := app.Find(sel)
			if !isFocusable(v) {
				t.Errorf("CheckPattern(%s): page %q is not a Tab stop", p, sel)
			}
			if v.Props.Selected != (i == want) {
				t.Errorf("CheckPattern(%s): %q Selected=%v after %s, want page %q current", p, sel, v.Props.Selected, after, opts.Items[want])
			}
		}
	}
	app.Press(opts.Items[0])
	current(0, "pressing it")
	if app.Enabled(opts.Previous) {
		t.Errorf("CheckPattern(%s): %q is enabled on the first page", p, opts.Previous)
	}
	app.Press(opts.Items[1])
	current(1, "pressing it")
	app.Press(opts.Next)
	current(2, "Next")
	app.Press(opts.Previous)
	current(1, "Previous")
}

func checkSpinButton(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternSpinButton
	require(t, p, "Selector", opts.Selector)
	checkRoles(t, app, p, []string{opts.Selector}, core.RoleSpinButton)
	val := func() core.AccessibilityValue { return app.Find(opts.Selector).Props.Value }
	if v := val(); !(v.Max > v.Min) {
		t.Fatalf("CheckPattern(%s): %q reports no finite range", p, opts.Selector)
	}
	now := func(after string) float32 {
		t.Helper()
		v := val()
		if v.NoNow {
			t.Errorf("CheckPattern(%s): %q has no value after %s", p, opts.Selector, after)
		}
		if strings.TrimSpace(v.Text) == "" {
			t.Errorf("CheckPattern(%s): %q has no value text after %s", p, opts.Selector, after)
		}
		return v.Now
	}
	app.Focus(opts.Selector)
	expectFocus(t, app, p, opts.Selector, "focusing it")
	app.Key("home")
	if got := now("home"); got != val().Min {
		t.Errorf("CheckPattern(%s): Home set %v, want the minimum %v", p, got, val().Min)
	}
	app.Key("up")
	up := now("up")
	if up <= val().Min {
		t.Errorf("CheckPattern(%s): Up from the minimum left %v", p, up)
	}
	app.Key("down")
	if got := now("down"); got != val().Min {
		t.Errorf("CheckPattern(%s): Down after Up set %v, want %v", p, got, val().Min)
	}
	if opts.Next != "" {
		app.Press(opts.Next)
		if got := now("increment"); got != up {
			t.Errorf("CheckPattern(%s): %q set %v, want %v", p, opts.Next, got, up)
		}
	}
	app.Focus(opts.Selector)
	app.Key("end")
	if got := now("end"); got != val().Max {
		t.Errorf("CheckPattern(%s): End set %v, want the maximum %v", p, got, val().Max)
	}
	if opts.Next != "" && app.Enabled(opts.Next) {
		t.Errorf("CheckPattern(%s): %q is enabled at the maximum", p, opts.Next)
	}
	if opts.Previous != "" {
		app.Press(opts.Previous)
		if got := now("decrement"); got >= val().Max {
			t.Errorf("CheckPattern(%s): %q at the maximum left %v", p, opts.Previous, got)
		}
	}
}

func checkOTP(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternOTP
	slots := opts.Items
	if len(slots) < 2 {
		t.Fatalf("CheckPattern(%s): need at least 2 slots, got %d", p, len(slots))
	}
	code := []rune(opts.Text)
	for i := len(code); i < len(slots); i++ {
		code = append(code, rune('1'+i%9))
	}
	for _, sel := range slots {
		if txt := app.Find(sel).Text; txt != "" {
			t.Fatalf("CheckPattern(%s): slot %q must start empty, holds %q", p, sel, txt)
		}
	}
	app.Focus(slots[len(slots)-1])
	expectFocus(t, app, p, slots[0], "focusing a slot past the code")
	app.Type(slots[0], string(code[0]))
	if got := app.Find(slots[0]).Text; got != string(code[0]) {
		t.Errorf("CheckPattern(%s): typing %q into %q shows %q", p, string(code[0]), slots[0], got)
	}
	expectFocus(t, app, p, slots[1], "typing")
	app.KeyPress(slots[1], "Backspace")
	if got := app.Find(slots[0]).Text; got != "" {
		t.Errorf("CheckPattern(%s): Backspace on the empty %q left %q in %q", p, slots[1], got, slots[0])
	}
	expectFocus(t, app, p, slots[0], "Backspace")
	for i, sel := range slots {
		app.Type(sel, string(code[i]))
	}
	for i, sel := range slots {
		if got := app.Find(sel).Text; got != string(code[i]) {
			t.Errorf("CheckPattern(%s): slot %q shows %q, want %q", p, sel, got, string(code[i]))
		}
	}
	expectFocus(t, app, p, slots[len(slots)-1], "filling every slot")
	app.Key("left")
	expectFocus(t, app, p, slots[len(slots)-2], "left")
}

func checkTokenInput(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternTokenInput
	require(t, p, "Trigger", opts.Trigger)
	require(t, p, "Content", opts.Content)
	checkRoles(t, app, p, []string{opts.Content}, core.RoleListbox)
	token := opts.Text
	if token == "" {
		token = "token"
	}
	tokens := func() []*nsgotest.View { return findRole(app.Find(opts.Content), core.RoleOption) }
	n := len(tokens())
	app.Type(opts.Trigger, token)
	app.Submit(opts.Trigger)
	if got := len(tokens()); got != n+1 {
		t.Fatalf("CheckPattern(%s): Enter after typing %q left %d tokens, want %d", p, token, got, n+1)
	}
	if txt := app.Find(opts.Trigger).Text; txt != "" {
		t.Errorf("CheckPattern(%s): the input still holds %q after committing", p, txt)
	}
	app.Focus(opts.Trigger)
	app.KeyPress(opts.Trigger, "Backspace")
	if ts := tokens(); len(ts) != n+1 || !ts[len(ts)-1].Props.Selected {
		t.Errorf("CheckPattern(%s): Backspace in the empty input did not select the last token", p)
	}
	expectFocus(t, app, p, opts.Trigger, "selecting a token")
	app.KeyPress(opts.Trigger, "Backspace")
	if got := len(tokens()); got != n {
		t.Errorf("CheckPattern(%s): a second Backspace left %d tokens, want %d", p, got, n)
	}
	expectFocus(t, app, p, opts.Trigger, "removing a token")
}

func checkSlider(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternSlider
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
		if v.NoNow {
			t.Errorf("CheckPattern(%s): %q has no value after %s", p, opts.Selector, after)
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
	app.Focus(opts.Selector)
	expectFocus(t, app, p, opts.Selector, "focusing it")

	app.Key("home")
	lo := val("Home")
	if abs32(lo.Now-lo.Min) > 0.01 {
		t.Errorf("CheckPattern(%s): Home set %v, want the minimum %v", p, lo.Now, lo.Min)
	}
	app.Key(fwd)
	stepped := val(fwd)
	if stepped.Now <= lo.Now {
		t.Errorf("CheckPattern(%s): %s from minimum left %v", p, fwd, stepped.Now)
	}
	step := stepped.Now - lo.Now
	app.Key("pageup")
	paged := val("PageUp")
	if paged.Now <= stepped.Now {
		t.Errorf("CheckPattern(%s): PageUp from %v left %v", p, stepped.Now, paged.Now)
	}
	if paged.Now-stepped.Now < step {
		t.Errorf("CheckPattern(%s): PageUp moved %v, smaller than single step %v", p, paged.Now-stepped.Now, step)
	}
	app.Key("pagedown")
	if back := val("PageDown"); back.Now >= paged.Now {
		t.Errorf("CheckPattern(%s): PageDown from %v left %v", p, paged.Now, back.Now)
	}
	app.Key(bwd)
	if down := val(bwd); down.Now >= paged.Now {
		t.Errorf("CheckPattern(%s): %s left %v, want below %v", p, bwd, down.Now, paged.Now)
	}
	app.Key("end")
	if hi := val("End"); abs32(hi.Now-hi.Max) > 0.01 {
		t.Errorf("CheckPattern(%s): End set %v, want the maximum %v", p, hi.Now, hi.Max)
	}
	expectFocus(t, app, p, opts.Selector, "the keys")
}

func checkMultiThumbSlider(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	const p = PatternMultiThumbSlider
	if len(opts.Items) < 2 {
		t.Fatalf("CheckPattern(%s): needs at least 2 thumbs in Items, got %d", p, len(opts.Items))
	}
	checkRoles(t, app, p, opts.Items, core.RoleAdjustable)
	value := func(sel string) core.AccessibilityValue { return app.Find(sel).Props.Value }
	ordered := func(after string) []float32 {
		t.Helper()
		vals := make([]float32, len(opts.Items))
		for i, sel := range opts.Items {
			v := value(sel)
			vals[i] = v.Now
			if i > 0 && v.Now < vals[i-1]-0.01 {
				t.Errorf("CheckPattern(%s): %q at %v is below %q at %v after %s", p, sel, v.Now, opts.Items[i-1], vals[i-1], after)
			}
			if v.Now < v.Min-0.01 || v.Now > v.Max+0.01 {
				t.Errorf("CheckPattern(%s): %q value %v outside [%v, %v] after %s", p, sel, v.Now, v.Min, v.Max, after)
			}
			if i > 0 && v.Min < vals[i-1]-0.01 {
				t.Errorf("CheckPattern(%s): %q reports a minimum %v below its neighbor %q at %v", p, sel, v.Min, opts.Items[i-1], vals[i-1])
			}
		}
		for i := 0; i < len(opts.Items)-1; i++ {
			if m := value(opts.Items[i]).Max; m > vals[i+1]+0.01 {
				t.Errorf("CheckPattern(%s): %q reports a maximum %v above its neighbor %q at %v", p, opts.Items[i], m, opts.Items[i+1], vals[i+1])
			}
		}
		return vals
	}
	for _, sel := range opts.Items {
		if !isFocusable(app.Find(sel)) {
			t.Fatalf("CheckPattern(%s): %q is not a Tab stop", p, sel)
		}
		if strings.TrimSpace(app.Find(sel).Props.Label) == "" {
			t.Errorf("CheckPattern(%s): %q has no name", p, sel)
		}
	}
	app.Focus(opts.Items[0])
	for _, sel := range opts.Items[1:] {
		app.Key("tab")
		expectFocus(t, app, p, sel, "Tab")
	}
	fwd, bwd := opts.keys("right", "left")
	for i, sel := range opts.Items {
		app.Focus(sel)
		before := ordered("focusing " + sel)
		app.Key("home")
		after := ordered("Home on " + sel)
		if i > 0 && after[i] < before[i-1]-0.01 {
			t.Errorf("CheckPattern(%s): Home took %q to %v, past its neighbor at %v", p, sel, after[i], before[i-1])
		}
		if i == 0 && abs32(after[0]-value(sel).Min) > 0.01 {
			t.Errorf("CheckPattern(%s): Home took %q to %v, want its minimum %v", p, sel, after[0], value(sel).Min)
		}
		app.Key(fwd)
		stepped := ordered(fwd + " on " + sel)
		for j := range stepped {
			if j != i && stepped[j] != after[j] {
				t.Errorf("CheckPattern(%s): %s on %q moved %q", p, fwd, sel, opts.Items[j])
			}
		}
		app.Key("end")
		end := ordered("End on " + sel)
		if i < len(opts.Items)-1 && end[i] > before[i+1]+0.01 {
			t.Errorf("CheckPattern(%s): End took %q to %v, past its neighbor at %v", p, sel, end[i], before[i+1])
		}
		app.Key(bwd)
		ordered(bwd + " on " + sel)
		expectFocus(t, app, p, sel, "the keys")
	}
}

// findRole returns the views inside v, v included, with role, in tree order.
func findRole(v *nsgotest.View, role core.Role) []*nsgotest.View {
	if v == nil {
		return nil
	}
	var out []*nsgotest.View
	if v.Props.Role == role {
		out = append(out, v)
	}
	for _, c := range v.Children {
		out = append(out, findRole(c, role)...)
	}
	return out
}

// focusedIn returns the focused view inside v, or nil.
func focusedIn(v *nsgotest.View) *nsgotest.View {
	if v == nil {
		return nil
	}
	if v.Focused {
		return v
	}
	for _, c := range v.Children {
		if f := focusedIn(c); f != nil {
			return f
		}
	}
	return nil
}
