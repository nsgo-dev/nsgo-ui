package drawer

import (
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// SnapPoint is a place a drawer's panel rests at, measured as how much of
// the panel shows from its Side: a fraction of the window, a length in
// points or the panel's content. Make one with Fraction, Pt or
// SnapContent; the zero SnapPoint is none, which a Root reads as its
// default. SnapPoints compare with ==.
type SnapPoint struct {
	kind  snapKind
	value float64
}

type snapKind uint8

const (
	snapNone snapKind = iota
	snapFraction
	snapPoints
	snapContent
)

// Fraction is the snap point showing f of the window along the drawer's
// axis, 0.5 for half of it; the panel shows whole when it is shorter.
func Fraction(f float64) SnapPoint { return SnapPoint{kind: snapFraction, value: f} }

// Pt is the snap point showing p points of the panel.
func Pt(p core.Points) SnapPoint { return SnapPoint{kind: snapPoints, value: float64(p)} }

// SnapContent is the snap point showing the panel's content, for a panel
// taller than what it holds.
var SnapContent = SnapPoint{kind: snapContent}

// IsZero reports whether s is no snap point.
func (s SnapPoint) IsZero() bool { return s.kind == snapNone }

// String returns "50%" for Fraction(0.5), "200pt" for Pt(200), "content"
// for SnapContent and "" for none: the snap point's name for agents.
func (s SnapPoint) String() string {
	switch s.kind {
	case snapFraction:
		return strconv.FormatFloat(s.value*100, 'f', -1, 64) + "%"
	case snapPoints:
		return strconv.FormatFloat(s.value, 'f', -1, 64) + "pt"
	case snapContent:
		return "content"
	}
	return ""
}

// geometry is what a drawer's snap points resolve against: the panel's
// length along its axis, the window's (the layer's) and the content's.
type geometry struct {
	panel, viewport, content core.Points
}

// resolve returns how much of the panel s shows, within the panel's
// length; the panel's whole length for none.
func (g geometry) resolve(s SnapPoint) core.Points {
	var v core.Points
	switch s.kind {
	case snapFraction:
		v = core.Points(s.value) * g.viewport
	case snapPoints:
		v = core.Points(s.value)
	case snapContent:
		v = g.content
		if v <= 0 {
			v = g.panel
		}
	default:
		v = g.panel
	}
	return min(max(v, 0), g.panel)
}

// stop is a snap point and how much of the panel it shows.
type stop struct {
	point SnapPoint
	shown core.Points
}

// stops returns the snap points from the one showing the least to the one
// showing the most; a single stop showing the whole panel without any.
func (g geometry) stops(points []SnapPoint) []stop {
	if len(points) == 0 {
		return []stop{{shown: g.panel}}
	}
	out := make([]stop, len(points))
	for i, p := range points {
		out[i] = stop{p, g.resolve(p)}
	}
	slices.SortStableFunc(out, func(a, b stop) int {
		switch {
		case a.shown < b.shown:
			return -1
		case a.shown > b.shown:
			return 1
		}
		return 0
	})
	return out
}

// index returns the place of s among stops, -1 when it is not one.
func index(stops []stop, s SnapPoint) int {
	return slices.IndexFunc(stops, func(st stop) bool { return st.point == s })
}

const (
	// closeThreshold is how far below the smallest snap point, as a part
	// of it, a released panel must come to rest to close.
	closeThreshold = 0.25
	// flickVelocity is how fast, in points per second toward the side, a
	// release below the smallest snap point closes however far it went.
	flickVelocity core.Points = 300
)

// settle decides where a panel released showing shown, moving at speed
// points per second toward its side (negative toward opening), comes to
// rest: the stop nearest to where it would coast to, or closed (-1) when
// it would coast past a quarter of the smallest stop or was flicked toward
// the side below it. A panel that may not close goes to the smallest stop
// instead.
func settle(stops []stop, shown, speed core.Points, canClose bool) int {
	if len(stops) == 0 {
		return -1
	}
	projected := shown - behavior.ProjectDistance(speed, behavior.DecelerationNormal)
	smallest := stops[0].shown
	if canClose && (projected < smallest*(1-closeThreshold) || shown < smallest && speed >= flickVelocity) {
		return -1
	}
	best := 0
	for i, s := range stops {
		if abs(s.shown-projected) < abs(stops[best].shown-projected) {
			best = i
		}
	}
	return best
}

func abs(v core.Points) core.Points {
	if v < 0 {
		return -v
	}
	return v
}
