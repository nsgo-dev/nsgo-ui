package waterfall

import (
	"math"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
)

// FormatMilliseconds writes v, a time or a duration in milliseconds, for
// locale: "120 ms" below a second, "1.25 s" from one on.
func FormatMilliseconds(v float64, locale string) string {
	opts := number.FormatOptions{Decimals: -1}
	if math.Abs(v) >= 1000 {
		return number.FormatNumber(number.RoundTo(v/1000, 2), locale, opts) + " s"
	}
	return number.FormatNumber(number.RoundTo(v, 1), locale, opts) + " ms"
}

// Ticks returns the round times in r an axis marks, about count of them:
// multiples of 1, 2 or 5 times a power of ten.
func Ticks(r Range, count int) []float64 {
	if r.empty() || count < 1 || math.IsInf(r.Span(), 0) {
		return nil
	}
	raw := r.Span() / float64(count)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step := 10 * mag
	for _, m := range []float64{1, 2, 5} {
		if raw <= m*mag {
			step = m * mag
			break
		}
	}
	var out []float64
	for i := math.Ceil(r.Start / step); i*step <= r.End && len(out) <= 4*count; i++ {
		v := i * step
		if v == 0 {
			v = 0 // no negative zero
		}
		out = append(out, v)
	}
	return out
}
