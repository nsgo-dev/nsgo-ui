// Package gauge holds the parts shared by the progress and meter packages: a
// read-only value in a range, an indicator filling the fraction it covers and
// the text naming it.
package gauge

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
)

// Max returns max, or 100 when it is 0, the default of a range starting at
// 0.
func Max(max float64) float64 {
	if max == 0 {
		return 100
	}
	return max
}

// Percent formats the share of r that value covers, "40%".
func Percent(r behavior.NumberRange, value float64) string {
	return behavior.NumberFormat{Percent: true}.Format(r.Fraction(value))
}

// Value returns the AccessibilityValue of value in r with text; a NaN value
// leaves the range without its current value.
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

// Fill sets v's width to the percent of its container that fraction
// returns, after the caller's style; fraction reporting false leaves the
// caller's width, as for an indeterminate progress bar.
func Fill(v core.View, fraction func() (float64, bool)) core.View {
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
	v.NoFocus = true
	v.ImportantForAccessibility = core.ImportantNoHideDescendants
	return v
}

// Text sets t's content to text.
func Text(t core.Text, text func() string) core.Text {
	t.Content, t.ContentFunc = "", text
	return t
}
