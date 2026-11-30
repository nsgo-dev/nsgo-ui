package number

import "math"

// Scale maps values to the positions a track shows them at: To maps a value
// into the space positions are linear in, and From maps back. The zero
// Scale is linear.
type Scale struct {
	To, From func(float64) float64
}

// Log is the logarithmic scale, on which each tenfold takes the same
// distance, as a frequency control shows 20 Hz to 20 kHz. It needs a
// positive Min; with a bound of 0 or less, a range is linear.
var Log = Scale{To: math.Log, From: math.Exp}

func (s Scale) usable(lo, hi float64) (to, from func(float64) float64) {
	if s.To == nil || s.From == nil || s.To(lo) == math.Inf(-1) || math.IsNaN(s.To(lo)) || math.IsNaN(s.To(hi)) {
		id := func(v float64) float64 { return v }
		return id, id
	}
	return s.To, s.From
}

// FractionOf returns where v sits from lo to hi on scale, from 0 to 1, as a
// slider thumb or a progress bar places itself: 0.25 for 30 in 0 through
// 120, and a third for 200 in 20 through 20000 on Log. Values outside the
// bounds sit at an end; it is 0 for NaN, for equal or reversed bounds and
// for a bound that is not finite.
func FractionOf(v, lo, hi float64, scale Scale) float64 {
	if math.IsNaN(v) || !finite(lo) || !finite(hi) || hi <= lo {
		return 0
	}
	to, _ := scale.usable(lo, hi)
	a, b := to(lo), to(hi)
	if b == a {
		return 0
	}
	return Clamp((to(Clamp(v, lo, hi))-a)/(b-a), 0, 1)
}

// ValueAt returns the value at position p, from 0 to 1, from lo to hi on
// scale, as a track press or drag maps a position back: 632 halfway from
// 20 to 20000 on Log. p is clamped, and NaN is 0; it does not snap, so pass
// the result through ScrubTo. It is lo for equal or reversed bounds, and 0
// for a bound that is not finite.
func ValueAt(p, lo, hi float64, scale Scale) float64 {
	if !finite(lo) || !finite(hi) {
		return 0
	}
	if hi <= lo {
		return lo
	}
	if math.IsNaN(p) {
		p = 0
	}
	p = Clamp(p, 0, 1)
	switch p {
	case 0:
		return lo
	case 1:
		return hi
	}
	to, from := scale.usable(lo, hi)
	a, b := to(lo), to(hi)
	return Clamp(from(a+p*(b-a)), lo, hi)
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
