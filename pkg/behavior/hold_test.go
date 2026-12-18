package behavior_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type holdLog struct {
	presses, clicks []string
	holds           []int
	escapes         int
	ends            []behavior.HoldEnd
}

func startHold(t *testing.T, opts behavior.HoldOptions) (*nsgotest.App, *holdLog, *behavior.Hold) {
	t.Helper()
	log := &holdLog{}
	var h *behavior.Hold
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		opts.OnPress = func(e behavior.HoldEvent) bool { log.presses = append(log.presses, e.Input.String()); return true }
		opts.OnHold = func(e behavior.HoldEvent) bool { log.holds = append(log.holds, e.Count); return e.Count < 3 }
		opts.OnEnd = func(e behavior.HoldEnd) { log.ends = append(log.ends, e) }
		h = behavior.NewHold(cx, opts)
		cx.OnKey("escape", func() { log.escapes++ })
		return core.View{Children: []core.Node{
			h.Bind(core.View{
				TestID: "confirm", Label: "Hold to delete",
				OnPress:  func(e core.PressEvent) { log.clicks = append(log.clicks, "click") },
				Style:    core.Style{Width: core.Pt(120), Height: core.Pt(40)},
				Children: []core.Node{core.Text{Content: "Delete"}},
			}),
			core.View{TestID: "other", Label: "Other", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "Other"}}},
		}}
	}, desktopEnv)
	return app, log, h
}

func TestHoldMouseDelayRepeatAndRelease(t *testing.T) {
	app, log, h := startHold(t, behavior.HoldOptions{Repeat: 100 * time.Millisecond})

	app.PressDown("id:confirm")
	if !h.Holding() || h.Held() {
		t.Fatalf("pressed: holding=%v held=%v", h.Holding(), h.Held())
	}
	app.Advance(499 * time.Millisecond)
	if len(log.holds) != 0 {
		t.Fatalf("held early: %v", log.holds)
	}
	app.Advance(time.Millisecond)
	if !slices.Equal(log.holds, []int{1}) || !h.Held() {
		t.Fatalf("at the delay: holds=%v held=%v", log.holds, h.Held())
	}
	// OnHold returning false stops repeating.
	app.Advance(time.Second)
	if !slices.Equal(log.holds, []int{1, 2, 3}) {
		t.Fatalf("repeats: %v", log.holds)
	}
	app.PressUp("id:confirm")
	if h.Holding() || len(log.ends) != 1 || !log.ends[0].Held || log.ends[0].Canceled || log.ends[0].Count != 3 {
		t.Fatalf("release: holding=%v ends=%+v", h.Holding(), log.ends)
	}
	if !slices.Equal(log.presses, []string{"mouse"}) {
		t.Fatalf("presses %v", log.presses)
	}

	// A short press clicks.
	app.Press("id:confirm")
	if !slices.Equal(log.clicks, []string{"click"}) || log.ends[1].Held {
		t.Fatalf("short press: clicks=%v ends=%+v", log.clicks, log.ends)
	}
}

func TestHoldTouchToleranceAndScroll(t *testing.T) {
	app, log, _ := startHold(t, behavior.HoldOptions{})

	// A finger held still holds, and its lift does not click.
	f := app.Touch("id:confirm", core.Point{X: 60, Y: 20})
	f.Hold(600 * time.Millisecond)
	f.Lift()
	if !slices.Equal(log.holds, []int{1}) || len(log.clicks) != 0 || !log.ends[0].Held {
		t.Fatalf("held finger: holds=%v clicks=%v ends=%+v", log.holds, log.clicks, log.ends)
	}
	if !slices.Equal(log.presses, []string{"touch"}) {
		t.Fatalf("presses %v", log.presses)
	}

	// Moving past the tolerance cancels it.
	f = app.Touch("id:confirm", core.Point{X: 60, Y: 20})
	f.Move(core.Point{X: 64, Y: 20})
	f.Move(core.Point{X: 75, Y: 20})
	f.Hold(600 * time.Millisecond)
	f.Lift()
	if len(log.holds) != 1 || len(log.ends) != 2 || !log.ends[1].Canceled || log.ends[1].Reason != behavior.ReasonDrag {
		t.Fatalf("moved finger: holds=%v ends=%+v", log.holds, log.ends)
	}

	// The platform taking the finger cancels it.
	f = app.Touch("id:confirm", core.Point{X: 60, Y: 20})
	f.Cancel()
	app.Advance(time.Second)
	if len(log.holds) != 1 || len(log.ends) != 3 || !log.ends[2].Canceled {
		t.Fatalf("canceled finger: holds=%v ends=%+v", log.holds, log.ends)
	}
}

func TestHoldKeysEscapeAndBlur(t *testing.T) {
	app, log, h := startHold(t, behavior.HoldOptions{})

	app.Focus("id:confirm")
	app.KeyDown("space")
	app.Advance(500 * time.Millisecond)
	app.KeyUp("space")
	if !slices.Equal(log.holds, []int{1}) || len(log.clicks) != 0 || !log.ends[0].Held || log.ends[0].Input != behavior.HoldKeyboard {
		t.Fatalf("held space: holds=%v clicks=%v ends=%+v", log.holds, log.clicks, log.ends)
	}

	// A short Enter presses the view.
	app.Key("enter")
	if !slices.Equal(log.clicks, []string{"click"}) {
		t.Fatalf("short enter: clicks=%v", log.clicks)
	}

	// Escape cancels and goes no further.
	app.KeyDown("space")
	app.Key("escape")
	app.Advance(time.Second)
	app.KeyUp("space")
	if log.escapes != 0 || len(log.holds) != 1 || !log.ends[2].Canceled || log.ends[2].Reason != behavior.ReasonEscapeKey {
		t.Fatalf("escape: holds=%v ends=%+v", log.holds, log.ends)
	}

	// The focus leaving cancels.
	app.KeyDown("space")
	app.Focus("id:other")
	app.Advance(time.Second)
	if h.Holding() || len(log.holds) != 1 || log.ends[3].Reason != behavior.ReasonFocusOut {
		t.Fatalf("blur: holds=%v ends=%+v", log.holds, log.ends)
	}
	app.KeyUp("space")
}

func TestHoldDisabled(t *testing.T) {
	var disabled *core.Signal[bool]
	var held int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		h := behavior.NewHold(cx, behavior.HoldOptions{
			Disabled: disabled.Get,
			OnHold:   func(behavior.HoldEvent) bool { held++; return true },
		})
		return h.Bind(core.View{TestID: "b", Label: "B", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "B"}}})
	}, desktopEnv)
	app.PressDown("id:b")
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	app.Advance(time.Second)
	if held != 0 {
		t.Fatalf("disabled mid press: held %d", held)
	}
	app.PressUp("id:b")
}
