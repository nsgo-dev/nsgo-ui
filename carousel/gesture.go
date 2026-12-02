package carousel

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
)

const (
	springResponse  = 350 * time.Millisecond
	springDamping   = 0.92
	springEpsilon   = 0.5
	springVelStop   = 10.0
	flingVelMin     = 120.0
	dragFreeVelStop = 15.0
)

type gesture struct {
	cx        *core.Scope
	r         *rootCtx
	active    bool
	startOff  core.Points
	startPage int
	sign      core.Points
	began     time.Time
	tracker   *behavior.VelocityTracker
	last      core.Point
	lastAt    time.Duration
}

func newGesture(cx *core.Scope, r *rootCtx) *gesture {
	return &gesture{
		cx:      cx,
		r:       r,
		tracker: behavior.NewVelocityTracker(behavior.VelocityTrackerOptions{}),
	}
}

func (g *gesture) bind(v core.View) core.View {
	if v.PanActivation == (core.PanActivation{}) {
		t := core.DefaultPanSlop
		if g.r.horizontal() {
			v.PanActivation = core.PanActivation{ActiveOffsetX: t, FailOffsetY: t}
		} else {
			v.PanActivation = core.PanActivation{ActiveOffsetY: t, FailOffsetX: t}
		}
	}
	own := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		g.pan(ev)
		if own != nil {
			own(ev)
		}
	}
	return v
}

func (g *gesture) axisValue(p core.Point) core.Points {
	if g.r.horizontal() {
		return p.X * g.sign
	}
	return p.Y * g.sign
}

func (g *gesture) pan(ev core.PanEvent) {
	r := g.r
	switch ev.Phase {
	case core.GestureBegan:
		if r.comp.Disabled() || r.comp.ReadOnly() || core.Untracked(g.cx, r.PageCount) <= 1 {
			return
		}
		g.active = true
		g.sign = -1
		if r.horizontal() && core.Untracked(g.cx, g.cx.Env().RTL) {
			g.sign = 1
		}
		r.stopAnimation()
		g.startOff = r.offset.GetUntracked()
		g.startPage = core.Untracked(g.cx, r.Page)
		g.began = g.cx.Now()
		g.tracker.Reset()
		g.track(ev)
		g.cx.Batch(func() {
			r.dragging.Set(true)
			r.offset.Set(g.applyBounds(g.startOff + g.axisValue(ev.Translation)))
		})
	case core.GestureChanged:
		if !g.active {
			return
		}
		g.track(ev)
		r.offset.Set(g.applyBounds(g.startOff + g.axisValue(ev.Translation)))
	case core.GestureEnded:
		if !g.active {
			return
		}
		vel := g.velocity(ev)
		g.active = false
		g.release(g.axisValue(vel))
	case core.GestureCancelled:
		if !g.active {
			return
		}
		g.active = false
		g.cx.Batch(func() {
			r.dragging.Set(false)
			snaps := core.Untracked(g.cx, r.snaps)
			if g.startPage >= 0 && g.startPage < len(snaps) {
				r.springTo(snaps[g.startPage], 0)
			}
		})
	}
}

func (g *gesture) track(ev core.PanEvent) {
	now := g.cx.Now().Sub(g.began)
	if ev.Translation != g.last || ev.Phase == core.GestureBegan {
		g.tracker.Add(now, ev.Translation)
		g.last, g.lastAt = ev.Translation, now
	}
}

func (g *gesture) velocity(ev core.PanEvent) core.Point {
	g.track(ev)
	now := g.cx.Now().Sub(g.began)
	if now-g.lastAt > 40*time.Millisecond {
		return core.Point{}
	}
	if ev.Velocity != (core.Point{}) {
		return ev.Velocity
	}
	return g.tracker.Velocity(now)
}

func (g *gesture) applyBounds(raw core.Points) core.Points {
	r := g.r
	vp := core.Untracked(g.cx, func() core.Points { return r.axisLen(r.vpSize.Get()) })
	maxOff := core.Untracked(g.cx, r.maxOffset)
	if raw < 0 {
		if vp > 0 {
			return behavior.RubberBand(raw, vp)
		}
		return 0
	}
	if raw > maxOff {
		if vp > 0 {
			return maxOff + behavior.RubberBand(raw-maxOff, vp)
		}
		return maxOff
	}
	return raw
}

func (g *gesture) release(axisVel core.Points) {
	r := g.r
	curOff := r.offset.GetUntracked()
	snaps := core.Untracked(g.cx, r.snaps)
	maxOff := core.Untracked(g.cx, r.maxOffset)
	vp := core.Untracked(g.cx, func() core.Points { return r.axisLen(r.vpSize.Get()) })

	r.dragging.Set(false)
	if len(snaps) == 0 {
		return
	}

	projected := curOff + behavior.ProjectDistance(axisVel, behavior.DecelerationNormal)

	if r.opts.DragFree {
		target := min(max(projected, 0), maxOff)
		nearest := nearestSnap(snaps, target)
		r.dragFreeAt = true
		r.page.Set(nearest, behavior.ReasonDrag)
		r.springTo(target, float64(axisVel))
		return
	}

	targetPage := g.pickTargetPage(snaps, curOff, projected, axisVel, vp)
	targetOff := snaps[targetPage]
	r.dragFreeAt = false
	changed := r.page.Set(targetPage, behavior.ReasonDrag)
	if !changed && r.page.Peek() != targetPage {
		// Controlled or canceled: spring back to current page.
		curPage := core.Untracked(g.cx, r.Page)
		if curPage >= 0 && curPage < len(snaps) {
			targetOff = snaps[curPage]
		}
	}
	r.springTo(targetOff, float64(axisVel))
}

func (g *gesture) pickTargetPage(snaps []core.Points, curOff, projected, axisVel, vp core.Points) int {
	n := len(snaps)
	if n <= 1 {
		return 0
	}
	r := g.r

	// Handle loop wrap when dragging past either edge.
	if r.opts.Loop {
		threshold := vp * 0.2
		if threshold <= 0 {
			threshold = 24
		}
		if g.startPage == 0 && (curOff < -threshold || (curOff <= 0 && projected < -threshold)) {
			return n - 1
		}
		if g.startPage == n-1 && (curOff > snaps[n-1]+threshold || (curOff >= snaps[n-1] && projected > snaps[n-1]+threshold)) {
			return 0
		}
	}

	if r.opts.SkipSnaps {
		return nearestSnap(snaps, projected)
	}

	// Single-step snap: at most one page forward or backward from startPage.
	base := min(max(g.startPage, 0), n-1)
	if math.Abs(float64(axisVel)) >= flingVelMin {
		if axisVel > 0 && base+1 < n {
			return base + 1
		}
		if axisVel < 0 && base-1 >= 0 {
			return base - 1
		}
		return base
	}

	// Slow drag: compare distance to adjacent snap points.
	best := base
	bestDist := math.Abs(float64(curOff - snaps[base]))
	if base+1 < n {
		if d := math.Abs(float64(curOff - snaps[base+1])); d < bestDist {
			best, bestDist = base+1, d
		}
	}
	if base-1 >= 0 {
		if d := math.Abs(float64(curOff - snaps[base-1])); d < bestDist {
			best = base - 1
		}
	}
	return best
}

func nearestSnap(snaps []core.Points, target core.Points) int {
	best := 0
	bestDist := math.Abs(float64(target - snaps[0]))
	for i := 1; i < len(snaps); i++ {
		if d := math.Abs(float64(target - snaps[i])); d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}

func (r *rootCtx) stopAnimation() {
	if r.stopAnim != nil {
		stop := r.stopAnim
		r.stopAnim = nil
		stop()
	}
	if r.settling.GetUntracked() {
		r.settling.Set(false)
	}
}

// springTo settles r.offset smoothly from its current value to target with
// initial velocity vel using behavior.SolveSpring, or snaps immediately
// under reduced motion.
func (r *rootCtx) springTo(target core.Points, vel float64) {
	r.stopAnimation()
	start := r.offset.GetUntracked()
	disp := float64(start - target)
	if (math.Abs(disp) < springEpsilon && math.Abs(vel) < springVelStop) ||
		core.Untracked(r.cx, r.cx.Env().ReduceMotion) ||
		!r.cx.HasTree() {
		r.offset.Set(target)
		return
	}

	spring := behavior.SolveSpring(springResponse, springDamping, disp, vel)
	r.settling.Set(true)
	var t0 time.Time
	var frame func(now time.Time)
	frame = func(now time.Time) {
		r.stopAnim = nil
		if t0.IsZero() {
			t0 = now
		}
		elapsed := now.Sub(t0)
		pos, v := spring.At(elapsed)
		if math.Abs(pos) < springEpsilon && math.Abs(v) < springVelStop || elapsed > 2*time.Second {
			r.cx.Batch(func() {
				r.offset.Set(target)
				r.settling.Set(false)
			})
			return
		}
		r.offset.Set(target + core.Points(pos))
		r.stopAnim = r.cx.RequestAnimationFrame(frame)
	}
	r.stopAnim = r.cx.RequestAnimationFrame(frame)
}
