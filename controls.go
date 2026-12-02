// Package nsgoui provides agent-ready wrappers over NSGo's ui controls that
// register themselves automatically with the active agent.Bridge on their scope.
package nsgoui

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/button"
	"github.com/oneo-me/nsgo-ui/input"
	"github.com/oneo-me/nsgo-ui/primitive"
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

// Switch wraps ui.Switch and registers a semantic "switch" entry.
type Switch ui.Switch

// Render implements core.Node.
func (s Switch) Render(cx *core.Scope) core.Node {
	us := ui.Switch(s)
	field := primitive.FieldOf(cx)
	us.Ref = field.ClaimRef(cx, us.Ref)
	label := func() string {
		if us.LabelFunc != nil {
			if l := us.LabelFunc(); l != "" {
				return l
			}
		}
		if us.Label != "" {
			return us.Label
		}
		return field.LabelText()
	}
	if fn := field.LabelFallback(us.LabelledBy, us.Label != "" || us.LabelFunc != nil); fn != nil {
		us.LabelFunc = fn
	}
	us.LabelledBy = field.LabelledBy(us.LabelledBy, us.Label != "" || us.LabelFunc != nil)
	us.Disabled = field.AnyDisabled(us.Disabled)
	origOnChange := us.OnChange
	var refID string
	apply := func(next bool, reason behavior.Reason) {
		prev := is(us.Checked)
		if origOnChange != nil {
			origOnChange(next)
		}
		agent.EmitChange(cx, agent.ChangeEvent{
			Ref:    refID,
			Kind:   "switch",
			Label:  label(),
			Key:    "checked",
			Before: prev,
			After:  next,
			Reason: reason.String(),
			Source: primitive.NewDetails(cx, reason).Source,
		})
	}
	us.OnChange = func(v bool) { apply(v, behavior.ReasonTriggerPress) }
	fc := formValue(cx, us.Ref, us.Disabled, func() bool { return is(us.Checked) }, apply)
	us.Invalid = invalid(field.AnyInvalid(us.Invalid), fc)
	refID = agent.Register(cx, agent.Entry{
		Kind:     "switch",
		Ref:      us.Ref,
		Label:    label,
		Disabled: us.Disabled,
		State: func() map[string]any {
			return fc.State(field.State(map[string]any{"checked": is(us.Checked)}))
		},
		Actions: map[string]agent.ActionFunc{
			"setChecked": func(args []any) (any, error) {
				next, err := primitive.ArgBool(args, "setChecked")
				if err != nil {
					return nil, err
				}
				apply(next, behavior.ReasonImperative)
				return next, nil
			},
			"toggle": func(_ []any) (any, error) {
				next := !is(us.Checked)
				apply(next, behavior.ReasonImperative)
				return next, nil
			},
		},
	})
	return us
}

// Checkbox wraps ui.Checkbox and registers a semantic "checkbox" entry.
type Checkbox ui.Checkbox

// Render implements core.Node.
func (c Checkbox) Render(cx *core.Scope) core.Node {
	uc := ui.Checkbox(c)
	field := primitive.FieldOf(cx)
	uc.Ref = field.ClaimRef(cx, uc.Ref)
	label := func() string {
		if uc.LabelFunc != nil {
			if l := uc.LabelFunc(); l != "" {
				return l
			}
		}
		if uc.Label != "" {
			return uc.Label
		}
		if uc.TextFunc != nil {
			if l := uc.TextFunc(); l != "" {
				return l
			}
		}
		if uc.Text != "" {
			return uc.Text
		}
		return field.LabelText()
	}
	if fn := field.LabelFallback(uc.LabelledBy, uc.Label != "" || uc.LabelFunc != nil || uc.Text != "" || uc.TextFunc != nil); fn != nil {
		uc.LabelFunc = fn
	}
	uc.LabelledBy = field.LabelledBy(uc.LabelledBy, uc.Label != "" || uc.LabelFunc != nil || uc.Text != "" || uc.TextFunc != nil)
	uc.Disabled = field.AnyDisabled(uc.Disabled)
	origOnChange := uc.OnChange
	var refID string
	apply := func(next bool, reason behavior.Reason) {
		prev := is(uc.Checked)
		if origOnChange != nil {
			origOnChange(next)
		}
		agent.EmitChange(cx, agent.ChangeEvent{
			Ref:    refID,
			Kind:   "checkbox",
			Label:  label(),
			Key:    "checked",
			Before: prev,
			After:  next,
			Reason: reason.String(),
			Source: primitive.NewDetails(cx, reason).Source,
		})
	}
	uc.OnChange = func(v bool) { apply(v, behavior.ReasonTriggerPress) }
	fc := formValue(cx, uc.Ref, uc.Disabled, func() bool { return is(uc.Checked) }, apply)
	uc.Invalid = invalid(field.AnyInvalid(uc.Invalid), fc)
	refID = agent.Register(cx, agent.Entry{
		Kind:     "checkbox",
		Ref:      uc.Ref,
		Label:    label,
		Disabled: uc.Disabled,
		State: func() map[string]any {
			return fc.State(field.State(map[string]any{"checked": is(uc.Checked)}))
		},
		Actions: map[string]agent.ActionFunc{
			"setChecked": func(args []any) (any, error) {
				next, err := primitive.ArgBool(args, "setChecked")
				if err != nil {
					return nil, err
				}
				apply(next, behavior.ReasonImperative)
				return next, nil
			},
			"toggle": func(_ []any) (any, error) {
				next := !is(uc.Checked)
				apply(next, behavior.ReasonImperative)
				return next, nil
			},
		},
	})
	return uc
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

// Slider wraps ui.Slider and registers a semantic "slider" entry.
type Slider ui.Slider

// Render implements core.Node.
func (s Slider) Render(cx *core.Scope) core.Node {
	us := ui.Slider(s)
	field := primitive.FieldOf(cx)
	us.ThumbRef = field.ClaimRef(cx, us.ThumbRef)
	bounds := func() (lo, hi, step float64) {
		lo, hi, step = us.Min, us.Max, us.Step
		if us.MinFunc != nil {
			lo = core.Untracked(cx, us.MinFunc)
		}
		if us.MaxFunc != nil {
			hi = core.Untracked(cx, us.MaxFunc)
		}
		if us.StepFunc != nil {
			step = core.Untracked(cx, us.StepFunc)
		}
		if hi <= lo {
			lo, hi = 0, 100
		}
		if step <= 0 {
			step = 1
		}
		return lo, hi, step
	}
	clamp := func(v float64) float64 {
		lo, hi, step := bounds()
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		if step > 0 {
			v = lo + math.Round((v-lo)/step)*step
			if v > hi {
				v = hi
			}
		}
		return v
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
		return field.LabelText()
	}
	if fn := field.LabelFallback(us.LabelledBy, us.Label != "" || us.LabelFunc != nil); fn != nil {
		us.LabelFunc = fn
	}
	us.LabelledBy = field.LabelledBy(us.LabelledBy, us.Label != "" || us.LabelFunc != nil)
	us.Disabled = field.AnyDisabled(us.Disabled)
	origOnChange := us.OnChange
	var refID string
	apply := func(next float64, reason behavior.Reason) {
		var prev float64
		if us.Value != nil {
			prev = core.Untracked(cx, us.Value)
		}
		next = clamp(next)
		if origOnChange != nil {
			origOnChange(next)
		}
		agent.EmitChange(cx, agent.ChangeEvent{
			Ref:    refID,
			Kind:   "slider",
			Label:  label(),
			Key:    "value",
			Before: prev,
			After:  next,
			Reason: reason.String(),
			Source: primitive.NewDetails(cx, reason).Source,
		})
	}
	us.OnChange = func(v float64) { apply(v, behavior.ReasonDrag) }
	var fc *primitive.FormControl
	if us.Value != nil {
		fc = formValue(cx, us.ThumbRef, us.Disabled, us.Value, apply)
	}
	us.Invalid = invalid(field.AnyInvalid(us.Invalid), fc)
	refID = agent.Register(cx, agent.Entry{
		Kind:     "slider",
		Ref:      us.ThumbRef,
		Label:    label,
		Disabled: us.Disabled,
		State: func() map[string]any {
			lo, hi, step := bounds()
			var cur float64
			if us.Value != nil {
				cur = core.Untracked(cx, us.Value)
			}
			return fc.State(field.State(map[string]any{"value": cur, "min": lo, "max": hi, "step": step}))
		},
		Actions: map[string]agent.ActionFunc{
			"setValue": func(args []any) (any, error) {
				v, err := primitive.ArgFloat(args, "setValue")
				if err != nil {
					return nil, err
				}
				apply(v, behavior.ReasonImperative)
				return clamp(v), nil
			},
			"increment": func(_ []any) (any, error) {
				_, _, step := bounds()
				var cur float64
				if us.Value != nil {
					cur = core.Untracked(cx, us.Value)
				}
				next := clamp(cur + step)
				apply(next, behavior.ReasonImperative)
				return next, nil
			},
			"decrement": func(_ []any) (any, error) {
				_, _, step := bounds()
				var cur float64
				if us.Value != nil {
					cur = core.Untracked(cx, us.Value)
				}
				next := clamp(cur - step)
				apply(next, behavior.ReasonImperative)
				return next, nil
			},
		},
	})
	return us
}
