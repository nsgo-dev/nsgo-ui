package drawer

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// snaps publishes the snap point to agents with the "setSnapPoint" action
// and, for an uncontrolled drawer, puts it back to its default as the
// drawer closes, so it opens there again.
func (r *root) snaps(cx *core.Scope, uncontrolled bool) {
	comp := r.Component()
	if len(r.points) > 0 {
		primitive.ExposeAs(comp, "snapPoint", r.snap, func(s SnapPoint) any { return s.String() })
		comp.Action("setSnapPoint", func(args []any) (any, error) {
			want, err := primitive.ArgString(args, "setSnapPoint")
			if err != nil {
				return nil, err
			}
			for _, p := range r.points {
				if p.String() == want {
					if r.snap.Set(p, behavior.ReasonImperative) || r.snap.Peek() == p {
						return nil, nil
					}
					return nil, primitive.ErrCanceled
				}
			}
			return nil, fmt.Errorf("drawer has no snap point %q", want)
		})
	}
	if !uncontrolled {
		return
	}
	was := r.Peek()
	cx.Effect(func() {
		open := r.Open()
		if open == was {
			return
		}
		was = open
		if !open {
			cx.Untrack(func() {
				if def := r.snap.Default(); r.snap.Peek() != def {
					r.snap.Set(def, behavior.ReasonProgrammatic)
				}
			})
		}
	})
}

// SnapPoint returns the snap point the drawer rests at, tracked.
func (r *root) SnapPoint() SnapPoint { return r.snap.Get() }

// Dragging reports whether a finger drags the panel, tracked.
func (r *root) Dragging() bool { return r.dragging.Get() }

// Progress returns how far open the drawer is, tracked: how much of the
// panel shows over how much its largest snap point shows.
func (r *root) Progress() float64 {
	var shown core.Points
	switch {
	case r.dragging.Get():
		shown = r.shown.Get()
	case r.Open():
		shown = r.restShown()
	default:
		return 0
	}
	stops := r.geo.Get().stops(r.points)
	most := stops[len(stops)-1].shown
	if most <= 0 {
		// Not measured yet: open, or not shown yet.
		if r.dragging.Get() {
			return 0
		}
		return 1
	}
	return min(max(float64(shown/most), 0), 1)
}

// restShown returns how much of the panel shows at rest at its snap
// point, tracked.
func (r *root) restShown() core.Points {
	g := r.geo.Get()
	if len(r.points) == 0 {
		return g.panel
	}
	return g.resolve(r.snap.Get())
}

// modalNow reports whether the drawer rests at a snap point showing at
// least as much as ModalAbove, tracked.
func (r *root) modalNow() bool {
	g := r.geo.Get()
	if g.panel <= 0 {
		return true
	}
	return r.restShown() >= g.resolve(r.modalAbove)
}

// stepTo moves the snap point by one of its places, from the smallest
// (0) to the largest, for reason; it reports whether it moved.
func (r *root) stepTo(i int, reason behavior.Reason) bool {
	stops := r.geo.GetUntracked().stops(r.points)
	if len(r.points) == 0 || i < 0 || i >= len(stops) {
		return false
	}
	return r.snap.Set(stops[i].point, reason)
}

// place returns the place of the current snap point among the stops.
func (r *root) place() (int, int) {
	stops := r.geo.GetUntracked().stops(r.points)
	return index(stops, r.snap.Peek()), len(stops)
}

// measure records the panel's length along its axis, the window's and
// its content's from its frame.
func (r *root) measure(frame core.Bounds) {
	side := r.side.GetUntracked()
	horizontal := side == SideStart || side == SideEnd
	along := func(s core.Size) core.Points {
		if horizontal {
			return s.Width
		}
		return s.Height
	}
	g := geometry{panel: along(frame.Size)}
	if g.panel <= 0 {
		// A hidden panel keeps what it measured last.
		return
	}
	if b, ok := r.layer.Bounds(); ok {
		g.viewport = along(b.Size)
	}
	g.content = g.panel
	page, ok1 := r.panel.Bounds()
	content, ok2 := r.panel.ContentBounds()
	box, ok3 := r.panel.ContentBox()
	if ok1 && ok2 && ok3 {
		dir := closeDirection(side, core.Untracked(r.cx, r.cx.Env().RTL))
		switch {
		case dir.X > 0:
			g.content = content.Origin.X + content.Size.Width - page.Origin.X + frame.Size.Width - box.Origin.X - box.Size.Width
		case dir.X < 0:
			g.content = page.Origin.X + page.Size.Width - content.Origin.X + box.Origin.X
		case dir.Y > 0:
			g.content = content.Origin.Y + content.Size.Height - page.Origin.Y + frame.Size.Height - box.Origin.Y - box.Size.Height
		default:
			g.content = page.Origin.Y + page.Size.Height - content.Origin.Y + box.Origin.Y
		}
	}
	r.geo.Set(g)
}

// bindPanel makes v the panel a finger drags: it follows the drag along
// the axis of side, rests moved toward side at its snap point and measures
// itself as it lays out.
func (r *root) bindPanel(cx *core.Scope, v core.View, side Side) core.View {
	env := cx.Env()
	own := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		r.measure(b)
		if own != nil {
			own(b)
		}
	}
	cx.Effect(func() {
		env.Window()
		env.RTL()
		cx.Untrack(func() {
			r.panel.Measure(func(frame, _ core.Bounds, ok bool) {
				if ok {
					r.measure(frame)
				}
			})
		})
	})
	prev := v.StyleFunc
	v.StyleFunc = func() core.Style {
		var s core.Style
		if prev != nil {
			s = prev()
		}
		r.offset(&s, env.RTL())
		return s
	}
	v = primitive.Part{PartStates: func() core.PartStates {
		if r.dragging.Get() {
			return core.PartStates{Data: []string{"dragging"}}
		}
		return core.PartStates{}
	}}.Bind(v)
	g := newGesture(cx, r, false)
	if !r.noSwipe || len(r.points) > 1 {
		v = g.bind(v, side)
	}
	return v
}

// offset moves the panel toward its side by how much of it is hidden: the
// drag's, or its snap point's at rest. The enter and exit phases are the
// panel's own transition's, unless a drag in from the edge opened it.
func (r *root) offset(s *core.Style, rtl bool) {
	g := r.geo.Get()
	dir := closeDirection(r.side.Get(), rtl)
	var hidden core.Points
	switch phase := r.Phase(); {
	case r.dragging.Get():
		if g.panel <= 0 {
			s.Transform.TranslateXPercent = float32(dir.X) * 100
			s.Transform.TranslateYPercent = float32(dir.Y) * 100
			return
		}
		hidden = g.panel - r.shown.Get()
	case !r.Open():
		return
	case phase == behavior.MotionStarting && r.swiped:
		hidden = g.panel - r.released
	case phase != behavior.MotionIdle:
		return
	default:
		hidden = g.panel - r.restShown()
	}
	if hidden == 0 {
		return
	}
	s.Transform.TranslateX += hidden * dir.X
	s.Transform.TranslateY += hidden * dir.Y
}

// gesture follows a finger dragging the panel, or dragging it in from the
// edge of the window while the drawer is closed.
type gesture struct {
	cx       *core.Scope
	r        *root
	fromEdge bool
	active   bool
	start    core.Points
	dir      core.Point
	began    time.Time
	tracker  *behavior.VelocityTracker
	last     core.Point
	lastAt   time.Duration
}

func newGesture(cx *core.Scope, r *root, fromEdge bool) *gesture {
	return &gesture{cx: cx, r: r, fromEdge: fromEdge, tracker: behavior.NewVelocityTracker(behavior.VelocityTrackerOptions{})}
}

// bind makes a drag along side's axis on v move the panel. A scroll view
// inside v scrolls first; on iOS the platform hands the drag over once it
// is at its top.
func (g *gesture) bind(v core.View, side Side) core.View {
	if v.PanActivation == (core.PanActivation{}) {
		t := core.DefaultPanSlop
		if side == SideTop || side == SideBottom {
			v.PanActivation = core.PanActivation{ActiveOffsetY: t, FailOffsetX: t}
			v.PanScrollHandoff = true
		} else {
			v.PanActivation = core.PanActivation{ActiveOffsetX: t, FailOffsetY: t}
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

// toward returns how far p goes toward the side.
func (g *gesture) toward(p core.Point) core.Points { return p.X*g.dir.X + p.Y*g.dir.Y }

func (g *gesture) pan(ev core.PanEvent) {
	r := g.r
	switch ev.Phase {
	case core.GestureBegan:
		if r.Peek() == g.fromEdge || r.dragging.GetUntracked() {
			return
		}
		g.active = true
		g.dir = closeDirection(r.side.GetUntracked(), core.Untracked(g.cx, g.cx.Env().RTL))
		g.start = 0
		if !g.fromEdge {
			g.start = core.Untracked(g.cx, r.restShown)
		}
		g.began = g.cx.Now()
		g.tracker.Reset()
		g.track(ev)
		g.cx.Batch(func() {
			if g.fromEdge {
				r.SetPreview(true)
			}
			r.swiped = false
			r.shown.Set(g.limit(g.start - g.toward(ev.Translation)))
			r.dragging.Set(true)
		})
	case core.GestureChanged:
		if g.active {
			g.track(ev)
			r.shown.Set(g.limit(g.start - g.toward(ev.Translation)))
		}
	case core.GestureEnded:
		if g.active {
			g.release(g.velocity(ev))
		}
	case core.GestureCancelled:
		if g.active {
			g.active = false
			g.cx.Batch(func() {
				r.dragging.Set(false)
				r.SetPreview(false)
			})
		}
	}
}

func (g *gesture) track(ev core.PanEvent) {
	now := g.cx.Now().Sub(g.began)
	if ev.Translation != g.last || ev.Phase == core.GestureBegan {
		g.tracker.Add(now, ev.Translation)
		g.last, g.lastAt = ev.Translation, now
	}
}

// velocity is the release's: the platform's, or the tracker's where it
// reports none, and none once the finger held still before it lifted.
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

// limit keeps shown between closed and the largest snap point, which a
// drag past stretches beyond, resisting.
func (g *gesture) limit(shown core.Points) core.Points {
	geo := g.r.geo.GetUntracked()
	stops := geo.stops(g.r.points)
	most := stops[len(stops)-1].shown
	if geo.panel > 0 && shown > most {
		shown = most + behavior.RubberBand(shown-most, geo.panel)
	}
	return max(shown, 0)
}

// release settles the panel let go at velocity: at the snap point it
// would coast nearest to, or closed (for a drag in from the edge, not
// opened).
func (g *gesture) release(velocity core.Point) {
	r := g.r
	g.active = false
	shown := r.shown.GetUntracked()
	stops := r.geo.GetUntracked().stops(r.points)
	i := settle(stops, shown, g.toward(velocity), g.fromEdge || !r.noSwipe)
	g.cx.Batch(func() {
		r.dragging.Set(false)
		if g.fromEdge {
			r.SetPreview(false)
			if i < 0 {
				return
			}
			if len(r.points) > 0 {
				r.snap.Set(stops[i].point, behavior.ReasonDrag)
			}
			r.released, r.swiped = shown, true
			_ = r.SetOpen(true, behavior.ReasonSwipe)
			return
		}
		if i < 0 {
			r.Dismiss().Dismiss(behavior.ReasonSwipe)
			return
		}
		if len(r.points) > 0 && stops[i].point != r.snap.Peek() {
			r.snap.Set(stops[i].point, behavior.ReasonDrag)
		}
	})
}
