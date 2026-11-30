package behavior

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
)

// scaleOf reads a zoom Scale option: 1 when nil, not positive or not
// finite.
func scaleOf(cx *core.Scope, scale func() float64) float64 {
	if scale == nil {
		return 1
	}
	s := core.Untracked(cx, scale)
	if s <= 0 || math.IsInf(s, 0) || math.IsNaN(s) {
		return 1
	}
	return s
}

// scalePoint divides a pointer distance on screen by scale.
func scalePoint(p core.Point, scale float64) core.Point {
	if scale == 1 {
		return p
	}
	return core.Point{X: core.Points(float64(p.X) / scale), Y: core.Points(float64(p.Y) / scale)}
}

// snapTo rounds v to the nearest multiple of step; v when step is not
// positive.
func snapTo(v, step core.Points) core.Points {
	if step <= 0 {
		return v
	}
	return core.Points(math.Round(float64(v/step))) * step
}

// clampPoints keeps v within lo and hi; lo wins when they cross.
func clampPoints(v, lo, hi core.Points) core.Points {
	return max(lo, min(v, hi))
}

// formatPoints writes v for an announcement: as short as it reads, at
// most two decimals.
func formatPoints(v core.Points) string {
	return strconv.FormatFloat(math.Round(float64(v)*100)/100, 'f', -1, 64)
}

// formatValue writes v for an announcement, at most two decimals.
func formatValue(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// dataWhen returns the data states of names whose condition holds, for
// withData.
func dataWhen(pairs ...any) func() []string {
	return func() []string {
		var out []string
		for i := 0; i+1 < len(pairs); i += 2 {
			if pairs[i+1].(func() bool)() {
				out = append(out, pairs[i].(string))
			}
		}
		return out
	}
}
