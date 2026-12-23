package colorpicker_test

import (
	"context"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/colorpicker"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/color"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func approx(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func post(app *nsgotest.App, fn func()) {
	app.Post(fn)
	app.Settle()
}

func replace(app *nsgotest.App, sel, text string) {
	app.Clear(sel)
	app.Type(sel, text)
}

func TestColorPickerSpacesAndFormats(t *testing.T) {
	spaces := []struct {
		space color.Space
		fmt   colorpicker.Format
		want  string
	}{
		{color.HSV, colorpicker.FormatHex, "#ff0000"},
		{color.HSL, colorpicker.FormatHSL, "hsl(0 100% 50%)"},
		{color.SRGB, colorpicker.FormatRGB, "rgb(255 0 0)"},
		{color.OKLCH, colorpicker.FormatOKLCH, "oklch("},
	}
	for _, tc := range spaces {
		ctl := colorpicker.NewController()
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return colorpicker.Root{
				Space:        tc.space,
				Format:       tc.fmt,
				DefaultValue: color.New(color.SRGB, 1, 0, 0),
				Controller:   ctl,
				View: core.View{
					Label: "Accent",
					Children: []core.Node{
						colorpicker.Input{View: core.Input{TestID: "input"}},
					},
				},
			}
		}, contract.Desktop)

		got := app.Find("id:input").Text
		if tc.fmt == colorpicker.FormatOKLCH {
			if len(got) < len(tc.want) || got[:len(tc.want)] != tc.want {
				t.Errorf("space %s format %s: input=%q, want prefix %q", tc.space, tc.fmt, got, tc.want)
			}
		} else if got != tc.want {
			t.Errorf("space %s format %s: input=%q, want %q", tc.space, tc.fmt, got, tc.want)
		}
		if ctl.Formatted() != got {
			t.Errorf("space %s: Controller.Formatted()=%q != input=%q", tc.space, ctl.Formatted(), got)
		}
	}
}

func TestColorPickerGamutStates(t *testing.T) {
	ctl := colorpicker.NewController()
	var gamutSig *core.Signal[color.Space]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		gamutSig = core.NewSignal(cx, color.SRGB)
		return colorpicker.Root{
			Space:        color.OKLCH,
			GamutFunc:    gamutSig.Get,
			DefaultValue: color.New(color.DisplayP3, 1, 0, 0),
			Controller:   ctl,
			View: core.View{
				TestID: "root",
				Label:  "Wide color",
				Class:  "data-out-of-gamut:opacity-50",
				Children: []core.Node{
					colorpicker.Swatch{View: core.View{
						TestID: "swatch",
						Class:  "data-out-of-gamut:opacity-50",
						Style:  core.Style{Width: core.Pt(24), Height: core.Pt(24)},
					}},
					colorpicker.Input{View: core.Input{TestID: "input"}},
				},
			},
		}
	}, contract.Desktop)

	if !ctl.OutOfGamut() {
		t.Fatalf("Display P3 red should be out of sRGB gamut")
	}
	if op := app.Find("id:root").Style.Opacity; op != 0.5 {
		t.Errorf("root out-of-gamut opacity = %v, want 0.5", op)
	}
	if op := app.Find("id:swatch").Style.Opacity; op != 0.5 {
		t.Errorf("swatch out-of-gamut opacity = %v, want 0.5", op)
	}

	// Switching gamut to Display P3 brings P3 red back in gamut.
	post(app, func() { gamutSig.Set(color.DisplayP3) })
	if ctl.OutOfGamut() {
		t.Errorf("Display P3 red should be in Display P3 gamut")
	}
	if op := app.Find("id:root").Style.Opacity; op == 0.5 {
		t.Errorf("root should clear out-of-gamut under Display P3, opacity=%v", op)
	}

	// Switch back to sRGB and fit into gamut.
	post(app, func() { gamutSig.Set(color.SRGB) })
	if !ctl.OutOfGamut() {
		t.Fatalf("expected out-of-gamut after switching back to sRGB")
	}
	post(app, func() { ctl.FitGamut() })
	if ctl.OutOfGamut() {
		t.Errorf("FitGamut should map color into sRGB gamut")
	}
}

func TestColorPickerAreaPointerAndKeyboard(t *testing.T) {
	ctl := colorpicker.NewController()
	var changes []behavior.Reason
	var commits []behavior.Reason
	var sources []agent.ChangeSource

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return colorpicker.Root{
			Space:        color.HSV,
			DefaultValue: color.New(color.HSV, 210, 50, 50),
			Controller:   ctl,
			OnValueChange: func(_ color.Color, d *primitive.Details) {
				changes = append(changes, d.Reason)
				sources = append(sources, d.Source)
			},
			OnValueCommit: func(_ color.Color, d *primitive.Details) {
				commits = append(commits, d.Reason)
			},
			View: core.View{
				Label: "Picker",
				Children: []core.Node{
					colorpicker.Area{
						View: core.View{
							TestID: "area",
							Style:  core.Style{Width: core.Pt(100), Height: core.Pt(100)},
							Children: []core.Node{
								colorpicker.AreaThumb{View: core.View{TestID: "thumb", Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}}},
							},
						},
					},
				},
			},
		}
	}, contract.Desktop)

	// Keyboard stepping on AreaThumb.
	app.Focus("id:thumb")
	app.Key("right")
	if v := ctl.Value(); !approx(v.C[1], 51, 0.01) {
		t.Fatalf("Right on AreaThumb: S=%v, want 51", v.C[1])
	}
	if len(changes) == 0 || changes[len(changes)-1] != behavior.ReasonStepKey {
		t.Errorf("expected ReasonStepKey, got %v", changes)
	}
	if len(sources) == 0 || sources[len(sources)-1] != agent.SourceKeyboard {
		t.Errorf("expected SourceKeyboard, got %v", sources)
	}

	app.Key("shift+right")
	if v := ctl.Value(); !approx(v.C[1], 61, 0.01) {
		t.Errorf("Shift+Right on AreaThumb: S=%v, want 61", v.C[1])
	}
	app.Key("pageup")
	if v := ctl.Value(); !approx(v.C[2], 60, 0.01) {
		t.Errorf("PageUp on AreaThumb: V=%v, want 60", v.C[2])
	}
	app.Key("home")
	if v := ctl.Value(); !approx(v.C[1], 0, 0.01) {
		t.Errorf("Home on AreaThumb: S=%v, want 0", v.C[1])
	}
	// Hue must be preserved even when S reaches 0.
	if v := ctl.Value(); !approx(v.C[0], 210, 0.01) {
		t.Errorf("Hue lost at S=0: got %v, want 210", v.C[0])
	}
	app.Key("end")
	if v := ctl.Value(); !approx(v.C[1], 100, 0.01) {
		t.Errorf("End on AreaThumb: S=%v, want 100", v.C[1])
	}

	// Pointer press sets value and commits once.
	changes, commits = nil, nil
	app.PressAt("id:area", core.Point{X: 25, Y: 20})
	if v := ctl.Value(); !approx(v.C[1], 25, 1) || !approx(v.C[2], 80, 1) {
		t.Errorf("PressAt (25,20): S=%v V=%v, want 25, 80", v.C[1], v.C[2])
	}
	if len(commits) != 1 || commits[0] != behavior.ReasonTrackPress {
		t.Errorf("expected 1 trackPress commit, got %v", commits)
	}

	// Pointer drag reports intermediate changes and commits once at the end.
	changes, commits = nil, nil
	app.DragAt("id:area", core.Point{X: 20, Y: 80}, core.Point{X: 30, Y: -30}, core.Point{X: 60, Y: -60})
	if len(changes) < 2 {
		t.Errorf("expected multiple live changes during drag, got %d (%v)", len(changes), changes)
	}
	if len(commits) != 1 || commits[0] != behavior.ReasonDrag {
		t.Errorf("expected exactly 1 drag commit, got %v", commits)
	}
	if v := ctl.Value(); !approx(v.C[1], 80, 2) || !approx(v.C[2], 80, 2) {
		t.Errorf("after drag to (80,20): S=%v V=%v, want ~80, ~80", v.C[1], v.C[2])
	}
}

func TestColorPickerSliderContractAndKeys(t *testing.T) {
	ctl := colorpicker.NewController()
	var changes []behavior.Reason
	var commits []behavior.Reason

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return colorpicker.Root{
			Space:        color.HSV,
			DefaultValue: color.New(color.HSV, 100, 80, 90),
			Controller:   ctl,
			OnValueChange: func(_ color.Color, d *primitive.Details) {
				changes = append(changes, d.Reason)
			},
			OnValueCommit: func(_ color.Color, d *primitive.Details) {
				commits = append(commits, d.Reason)
			},
			View: core.View{
				Label: "Picker",
				Children: []core.Node{
					colorpicker.Slider{
						Channel:     colorpicker.ChannelHue,
						Orientation: colorpicker.Horizontal,
						View: core.View{
							TestID: "hue-track",
							Style:  core.Style{Width: core.Pt(180), Height: core.Pt(16)},
							Children: []core.Node{
								colorpicker.SliderThumb{View: core.View{TestID: "hue-thumb", Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}}},
							},
						},
					},
					colorpicker.Slider{
						Channel:     colorpicker.ChannelAlpha,
						Orientation: colorpicker.Vertical,
						View: core.View{
							TestID: "alpha-track",
							Style:  core.Style{Width: core.Pt(16), Height: core.Pt(100)},
							Children: []core.Node{
								colorpicker.SliderThumb{View: core.View{TestID: "alpha-thumb", Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}}},
							},
						},
					},
				},
			},
		}
	}, contract.Desktop)

	// Verify both horizontal and vertical sliders with contract.PatternSlider.
	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{
		Selector: "id:hue-thumb",
	})
	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{
		Selector:    "id:alpha-thumb",
		ForwardKey:  "up",
		BackwardKey: "down",
	})
	// Verify RTL mirroring on the horizontal slider.
	contract.CheckRTL(t, app, contract.PatternOptions{
		Selector: "id:hue-thumb",
	})

	// Verify Hue: arrow=1, Shift=10, Page=36 (1/10 of 360), Home=0, End=360.
	app.Focus("id:hue-thumb")
	app.Key("home")
	if v := ctl.Value(); !approx(v.C[0], 0, 0.01) {
		t.Fatalf("Home on hue slider: got %v, want 0", v.C[0])
	}
	app.Key("right")
	if v := ctl.Value(); !approx(v.C[0], 1, 0.01) {
		t.Errorf("Right on hue slider: got %v, want 1", v.C[0])
	}
	app.Key("shift+right")
	if v := ctl.Value(); !approx(v.C[0], 11, 0.01) {
		t.Errorf("Shift+Right on hue slider: got %v, want 11", v.C[0])
	}
	app.Key("pageup")
	if v := ctl.Value(); !approx(v.C[0], 47, 0.01) {
		t.Errorf("PageUp on hue slider: got %v, want 47 (11+36)", v.C[0])
	}
	app.Key("pagedown")
	if v := ctl.Value(); !approx(v.C[0], 11, 0.01) {
		t.Errorf("PageDown on hue slider: got %v, want 11", v.C[0])
	}
	app.Key("end")
	if v := ctl.Value(); !approx(v.C[0], 360, 0.01) {
		t.Errorf("End on hue slider: got %v, want 360", v.C[0])
	}

	// Pointer drag on hue track reports intermediate changes and commits once.
	changes, commits = nil, nil
	app.DragAt("id:hue-track", core.Point{X: 18, Y: 8}, core.Point{X: 36, Y: 0}, core.Point{X: 72, Y: 0})
	if len(changes) < 2 {
		t.Errorf("expected multiple drag changes, got %v", changes)
	}
	if len(commits) != 1 || commits[0] != behavior.ReasonDrag {
		t.Errorf("expected 1 drag commit, got %v", commits)
	}
	if v := ctl.Value(); !approx(v.C[0], 180, 4) {
		t.Errorf("after drag to midpoint: hue=%v, want ~180", v.C[0])
	}
}

func TestColorPickerInputAndChannelInputEscapeRevert(t *testing.T) {
	ctl := colorpicker.NewController()
	var commits int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return colorpicker.Root{
			Space:        color.SRGB,
			Format:       colorpicker.FormatHex,
			DefaultValue: color.New(color.SRGB, 0, 0.5, 1),
			Controller:   ctl,
			OnValueCommit: func(_ color.Color, _ *primitive.Details) {
				commits++
			},
			View: core.View{
				Label: "Brand color",
				Children: []core.Node{
					colorpicker.Input{View: core.Input{TestID: "hex-input"}},
					colorpicker.ChannelInput{Channel: colorpicker.ChannelRed, View: core.Input{TestID: "red-input"}},
					colorpicker.ChannelInput{Channel: colorpicker.ChannelAlpha, View: core.Input{TestID: "alpha-input"}},
				},
			},
		}
	}, contract.Desktop)

	origHex := app.Find("id:hex-input").Text
	if origHex != "#0080ff" {
		t.Fatalf("initial hex = %q, want #0080ff", origHex)
	}

	// Typing draft and pressing Escape reverts text without committing.
	app.Focus("id:hex-input")
	replace(app, "id:hex-input", "#123456")
	app.Key("escape")
	if got := app.Find("id:hex-input").Text; got != origHex {
		t.Errorf("Escape in Input left %q, want reverted %q", got, origHex)
	}
	if commits != 0 {
		t.Errorf("Escape should not commit, got %d commits", commits)
	}

	// Submitting valid CSS color commits and updates value.
	replace(app, "id:hex-input", "#ff8800")
	app.Submit("id:hex-input")
	if got := ctl.Formatted(); got != "#ff8800" {
		t.Errorf("after submit: got %q, want #ff8800", got)
	}
	if commits != 1 {
		t.Errorf("expected 1 commit after submit, got %d", commits)
	}

	// Invalid text reverts on submit.
	replace(app, "id:hex-input", "not-a-color")
	app.Submit("id:hex-input")
	if got := app.Find("id:hex-input").Text; got != "#ff8800" {
		t.Errorf("invalid text should revert to #ff8800, got %q", got)
	}

	// ChannelInput Escape reverts draft text.
	app.Focus("id:red-input")
	replace(app, "id:red-input", "12")
	app.Key("escape")
	if got := app.Find("id:red-input").Text; got != "255" {
		t.Errorf("Escape in ChannelInput left %q, want 255", got)
	}

	// ChannelInput SpinButton contract check.
	contract.CheckPattern(t, app, contract.PatternSpinButton, contract.PatternOptions{
		Selector: "id:red-input",
	})

	// Alpha ChannelInput parses percentage text.
	app.Focus("id:alpha-input")
	replace(app, "id:alpha-input", "50%")
	app.Submit("id:alpha-input")
	if a := ctl.Value().Alpha; !approx(a, 0.5, 0.01) {
		t.Errorf("Alpha after typing 50%%: got %v, want 0.5", a)
	}
}

func TestColorPickerEyeDropper(t *testing.T) {
	ctl := colorpicker.NewController()
	var lastReason behavior.Reason
	var commits int

	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, ScreenColor: false}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return colorpicker.Root{
			Space:        color.SRGB,
			Format:       colorpicker.FormatHex,
			DefaultValue: color.New(color.SRGB, 0, 0, 0),
			Controller:   ctl,
			OnValueCommit: func(_ color.Color, d *primitive.Details) {
				lastReason = d.Reason
				commits++
			},
			View: core.View{
				Label: "Picker",
				Children: []core.Node{
					colorpicker.EyeDropper{View: core.View{
						TestID: "dropper",
						Class:  "data-unsupported:opacity-50",
						Style:  core.Style{Width: core.Pt(32), Height: core.Pt(32)},
					}},
				},
			},
		}
	}, nsgotest.Environment(env))

	// Disabled when CanPickScreenColor is false.
	if app.Enabled("id:dropper") {
		t.Fatalf("EyeDropper must be disabled when CanPickScreenColor is false")
	}
	if op := app.Find("id:dropper").Style.Opacity; op != 0.5 {
		t.Errorf("EyeDropper unsupported opacity = %v, want 0.5", op)
	}

	// Enable CanPickScreenColor and pick a color.
	env.ScreenColor = true
	app.SetEnvironment(env)
	if !app.Enabled("id:dropper") {
		t.Fatalf("EyeDropper must be enabled when CanPickScreenColor is true")
	}
	app.PickScreenColor = func() (core.Color, bool) {
		return core.RGB(0x11aa22), true
	}
	app.Press("id:dropper")
	if got := ctl.Formatted(); got != "#11aa22" {
		t.Errorf("EyeDropper picked %q, want #11aa22", got)
	}
	if lastReason != colorpicker.ReasonEyeDropper {
		t.Errorf("EyeDropper reason = %v, want %v", lastReason, colorpicker.ReasonEyeDropper)
	}
	if commits != 1 {
		t.Errorf("expected 1 commit from EyeDropper, got %d", commits)
	}

	// Cancelling screen pick leaves color unchanged.
	app.PickScreenColor = func() (core.Color, bool) {
		return 0, false
	}
	app.Press("id:dropper")
	if got := ctl.Formatted(); got != "#11aa22" {
		t.Errorf("cancelled EyeDropper changed color to %q", got)
	}
	if commits != 1 {
		t.Errorf("cancelled EyeDropper should not commit, got %d", commits)
	}
}

func TestColorPickerSwatchesListboxAndRTL(t *testing.T) {
	ctl := colorpicker.NewController()
	red := color.New(color.SRGB, 1, 0, 0)
	green := color.New(color.SRGB, 0, 1, 0)
	blue := color.New(color.SRGB, 0, 0, 1)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return colorpicker.Root{
			Space:        color.SRGB,
			Format:       colorpicker.FormatHex,
			DefaultValue: red,
			Controller:   ctl,
			View: core.View{
				Label: "Palette",
				Children: []core.Node{
					colorpicker.Swatches{
						Orientation: colorpicker.Horizontal,
						View: core.View{
							TestID: "swatches",
							Style:  core.Style{Direction: core.Row, Gap: 8},
							Children: []core.Node{
								colorpicker.SwatchItem{Value: red, View: core.View{TestID: "sw-red", Label: "Red", Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}}},
								colorpicker.SwatchItem{Value: green, View: core.View{TestID: "sw-green", Label: "Green", Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}}},
								colorpicker.SwatchItem{Value: blue, View: core.View{TestID: "sw-blue", Label: "Blue", Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}}},
							},
						},
					},
				},
			},
		}
	}, contract.Desktop)

	contract.CheckPattern(t, app, contract.PatternListbox, contract.PatternOptions{
		Selector:    "id:swatches",
		Items:       []string{"id:sw-red", "id:sw-green", "id:sw-blue"},
		ForwardKey:  "right",
		BackwardKey: "left",
	})
	contract.CheckRTL(t, app, contract.PatternOptions{
		Selector: "id:swatches",
		Items:    []string{"id:sw-red", "id:sw-green", "id:sw-blue"},
	})

	app.Press("id:sw-blue")
	if got := ctl.Formatted(); got != "#0000ff" {
		t.Errorf("pressing blue swatch set %q, want #0000ff", got)
	}
	if !app.Find("id:sw-blue").Props.Selected {
		t.Errorf("blue swatch should be Selected")
	}
}

func TestColorPickerControlledCancelReadOnlyAndForm(t *testing.T) {
	var submitted primitive.FormValues
	var formCtl *form.Controller
	var valSig *core.Signal[color.Color]
	var roSig *core.Signal[bool]
	cancelNext := false

	formCtl = form.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		valSig = core.NewSignal(cx, color.New(color.SRGB, 0, 0, 1))
		roSig = core.NewSignal(cx, false)
		return form.Root{
			Controller: formCtl,
			OnSubmit: func(values primitive.FormValues, _ *primitive.Details) {
				submitted = values
			},
			View: core.View{
				Label: "Theme",
				Children: []core.Node{
					field.Root{
						Name:  "accent",
						Label: "Accent",
						View: core.View{
							Children: []core.Node{
								colorpicker.Root{
									Space:    color.SRGB,
									Format:   colorpicker.FormatHex,
									Value:    valSig.Get,
									ReadOnly: roSig.Get,
									OnValueChange: func(next color.Color, d *primitive.Details) {
										if cancelNext {
											d.Cancel()
											return
										}
										valSig.Set(next)
									},
									View: core.View{
										Children: []core.Node{
											colorpicker.Input{View: core.Input{TestID: "accent-input"}},
										},
									},
								},
							},
						},
					},
				},
			},
		}
	}, contract.Desktop)

	// Cancel rejects controlled update.
	cancelNext = true
	app.Focus("id:accent-input")
	replace(app, "id:accent-input", "#ff0000")
	app.Submit("id:accent-input")
	if got := app.Find("id:accent-input").Text; got != "#0000ff" {
		t.Errorf("canceled change should keep #0000ff, got %q", got)
	}

	// Allow controlled update and submit form.
	cancelNext = false
	replace(app, "id:accent-input", "#00ff00")
	post(app, func() { formCtl.Submit() })
	if got := submitted.String("accent"); got != "#00ff00" {
		t.Errorf("form submitted %q, want #00ff00 (flushed draft)", got)
	}

	// ReadOnly marks the input readonly and blocks edits.
	post(app, func() { roSig.Set(true) })
	if !app.Find("id:accent-input").Input.Readonly {
		t.Errorf("ReadOnly should mark accent-input readonly")
	}

	// Form reset restores initial color even while read-only.
	post(app, func() { formCtl.Reset() })
	if got := app.Find("id:accent-input").Text; got != "#0000ff" {
		t.Errorf("form reset should restore #0000ff, got %q", got)
	}
}

func TestColorPickerAgentReady(t *testing.T) {
	var bridge *agent.Bridge
	var lastSource agent.ChangeSource

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return colorpicker.Root{
			Space:        color.OKLCH,
			Format:       colorpicker.FormatHex,
			Gamut:        color.SRGB,
			DefaultValue: color.New(color.SRGB, 0.2, 0.4, 0.8),
			OnValueChange: func(_ color.Color, d *primitive.Details) {
				lastSource = d.Source
			},
			View: core.View{
				Label: "Primary color",
				Children: []core.Node{
					colorpicker.Input{View: core.Input{TestID: "agent-input"}},
				},
			},
		}
	}, contract.Desktop)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Primary color"},
		Components: []contract.ComponentCheck{{
			Ref:     "Primary color",
			Kind:    "colorpicker",
			Actions: []string{"setValue", "setChannel", "fitGamut"},
			State: map[string]any{
				"value":      "#3366cc",
				"space":      "oklch",
				"gamut":      "srgb",
				"outOfGamut": false,
			},
		}},
	})

	// Agent sets an out-of-gamut Display P3 color, then fits gamut.
	var res agent.ActResult
	post(app, func() {
		res = bridge.Act(context.Background(), []agent.Step{{
			Ref:    "Primary color",
			Action: "setValue",
			Args:   []any{"color(display-p3 1 0 0)"},
		}})
	})
	if !res.OK {
		t.Fatalf("setValue failed: %+v", res)
	}
	if lastSource != agent.SourceAgent {
		t.Errorf("agent setValue source = %v, want SourceAgent", lastSource)
	}
	snap := bridge.Snapshot()
	if len(snap) == 0 || snap[0].State["outOfGamut"] != true {
		t.Errorf("expected outOfGamut=true after P3 red, got %+v", snap)
	}

	post(app, func() {
		res = bridge.Act(context.Background(), []agent.Step{{
			Ref:    "Primary color",
			Action: "fitGamut",
		}})
	})
	if !res.OK {
		t.Fatalf("fitGamut failed: %+v", res)
	}
	snap = bridge.Snapshot()
	if len(snap) == 0 || snap[0].State["outOfGamut"] != false {
		t.Errorf("expected outOfGamut=false after fitGamut, got %+v", snap)
	}

	post(app, func() {
		res = bridge.Act(context.Background(), []agent.Step{{
			Ref:    "Primary color",
			Action: "setChannel",
			Args:   []any{"alpha", 0.5},
		}})
	})
	if !res.OK {
		t.Fatalf("setChannel failed: %+v", res)
	}
	if got := app.Find("id:agent-input").Text; len(got) != 9 || got[len(got)-2:] != "80" {
		t.Errorf("after setChannel alpha 0.5: hex=%q, want #......80", got)
	}
}

func TestColorPickerDynamicSpaceDisabledAndReadOnlyAgent(t *testing.T) {
	var bridge *agent.Bridge
	var spaceSig *core.Signal[color.Space]
	var fmtSig *core.Signal[colorpicker.Format]
	var disSig *core.Signal[bool]
	var roSig *core.Signal[bool]
	ctl := colorpicker.NewController()

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		spaceSig = core.NewSignal(cx, color.HSV)
		fmtSig = core.NewSignal(cx, colorpicker.FormatHSV)
		disSig = core.NewSignal(cx, false)
		roSig = core.NewSignal(cx, false)
		return colorpicker.Root{
			SpaceFunc:    spaceSig.Get,
			FormatFunc:   fmtSig.Get,
			DefaultValue: color.New(color.HSV, 180, 50, 80),
			ReadOnly:     roSig.Get,
			Controller:   ctl,
			View: core.View{
				Label:    "Dynamic color",
				Disabled: disSig.Get,
				Children: []core.Node{
					colorpicker.Area{View: core.View{
						TestID: "dyn-area",
						Style:  core.Style{Width: core.Pt(100), Height: core.Pt(100)},
						Children: []core.Node{
							colorpicker.AreaThumb{View: core.View{TestID: "dyn-thumb", Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}}},
						},
					}},
					colorpicker.Input{View: core.Input{TestID: "dyn-input"}},
				},
			},
		}
	}, contract.Desktop)

	// Switch space and format reactively to OKLCH.
	post(app, func() {
		spaceSig.Set(color.OKLCH)
		fmtSig.Set(colorpicker.FormatOKLCH)
	})
	if got := app.Find("id:dyn-input").Text; len(got) < 6 || got[:6] != "oklch(" {
		t.Errorf("after switching to OKLCH: input=%q, want oklch(...)", got)
	}

	// ReadOnly blocks agent actions.
	post(app, func() { roSig.Set(true) })
	var res agent.ActResult
	post(app, func() {
		res = bridge.Act(context.Background(), []agent.Step{{
			Ref:    "Dynamic color",
			Action: "setValue",
			Args:   []any{"#ff0000"},
		}})
	})
	if res.OK {
		t.Errorf("ReadOnly should reject agent setValue")
	}

	// Disabled disables thumb and input.
	post(app, func() {
		roSig.Set(false)
		disSig.Set(true)
	})
	if app.Enabled("id:dyn-thumb") {
		t.Errorf("AreaThumb should be disabled when Root is disabled")
	}
	if app.Enabled("id:dyn-input") {
		t.Errorf("Input should be disabled when Root is disabled")
	}
}

func TestFromCoreColorDeferredAndResolved(t *testing.T) {
	if got := colorpicker.FromCoreColor(core.ColorAccent); got != (color.Color{}) {
		t.Fatalf("FromCoreColor(core.ColorAccent) = %+v, want zero color.Color", got)
	}

	var resolved core.Color
	var converted color.Color
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		resolved = cx.ResolveColor(core.ColorAccent)
		converted = colorpicker.FromCoreColor(resolved)
		return core.View{}
	}, contract.Desktop)

	if !converted.Space.Valid() || converted.Space != color.SRGB {
		t.Fatalf("FromCoreColor(resolved) = %+v, want valid SRGB color", converted)
	}
	r, g, b, a := resolved.Components()
	if !approx(converted.C[0], r, 1e-6) || !approx(converted.C[1], g, 1e-6) || !approx(converted.C[2], b, 1e-6) || !approx(converted.Alpha, a, 1e-6) {
		t.Fatalf("FromCoreColor(resolved) = %+v, want RGBA (%v, %v, %v, %v)", converted, r, g, b, a)
	}
}
