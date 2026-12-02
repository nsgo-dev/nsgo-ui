// Package slider is a headless, unstyled slider with one or several thumbs
// along a track.
//
//	slider.Root{View: core.View{Label: "Price"}, DefaultValue: []float64{20, 80}, MinStepsBetweenThumbs: 5, Children: ...}
//	  slider.Value{View: core.View{...}}
//	  slider.Control{View: core.View{...}}
//	    slider.Track{View: core.View{...}}
//	      slider.Indicator{View: core.View{...}}
//	      slider.Thumb{Index: 0, View: core.View{...}}
//	      slider.Thumb{Index: 1, View: core.View{...}}
//
// The value is a list of numbers, one per Thumb, from Min to Max on the
// Step grid; a Thumb never passes its neighbors, and with
// MinStepsBetweenThumbs stays that many steps from them. Each Thumb is a
// Tab stop of RoleAdjustable: the arrow keys move it a Step (Left and
// Right mirrored in RTL), Shift with them and Page Up / Page Down a
// LargeStep, Alt a small one, Home and End to the lowest and highest value
// its neighbors leave it. Pressing the Control moves the nearest thumb
// there and focuses it, and dragging moves it on; a drag reports each
// change for behavior.ReasonDrag and OnValueCommit once, as it ends.
// Vertical sliders have Min at the bottom.
//
// Format and Locale write the values, as value/number.FormatNumber does,
// for assistive technology, agents and the Value part; GetValueLabel
// replaces the text. Inside a form.Root the slider submits each value under
// Name.
//
// Thumbs and the Indicator place themselves on the track (absolute
// positions in percent of the Track, which should be positioned); their
// own StyleFunc wins. The views inside Root read the Indicator's start and
// size along the track as the "slider-indicator-start" and
// "slider-indicator-size" variables, and the views inside a Thumb its
// position as "slider-thumb-position", all in percent from Min
// (primitive.Var). Every part shows its slot (slider, slider-value,
// slider-control, slider-track, slider-indicator, slider-thumb),
// "orientation", "disabled", "readonly" and "dragging"; a Thumb shows
// "dragging" while it is the one dragged.
//
// Root registers a "slider" component with the active agent.Bridge
// exposing "value" (a number with one thumb, a list with several), "min",
// "max" and "step", with the "setValue", "increment" and "decrement"
// actions, the last two taking an optional thumb index.
package slider

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/number"
)

// Root owns the values of the slider's thumbs. View.Label names it for
// agents and its thumbs for assistive technology (the enclosing field's
// label when empty); View.Disabled disables it.
type Root struct {
	View core.View
	// Value makes the values controlled; OnValueChange must store them.
	Value func() []float64
	// DefaultValue is the initial values when Value is nil; one thumb at
	// Min when empty.
	DefaultValue []float64
	// OnValueChange runs before each change, with every thumb's value;
	// Details.Cancel keeps the current ones.
	OnValueChange func(value []float64, details *primitive.Details)
	// OnValueCommit reports the values once an interaction ends: after
	// each key, press or agent action, and once at the end of a drag.
	OnValueCommit func(value []float64, details *primitive.Details)
	// Controller, when set, reads and sets the values from outside.
	Controller *primitive.StateController[[]float64]
	// Min and Max bound the values; 0 and 100 when Max is not above Min.
	Min, Max float64
	// Step is the grid the values land on and the arrow keys' step; 1 when
	// 0 or less.
	Step float64
	// MinFunc, MaxFunc and StepFunc follow changing bounds and steps, over
	// Min, Max and Step; with MaxFunc the bounds may be equal.
	MinFunc, MaxFunc, StepFunc func() float64
	// LargeStep is the Shift+Arrow and Page Up / Page Down step; 10 steps
	// when 0 or less.
	LargeStep float64
	// MinStepsBetweenThumbs keeps the thumbs that many steps apart.
	MinStepsBetweenThumbs int
	// Orientation is the track's direction.
	Orientation primitive.Orientation
	// Format and Locale write a value as value/number.FormatNumber does;
	// Locale "" is locale-neutral.
	Format number.FormatOptions
	Locale string
	// GetValueLabel replaces the text of thumb index's value for assistive
	// technology, agents and the Value part, receiving the formatted value.
	GetValueLabel func(formatted string, value float64, index int) string
	// Name is what an enclosing form.Root submits the values under, one
	// entry each; empty takes the enclosing field.Root's Name.
	Name string
	// ReadOnly keeps the thumbs focusable but stops a person or an agent
	// from moving them.
	ReadOnly func() bool
	// As, when set, renders the slider from its Bound state instead of the
	// root view and its parts, such as a styled slider made from one.
	As func(b Bound) core.Node
}

// Bound is a slider's state for Root.As to render.
type Bound struct {
	// View is the root view with the slider's name, Ref, states and
	// disabled and invalid states.
	View core.View
	// Value returns the thumbs' values; Min, Max and Step the range.
	Value          func() []float64
	Min, Max, Step func() float64
	// OnChange moves thumb index to value as a person drags it or presses
	// a key, for behavior.ReasonDrag; OnChangeEnd ends that interaction,
	// committing its values once.
	OnChange    func(index int, value float64)
	OnChangeEnd func()
}

type rootCtx struct {
	cx    *core.Scope
	comp  *primitive.Component
	state *primitive.State[[]float64]
	// bounds returns the range and its step, tracked.
	bounds   func() (lo, hi, step float64)
	large    float64
	minSteps int
	vertical bool
	orient   primitive.Orientation
	format   func(v float64, index int) string
	control  *core.Ref
	thumbs   map[int]*core.Ref
	// dragging is the index of the thumb a pointer drags, -1 for none.
	dragging *core.Signal[int]
	// start is the values a drag began from.
	start []float64
	// canceled records whether the last change's callback canceled it, so
	// an agent's write a controlled value does not follow is not one.
	canceled bool
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/slider.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("slider." + part + " must be rendered inside slider.Root")
	}
	return r
}

// Render implements core.Node.
func (s Root) Render(cx *core.Scope) core.Node {
	v := s.View
	r := &rootCtx{
		cx:       cx,
		large:    s.LargeStep,
		minSteps: max(s.MinStepsBetweenThumbs, 0),
		vertical: s.Orientation == primitive.Vertical,
		orient:   s.Orientation,
		thumbs:   map[int]*core.Ref{},
		dragging: core.NewSignal(cx, -1),
	}
	r.bounds = func() (lo, hi, step float64) {
		lo, hi, step = s.Min, s.Max, s.Step
		if s.MaxFunc == nil && !(hi > lo) {
			lo, hi = 0, 100
		}
		if s.MinFunc != nil {
			lo = s.MinFunc()
		}
		if s.MaxFunc != nil {
			hi = s.MaxFunc()
		}
		if s.StepFunc != nil {
			step = s.StepFunc()
		}
		if step <= 0 || math.IsNaN(step) || math.IsInf(step, 0) {
			step = 1
		}
		return lo, math.Max(hi, lo), step
	}
	r.format = func(v float64, index int) string {
		text := number.FormatNumber(v, s.Locale, s.Format)
		if s.GetValueLabel != nil {
			return s.GetValueLabel(text, v, index)
		}
		return text
	}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "slider",
		Slot:      primitive.Slot("slider", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleGroup,
		Disabled:  v.Disabled,
		ReadOnly:  s.ReadOnly,
	})
	def := slices.Clone(s.DefaultValue)
	if len(def) == 0 {
		def = []float64{core.Untracked(cx, r.rng).Min}
	}
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[[]float64]{
		Value:    s.Value,
		Default:  def,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnChange: func(next []float64, d *primitive.Details) {
			if s.OnValueChange != nil {
				s.OnValueChange(next, d)
			}
			r.canceled = d.Canceled()
		},
		OnCommit: s.OnValueCommit,
	}, slices.Equal[[]float64])
	s.Controller.Attach(cx, r.state)
	primitive.ExposeAs(r.comp, "value", r.state, func(v []float64) any {
		if len(v) == 1 {
			return v[0]
		}
		return slices.Clone(v)
	})
	r.comp.SetState(func() map[string]any {
		rng := core.Untracked(cx, r.rng)
		return map[string]any{"min": rng.Min, "max": rng.Max, "step": rng.Step}
	})
	r.comp.Action("setValue", r.setValue)
	r.comp.Action("increment", func(args []any) (any, error) { return r.stepAction(args, 1) })
	r.comp.Action("decrement", func(args []any) (any, error) { return r.stepAction(args, -1) })
	primitive.RegisterState(r.comp, r.state, primitive.FormValue{
		Name: s.Name,
		// One thumb's value is a number, which a field's constraints check.
		Value: func() any {
			if v := r.values(); len(v) != 1 {
				return v
			}
			return r.values()[0]
		},
		Entries: func() []any {
			var out []any
			for _, v := range r.values() {
				out = append(out, v)
			}
			return out
		},
		Focus: func() {
			if ref := r.thumbs[0]; ref != nil {
				ref.Focus()
			} else {
				r.comp.Ref().Focus()
			}
		},
	})
	rootKey.Provide(cx, r)
	primitive.ProvideVars(cx, primitive.Vars{
		"slider-indicator-start": func() float64 { start, _ := r.indicator(); return start },
		"slider-indicator-size":  func() float64 { _, size := r.indicator(); return size },
	})
	v = r.comp.Root(primitive.Part{PartStates: r.states("", false)}.Bind(v))
	if s.As == nil {
		return v
	}
	return s.As(Bound{
		View:  v,
		Value: r.values,
		Min:   func() float64 { return r.rng().Min },
		Max:   func() float64 { return r.rng().Max },
		Step:  func() float64 { return r.rng().Step },
		OnChange: func(i int, value float64) {
			r.state.Begin()
			r.setThumb(i, value, behavior.ReasonDrag)
		},
		OnChangeEnd: func() { r.state.Commit(behavior.ReasonDrag) },
	})
}

// rng returns the range, tracked.
func (r *rootCtx) rng() number.Range {
	lo, hi, step := r.bounds()
	return number.Range{Min: lo, Max: hi, Step: step, LargeStep: r.large}
}

// gap is the least distance between two thumbs.
func (r *rootCtx) gap() float64 {
	_, _, step := r.bounds()
	return float64(r.minSteps) * step
}

// values returns the thumbs' values, each held in the range, at least one.
func (r *rootCtx) values() []float64 {
	rng := r.rng()
	cur := r.state.Get()
	if len(cur) == 0 {
		return []float64{rng.Min}
	}
	out := make([]float64, len(cur))
	for i, v := range cur {
		out[i] = number.Clamp(v, rng.Min, rng.Max)
	}
	return out
}

func (r *rootCtx) peek() []float64 { return core.Untracked(r.cx, r.values) }

// limits returns the lowest and highest values thumb i can take beside
// its neighbors in vals.
func (r *rootCtx) limits(vals []float64, i int) (lo, hi float64) {
	rng, gap := r.rng(), r.gap()
	lo, hi = rng.Min, rng.Max
	if i > 0 {
		lo = math.Min(vals[i-1]+gap, hi)
	}
	if i < len(vals)-1 {
		hi = math.Max(vals[i+1]-gap, lo)
	}
	return lo, hi
}

// snap puts v on the step grid within the range.
func (r *rootCtx) snap(v float64) float64 {
	return number.ScrubTo(v, core.Untracked(r.cx, r.rng), number.ScrubOptions{}).Committed()
}

// fraction is where v sits from Min to Max, 0 to 1.
func (r *rootCtx) fraction(v float64) float64 {
	rng := r.rng()
	return number.FractionOf(number.Clamp(v, rng.Min, rng.Max), rng.Min, rng.Max, number.Scale{})
}

// indicator returns the start and size of the filled part of the track in
// percent: from Min to a single thumb, or between the first and last.
func (r *rootCtx) indicator() (start, size float64) {
	vals := r.values()
	if len(vals) == 1 {
		return 0, r.fraction(vals[0]) * 100
	}
	a, b := r.fraction(vals[0])*100, r.fraction(vals[len(vals)-1])*100
	return a, b - a
}

// editable reports whether a person may move the thumbs now.
func (r *rootCtx) editable() bool {
	return !core.Untracked(r.cx, func() bool { return r.comp.Disabled() || r.comp.ReadOnly() })
}

// setThumb moves thumb i to v, held between its neighbors, for reason.
func (r *rootCtx) setThumb(i int, v float64, reason behavior.Reason) bool {
	vals := r.peek()
	if i < 0 || i >= len(vals) {
		return false
	}
	lo, hi := r.limits(vals, i)
	next := slices.Clone(vals)
	next[i] = number.Clamp(v, lo, hi)
	return r.state.Set(next, reason)
}

// move applies a key's or an action's move to thumb i.
func (r *rootCtx) move(i int, m number.Move, reason behavior.Reason) bool {
	vals := r.peek()
	if i < 0 || i >= len(vals) {
		return false
	}
	lo, hi := r.limits(vals, i)
	var next float64
	switch m.Bound {
	case number.BoundMin:
		next = lo
	case number.BoundMax:
		next = hi
	default:
		next = number.StepBy(vals[i], m, core.Untracked(r.cx, r.rng), number.StepOptions{})
	}
	return r.setThumb(i, next, reason)
}

// at returns the value under p, a point in the Control.
func (r *rootCtx) at(p core.Point) (float64, bool) {
	if r.control == nil {
		return 0, false
	}
	b, ok := r.control.Bounds()
	if !ok {
		return 0, false
	}
	var f float64
	if r.vertical {
		if b.Size.Height <= 0 {
			return 0, false
		}
		f = 1 - float64(p.Y/b.Size.Height)
	} else {
		if b.Size.Width <= 0 {
			return 0, false
		}
		f = float64(p.X / b.Size.Width)
		if core.Untracked(r.cx, r.cx.Env().RTL) {
			f = 1 - f
		}
	}
	f = math.Max(0, math.Min(1, f))
	rng := core.Untracked(r.cx, r.rng)
	return r.snap(number.ValueAt(f, rng.Min, rng.Max, number.Scale{})), true
}

// nearest returns the thumb nearest v: of thumbs at one value, the last
// when v is above them and the first otherwise, so they come apart.
func (r *rootCtx) nearest(v float64) int {
	vals := r.peek()
	best := 0
	for i, x := range vals {
		d, bd := math.Abs(x-v), math.Abs(vals[best]-v)
		if d < bd || d == bd && x < v {
			best = i
		}
	}
	return best
}

func (r *rootCtx) focusThumb(i int) {
	if ref := r.thumbs[i]; ref != nil && !ref.HoldsFocus() {
		ref.Focus()
	}
}

// pan drags the thumb nearest where it began.
func (r *rootCtx) pan(ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if !r.editable() || r.dragging.GetUntracked() >= 0 {
			return
		}
		v, ok := r.at(ev.Position)
		if !ok {
			return
		}
		i := r.nearest(v)
		r.start = r.peek()
		r.dragging.Set(i)
		r.state.Begin()
		r.focusThumb(i)
		r.setThumb(i, v, behavior.ReasonDrag)
	case core.GestureChanged, core.GestureEnded:
		i := r.dragging.GetUntracked()
		if i < 0 {
			return
		}
		if v, ok := r.at(ev.Position); ok {
			r.setThumb(i, v, behavior.ReasonDrag)
		}
		if ev.Phase == core.GestureEnded {
			r.dragging.Set(-1)
			r.state.Commit(behavior.ReasonDrag)
		}
	case core.GestureCancelled:
		if r.dragging.GetUntracked() >= 0 {
			r.dragging.Set(-1)
			r.state.Set(r.start, behavior.ReasonDrag)
			r.state.Commit(behavior.ReasonDrag)
		}
	}
}

// states returns the part states of a slider's part: its slot when set,
// "orientation", "disabled", "readonly" and "dragging", which a thumb
// shows only while it is the one dragged.
func (r *rootCtx) states(slot string, thumb bool, index ...int) func() core.PartStates {
	return func() core.PartStates {
		s := core.PartStates{Data: []string{primitive.DataValue(primitive.DataOrientation, r.orient.String())}}
		if slot != "" {
			s.Data = append(s.Data, primitive.DataValue(primitive.DataSlot, slot))
		}
		if r.comp.Disabled() {
			s.Disabled = true
			s.Data = append(s.Data, primitive.DataDisabled)
		}
		if r.comp.ReadOnly() {
			s.Data = append(s.Data, primitive.DataReadOnly)
		}
		if d := r.dragging.Get(); d >= 0 && (!thumb || len(index) > 0 && index[0] == d) {
			s.Data = append(s.Data, primitive.DataDragging)
		}
		return s
	}
}

// thumbArg reads an optional thumb index from an action's arguments.
func (r *rootCtx) thumbArg(args []any, action string) (int, error) {
	if len(args) == 0 {
		return 0, nil
	}
	f, err := primitive.ArgFloat(args, action)
	if err != nil {
		return 0, err
	}
	i := int(f)
	if n := len(r.peek()); i < 0 || i >= n || float64(i) != f {
		return 0, fmt.Errorf("slider %q has no thumb %v", r.comp.Label(), args[0])
	}
	return i, nil
}

func (r *rootCtx) changed(ok bool) error {
	if ok {
		return nil
	}
	if err := primitive.Blocked(r.comp, r.state, behavior.ReasonImperative); err != nil {
		return err
	}
	return nil
}

func (r *rootCtx) stepAction(args []any, dir int) (any, error) {
	i, err := r.thumbArg(args, "increment")
	if err != nil {
		return nil, err
	}
	if err := r.changed(r.move(i, number.Move{Steps: dir}, behavior.ReasonImperative)); err != nil {
		return nil, err
	}
	return r.peek()[i], nil
}

// setValue is the agent action setting the values: one number for a
// single thumb, or a number per thumb, as numbers or text.
func (r *rootCtx) setValue(args []any) (any, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("setValue needs a value")
	}
	var raw []any
	switch a := args[0].(type) {
	case []any:
		raw = a
	case []float64:
		for _, v := range a {
			raw = append(raw, v)
		}
	case string:
		for _, part := range strings.Split(a, ",") {
			raw = append(raw, strings.TrimSpace(part))
		}
	default:
		raw = args
	}
	cur := r.peek()
	if len(raw) != len(cur) {
		return nil, fmt.Errorf("slider %q takes %d values, got %d", r.comp.Label(), len(cur), len(raw))
	}
	next := make([]float64, len(raw))
	for i, a := range raw {
		f, err := primitive.ArgFloat([]any{a}, "setValue")
		if err != nil {
			return nil, err
		}
		next[i] = r.snap(f)
	}
	slices.Sort(next)
	for i := range next {
		if gap := core.Untracked(r.cx, r.gap); i > 0 && next[i]-next[i-1] < gap-1e-9 {
			return nil, fmt.Errorf("slider %q keeps its thumbs %v apart", r.comp.Label(), gap)
		}
	}
	r.canceled = false
	if !r.state.Set(next, behavior.ReasonImperative) && !slices.Equal(r.peek(), next) {
		if err := primitive.Blocked(r.comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if r.canceled {
			return nil, primitive.ErrCanceled
		}
	}
	if len(next) == 1 {
		return next[0], nil
	}
	return next, nil
}
