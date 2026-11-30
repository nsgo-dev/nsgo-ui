// Package numberinput is a headless numeric text field with stepper buttons.
//
// A Root holds the value, a float64 that is NaN while the field is empty,
// and registers a "numberinput" component with the active agent.Bridge. Its
// parts are the Input, a spin button the user types in, and optional
// Increment and Decrement buttons:
//
//	numberinput.Root{
//		Min: 0, Max: 100, Step: 5, DefaultValue: 20,
//		View: core.View{Label: "Quantity", Children: []core.Node{
//			numberinput.Decrement{View: core.View{Label: "Decrease", ...}},
//			numberinput.Input{},
//			numberinput.Increment{View: core.View{Label: "Increase", ...}},
//		}},
//	}
//
// The Input shows the value through behavior.NumberFormat and keeps the
// text the user types as a draft: an edit that could not become a number is
// refused, and the draft is parsed, clamped and snapped to the Step grid
// only when it is committed by Enter or as the Input loses focus. Text that
// does not parse goes back to the value, and an empty text commits NaN. A
// committed value is therefore always inside Min and Max and on the grid.
//
// While the Input has the focus, Up and Down step by Step, Shift with them
// and PageUp and PageDown by LargeStep, and Home and End go to a finite Min
// and Max. With Wheel set, the mouse wheel over the Root steps too, only
// while the Input has the focus. Holding an Increment or Decrement button
// repeats its step through behavior.Repeat; a button at its bound is
// disabled. Inside a field.Root the parts take the field's label,
// description, error and invalid, required and disabled states.
//
// Agents read "value" (null while empty) with "min", "max" and "step", and
// act with "setValue" (a number on the grid inside the bounds), "increment"
// and "decrement" (by an optional count of steps) and "clear".
package numberinput

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// wheelUnit is the touchpad scroll distance one step takes.
const wheelUnit = 40

var rootKey = core.NewKey[*root]("nsgo-ui/numberinput.root", nil)

// Root is a number input. Its View is the element holding the parts;
// View.Label names the input for agents and assistive technology (the
// enclosing field's label when empty) and View.Disabled disables every
// part.
type Root struct {
	View core.View
	// Value makes the value controlled; OnValueChange must store accepted
	// values. NaN is an empty field.
	Value func() float64
	// DefaultValue is the initial value when Value is nil; pass math.NaN()
	// to start empty.
	DefaultValue float64
	// OnValueChange runs before each change; Details.Cancel keeps the value.
	OnValueChange func(value float64, details *primitive.Details)
	// OnValueCommit reports the value once an interaction ends: after each
	// typed value is committed, each key or wheel step, and once as a held
	// Increment or Decrement button is released rather than for every
	// repeated step. It cannot cancel anything.
	OnValueCommit func(value float64, details *primitive.Details)
	// Controller, when set, reads and sets the value from outside.
	Controller *primitive.StateController[float64]
	// Name is what an enclosing form.Root submits the value under, nothing while it is empty,; empty
	// takes the enclosing field.Root's Name.
	Name string
	// ReadOnly makes the input read-only, its text still selectable, and
	// stops a person or an agent from changing the value; the steppers are
	// disabled.
	ReadOnly func() bool
	// Min and Max bound the value. Leaving both 0 leaves it unbounded, and
	// math.Inf or NaN opens one side.
	Min, Max float64
	// Step is the grid spacing and the arrow keys' step; 0 is 1. The grid
	// starts at a finite Min, else at 0.
	Step float64
	// LargeStep is the PageUp/PageDown and Shift+arrow step; 0 is 10 steps.
	LargeStep float64
	// Format formats and parses the text; nil shows the shortest form
	// that reads back as the value.
	Format *behavior.NumberFormat
	// Wheel steps the value on mouse wheel turns and touchpad scrolls over
	// the Root while the Input has the focus. It is off by default as the
	// Root then takes those turns from the scroll views around it.
	Wheel bool
}

type root struct {
	cx       *core.Scope
	comp     *primitive.Component
	state    *primitive.State[float64]
	rng      behavior.NumberRange
	stepSize float64
	format   behavior.NumberFormat
	labelled bool
	draft    *core.Signal[string]
	focused  *core.Signal[bool]
	inputRef *core.Ref
	wheel    float64
}

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("numberinput." + part + " must be rendered inside numberinput.Root")
	}
	return r
}

func sameNumber(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }

// Render implements core.Node.
func (n Root) Render(cx *core.Scope) core.Node {
	rng := behavior.NumberRange{Min: n.Min, Max: n.Max, Step: n.Step, LargeStep: n.LargeStep}
	if n.Min == 0 && n.Max == 0 {
		rng.Min, rng.Max = math.Inf(-1), math.Inf(1)
	}
	format := behavior.NumberFormat{Decimals: -1}
	if n.Format != nil {
		format = *n.Format
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "numberinput",
		Label:     n.View.Label,
		LabelFunc: n.View.LabelFunc,
		Ref:       primitive.RefOr(n.View.Ref),
		Disabled:  n.View.Disabled,
		ReadOnly:  n.ReadOnly,
	})
	r := &root{
		cx:       cx,
		comp:     comp,
		rng:      rng,
		stepSize: 1,
		format:   format,
		labelled: n.View.Label != "" || n.View.LabelFunc != nil,
		focused:  core.NewSignal(cx, false),
		inputRef: new(core.Ref),
		state: primitive.NewStateFunc(cx, primitive.StateOptions[float64]{
			Value:    n.Value,
			Default:  n.DefaultValue,
			Disabled: comp.Disabled,
			ReadOnly: comp.ReadOnly,
			OnChange: n.OnValueChange,
			OnCommit: n.OnValueCommit,
		}, sameNumber),
	}
	n.Controller.Attach(cx, r.state)
	primitive.RegisterState(comp, r.state, primitive.FormValue{
		Name:  n.Name,
		Flush: func() { r.commit(behavior.ReasonSubmit) },
		Focus: func() { r.inputRef.Focus() },
	})
	if n.Step > 0 && !math.IsInf(n.Step, 0) {
		r.stepSize = n.Step
	}
	r.draft = core.NewSignal(cx, r.text(r.state.Peek()))
	cx.Effect(func() {
		v := r.state.Get()
		cx.Untrack(func() { r.draft.Set(r.text(v)) })
	})
	rootKey.Provide(cx, r)
	r.register()

	v := n.View
	v.Ref = comp.Ref()
	if n.Wheel {
		v.OnWheel = primitive.Chain(r.onWheel, v.OnWheel)
	}
	v.Children = append(v.Children[:len(v.Children):len(v.Children)], r.keys())
	return comp.Root(v)
}

func (r *root) register() {
	primitive.ExposeAs(r.comp, "value", r.state, func(v float64) any {
		if math.IsNaN(v) {
			return nil
		}
		return v
	})
	r.comp.SetState(func() map[string]any {
		st := map[string]any{"step": r.stepSize}
		lo, hi := r.rng.Bounds()
		if !math.IsInf(lo, 0) {
			st["min"] = lo
		}
		if !math.IsInf(hi, 0) {
			st["max"] = r.rng.Snap(hi)
		}
		return st
	})
	r.comp.Action("setValue", func(args []any) (any, error) {
		v, err := primitive.ArgFloat(args, "setValue")
		if err != nil {
			return nil, err
		}
		if err := r.valid(v); err != nil {
			return nil, err
		}
		return v, r.apply(v, behavior.ReasonImperative)
	})
	r.comp.Action("clear", func([]any) (any, error) {
		return nil, r.apply(math.NaN(), behavior.ReasonImperative)
	})
	stepAction := func(name string, dir int) {
		r.comp.Action(name, func(args []any) (any, error) {
			count := 1
			if len(args) > 0 {
				f, err := primitive.ArgFloat(args, name)
				if err != nil {
					return nil, err
				}
				if f != math.Trunc(f) || f < 1 {
					return nil, fmt.Errorf("%s count must be a whole number of steps above 0", name)
				}
				count = int(f)
			}
			v := r.current()
			next := r.rng.StepBy(v, dir*count)
			if sameNumber(next, v) {
				return v, fmt.Errorf("%s %q is already at its %s", r.comp.Kind(), r.comp.Label(), map[int]string{1: "maximum", -1: "minimum"}[dir])
			}
			return next, r.apply(next, behavior.ReasonImperative)
		})
	}
	stepAction("increment", 1)
	stepAction("decrement", -1)
}

// valid reports why v cannot be committed: outside the bounds or off the grid.
func (r *root) valid(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("setValue requires a finite number; use clear to empty %q", r.comp.Label())
	}
	lo, hi := r.rng.Bounds()
	switch snapped := r.rng.Snap(v); {
	case v < lo:
		return fmt.Errorf("%v is below the minimum %v", v, lo)
	case v > r.rng.Snap(hi):
		return fmt.Errorf("%v is above the maximum %v", v, r.rng.Snap(hi))
	case snapped != v:
		return fmt.Errorf("%v is off the step grid; the nearest value is %v", v, snapped)
	}
	return nil
}

// apply requests v for reason and reports why it did not take.
func (r *root) apply(v float64, reason behavior.Reason) error {
	if r.state.Set(v, reason) || sameNumber(r.state.Peek(), v) {
		r.draft.Set(r.text(r.state.Peek()))
		return nil
	}
	if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
		return err
	}
	return primitive.ErrCanceled
}

func (r *root) text(v float64) string { return r.format.Format(v) }

// current is the number the draft holds, NaN for a draft without one such
// as "" or "-": what a step starts from.
func (r *root) current() float64 {
	if v, ok := r.format.Parse(r.draft.GetUntracked()); ok {
		return v
	}
	return math.NaN()
}

// typed takes text the user typed as the draft unless it cannot become a
// number; the Input then goes back to the draft.
func (r *root) typed(text string) {
	if !r.format.Partial(text) {
		return
	}
	if lo, _ := r.rng.Bounds(); lo >= 0 && strings.ContainsAny(text, "-−") {
		return
	}
	r.draft.Set(text)
}

// commit parses, clamps and snaps the draft and requests it for reason. The
// draft shows the value afterwards whether or not it changed; a draft the
// user did not edit leaves the value as it is.
func (r *root) commit(reason behavior.Reason) {
	text := r.draft.GetUntracked()
	if text == r.text(r.state.Peek()) {
		return
	}
	next := math.NaN()
	if strings.TrimSpace(text) != "" {
		v, ok := r.format.Parse(text)
		if !ok {
			r.draft.Set(r.text(r.state.Peek()))
			return
		}
		next = r.rng.Snap(v)
	}
	r.state.Set(next, reason)
	r.draft.Set(r.text(r.state.Peek()))
}

// step moves the value by steps (large ones when large) for reason and
// reports whether it moved.
func (r *root) step(steps int, large bool, reason behavior.Reason) bool {
	if core.Untracked(r.cx, r.comp.Disabled) || core.Untracked(r.cx, r.comp.ReadOnly) {
		return false
	}
	v := r.current()
	next := r.rng.StepBy(v, steps)
	if large {
		next = r.rng.LargeStepBy(v, steps)
	}
	return r.set(next, reason)
}

func (r *root) set(next float64, reason behavior.Reason) bool {
	before := r.state.Peek()
	r.state.Set(next, reason)
	r.draft.Set(r.text(r.state.Peek()))
	return !sameNumber(before, r.state.Peek())
}

// canStep reports whether a step in dir (1 up, -1 down) can move the value,
// tracked inside reactive computations.
func (r *root) canStep(dir int) bool {
	if r.comp.Disabled() || r.comp.ReadOnly() {
		return false
	}
	v := r.state.Get()
	if math.IsNaN(v) {
		return true
	}
	lo, hi := r.rng.Bounds()
	if dir > 0 {
		return v < r.rng.Snap(hi)
	}
	return v > lo
}

// keys binds the stepping keys while the Input has the focus.
func (r *root) keys() core.Node {
	return core.Show{
		When: func() bool { return r.focused.Get() && !r.comp.Disabled() },
		Then: func(cx *core.Scope) core.Node {
			bind := func(key string, fn func()) {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: true}, primitive.KeyHandler(cx, fn))
			}
			stepKey := func(key string, steps int, large bool) {
				bind(key, func() { r.step(steps, large, behavior.ReasonStepKey) })
			}
			stepKey("up", 1, false)
			stepKey("down", -1, false)
			stepKey("shift+up", 1, true)
			stepKey("shift+down", -1, true)
			stepKey("pageup", 1, true)
			stepKey("pagedown", -1, true)
			lo, hi := r.rng.Bounds()
			if !math.IsInf(lo, 0) {
				bind("home", func() { r.set(lo, behavior.ReasonStepKey) })
			}
			if !math.IsInf(hi, 0) {
				bind("end", func() { r.set(r.rng.Snap(hi), behavior.ReasonStepKey) })
			}
			return nil
		},
	}
}

// onWheel steps on wheel turns while the Input has the focus: a notch, or
// a touchpad's scroll of wheelUnit points, a step; up steps up.
func (r *root) onWheel(ev core.WheelEvent) {
	if !r.focused.GetUntracked() || ev.Modifiers.Control || ev.Modifiers.Platform {
		return
	}
	dy := float64(ev.Delta.Y)
	if math.Abs(float64(ev.Delta.X)) > math.Abs(dy) || dy == 0 {
		return
	}
	steps := 0
	if !ev.Touchpad {
		steps = 1
		if dy > 0 {
			steps = -1
		}
	} else {
		if ev.Phase == core.GestureBegan {
			r.wheel = 0
		}
		r.wheel -= dy
		steps = int(r.wheel / wheelUnit)
		r.wheel -= float64(steps) * wheelUnit
	}
	if steps != 0 {
		r.step(steps, ev.Modifiers.Shift, behavior.ReasonWheel)
	}
}

// Input is the text field: a spin button showing the value or the draft the
// user is typing. The Root owns its Value; OnChange, OnSubmit, OnFocus and
// OnBlur run after the Root's own handling.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	in := i.View
	r.inputRef = r.comp.Field().ClaimRef(cx, in.Ref)
	in.Ref = r.inputRef
	p := primitive.Part{
		Ref:      r.inputRef,
		Role:     core.RoleSpinButton,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnFocus:  func() { r.focused.Set(true) },
		OnBlur: func() {
			r.focused.Set(false)
			r.commit(behavior.ReasonBlur)
		},
	}
	if r.labelled || r.comp.Field() == nil {
		p.LabelFunc = r.comp.Label
	}
	in = r.comp.Field().Control(p).BindInput(in)
	in.Value = r.draft.Get
	in.OnChange = primitive.Chain(r.typed, in.OnChange)
	in, enter := primitive.BindEnterSubmit(cx, in)
	in.OnSubmit = primitive.Chain(func(string) {
		r.commit(behavior.ReasonKeyboard)
		enter.Submit()
	}, in.OnSubmit)
	if in.KeyboardType == core.KeyboardDefault && in.KeyboardTypeFunc == nil {
		in.KeyboardType = core.KeyboardDecimal
	}
	if in.AccessibilityValue == nil {
		in.AccessibilityValue = r.accessibilityValue
	}
	if in.AccessibilityActions == nil && in.AccessibilityActionsFunc == nil {
		in.AccessibilityActions = []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}}
	}
	in.OnAccessibilityAction = primitive.Chain(func(name string) {
		// Assistive technology steps the value with no key or pointer.
		agent.WithSource(cx, agent.SourceVirtual, func() {
			switch name {
			case core.ActionIncrement:
				r.step(1, false, behavior.ReasonIncrementPress)
			case core.ActionDecrement:
				r.step(-1, false, behavior.ReasonDecrementPress)
			}
		})
	}, in.OnAccessibilityAction)
	return in
}

func (r *root) accessibilityValue() core.AccessibilityValue {
	v := r.state.Get()
	av := core.AccessibilityValue{Text: r.text(v)}
	lo, hi := r.rng.Bounds()
	if !math.IsInf(lo, 0) && !math.IsInf(hi, 0) {
		av.Min, av.Max = float32(lo), float32(r.rng.Snap(hi))
		if math.IsNaN(v) {
			av.NoNow = true
		} else {
			av.Now = float32(v)
		}
	}
	return av
}

// Increment is a button stepping the value up; holding it repeats. It takes
// no keyboard focus, so the Input keeps it, and is disabled at Max. Name it
// with View.Label.
type Increment struct {
	View core.View
}

// Render implements core.Node.
func (b Increment) Render(cx *core.Scope) core.Node {
	return stepper(cx, use(cx, "Increment"), b.View, 1, behavior.ReasonIncrementPress)
}

// Decrement is a button stepping the value down; holding it repeats. It
// takes no keyboard focus and is disabled at Min. Name it with View.Label.
type Decrement struct {
	View core.View
}

// Render implements core.Node.
func (b Decrement) Render(cx *core.Scope) core.Node {
	return stepper(cx, use(cx, "Decrement"), b.View, -1, behavior.ReasonDecrementPress)
}

// stepper binds v as a button stepping by dir: a held press is one
// interaction, committed once as it ends.
func stepper(cx *core.Scope, r *root, v core.View, dir int, reason behavior.Reason) core.Node {
	rep := behavior.NewRepeat(cx, behavior.RepeatOptions{
		OnStep:   func() bool { return r.step(dir, false, reason) },
		Disabled: func() bool { return !r.canStep(dir) },
		OnStart:  r.state.Begin,
		OnStop:   func() { r.state.Commit(reason) },
	})
	return primitive.TrackInput(cx, rep.Bind(primitive.Part{Role: core.RoleButton, NoFocus: true}.Bind(v)))
}
