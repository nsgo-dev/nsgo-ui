package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultSwipeDistance core.Points = 50
	defaultSwipeVelocity core.Points = 300
)

// SwipeDirection is a direction a Swipe may go, combined with | to allow
// several. Directions are physical: Left is left in RTL layouts too.
type SwipeDirection uint8

const (
	SwipeLeft SwipeDirection = 1 << iota
	SwipeRight
	SwipeUp
	SwipeDown
)

func (d SwipeDirection) String() string {
	switch d {
	case SwipeLeft:
		return "left"
	case SwipeRight:
		return "right"
	case SwipeUp:
		return "up"
	case SwipeDown:
		return "down"
	}
	return ""
}

// SwipeEvent is a step of a Swipe: the direction it goes, how far along it
// (never negative), and the pointer's raw translation and velocity in points
// and points per second. Projected is where along the direction a release
// now would coast to (ProjectDistance at DecelerationNormal), as a drawer
// picks the snap point it lands on.
type SwipeEvent struct {
	Direction   SwipeDirection
	Distance    core.Points
	Translation core.Point
	Velocity    core.Point
	Projected   core.Points
}

// SwipeOptions configures a Swipe.
type SwipeOptions struct {
	// Directions are the allowed directions; every direction when zero.
	Directions SwipeDirection
	// Distance is how far a release must have gone to commit; 50 points
	// when zero.
	Distance core.Points
	// Velocity is how fast, in points per second toward the direction, a
	// release commits however far it went; 300 when zero.
	Velocity core.Points
	// Threshold is how far a pointer moves before a swipe starts; the
	// platform's pan slop (10 points) when zero.
	Threshold core.Points
	// Disabled blocks swiping while it returns true.
	Disabled func() bool
	// OnSwipeStart runs as a swipe starts along an allowed axis.
	OnSwipeStart func(SwipeEvent)
	// OnSwipeMove runs for each move, as a dismissible view follows it.
	OnSwipeMove func(SwipeEvent)
	// OnSwipe commits a swipe released far or fast enough toward its
	// direction, as a toast or a drawer dismisses with ReasonSwipe.
	OnSwipe func(SwipeEvent)
	// OnSwipeCancel runs for a swipe that snaps back: released short and
	// slow, moving back toward where it started, or canceled by the platform.
	OnSwipeCancel func(SwipeEvent)
}

// Swipe follows a pointer flicking a view toward its allowed directions, for
// swipe-to-dismiss and swipe actions. The swipe locks to the axis it first
// moves along; a release commits when it went Distance or moved at Velocity
// toward the direction, and cancels when it is going back. A
// VelocityTracker follows the pointer's moves: a pointer held still before
// it lifts releases at rest, and where the platform reports no velocity the
// tracker estimates it.
type Swipe struct {
	cx       *core.Scope
	opts     SwipeOptions
	active   *core.Signal[bool]
	distance *core.Signal[core.Points]
	vertical bool
	tracker  *VelocityTracker
	began    time.Time
	last     core.Point
}

// NewSwipe creates a Swipe owned by cx.
func NewSwipe(cx *core.Scope, opts SwipeOptions) *Swipe {
	if opts.Directions == 0 {
		opts.Directions = SwipeLeft | SwipeRight | SwipeUp | SwipeDown
	}
	if opts.Distance <= 0 {
		opts.Distance = defaultSwipeDistance
	}
	if opts.Velocity <= 0 {
		opts.Velocity = defaultSwipeVelocity
	}
	return &Swipe{
		cx:       cx,
		opts:     opts,
		active:   core.NewSignal(cx, false),
		distance: core.NewSignal(cx, core.Points(0)),
		tracker:  NewVelocityTracker(VelocityTrackerOptions{}),
	}
}

// Swiping reports whether a swipe is in progress, tracked inside reactive
// computations.
func (s *Swipe) Swiping() bool { return s.active.Get() }

// Distance returns how far the swipe in progress has gone toward its
// direction, tracked inside reactive computations.
func (s *Swipe) Distance() core.Points { return s.distance.Get() }

func (s *Swipe) horizontal() bool { return s.opts.Directions&(SwipeLeft|SwipeRight) != 0 }
func (s *Swipe) verticalAllowed() bool {
	return s.opts.Directions&(SwipeUp|SwipeDown) != 0
}

// Bind makes v swipeable. With directions on one axis only, a drag along the
// other is left to the scroll views around v.
func (s *Swipe) Bind(v core.View) core.View {
	if v.PanActivation == (core.PanActivation{}) {
		t := s.opts.Threshold
		if t <= 0 {
			t = core.DefaultPanSlop
		}
		switch {
		case s.horizontal() && !s.verticalAllowed():
			v.PanActivation = core.PanActivation{ActiveOffsetX: t, FailOffsetY: t}
		case s.verticalAllowed() && !s.horizontal():
			v.PanActivation = core.PanActivation{ActiveOffsetY: t, FailOffsetX: t}
		case s.opts.Threshold > 0:
			v.PanActivation = core.PanActivation{ActiveOffsetX: t, ActiveOffsetY: t}
		}
	}
	own := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		s.pan(ev)
		if own != nil {
			own(ev)
		}
	}
	return v
}

// track records ev's translation when it moved. A pointer still for longer
// than the tracker's Stale is not moving, whatever the platform reports;
// where the platform reports no velocity, ev gets the tracker's.
func (s *Swipe) track(ev core.PanEvent) core.PanEvent {
	now := s.cx.Now().Sub(s.began)
	if ev.Translation != s.last || ev.Phase == core.GestureBegan {
		s.tracker.Add(now, ev.Translation)
		s.last = ev.Translation
	}
	switch {
	case s.tracker.stale(now):
		ev.Velocity = core.Point{}
	case ev.Velocity == (core.Point{}):
		if v, ok := s.tracker.estimate(now); ok {
			ev.Velocity = v
		}
	}
	return ev
}

// event describes ev along the locked axis.
func (s *Swipe) event(ev core.PanEvent) SwipeEvent {
	along, speed := ev.Translation.X, ev.Velocity.X
	neg, pos := SwipeLeft, SwipeRight
	if s.vertical {
		along, speed = ev.Translation.Y, ev.Velocity.Y
		neg, pos = SwipeUp, SwipeDown
	}
	out := SwipeEvent{Translation: ev.Translation, Velocity: ev.Velocity}
	switch {
	case along < 0 && s.opts.Directions&neg != 0:
		out.Direction, out.Distance = neg, -along
	case along > 0 && s.opts.Directions&pos != 0:
		out.Direction, out.Distance = pos, along
	case speed < 0 && s.opts.Directions&neg != 0:
		out.Direction = neg
	case speed > 0 && s.opts.Directions&pos != 0:
		out.Direction = pos
	}
	if out.Direction != 0 {
		out.Projected = max(out.Distance+ProjectDistance(s.speed(out), DecelerationNormal), 0)
	}
	return out
}

// speed is ev's velocity toward e's direction.
func (s *Swipe) speed(e SwipeEvent) core.Points {
	switch e.Direction {
	case SwipeLeft:
		return -e.Velocity.X
	case SwipeRight:
		return e.Velocity.X
	case SwipeUp:
		return -e.Velocity.Y
	case SwipeDown:
		return e.Velocity.Y
	}
	return 0
}

func (s *Swipe) pan(ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if s.opts.Disabled != nil && core.Untracked(s.cx, s.opts.Disabled) {
			return
		}
		t := ev.Translation
		ax, ay := abs(t.X), abs(t.Y)
		switch {
		case s.horizontal() && (!s.verticalAllowed() || ax >= ay):
			s.vertical = false
		case s.verticalAllowed():
			s.vertical = true
		default:
			return
		}
		s.active.Set(true)
		s.began = s.cx.Now()
		s.tracker.Reset()
		e := s.event(s.track(ev))
		s.distance.Set(e.Distance)
		if s.opts.OnSwipeStart != nil {
			s.opts.OnSwipeStart(e)
		}
		if s.opts.OnSwipeMove != nil {
			s.opts.OnSwipeMove(e)
		}
	case core.GestureChanged:
		if !s.active.GetUntracked() {
			return
		}
		e := s.event(s.track(ev))
		s.distance.Set(e.Distance)
		if s.opts.OnSwipeMove != nil {
			s.opts.OnSwipeMove(e)
		}
	case core.GestureEnded:
		if !s.active.GetUntracked() {
			return
		}
		e := s.event(s.track(ev))
		s.end()
		speed := s.speed(e)
		commit := e.Direction != 0 && speed >= 0 &&
			(e.Distance >= s.opts.Distance || speed >= s.opts.Velocity)
		if commit {
			if s.opts.OnSwipe != nil {
				s.opts.OnSwipe(e)
			}
		} else if s.opts.OnSwipeCancel != nil {
			s.opts.OnSwipeCancel(e)
		}
	case core.GestureCancelled:
		if !s.active.GetUntracked() {
			return
		}
		e := s.event(ev)
		s.end()
		if s.opts.OnSwipeCancel != nil {
			s.opts.OnSwipeCancel(e)
		}
	}
}

func (s *Swipe) end() {
	s.active.Set(false)
	s.distance.Set(0)
}

func abs(v core.Points) core.Points {
	if v < 0 {
		return -v
	}
	return v
}
