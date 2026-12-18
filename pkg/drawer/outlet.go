package drawer

import (
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Provider shares the state of the drawers inside it with the views
// around them that react to it, as a page that shrinks back while a drawer
// covers it: wrap the app in one and read OutletOf, or bind the page with
// Indent.
type Provider struct{ Children []core.Node }

// Outlet is what a Provider tells the views inside it about its drawers,
// each method tracked inside reactive computations.
type Outlet interface {
	// Open reports whether one of the drawers is open, or being dragged in.
	Open() bool
	// Dragging reports whether a finger drags one of them.
	Dragging() bool
	// Progress is how far open the most open drawer is, following a drag:
	// 0 with every one closed, 1 with one resting at its largest snap
	// point.
	Progress() float64
}

type outlet struct {
	roots *core.Signal[[]*root]
}

var outletKey = core.NewKey[*outlet]("nsgo-ui/drawer.outlet", nil)

// Render implements core.Node.
func (p Provider) Render(cx *core.Scope) core.Node {
	outletKey.Provide(cx, &outlet{roots: core.NewSignalFunc(cx, []*root(nil), func(a, b []*root) bool { return false })})
	return core.Group(p.Children)
}

// add counts r among the outlet's drawers until cx is cleaned up; a nil
// outlet ignores it.
func (o *outlet) add(cx *core.Scope, r *root) {
	if o == nil {
		return
	}
	cx.Untrack(func() { o.roots.Update(func(rs []*root) []*root { return append(slices.Clone(rs), r) }) })
	cx.Cleanup(func() {
		o.roots.Update(func(rs []*root) []*root {
			return slices.DeleteFunc(slices.Clone(rs), func(x *root) bool { return x == r })
		})
	})
}

func (o *outlet) Open() bool {
	if o == nil {
		return false
	}
	for _, r := range o.roots.Get() {
		if r.Open() || r.Previewing() {
			return true
		}
	}
	return false
}

func (o *outlet) Dragging() bool {
	if o == nil {
		return false
	}
	for _, r := range o.roots.Get() {
		if r.Dragging() {
			return true
		}
	}
	return false
}

func (o *outlet) Progress() float64 {
	if o == nil {
		return 0
	}
	var p float64
	for _, r := range o.roots.Get() {
		p = max(p, r.Progress())
	}
	return p
}

// OutletOf returns what the Provider around cx tells of its drawers; with
// none around, every drawer reads closed.
func OutletOf(cx *core.Scope) Outlet { return outletKey.Use(cx) }

// Indent binds the view a Provider's drawers push back, as the page
// beneath a sheet: it shows the "active" data state while one of them is
// open and "dragging" while a finger drags one, for styles that scale it
// back, and its StyleFunc can follow OutletOf's Progress. Place it inside
// the Provider, around the page.
type Indent struct{ View core.View }

// Render implements core.Node.
func (i Indent) Render(cx *core.Scope) core.Node {
	o := OutletOf(cx)
	return primitive.Part{PartStates: func() core.PartStates {
		var data []string
		if o.Open() {
			data = append(data, "active")
		}
		if o.Dragging() {
			data = append(data, "dragging")
		}
		return core.PartStates{Data: data}
	}}.Bind(i.View)
}
