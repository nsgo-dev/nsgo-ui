package segmented_test

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const marks = "[&[data-activation-direction=left]]:opacity-10 [&[data-activation-direction=right]]:opacity-20 [&[data-activation-direction=up]]:opacity-30 [&[data-activation-direction=down]]:opacity-40 [&[data-hovering]]:opacity-50"

func segment(value string) core.Node {
	return segmented.Item{Value: value, View: core.View{
		TestID: "s-" + value, Label: value,
		Style: core.Style{Width: core.Pt(60), Height: core.Pt(24)},
	}}
}

func TestSegmentedIndicatorFollowsSelectionAndHover(t *testing.T) {
	for _, tc := range []struct {
		name        string
		orientation primitive.Orientation
		direction   core.FlexDirection
		next, back  float32
	}{
		{"horizontal", primitive.Horizontal, core.Row, 0.2, 0.1},
		{"vertical", primitive.Vertical, core.Column, 0.4, 0.3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return segmented.Root{DefaultValue: "day", Orientation: tc.orientation, View: core.View{
					Label: "Range", Style: core.Style{Direction: tc.direction},
					Children: []core.Node{
						segmented.Indicator{FollowHover: true, View: core.View{TestID: "thumb", Class: marks}},
						segment("day"), segment("week"), segment("month"),
					},
				}}
			}, contract.Desktop)
			at := func(value string) {
				t.Helper()
				app.Settle()
				if got, want := app.FindMounted("id:thumb").Bounds(), app.Find("id:s-"+value).Bounds(); got != want {
					t.Fatalf("thumb at %+v, want %s's %+v", got, value, want)
				}
			}
			opacity := func() float32 { return app.FindMounted("id:thumb").Style.Opacity }
			at("day")
			if v := app.FindMounted("id:thumb"); !v.Props.ElementsHidden || !v.Props.NoFocus || opacity() != 1 {
				t.Fatal("the thumb is decorative and shows no direction before a change")
			}
			app.Press("id:s-month")
			at("month")
			if opacity() != tc.next {
				t.Fatalf("moving forward: opacity %v", opacity())
			}
			app.Focus("id:s-month")
			key := map[primitive.Orientation]string{primitive.Horizontal: "left", primitive.Vertical: "up"}[tc.orientation]
			app.Key(key)
			at("week")
			if opacity() != tc.back {
				t.Fatalf("moving back: opacity %v", opacity())
			}
			app.Hover("id:s-day")
			at("day")
			if opacity() != 0.5 {
				t.Fatal("FollowHover follows the hovered segment")
			}
			app.HoverOut()
			at("week")
		})
	}
}

func TestSegmentedReadOnly(t *testing.T) {
	var (
		bridge  *agent.Bridge
		changes []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return segmented.Root{
			DefaultValue:  "day",
			ReadOnly:      func() bool { return true },
			OnValueChange: func(v string, d *primitive.Details) { changes = append(changes, v) },
			View:          core.View{Label: "Range", Style: core.Style{Direction: core.Row}, Children: []core.Node{segment("day"), segment("week")}},
		}
	}, contract.Desktop)
	app.Focus("id:s-day")
	app.Key("right")
	contract.CheckFocus(t, app, "id:s-week")
	app.Press("id:s-week")
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Range", Action: "setValue", Args: []any{"week"}}}); res.OK {
			t.Fatal("an agent cannot change a read-only control")
		}
	})
	app.Settle()
	if !app.Find("id:s-day").Props.Selected || len(changes) != 0 {
		t.Fatalf("read-only: arrows move the focus only, presses change nothing: %v", changes)
	}
}
