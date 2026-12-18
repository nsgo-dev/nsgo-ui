package behavior_test

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// skipOnTarget skips a test that sets the environment, which a target's
// platform reports itself.
func skipOnTarget(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("sets the environment, which the target reports")
	}
}

func TestPointerKindFollowsTheEnvironment(t *testing.T) {
	skipOnTarget(t)
	app := nsgotest.Start(t, func(s *core.Scope) core.Node {
		return core.View{TestID: "kind", Style: core.Style{Height: core.Pt(20)}, LabelFunc: func() string {
			k := behavior.PointerKindOf(s)
			if k.Hover {
				return "hover"
			}
			if k.Touch() {
				return "touch"
			}
			return "none"
		}}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	check := func(want string) {
		t.Helper()
		app.Settle()
		if got := app.Find("id:kind").Props.Label; got != want {
			t.Fatalf("pointer kind %q, want %q", got, want)
		}
	}
	check("hover")
	app.SetEnvironment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomTablet})
	check("touch")
	app.SetEnvironment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomTablet, Pointer: core.PointerFine})
	check("hover")
	app.SetEnvironment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomTV})
	check("none")
}

func TestAvoidKeyboardLiftsWhatTheKeyboardCovers(t *testing.T) {
	skipOnTarget(t)
	env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}
	var bar, note *behavior.AvoidKeyboard
	var open func() bool
	var root *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bar = behavior.NewAvoidKeyboard(cx, behavior.AvoidKeyboardOptions{})
		note = behavior.NewAvoidKeyboard(cx, behavior.AvoidKeyboardOptions{Gap: 8})
		root = cx
		open = func() bool { return core.Untracked(cx, func() bool { return behavior.KeyboardOpen(cx) }) }
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(800)}, Children: []core.Node{
			// A status line in the middle and a bar at the bottom.
			note.Bind(core.View{TestID: "note", Style: core.Style{Position: core.Absolute, Top: core.Pt(400), Height: core.Pt(40), Width: core.Pt(400)}}),
			bar.Bind(core.View{TestID: "bar", Style: core.Style{Position: core.Absolute, Bottom: core.Pt(0), Height: core.Pt(50), Width: core.Pt(400)}}),
		}}
	}, nsgotest.Environment(env))
	app.Resize(400, 800)
	lift := func(a *behavior.AvoidKeyboard) core.Points {
		var v core.Points
		app.Post(func() { v = core.Untracked(root, a.Lift) })
		app.Settle()
		return v
	}
	if lift(bar) != 0 || lift(note) != 0 || open() {
		t.Fatal("lifted with no keyboard")
	}
	// A keyboard of 300 points: the bar at the bottom rises above it, the
	// note higher up is not covered.
	env.KeyboardHeight = 300
	app.SetEnvironment(env)
	if got := lift(bar); got != 300 {
		t.Fatalf("bar lift %v, want 300", got)
	}
	if got := lift(note); got != 0 {
		t.Fatalf("note lift %v, want 0", got)
	}
	if got := app.Find("id:bar").Style.Transform.TranslateY; got != -300 {
		t.Fatalf("bar translate %v", got)
	}
	// A taller keyboard covers the note too, with its gap.
	env.KeyboardHeight = 380
	app.SetEnvironment(env)
	if got := lift(note); got != 28 {
		t.Fatalf("note lift %v, want 28", got)
	}
	env.KeyboardHeight = 0
	app.SetEnvironment(env)
	if lift(bar) != 0 || open() {
		t.Fatal("still lifted once the keyboard hid")
	}
}

// TestKeyboardInsetOnDevice runs on a phone under `nsgo test -target
// android` (or ios_simulator): focusing a field shows the software
// keyboard, KeyboardInset follows it and a bar at the bottom rises above
// it.
func TestKeyboardInsetOnDevice(t *testing.T) {
	switch nsgotest.Target() {
	case "android", "ios_simulator":
	default:
		t.Skip("needs the software keyboard of a phone target")
	}
	var root *core.Scope
	var bar *behavior.AvoidKeyboard
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		root = cx
		bar = behavior.NewAvoidKeyboard(cx, behavior.AvoidKeyboardOptions{})
		return core.View{Style: core.Style{Height: core.Pct(100)}, Children: []core.Node{
			core.Input{TestID: "field", Label: "Message", Style: core.Style{Height: core.Pt(44)}},
			bar.Bind(core.View{TestID: "bar", Label: "Status",
				Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Height: core.Pt(48)}}),
		}}
	})
	read := func() (inset, lift, height core.Points) {
		app.Post(func() {
			inset = core.Untracked(root, func() core.Points { return behavior.KeyboardInset(root) })
			lift = core.Untracked(root, bar.Lift)
			height = core.Untracked(root, func() core.Size { return root.Env().Window() }).Height
		})
		app.Settle()
		return
	}
	if inset, lift, _ := read(); inset != 0 || lift != 0 {
		t.Fatalf("before the field has the focus: inset %v lift %v", inset, lift)
	}
	app.Focus("id:field")
	app.WaitUntil(10*time.Second, func() bool { inset, _, _ := read(); return inset > 0 })
	inset, lift, height := read()
	t.Logf("keyboard %v pt over a window of %v pt, bar lifted %v pt", inset, height, lift)
	if inset <= 0 || inset >= height {
		t.Fatalf("keyboard inset %v of a window of %v", inset, height)
	}
	// The bar sat on the window's bottom: it rises by the keyboard's
	// height, to just above it.
	if math.Abs(float64(lift-inset)) > 1 {
		t.Fatalf("bar lifted %v for a keyboard of %v", lift, inset)
	}
	app.Post(func() { core.FocusedRef(root).Blur() })
	app.WaitUntil(10*time.Second, func() bool { inset, _, _ := read(); return inset == 0 })
	if _, lift, _ := read(); lift != 0 {
		t.Fatalf("still lifted %v once the keyboard hid", lift)
	}
}
