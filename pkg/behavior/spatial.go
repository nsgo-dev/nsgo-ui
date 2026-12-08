package behavior

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Direction is a way on screen to look for the next item.
type Direction uint8

const (
	DirectionLeft Direction = iota
	DirectionRight
	DirectionUp
	DirectionDown
)

// SpatialOptions configures SpatialMove.
type SpatialOptions struct {
	// Bounds returns an item's rectangle; nil measures its view
	// (Ref.Bounds, in surface points). Rectangles must share one space,
	// with y growing downward.
	Bounds func(ref *core.Ref) (core.Bounds, bool)
	// NoHomeKeys leaves Home and End alone; by default they go to the
	// first and last item in tree order.
	NoHomeKeys bool
}

// SpatialMove returns a RovingOptions.Move that moves the focus to the
// nearest item on screen in the arrow's direction, favoring items straight
// ahead, as in a wrapped grid of cards or a free-form layout. Left is the
// screen's left in right-to-left layouts too; Home and End go by tree
// order. A key with no item that way does nothing.
func SpatialMove(opts SpatialOptions) func(RovingKey) *core.Ref {
	bounds := opts.Bounds
	if bounds == nil {
		bounds = func(ref *core.Ref) (core.Bounds, bool) { return ref.Bounds() }
	}
	return func(k RovingKey) *core.Ref {
		if len(k.Items) == 0 {
			return nil
		}
		var dir Direction
		switch k.Key {
		case "home", "end":
			if opts.NoHomeKeys {
				return nil
			}
			if k.Key == "home" {
				return k.Items[0]
			}
			return k.Items[len(k.Items)-1]
		case "left":
			dir = DirectionLeft
		case "right":
			dir = DirectionRight
		case "up":
			dir = DirectionUp
		case "down":
			dir = DirectionDown
		default:
			return nil
		}
		if k.From == nil {
			return k.Items[0]
		}
		from, ok := bounds(k.From)
		if !ok {
			return nil
		}
		var refs []*core.Ref
		var rects []core.Bounds
		for _, ref := range k.Items {
			if ref == k.From {
				continue
			}
			if b, ok := bounds(ref); ok {
				refs = append(refs, ref)
				rects = append(rects, b)
			}
		}
		if i := NearestInDirection(from, rects, dir); i >= 0 {
			return refs[i]
		}
		return nil
	}
}

// NearestInDirection returns the index of the candidate nearest to from in
// direction dir, or -1 when none lies that way. A candidate lies that way
// when its center and far edge are past from's. Candidates overlapping
// from across the direction (straight ahead) come first, nearest first;
// the others rank by distance ahead plus twice their offset across.
// Points are rectangles of zero size. It moves no focus.
func NearestInDirection(from core.Bounds, candidates []core.Bounds, dir Direction) int {
	f := spanOf(from, dir)
	best, bestAhead := -1, false
	bestScore, bestCenter := math.Inf(1), math.Inf(1)
	for i, c := range candidates {
		s := spanOf(c, dir)
		if s.center <= f.center || s.far <= f.far {
			continue
		}
		dist := math.Max(0, s.near-f.far)
		gap := math.Max(0, math.Max(s.crossStart-f.crossEnd, f.crossStart-s.crossEnd))
		ahead := overlaps(s.crossStart, s.crossEnd, f.crossStart, f.crossEnd)
		score := dist + 2*gap
		center := math.Abs(s.crossCenter - f.crossCenter)
		better := best < 0
		switch {
		case better:
		case ahead != bestAhead:
			better = ahead
		case score != bestScore:
			better = score < bestScore
		default:
			better = center < bestCenter
		}
		if !better {
			continue
		}
		best, bestAhead, bestScore, bestCenter = i, ahead, score, center
	}
	return best
}

// overlaps reports whether [a0, a1] and [b0, b1] share more than an edge,
// or any point when one of them is a point.
func overlaps(a0, a1, b0, b1 float64) bool {
	if a0 == a1 || b0 == b1 {
		return a0 <= b1 && b0 <= a1
	}
	return a0 < b1 && b0 < a1
}

// span is a rectangle along a direction: near and far are its edges
// ahead (growing in the direction), cross its extent across it.
type span struct {
	near, far, center                 float64
	crossStart, crossEnd, crossCenter float64
}

func spanOf(b core.Bounds, dir Direction) span {
	x0, y0 := float64(b.Origin.X), float64(b.Origin.Y)
	x1, y1 := x0+float64(b.Size.Width), y0+float64(b.Size.Height)
	var s span
	switch dir {
	case DirectionRight:
		s = span{near: x0, far: x1, crossStart: y0, crossEnd: y1}
	case DirectionLeft:
		s = span{near: -x1, far: -x0, crossStart: y0, crossEnd: y1}
	case DirectionDown:
		s = span{near: y0, far: y1, crossStart: x0, crossEnd: x1}
	default:
		s = span{near: -y1, far: -y0, crossStart: x0, crossEnd: x1}
	}
	s.center = (s.near + s.far) / 2
	s.crossCenter = (s.crossStart + s.crossEnd) / 2
	return s
}
