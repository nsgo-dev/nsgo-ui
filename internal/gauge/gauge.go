// Package gauge holds the parts shared by the progress and meter packages: a
// read-only value in a range, an indicator filling the fraction it covers,
// track and label parts, and the text naming the value.
package gauge

import (
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/number"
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

// Root renders v, a gauge's root, as a base.Progress over r with value,
// NaN while indeterminate, and the value text: the root's role, label,
// hooks and accessibility value are base's, and the app places the Track
// and Indicator parts among v's children (base.Progress's Parts). The views
// inside it read the share of r the value covers in percent, 0 while
// indeterminate, as the variable name (primitive.Var).
func Root(cx *core.Scope, v core.View, name string, r behavior.NumberRange, value func() float64, text func() string) core.View {
	determinate := func() bool { return !math.IsNaN(value()) }
	primitive.ProvideVars(cx, primitive.Vars{name: func() float64 {
		if !determinate() {
			return 0
		}
		return r.Fraction(value()) * 100
	}})
	lo, hi := r.Bounds()
	out := primitive.Adopt(cx, base.Progress{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Parts: true,
		Min: float32(lo), Max: float32(hi),
		Value:         func() float32 { return float32(value()) },
		Indeterminate: func() bool { return !determinate() },
		ValueText:     func(float32) string { return text() },
		Class:         v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		Label: v.Label, LabelFunc: v.LabelFunc, TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}, v)
	if v.AccessibilityValue != nil {
		out.AccessibilityValue = v.AccessibilityValue
	}
	return out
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

// Track renders v as the base.ProgressTrack holding a gauge's Indicator.
func Track(cx *core.Scope, v core.View, slot string, states func() core.PartStates) core.View {
	v = primitive.Adopt(cx, base.ProgressTrack{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children, TestID: v.TestID,
	}, v)
	return primitive.Part{
		Slot:       slot,
		NoFocus:    true,
		PartStates: states,
	}.Bind(v)
}

// Fill renders v as the base.ProgressIndicator filling the share of the
// track the gauge's value covers, clamped, over the caller's width; while
// determinate reports false its width is the caller's.
func Fill(cx *core.Scope, v core.View, slot string, determinate func() bool, states func() core.PartStates) core.View {
	v.ImportantForAccessibility = core.ImportantNoHideDescendants
	// base.ProgressIndicator lets the caller's width win over the fill.
	style, styleFunc := v.Style, v.StyleFunc
	width := style.Width
	style.Width = core.Length{}
	v = primitive.Adopt(cx, base.ProgressIndicator{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Class: v.Class, Style: style, Children: v.Children, TestID: v.TestID,
		StyleFunc: func() core.Style {
			var s core.Style
			if styleFunc != nil {
				s = styleFunc()
			}
			switch {
			case determinate():
				s.Width = core.Length{}
			case s.Width == (core.Length{}):
				s.Width = width
			}
			return s
		},
	}, v)
	return primitive.Part{
		Slot:       slot,
		NoFocus:    true,
		PartStates: states,
	}.Bind(v)
}

// Text sets t's content to text and shows slot and states on it.
func Text(t core.Text, slot string, text func() string, states func() core.PartStates) core.Text {
	t.Content, t.ContentFunc = "", text
	t.PartStates = primitive.MergeStates(primitive.MergeStates(primitive.SlotStates(slot), states), t.PartStates)
	return t
}
