package main

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// motionSection shows the motion and gesture behaviors: a panel growing
// open, a view entering and exiting, a fling with a rubber band, a
// radial pick and a toss measured by hand.
func motionSection(t theme) core.Node {
	return agent.Section{
		Label: "Motion and Gestures",
		Style: t.card(),
		Children: []core.Node{
			title("Motion and Gestures"),
			labelled(t, "Notes — behavior.Panel", core.Func(notesPanel)),
			labelled(t, "Badge — behavior.Presence", core.Func(badge)),
			labelled(t, "Fling — behavior.Swipe, RubberBand, ProjectDistance", core.Func(fling)),
			labelled(t, "Dial — behavior.SectorOf", core.Func(dial)),
			labelled(t, "Toss — behavior.VelocityTracker, ProjectDistance, SolveSpring", core.Func(toss)),
		},
	}
}

// grow is the layout transition panels grow and shrink with.
var grow = core.Transition{Duration: 200 * time.Millisecond, Easing: core.EaseOut, Properties: core.TransitionLayout}

// notesPanel is a panel that grows open from its trigger and shrinks
// closed, reporting when it has settled.
func notesPanel(cx *core.Scope) core.Node {
	t := newTheme(cx)
	open := core.NewSignal(cx, false)
	status := core.NewSignal(cx, "closed")
	trigger := new(core.Ref)
	panel := behavior.NewPanel(cx, behavior.PanelOptions{
		Open:                 open.Get,
		Trigger:              func() *core.Ref { return trigger },
		OnOpenChangeComplete: func(o bool) { status.Set(map[bool]string{true: "opened", false: "closed"}[o]) },
	})
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
			core.View{
				Ref: trigger, TestID: "notes-toggle", Role: core.RoleButton, Label: "Notes",
				Expanded: open.Get, ShowsExpanded: true,
				OnPress:  func(core.PressEvent) { open.Update(func(o bool) bool { return !o }) },
				Style:    t.control().Merge(core.Style{FocusVisible: t.focusRing()}),
				Children: text("Notes"),
			},
			core.Text{TestID: "notes-status", ContentFunc: status.Get, Style: t.caption()},
		}},
		panel.Bind(cx, core.View{TestID: "notes-panel", Style: core.Style{Transition: grow}, Children: []core.Node{
			core.Text{Content: "Release on Thursday after the freeze.", Style: ui.TypeBody},
			core.Text{Content: "Ask the docs team for screenshots.", Style: ui.TypeBody},
		}}),
	}}
}

// badge enters and exits through its starting and ending styles.
func badge(cx *core.Scope) core.Node {
	t := newTheme(cx)
	shown := core.NewSignal(cx, true)
	p := behavior.NewPresence(cx, behavior.PresenceOptions{Present: shown.Get})
	return core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
		core.View{
			TestID: "badge-toggle", Role: core.RoleSwitch, Label: "Show badge", Checked: shown.Get,
			OnPress:  func(core.PressEvent) { shown.Update(func(s bool) bool { return !s }) },
			Style:    t.control().Merge(core.Style{FocusVisible: t.focusRing()}),
			Children: text("Badge"),
		},
		core.Show{When: p.Mounted, Then: func(cx *core.Scope) core.Node {
			return p.Bind(cx, core.View{
				TestID: "badge",
				Class:  "transition-opacity duration-200 data-starting-style:opacity-0 data-ending-style:opacity-0",
				Style:  t.control().Merge(core.Style{Background: t.Accent()}),
				Children: []core.Node{
					core.Text{Content: "New", Style: ui.TypeCaption.Merge(core.Style{Color: t.OnAccent()})},
				},
			})
		}},
	}}
}

// flingTrack is how far the fling's knob travels before the rubber band.
const flingTrack core.Points = 80

// fling is a knob dragged sideways: past flingTrack it resists, and a
// release shows where its speed would carry it.
func fling(cx *core.Scope) core.Node {
	t := newTheme(cx)
	offset := core.NewSignal(cx, core.Points(0))
	result := core.NewSignal(cx, "Drag the knob")
	follow := func(e behavior.SwipeEvent) {
		x := e.Translation.X
		if over := math.Abs(float64(x)) - float64(flingTrack); over > 0 {
			band := behavior.RubberBand(core.Points(over), 280)
			x = core.Points(math.Copysign(float64(flingTrack+band), float64(x)))
		}
		offset.Set(x)
	}
	done := func(e behavior.SwipeEvent, committed bool) {
		offset.Set(0)
		verb := "snapped back"
		if committed {
			verb = "flung " + e.Direction.String()
		}
		result.Set(fmt.Sprintf("%s, would coast to %.0f pt", verb, float64(e.Projected)))
	}
	s := behavior.NewSwipe(cx, behavior.SwipeOptions{
		Directions:    behavior.SwipeLeft | behavior.SwipeRight,
		OnSwipeMove:   follow,
		OnSwipe:       func(e behavior.SwipeEvent) { done(e, true) },
		OnSwipeCancel: func(e behavior.SwipeEvent) { done(e, false) },
	})
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pt(280), Height: core.Pt(44), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
			s.Bind(core.View{
				TestID: "fling-knob", Label: "Fling knob",
				Style: t.control().Merge(core.Style{Width: core.Pt(60), Height: core.Pt(36), JustifyContent: core.JustifyCenter}),
				StyleFunc: func() core.Style {
					return core.Style{Transform: core.Transform{TranslateX: offset.Get()}}
				},
				Children: text("⇆"),
			}),
		}},
		core.Text{TestID: "fling-result", ContentFunc: result.Get, Style: t.caption()},
	}}
}

// dialItems are the dial's sectors, clockwise from the top.
var dialItems = []string{"Copy", "Share", "Pin", "Move", "Rename", "Delete"}

// dial picks one of its sectors by where a drag from its center points.
func dial(cx *core.Scope) core.Node {
	t := newTheme(cx)
	picked := core.NewSignal(cx, -1)
	const size core.Points = 120
	at := func(p core.Point) int {
		return behavior.SectorOf(p.X-size/2, p.Y-size/2, len(dialItems), 16, -math.Pi/2)
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignCenter}, Children: []core.Node{
		core.View{
			TestID: "dial", Label: "Dial",
			Style: t.control().Merge(core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size / 2, JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter}),
			OnPan: func(ev core.PanEvent) {
				if ev.Phase == core.GestureBegan || ev.Phase == core.GestureChanged || ev.Phase == core.GestureEnded {
					picked.Set(at(ev.Position))
				}
			},
			Children: text("drag"),
		},
		core.Text{TestID: "dial-pick", ContentFunc: func() string {
			if i := picked.Get(); i >= 0 && i < len(dialItems) {
				return dialItems[i]
			}
			return "Nothing picked"
		}, Style: ui.TypeBody},
	}}
}

// toss is a puck whose pan the app measures itself: a VelocityTracker
// follows the drag, and on release ProjectDistance says how far the speed
// would carry it and SolveSpring how a spring would bring it back.
func toss(cx *core.Scope) core.Node {
	t := newTheme(cx)
	tracker := behavior.NewVelocityTracker(behavior.VelocityTrackerOptions{})
	var began time.Time
	result := core.NewSignal(cx, "Toss the puck")
	return core.View{Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignCenter}, Children: []core.Node{
		core.View{
			TestID: "puck", Label: "Puck",
			Style: t.control().Merge(core.Style{Width: core.Pt(44), Height: core.Pt(44), CornerRadius: 22}),
			OnPan: func(ev core.PanEvent) {
				if ev.Phase == core.GestureBegan {
					began = cx.Now()
					tracker.Reset()
				}
				now := cx.Now().Sub(began)
				tracker.Add(now, ev.Translation)
				if ev.Phase != core.GestureEnded {
					return
				}
				v := tracker.Velocity(now).X
				coast := behavior.ProjectDistance(v, behavior.DecelerationNormal)
				back, _ := behavior.SolveSpring(300*time.Millisecond, 1, float64(ev.Translation.X+coast), 0).At(150 * time.Millisecond)
				result.Set(fmt.Sprintf("Released at %.0f pt/s, would coast %.0f pt; a spring brings it back to %.0f pt in 150 ms", float64(v), float64(coast), back))
			},
		},
		core.Text{TestID: "toss-result", ContentFunc: result.Get, Style: t.caption()},
	}}
}
