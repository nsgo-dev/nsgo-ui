package behavior

import (
	"math"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

// NumberRange is the value math of numeric inputs, sliders, progress bars and
// meters, built on value/number: clamping to Min and Max, snapping to the Step grid without
// floating-point drift, small and large steps from keys, and the value as a
// fraction of the range.
//
// The grid starts at Min, or at 0 when Min is not finite; results are rounded
// to the decimals of Step and Min, so 0.1 + 0.2 lands on 0.3. A Max below Min
// collapses the range to Min, and a NaN bound is an open end. Use math.Inf for
// an unbounded side.
type NumberRange struct {
	Min, Max float64
	// Step is the grid spacing and the Arrow key step; 0 or less is 1.
	Step float64
	// LargeStep is the PageUp/PageDown and Shift+Arrow step, a multiple of
	// Step; 0 or less is 10 steps.
	LargeStep float64
}

// shape returns r as a value/number range, with its default steps.
func (r NumberRange) shape() number.Range {
	step := 1.0
	if r.Step > 0 && !math.IsInf(r.Step, 0) {
		step = r.Step
	}
	return number.Range{Min: r.Min, Max: r.Max, Step: step, LargeStep: r.LargeStep}
}

// Bounds returns the effective minimum and maximum: NaN bounds open, and a
// Max below Min raised to Min.
func (r NumberRange) Bounds() (lo, hi float64) { return r.shape().Bounds() }

// Precision returns the decimal places results are rounded to: the most of
// Step's, LargeStep's and Min's.
func (r NumberRange) Precision() int { return r.shape().Precision() }

// Clamp limits v to the bounds; NaN becomes the nearest finite value to 0.
func (r NumberRange) Clamp(v float64) float64 {
	if math.IsNaN(v) {
		v = 0
	}
	lo, hi := r.Bounds()
	return number.Clamp(v, lo, hi)
}

// Snap rounds v to the nearest value on the Step grid and clamps it, keeping
// to the highest grid value when Max itself is off the grid.
func (r NumberRange) Snap(v float64) float64 {
	return number.ScrubTo(r.Clamp(v), r.shape(), number.ScrubOptions{NoSnap: true}).Value
}

// StepBy moves v by steps grid steps (negative moves down) and clamps the
// result. A v off the grid first moves to the grid in the step's direction,
// so stepping up from 1.25 by 0.5 gives 1.5. A NaN v gives Snap(0): an empty
// input's first step lands inside the range.
func (r NumberRange) StepBy(v float64, steps int) float64 {
	return number.StepValue(v, steps, r.shape())
}

// LargeStepBy is StepBy with LargeStep.
func (r NumberRange) LargeStepBy(v float64, steps int) float64 {
	return number.StepBy(v, number.Move{Steps: steps, Size: number.SizeLarge}, r.shape(), number.StepOptions{})
}

// Fraction returns where v sits in the bounds from 0 to 1, as Progress, Meter
// and slider thumbs place themselves; it is 0 for an empty or unbounded range.
func (r NumberRange) Fraction(v float64) float64 {
	lo, hi := r.Bounds()
	return number.FractionOf(r.Clamp(v), lo, hi, number.Scale{})
}

// Percent is Fraction scaled to 0 through 100.
func (r NumberRange) Percent(v float64) float64 { return r.Fraction(v) * 100 }

// FromFraction returns the snapped value at fraction f (clamped to 0..1) of
// the bounds, as a slider track press or drag maps a position to a value.
func (r NumberRange) FromFraction(f float64) float64 {
	lo, hi := r.Bounds()
	if math.IsInf(lo, 0) || math.IsInf(hi, 0) {
		return r.Snap(0)
	}
	return r.Snap(number.ValueAt(f, lo, hi, number.Scale{}))
}

// Key returns the value a key press moves v to, and whether the key is one a
// numeric control takes: Up (and Right, mirrored in RTL) steps up, Down (and
// Left) steps down, Shift with them or PageUp/PageDown takes a large step,
// and Home/End go to finite Min/Max. axis limits the arrows to one direction;
// a key held with Control, Alt or the platform key is not taken.
// number.StepFromKey also takes Alt for a small step and an input method's
// composition into account.
func (r NumberRange) Key(ev core.KeyEvent, v float64, axis Axis, rtl bool) (float64, bool) {
	if ev.Modifiers.Alt {
		return v, false
	}
	arrows := number.ArrowsBoth
	switch axis {
	case AxisHorizontal:
		arrows = number.ArrowsHorizontal
	case AxisVertical:
		arrows = number.ArrowsVertical
	}
	m, ok := number.StepFromKey(ev, number.KeyOptions{Arrows: arrows, RTL: rtl})
	if !ok {
		return v, false
	}
	lo, hi := r.Bounds()
	if m.Bound == number.BoundMin && math.IsInf(lo, 0) || m.Bound == number.BoundMax && math.IsInf(hi, 0) {
		return v, false
	}
	return number.StepBy(v, m, r.shape(), number.StepOptions{}), true
}

// NumberFormat formats and parses numbers locale-neutrally: an ASCII "." as
// the decimal point, no grouping, and "-" (or U+2212) for negatives. For a
// language's digits and separators, use value/number's FormatNumber and
// ParseNumber with the language.
type NumberFormat struct {
	// Decimals fixes the digits after the point; a negative Decimals shows
	// the shortest form that reads back as the same value.
	Decimals int
	// Percent shows a fraction as hundredths, 0.25 as "25%", and Parse reads
	// "25%" or "25" back as 0.25.
	Percent bool
}

func (f NumberFormat) options() number.FormatOptions {
	return number.FormatOptions{Decimals: f.Decimals, Percent: f.Percent}
}

// Format returns v as text; NaN and infinities are "".
func (f NumberFormat) Format(v float64) string { return number.FormatNumber(v, "", f.options()) }

// Parse reads text as Format writes it, around spaces and with an optional
// leading "+"; it reports false for anything else, an exponent, "Inf" or an
// empty text included.
func (f NumberFormat) Parse(text string) (float64, bool) {
	return number.ParseNumber(text, "", f.options())
}

// Partial reports whether text could become a number as the user types on:
// "", "-", "." and "1." are partial, "1-" and "a" are not.
func (f NumberFormat) Partial(text string) bool {
	return number.IsPartialNumber(text, "", f.options())
}
