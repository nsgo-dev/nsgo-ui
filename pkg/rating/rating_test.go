package rating_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/rating"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var stars = []string{"id:s1", "id:s2", "id:s3", "id:s4", "id:s5"}

// items are five 20-point stars in a row; fills records each star's
// rating-fill variable.
func items(probe *contract.DataProbe, fills map[int]func() float64) []core.Node {
	var out []core.Node
	for i := 1; i <= 5; i++ {
		v := core.View{TestID: fmt.Sprintf("s%d", i), Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}}
		if fills != nil {
			v.Children = []core.Node{core.Func(func(cx *core.Scope) core.Node {
				fills[i] = primitive.Var(cx, "rating-fill")
				return nil
			})}
		}
		if probe != nil {
			v = probe.Bind(v)
		}
		out = append(out, rating.Item{Index: i, View: v})
	}
	return out
}

func row(children []core.Node) core.View {
	return core.View{TestID: "rating", Label: "Rating", Style: core.Style{Direction: core.Row}, Children: children}
}

func TestRatingKeysAndPattern(t *testing.T) {
	var (
		bridge  *agent.Bridge
		value   float64
		commits []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return rating.Root{
			DefaultValue:  2,
			OnValueChange: func(v float64, _ *primitive.Details) { value = v },
			OnValueCommit: func(_ float64, d *primitive.Details) {
				commits = append(commits, d.Reason.String()+":"+d.Source.String())
			},
			View: row(items(nil, nil)),
		}
	}, contract.Desktop)
	log := contract.Changes(app, bridge)

	if v := app.Find("id:rating"); v.Props.Role != core.RoleRadioGroup {
		t.Fatalf("role %v", v.Props.Role)
	}
	if got := app.Find("id:s3").Props.Label; got != "3 stars" {
		t.Fatalf("the third star is named %q", got)
	}
	contract.CheckRTL(t, app, contract.PatternOptions{Items: stars})
	contract.CheckPattern(t, app, contract.PatternRadioGroup, contract.PatternOptions{Items: stars})
	app.Focus("id:s2")
	app.Key("end")
	if value != 5 || !app.Find("id:s5").Focused {
		t.Fatalf("End gave %v", value)
	}
	app.Key("left")
	if value != 4 || !app.Find("id:s4").Focused || !app.Find("id:s4").Props.Checked {
		t.Fatalf("Left gave %v", value)
	}
	app.Key("home")
	if value != 1 {
		t.Fatalf("Home gave %v", value)
	}
	if got := commits[len(commits)-1]; got != "listNavigation:keyboard" {
		t.Fatalf("a key committed %q", got)
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Rating", Kind: "rating", Items: []string{"1", "2", "3", "4", "5"}}},
	})
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Rating", Action: "setValue", Args: []any{"4 stars"}}}); !res.OK {
			t.Errorf("setValue by label: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Rating", Action: "setValue", Args: []any{2.5}}}); res.OK {
			t.Error("setValue took a half star without AllowHalf")
		}
	})
	app.Settle()
	if value != 4 {
		t.Fatalf("setValue left %v", value)
	}
	log.Expect(t, contract.ChangeCheck{Label: "Rating", Key: "value", After: 4, Reason: "imperative", Source: "agent"})
}

func TestRatingHalfStarsPreviewAndFill(t *testing.T) {
	var (
		value float64
		hover []float64
		probe *contract.DataProbe
		fills = map[int]func() float64{}
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return rating.Root{
			DefaultValue:  2,
			AllowHalf:     true,
			Deselectable:  true,
			OnValueChange: func(v float64, _ *primitive.Details) { value = v },
			OnHoverChange: func(v float64) { hover = append(hover, v) },
			View:          probe.Bind(row(items(probe, fills))),
		}
	}, contract.Desktop)

	probe.CheckData(t, app, "id:rating", []string{"slot=rating"})
	probe.CheckData(t, app, "id:s2", []string{"slot=rating-item", "checked", "filled"}, "half")
	if fills[2]() != 1 || fills[3]() != 0 {
		t.Fatalf("fills %v, %v", fills[2](), fills[3]())
	}

	// The left half of the fourth star previews 3.5.
	app.HoverAt("id:s4", core.Point{X: 5, Y: 10})
	if fills[4]() != 0.5 || fills[3]() != 1 {
		t.Fatalf("a preview of 3.5 fills the fourth star by %v", fills[4]())
	}
	probe.CheckData(t, app, "id:s4", []string{"half", "highlighted"})
	probe.CheckData(t, app, "id:s5", nil, "highlighted")
	if len(hover) == 0 || hover[len(hover)-1] != 3.5 {
		t.Fatalf("OnHoverChange saw %v", hover)
	}
	app.HoverOut()
	if fills[4]() != 0 || hover[len(hover)-1] != 0 {
		t.Fatalf("leaving the stars kept the preview: %v", hover)
	}

	app.PressAt("id:s4", core.Point{X: 5, Y: 10})
	if value != 3.5 {
		t.Fatalf("a press on the left half gave %v", value)
	}
	if got := app.Find("id:s4").Props.Label; got != "3.5 stars" || !app.Find("id:s4").Props.Checked {
		t.Fatalf("the checked star is named %q", got)
	}
	app.Focus("id:s4")
	app.Key("right")
	if value != 4 || !app.Find("id:s4").Focused {
		t.Fatalf("Right by a half star gave %v", value)
	}
	app.Key("right")
	if value != 4.5 || !app.Find("id:s5").Focused {
		t.Fatalf("a second Right gave %v", value)
	}
	app.PressAt("id:s5", core.Point{X: 5, Y: 10})
	if value != 0 {
		t.Fatalf("pressing the score of a deselectable rating gave %v, want 0", value)
	}

	f := app.Touch("id:s2", core.Point{X: 15, Y: 10})
	f.Lift()
	app.Settle()
	if value != 2 {
		t.Fatalf("a tap on the right half of the second star gave %v", value)
	}
}

func TestRatingReadOnlyIsAnImage(t *testing.T) {
	var readOnly *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		readOnly = core.NewSignal(cx, true)
		return rating.Root{
			DefaultValue: 3.5, AllowHalf: true, ReadOnly: readOnly.Get,
			GetValueLabel: func(v float64, max int) string { return fmt.Sprintf("%v out of %d", v, max) },
			View:          row(items(nil, nil)),
		}
	}, contract.Desktop)
	v := app.Find("id:rating")
	if v.Props.Role != core.RoleImage || v.Props.Label != "3.5 out of 5" {
		t.Fatalf("a read-only rating is %v named %q", v.Props.Role, v.Props.Label)
	}
	if !app.Find("id:s1").Props.ElementsHidden {
		t.Fatal("a read-only rating's stars are not hidden")
	}
	app.HoverAt("id:s5", core.Point{X: 15, Y: 10})
	app.Press("id:s5")
	if got := app.Find("id:rating").Props.Label; got != "3.5 out of 5" {
		t.Fatalf("a read-only rating changed to %q", got)
	}
	app.Post(func() { readOnly.Set(false) })
	app.Settle()
	if v := app.Find("id:rating"); v.Props.Role != core.RoleRadioGroup || v.Props.Label != "Rating" {
		t.Fatalf("an editable rating is %v named %q", v.Props.Role, v.Props.Label)
	}
}

func TestRatingDisabledAndForm(t *testing.T) {
	var (
		got      form.Values
		disabled *core.Signal[bool]
	)
	ctl := form.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		r := row(items(nil, nil))
		r.Label = ""
		r.Disabled = disabled.Get
		return form.Root{Controller: ctl, OnSubmit: func(v form.Values, _ *primitive.Details) { got = v },
			View: core.View{Children: []core.Node{
				field.Root{Label: "Score", Name: "score", Required: func() bool { return true }, View: core.View{Children: []core.Node{
					rating.Root{View: r},
				}}},
			}}}
	}, contract.Desktop)
	app.Post(func() { ctl.Submit() })
	app.Settle()
	if got != nil {
		t.Fatal("a required rating of 0 submitted")
	}
	app.Press("id:s3")
	app.Post(func() { ctl.Submit() })
	app.Settle()
	if got.Get("score") != 3.0 {
		t.Fatalf("submitted %v", got)
	}
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if app.Enabled("id:s5") {
		t.Fatal("a disabled rating's star takes presses")
	}
	app.Post(func() { disabled.Set(false); ctl.Reset() })
	app.Settle()
	if app.Find("id:s3").Props.Checked {
		t.Fatal("reset kept the score")
	}
}
