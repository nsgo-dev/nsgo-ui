package behavior_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var layoutTransition = core.Style{Transition: core.Transition{Duration: 200 * time.Millisecond, Properties: core.TransitionLayout}}

func TestPresencePhasesAndComplete(t *testing.T) {
	var (
		open     *core.Signal[bool]
		p        *behavior.Presence
		complete []bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, false)
		p = behavior.NewPresence(cx, behavior.PresenceOptions{
			Present:    open.Get,
			OnComplete: func(present bool) { complete = append(complete, present) },
		})
		return core.Show{When: p.Mounted, Then: func(cx *core.Scope) core.Node {
			return p.Bind(cx, core.View{TestID: "box", Class: "transition-opacity duration-200 data-starting-style:opacity-0 data-ending-style:opacity-0"})
		}}
	}, desktopEnv, nsgotest.Offscreen())
	if app.Exists("id:box") || !p.Settled(false) || !p.Exited() {
		t.Fatal("closed presence mounted its view")
	}

	app.Post(func() { open.Set(true) })
	app.Settle()
	if !app.Exists("id:box") || p.Settled(true) || len(complete) != 0 {
		t.Fatalf("entering: mounted=%v settled=%v complete=%v", app.Exists("id:box"), p.Settled(true), complete)
	}
	app.Advance(300 * time.Millisecond)
	if p.Phase() != behavior.MotionIdle || !p.Settled(true) || !slices.Equal(complete, []bool{true}) {
		t.Fatalf("entered: phase=%v complete=%v", p.Phase(), complete)
	}

	app.Post(func() { open.Set(false) })
	app.Settle()
	if !app.Exists("id:box") || p.Phase() != behavior.MotionEnding || p.Exited() {
		t.Fatalf("exiting: mounted=%v phase=%v", app.Exists("id:box"), p.Phase())
	}
	if o := app.Find("id:box").Style.Opacity; o != 0 {
		t.Fatalf("ending opacity = %v", o)
	}
	app.Advance(300 * time.Millisecond)
	if app.Exists("id:box") || !p.Exited() || !slices.Equal(complete, []bool{true, false}) {
		t.Fatalf("exited: mounted=%v complete=%v", app.Exists("id:box"), complete)
	}

	// Reopened mid exit, the view stays and enters again.
	app.Post(func() { open.Set(true) })
	app.Advance(300 * time.Millisecond)
	app.Post(func() { open.Set(false) })
	app.Settle()
	app.Post(func() { open.Set(true) })
	app.Advance(300 * time.Millisecond)
	if !app.Exists("id:box") || !p.Settled(true) || !slices.Equal(complete, []bool{true, false, true, true}) {
		t.Fatalf("reopened mid exit: mounted=%v complete=%v", app.Exists("id:box"), complete)
	}
}

func TestPresenceWithoutTransitionOrWithReducedMotion(t *testing.T) {
	for _, tc := range []struct {
		name  string
		class string
		env   core.Environment
	}{
		{name: "no transition", env: core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}},
		{name: "reduced motion", class: "transition-opacity duration-500", env: core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, ReduceMotion: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var (
				open     *core.Signal[bool]
				p        *behavior.Presence
				complete []bool
				phases   []behavior.MotionPhase
			)
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				open = core.NewSignal(cx, false)
				p = behavior.NewPresence(cx, behavior.PresenceOptions{
					Present:    open.Get,
					OnComplete: func(present bool) { complete = append(complete, present) },
				})
				cx.Effect(func() { phases = append(phases, p.Phase()) })
				return core.Show{When: p.Mounted, Then: func(cx *core.Scope) core.Node {
					return p.Bind(cx, core.View{TestID: "box", Class: tc.class})
				}}
			}, nsgotest.Environment(tc.env), nsgotest.Offscreen())
			app.Post(func() { open.Set(true) })
			app.Settle()
			if !p.Settled(true) || !slices.Equal(complete, []bool{true}) {
				t.Fatalf("opened: settled=%v complete=%v", p.Settled(true), complete)
			}
			app.Post(func() { open.Set(false) })
			app.Settle()
			if app.Exists("id:box") || !slices.Equal(complete, []bool{true, false}) {
				t.Fatalf("closed: mounted=%v complete=%v", app.Exists("id:box"), complete)
			}
			if tc.env.ReduceMotion && slices.ContainsFunc(phases, func(ph behavior.MotionPhase) bool { return ph != behavior.MotionIdle }) {
				t.Fatalf("reduced motion went through phases %v", phases)
			}
		})
	}
}

func TestPresenceDoneEndsSpringMotion(t *testing.T) {
	var (
		open     *core.Signal[bool]
		p        *behavior.Presence
		complete []bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, true)
		p = behavior.NewPresence(cx, behavior.PresenceOptions{
			Present:    open.Get,
			OnComplete: func(present bool) { complete = append(complete, present) },
		})
		return core.Show{When: p.Mounted, Then: func(cx *core.Scope) core.Node {
			// A transition in the style the presence waits for, though
			// something else animates the view and calls Done.
			return p.Bind(cx, core.View{TestID: "box", Style: core.Style{Transition: core.Transition{Duration: time.Hour}}, OnTransitionEnd: func() {}})
		}}
	}, desktopEnv, nsgotest.Offscreen())
	if !p.Settled(true) || len(complete) != 0 {
		t.Fatal("initially open presence is not at rest")
	}
	app.Post(func() { open.Set(false) })
	app.Settle()
	if p.Phase() != behavior.MotionEnding {
		t.Fatalf("phase = %v, want ending", p.Phase())
	}
	app.Post(p.Done)
	app.Settle()
	if app.Exists("id:box") || !slices.Equal(complete, []bool{false}) {
		t.Fatalf("after Done: mounted=%v complete=%v", app.Exists("id:box"), complete)
	}
}

func TestPanelSizesFollowTheMotion(t *testing.T) {
	var (
		open     *core.Signal[bool]
		panel    *behavior.Panel
		complete []bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, false)
		panel = behavior.NewPanel(cx, behavior.PanelOptions{
			Open:                 open.Get,
			OnOpenChangeComplete: func(open bool) { complete = append(complete, open) },
		})
		return core.View{Style: core.Style{Width: core.Pt(300)}, Children: []core.Node{
			panel.Bind(cx, core.View{TestID: "panel", Style: layoutTransition, Children: []core.Node{
				core.View{Style: core.Style{Height: core.Pt(80)}},
				core.View{Style: core.Style{Height: core.Pt(40)}},
			}}),
		}}
	}, desktopEnv, nsgotest.Offscreen())
	if !panel.Exited() || app.Exists("id:panel") {
		t.Fatal("closed panel is shown")
	}
	if h, _ := panel.Height().Points(); h != 0 {
		t.Fatalf("closed height = %v", h)
	}

	app.Post(func() { open.Set(true) })
	app.Settle()
	if panel.Settled(true) {
		t.Fatal("panel settled before its transition ended")
	}
	if got := panel.Measured().Height; got != 120 {
		t.Fatalf("measured height = %v, want 120", got)
	}
	if h, ok := panel.Height().Points(); !ok || h != 120 {
		t.Fatalf("growing height = %v (points %v), want 120", h, ok)
	}
	if p := app.Find("id:panel"); !p.Style.Clip || p.Frame.Size.Height != 120 {
		t.Fatalf("growing panel clip=%v frame=%v", p.Style.Clip, p.Frame)
	}
	app.Advance(300 * time.Millisecond)
	if !panel.Settled(true) || !panel.Height().IsAuto() || !slices.Equal(complete, []bool{true}) {
		t.Fatalf("opened: settled=%v height auto=%v complete=%v", panel.Settled(true), panel.Height().IsAuto(), complete)
	}
	if !panel.Width().IsAuto() {
		t.Fatal("open width is not auto")
	}

	app.Post(func() { open.Set(false) })
	app.Settle()
	if panel.Phase() != behavior.MotionEnding || !panel.Mounted() || panel.Exited() {
		t.Fatalf("closing: phase=%v mounted=%v", panel.Phase(), panel.Mounted())
	}
	if h, _ := panel.Height().Points(); h != 0 {
		t.Fatalf("closing height = %v, want 0", h)
	}
	if !app.Exists("id:panel") || app.Find("id:panel").Frame.Size.Height != 0 {
		t.Fatal("closing panel left layout before its transition ended, or kept its height")
	}
	app.Advance(300 * time.Millisecond)
	if !panel.Exited() || app.Exists("id:panel") || !slices.Equal(complete, []bool{true, false}) {
		t.Fatalf("closed: exited=%v complete=%v", panel.Exited(), complete)
	}
}

func TestPanelWidthAndFocusBack(t *testing.T) {
	var (
		open  *core.Signal[bool]
		panel *behavior.Panel
	)
	trigger := new(core.Ref)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, true)
		panel = behavior.NewPanel(cx, behavior.PanelOptions{
			Open:    open.Get,
			Trigger: func() *core.Ref { return trigger },
			Size:    behavior.PanelWidth,
		})
		return core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
			core.View{Ref: trigger, TestID: "trigger", Label: "Toggle", OnPress: func(core.PressEvent) { open.Update(func(o bool) bool { return !o }) }},
			panel.Bind(cx, core.View{TestID: "panel", Style: layoutTransition, Children: []core.Node{
				core.View{TestID: "field", Label: "Name", OnPress: func(core.PressEvent) {}, Focusable: func() bool { return true }, Style: core.Style{Width: core.Pt(150), Height: core.Pt(20)}},
			}}),
		}}
	}, desktopEnv, nsgotest.Offscreen())
	app.Focus("id:field")
	if !panel.Ref().HoldsFocus() {
		t.Fatal("field inside the panel did not take the focus")
	}
	app.Post(func() { open.Set(false) })
	app.Settle()
	if !trigger.HoldsFocus() {
		t.Fatal("closing the panel did not send the focus to the trigger")
	}
	if !app.Find("id:panel").Props.ElementsHidden {
		t.Fatal("closing panel is not hidden from assistive technology")
	}
	app.Advance(300 * time.Millisecond)

	app.Post(func() { open.Set(true) })
	app.Settle()
	if w, ok := panel.Width().Points(); !ok || w != 150 {
		t.Fatalf("growing width = %v (points %v), want 150", w, ok)
	}
	if h := app.Find("id:panel").Frame.Size.Height; h != 20 {
		t.Fatalf("a width panel changed its height to %v", h)
	}

	// Closed without the focus inside, the panel leaves the focus alone.
	app.Advance(300 * time.Millisecond)
	app.Focus("id:trigger")
	app.Post(func() { open.Set(false) })
	app.Settle()
	if !trigger.HoldsFocus() {
		t.Fatal("focus moved")
	}
}
