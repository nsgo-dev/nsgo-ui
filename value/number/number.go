package number

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// MaxDecimals caps the precision results keep, past which a float64 has no
// decimal digits left to keep.
const MaxDecimals = 15

// Range is the shape of a numeric control's value: its bounds, the step grid
// values land on, the steps keys take, and the points a value snaps to.
//
// The grid starts at Min, or at 0 when Min is not finite; results are rounded
// to the decimals of the steps and Min, so 0.1 + 0.2 lands on 0.3. A Max
// below Min collapses the range to Min, and a NaN bound is an open end. Use
// math.Inf for an unbounded side.
type Range struct {
	Min, Max float64
	// Step is the grid spacing and the Arrow key step. 0 or less is no grid:
	// values stay where they are within the bounds, and a step moves a
	// hundredth of a bounded range, or 1.
	Step float64
	// LargeStep is the Shift+Arrow and PageUp/PageDown step; 0 or less is
	// 10 steps.
	LargeStep float64
	// SmallStep is the Alt+Arrow step; 0 or less is 1 step. A SmallStep
	// below Step is its own finer grid for the small steps.
	SmallStep float64
	// Snap pulls values near its points onto them.
	Snap Snap
}

// Snap is the points a range's values snap to, such as the marks of a slider.
type Snap struct {
	// Points are the values to snap to; points outside the bounds are
	// ignored.
	Points []float64
	// Threshold is how near, in the value's units, a value snaps to a
	// point, inclusive. 0 snaps only a value on the point, though steps
	// still stop at it.
	Threshold float64
}

// Bounds returns the effective minimum and maximum: NaN bounds open, and a
// Max below Min raised to Min.
func (r Range) Bounds() (lo, hi float64) {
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

// step returns the grid spacing, 0 for no grid.
func (r Range) step() float64 {
	if positive(r.Step) {
		return r.Step
	}
	return 0
}

// keyStep returns what a step moves: Step, or without a grid a hundredth of
// a bounded range, or 1.
func (r Range) keyStep() float64 {
	if s := r.step(); s > 0 {
		return s
	}
	lo, hi := r.Bounds()
	if !math.IsInf(lo, 0) && !math.IsInf(hi, 0) && hi > lo {
		return (hi - lo) / 100
	}
	return 1
}

func (r Range) largeStep() float64 {
	step := r.keyStep()
	if positive(r.LargeStep) {
		return math.Max(step, r.LargeStep)
	}
	return 10 * step
}

func (r Range) smallStep() float64 {
	if positive(r.SmallStep) {
		return r.SmallStep
	}
	return r.keyStep()
}

func positive(v float64) bool { return v > 0 && !math.IsInf(v, 0) }

func (r Range) base() float64 {
	lo, _ := r.Bounds()
	if math.IsInf(lo, 0) {
		return 0
	}
	return lo
}

// Precision returns the decimal places results are rounded to: the most of
// Step's, LargeStep's, SmallStep's and Min's.
func (r Range) Precision() int {
	p := max(DecimalsOf(r.step()), DecimalsOf(r.base()))
	if positive(r.LargeStep) {
		p = max(p, DecimalsOf(r.LargeStep))
	}
	if positive(r.SmallStep) {
		p = max(p, DecimalsOf(r.SmallStep))
	}
	return p
}

// MaxOnGrid returns the highest value on the grid within the bounds: 9 for
// Min 1, Max 10 and Step 2. It is Max for a range without a grid, and
// +Inf for one without a finite Max.
func (r Range) MaxOnGrid() float64 {
	_, hi := r.Bounds()
	if math.IsInf(hi, 0) || r.step() == 0 {
		return hi
	}
	g := grid{r, r.step()}
	return g.at(math.Floor(g.steps(hi)))
}

// points returns the snap points within the bounds, ascending.
func (r Range) points() []float64 {
	lo, hi := r.Bounds()
	var out []float64
	for _, p := range r.Snap.Points {
		if p >= lo && p <= hi {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// grid is a range's step grid of spacing step, 0 for none.
type grid struct {
	r    Range
	step float64
}

// steps counts the steps from the grid's base to v, rounded to 15
// significant digits so 0.3/0.1 counts 3.
func (g grid) steps(v float64) float64 {
	q := (v - g.r.base()) / g.step
	q, _ = strconv.ParseFloat(strconv.FormatFloat(q, 'g', 15, 64), 64)
	return q
}

// at returns the value k steps above the base, inside the bounds.
func (g grid) at(k float64) float64 {
	lo, hi := g.r.Bounds()
	if !math.IsInf(hi, 0) {
		k = math.Min(k, math.Floor(g.steps(hi)))
	}
	if !math.IsInf(lo, 0) {
		k = math.Max(k, 0)
	}
	return RoundTo(g.r.base()+k*g.step, g.r.Precision())
}

// snap clamps v and rounds it to the nearest grid value.
func (g grid) snap(v float64) float64 {
	v = g.r.clamp(v)
	if math.IsInf(v, 0) || g.step == 0 {
		return v
	}
	return g.at(math.Round(g.steps(v)))
}

// move moves v by steps steps of by on the grid and clamps the result. A v
// off the grid first moves to the grid in the step's direction.
func (g grid) move(v, steps, by float64) float64 {
	if steps == 0 {
		return g.snap(v)
	}
	if g.step == 0 {
		return g.r.clamp(RoundTo(v+steps*by, max(g.r.Precision(), DecimalsOf(by), DecimalsOf(v))))
	}
	q := g.steps(v)
	n := by / g.step
	var k float64
	switch {
	case q == math.Trunc(q):
		k = q + steps*n
	case steps > 0:
		k = math.Ceil(q) + (steps*n - 1)
	default:
		k = math.Floor(q) + (steps*n + 1)
	}
	return g.snap(g.at(math.Round(k)))
}

// clamp limits v to the bounds; NaN stays NaN.
func (r Range) clamp(v float64) float64 {
	lo, hi := r.Bounds()
	return Clamp(v, lo, hi)
}

// Clamp limits v to lo through hi: 10 for 14 in 0 through 10. A hi below lo
// is lo, and NaN stays NaN.
func Clamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return v
	}
	if hi < lo {
		hi = lo
	}
	return math.Min(math.Max(v, lo), hi)
}

// Wrap folds v into lo through hi, hi excluded, as hues, angles and clock
// faces loop: 10 for 370 and 345 for -15 in 0 through 360. A hi not above
// lo gives lo, and NaN, infinite v or bounds give NaN.
func Wrap(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || math.IsNaN(lo) || math.IsNaN(hi) || math.IsInf(lo, 0) || math.IsInf(hi, 0) {
		return math.NaN()
	}
	if hi <= lo {
		return lo
	}
	span := hi - lo
	m := math.Mod(v-lo, span)
	if m < 0 {
		m += span
	}
	out := RoundTo(lo+m, max(DecimalsOf(v), DecimalsOf(lo), DecimalsOf(hi)))
	if out >= hi {
		return lo
	}
	return out
}

// RoundTo rounds v to decimals places, removing floating-point noise:
// 0.3 for 0.1 + 0.2 to 2 places. It rounds through v's decimal text, which
// keeps clear of the overflow and drift of scaling by a power of ten;
// decimals is limited to 0 through MaxDecimals.
func RoundTo(v float64, decimals int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	decimals = min(max(decimals, 0), MaxDecimals)
	out, err := strconv.ParseFloat(strconv.FormatFloat(v, 'f', decimals, 64), 64)
	if err != nil {
		return v
	}
	if out == 0 {
		return 0
	}
	return out
}

// DecimalsOf returns the decimal places of v's shortest form, up to
// MaxDecimals: 2 for 0.25, 0 for 3 and for NaN or infinities.
func DecimalsOf(v float64) int {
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
	return min(max(frac-e, 0), MaxDecimals)
}
