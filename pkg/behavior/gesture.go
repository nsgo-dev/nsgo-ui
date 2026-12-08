package behavior

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultVelocityHorizon  = 70 * time.Millisecond
	defaultVelocityStale    = 40 * time.Millisecond
	defaultVelocityMaxSpeed = 8000
	defaultVelocityCapacity = 20
	// DecelerationNormal and DecelerationFast are the rates a fling keeps
	// of its speed each millisecond, as scroll views coast.
	DecelerationNormal = 0.998
	DecelerationFast   = 0.99
	// rubberBandCoefficient is how stiff RubberBand's band is.
	rubberBandCoefficient = 0.55
)

// VelocityTrackerOptions configures a VelocityTracker.
type VelocityTrackerOptions struct {
	// Horizon is how far back samples count toward the velocity; 70 ms
	// when zero.
	Horizon time.Duration
	// Stale is how long without a sample means the pointer stopped, so the
	// velocity is zero; 40 ms when zero.
	Stale time.Duration
	// MaxSpeed caps the velocity's magnitude, in points per second; 8000
	// when zero.
	MaxSpeed core.Points
	// Capacity is how many samples are kept; 20 when zero.
	Capacity int
}

// VelocityTracker estimates a pointer's velocity from its recent
// positions: the movement over the samples within Horizon of the latest,
// zero once the latest is Stale. It is a plain value with no scope.
type VelocityTracker struct {
	opts    VelocityTrackerOptions
	samples []velocitySample
	head    int
}

type velocitySample struct {
	at time.Duration
	p  core.Point
}

// NewVelocityTracker returns a VelocityTracker with opts.
func NewVelocityTracker(opts VelocityTrackerOptions) *VelocityTracker {
	if opts.Horizon <= 0 {
		opts.Horizon = defaultVelocityHorizon
	}
	if opts.Stale <= 0 {
		opts.Stale = defaultVelocityStale
	}
	if opts.MaxSpeed <= 0 {
		opts.MaxSpeed = defaultVelocityMaxSpeed
	}
	if opts.Capacity < 2 {
		opts.Capacity = defaultVelocityCapacity
	}
	return &VelocityTracker{opts: opts, samples: make([]velocitySample, 0, opts.Capacity)}
}

// Add records the pointer at p at time at, measured from any fixed start.
// A sample earlier than the latest starts the tracker over.
func (t *VelocityTracker) Add(at time.Duration, p core.Point) {
	if n := len(t.samples); n > 0 && at < t.at(n-1).at {
		t.Reset()
	}
	s := velocitySample{at: at, p: p}
	if len(t.samples) < t.opts.Capacity {
		t.samples = append(t.samples, s)
		return
	}
	t.samples[t.head] = s
	t.head = (t.head + 1) % len(t.samples)
}

// stale reports whether the latest sample is older than Stale at now.
func (t *VelocityTracker) stale(now time.Duration) bool {
	n := len(t.samples)
	return n > 0 && now-t.at(n-1).at > t.opts.Stale
}

// at returns the i-th sample, oldest first.
func (t *VelocityTracker) at(i int) velocitySample {
	return t.samples[(t.head+i)%len(t.samples)]
}

// Reset forgets every sample.
func (t *VelocityTracker) Reset() {
	t.samples = t.samples[:0]
	t.head = 0
}

// Velocity returns the velocity in points per second at time now: zero
// with fewer than two samples within Horizon or once the latest sample is
// older than Stale, its magnitude capped at MaxSpeed.
func (t *VelocityTracker) Velocity(now time.Duration) core.Point {
	v, _ := t.estimate(now)
	return v
}

// estimate is Velocity, ok false when the samples span no time.
func (t *VelocityTracker) estimate(now time.Duration) (core.Point, bool) {
	n := len(t.samples)
	if n < 2 {
		return core.Point{}, false
	}
	last := t.at(n - 1)
	if now-last.at > t.opts.Stale {
		return core.Point{}, true
	}
	first := last
	for i := n - 2; i >= 0; i-- {
		s := t.at(i)
		if last.at-s.at > t.opts.Horizon {
			break
		}
		first = s
	}
	dt := (last.at - first.at).Seconds()
	if dt <= 0 {
		return core.Point{}, false
	}
	vx := float64(last.p.X-first.p.X) / dt
	vy := float64(last.p.Y-first.p.Y) / dt
	if speed, max := math.Hypot(vx, vy), float64(t.opts.MaxSpeed); speed > max {
		vx, vy = vx*max/speed, vy*max/speed
	}
	return core.Point{X: core.Points(vx), Y: core.Points(vy)}, true
}

// ProjectDistance returns how far a fling at velocity, in points per
// second, coasts before it stops when it keeps decel of its speed each
// millisecond: where a released drawer or carousel would land. A decel
// outside (0, 1) is DecelerationNormal.
func ProjectDistance(velocity core.Points, decel float64) core.Points {
	if decel <= 0 || decel >= 1 {
		decel = DecelerationNormal
	}
	return core.Points(float64(velocity) / 1000 * decel / (1 - decel))
}

// Spring is a damped spring's motion toward its rest, as SolveSpring
// solves it.
type Spring struct {
	omega, zeta float64
	x0, v0      float64
}

// SolveSpring solves a spring released displacement away from its rest at
// velocity per second. Response is the period it would oscillate at
// undamped; damping is the damping ratio, 1 for critical, below for a
// bounce and above for a slower settle. A response of zero or less snaps
// to rest.
func SolveSpring(response time.Duration, damping, displacement, velocity float64) Spring {
	s := Spring{zeta: max(damping, 0), x0: displacement, v0: velocity}
	if response > 0 {
		s.omega = 2 * math.Pi / response.Seconds()
	}
	return s
}

// At returns the spring's displacement from its rest and its velocity per
// second t after its release.
func (s Spring) At(t time.Duration) (position, velocity float64) {
	if s.omega == 0 {
		return 0, 0
	}
	if t <= 0 {
		return s.x0, s.v0
	}
	w, z, x0, v0 := s.omega, s.zeta, s.x0, s.v0
	tt := t.Seconds()
	switch {
	case z < 1:
		wd := w * math.Sqrt(1-z*z)
		a, b := x0, (v0+z*w*x0)/wd
		e := math.Exp(-z * w * tt)
		c, sn := math.Cos(wd*tt), math.Sin(wd*tt)
		position = e * (a*c + b*sn)
		velocity = e * ((b*wd-z*w*a)*c - (a*wd+z*w*b)*sn)
	case z == 1:
		a, b := x0, v0+w*x0
		e := math.Exp(-w * tt)
		position = e * (a + b*tt)
		velocity = e * (b - w*(a+b*tt))
	default:
		r := w * math.Sqrt(z*z-1)
		r1, r2 := -z*w+r, -z*w-r
		c1 := (v0 - r2*x0) / (r1 - r2)
		c2 := x0 - c1
		e1, e2 := math.Exp(r1*tt), math.Exp(r2*tt)
		position = c1*e1 + c2*e2
		velocity = c1*r1*e1 + c2*r2*e2
	}
	return position, velocity
}

// RubberBand returns how far a view dragged distance past its edge moves,
// resisting more the farther it goes and never reaching dimension, the
// size of the view or its scroll view along the drag. The sign of
// distance is kept; a dimension of zero or less does not move.
func RubberBand(distance, dimension core.Points) core.Points {
	if dimension <= 0 || distance == 0 {
		return 0
	}
	d, x := float64(dimension), math.Abs(float64(distance))
	out := (1 - 1/(x*rubberBandCoefficient/d+1)) * d
	if distance < 0 {
		out = -out
	}
	return core.Points(out)
}

// SectorOf returns which of count equal sectors around a center a pointer
// dx, dy away from it points into, as a radial menu picks an item: -1
// within deadZone of the center or with no sectors. Angles go clockwise
// on screen in radians from the right; start is the angle at the middle of
// sector 0, -π/2 for straight up, and the sectors after it go clockwise.
func SectorOf(dx, dy core.Points, count int, deadZone core.Points, start float64) int {
	if count <= 0 || math.Hypot(float64(dx), float64(dy)) < float64(max(deadZone, 0)) {
		return -1
	}
	if dx == 0 && dy == 0 {
		return -1
	}
	width := 2 * math.Pi / float64(count)
	a := math.Atan2(float64(dy), float64(dx)) - start + width/2
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return int(a/width) % count
}
