// Package meter is a headless, unstyled meter: a Root showing a measurement
// within a known range, such as disk usage or a password's strength, an
// Indicator filling the share it covers and a Value showing it as text.
//
//	meter.Root{Value: used.Get, Max: 512, High: new(450.0), View: core.View{Label: "Storage", Children: ...}}
//	  meter.Indicator{View: core.View{Style: ...}}
//	  meter.Value{Text: core.Text{Style: ...}}
//
// Low and High split the range into a low, a medium and a high region, and
// Optimum says which of them is best; the region the value falls in gives
// its level: "optimum", "suboptimal" or "critical", shown as the root's data
// state so data-critical: classes can style it. The value text defaults to
// the share of the range, "40%", formatted with behavior.NumberFormat.
//
// Root registers a read-only "meter" component with the active agent.Bridge
// exposing "value", "min", "max", "low", "high", "optimum", "valueText" and
// "level", without actions.
package meter

import (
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

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/meter.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("meter." + part + " must be rendered inside meter.Root")
	}
	return r
}

// Root is the meter. Its View defaults to RoleProgressBar, the closest role
// NSGo reports for a gauge, with the value range and text; View.Label names
// it for agents.
type Root struct {
	View core.View
	// Value returns the measurement, clamped to Min and Max; nil is Min.
	Value func() float64
	// Min and Max bound the range; a zero Max is 100 and a Max below Min
	// collapses the range to Min.
	Min, Max float64
	// Low and High bound the medium region, clamped to the range: values
	// below Low are low and values above High high. Nil is Min and Max.
	Low, High *float64
	// Optimum is the best value, clamped to the range; its region is the
	// optimum one. Nil is the middle of the range.
	Optimum *float64
	// ValueText names value for assistive technology, agents and Value; nil
	// shows its share of the range.
	ValueText func(value, min, max float64) string
}

// thresholds returns low, high and optimum resolved as Root documents.
func (m Root) thresholds(r behavior.NumberRange) (low, high, optimum float64) {
	lo, hi := r.Bounds()
	low, high, optimum = lo, hi, lo+(hi-lo)/2
	if m.Low != nil {
		low = r.Clamp(*m.Low)
	}
	if m.High != nil {
		high = r.Clamp(*m.High)
	}
	high = max(high, low)
	if m.Optimum != nil {
		optimum = r.Clamp(*m.Optimum)
	}
	return low, high, optimum
}

// Level returns the region value falls in: "optimum" when it shares
// Optimum's region, "suboptimal" one region away and "critical" two away.
func (m Root) Level(value float64) string {
	r := m.numberRange()
	value = r.Clamp(value)
	low, high, optimum := m.thresholds(r)
	region := func(v float64) int {
		switch {
		case v < low:
			return 0
		case v > high:
			return 2
		}
		return 1
	}
	d := region(value) - region(optimum)
	if d < 0 {
		d = -d
	}
	return [...]string{"optimum", "suboptimal", "critical"}[d]
}

func (m Root) numberRange() behavior.NumberRange {
	return behavior.NumberRange{Min: m.Min, Max: gauge.Max(m.Max)}
}

// Render implements core.Node.
func (m Root) Render(cx *core.Scope) core.Node {
	v := m.View
	r := &rootCtx{rng: m.numberRange()}
	lo, hi := r.rng.Bounds()
	r.value = func() float64 {
		if m.Value == nil {
			return lo
		}
		return r.rng.Clamp(m.Value())
	}
	r.valueText = func() string {
		if m.ValueText != nil {
			return m.ValueText(r.value(), lo, hi)
		}
		return gauge.Percent(r.rng, r.value())
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "meter",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleProgressBar,
	})
	low, high, optimum := m.thresholds(r.rng)
	comp.SetState(func() map[string]any {
		value := r.value()
		return map[string]any{
			"value":     value,
			"min":       lo,
			"max":       hi,
			"low":       low,
			"high":      high,
			"optimum":   optimum,
			"valueText": r.valueText(),
			"level":     m.Level(value),
		}
	})
	rootKey.Provide(cx, r)
	v = comp.Root(v)
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue {
			return gauge.Value(r.rng, r.value(), r.valueText())
		}
	}
	return primitive.Part{
		PartStates: func() core.PartStates { return core.PartStates{Data: []string{m.Level(r.value())}} },
	}.Bind(v)
}

// Indicator is the filled share of the meter: its View's width is set to the
// percent of its container the value covers.
type Indicator struct {
	View core.View
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	r := use(cx, "Indicator")
	return gauge.Fill(i.View, func() (float64, bool) { return r.rng.Fraction(r.value()), true })
}

// Value shows the value text in its Text.
type Value struct {
	Text core.Text
}

// Render implements core.Node.
func (t Value) Render(cx *core.Scope) core.Node {
	return gauge.Text(t.Text, use(cx, "Value").valueText)
}
