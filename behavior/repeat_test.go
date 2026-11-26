package behavior_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/behavior"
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
