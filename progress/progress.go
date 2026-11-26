// Package progress is a headless, unstyled progress bar: a Root reporting how
// far a task has come, an Indicator filling that share and a Value showing
// it as text.
//
//	progress.Root{Value: done.Get, View: core.View{Label: "Upload", Children: ...}}
//	  progress.Indicator{View: core.View{Style: ...}}
//	  progress.Value{Text: core.Text{Style: ...}}
//
// The value runs from 0 to Max; a nil Value, or one returning NaN, is
// indeterminate. The value text defaults to the percent done, "40%",
// formatted with behavior.NumberFormat.
//
// Root registers a read-only "progress" component with the active
// agent.Bridge exposing "value" (nil while indeterminate), "max",
// "valueText", "indeterminate" and "status" ("indeterminate", "progressing"
// or "complete"), without actions.
package progress

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/gauge"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type rootCtx struct {
	rng       behavior.NumberRange
	value     func() float64
	valueText func() string
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/progress.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("progress." + part + " must be rendered inside progress.Root")
	}
	return r
}

// Root is the progress bar. Its View defaults to RoleProgressBar and reports
// the value range and text; View.Label names it for agents.
type Root struct {
	View core.View
	// Value returns the work done, from 0 to Max; nil or NaN is
	// indeterminate.
	Value func() float64
	// Max is the value of finished work; 0 is 100.
	Max float64
	// ValueText names value for assistive technology, agents and Value;
	// nil shows the percent done. It is not called while indeterminate.
	ValueText func(value, max float64) string
}

// Render implements core.Node.
func (p Root) Render(cx *core.Scope) core.Node {
	v := p.View
	r := &rootCtx{rng: behavior.NumberRange{Max: gauge.Max(p.Max)}}
	r.value = func() float64 {
		if p.Value == nil {
			return math.NaN()
		}
		return p.Value()
	}
	r.valueText = func() string {
		value := r.value()
		switch {
		case math.IsNaN(value):
			return ""
		case p.ValueText != nil:
			return p.ValueText(r.rng.Clamp(value), r.rng.Max)
		}
		return gauge.Percent(r.rng, value)
	}
	status := func() string {
		value := r.value()
		switch {
		case math.IsNaN(value):
			return "indeterminate"
		case r.rng.Clamp(value) >= r.rng.Max:
			return "complete"
		}
		return "progressing"
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "progress",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleProgressBar,
	})
	comp.SetState(func() map[string]any {
		value := r.value()
		state := map[string]any{
			"value":         nil,
			"max":           r.rng.Max,
			"valueText":     r.valueText(),
			"indeterminate": math.IsNaN(value),
			"status":        status(),
		}
		if !math.IsNaN(value) {
			state["value"] = r.rng.Clamp(value)
		}
		return state
	})
	rootKey.Provide(cx, r)
	v = comp.Root(v)
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue {
			return gauge.Value(r.rng, r.value(), r.valueText())
		}
	}
	return primitive.Part{
		PartStates: func() core.PartStates {
			return core.PartStates{Indeterminate: math.IsNaN(r.value()), Data: []string{status()}}
		},
	}.Bind(v)
}

// Indicator is the filled share of the bar: its View's width is set to the
// percent done of its container, and left to the caller's style while
// indeterminate.
type Indicator struct {
	View core.View
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	r := use(cx, "Indicator")
	return gauge.Fill(i.View, func() (float64, bool) {
		value := r.value()
		return r.rng.Fraction(value), !math.IsNaN(value)
	})
}

// Value shows the value text in its Text, empty while indeterminate.
type Value struct {
	Text core.Text
}

// Render implements core.Node.
func (t Value) Render(cx *core.Scope) core.Node {
	return gauge.Text(t.Text, use(cx, "Value").valueText)
}
