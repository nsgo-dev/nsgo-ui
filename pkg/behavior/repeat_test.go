package behavior_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestRepeatHoldAndRelease(t *testing.T) {
	var (
		steps  int
		repeat *behavior.Repeat
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		repeat = behavior.NewRepeat(cx, behavior.RepeatOptions{
			OnStep: func() bool { steps++; return true },
		})
		return repeat.Bind(core.View{TestID: "inc", Label: "Increment", Children: []core.Node{core.Text{Content: "+"}}})
	}, desktopEnv)

	app.PressDown("id:inc")
	if steps != 1 || !repeat.Active() {
		t.Fatalf("press down: steps=%d active=%v, want 1/true", steps, repeat.Active())
	}
	app.Advance(399 * time.Millisecond)
	if steps != 1 {
		t.Fatalf("before delay: steps=%d, want 1", steps)
	}
	app.Advance(time.Millisecond)
	if steps != 2 {
		t.Fatalf("at delay: steps=%d, want 2", steps)
	}
	app.Advance(3 * 60 * time.Millisecond)
	if steps != 5 {
		t.Fatalf("after three intervals: steps=%d, want 5", steps)
	}
	app.PressUp("id:inc")
	if repeat.Active() {
		t.Fatal("expected repeat inactive after release")
	}
	app.Advance(time.Second)
	if steps != 5 {
		t.Fatalf("after release: steps=%d, want 5", steps)
	}

	// A full click steps once, not once for the press down and again for the press.
	app.Press("id:inc")
	if steps != 6 {
		t.Fatalf("after click: steps=%d, want 6", steps)
	}
	app.Advance(time.Second)
	if steps != 6 {
		t.Fatalf("after click and wait: steps=%d, want 6", steps)
	}
}

func TestRepeatStopsAtBoundAndBlur(t *testing.T) {
	var (
		value  int
		repeat *behavior.Repeat
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		repeat = behavior.NewRepeat(cx, behavior.RepeatOptions{
			Delay:    100 * time.Millisecond,
			Interval: 10 * time.Millisecond,
			OnStep: func() bool {
				if value >= 3 {
					return false
				}
				value++
				return value < 3
			},
		})
		return core.View{Children: []core.Node{
			repeat.Bind(core.View{TestID: "inc", Label: "Increment", Children: []core.Node{core.Text{Content: "+"}}}),
			core.View{TestID: "other", Label: "Other", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "Other"}}},
		}}
	}, desktopEnv)

	app.PressDown("id:inc")
	app.Advance(time.Second)
	if value != 3 || repeat.Active() {
		t.Fatalf("at bound: value=%d active=%v, want 3/false", value, repeat.Active())
	}
	app.PressUp("id:inc")

	value = 0
	app.Focus("id:inc")
	app.PressDown("id:inc")
	app.Advance(100 * time.Millisecond)
	if value != 2 {
		t.Fatalf("before blur: value=%d, want 2", value)
	}
	app.Focus("id:other")
	if repeat.Active() {
		t.Fatal("expected blur to stop the repeat")
	}
	app.Advance(time.Second)
	if value != 2 {
		t.Fatalf("after blur: value=%d, want 2", value)
	}
}

func TestRepeatDisabled(t *testing.T) {
	var (
		steps    int
		disabled *core.Signal[bool]
		repeat   *behavior.Repeat
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		repeat = behavior.NewRepeat(cx, behavior.RepeatOptions{
			Disabled: disabled.Get,
			OnStep:   func() bool { steps++; return true },
		})
		return repeat.Bind(core.View{TestID: "inc", Label: "Increment", Children: []core.Node{core.Text{Content: "+"}}})
	}, desktopEnv)

	app.PressDown("id:inc")
	app.Advance(400 * time.Millisecond)
	if steps != 2 {
		t.Fatalf("steps=%d, want 2", steps)
	}
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if repeat.Active() {
		t.Fatal("expected Disabled to stop the repeat")
	}
	app.Advance(time.Second)
	if steps != 2 {
		t.Fatalf("after disable: steps=%d, want 2", steps)
	}
	var started bool
	app.Post(func() { started = repeat.Start() })
	app.Settle()
	if started || steps != 2 {
		t.Fatalf("Start while disabled: started=%v steps=%d", started, steps)
	}
}

func TestRepeatStopsOnUnmount(t *testing.T) {
	var (
		steps int
		shown *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		shown = core.NewSignal(cx, true)
		return core.View{Children: []core.Node{
			core.Show{When: shown.Get, Then: func(cx *core.Scope) core.Node {
				r := behavior.NewRepeat(cx, behavior.RepeatOptions{
					OnStep: func() bool { steps++; return true },
				})
				return r.Bind(core.View{TestID: "inc", Label: "Increment", Children: []core.Node{core.Text{Content: "+"}}})
			}},
		}}
	}, desktopEnv)

	app.PressDown("id:inc")
	app.Advance(400 * time.Millisecond)
	if steps != 2 {
		t.Fatalf("steps=%d, want 2", steps)
	}
	app.Post(func() { shown.Set(false) })
	app.Settle()
	app.Advance(5 * time.Second)
	if steps != 2 {
		t.Fatalf("callback fired after unmount: steps=%d, want 2", steps)
	}
}

func startRepeat(t *testing.T, scroll bool) (*nsgotest.App, *int, *behavior.Repeat) {
	t.Helper()
	steps := new(int)
	var repeat *behavior.Repeat
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		repeat = behavior.NewRepeat(cx, behavior.RepeatOptions{
			OnStep: func() bool { *steps++; return true },
		})
		button := repeat.Bind(core.View{TestID: "inc", Label: "Increment", Style: core.Style{Width: core.Pt(80), Height: core.Pt(40)}, Children: []core.Node{core.Text{Content: "+"}}})
		if !scroll {
			return core.View{Children: []core.Node{button}}
		}
		return core.Scroll{TestID: "scroll", Style: core.Style{Height: core.Pt(200)}, Children: []core.Node{
			core.View{Style: core.Style{Height: core.Pt(800)}, Children: []core.Node{button}},
		}}
	}, desktopEnv)
	return app, steps, repeat
}

func TestRepeatFingerStepsOnLiftOrOnceHeld(t *testing.T) {
	app, steps, repeat := startRepeat(t, false)

	// A finger going down does not step: it may be a scroll.
	f := app.Touch("id:inc", core.Point{X: 40, Y: 20})
	if *steps != 0 {
		t.Fatalf("finger down stepped: %d", *steps)
	}
	f.Lift()
	if *steps != 1 {
		t.Fatalf("tap: steps=%d, want 1", *steps)
	}

	// Held, it steps at the delay and repeats.
	f = app.Touch("id:inc", core.Point{X: 40, Y: 20})
	f.Hold(399 * time.Millisecond)
	if *steps != 1 {
		t.Fatalf("before the hold: steps=%d", *steps)
	}
	f.Hold(time.Millisecond)
	if *steps != 2 || !repeat.Active() {
		t.Fatalf("held: steps=%d active=%v", *steps, repeat.Active())
	}
	f.Hold(120 * time.Millisecond)
	f.Lift()
	if *steps != 4 || repeat.Active() {
		t.Fatalf("lifted: steps=%d active=%v", *steps, repeat.Active())
	}
}

func TestRepeatScrollNeverSteps(t *testing.T) {
	app, steps, _ := startRepeat(t, true)
	app.Drag("id:inc", core.Point{Y: -80})
	app.Advance(time.Second)
	if *steps != 0 {
		t.Fatalf("a scroll from the button stepped %d times", *steps)
	}
	if off := app.Find("id:scroll").Offset.Y; off <= 0 {
		t.Fatalf("the scroll view did not scroll: %v", off)
	}
}

func TestRepeatKeysHoldAndEscape(t *testing.T) {
	app, steps, repeat := startRepeat(t, false)
	app.Focus("id:inc")

	// A short Space steps once.
	app.Key("space")
	app.Advance(time.Second)
	if *steps != 1 {
		t.Fatalf("space: steps=%d", *steps)
	}

	// Held, Enter repeats at the pointer's pace, not the key repeat's.
	app.KeyDown("enter")
	app.KeyDown("enter")
	app.KeyDown("enter")
	if *steps != 2 {
		t.Fatalf("enter repeats from the system: steps=%d", *steps)
	}
	app.Advance(400*time.Millisecond + 2*60*time.Millisecond)
	if *steps != 5 {
		t.Fatalf("held enter: steps=%d, want 5", *steps)
	}
	app.KeyUp("enter")
	app.Advance(time.Second)
	if *steps != 5 || repeat.Active() {
		t.Fatalf("released enter: steps=%d active=%v", *steps, repeat.Active())
	}

	// Escape ends a held key.
	app.KeyDown("space")
	app.Key("escape")
	app.Advance(time.Second)
	if *steps != 6 || repeat.Active() {
		t.Fatalf("escape: steps=%d active=%v", *steps, repeat.Active())
	}
	app.KeyUp("space")

	// A screen reader's press steps once.
	app.AccessibilityAction("id:inc", core.ActionActivate)
	if *steps != 7 {
		t.Fatalf("accessibility press: steps=%d", *steps)
	}

	// After the keys, a finger still steps on its lift, once.
	f := app.Touch("id:inc", core.Point{X: 40, Y: 20})
	f.Lift()
	if *steps != 8 {
		t.Fatalf("tap after keys: steps=%d", *steps)
	}
}

func TestRepeatPausesOffTheButton(t *testing.T) {
	steps := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		r := behavior.NewRepeat(cx, behavior.RepeatOptions{OnStep: func() bool { steps++; return true }})
		return core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
			r.Bind(core.View{TestID: "inc", Label: "Increment", Style: core.Style{Width: core.Pt(60), Height: core.Pt(40)}, Children: []core.Node{core.Text{Content: "+"}}}),
			core.View{TestID: "gap", Style: core.Style{Width: core.Pt(60), Height: core.Pt(40)}},
		}}
	}, desktopEnv)
	app.Hover("id:inc")
	app.MouseDown("id:inc", core.MouseButtonLeft)
	app.PressDown("id:inc")
	app.Advance(400 * time.Millisecond)
	if steps != 2 {
		t.Fatalf("held: steps=%d", steps)
	}
	app.Hover("id:gap")
	app.Advance(time.Second)
	if steps != 2 {
		t.Fatalf("off the button: steps=%d", steps)
	}
	app.Hover("id:inc")
	app.Advance(60 * time.Millisecond)
	if steps != 3 {
		t.Fatalf("back on the button: steps=%d", steps)
	}
	app.PressUp("id:inc")
	app.MouseUp("id:inc", core.MouseButtonLeft)
}
