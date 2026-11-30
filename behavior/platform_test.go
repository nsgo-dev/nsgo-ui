package behavior_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/behavior"
)

func TestPointerKindFollowsTheEnvironment(t *testing.T) {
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
