// Package gauge holds the parts shared by the progress and meter packages: a
// read-only value in a range, an indicator filling the fraction it covers,
// track and label parts, and the text naming the value.
package gauge

import (
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

// Max returns max, or 100 when it is 0, the default of a range starting at
// 0.
func Max(max float64) float64 {
	if max == 0 {
		return 100
	}
	return max
}

// Percent formats the clamped share of r that value covers in locale, such as
// "40%" when locale is "" (locale-neutral).
func Percent(r behavior.NumberRange, value float64, locale string) string {
	return number.FormatNumber(r.Fraction(value), locale, number.FormatOptions{Percent: true})
}

// Root binds v, a gauge's root, to r with value, NaN while indeterminate,
// and the value text: unless v has its own, its accessibility value is the
// clamped value in r with the text, without a current value while
// indeterminate. The views inside it read the share of r the value covers
// in percent, 0 while indeterminate, as the variable name (primitive.Var).
func Root(cx *core.Scope, v core.View, name string, r behavior.NumberRange, value func() float64, text func() string) core.View {
	primitive.ProvideVars(cx, primitive.Vars{name: func() float64 {
		if math.IsNaN(value()) {
			return 0
		}
		return r.Fraction(value()) * 100
	}})
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue { return Value(r, value(), text()) }
	}
	return v
}

// Value returns the AccessibilityValue of value in r with text; a NaN value
// leaves the range without its current value. Now is clamped to the range so
// assistive technology stays within Min and Max while raw values stay
// available on the component state.
func Value(r behavior.NumberRange, value float64, text string) core.AccessibilityValue {
	lo, hi := r.Bounds()
	av := core.AccessibilityValue{Min: float32(lo), Max: float32(hi), Text: text}
	if math.IsNaN(value) {
		av.NoNow = true
	} else {
		av.Now = float32(r.Clamp(value))
	}
	return av
}

// Label binds v as a visible label for a gauge, adopting ref when v has none
// and merging states.
func Label(v core.View, slot string, ref *core.Ref, states func() core.PartStates) core.View {
	return primitive.Part{
		Slot:       slot,
		Ref:        ref,
		NoFocus:    true,
		PartStates: states,
	}.Bind(v)
}

// LabelText extracts a readable label from a Label part's View: its LabelFunc,
// Label, or child core.Text nodes.
func LabelText(v core.View) func() string {
	return func() string {
		if v.LabelFunc != nil {
			if l := v.LabelFunc(); l != "" {
				return l
			}
		}
		if v.Label != "" {
			return v.Label
		}
		var parts []string
		for _, child := range v.Children {
			t, ok := child.(core.Text)
			if !ok {
				continue
			}
			s := t.Content
			if t.ContentFunc != nil {
				s = t.ContentFunc()
			}
			if s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " ")
	}
}

// Track binds v as the background track holding a gauge's Indicator.
func Track(v core.View, slot string, states func() core.PartStates) core.View {
	return primitive.Part{
		Slot:       slot,
		NoFocus:    true,
		PartStates: states,
	}.Bind(v)
}

// Fill binds v as the indicator filling the share of its container that
// fraction returns, clamped, over the caller's width; fraction reporting
// false, as while a gauge is indeterminate, leaves the caller's width.
func Fill(v core.View, slot string, fraction func() (float64, bool), states func() core.PartStates) core.View {
	style, styleFunc := v.Style, v.StyleFunc
	v.Style = core.Style{}
	v.StyleFunc = func() core.Style {
		s := style
		if styleFunc != nil {
			s = s.Merge(styleFunc())
		}
		if f, ok := fraction(); ok {
			s = s.Merge(core.Style{Width: core.Pct(float32(f * 100))})
		}
		return s
	}
	v.ImportantForAccessibility = core.ImportantNoHideDescendants
	return primitive.Part{
		Slot:       slot,
		NoFocus:    true,
		PartStates: states,
	}.Bind(v)
}

// Text returns t showing text in a view that shows slot and states, since
// a core.Text takes no part states.
func Text(t core.Text, slot string, text func() string, states func() core.PartStates) core.View {
	t.Content, t.ContentFunc = "", text
	return primitive.Part{
		Slot:       slot,
		NoFocus:    true,
		PartStates: states,
	}.Bind(core.View{Children: []core.Node{t}})
}

// FindLabel returns the view of the first label part among nodes and the
// views' children inside them, which label returns for a node that is
// one, so the root names itself by its Label part before rendering it.
func FindLabel(nodes []core.Node, label func(core.Node) (core.View, bool)) (core.View, bool) {
	for _, n := range nodes {
		if v, ok := label(n); ok {
			return v, true
		}
		if v, ok := n.(core.View); ok {
			if l, ok := FindLabel(v.Children, label); ok {
				return l, true
			}
		}
	}
	return core.View{}, false
}
