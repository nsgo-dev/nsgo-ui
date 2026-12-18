package drawer

import (
	"strconv"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Handle is the grip of a drawer with snap points, which it moves between
// them: a press goes to the next larger snap point and from the largest
// back to the smallest, the arrow keys toward and away from the drawer's
// Side step one at a time, and Home and End go to the smallest and the
// largest. It is an adjustable control screen readers step with their
// increment and decrement actions, named "Resize" unless its View says,
// and a finger dragging it drags the panel. Place it inside Content.
type Handle struct{ View core.View }

// Render implements core.Node.
func (h Handle) Render(cx *core.Scope) core.Node {
	r := use(cx)
	env := cx.Env()
	v := h.View
	if v.Label == "" && v.LabelFunc == nil {
		v.Label = "Resize"
	}
	v.AccessibilityValue = func() core.AccessibilityValue {
		r.snap.Get()
		r.geo.Get()
		i, n := r.place()
		if i < 0 || len(r.points) == 0 {
			return core.AccessibilityValue{}
		}
		return core.AccessibilityValue{Text: strconv.Itoa(i+1) + " of " + strconv.Itoa(n)}
	}
	v.AccessibilityActions = []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}}
	step := func(by int, reason behavior.Reason) {
		if i, _ := r.place(); i >= 0 {
			r.stepTo(i+by, reason)
		}
	}
	action := v.OnAccessibilityAction
	v.OnAccessibilityAction = func(name string) {
		switch name {
		case core.ActionIncrement:
			step(1, behavior.ReasonStepKey)
		case core.ActionDecrement:
			step(-1, behavior.ReasonStepKey)
		}
		if action != nil {
			action(name)
		}
	}
	v = primitive.Part{
		Scope: cx,
		Role:  core.RoleAdjustable,
		OnPress: func(core.PressEvent) {
			i, n := r.place()
			if n < 2 {
				return
			}
			r.stepTo((i+1)%n, behavior.ReasonTriggerPress)
		},
		OnKeyDown: func(ev core.KeyEvent) bool {
			i, n := r.place()
			if n < 2 || ev.Modifiers != (core.Modifiers{}) {
				return false
			}
			dir := closeDirection(r.side.GetUntracked(), core.Untracked(cx, env.RTL))
			to := -1
			switch ev.Key {
			case "home":
				to = 0
			case "end":
				to = n - 1
			case "up", "down", "left", "right":
				k := keyDirection(ev.Key)
				switch k {
				case dir:
					to = i - 1
				case core.Point{X: -dir.X, Y: -dir.Y}:
					to = i + 1
				default:
					return false
				}
			default:
				return false
			}
			r.stepTo(min(max(to, 0), n-1), behavior.ReasonStepKey)
			return true
		},
	}.Bind(v)
	return primitive.TrackInput(cx, v)
}

// keyDirection is the physical direction of an arrow key.
func keyDirection(key string) core.Point {
	switch key {
	case "up":
		return core.Point{Y: -1}
	case "down":
		return core.Point{Y: 1}
	case "left":
		return core.Point{X: -1}
	}
	return core.Point{X: 1}
}

// SwipeArea is a strip along the window's edge that a finger drags the
// closed drawer in from: the panel follows it, and let go it opens at the
// snap point nearest to where it would coast to, or slides back when it
// came less than three quarters of the smallest in. By default it is 24
// points wide along the Content's Side, over the page; its View's Style
// places it otherwise. It is hidden while the drawer is open.
type SwipeArea struct{ View core.View }

// Render implements core.Node.
func (a SwipeArea) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := a.View
	style := v.Style
	v.Style = core.Style{}
	v.StyleFunc = func() core.Style {
		s := edgeStyle(r.side.Get()).Merge(style)
		if r.Open() {
			s.Display = core.DisplayNone
		}
		return s
	}
	v.AccessibilityElementsHidden = func() bool { return true }
	g := newGesture(cx, r, true)
	return core.Overlay{
		Style:         overlay.Cover,
		PointerEvents: core.PointerEventsBoxNone,
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			return g.bind(v, r.side.Get())
		})},
	}
}

// edgeStyle lays a swipe area along side.
func edgeStyle(side Side) core.Style {
	const width = 24
	s := core.Style{Position: core.Absolute}
	switch side {
	case SideTop:
		s.Top, s.Left, s.Right, s.Height = core.Pt(0), core.Pt(0), core.Pt(0), core.Pt(width)
	case SideBottom:
		s.Bottom, s.Left, s.Right, s.Height = core.Pt(0), core.Pt(0), core.Pt(0), core.Pt(width)
	case SideStart:
		s.Top, s.Bottom, s.Left, s.Width = core.Pt(0), core.Pt(0), core.Pt(0), core.Pt(width)
	default:
		s.Top, s.Bottom, s.Right, s.Width = core.Pt(0), core.Pt(0), core.Pt(0), core.Pt(width)
	}
	return s
}
