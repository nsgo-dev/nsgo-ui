package numberinput_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSmallStepWithAlt(t *testing.T) {
	h := start(t, numberinput.Root{
		Min:          0,
		Max:          10,
		Step:         1,
		SmallStep:    0.1,
		LargeStep:    5,
		DefaultValue: 2,
		Wheel:        true,
	})
	app := h.app
	app.Focus("id:input")
	app.Key("alt+up")
	if h.get() != 2.1 || h.text() != "2.1" {
		t.Fatalf("alt+up = %v (%q), want 2.1", h.get(), h.text())
	}
	app.Key("alt+up")
	if h.get() != 2.2 {
		t.Fatalf("second alt+up = %v, want 2.2", h.get())
	}
	app.Key("alt+down")
	if h.get() != 2.1 {
		t.Fatalf("alt+down = %v, want 2.1", h.get())
	}
	// Wheel with Alt also takes SmallStep.
	app.Wheel("id:root", core.Point{Y: -40}, core.Modifiers{Alt: true})
	if h.get() != 2.2 {
		t.Fatalf("alt+wheel = %v, want 2.2", h.get())
	}
}

func TestHeldArrowCommitsOnceOnRelease(t *testing.T) {
	var (
		changes []float64
		commits []string
		ctl     = primitive.NewStateController[float64]()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return numberinput.Root{
			Min:          0,
			Max:          20,
			Step:         1,
			DefaultValue: 5,
			Controller:   ctl,
			OnValueChange: func(v float64, _ *primitive.Details) {
				changes = append(changes, v)
			},
			OnValueCommit: func(v float64, d *primitive.Details) {
				commits = append(commits, fmt.Sprintf("%v:%s:%s", v, d.Reason, d.Source))
			},
			View: core.View{Label: "Amount", Children: parts()},
		}
	}, contract.Desktop)

	app.Focus("id:input")
	app.KeyDown("up")
	app.Advance(50 * time.Millisecond)
	app.KeyDown("up")
	app.Advance(50 * time.Millisecond)
	app.KeyDown("up")
	app.KeyUp("up")

	if len(changes) != 3 || ctl.Value() != 8 {
		t.Fatalf("held arrow changes = %v value = %v, want 3 changes reaching 8", changes, ctl.Value())
	}
	if len(commits) != 0 {
		t.Fatalf("commits before release settle = %v, want none", commits)
	}
	app.Advance(200 * time.Millisecond)
	wantCommits := []string{"8:stepKey:keyboard"}
	if !slices.Equal(commits, wantCommits) {
		t.Fatalf("commits = %v, want %v", commits, wantCommits)
	}
}

func TestGroupAtBoundAndTabOrder(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			core.Input{TestID: "before", Label: "Before"},
			numberinput.Root{
				Min:          0,
				Max:          2,
				Step:         1,
				DefaultValue: 0,
				View: core.View{Label: "Rating", Children: []core.Node{
					numberinput.Group{View: core.View{TestID: "group", Children: []core.Node{
						numberinput.Decrement{View: core.View{TestID: "dec", Label: "Decrease", Class: "data-at-bound:opacity-50", Children: []core.Node{core.Text{Content: "-"}}}},
						numberinput.Input{View: core.Input{TestID: "input"}},
						numberinput.Increment{View: core.View{TestID: "inc", Label: "Increase", Class: "data-at-bound:opacity-50", Children: []core.Node{core.Text{Content: "+"}}}},
					}}},
				}},
			},
			core.Input{TestID: "after", Label: "After"},
		}}
	}, contract.Desktop)

	if app.Find("id:group").Props.Role != core.RoleGroup {
		t.Fatalf("group role = %v, want RoleGroup", app.Find("id:group").Props.Role)
	}
	// At Min, decrement is disabled and carries at-bound.
	dec := app.Find("id:dec")
	inc := app.Find("id:inc")
	if !dec.Props.Disabled || dec.Style.Opacity != 0.5 {
		t.Fatalf("dec at min: disabled=%v opacity=%v", dec.Props.Disabled, dec.Style.Opacity)
	}
	if inc.Props.Disabled || inc.Style.Opacity == 0.5 {
		t.Fatalf("inc at min: disabled=%v opacity=%v", inc.Props.Disabled, inc.Style.Opacity)
	}

	// Step up to Max: increment becomes at-bound and decrement clears it.
	app.Press("id:inc")
	app.Press("id:inc")
	dec = app.Find("id:dec")
	inc = app.Find("id:inc")
	if dec.Props.Disabled || dec.Style.Opacity == 0.5 {
		t.Fatalf("dec at max: disabled=%v opacity=%v", dec.Props.Disabled, dec.Style.Opacity)
	}
	if !inc.Props.Disabled || inc.Style.Opacity != 0.5 {
		t.Fatalf("inc at max: disabled=%v opacity=%v", inc.Props.Disabled, inc.Style.Opacity)
	}

	// Step buttons are out of the Tab order: Tab goes before -> input -> after.
	app.Focus("id:before")
	app.Key("tab")
	if !app.Find("id:input").Focused {
		t.Fatal("Tab from before should focus input, skipping steppers")
	}
	app.Key("tab")
	if !app.Find("id:after").Focused {
		t.Fatal("Tab from input should focus after, skipping steppers")
	}
}

func TestScrubAreaHorizontalAndCursor(t *testing.T) {
	var (
		changes []float64
		commits []string
		ctl     = primitive.NewStateController[float64]()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return numberinput.Root{
			Min:          0,
			Max:          100,
			Step:         1,
			DefaultValue: 10,
			Controller:   ctl,
			OnValueChange: func(v float64, _ *primitive.Details) {
				changes = append(changes, v)
			},
			OnValueCommit: func(v float64, d *primitive.Details) {
				commits = append(commits, fmt.Sprintf("%v:%s", v, d.Reason))
			},
			View: core.View{Label: "Width", Children: []core.Node{
				numberinput.ScrubArea{
					PixelsPerStep: 5,
					View: core.View{
						TestID: "scrub",
						Style:  core.Style{Width: core.Pt(80), Height: core.Pt(24)},
						Children: []core.Node{
							core.Text{Content: "Width"},
							numberinput.ScrubAreaCursor{View: core.View{TestID: "cursor"}},
						},
					},
				},
				numberinput.Input{View: core.Input{TestID: "input"}},
			}},
		}
	}, contract.Desktop)

	if app.Exists("id:cursor") {
		t.Fatal("cursor should not show before scrubbing")
	}
	// Dragging right 25pt at 5pt/step adds 5 steps: 10 -> 15, committed once.
	app.Drag("id:scrub", core.Point{X: 10}, core.Point{X: 25})
	if ctl.Value() != 15 {
		t.Fatalf("after scrub = %v, want 15", ctl.Value())
	}
	if len(changes) == 0 {
		t.Fatal("scrub should report live changes")
	}
	if want := []string{"15:drag"}; !slices.Equal(commits, want) {
		t.Fatalf("commits = %v, want %v", commits, want)
	}
	if app.Exists("id:cursor") {
		t.Fatal("cursor should hide after scrubbing ends")
	}
}

func TestScrubAreaVertical(t *testing.T) {
	ctl := primitive.NewStateController[float64]()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return numberinput.Root{
			Min:          0,
			Max:          100,
			Step:         2,
			DefaultValue: 20,
			Controller:   ctl,
			View: core.View{Label: "Height", Children: []core.Node{
				numberinput.ScrubArea{
					Orientation:   primitive.Vertical,
					PixelsPerStep: 4,
					View: core.View{
						TestID: "scrub",
						Style:  core.Style{Width: core.Pt(80), Height: core.Pt(24)},
					},
				},
				numberinput.Input{View: core.Input{TestID: "input"}},
			}},
		}
	}, contract.Desktop)

	// Dragging upward (negative Y) 12pt at 4pt/step adds 3 steps of 2 = +6 -> 26.
	app.Drag("id:scrub", core.Point{Y: -12})
	if ctl.Value() != 26 {
		t.Fatalf("vertical scrub up = %v, want 26", ctl.Value())
	}
	// Dragging downward (positive Y) 8pt at 4pt/step subtracts 2 steps of 2 = -4 -> 22.
	app.Drag("id:scrub", core.Point{Y: 8})
	if ctl.Value() != 22 {
		t.Fatalf("vertical scrub down = %v, want 22", ctl.Value())
	}
}
