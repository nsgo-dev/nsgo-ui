// Package nsgoui provides agent-ready wrappers over NSGo's ui controls that
// register themselves automatically with the active agent.Bridge on their scope.
package nsgoui

import (
	"cmp"
	"math"

	"github.com/nsgo-dev/nsgo-ui/pkg/button"
	"github.com/nsgo-dev/nsgo-ui/pkg/checkbox"
	"github.com/nsgo-dev/nsgo-ui/pkg/input"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/slider"
	switchctl "github.com/nsgo-dev/nsgo-ui/pkg/switch"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func is(fn func() bool) bool { return fn != nil && fn() }

// Button is ui.Button's look and fields on a button.Root, which registers
// a semantic "button" entry with "press". OnAction gives it an action that
// finishes later (primitive.AsyncAction): until it does the button is
// busy, ignores presses and stays focusable, screen readers hear
// PendingAnnouncement ("Loading") after about a second, and a failure
// leaves the "error" state agents read until the next press.
type Button struct {
	Ref        *core.Ref
	LabelledBy []*core.Ref
	Text       string
	TextFunc   func() string
	TextStyle  core.Style
	Variant    ui.ButtonVariant
	Color      func() core.Color
	Icon       func() *core.SVG
	Label      string
	LabelFunc  func() string
	Disabled   func() bool
	// Busy shows the button busy as ui.Button's does; it is busy while
	// OnAction runs too.
	Busy          func() bool
	BusyLabel     string
	BusyLabelFunc func() string
	// Shortcut is the keys that press the button, such as "mod+enter",
	// shown after its text as the platform writes them when a hardware
	// keyboard is connected. The app binds the keys.
	Shortcut  string
	AutoFocus bool
	Flex      float32
	Size      ui.Size
	Style     core.Style
	Side      core.Points
	IconSize  core.Points
	Tint      func() core.Color
	TestID    string
	// OnPress runs on each press the button takes, before OnAction.
	OnPress func()
	// OnAction is the button's action when it finishes later, for
	// ReasonTriggerPress.
	OnAction primitive.AsyncAction
	// PendingAnnouncement is said once OnAction has run for about a second;
	// "Loading" when empty, and nothing with NoPendingAnnouncement.
	PendingAnnouncement   string
	NoPendingAnnouncement bool
}

// Render implements core.Node: a button.Root in ui.Button's look.
func (b Button) Render(cx *core.Scope) core.Node {
	labelled := b.Label != "" || b.LabelFunc != nil || b.Text != "" || b.TextFunc != nil
	view := core.View{
		Ref:        b.Ref,
		LabelledBy: b.LabelledBy,
		Disabled:   b.Disabled,
		Busy:       b.Busy,
		TestID:     b.TestID,
	}
	if labelled {
		view.LabelFunc = func() string {
			for _, s := range []string{call(b.LabelFunc), b.Label, call(b.TextFunc), b.Text} {
				if s != "" {
					return s
				}
			}
			return ""
		}
	}
	if b.OnPress != nil {
		view.OnPress = func(core.PressEvent) { b.OnPress() }
	}
	return button.Root{
		View:                  view,
		OnAction:              b.OnAction,
		PendingAnnouncement:   b.PendingAnnouncement,
		NoPendingAnnouncement: b.NoPendingAnnouncement,
		As: func(v core.View) core.Node {
			// The look follows the button's busy state, OnAction's included.
			look := b
			look.Busy = v.Busy
			var face core.Node
			v.Style, v.StyleFunc, face = buttonLook(cx, look)
			v.Children = []core.Node{face}
			if v.Busy != nil && (b.BusyLabel != "" || b.BusyLabelFunc != nil) {
				resting, restingFunc := v.Label, v.LabelFunc
				v.Label, v.LabelFunc = "", func() string {
					if busy := cmp.Or(call(b.BusyLabelFunc), b.BusyLabel); v.Busy() && busy != "" {
						return busy
					}
					return cmp.Or(call(restingFunc), resting)
				}
			}
			if b.AutoFocus {
				ref, disabled := v.Ref, v.Disabled
				cx.Post(func() {
					if ref != nil && !is(disabled) {
						ref.Focus()
					}
				})
			}
			return primitive.Pressable(v)
		},
	}
}

func call(fn func() string) string {
	if fn == nil {
		return ""
	}
	return fn()
}

// Input wraps ui.Input and registers a semantic "input" entry with "setValue",
// "clear" and "submit". Masked inputs are marked Secret automatically.
type Input ui.Input

// Render implements core.Node: an input.Root rendered as the ui.Input.
func (in Input) Render(cx *core.Scope) core.Node {
	view := core.Input(in)
	onChange := view.OnChange
	view.OnChange = nil
	return input.Root{
		View:         view,
		Value:        in.Value,
		DefaultValue: in.DefaultValue,
		OnValueChange: func(v string, _ *primitive.Details) {
			if onChange != nil {
				onChange(v)
			}
		},
		As: func(c core.Input) core.Node { return inputLook(cx, c) },
	}
}

// Switch is ui.Switch's look and fields on a switchctl.Root, which
// registers a semantic "switch" entry. Where ui.AdaptOf's System takes the
// platform's controls, it renders the platform's switch.
type Switch ui.Switch

// Render implements core.Node.
func (s Switch) Render(cx *core.Scope) core.Node {
	us := ui.Switch(s)
	checked := func() bool { return is(us.Checked) }
	look := ui.NewSwitchLook(cx, checked, us.Size)
	// More to press on every side, without taking more room.
	view := core.View{Ref: us.Ref, LabelledBy: us.LabelledBy, Label: us.Label, LabelFunc: us.LabelFunc,
		Disabled: us.Disabled, Invalid: us.Invalid, TestID: us.TestID,
		Style: core.Style{Margin: core.All(-8), Padding: core.All(8)},
		Children: []core.Node{core.View{StyleFunc: look.Track, Children: []core.Node{
			switchctl.Thumb{View: core.View{StyleFunc: look.Thumb}},
		}}}}
	root := switchctl.Root{
		View:    view,
		Checked: checked,
		OnCheckedChange: func(next bool, _ *primitive.Details) {
			if us.OnChange != nil {
				us.OnChange(next)
			}
		},
	}
	if systemControls(cx) {
		root.As = func(v core.View) core.Node {
			press := v.OnPress
			return core.Show{When: func() bool { return core.SystemSwitchAvailable(cx) },
				Then: func(*core.Scope) core.Node {
					return core.SystemSwitch{Checked: v.Checked, Label: v.Label, LabelFunc: v.LabelFunc, TestID: v.TestID,
						Ref: v.Ref, LabelledBy: v.LabelledBy, Disabled: v.Disabled, Invalid: v.Invalid,
						Size: pick(us.Size, "", "small", "large"),
						OnChange: func(bool) {
							if press != nil {
								press(core.PressEvent{})
							}
						}}
				},
				Else: func(*core.Scope) core.Node { return switchctl.Base(cx, v) }}
		}
	}
	return root
}

// Checkbox is ui.Checkbox's look and fields on a checkbox.Root, which
// registers a semantic "checkbox" entry.
type Checkbox ui.Checkbox

// Render implements core.Node.
func (c Checkbox) Render(cx *core.Scope) core.Node {
	uc := ui.Checkbox(c)
	view := core.View{Ref: uc.Ref, LabelledBy: uc.LabelledBy, Disabled: uc.Disabled, Invalid: uc.Invalid,
		Hint: uc.Hint, HintFunc: uc.HintFunc, TestID: uc.TestID,
		Style:    selectionRow.Merge(core.Style{FocusVisible: ui.FocusRing(2)}).Merge(uc.Style),
		Children: append([]core.Node{checkboxBox(cx)}, selectionLabel(cx, uc.Text, uc.TextFunc, uc.Children)...)}
	if uc.Label != "" || uc.LabelFunc != nil || uc.Text != "" || uc.TextFunc != nil {
		view.LabelFunc = func() string {
			for _, s := range []string{call(uc.LabelFunc), uc.Label, call(uc.TextFunc), uc.Text} {
				if s != "" {
					return s
				}
			}
			return ""
		}
	}
	// press is the press under way, for OnChangeEvent.
	var press core.PressEvent
	return checkbox.Root{
		View:          view,
		Checked:       func() bool { return is(uc.Checked) },
		Indeterminate: uc.Indeterminate,
		OnCheckedChange: func(next bool, _ *primitive.Details) {
			switch {
			case uc.OnChangeEvent != nil:
				uc.OnChangeEvent(next, press)
			case uc.OnChange != nil:
				uc.OnChange(next)
			}
		},
		As: func(v core.View) core.Node {
			toggle := v.OnPress
			v.OnPress = func(e core.PressEvent) {
				press = e
				defer func() { press = core.PressEvent{} }()
				toggle(e)
			}
			return checkbox.Base(cx, v)
		},
	}
}

// Slider is ui.Slider's look and fields on a slider.Root, which registers
// a semantic "slider" entry. A range (High set) reports both values.
type Slider ui.Slider

// Render implements core.Node.
func (s Slider) Render(cx *core.Scope) core.Node {
	us := ui.Slider(s)
	ranged := us.High != nil
	// Axis is base.Axis, whose Horizontal is 0.
	vertical := us.Axis != 0
	bounds := func() (lo, hi float64) {
		lo, hi = us.Min, us.Max
		if us.MaxFunc == nil && !(hi > lo) {
			lo, hi = 0, 100
		}
		if us.MinFunc != nil {
			lo = us.MinFunc()
		}
		if us.MaxFunc != nil {
			hi = us.MaxFunc()
		}
		return lo, hi
	}
	step := func() float64 {
		if us.StepFunc != nil {
			return us.StepFunc()
		}
		return us.Step
	}
	read := func(fn func() float64) float64 {
		if fn == nil {
			lo, _ := bounds()
			return lo
		}
		return fn()
	}
	value := func() []float64 {
		if ranged {
			return []float64{read(us.Value), read(us.High)}
		}
		return []float64{read(us.Value)}
	}

	const height = sliderKnobH + 4
	box := core.Style{MinWidth: core.Pt(80)}
	control := core.Style{Height: core.Pct(100)}
	rail := core.Style{Position: core.Relative, Height: core.Pt(sliderTrack), Margin: core.Edges{Top: (height - sliderTrack) / 2, Left: sliderKnobW / 2, Right: sliderKnobW / 2}}
	knobW, knobH := sliderKnobW, sliderKnobH
	orientation := primitive.Horizontal
	if vertical {
		orientation = primitive.Vertical
		box = core.Style{MinHeight: core.Pt(80)}
		control = core.Style{FlexGrow: 1, Direction: core.Row}
		rail = core.Style{Position: core.Relative, Width: core.Pt(sliderTrack), Margin: core.Edges{Left: (height - sliderTrack) / 2, Top: sliderKnobW / 2, Bottom: sliderKnobW / 2}}
		knobW, knobH = sliderKnobH, sliderKnobW
	}
	rail.CornerRadius = sliderTrack / 2
	rail.Background = ui.ColorLine
	thumbStyle := core.Style{Width: core.Pt(knobW), Height: core.Pt(knobH), CornerRadius: sliderKnobH / 2,
		Background: ui.ColorKnob, BorderWidth: 1, BorderColor: core.ColorBorder, FocusVisible: ui.FocusRing(2),
		Active:     &core.Style{Transform: core.Transform{Scale: 1.3, TranslateXPercent: -50, TranslateYPercent: -50}, Shadows: []core.BoxShadow{ui.Shadow(0, 6, 14, -3, ui.Black(0.18))}},
		Transition: core.Transition{Duration: quick.Duration, Easing: core.EaseOut, Properties: core.TransitionTransform}}
	thumbLook := func() core.Style {
		return ui.FinOf(cx).Knob().Style()
	}
	thumb := func(i int, ref *core.Ref, suffix string, suffixFunc func() string, testID string) core.Node {
		v := core.View{Ref: ref, TestID: testID, Style: thumbStyle, StyleFunc: thumbLook}
		if ranged {
			v.LabelFunc = func() string {
				return cmp.Or(call(us.LabelFunc), us.Label) + " " + cmp.Or(call(suffixFunc), suffix)
			}
		} else if us.Label != "" || us.LabelFunc != nil {
			v.LabelFunc = func() string { return cmp.Or(call(us.LabelFunc), us.Label) }
		}
		return slider.Thumb{Index: i, View: v}
	}
	flipped := func() bool {
		if vertical {
			return !us.Inverted
		}
		return cx.Env().RTL() != us.Inverted
	}
	track := []core.Node{sliderMarks(bounds, step, vertical, flipped),
		slider.Indicator{View: core.View{Style: core.Style{CornerRadius: sliderTrack / 2, Background: ui.ColorAccentFill}}}}
	thumbID := func(suffix string) string {
		if us.TestID == "" {
			return ""
		}
		return us.TestID + suffix
	}
	if ranged {
		track = append(track,
			thumb(0, us.StartThumbRef, us.LowLabel, us.LowLabelFunc, thumbID("-low")),
			thumb(1, us.ThumbRef, us.HighLabel, us.HighLabelFunc, thumbID("-high")))
	} else {
		track = append(track, thumb(0, us.ThumbRef, "", nil, thumbID("-thumb")))
	}
	tall := func() core.Style {
		size := core.Points(height)
		if st := step(); st > 0 && !math.IsInf(st, 0) {
			size += 8
		}
		if vertical {
			return core.Style{Width: core.Pt(size)}.Merge(us.Style)
		}
		return core.Style{Height: core.Pt(size)}.Merge(us.Style)
	}
	view := core.View{LabelledBy: us.LabelledBy, Label: us.Label, LabelFunc: us.LabelFunc,
		Disabled: us.Disabled, Invalid: us.Invalid, TestID: us.TestID,
		Style:     box.Merge(core.Style{Disabled: ui.Dimmed()}).Merge(us.Style),
		StyleFunc: tall,
		Children: []core.Node{slider.Control{View: core.View{Style: control, Children: []core.Node{
			slider.Track{View: core.View{Style: rail, Children: track}},
		}}}}}
	root := slider.Root{
		View:        view,
		Value:       value,
		Min:         us.Min,
		Max:         us.Max,
		Step:        us.Step,
		MinFunc:     us.MinFunc,
		MaxFunc:     us.MaxFunc,
		StepFunc:    step,
		Orientation: orientation,
		Inverted:    us.Inverted,
		OnValueChange: func(next []float64, _ *primitive.Details) {
			now := core.Untracked(cx, value)
			if len(next) > 0 && next[0] != now[0] && us.OnChange != nil {
				us.OnChange(next[0])
			}
			if ranged && len(next) > 1 && next[1] != now[1] && us.OnHighChange != nil {
				us.OnHighChange(next[1])
			}
		},
	}
	if us.ValueText != nil {
		root.GetValueLabel = func(_ string, v float64, _ int) string { return us.ValueText(v) }
	}
	return root
}
