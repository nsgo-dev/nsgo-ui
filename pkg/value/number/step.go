package number

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Size is which of a range's steps a move takes.
type Size uint8

const (
	// SizeStep is Range.Step.
	SizeStep Size = iota
	// SizeLarge is Range.LargeStep.
	SizeLarge
	// SizeSmall is Range.SmallStep.
	SizeSmall
)

// Bound is an end of a range a move goes to.
type Bound uint8

const (
	// NoBound is a move by steps.
	NoBound Bound = iota
	// BoundMin is the range's Min.
	BoundMin
	// BoundMax is the highest grid value in the range (Range.MaxOnGrid).
	BoundMax
)

// Move is a change of a value a key asks for: Steps steps of Size up
// (positive) or down, or to a Bound. A control applies it with StepBy, or
// treats a bound its own way, as a slider thumb stops at its neighbor.
type Move struct {
	Steps int
	Size  Size
	Bound Bound
}

// Arrows is which arrow keys a control takes.
type Arrows uint8

const (
	// ArrowsBoth takes all four arrow keys.
	ArrowsBoth Arrows = iota
	// ArrowsVertical takes Up and Down, leaving Left and Right to a text
	// caret, as a number field does.
	ArrowsVertical
	// ArrowsHorizontal takes Left and Right, leaving Up and Down to the
	// page, as a timeline in a list of tracks does.
	ArrowsHorizontal
)

// KeyOptions configures StepFromKey.
type KeyOptions struct {
	// Arrows limits the arrow keys taken.
	Arrows Arrows
	// RTL mirrors Left and Right, for a horizontal control in a
	// right-to-left layout.
	RTL bool
	// Composing is whether an input method is composing in the control's
	// text field (core.Input.OnComposition); no key is taken while it is.
	Composing bool
}

// StepFromKey returns the move a key press asks of a slider or spin button,
// as the WAI-ARIA patterns map them, and whether the key is one it takes: Up
// and Right step up, Down and Left step down (Left and Right mirrored in
// RTL), Shift with them takes the large step and Alt the small one,
// PageUp and PageDown take the large step, and Home and End go to the
// bounds. A key held with Control or the platform key, or pressed while an
// input method composes, is not taken.
func StepFromKey(ev core.KeyEvent, opts KeyOptions) (Move, bool) {
	m := ev.Modifiers
	if m.Control || m.Platform || opts.Composing {
		return Move{}, false
	}
	size := SizeStep
	switch {
	case m.Shift:
		size = SizeLarge
	case m.Alt:
		size = SizeSmall
	}
	vertical := opts.Arrows != ArrowsHorizontal
	horizontal := opts.Arrows != ArrowsVertical
	right := 1
	if opts.RTL {
		right = -1
	}
	switch ev.Key {
	case "up":
		if vertical {
			return Move{Steps: 1, Size: size}, true
		}
	case "down":
		if vertical {
			return Move{Steps: -1, Size: size}, true
		}
	case "right":
		if horizontal {
			return Move{Steps: right, Size: size}, true
		}
	case "left":
		if horizontal {
			return Move{Steps: -right, Size: size}, true
		}
	case "pageup":
		return Move{Steps: 1, Size: SizeLarge}, true
	case "pagedown":
		return Move{Steps: -1, Size: SizeLarge}, true
	case "home":
		return Move{Bound: BoundMin}, true
	case "end":
		return Move{Bound: BoundMax}, true
	}
	return Move{}, false
}

// StepOptions configures StepBy.
type StepOptions struct {
	// NoSnap ignores the range's snap points; values still land on the
	// grid.
	NoSnap bool
}

// StepBy applies m to v in r and clamps the result. A step stops at the
// first snap point it reaches ahead, and leaves a point it sits on freely. A
// move to an open bound keeps v. A NaN or infinite v steps from 0, so an
// empty field's first step lands inside the range.
func StepBy(v float64, m Move, r Range, opts StepOptions) float64 {
	switch m.Bound {
	case BoundMin:
		if lo, _ := r.Bounds(); !math.IsInf(lo, 0) {
			return lo
		}
		return v
	case BoundMax:
		if hi := r.MaxOnGrid(); !math.IsInf(hi, 0) {
			return hi
		}
		return v
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return grid{r, r.step()}.snap(0)
	}
	g, by := grid{r, r.step()}, r.keyStep()
	switch m.Size {
	case SizeLarge:
		by = r.largeStep()
	case SizeSmall:
		by = r.smallStep()
		if by < g.step {
			g.step = by
		}
	}
	out := g.move(v, float64(m.Steps), by)
	if opts.NoSnap || m.Steps == 0 {
		return out
	}
	points := r.points()
	if m.Steps > 0 {
		for _, p := range points {
			if p > v && p < out {
				return p
			}
		}
	} else {
		for i := len(points) - 1; i >= 0; i-- {
			if p := points[i]; p < v && p > out {
				return p
			}
		}
	}
	return out
}

// StepValue moves v by steps Steps (negative moves down) as StepBy does: an
// off-grid v first moves onto the grid ahead, so stepping up from 3.3 by
// 0.25 gives 3.5.
func StepValue(v float64, steps int, r Range) float64 {
	return StepBy(v, Move{Steps: steps}, r, StepOptions{})
}

// ScrubOptions configures ScrubTo.
type ScrubOptions struct {
	// NoSnap ignores the snap points, as for a typed number or while a
	// modifier is held; values still land on the grid.
	NoSnap bool
	// Ease, when set, pulls a value near a point toward it instead of
	// jumping onto it: by Ease(closeness) of the way, where closeness is 0
	// at the threshold and 1 on the point. EaseLinear is the plain pull.
	Ease func(closeness float64) float64
}

// EaseLinear pulls a value toward a snap point in proportion to how near it
// is.
func EaseLinear(t float64) float64 { return t }

// Scrub is where ScrubTo puts a value.
type Scrub struct {
	// Value is the value to show while dragging.
	Value float64
	// Point is the snap point the value is pulled to, valid when Snapped;
	// a release commits it.
	Point   float64
	Snapped bool
}

// Committed returns the value a release commits: the point when snapped,
// else Value.
func (s Scrub) Committed() float64 {
	if s.Snapped {
		return s.Point
	}
	return s.Value
}

// ScrubTo puts v, as a drag or a typed number gives it, in r: clamped and on
// the grid, or onto the nearest snap point within the threshold. With Ease
// it moves toward the point rather than onto it, off the grid. NaN gives
// NaN.
func ScrubTo(v float64, r Range, opts ScrubOptions) Scrub {
	if math.IsNaN(v) {
		return Scrub{Value: v}
	}
	out := Scrub{Value: grid{r, r.step()}.snap(v)}
	if opts.NoSnap {
		return out
	}
	v = r.clamp(v)
	best := math.Inf(1)
	for _, p := range r.points() {
		if d := math.Abs(v - p); d <= r.Snap.Threshold && d < best {
			best, out.Point, out.Snapped = d, p, true
		}
	}
	if !out.Snapped {
		return out
	}
	if opts.Ease == nil || r.Snap.Threshold <= 0 {
		out.Value = out.Point
		return out
	}
	closeness := Clamp(opts.Ease(1-best/r.Snap.Threshold), 0, 1)
	out.Value = r.clamp(v + (out.Point-v)*closeness)
	return out
}
