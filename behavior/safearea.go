package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// DefaultSafeAreaTimeout is how long a SafeArea waits for the pointer to
// reach its target when SafeAreaOptions.Timeout is zero.
const DefaultSafeAreaTimeout = 300 * time.Millisecond

// SafeAreaOptions configures a SafeArea.
type SafeAreaOptions struct {
	// Timeout is how long the area holds once started before OnExpire
	// runs, so a pointer resting inside it does not keep it forever;
	// DefaultSafeAreaTimeout when zero.
	Timeout time.Duration
	// OnExpire runs when the area times out before the pointer reached
	// the target or left the area.
	OnExpire func()
}

// SafeArea is the triangle between where the pointer left a submenu's
// trigger and the submenu's near edge: while the pointer crosses it on
// its way to the submenu, moving diagonally over the trigger's siblings,
// the submenu stays open and the siblings do not take the hover. It
// expires after Timeout, and pending timers stop when the owning scope is
// cleaned up.
type SafeArea struct {
	cx     *core.Scope
	opts   SafeAreaOptions
	apex   core.Point
	target core.Bounds
	active bool
	run    int
	stop   func() bool
}

// NewSafeArea creates an inactive SafeArea owned by cx.
func NewSafeArea(cx *core.Scope, opts SafeAreaOptions) *SafeArea {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultSafeAreaTimeout
	}
	s := &SafeArea{cx: cx, opts: opts}
	cx.Cleanup(s.halt)
	return s
}

// Start activates the area from apex, where the pointer left the trigger,
// to target, the submenu's bounds, both in surface points, restarting its
// timeout.
func (s *SafeArea) Start(apex core.Point, target core.Bounds) {
	s.halt()
	s.apex, s.target, s.active = apex, target, true
	run := s.run
	s.cx.Run(func() {
		s.stop = s.cx.AfterFunc(s.opts.Timeout, func() {
			s.stop = nil
			if run != s.run || !s.active || s.cx.Disposed() {
				return
			}
			s.active = false
			if s.opts.OnExpire != nil {
				s.opts.OnExpire()
			}
		})
	})
}

// Stop deactivates the area without OnExpire, as when the pointer reached
// the submenu.
func (s *SafeArea) Stop() {
	s.halt()
	s.active = false
}

func (s *SafeArea) halt() {
	s.run++
	if s.stop != nil {
		stop := s.stop
		s.stop = nil
		stop()
	}
}

// Active reports whether the area holds.
func (s *SafeArea) Active() bool { return s.active }

// Contains reports whether the area is active and p, in surface points,
// lies inside it.
func (s *SafeArea) Contains(p core.Point) bool {
	return s.active && InSafeArea(s.apex, s.target, p)
}

// safeAreaSlack widens the triangle's apex, so a pointer that wobbles
// back over the trigger's edge as it leaves stays inside.
const safeAreaSlack core.Points = 4

// InSafeArea reports whether p lies in the triangle from apex to the edge
// of target facing it, or inside target: the path a pointer takes from a
// trigger at apex to a submenu at target.
func InSafeArea(apex core.Point, target core.Bounds, p core.Point) bool {
	if contains(target, p) {
		return true
	}
	left, right := target.Origin.X, target.Origin.X+target.Size.Width
	top, bottom := target.Origin.Y, target.Origin.Y+target.Size.Height
	edge := left
	back := -safeAreaSlack
	if apex.X > (left+right)/2 {
		edge, back = right, safeAreaSlack
	}
	a := core.Point{X: apex.X + back, Y: apex.Y}
	b := core.Point{X: edge, Y: top}
	c := core.Point{X: edge, Y: bottom}
	d1, d2, d3 := cross(p, a, b), cross(p, b, c), cross(p, c, a)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func cross(p, a, b core.Point) core.Points {
	return (p.X-b.X)*(a.Y-b.Y) - (a.X-b.X)*(p.Y-b.Y)
}
