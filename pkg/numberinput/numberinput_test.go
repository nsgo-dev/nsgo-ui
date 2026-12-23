package numberinput_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func parts() []core.Node {
	return []core.Node{
		numberinput.Decrement{View: core.View{TestID: "dec", Label: "Decrease", Children: []core.Node{core.Text{Content: "-"}}}},
		numberinput.Input{View: core.Input{TestID: "input"}},
		numberinput.Increment{View: core.View{TestID: "inc", Label: "Increase", Children: []core.Node{core.Text{Content: "+"}}}},
	}
}

type harness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	value   *core.Signal[float64]
	reasons []string
}

func start(t *testing.T, r numberinput.Root) *harness {
	t.Helper()
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		h.value = core.NewSignal(cx, r.DefaultValue)
		r.Value = h.value.Get
		r.OnValueChange = func(v float64, d *primitive.Details) {
			h.reasons = append(h.reasons, d.Reason.String())
			h.value.Set(v)
		}
		if r.View.Label == "" {
			r.View.Label = "Quantity"
		}
		r.View.TestID = "root"
		r.View.Children = parts()
		return core.View{Children: []core.Node{r, core.Input{TestID: "other", Label: "Other"}}}
	}, contract.Desktop)
	return h
}

func (h *harness) get() float64 {
	var v float64
	h.app.Post(func() { v = h.value.GetUntracked() })
	h.app.Settle()
	return v
}

func (h *harness) text() string { return h.app.Find("id:input").Text }

func TestCommitClampsAndSnaps(t *testing.T) {
	h := start(t, numberinput.Root{Min: 0, Max: 100, Step: 5, DefaultValue: 20})
	app := h.app
	if h.text() != "20" || app.Find("id:input").Props.Role != core.RoleSpinButton {
		t.Fatalf("initial text %q role %v", h.text(), app.Find("id:input").Props.Role)
	}

	app.Clear("id:input")
	app.Type("id:input", "4a2")
	if h.text() != "42" {
		t.Fatalf("letters should be refused, got %q", h.text())
	}
	app.Type("id:input", "-")
	if h.text() != "42" {
		t.Fatalf("a minus sign needs a negative Min, got %q", h.text())
	}
	if h.get() != 20 {
		t.Fatal("typing must not commit")
	}
	app.Submit("id:input")
	if h.get() != 40 || h.text() != "40" {
		t.Fatalf("enter should snap 42 to 40: value %v text %q", h.get(), h.text())
	}

	app.Clear("id:input")
	app.Type("id:input", "250")
	app.Focus("id:other")
	if h.get() != 100 || h.text() != "100" {
		t.Fatalf("blur should clamp 250 to 100: value %v text %q", h.get(), h.text())
	}

	app.Clear("id:input")
	app.Type("id:input", "1.")
	app.Submit("id:input")
	if h.get() != 0 || h.text() != "0" {
		t.Fatalf("1. should snap to 0: %v %q", h.get(), h.text())
	}

	app.Clear("id:input")
	app.Submit("id:input")
	if !math.IsNaN(h.get()) || h.text() != "" {
		t.Fatalf("empty text should commit NaN: %v %q", h.get(), h.text())
	}
	want := []string{"keyboard", "blur", "keyboard", "keyboard"}
	if len(h.reasons) != len(want) {
		t.Fatalf("reasons %v, want %v", h.reasons, want)
	}
	for i := range want {
		if h.reasons[i] != want[i] {
			t.Fatalf("reasons %v, want %v", h.reasons, want)
		}
	}
}

func TestKeysStepAndJumpToBounds(t *testing.T) {
	h := start(t, numberinput.Root{Min: -10, Max: 10, Step: 0.5, LargeStep: 5, DefaultValue: 1})
	app := h.app
	app.Focus("id:input")
	app.Key("up")
	if h.get() != 1.5 || h.text() != "1.5" {
		t.Fatalf("up: %v %q", h.get(), h.text())
	}
	app.Key("down")
	app.Key("down")
	if h.get() != 0.5 {
		t.Fatalf("down: %v", h.get())
	}
	app.Key("pageup")
	if h.get() != 5.5 {
		t.Fatalf("pageup: %v", h.get())
	}
	app.Key("shift+down")
	if h.get() != 0.5 {
		t.Fatalf("shift+down: %v", h.get())
	}
	app.Key("end")
	if h.get() != 10 {
		t.Fatalf("end: %v", h.get())
	}
	app.Key("up")
	if h.get() != 10 {
		t.Fatalf("up at max: %v", h.get())
	}
	app.Key("home")
	if h.get() != -10 || h.text() != "-10" {
		t.Fatalf("home: %v %q", h.get(), h.text())
	}

	// A step starts from the draft being typed, off the grid.
	app.Clear("id:input")
	app.Type("id:input", "1.2")
	app.Key("up")
	if h.get() != 1.5 {
		t.Fatalf("up from a 1.2 draft: %v", h.get())
	}
	app.Clear("id:input")
	app.Type("id:input", "-")
	app.Key("down")
	if h.get() != 0 || h.text() != "0" {
		t.Fatalf("a step from a lone minus starts the field at 0: %v %q", h.get(), h.text())
	}
}

func TestWheelStepsOnlyWhileFocused(t *testing.T) {
	h := start(t, numberinput.Root{Min: 0, Max: 10, DefaultValue: 5, Wheel: true})
	app := h.app
	app.Wheel("id:root", core.Point{Y: -40}, core.Modifiers{})
	if h.get() != 5 {
		t.Fatalf("wheel without focus stepped to %v", h.get())
	}
	app.Focus("id:input")
	app.Wheel("id:root", core.Point{Y: -40}, core.Modifiers{})
	if h.get() != 6 {
		t.Fatalf("wheel up: %v", h.get())
	}
	app.Wheel("id:root", core.Point{Y: 40}, core.Modifiers{})
	app.Wheel("id:root", core.Point{Y: 40}, core.Modifiers{})
	if h.get() != 4 {
		t.Fatalf("wheel down: %v", h.get())
	}
	if h.reasons[len(h.reasons)-1] != "wheel" {
		t.Fatalf("reasons %v", h.reasons)
	}
}

func TestWheelDeclinesToEnclosingScrollWhenUnfocused(t *testing.T) {
	var val *core.Signal[float64]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		val = core.NewSignal(cx, 5.0)
		return core.Scroll{
			TestID: "page",
			Style:  core.Style{Width: core.Pt(240), Height: core.Pt(120)},
			Children: []core.Node{
				core.View{
					Style: core.Style{Height: core.Pt(600)},
					Children: []core.Node{
						numberinput.Root{
							Min: 0, Max: 10, Wheel: true,
							Value: val.Get,
							OnValueChange: func(v float64, _ *primitive.Details) {
								val.Set(v)
							},
							View: core.View{TestID: "root", Style: core.Style{Height: core.Pt(40)}, Children: parts()},
						},
					},
				},
			},
		}
	}, contract.Desktop)

	// Unfocused: wheel passes through to the enclosing Scroll.
	app.Wheel("id:root", core.Point{Y: -40}, core.Modifiers{})
	if val.GetUntracked() != 5 {
		t.Fatalf("unfocused wheel stepped to %v", val.GetUntracked())
	}
	if y := app.Find("id:page").Offset.Y; y != 40 {
		t.Fatalf("enclosing scroll offset = %v, want 40", y)
	}

	// Focused: wheel steps the input and does not scroll the page.
	app.Focus("id:input")
	app.Wheel("id:root", core.Point{Y: -40}, core.Modifiers{})
	if val.GetUntracked() != 6 {
		t.Fatalf("focused wheel stepped to %v, want 6", val.GetUntracked())
	}
	if y := app.Find("id:page").Offset.Y; y != 40 {
		t.Fatalf("focused wheel moved enclosing scroll to %v", y)
	}

	// Focused touchpad gesture starting with a zero-delta GestureBegan still steps.
	app.TouchpadScroll("id:root", core.Point{}, core.Point{Y: -20}, core.Point{Y: -20})
	if val.GetUntracked() != 7 {
		t.Fatalf("focused touchpad scroll stepped to %v, want 7", val.GetUntracked())
	}
	if y := app.Find("id:page").Offset.Y; y != 40 {
		t.Fatalf("focused touchpad scroll moved enclosing scroll to %v", y)
	}
}

func TestButtonsRepeatAndDisableAtBounds(t *testing.T) {
	h := start(t, numberinput.Root{Min: 0, Max: 5, DefaultValue: 0})
	app := h.app
	if !app.Find("id:dec").Props.Disabled || app.Find("id:inc").Props.Disabled {
		t.Fatal("decrement should be disabled at Min, increment enabled")
	}
	app.Press("id:inc")
	if h.get() != 1 {
		t.Fatalf("press: %v", h.get())
	}
	app.PressDown("id:inc")
	if h.get() != 2 {
		t.Fatalf("press down steps once: %v", h.get())
	}
	app.Advance(500 * time.Millisecond)
	if h.get() <= 2 {
		t.Fatalf("holding should repeat: %v", h.get())
	}
	app.Advance(time.Second)
	if h.get() != 5 || !app.Find("id:inc").Props.Disabled {
		t.Fatalf("repeat should stop at Max: %v disabled=%v", h.get(), app.Find("id:inc").Props.Disabled)
	}
	if h.reasons[0] != "incrementPress" {
		t.Fatalf("reasons %v", h.reasons)
	}
	app.Press("id:dec")
	if h.get() != 4 {
		t.Fatalf("decrement: %v", h.get())
	}
}

func TestControlledValueRoundTripsThroughFormat(t *testing.T) {
	h := start(t, numberinput.Root{Min: 0, Max: 1, Step: 0.01, DefaultValue: 0.25,
		Format: &behavior.NumberFormat{Decimals: 0, Percent: true}})
	app := h.app
	if h.text() != "25%" {
		t.Fatalf("text %q", h.text())
	}
	app.Clear("id:input")
	app.Type("id:input", "40%")
	app.Submit("id:input")
	if h.get() != 0.4 || h.text() != "40%" {
		t.Fatalf("40%%: %v %q", h.get(), h.text())
	}
	app.Post(func() { h.value.Set(0.07) })
	app.Settle()
	if h.text() != "7%" {
		t.Fatalf("external value: %q", h.text())
	}
	// An off-grid value the app sets is shown as it is and left alone by a
	// focus round trip the user did not edit.
	app.Post(func() { h.value.Set(0.125) })
	app.Settle()
	app.Focus("id:input")
	app.Focus("id:other")
	if h.get() != 0.125 {
		t.Fatalf("an unedited commit changed %v", h.get())
	}
}

func TestCanceledChangeKeepsValue(t *testing.T) {
	var value float64
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return numberinput.Root{
			DefaultValue:  3,
			OnValueChange: func(v float64, d *primitive.Details) { d.Cancel() },
			View:          core.View{Label: "Count", Children: []core.Node{numberinput.Input{View: core.Input{TestID: "input"}}}},
		}
	}, contract.Desktop)
	app.Clear("id:input")
	app.Type("id:input", "9")
	app.Submit("id:input")
	if app.Find("id:input").Text != "3" || value != 0 {
		t.Fatalf("canceled commit shows %q", app.Find("id:input").Text)
	}
}

func TestSpinButtonPattern(t *testing.T) {
	h := start(t, numberinput.Root{Min: 0, Max: 100, Step: 5, DefaultValue: 20})
	contract.CheckPattern(t, h.app, contract.PatternSpinButton, contract.PatternOptions{
		Selector: "id:input", Next: "id:inc", Previous: "id:dec",
	})
	if h.get() != 95 {
		t.Fatalf("value after the pattern = %v, want 95", h.get())
	}
}

func TestAgent(t *testing.T) {
	h := start(t, numberinput.Root{Min: 0, Max: 100, Step: 5, DefaultValue: 20})
	app := h.app
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Quantity"},
		Components: []contract.ComponentCheck{{
			Ref:     "Quantity",
			Kind:    "numberinput",
			Actions: []string{"setValue", "clear", "increment", "decrement"},
			State:   map[string]any{"value": 20, "min": 0, "max": 100, "step": 5},
		}},
	})
	act := func(steps ...agent.Step) agent.ActResult {
		var res agent.ActResult
		app.Post(func() { res = h.bridge.Act(context.Background(), steps) })
		app.Settle()
		return res
	}
	if res := act(agent.Step{Ref: "Quantity", Action: "setValue", Args: []any{35}}); !res.OK || h.get() != 35 || h.text() != "35" {
		t.Fatalf("setValue: %+v %v %q", res, h.get(), h.text())
	}
	for _, bad := range []any{101, -5, 33, "40"} {
		if res := act(agent.Step{Ref: "Quantity", Action: "setValue", Args: []any{bad}}); res.OK {
			t.Fatalf("setValue %v should fail", bad)
		}
	}
	if h.get() != 35 {
		t.Fatalf("rejected setValue changed the value to %v", h.get())
	}
	if res := act(agent.Step{Ref: "Quantity", Action: "increment", Args: []any{2}}); !res.OK || h.get() != 45 {
		t.Fatalf("increment 2: %+v %v", res, h.get())
	}
	if res := act(agent.Step{Ref: "Quantity", Action: "decrement"}); !res.OK || h.get() != 40 {
		t.Fatalf("decrement: %+v %v", res, h.get())
	}
	if res := act(agent.Step{Ref: "Quantity", Action: "clear"}); !res.OK || !math.IsNaN(h.get()) {
		t.Fatalf("clear: %+v %v", res, h.get())
	}
	app.Post(func() {
		if v, ok := h.bridge.Snapshot()[0].State["value"]; !ok || v != nil {
			t.Errorf("empty value should read null, got %v", v)
		}
	})
	act(agent.Step{Ref: "Quantity", Action: "setValue", Args: []any{100}})
	if res := act(agent.Step{Ref: "Quantity", Action: "increment"}); res.OK {
		t.Fatal("increment at Max should fail")
	}
}

func TestFieldContext(t *testing.T) {
	var disabled *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		return field.Root{
			Label:       "Age",
			Description: "In years",
			Error:       "Too young",
			Invalid:     func() bool { return true },
			Required:    func() bool { return true },
			Disabled:    disabled.Get,
			View: core.View{Children: []core.Node{
				field.Label{View: core.View{TestID: "label"}},
				numberinput.Root{DefaultValue: 30, View: core.View{Children: parts()}},
			}},
		}
	}, contract.Desktop)
	in := app.Find("id:input")
	if in.Props.Label != "Age" || !in.Props.Invalid || in.Props.Disabled {
		t.Fatalf("input props %+v", in.Props)
	}
	app.Press("id:label")
	if !app.Find("id:input").Focused {
		t.Fatal("the field's label should focus the input")
	}
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if !app.Find("id:input").Props.Disabled || !app.Find("id:inc").Props.Disabled {
		t.Fatal("the field's disabled state should disable the parts")
	}
}

func TestWheelTouchpadEdgeCases(t *testing.T) {
	h := start(t, numberinput.Root{Min: 0, Max: 10, DefaultValue: 5, Wheel: true})
	app := h.app
	app.Focus("id:input")

	// Partial vertical touchpad delta (< wheelUnit=40) resets on GestureEnded
	// and does not accumulate into the next gesture.
	app.TouchpadScroll("id:root", core.Point{}, core.Point{Y: -30})
	if h.get() != 5 {
		t.Fatalf("partial touchpad scroll stepped to %v", h.get())
	}
	app.TouchpadScroll("id:root", core.Point{}, core.Point{Y: -30})
	if h.get() != 5 {
		t.Fatalf("accumulator leaked across touchpad gestures: %v", h.get())
	}

	// Horizontal-dominant touchpad swipe does not step the input.
	app.TouchpadScroll("id:root", core.Point{}, core.Point{X: 80, Y: -45})
	if h.get() != 5 {
		t.Fatalf("horizontal-dominant touchpad swipe stepped to %v", h.get())
	}

	// Vertical touchpad scroll within one gesture crosses wheelUnit and steps.
	app.TouchpadScroll("id:root", core.Point{}, core.Point{Y: -25}, core.Point{Y: -20})
	if h.get() != 6 {
		t.Fatalf("vertical touchpad scroll left %v, want 6", h.get())
	}

	// Horizontal-dominant mouse wheel declines to enclosing horizontal scroll.
	var val *core.Signal[float64]
	scrollApp := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		val = core.NewSignal(cx, 5.0)
		return core.Scroll{
			TestID:     "hpage",
			Horizontal: true,
			Style:      core.Style{Width: core.Pt(200), Height: core.Pt(100)},
			Children: []core.Node{
				core.View{
					Style: core.Style{Width: core.Pt(600), Height: core.Pt(100)},
					Children: []core.Node{
						numberinput.Root{
							Min:           0,
							Max:           10,
							Wheel:         true,
							Value:         val.Get,
							OnValueChange: func(v float64, _ *primitive.Details) { val.Set(v) },
							View:          core.View{TestID: "ni", Label: "Qty", Style: core.Style{Width: core.Pt(160), Height: core.Pt(40)}, Children: parts()},
						},
					},
				},
			},
		}
	}, contract.Desktop)
	scrollApp.Focus("id:input")
	scrollApp.Wheel("id:ni", core.Point{X: -40, Y: -10}, core.Modifiers{})
	if x := scrollApp.Find("id:hpage").Offset.X; x != 40 || val.GetUntracked() != 5 {
		t.Fatalf("horizontal wheel did not decline to enclosing horizontal scroll: x=%v val=%v", x, val.GetUntracked())
	}
}
