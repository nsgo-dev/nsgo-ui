package behavior

import (
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// maxDecimals caps the precision NumberRange keeps, past which a float64 has
// no decimal digits left to keep.
const maxDecimals = 15

// NumberRange is the value math of numeric inputs, sliders, progress bars and
// meters: clamping to Min and Max, snapping to the Step grid without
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

// Bounds returns the effective minimum and maximum: NaN bounds open, and a
// Max below Min raised to Min.
func (r NumberRange) Bounds() (lo, hi float64) {
	lo, hi = r.Min, r.Max
	if math.IsNaN(lo) {
		lo = math.Inf(-1)
	}
	if math.IsNaN(hi) {
		hi = math.Inf(1)
	}
	if hi < lo {
		hi = lo
	}
	return lo, hi
}

func (r NumberRange) step() float64 {
	if r.Step > 0 && !math.IsInf(r.Step, 0) {
		return r.Step
	}
	return 1
}

func (r NumberRange) largeStep() float64 {
	step := r.step()
	if r.LargeStep > 0 && !math.IsInf(r.LargeStep, 0) {
		return math.Max(step, r.LargeStep)
	}
	return 10 * step
}

func (r NumberRange) base() float64 {
	lo, _ := r.Bounds()
	if math.IsInf(lo, 0) {
		return 0
	}
	return lo
}

// Precision returns the decimal places results are rounded to: the most of
// Step's, LargeStep's and Min's.
func (r NumberRange) Precision() int {
	p := max(decimalsOf(r.step()), decimalsOf(r.base()))
	if r.LargeStep > 0 {
		p = max(p, decimalsOf(r.LargeStep))
	}
	return p
}

// Clamp limits v to the bounds; NaN becomes the nearest finite value to 0.
func (r NumberRange) Clamp(v float64) float64 {
	lo, hi := r.Bounds()
	if math.IsNaN(v) {
		v = 0
	}
	return math.Min(math.Max(v, lo), hi)
}

// Snap rounds v to the nearest value on the Step grid and clamps it, keeping
// to the highest grid value when Max itself is off the grid.
func (r NumberRange) Snap(v float64) float64 {
	v = r.Clamp(v)
	if math.IsInf(v, 0) {
		return v
	}
	return r.onGrid(math.Round(r.stepsFromBase(v)))
}

// StepBy moves v by steps grid steps (negative moves down) and clamps the
// result. A v off the grid first moves to the grid in the step's direction,
// so stepping up from 1.25 by 0.5 gives 1.5. A NaN v gives Snap(0): an empty
// input's first step lands inside the range.
func (r NumberRange) StepBy(v float64, steps int) float64 {
	return r.move(v, float64(steps), r.step())
}

// LargeStepBy is StepBy with LargeStep.
func (r NumberRange) LargeStepBy(v float64, steps int) float64 {
	return r.move(v, float64(steps), r.largeStep())
}

func (r NumberRange) move(v, steps, by float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return r.Snap(0)
	}
	if steps == 0 {
		return r.Snap(v)
	}
	step := r.step()
	q := r.stepsFromBase(v)
	n := by / step
	var k float64
	switch {
	case q == math.Trunc(q):
		k = q + steps*n
	case steps > 0:
		k = math.Ceil(q) + (steps*n - 1)
	default:
		k = math.Floor(q) + (steps*n + 1)
	}
	return r.Snap(r.onGrid(math.Round(k)))
}

// stepsFromBase counts the steps from the grid's base to v, rounded to 15
// significant digits so 0.3/0.1 counts 3.
func (r NumberRange) stepsFromBase(v float64) float64 {
	q := (v - r.base()) / r.step()
	q, _ = strconv.ParseFloat(strconv.FormatFloat(q, 'g', 15, 64), 64)
	return q
}

// onGrid returns the value k steps above the base, inside the bounds.
func (r NumberRange) onGrid(k float64) float64 {
	lo, hi := r.Bounds()
	if !math.IsInf(hi, 0) {
		k = math.Min(k, math.Floor(r.stepsFromBase(hi)))
	}
	if !math.IsInf(lo, 0) {
		k = math.Max(k, 0)
	}
	return roundTo(r.base()+k*r.step(), r.Precision())
}

// Fraction returns where v sits in the bounds from 0 to 1, as Progress, Meter
// and slider thumbs place themselves; it is 0 for an empty or unbounded range.
func (r NumberRange) Fraction(v float64) float64 {
	lo, hi := r.Bounds()
	if math.IsInf(lo, 0) || math.IsInf(hi, 0) || hi <= lo {
		return 0
	}
	return (r.Clamp(v) - lo) / (hi - lo)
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
	if math.IsNaN(f) {
		f = 0
	}
	f = math.Min(math.Max(f, 0), 1)
	return r.Snap(lo + f*(hi-lo))
}

// Key returns the value a key press moves v to, and whether the key is one a
// numeric control takes: Up (and Right, mirrored in RTL) steps up, Down (and
// Left) steps down, Shift with them or PageUp/PageDown takes a large step,
// and Home/End go to finite Min/Max. axis limits the arrows to one direction;
// a key held with Control, Alt or the platform key is not taken.
func (r NumberRange) Key(ev core.KeyEvent, v float64, axis Axis, rtl bool) (float64, bool) {
	m := ev.Modifiers
	if m.Control || m.Alt || m.Platform {
		return v, false
	}
	stepBy := r.StepBy
	if m.Shift {
		stepBy = r.LargeStepBy
	}
	horizontal := axis == AxisBoth || axis == AxisHorizontal
	vertical := axis == AxisBoth || axis == AxisVertical
	right := 1
	if rtl {
		right = -1
	}
	switch ev.Key {
	case "up":
		if vertical {
			return stepBy(v, 1), true
		}
	case "down":
		if vertical {
			return stepBy(v, -1), true
		}
	case "right":
		if horizontal {
			return stepBy(v, right), true
		}
	case "left":
		if horizontal {
			return stepBy(v, -right), true
		}
	case "pageup":
		return r.LargeStepBy(v, 1), true
	case "pagedown":
		return r.LargeStepBy(v, -1), true
	case "home":
		if lo, _ := r.Bounds(); !math.IsInf(lo, 0) {
			return lo, true
		}
	case "end":
		if _, hi := r.Bounds(); !math.IsInf(hi, 0) {
			return r.Snap(hi), true
		}
	}
	return v, false
}

// NumberFormat formats and parses numbers locale-neutrally: an ASCII "." as
// the decimal point, no grouping, and "-" (or U+2212) for negatives.
type NumberFormat struct {
	// Decimals fixes the digits after the point; a negative Decimals shows
	// the shortest form that reads back as the same value.
	Decimals int
	// Percent shows a fraction as hundredths, 0.25 as "25%", and Parse reads
	// "25%" or "25" back as 0.25.
	Percent bool
}

// Format returns v as text; NaN and infinities are "".
func (f NumberFormat) Format(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	if f.Percent {
		v *= 100
	}
	var s string
	if f.Decimals < 0 {
		s = strconv.FormatFloat(roundTo(v, maxDecimals), 'f', -1, 64)
	} else {
		s = strconv.FormatFloat(v, 'f', min(f.Decimals, maxDecimals), 64)
	}
	if strings.Trim(s, "-0.") == "" {
		s = strings.TrimPrefix(s, "-")
	}
	if f.Percent {
		s += "%"
	}
	return s
}

// Parse reads text as Format writes it, around spaces and with an optional
// leading "+"; it reports false for anything else, an exponent, "Inf" or an
// empty text included.
func (f NumberFormat) Parse(text string) (float64, bool) {
	s, ok := f.number(text)
	if !ok || !hasDigit(s) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	if f.Percent {
		v = roundTo(v/100, maxDecimals)
	}
	return v, true
}

// Partial reports whether text could become a number as the user types on:
// "", "-", "." and "1." are partial, "1-" and "a" are not.
func (f NumberFormat) Partial(text string) bool {
	_, ok := f.number(text)
	return ok
}

// number normalizes text to strconv's syntax, reporting whether it is a
// number or the start of one.
func (f NumberFormat) number(text string) (string, bool) {
	s := strings.TrimSpace(text)
	if f.Percent {
		s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	}
	s = strings.Replace(s, "−", "-", 1)
	body := strings.TrimLeft(s, "+-")
	if len(s)-len(body) > 1 {
		return "", false
	}
	dot := false
	for _, c := range body {
		switch {
		case c >= '0' && c <= '9':
		case c == '.' && !dot:
			dot = true
		default:
			return "", false
		}
	}
	return strings.TrimPrefix(s, "+"), true
}

func hasDigit(s string) bool {
	return strings.ContainsAny(s, "0123456789")
}

// decimalsOf returns the decimal places of v's shortest form, up to
// maxDecimals.
func decimalsOf(v float64) int {
	if math.IsNaN(v) || math.IsInf(v, 0) || v == math.Trunc(v) {
		return 0
	}
	s := strconv.FormatFloat(math.Abs(v), 'e', -1, 64)
	mant, exp, _ := strings.Cut(s, "e")
	e, _ := strconv.Atoi(exp)
	frac := 0
	if _, after, ok := strings.Cut(mant, "."); ok {
		frac = len(after)
	}
	return min(max(frac-e, 0), maxDecimals)
}

// roundTo rounds v to decimals places through its decimal text, which keeps
// clear of the overflow and drift of scaling by a power of ten.
func roundTo(v float64, decimals int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	out, err := strconv.ParseFloat(strconv.FormatFloat(v, 'f', decimals, 64), 64)
	if err != nil {
		return v
	}
	if out == 0 {
		return 0
	}
	return out
}
