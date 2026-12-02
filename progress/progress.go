// Package progress is a headless, unstyled progress bar: a Root reporting how
// far a task has come, an optional Label naming it, a Track holding an
// Indicator filling that share and a Value showing it as text.
//
//	progress.Root{Value: done.Get, View: core.View{Children: []core.Node{
//	  progress.Label{View: core.View{Children: []core.Node{core.Text{Content: "Upload"}}}},
//	  progress.Track{View: core.View{Style: ..., Children: []core.Node{
//	    progress.Indicator{View: core.View{Style: ...}},
//	  }}},
//	  progress.Value{Text: core.Text{Style: ...}},
//	}}}
//
// The value runs from 0 to Max; a nil Value, or one returning NaN, is
// indeterminate. Raw values outside 0..Max are preserved for state and value
// labels while the Indicator fill and Fraction clamp to 0..1. The value text
// defaults to the percent done, "40%", formatted with value/number in Locale.
//
// StateOf gives parts inside Root reactive signals for Value, Max, Fraction,
// Status (Indeterminate, Progressing or Complete) and ValueText.
//
// Root renders base.Progress, which gives it its role, label and hooks;
// base.Progress's own track and indicator give way to the Track and
// Indicator parts, placed by the app. Every part shows its slot
// ("progress", "progress-label", "progress-track", "progress-indicator")
// and the status ("indeterminate", "progressing" or "complete") as data
// states; inside the Root, primitive.Var reads the "progress-value"
// variable, the percent done (0 while indeterminate).
//
// Root registers a read-only "progress" component with the active
// agent.Bridge exposing "value" (raw value, or nil while indeterminate),
// "max", "fraction" (clamped 0..1, or nil while indeterminate), "valueText",
// "indeterminate" and "status" ("indeterminate", "progressing" or
// "complete"), without actions.
package progress

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/gauge"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Status is the state of a progress bar's work.
type Status string

const (
	// Indeterminate is the status while Value is nil or NaN.
	Indeterminate Status = "indeterminate"
	// Progressing is the status while determinate work is below Max.
	Progressing Status = "progressing"
	// Complete is the status once the value reaches Max.
	Complete Status = "complete"
)

// State is what a progress bar's parts read of it to style or animate
// themselves (such as a ring or custom indicator), each method tracked inside
// reactive computations.
type State interface {
	// Value returns the raw value from Root.Value, or NaN while indeterminate.
	Value() float64
	// Max returns the value of finished work.
	Max() float64
	// Fraction returns the clamped share of the range from 0 to 1, or NaN
	// while indeterminate.
	Fraction() float64
	// Status returns Indeterminate, Progressing or Complete.
	Status() Status
	// ValueText returns the formatted label for the current value, empty
	// while indeterminate.
	ValueText() string
}

type rootCtx struct {
	rng       behavior.NumberRange
	value     func() float64
	valueText func() string
	status    func() Status
	states    func() core.PartStates
	labelRef  *core.Ref
	labelText func() string
}

func (r *rootCtx) Value() float64    { return r.value() }
func (r *rootCtx) Max() float64      { return r.rng.Max }
func (r *rootCtx) Status() Status    { return r.status() }
func (r *rootCtx) ValueText() string { return r.valueText() }
func (r *rootCtx) Fraction() float64 {
	v := r.value()
	if math.IsNaN(v) {
		return math.NaN()
	}
	return r.rng.Fraction(v)
}

// fraction returns the clamped share done and whether the bar is
// determinate.
func (r *rootCtx) fraction() (float64, bool) {
	value := r.value()
	return r.rng.Fraction(value), !math.IsNaN(value)
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/progress.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("progress." + part + " must be rendered inside progress.Root")
	}
	return r
}

// StateOf returns the state of the progress bar cx renders in, which its
// parts read to style or animate themselves. Call it inside the Root.
func StateOf(cx *core.Scope) State { return use(cx, "StateOf") }

// Root is the progress bar. Its View defaults to RoleProgressBar and reports
// the value range and text; View.Label (or a Label part inside it) names it
// for assistive technology and agents.
type Root struct {
	View core.View
	// Value returns the work done, from 0 to Max; nil or NaN is
	// indeterminate. Raw values outside 0..Max are kept while the Indicator
	// fill clamps.
	Value func() float64
	// Max is the value of finished work; 0 is 100.
	Max float64
	// Locale is the BCP 47 language tag used to format the default percent
	// text (as value/number.FormatNumber takes it); "" is locale-neutral.
	Locale string
	// GetValueLabel formats the value label for assistive technology, agents
	// and Value, receiving the locale-formatted percentage and the raw value.
	// It takes precedence over ValueText and is not called while
	// indeterminate.
	GetValueLabel func(formattedValue string, value float64) string
	// ValueText names value for assistive technology, agents and Value when
	// GetValueLabel is nil; nil shows the percent done. It receives the raw
	// value and is not called while indeterminate.
	ValueText func(value, max float64) string
}

// Render implements core.Node.
func (p Root) Render(cx *core.Scope) core.Node {
	v := p.View
	r := &rootCtx{
		rng:      behavior.NumberRange{Max: gauge.Max(p.Max)},
		labelRef: new(core.Ref),
	}
	r.value = func() float64 {
		if p.Value == nil {
			return math.NaN()
		}
		return p.Value()
	}
	r.valueText = func() string {
		value := r.value()
		if math.IsNaN(value) {
			return ""
		}
		if p.GetValueLabel != nil {
			return p.GetValueLabel(gauge.Percent(r.rng, value, p.Locale), value)
		}
		if p.ValueText != nil {
			return p.ValueText(value, r.rng.Max)
		}
		return gauge.Percent(r.rng, value, p.Locale)
	}
	r.status = func() Status {
		value := r.value()
		switch {
		case math.IsNaN(value):
			return Indeterminate
		case value >= r.rng.Max:
			return Complete
		}
		return Progressing
	}
	r.states = func() core.PartStates {
		return core.PartStates{Indeterminate: math.IsNaN(r.value()), Data: []string{string(r.status())}}
	}
	ownLabel, ownLabelFunc := v.Label, v.LabelFunc
	comp := primitive.New(cx, primitive.Spec{
		Kind:  "progress",
		Label: ownLabel,
		LabelFunc: func() string {
			if ownLabelFunc != nil {
				if l := ownLabelFunc(); l != "" {
					return l
				}
			}
			if ownLabel == "" && r.labelText != nil {
				return r.labelText()
			}
			return ""
		},
		Slot: primitive.Slot("progress", ""),
		Ref:  v.Ref,
		Role: core.RoleProgressBar,
	})
	comp.SetState(func() map[string]any {
		value := r.value()
		state := map[string]any{
			"value":         nil,
			"max":           r.rng.Max,
			"fraction":      nil,
			"valueText":     r.valueText(),
			"indeterminate": math.IsNaN(value),
			"status":        string(r.status()),
		}
		if !math.IsNaN(value) {
			state["value"] = value
			state["fraction"] = r.rng.Fraction(value)
		}
		return state
	})
	rootKey.Provide(cx, r)
	own := v.AccessibilityValue
	v = gauge.Root(cx, v, "progress-value", r.fraction)
	v = comp.Root(v)
	// The range is Max's, which base.Progress, in percent, does not take.
	v.AccessibilityValue = own
	if own == nil {
		v.AccessibilityValue = func() core.AccessibilityValue {
			return gauge.Value(r.rng, r.value(), r.valueText())
		}
	}
	return primitive.Part{
		LabelledBy: []*core.Ref{r.labelRef},
		PartStates: r.states,
	}.Bind(v)
}

// Label is the visible label naming the progress bar for assistive technology
// and agents when Root.View has no Label of its own.
type Label struct {
	View core.View
}

// Render implements core.Node.
func (l Label) Render(cx *core.Scope) core.Node {
	r := use(cx, "Label")
	v := l.View
	if v.Ref != nil {
		r.labelRef = v.Ref
	}
	r.labelText = gauge.LabelText(v)
	return gauge.Label(v, primitive.Slot("progress", "label"), r.labelRef, r.states)
}

// Track is the progress bar's background track holding the Indicator. It
// carries the root's part states (indeterminate, progressing, complete).
type Track struct {
	View core.View
}

// Render implements core.Node.
func (t Track) Render(cx *core.Scope) core.Node {
	r := use(cx, "Track")
	return gauge.Track(t.View, primitive.Slot("progress", "track"), r.states)
}

// Indicator is the filled share of the bar: its View's width is set to the
// clamped percent done of its container, and left to the caller's style while
// indeterminate.
type Indicator struct {
	View core.View
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	r := use(cx, "Indicator")
	return gauge.Fill(i.View, primitive.Slot("progress", "indicator"), r.fraction, r.states)
}

// Value shows the value text in its Text, empty while indeterminate.
type Value struct {
	Text core.Text
}

// Render implements core.Node.
func (t Value) Render(cx *core.Scope) core.Node {
	return gauge.Text(t.Text, use(cx, "Value").valueText)
}
