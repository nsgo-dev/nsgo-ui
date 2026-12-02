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

// Root renders v, a gauge's root, as a base.Progress filled to the share
// fraction returns, indeterminate while it reports false: the root's role,
// label and hooks are base's. base.Progress draws its own track and
// indicator before v's children and takes no parts in their place, so they
// are dropped: the gauge's Track and Indicator parts, which v holds where
// the app puts them, stand in for them. The views inside it read the share
// in percent, 0 while indeterminate, as the variable name (primitive.Var).
func Root(cx *core.Scope, v core.View, name string, fraction func() (float64, bool)) core.View {
	percent := func() float64 {
		if f, ok := fraction(); ok {
			return f * 100
		}
		return 0
	}
	primitive.ProvideVars(cx, primitive.Vars{name: percent})
	out := primitive.Adopt(cx, base.Progress{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Value: func() float32 { return float32(percent()) },
		Indeterminate: func() bool {
			_, ok := fraction()
			return !ok
		},
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		Label: v.Label, LabelFunc: v.LabelFunc, TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}, v)
	if len(out.Children) != len(v.Children)+1 {
		panic("gauge: base.Progress did not render its track before the children")
	}
	out.Children = out.Children[1:]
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

// Track binds v as the background track holding a gauge's Indicator.
func Track(v core.View, slot string, states func() core.PartStates) core.View {
	return primitive.Part{
		Slot:       slot,
		NoFocus:    true,
		PartStates: states,
	}.Bind(v)
}

// Fill sets v's width to the percent of its container that fraction
// returns, after the caller's style; fraction reporting false leaves the
// caller's width, as for an indeterminate progress bar.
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

// Text sets t's content to text.
func Text(t core.Text, text func() string) core.Text {
	t.Content, t.ContentFunc = "", text
	return t
}
