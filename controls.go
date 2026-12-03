// Package nsgoui provides agent-ready wrappers over NSGo's ui controls that
// register themselves automatically with the active agent.Bridge on their scope.
package nsgoui

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/button"
	"github.com/oneo-me/nsgo-ui/checkbox"
	"github.com/oneo-me/nsgo-ui/input"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/slider"
	switchctl "github.com/oneo-me/nsgo-ui/switch"
)

func is(fn func() bool) bool { return fn != nil && fn() }

// formValue registers a wrapper's value with its form and field: value is
// what it submits, and a reset asks for the value it had as it mounted
// through apply, for behavior.ReasonReset, unless it already holds it.
func formValue[T comparable](cx *core.Scope, ref *core.Ref, disabled func() bool, value func() T, apply func(T, behavior.Reason)) *primitive.FormControl {
	initial := core.Untracked(cx, value)
	return primitive.RegisterValue(cx, primitive.FormValue{
		Value:    func() any { return value() },
		Ref:      ref,
		Disabled: disabled,
		Reset: func() bool {
			if core.Untracked(cx, value) == initial {
				return false
			}
			apply(initial, behavior.ReasonReset)
			return true
		},
	})
}

// invalid adds a form control's shown validity to a wrapper's Invalid.
func invalid(fn func() bool, fc *primitive.FormControl) func() bool {
	if fc == nil {
		return fn
	}
	return primitive.Any(fn, fc.Invalid)
}

// Button wraps ui.Button, with the same fields, and registers a semantic
// "button" entry with "press". OnAction gives it an action that finishes
// later (primitive.AsyncAction): until it does the button is busy, ignores
// presses and stays focusable, screen readers hear PendingAnnouncement
// ("Loading") after about a second, and a failure leaves the "error" state
// agents read until the next press.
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
	AutoFocus     bool
	Flex          float32
	Size          ui.Size
	Style         core.Style
	Side          core.Points
	IconSize      core.Points
	Tint          func() core.Color
	TestID        string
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

func (b Button) ui() ui.Button {
	return ui.Button{Ref: b.Ref, LabelledBy: b.LabelledBy, Text: b.Text, TextFunc: b.TextFunc, TextStyle: b.TextStyle,
		Variant: b.Variant, Color: b.Color, Icon: b.Icon, Label: b.Label, LabelFunc: b.LabelFunc, Disabled: b.Disabled,
		Busy: b.Busy, BusyLabel: b.BusyLabel, BusyLabelFunc: b.BusyLabelFunc, AutoFocus: b.AutoFocus, Flex: b.Flex,
		Size: b.Size, Style: b.Style, Side: b.Side, IconSize: b.IconSize, Tint: b.Tint, TestID: b.TestID, OnPress: b.OnPress}
}

// Render implements core.Node: a button.Root rendered as the ui.Button.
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
			ub := b.ui()
			ub.Ref, ub.LabelledBy, ub.Disabled, ub.Busy = v.Ref, v.LabelledBy, v.Disabled, v.Busy
			if !labelled {
				ub.LabelFunc = v.LabelFunc
			}
			return uiButton{ui: ub, view: v}
		},
	}
}

func call(fn func() string) string {
	if fn == nil {
		return ""
	}
	return fn()
}

// uiButton renders the base.Button a ui.Button makes with the handlers,
// hooks and states of a button.Root's view.
type uiButton struct {
	ui   ui.Button
	view core.View
}

// Render implements core.Node.
func (u uiButton) Render(cx *core.Scope) core.Node {
	v := u.view
	u.ui.OnPress = func() {}
	bb, ok := u.ui.Render(cx).(base.Button)
	if !ok {
		panic("nsgoui.Button: ui.Button did not render a base.Button")
	}
	bb.OnPress, bb.OnPressDown, bb.OnPressUp, bb.OnLongPress = v.OnPress, v.OnPressDown, v.OnPressUp, v.OnLongPress
	bb.Hooks = primitive.Hooks(v)
	bb.Invalid = v.Invalid
	return primitive.Adopt(cx, bb, v)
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
		As: func(c core.Input) core.Node { return ui.Input(c) },
	}
}

// Switch wraps ui.Switch and registers a semantic "switch" entry: a
// switchctl.Root rendered as the ui.Switch.
type Switch ui.Switch

// Render implements core.Node.
func (s Switch) Render(cx *core.Scope) core.Node {
	us := ui.Switch(s)
	view := core.View{Ref: us.Ref, LabelledBy: us.LabelledBy, Label: us.Label, LabelFunc: us.LabelFunc,
		Disabled: us.Disabled, Invalid: us.Invalid, TestID: us.TestID}
	return switchctl.Root{
		View:    view,
		Checked: func() bool { return is(us.Checked) },
		OnCheckedChange: func(next bool, _ *primitive.Details) {
			if us.OnChange != nil {
				us.OnChange(next)
			}
		},
		As: func(v core.View) core.Node { return uiSwitch{ui: us, view: v} },
	}
}

// uiSwitch renders a ui.Switch with the states, hooks and press of a
// switchctl.Root's view.
type uiSwitch struct {
	ui   ui.Switch
	view core.View
}

// Render implements core.Node.
func (u uiSwitch) Render(cx *core.Scope) core.Node {
	v := u.view
	us := u.ui
	us.Ref, us.LabelledBy, us.Checked, us.Disabled, us.Invalid = v.Ref, v.LabelledBy, v.Checked, v.Disabled, v.Invalid
	if v.Label != "" || v.LabelFunc != nil {
		us.Label, us.LabelFunc = v.Label, v.LabelFunc
	}
	press := v.OnPress
	if us.Variant == ui.SwitchSystem {
		us.Variant = ui.SwitchDefault
		system := us
		system.OnChange = func(bool) {
			if press != nil {
				press(core.PressEvent{})
			}
		}
		system.Variant = ui.SwitchSystem
		return core.Show{When: func() bool { return core.SystemSwitchAvailable(cx) },
			Then: func(cx *core.Scope) core.Node { return system.Render(cx) },
			Else: func(cx *core.Scope) core.Node { return uiSwitch{ui: us, view: v} }}
	}
	us.OnChange = nil
	bs, ok := us.Render(cx).(base.Switch)
	if !ok {
		panic("nsgoui.Switch: ui.Switch did not render a base.Switch")
	}
	bs.Ref, bs.LabelledBy, bs.Hooks = v.Ref, v.LabelledBy, primitive.Hooks(v)
	bs.OnChange = nil
	bs.OnChangeEvent = func(_ bool, e core.PressEvent) {
		if press != nil {
			press(e)
		}
	}
	v.OnPress = nil
	return primitive.Adopt(cx, bs, v)
}

// Checkbox wraps ui.Checkbox and registers a semantic "checkbox" entry: a
// checkbox.Root rendered as the ui.Checkbox.
type Checkbox ui.Checkbox

// Render implements core.Node.
func (c Checkbox) Render(cx *core.Scope) core.Node {
	uc := ui.Checkbox(c)
	view := core.View{Ref: uc.Ref, LabelledBy: uc.LabelledBy, Disabled: uc.Disabled, Invalid: uc.Invalid,
		Hint: uc.Hint, HintFunc: uc.HintFunc, TestID: uc.TestID}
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
	var press core.PressEvent
	return checkbox.Root{
		View:          view,
		Checked:       func() bool { return is(uc.Checked) },
		Indeterminate: uc.Indeterminate,
		OnCheckedChange: func(next bool, _ *primitive.Details) {
			ev := press
			press = core.PressEvent{}
			switch {
			case uc.OnChangeEvent != nil:
				uc.OnChangeEvent(next, ev)
			case uc.OnChange != nil:
				uc.OnChange(next)
			}
		},
		As: func(v core.View) core.Node { return uiCheckbox{ui: uc, view: v, press: &press} },
	}
}

// uiCheckbox renders the base.Checkbox a ui.Checkbox makes with the states,
// hooks and press of a checkbox.Root's view.
type uiCheckbox struct {
	ui    ui.Checkbox
	view  core.View
	press *core.PressEvent
}

// Render implements core.Node.
func (u uiCheckbox) Render(cx *core.Scope) core.Node {
	v := u.view
	press := v.OnPress
	v.OnPress = nil
	uc := u.ui
	uc.OnChange, uc.OnChangeEvent = nil, nil
	bc, ok := uc.Render(cx).(base.Checkbox)
	if !ok {
		panic("nsgoui.Checkbox: ui.Checkbox did not render a base.Checkbox")
	}
	bc.Ref, bc.LabelledBy, bc.Hooks = v.Ref, v.LabelledBy, primitive.Hooks(v)
	bc.Invalid, bc.Checked, bc.Indeterminate, bc.Disabled = v.Invalid, v.Checked, v.Indeterminate, v.Disabled
	if v.Label != "" || v.LabelFunc != nil {
		bc.Label, bc.LabelFunc = v.Label, v.LabelFunc
	}
	bc.OnChange = nil
	bc.OnChangeEvent = func(_ bool, e core.PressEvent) {
		*u.press = e
		if press != nil {
			press(e)
		}
	}
	return primitive.Adopt(cx, bc, v)
}

// Select wraps ui.Select[T] and registers a semantic "select" entry.
type Select[T comparable] ui.Select[T]

// Render implements core.Node.
func (s Select[T]) Render(cx *core.Scope) core.Node {
	us := ui.Select[T](s)
	field := primitive.FieldOf(cx)
	us.Ref = field.ClaimRef(cx, us.Ref)
	options := func() []ui.Option[T] {
		if us.OptionsFunc != nil {
			return core.Untracked(cx, us.OptionsFunc)
		}
		return us.Options
	}
	optionLabel := func(o ui.Option[T]) string {
		if o.LabelFunc != nil {
			if l := o.LabelFunc(); l != "" {
				return l
			}
		}
		if o.Label != "" {
			return o.Label
		}
		return fmt.Sprint(o.Value)
	}
	label := func() string {
		if us.LabelFunc != nil {
			if l := us.LabelFunc(); l != "" {
				return l
			}
		}
		if us.Label != "" {
			return us.Label
		}
		if l := field.LabelText(); l != "" {
			return l
		}
		return us.Placeholder
	}
	if fn := field.LabelFallback(us.LabelledBy, us.Label != "" || us.LabelFunc != nil); fn != nil {
		us.LabelFunc = fn
	}
	us.LabelledBy = field.LabelledBy(us.LabelledBy, us.Label != "" || us.LabelFunc != nil)
	us.Disabled = field.AnyDisabled(us.Disabled)
	origOnChange := us.OnChange
	var refID string
	apply := func(next T, reason behavior.Reason) {
		var prev any
		if us.Value != nil {
			prev = core.Untracked(cx, us.Value)
		}
		if origOnChange != nil {
			origOnChange(next)
		}
		agent.EmitChange(cx, agent.ChangeEvent{
			Ref:    refID,
			Kind:   "select",
			Label:  label(),
			Key:    "value",
			Before: prev,
			After:  next,
			Reason: reason.String(),
			Source: primitive.NewDetails(cx, reason).Source,
		})
	}
	us.OnChange = func(v T) { apply(v, behavior.ReasonItemPress) }
	var fc *primitive.FormControl
	if us.Value != nil {
		fc = formValue(cx, us.Ref, us.Disabled, us.Value, apply)
	}
	us.Invalid = invalid(field.AnyInvalid(us.Invalid), fc)
	actions := map[string]agent.ActionFunc{
		"setValue": func(args []any) (any, error) {
			want, err := primitive.ArgString(args, "setValue")
			if err != nil {
				return nil, err
			}
			wantLower := strings.ToLower(strings.TrimSpace(want))
			for _, o := range options() {
				ol := optionLabel(o)
				valStr := fmt.Sprint(o.Value)
				if strings.EqualFold(valStr, wantLower) || strings.EqualFold(strings.TrimSpace(ol), wantLower) {
					if is(o.Disabled) {
						return nil, fmt.Errorf("option %q is disabled", ol)
					}
					apply(o.Value, behavior.ReasonImperative)
					return valStr, nil
				}
			}
			return nil, fmt.Errorf("unknown option %q", want)
		},
	}
	if us.OnClear != nil {
		actions["clear"] = func(_ []any) (any, error) {
			us.OnClear()
			return nil, nil
		}
	}
	refID = agent.Register(cx, agent.Entry{
		Kind:     "select",
		Ref:      us.Ref,
		Label:    label,
		Disabled: us.Disabled,
		Closed:   true,
		State: func() map[string]any {
			st := map[string]any{}
			if us.Value != nil {
				st["value"] = fmt.Sprint(core.Untracked(cx, us.Value))
			}
			return fc.State(field.State(st))
		},
		Items: func() []agent.Item {
			opts := options()
			out := make([]agent.Item, len(opts))
			for i, o := range opts {
				out[i] = agent.Item{
					Value:    fmt.Sprint(o.Value),
					Label:    optionLabel(o),
					Disabled: is(o.Disabled),
				}
			}
			return out
		},
		Actions: actions,
	})
	return us
}

// Slider wraps ui.Slider and registers a semantic "slider" entry: a
// slider.Root rendered as the ui.Slider. A range (High set) reports both
// values.
type Slider ui.Slider

// Render implements core.Node.
func (s Slider) Render(cx *core.Scope) core.Node {
	us := ui.Slider(s)
	ranged := us.High != nil
	read := func(fn func() float64, lo float64) float64 {
		if fn == nil {
			return lo
		}
		return fn()
	}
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
	value := func() []float64 {
		lo, _ := bounds()
		if ranged {
			return []float64{read(us.Value, lo), read(us.High, lo)}
		}
		return []float64{read(us.Value, lo)}
	}
	view := core.View{Ref: us.ThumbRef, LabelledBy: us.LabelledBy, Label: us.Label, LabelFunc: us.LabelFunc,
		Disabled: us.Disabled, Invalid: us.Invalid, TestID: us.TestID}
	root := slider.Root{
		View:    view,
		Value:   value,
		Min:     us.Min,
		Max:     us.Max,
		Step:    us.Step,
		MinFunc: us.MinFunc, MaxFunc: us.MaxFunc,
		StepFunc: func() float64 {
			if us.StepFunc != nil {
				return us.StepFunc()
			}
			return us.Step
		},
		OnValueChange: func(next []float64, _ *primitive.Details) {
			now := core.Untracked(cx, value)
			if len(next) > 0 && next[0] != now[0] && us.OnChange != nil {
				us.OnChange(next[0])
			}
			if ranged && len(next) > 1 && next[1] != now[1] && us.OnHighChange != nil {
				us.OnHighChange(next[1])
			}
		},
		As: func(b slider.Bound) core.Node { return uiSlider{ui: us, bound: b} },
	}
	return root
}

// uiSlider renders the base.Slider a ui.Slider makes from a slider.Root's
// Bound state: a drag's changes are one interaction, committed as it ends.
type uiSlider struct {
	ui    ui.Slider
	bound slider.Bound
}

// Render implements core.Node.
func (u uiSlider) Render(cx *core.Scope) core.Node {
	b, v, us := u.bound, u.bound.View, u.ui
	us.ThumbRef, us.LabelledBy, us.Disabled, us.Invalid = v.Ref, v.LabelledBy, v.Disabled, v.Invalid
	if v.Label != "" || v.LabelFunc != nil {
		us.Label, us.LabelFunc = v.Label, v.LabelFunc
	}
	ranged := us.High != nil
	us.Value = func() float64 { return b.Value()[0] }
	us.OnChange = func(x float64) { b.OnChange(0, x) }
	if ranged {
		us.High = func() float64 { return b.Value()[len(b.Value())-1] }
		us.OnHighChange = func(x float64) { b.OnChange(1, x) }
	}
	bs, ok := us.Render(cx).(base.Slider)
	if !ok {
		panic("nsgoui.Slider: ui.Slider did not render a base.Slider")
	}
	bs.Hooks = primitive.Hooks(v)
	bs.OnChangeEnd = func(base.SliderValue) { b.OnChangeEnd() }
	return bs
}
