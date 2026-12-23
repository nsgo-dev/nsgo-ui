// Package numberinput is a headless numeric text field with stepper buttons
// and an optional scrub area.
//
// A Root holds the value, a float64 that is NaN while the field is empty,
// and registers a "numberinput" component with the active agent.Bridge. Its
// parts are the Input, a spin button the user types in, an optional Group
// wrapping the field and steppers, optional Increment and Decrement buttons,
// and optional ScrubArea and ScrubAreaCursor parts for dragging to adjust
// the value:
//
//	numberinput.Root{
//		Min: 0, Max: 100, Step: 5, SmallStep: 1, DefaultValue: 20,
//		View: core.View{Label: "Quantity", Children: []core.Node{
//			numberinput.ScrubArea{View: core.View{Children: []core.Node{
//				core.Text{Content: "Quantity"},
//				numberinput.ScrubAreaCursor{},
//			}}},
//			numberinput.Group{View: core.View{Children: []core.Node{
//				numberinput.Decrement{View: core.View{Label: "Decrease", ...}},
//				numberinput.Input{},
//				numberinput.Increment{View: core.View{Label: "Increase", ...}},
//			}}},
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
// While the Input has the focus, Up and Down step by Step, Alt with them by
// SmallStep, Shift with them and PageUp and PageDown by LargeStep, and Home
// and End go to a finite Min and Max. Holding an arrow key steps live and
// commits once when released. With Wheel set, the mouse wheel over the Root
// steps too, only while the Input has the focus. Holding an Increment or
// Decrement button repeats its step through behavior.Repeat; step buttons
// are out of the Tab order and carry the "at-bound" data state and disabled
// state when at their bound. Dragging a ScrubArea adjusts the value live
// through value/number.ScrubTo and commits once on release, or restores the
// starting value on Escape. Inside a field.Root the parts take the field's
// label, description, error and invalid, required and disabled states.
//
// Agents read "value" (null while empty) with "min", "max" and "step", and
// act with "setValue" (a number on the grid inside the bounds), "increment"
// and "decrement" (by an optional count of steps) and "clear".
package numberinput

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// wheelUnit is the touchpad scroll distance one step takes.
	wheelUnit = 40
	// DefaultScrubPixelsPerStep is the drag distance in points per step
	// when ScrubArea.PixelsPerStep is 0 or less.
	DefaultScrubPixelsPerStep = 2.0
	// keyCommitDelay is how long after the last held arrow step before the
	// interaction commits as released.
	keyCommitDelay = 150 * time.Millisecond
)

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
	// typed value is committed, each wheel step, once a held arrow key is
	// released, once a ScrubArea drag ends, and once a held Increment or
	// Decrement button is released rather than for every repeated step. It
	// cannot cancel anything.
	OnValueCommit func(value float64, details *primitive.Details)
	// Controller, when set, reads and sets the value from outside.
	Controller *primitive.StateController[float64]
	// Name is what an enclosing form.Root submits the value under, nothing
	// while it is empty; empty takes the enclosing field.Root's Name.
	Name string
	// ReadOnly makes the input read-only, its text still selectable, and
	// stops a person or an agent from changing the value; the steppers and
	// scrub area are disabled.
	ReadOnly func() bool
	// Min and Max bound the value. Leaving both 0 leaves it unbounded, and
	// math.Inf or NaN opens one side.
	Min, Max float64
	// Step is the grid spacing and the arrow keys' step; 0 is 1. The grid
	// starts at a finite Min, else at 0.
	Step float64
	// LargeStep is the PageUp/PageDown and Shift+arrow step; 0 is 10 steps.
	LargeStep float64
	// SmallStep is the Alt+arrow (and Alt+drag) step; 0 is Step.
	SmallStep float64
	// Format formats and parses the text; nil shows the shortest form
	// that reads back as the value.
	Format *behavior.NumberFormat
	// Wheel steps the value on mouse wheel turns and touchpad scrolls over
	// the Root while the Input has the focus. It is off by default as the
	// Root then takes those turns from the scroll views around it.
	Wheel bool
}

type root struct {
	cx          *core.Scope
	comp        *primitive.Component
	state       *primitive.State[float64]
	rng         number.Range
	stepSize    float64
	smallStep   float64
	largeStep   float64
	format      behavior.NumberFormat
	labelled    bool
	draft       *core.Signal[string]
	focused     *core.Signal[bool]
	composing   bool
	inputRef    *core.Ref
	wheel       float64
	wheelActive bool
	keyHolding  bool
	stopKeyWait func() bool
	scrubbing   *core.Signal[bool]
	scrubPos    *core.Signal[core.Point]
	scrubOrient *core.Signal[primitive.Orientation]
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
	lo, hi := n.Min, n.Max
	if n.Min == 0 && n.Max == 0 {
		lo, hi = math.Inf(-1), math.Inf(1)
	}
	step := 1.0
	if n.Step > 0 && !math.IsInf(n.Step, 0) {
		step = n.Step
	}
	rng := number.Range{
		Min:       lo,
		Max:       hi,
		Step:      step,
		LargeStep: n.LargeStep,
		SmallStep: n.SmallStep,
	}
	largeStep := 10 * step
	if n.LargeStep > 0 && !math.IsInf(n.LargeStep, 0) {
		largeStep = math.Max(step, n.LargeStep)
	}
	smallStep := step
	if n.SmallStep > 0 && !math.IsInf(n.SmallStep, 0) {
		smallStep = n.SmallStep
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
		cx:          cx,
		comp:        comp,
		rng:         rng,
		stepSize:    step,
		smallStep:   smallStep,
		largeStep:   largeStep,
		format:      format,
		labelled:    n.View.Label != "" || n.View.LabelFunc != nil,
		focused:     core.NewSignal(cx, false),
		inputRef:    new(core.Ref),
		scrubbing:   core.NewSignal(cx, false),
		scrubPos:    core.NewSignal(cx, core.Point{}),
		scrubOrient: core.NewSignal(cx, primitive.Horizontal),
	}
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[float64]{
		Value:    n.Value,
		Default:  n.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: func(v float64, d *primitive.Details) {
			if r.keyHolding && d.Reason != behavior.ReasonStepKey {
				r.flushKeyStep()
			}
			if n.OnValueChange != nil {
				n.OnValueChange(v, d)
			}
		},
		OnCommit: n.OnValueCommit,
	}, sameNumber)
	cx.Cleanup(r.cancelKeyWait)
	n.Controller.Attach(cx, r.state)
	primitive.RegisterState(comp, r.state, primitive.FormValue{
		Name:  n.Name,
		Flush: func() { r.commit(behavior.ReasonSubmit) },
		Focus: func() { r.inputRef.Focus() },
	})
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
		onWheel := v.OnWheel
		v.OnWheel = func(ev core.WheelEvent) bool {
			if r.onWheel(ev) {
				return true
			}
			return onWheel != nil && onWheel(ev)
		}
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
			st["max"] = r.rng.MaxOnGrid()
		}
		if core.Untracked(r.cx, r.scrubbing.Get) {
			st["scrubbing"] = true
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
			next := number.StepValue(v, dir*count, r.rng)
			if sameNumber(next, v) {
				return v, fmt.Errorf("%s %q is already at its %s", r.comp.Kind(), r.comp.Label(), map[int]string{1: "maximum", -1: "minimum"}[dir])
			}
			return next, r.apply(next, behavior.ReasonImperative)
		})
	}
	stepAction("increment", 1)
	stepAction("decrement", -1)
}

func (r *root) snap(v float64) float64 {
	if math.IsNaN(v) {
		v = 0
	}
	return number.ScrubTo(v, r.rng, number.ScrubOptions{NoSnap: true}).Value
}

func (r *root) fineRange() number.Range {
	rng := r.rng
	if r.smallStep < rng.Step {
		rng.Step = r.smallStep
	}
	return rng
}

// valid reports why v cannot be committed: outside the bounds or off the grid.
func (r *root) valid(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("setValue requires a finite number; use clear to empty %q", r.comp.Label())
	}
	lo, hi := r.rng.Bounds()
	maxOnGrid := r.rng.MaxOnGrid()
	fine := r.fineRange()
	snapped := number.ScrubTo(v, fine, number.ScrubOptions{NoSnap: true}).Value
	switch {
	case v < lo:
		return fmt.Errorf("%v is below the minimum %v", v, lo)
	case v > maxOnGrid && v > fine.MaxOnGrid():
		return fmt.Errorf("%v is above the maximum %v", v, maxOnGrid)
	case v > hi:
		return fmt.Errorf("%v is above the maximum %v", v, hi)
	case snapped != v:
		return fmt.Errorf("%v is off the step grid; the nearest value is %v", v, r.snap(v))
	}
	return nil
}

// apply requests v for reason and reports why it did not take.
func (r *root) apply(v float64, reason behavior.Reason) error {
	r.flushKeyStep()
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
	r.flushKeyStep()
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
		next = r.snap(v)
	}
	r.state.Set(next, reason)
	r.draft.Set(r.text(r.state.Peek()))
}

// stepMove applies m to the current value for reason and reports whether it moved.
func (r *root) stepMove(m number.Move, reason behavior.Reason) bool {
	if core.Untracked(r.cx, r.comp.Disabled) || core.Untracked(r.cx, r.comp.ReadOnly) {
		return false
	}
	v := r.current()
	next := number.StepBy(v, m, r.rng, number.StepOptions{})
	return r.set(next, reason)
}

// step moves the value by steps (large ones when large) for reason and
// reports whether it moved.
func (r *root) step(steps int, size number.Size, reason behavior.Reason) bool {
	return r.stepMove(number.Move{Steps: steps, Size: size}, reason)
}

func (r *root) set(next float64, reason behavior.Reason) bool {
	before := r.state.Peek()
	r.state.Set(next, reason)
	r.draft.Set(r.text(r.state.Peek()))
	return !sameNumber(before, r.state.Peek())
}

func (r *root) cancelKeyWait() {
	if r.stopKeyWait != nil {
		r.stopKeyWait()
		r.stopKeyWait = nil
	}
	r.keyHolding = false
}

// flushKeyStep finishes an in-progress held-arrow interaction, committing
// its final value once.
func (r *root) flushKeyStep() {
	if !r.keyHolding {
		return
	}
	r.cancelKeyWait()
	r.state.Commit(behavior.ReasonStepKey)
}

// holdKeyStep steps during a held arrow key and defers the commit until the
// key stops repeating (release) or another interaction starts.
func (r *root) holdKeyStep(ev core.KeyEvent) {
	m, ok := number.StepFromKey(ev, number.KeyOptions{Arrows: number.ArrowsVertical, Composing: r.composing})
	if !ok {
		return
	}
	if m.Bound != number.NoBound {
		lo, hi := r.rng.Bounds()
		if m.Bound == number.BoundMin && math.IsInf(lo, 0) || m.Bound == number.BoundMax && math.IsInf(hi, 0) {
			return
		}
		r.flushKeyStep()
		r.stepMove(m, behavior.ReasonStepKey)
		return
	}
	if !r.keyHolding {
		r.keyHolding = true
		r.state.Begin()
	}
	r.stepMove(m, behavior.ReasonStepKey)
	if r.stopKeyWait != nil {
		r.stopKeyWait()
	}
	r.cx.Run(func() {
		r.stopKeyWait = r.cx.AfterFunc(keyCommitDelay, r.flushKeyStep)
	})
}

// atBound reports whether the current value is at the bound in dir (1 max,
// -1 min), tracked inside reactive computations.
func (r *root) atBound(dir int) bool {
	v := r.state.Get()
	if math.IsNaN(v) {
		return false
	}
	lo, hi := r.rng.Bounds()
	if dir > 0 {
		return !math.IsInf(hi, 0) && v >= r.rng.MaxOnGrid()
	}
	return !math.IsInf(lo, 0) && v <= lo
}

// canStep reports whether a step in dir (1 up, -1 down) can move the value,
// tracked inside reactive computations.
func (r *root) canStep(dir int) bool {
	if r.comp.Disabled() || r.comp.ReadOnly() {
		return false
	}
	return !r.atBound(dir)
}

// keys binds the stepping keys while the Input has the focus.
func (r *root) keys() core.Node {
	return core.Show{
		When: func() bool { return r.focused.Get() && !r.comp.Disabled() },
		Then: func(cx *core.Scope) core.Node {
			bind := func(key string, ev core.KeyEvent) {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: true}, primitive.KeyHandler(cx, func() {
					r.holdKeyStep(ev)
				}))
			}
			bind("up", core.KeyEvent{Key: "up"})
			bind("down", core.KeyEvent{Key: "down"})
			bind("shift+up", core.KeyEvent{Key: "up", Modifiers: core.Modifiers{Shift: true}})
			bind("shift+down", core.KeyEvent{Key: "down", Modifiers: core.Modifiers{Shift: true}})
			bind("alt+up", core.KeyEvent{Key: "up", Modifiers: core.Modifiers{Alt: true}})
			bind("alt+down", core.KeyEvent{Key: "down", Modifiers: core.Modifiers{Alt: true}})
			bind("pageup", core.KeyEvent{Key: "pageup"})
			bind("pagedown", core.KeyEvent{Key: "pagedown"})
			lo, hi := r.rng.Bounds()
			if !math.IsInf(lo, 0) {
				bind("home", core.KeyEvent{Key: "home"})
			}
			if !math.IsInf(hi, 0) {
				bind("end", core.KeyEvent{Key: "end"})
			}
			return nil
		},
	}
}

// onWheel steps on wheel turns while the Input has the focus: a notch, or
// a touchpad's scroll of wheelUnit points, a step; up steps up.
func (r *root) onWheel(ev core.WheelEvent) bool {
	if !r.focused.GetUntracked() || r.comp.Disabled() || r.comp.ReadOnly() || ev.Modifiers.Control || ev.Modifiers.Platform {
		r.wheel = 0
		r.wheelActive = false
		return false
	}
	dx, dy := math.Abs(float64(ev.Delta.X)), math.Abs(float64(ev.Delta.Y))
	if ev.Touchpad {
		switch ev.Phase {
		case core.GestureBegan:
			r.wheel = 0
			r.wheelActive = false
			if dx == 0 && dy == 0 {
				r.wheelActive = true
				return true
			}
			if dx > dy {
				return false
			}
			r.wheelActive = true
		case core.GestureEnded, core.GestureCancelled:
			active := r.wheelActive
			r.wheel = 0
			r.wheelActive = false
			if dy == 0 || dx > dy {
				return active
			}
			r.stepWheel(ev)
			return true
		default:
			if dx > dy {
				r.wheelActive = false
				return false
			}
			if dy == 0 {
				return false
			}
			r.wheelActive = true
		}
	} else if dx > dy || dy == 0 {
		return false
	}
	r.stepWheel(ev)
	return true
}

func (r *root) stepWheel(ev core.WheelEvent) {
	dy := float64(ev.Delta.Y)
	steps := 0
	if !ev.Touchpad {
		steps = 1
		if dy > 0 {
			steps = -1
		}
	} else {
		r.wheel -= dy
		steps = int(r.wheel / wheelUnit)
		r.wheel -= float64(steps) * wheelUnit
	}
	if steps != 0 {
		r.flushKeyStep()
		size := number.SizeStep
		switch {
		case ev.Modifiers.Shift:
			size = number.SizeLarge
		case ev.Modifiers.Alt:
			size = number.SizeSmall
		}
		r.step(steps, size, behavior.ReasonWheel)
	}
}

// Group groups the Input and stepper buttons together with core.RoleGroup and
// exposes the root's focused, disabled, invalid, readonly and scrubbing states
// through PartStates.
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	r := use(cx, "Group")
	return primitive.Part{
		Role:     core.RoleGroup,
		Disabled: r.comp.Disabled,
		PartStates: func() core.PartStates {
			var st core.PartStates
			st.Focused = r.focused.Get()
			st.Disabled = r.comp.Disabled()
			if f := r.comp.Field(); f != nil {
				st.Invalid = f.IsInvalid()
			}
			if r.comp.ReadOnly() {
				st.Data = append(st.Data, "readonly")
			}
			if r.scrubbing.Get() {
				st.Data = append(st.Data, "scrubbing")
			}
			return st
		},
	}.Bind(g.View)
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
	in.OnCompositionChange = primitive.Chain(func(c core.Composition) {
		r.composing = c.Composing
	}, in.OnCompositionChange)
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
			r.flushKeyStep()
			switch name {
			case core.ActionIncrement:
				r.step(1, number.SizeStep, behavior.ReasonIncrementPress)
			case core.ActionDecrement:
				r.step(-1, number.SizeStep, behavior.ReasonDecrementPress)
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
		av.Min, av.Max = float32(lo), float32(r.rng.MaxOnGrid())
		if math.IsNaN(v) {
			av.NoNow = true
		} else {
			av.Now = float32(v)
		}
	}
	return av
}

// Increment is a button stepping the value up; holding it repeats. It takes
// no keyboard focus (out of the Tab order), carries the "at-bound" data
// state at Max, and is disabled at Max. Name it with View.Label.
type Increment struct {
	View core.View
}

// Render implements core.Node.
func (b Increment) Render(cx *core.Scope) core.Node {
	return stepper(cx, use(cx, "Increment"), b.View, 1, behavior.ReasonIncrementPress)
}

// Decrement is a button stepping the value down; holding it repeats. It
// takes no keyboard focus (out of the Tab order), carries the "at-bound"
// data state at Min, and is disabled at Min. Name it with View.Label.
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
		OnStep:   func() bool { return r.step(dir, number.SizeStep, reason) },
		Disabled: func() bool { return !r.canStep(dir) },
		OnStart: func() {
			r.flushKeyStep()
			r.state.Begin()
		},
		OnStop: func() { r.state.Commit(reason) },
	})
	bound := primitive.Part{
		Role:    core.RoleButton,
		NoFocus: true,
		PartStates: func() core.PartStates {
			var st core.PartStates
			if r.atBound(dir) {
				st.Disabled = true
				st.Data = append(st.Data, "at-bound")
			}
			return st
		},
	}.Bind(v)
	return primitive.TrackInput(cx, rep.Bind(bound))
}

// ScrubArea is a drag surface (often holding the input's label) that adjusts
// the value as the pointer drags along Orientation, one step per
// PixelsPerStep points. Holding Shift uses LargeStep and Alt uses SmallStep.
// The drag updates the value live and commits once on release; Escape cancels
// the drag and restores the starting value.
type ScrubArea struct {
	View core.View
	// Orientation is the drag direction: Horizontal (default) increases to
	// the right; Vertical increases upward.
	Orientation primitive.Orientation
	// PixelsPerStep is the drag distance in points per step;
	// DefaultScrubPixelsPerStep when 0 or less.
	PixelsPerStep float64
}

// Render implements core.Node.
func (s ScrubArea) Render(cx *core.Scope) core.Node {
	r := use(cx, "ScrubArea")
	pps := s.PixelsPerStep
	if pps <= 0 {
		pps = DefaultScrubPixelsPerStep
	}
	orient := s.Orientation
	var (
		startVal  float64
		hadStart  bool
		lastScrub number.Scrub
	)
	scrubRange := func() (number.Range, float64) {
		rng := r.rng
		step := r.stepSize
		switch {
		case core.Untracked(cx, func() bool { return core.KeyHeld(cx, "shift") }):
			step = r.largeStep
		case core.Untracked(cx, func() bool { return core.KeyHeld(cx, "alt") }):
			step = r.smallStep
			if step < rng.Step {
				rng.Step = step
			}
		}
		return rng, step
	}
	applyOffset := func(offset core.Point) {
		delta := float64(offset.X)
		if orient == primitive.Vertical {
			delta = -float64(offset.Y)
		}
		rng, step := scrubRange()
		target := startVal + (delta/pps)*step
		lastScrub = number.ScrubTo(target, rng, number.ScrubOptions{})
		r.set(lastScrub.Value, behavior.ReasonDrag)
	}
	drag := behavior.NewDrag(cx, behavior.DragOptions{
		Threshold: 1,
		Disabled:  primitive.Any(r.comp.Disabled, r.comp.ReadOnly),
		OnStart: func(ev behavior.DragEvent) {
			r.flushKeyStep()
			v := r.current()
			hadStart = !math.IsNaN(v)
			if math.IsNaN(v) {
				v = r.snap(0)
			}
			startVal = v
			lastScrub = number.Scrub{Value: startVal}
			r.state.Begin()
			r.scrubOrient.Set(orient)
			r.scrubPos.Set(ev.At)
			r.scrubbing.Set(true)
			if ev.Offset != (core.Point{}) {
				applyOffset(ev.Offset)
			}
		},
		OnMove: func(ev behavior.DragEvent) {
			r.scrubPos.Set(ev.At)
			applyOffset(ev.Offset)
		},
		OnEnd: func(ev behavior.DragEvent) {
			r.scrubPos.Set(ev.At)
			r.scrubbing.Set(false)
			if lastScrub.Snapped {
				r.set(lastScrub.Committed(), behavior.ReasonDrag)
			}
			r.state.Commit(behavior.ReasonDrag)
		},
		OnCancel: func(ev behavior.DragEvent) {
			r.scrubbing.Set(false)
			restore := startVal
			if !hadStart {
				restore = math.NaN()
			}
			r.set(restore, ev.Reason)
			r.state.Commit(ev.Reason)
		},
	})

	v := s.View
	if v.Style.Cursor == core.CursorAuto {
		if orient == primitive.Vertical {
			v.Style.Cursor = core.CursorRowResize
		} else {
			v.Style.Cursor = core.CursorColResize
		}
	}
	v = primitive.Part{
		Disabled: primitive.Any(r.comp.Disabled, r.comp.ReadOnly),
		NoFocus:  true,
		PartStates: func() core.PartStates {
			var st core.PartStates
			st.Disabled = r.comp.Disabled() || r.comp.ReadOnly()
			st.Data = append(st.Data, orient.String())
			if r.scrubbing.Get() {
				st.Data = append(st.Data, "scrubbing")
			}
			return st
		},
	}.Bind(v)
	v = primitive.TrackInput(cx, drag.Bind(v, "scrub"))
	v.Children = append(v.Children[:len(v.Children):len(v.Children)], drag.Keys())
	return v
}

// ScrubAreaCursor renders a custom cursor view while a ScrubArea drag is
// active, positioned at the pointer.
type ScrubAreaCursor struct {
	View core.View
}

// Render implements core.Node.
func (c ScrubAreaCursor) Render(cx *core.Scope) core.Node {
	r := use(cx, "ScrubAreaCursor")
	return core.Show{
		When: r.scrubbing.Get,
		Then: func(cx *core.Scope) core.Node {
			v := c.View
			v.AccessibilityElementsHidden = func() bool { return true }
			v.PointerEvents = core.PointerEventsNone
			baseStyle := v.Style
			baseStyleFunc := v.StyleFunc
			v.StyleFunc = func() core.Style {
				st := baseStyle
				if baseStyleFunc != nil {
					st = baseStyleFunc()
				}
				pos := r.scrubPos.Get()
				st.Position = core.Absolute
				st.Left = core.Pt(pos.X)
				st.Top = core.Pt(pos.Y)
				return st
			}
			v.PartStates = func() core.PartStates {
				return core.PartStates{
					Data: []string{"scrubbing", r.scrubOrient.Get().String()},
				}
			}
			return v
		},
	}
}
