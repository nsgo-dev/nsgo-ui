package resizable

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// Unit is what a Size counts in.
type Unit uint8

const (
	// UnitPercent is a share of the group's size, its handles left out.
	UnitPercent Unit = iota
	// UnitPoints is points of the group's size.
	UnitPoints
)

// Size is a panel's size: a percent of the group's size (Percent) or a
// number of points (Points). The zero Size is unset.
type Size struct {
	Value float64
	Unit  Unit
	set   bool
}

// Percent returns a size of v percent of the group.
func Percent(v float64) Size { return Size{Value: v, Unit: UnitPercent, set: true} }

// Points returns a size of v points.
func Points(v float64) Size { return Size{Value: v, Unit: UnitPoints, set: true} }

// IsSet reports whether s was made with Percent or Points.
func (s Size) IsSet() bool { return s.set }

// percent returns s in percent of avail points, or fallback while s is
// unset or in points with nothing measured.
func (s Size) percent(avail, fallback float64) float64 {
	switch {
	case !s.set:
		return fallback
	case s.Unit == UnitPoints:
		if avail <= 0 {
			return fallback
		}
		return clamp(s.Value/avail*100, 0, 100)
	}
	return clamp(s.Value, 0, 100)
}

// lower returns s as base.ResizablePanel's MinSize and MinPercent: no
// minimum while it is unset or not above 0.
func (s Size) lower() (core.Points, float32) {
	switch {
	case !s.set || s.Value <= 0:
		return -1, 0
	case s.Unit == UnitPoints:
		return core.Points(s.Value), 0
	}
	return -1, float32(min(s.Value, 100))
}

// upper returns s as base.ResizablePanel's MaxSize and MaxPercent: no
// maximum while it is unset or not below 100 percent.
func (s Size) upper() (core.Points, float32) {
	switch {
	case !s.set:
		return 0, 0
	case s.Unit == UnitPoints:
		return core.Points(max(s.Value, 0)), 0
	case s.Value >= 100:
		return 0, 0
	}
	return 0, float32(max(s.Value, 0))
}

// limits are a panel's constraints in percent.
type limits struct {
	min, max    float64
	collapsible bool
	collapsed   float64
}

// mode is how a resize treats a collapsible panel it shrinks past its
// minimum and a collapsed one it grows.
type mode uint8

const (
	// modePointer collapses past half the way from the minimum to the
	// collapsed size, and expands a collapsed panel past half the way to
	// its minimum, as a drag does.
	modePointer mode = iota
	// modeStep stops at the minimum and collapses from there, and expands
	// at once, as a key step does.
	modeStep
	// modeBound collapses at once, as Home and End do.
	modeBound
)

const epsilon = 1e-6

func clamp(v, lo, hi float64) float64 { return math.Min(math.Max(v, lo), hi) }

func round(v float64) float64 { return math.Round(v*1e4) / 1e4 }

func (l limits) isCollapsed(size float64) bool {
	return l.collapsible && size <= l.collapsed+epsilon && l.collapsed < l.min-epsilon
}

// floor is the smallest size l allows.
func (l limits) floor() float64 {
	if l.collapsible {
		return math.Min(l.collapsed, l.min)
	}
	return l.min
}

// fit clamps v into l: a collapsible panel below half the way to its
// minimum collapses.
func (l limits) fit(v float64) float64 {
	if l.collapsible && v < l.min && v <= l.collapsed+(l.min-l.collapsed)/2 {
		return l.collapsed
	}
	return clamp(v, l.min, l.max)
}

// valid reports whether layout fits lims and adds up to 100.
func valid(layout []float64, lims []limits) bool {
	if len(layout) != len(lims) || len(layout) == 0 {
		return false
	}
	var sum float64
	for _, v := range layout {
		if math.IsNaN(v) || v < 0 {
			return false
		}
		sum += v
	}
	return math.Abs(sum-100) < 0.01
}

// normalize fits each size of layout into lims and makes them add up to
// 100, the panels after the first giving and taking what is left over. It
// returns nil when layout does not have one size a panel.
func normalize(layout []float64, lims []limits) []float64 {
	if len(layout) != len(lims) || len(layout) == 0 {
		return nil
	}
	out := make([]float64, len(layout))
	var sum float64
	for i, v := range layout {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		out[i] = lims[i].fit(v)
		sum += out[i]
	}
	if diff := 100 - sum; diff > epsilon {
		for i := range out {
			if lims[i].isCollapsed(out[i]) {
				continue
			}
			add := math.Min(diff, lims[i].max-out[i])
			out[i] += add
			if diff -= add; diff <= epsilon {
				break
			}
		}
		if diff > epsilon {
			// Every panel is at its maximum: the last one takes the rest.
			out[len(out)-1] += diff
		}
	} else if diff < -epsilon {
		over := -diff
		for i := len(out) - 1; i >= 0; i-- {
			if lims[i].isCollapsed(out[i]) {
				continue
			}
			take := math.Min(over, out[i]-lims[i].min)
			out[i] -= take
			if over -= take; over <= epsilon {
				break
			}
		}
		if over > epsilon {
			out[len(out)-1] = math.Max(out[len(out)-1]-over, 0)
		}
	}
	for i := range out {
		out[i] = round(out[i])
	}
	return out
}

// resize moves the boundary after panel h by delta percent (positive
// toward the end, growing the panels before it) and returns the new
// layout. The panels on the shrinking side give way one after another from
// the boundary, down to their minimum or, if collapsible, to their
// collapsed size as m says; the panels on the growing side take it up one
// after another to their maximum. A change the sides cannot both take is
// cut short; layout comes back unchanged when nothing moves.
func resize(layout []float64, lims []limits, h int, delta float64, m mode) []float64 {
	n := len(layout)
	out := slices.Clone(layout)
	if h < 0 || h >= n-1 || len(lims) != n || math.Abs(delta) < epsilon {
		return out
	}
	var grow, shrink []int
	if delta > 0 {
		for i := h; i >= 0; i-- {
			grow = append(grow, i)
		}
		for i := h + 1; i < n; i++ {
			shrink = append(shrink, i)
		}
	} else {
		for i := h + 1; i < n; i++ {
			grow = append(grow, i)
		}
		for i := h; i >= 0; i-- {
			shrink = append(shrink, i)
		}
	}
	d := math.Abs(delta)

	var capShrink, capGrow float64
	for _, j := range shrink {
		capShrink += math.Max(out[j]-lims[j].floor(), 0)
	}
	first := grow[0]
	need := 0.0
	if lims[first].isCollapsed(out[first]) {
		need = lims[first].min - out[first]
		if m == modePointer && d < need/2 {
			return out
		}
		d = math.Max(d, need)
	}
	for k, j := range grow {
		if k > 0 && lims[j].isCollapsed(out[j]) {
			continue
		}
		capGrow += math.Max(lims[j].max-out[j], 0)
	}
	d = math.Min(d, math.Min(capShrink, capGrow))
	if d < epsilon || d+epsilon < need {
		return out
	}

	rem, taken := d, 0.0
	for _, j := range shrink {
		if rem <= epsilon {
			break
		}
		size, l := out[j], lims[j]
		if l.isCollapsed(size) {
			continue
		}
		room := math.Max(size-l.min, 0)
		if rem <= room+epsilon {
			out[j] -= rem
			taken += rem
			rem = 0
			break
		}
		if l.collapsible && l.collapsed < l.min {
			var collapse bool
			switch m {
			case modePointer:
				collapse = rem-room >= (l.min-l.collapsed)/2
			case modeStep:
				collapse = room <= epsilon
			case modeBound:
				collapse = true
			}
			if collapse {
				t := size - l.collapsed
				out[j] = l.collapsed
				taken += t
				rem -= t
				continue
			}
		}
		out[j] = l.min
		taken += room
		rem -= room
		if m == modeStep && room > epsilon {
			// A step stops at the first minimum it reaches.
			break
		}
	}

	rem = taken
	for k, j := range grow {
		if rem <= epsilon {
			break
		}
		size, l := out[j], lims[j]
		if l.isCollapsed(size) && (k > 0 || rem+epsilon < l.min-size) {
			continue
		}
		add := math.Min(rem, math.Max(l.max-size, 0))
		out[j] += add
		rem -= add
	}
	if rem > 1e-3 {
		// The growing side cannot take what a collapse gave up.
		return slices.Clone(layout)
	}
	for i := range out {
		out[i] = round(out[i])
	}
	return out
}

// sameLayout reports whether a and b hold the same sizes, to a hundredth
// of a percent.
func sameLayout(a, b []float64) bool {
	return slices.EqualFunc(a, b, func(x, y float64) bool { return math.Abs(x-y) < 0.005 })
}
