// Package meter is a headless, unstyled meter: a Root showing a measurement
// within a known range, such as disk usage or a password's strength, an
// optional Label naming it, a Track holding an Indicator filling the share it
// covers and a Value showing it as text.
//
//	meter.Root{Value: used.Get, Max: 512, High: new(450.0), View: core.View{Children: []core.Node{
//	  meter.Label{View: core.View{Children: []core.Node{core.Text{Content: "Storage"}}}},
//	  meter.Track{View: core.View{Style: ..., Children: []core.Node{
//	    meter.Indicator{View: core.View{Style: ...}},
//	  }}},
//	  meter.Value{Text: core.Text{Style: ...}},
//	}}}
//
// Low and High split the range into a low, a medium and a high region, and
// Optimum says which of them is best; the region the value falls in gives
// its level: "optimum", "suboptimal" or "critical", shown as the root's and
// parts' data state so data-critical: classes can style them. Raw values
// outside Min..Max are preserved for state and value labels while the
// Indicator fill and Fraction clamp to 0..1. The value text defaults to the
// share of the range, "40%", formatted with value/number in Locale.
//
// StateOf gives parts inside Root reactive signals for Value, Min, Max,
// Fraction, Level and ValueText.
//
// Root renders base.Progress, which gives it its role, label and hooks;
// base.Progress's own track and indicator give way to the Track and
// Indicator parts, placed by the app. Every part shows its slot ("meter",
// "meter-label", "meter-track", "meter-indicator") and the level as data
// states; inside the Root, primitive.Var reads the "meter-value" variable,
// the percent of the range the value covers.
//
// Root registers a read-only "meter" component with the active agent.Bridge
// exposing "value" (raw value), "min", "max", "fraction" (clamped 0..1),
// "low", "high", "optimum", "valueText" and "level", without actions.
package meter

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/gauge"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// State is what a meter's parts read of it to style or animate themselves,
// each method tracked inside reactive computations.
type State interface {
	// Value returns the raw measurement from Root.Value (Min when nil).
	Value() float64
	// Min returns the effective lower bound of the range.
	Min() float64
	// Max returns the effective upper bound of the range.
	Max() float64
	// Fraction returns the clamped share of the range from 0 to 1.
	Fraction() float64
	// Level returns "optimum", "suboptimal" or "critical".
	Level() string
	// ValueText returns the formatted label for the current value.
	ValueText() string
}

type rootCtx struct {
	rng       behavior.NumberRange
	value     func() float64
	valueText func() string
	level     func() string
	states    func() core.PartStates
	labelRef  *core.Ref
	labelText func() string
}

func (r *rootCtx) Value() float64    { return r.value() }
func (r *rootCtx) Min() float64      { lo, _ := r.rng.Bounds(); return lo }
func (r *rootCtx) Max() float64      { _, hi := r.rng.Bounds(); return hi }
func (r *rootCtx) Fraction() float64 { return r.rng.Fraction(r.value()) }
func (r *rootCtx) Level() string     { return r.level() }
func (r *rootCtx) ValueText() string { return r.valueText() }

// fraction returns the clamped share of the range the value covers; a
// meter is always determinate.
func (r *rootCtx) fraction() (float64, bool) { return r.rng.Fraction(r.value()), true }

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/meter.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("meter." + part + " must be rendered inside meter.Root")
	}
	return r
}

// StateOf returns the state of the meter cx renders in, which its parts read
// to style or animate themselves. Call it inside the Root.
func StateOf(cx *core.Scope) State { return use(cx, "StateOf") }

// Root is the meter. Its View defaults to RoleProgressBar, the closest role
// NSGo reports for a gauge, with the value range and text; View.Label (or a
// Label part inside it) names it for assistive technology and agents.
type Root struct {
	View core.View
	// Value returns the measurement; nil is Min. Raw values outside Min..Max
	// are kept while the Indicator fill clamps.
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
	// Locale is the BCP 47 language tag used to format the default percent
	// text (as value/number.FormatNumber takes it); "" is locale-neutral.
	Locale string
	// GetValueLabel formats the value label for assistive technology, agents
	// and Value, receiving the locale-formatted percentage and the raw value.
	// It takes precedence over ValueText.
	GetValueLabel func(formattedValue string, value float64) string
	// ValueText names value for assistive technology, agents and Value when
	// GetValueLabel is nil; nil shows its share of the range. It receives the
	// raw value.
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
	r := &rootCtx{
		rng:      m.numberRange(),
		labelRef: new(core.Ref),
	}
	lo, hi := r.rng.Bounds()
	r.value = func() float64 {
		if m.Value == nil {
			return lo
		}
		return m.Value()
	}
	r.valueText = func() string {
		value := r.value()
		if m.GetValueLabel != nil {
			return m.GetValueLabel(gauge.Percent(r.rng, value, m.Locale), value)
		}
		if m.ValueText != nil {
			return m.ValueText(value, lo, hi)
		}
		return gauge.Percent(r.rng, value, m.Locale)
	}
	r.level = func() string { return m.Level(r.value()) }
	r.states = func() core.PartStates { return core.PartStates{Data: []string{r.level()}} }
	ownLabel, ownLabelFunc := v.Label, v.LabelFunc
	comp := primitive.New(cx, primitive.Spec{
		Kind:  "meter",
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
		Slot: primitive.Slot("meter", ""),
		Ref:  v.Ref,
		Role: core.RoleProgressBar,
	})
	low, high, optimum := m.thresholds(r.rng)
	comp.SetState(func() map[string]any {
		value := r.value()
		return map[string]any{
			"value":     value,
			"min":       lo,
			"max":       hi,
			"fraction":  r.rng.Fraction(value),
			"low":       low,
			"high":      high,
			"optimum":   optimum,
			"valueText": r.valueText(),
			"level":     r.level(),
		}
	})
	rootKey.Provide(cx, r)
	own := v.AccessibilityValue
	v = gauge.Root(cx, v, "meter-value", r.fraction)
	v = comp.Root(v)
	// The range is Min and Max's, which base.Progress, in percent, does not
	// take.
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

// Label is the visible label naming the meter for assistive technology and
// agents when Root.View has no Label of its own.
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
	return gauge.Label(v, primitive.Slot("meter", "label"), r.labelRef, r.states)
}

// Track is the meter's background track holding the Indicator. It carries the
// root's level data state (optimum, suboptimal, critical).
type Track struct {
	View core.View
}

// Render implements core.Node.
func (t Track) Render(cx *core.Scope) core.Node {
	r := use(cx, "Track")
	return gauge.Track(t.View, primitive.Slot("meter", "track"), r.states)
}

// Indicator is the filled share of the meter: its View's width is set to the
// clamped percent of its container the value covers.
type Indicator struct {
	View core.View
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	r := use(cx, "Indicator")
	return gauge.Fill(i.View, primitive.Slot("meter", "indicator"), r.fraction, r.states)
}

// Value shows the value text in its Text.
type Value struct {
	Text core.Text
}

// Render implements core.Node.
func (t Value) Render(cx *core.Scope) core.Node {
	return gauge.Text(t.Text, use(cx, "Value").valueText)
}
