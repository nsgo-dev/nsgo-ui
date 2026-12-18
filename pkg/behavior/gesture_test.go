package behavior_test

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

const ms = time.Millisecond

func near(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

type sample struct {
	at   time.Duration
	x, y core.Points
}

func TestVelocityTracker(t *testing.T) {
	for _, tc := range []struct {
		name    string
		opts    behavior.VelocityTrackerOptions
		samples []sample
		now     time.Duration
		want    core.Point
	}{
		{name: "no samples", now: 0},
		{name: "one sample", samples: []sample{{0, 10, 10}}, now: 0},
		{name: "steady right", samples: []sample{{0, 0, 0}, {10 * ms, 10, 0}, {20 * ms, 20, 0}}, now: 20 * ms, want: core.Point{X: 1000}},
		{name: "steady down left", samples: []sample{{0, 0, 0}, {16 * ms, -8, 16}, {32 * ms, -16, 32}}, now: 40 * ms, want: core.Point{X: -500, Y: 1000}},
		// Samples older than the 70 ms horizon from the latest are left out:
		// the slow start does not count.
		{name: "horizon", samples: []sample{{0, 0, 0}, {100 * ms, 10, 0}, {150 * ms, 60, 0}, {170 * ms, 80, 0}}, now: 170 * ms, want: core.Point{X: 1000}},
		// The latest sample more than 40 ms ago: the pointer stopped.
		{name: "stale", samples: []sample{{0, 0, 0}, {10 * ms, 10, 0}}, now: 51 * ms},
		{name: "not yet stale", samples: []sample{{0, 0, 0}, {10 * ms, 10, 0}}, now: 50 * ms, want: core.Point{X: 1000}},
		{name: "same instant", samples: []sample{{5 * ms, 0, 0}, {5 * ms, 10, 0}}, now: 5 * ms},
		{name: "max speed", samples: []sample{{0, 0, 0}, {10 * ms, 300, 400}}, now: 10 * ms, want: core.Point{X: 4800, Y: 6400}},
		{name: "own max speed", opts: behavior.VelocityTrackerOptions{MaxSpeed: 500}, samples: []sample{{0, 0, 0}, {10 * ms, 0, -10}}, now: 10 * ms, want: core.Point{Y: -500}},
		{name: "own horizon", opts: behavior.VelocityTrackerOptions{Horizon: 15 * ms}, samples: []sample{{0, 0, 0}, {10 * ms, 0, 0}, {20 * ms, 20, 0}}, now: 20 * ms, want: core.Point{X: 2000}},
		{name: "own stale", opts: behavior.VelocityTrackerOptions{Stale: 100 * ms}, samples: []sample{{0, 0, 0}, {10 * ms, 10, 0}}, now: 100 * ms, want: core.Point{X: 1000}},
		// Capacity 3 keeps the last three samples: the fast first move is gone.
		{name: "capacity", opts: behavior.VelocityTrackerOptions{Capacity: 3}, samples: []sample{{0, 0, 0}, {5 * ms, 50, 0}, {10 * ms, 55, 0}, {15 * ms, 60, 0}}, now: 15 * ms, want: core.Point{X: 1000}},
		// A sample back in time starts over.
		{name: "time goes back", samples: []sample{{50 * ms, 0, 0}, {60 * ms, 100, 0}, {0, 0, 0}, {10 * ms, 5, 0}}, now: 10 * ms, want: core.Point{X: 500}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := behavior.NewVelocityTracker(tc.opts)
			for _, s := range tc.samples {
				v.Add(s.at, core.Point{X: s.x, Y: s.y})
			}
			got := v.Velocity(tc.now)
			if !near(float64(got.X), float64(tc.want.X), 0.01) || !near(float64(got.Y), float64(tc.want.Y), 0.01) {
				t.Fatalf("Velocity(%v) = %v, want %v", tc.now, got, tc.want)
			}
			v.Reset()
			if got := v.Velocity(tc.now); got != (core.Point{}) {
				t.Fatalf("after Reset = %v", got)
			}
		})
	}
}

func TestProjectDistance(t *testing.T) {
	for _, tc := range []struct {
		velocity core.Points
		decel    float64
		want     float64
	}{
		{0, behavior.DecelerationNormal, 0},
		{1000, behavior.DecelerationNormal, 499},
		{-1000, behavior.DecelerationNormal, -499},
		{1000, behavior.DecelerationFast, 99},
		{2000, 0.9, 18},
		// Out of range rates are the normal one.
		{1000, 0, 499},
		{1000, 1, 499},
		{1000, -0.5, 499},
	} {
		if got := behavior.ProjectDistance(tc.velocity, tc.decel); !near(float64(got), tc.want, 0.01) {
			t.Errorf("ProjectDistance(%v, %v) = %v, want %v", tc.velocity, tc.decel, got, tc.want)
		}
	}
}

func TestSolveSpring(t *testing.T) {
	// Critically damped, response 1s: ω = 2π.
	w := 2 * math.Pi
	for _, tc := range []struct {
		name                    string
		response                time.Duration
		damping, x0, v0         float64
		at                      time.Duration
		wantPos, wantVel, delta float64
	}{
		{name: "at release", response: 500 * ms, damping: 0.7, x0: 100, v0: -20, at: 0, wantPos: 100, wantVel: -20},
		{name: "snaps without response", response: 0, damping: 1, x0: 100, v0: 50, at: 10 * ms},
		{name: "critical", response: time.Second, damping: 1, x0: 1, at: 250 * ms,
			wantPos: math.Exp(-w/4) * (1 + w/4), wantVel: math.Exp(-w/4) * (w - w*(1+w/4))},
		{name: "critical from velocity", response: time.Second, damping: 1, v0: 10, at: 500 * ms,
			wantPos: math.Exp(-w/2) * 10 * 0.5, wantVel: math.Exp(-w/2) * (10 - w*5)},
		// Undamped, response 1s: a cosine with period 1s.
		{name: "undamped quarter", response: time.Second, damping: 0, x0: 1, at: 250 * ms, wantPos: 0, wantVel: -w},
		{name: "undamped half", response: time.Second, damping: 0, x0: 1, at: 500 * ms, wantPos: -1, wantVel: 0},
		{name: "undamped full", response: time.Second, damping: 0, x0: 1, at: time.Second, wantPos: 1, wantVel: 0},
		{name: "negative damping is none", response: time.Second, damping: -1, x0: 1, at: 500 * ms, wantPos: -1, wantVel: 0},
		// Underdamped ζ=0.5: e^{-ζωt}(cos ωd t + ζω/ωd sin ωd t).
		{name: "underdamped", response: time.Second, damping: 0.5, x0: 1, at: 300 * ms, wantPos: underdamped(w, 0.5, 0.3)},
		// Overdamped ζ=2 with roots r = -ω(2∓√3).
		{name: "overdamped", response: time.Second, damping: 2, x0: 1, at: 300 * ms, wantPos: overdamped(w, 2, 0.3)},
		{name: "settles", response: 300 * ms, damping: 0.8, x0: 200, v0: 1000, at: 3 * time.Second, delta: 0.001},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := behavior.SolveSpring(tc.response, tc.damping, tc.x0, tc.v0)
			pos, vel := s.At(tc.at)
			eps := 1e-6
			if tc.delta > 0 {
				eps = tc.delta
			}
			if !near(pos, tc.wantPos, eps) {
				t.Fatalf("position = %v, want %v", pos, tc.wantPos)
			}
			if tc.name == "underdamped" || tc.name == "overdamped" {
				// Velocity against a numeric derivative.
				p1, _ := s.At(tc.at - time.Microsecond)
				p2, _ := s.At(tc.at + time.Microsecond)
				tc.wantVel, eps = (p2-p1)/2e-6, 1e-3
			}
			if !near(vel, tc.wantVel, eps) {
				t.Fatalf("velocity = %v, want %v", vel, tc.wantVel)
			}
		})
	}
}

func underdamped(w, z, t float64) float64 {
	wd := w * math.Sqrt(1-z*z)
	return math.Exp(-z*w*t) * (math.Cos(wd*t) + z*w/wd*math.Sin(wd*t))
}

func overdamped(w, z, t float64) float64 {
	r1, r2 := -w*(z-math.Sqrt(z*z-1)), -w*(z+math.Sqrt(z*z-1))
	c1 := -r2 / (r1 - r2)
	return c1*math.Exp(r1*t) + (1-c1)*math.Exp(r2*t)
}

func TestRubberBand(t *testing.T) {
	for _, tc := range []struct {
		distance, dimension core.Points
		want                float64
	}{
		{0, 300, 0},
		{100, 0, 0},
		{100, -10, 0},
		// (1 - 1/(x·0.55/d + 1))·d
		{100, 300, (1 - 1/(100*0.55/300+1)) * 300},
		{-100, 300, -(1 - 1/(100*0.55/300+1)) * 300},
		{300, 300, (1 - 1/1.55) * 300},
		{1e6, 300, 299.84},
	} {
		got := behavior.RubberBand(tc.distance, tc.dimension)
		if !near(float64(got), tc.want, 0.01) {
			t.Errorf("RubberBand(%v, %v) = %v, want %v", tc.distance, tc.dimension, got, tc.want)
		}
		if tc.distance != 0 && tc.dimension > 0 && math.Abs(float64(got)) >= math.Abs(float64(tc.distance)) {
			t.Errorf("RubberBand(%v, %v) = %v went as far as the drag", tc.distance, tc.dimension, got)
		}
	}
}

func TestSectorOf(t *testing.T) {
	up := -math.Pi / 2
	for _, tc := range []struct {
		name     string
		dx, dy   core.Points
		count    int
		deadZone core.Points
		start    float64
		want     int
	}{
		{name: "no sectors", dx: 10, count: 0, want: -1},
		{name: "in dead zone", dx: 3, dy: 4, count: 4, deadZone: 6, want: -1},
		{name: "on dead zone edge", dx: 3, dy: 4, count: 4, deadZone: 5, start: 0, want: 1},
		{name: "center", count: 4, want: -1},
		{name: "right from right", dx: 10, count: 4, want: 0},
		{name: "down is clockwise", dy: 10, count: 4, want: 1},
		{name: "left", dx: -10, count: 4, want: 2},
		{name: "up", dy: -10, count: 4, want: 3},
		{name: "up from up", dy: -10, count: 4, start: up, want: 0},
		{name: "right from up", dx: 10, count: 4, start: up, want: 1},
		{name: "down from up", dy: 10, count: 4, start: up, want: 2},
		{name: "left from up", dx: -10, count: 4, start: up, want: 3},
		// Sector 0 spans start ± 45°: just past the edge is the next one.
		{name: "edge before", dx: 10, dy: 9.9, count: 4, want: 0},
		{name: "edge after", dx: 10, dy: 10.1, count: 4, want: 1},
		{name: "wraps before start", dx: 10, dy: -9.9, count: 4, want: 0},
		{name: "eight sectors", dx: -10, dy: -10, count: 8, start: up, want: 7},
		{name: "one sector", dx: -3, dy: 7, count: 1, want: 0},
		{name: "start past a turn", dx: 10, count: 4, start: 4 * math.Pi, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := behavior.SectorOf(tc.dx, tc.dy, tc.count, tc.deadZone, tc.start); got != tc.want {
				t.Fatalf("SectorOf(%v, %v, %d, %v, %.2f) = %d, want %d", tc.dx, tc.dy, tc.count, tc.deadZone, tc.start, got, tc.want)
			}
		})
	}
}
