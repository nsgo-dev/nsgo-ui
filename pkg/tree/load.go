package tree

import (
	"maps"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// ItemData is an item of Root.Items, or a child LoadChildren returned, as
// Root.RenderItem renders it.
type ItemData[K comparable] struct {
	Item behavior.TreeItem[K]
	// Level is the item's depth, 1 for the top level.
	Level int
	// Group holds the item's children, or the children it loads; nil for a
	// leaf. Place it inside the item's View, after its row.
	Group core.Node
}

type loadState uint8

const (
	loadNone loadState = iota
	loadLoading
	loadFailed
	loadDone
)

// load is where loading an item's children stands.
type load[K comparable] struct {
	state loadState
	items []behavior.TreeItem[K]
	// gen tells this load from the next one for the same item.
	gen int
}

// loadable reports, tracked, whether n has no Group of its own and
// HasChildren says it has children to load.
func (n *node[K]) loadable() bool {
	s := n.s
	return s.hasChildren != nil && s.loadChildren != nil && !n.branch.Get() && s.hasChildren(n.key)
}

// loadState returns, tracked, where loading n's children stands.
func (n *node[K]) loadState() loadState {
	if !n.loadable() {
		return loadNone
	}
	return n.s.loads.Get()[n.key].state
}

// unloaded reports, tracked, whether n's children are still to load.
func (n *node[K]) unloaded() bool {
	return n.loadable() && n.s.loads.Get()[n.key].state != loadDone
}

func (s *state[K]) setLoad(k K, l *load[K]) {
	next := maps.Clone(s.loads.GetUntracked())
	if l == nil {
		delete(next, k)
	} else {
		next[k] = *l
	}
	s.loads.Set(next)
}

// watchLoad loads n's children once it is expanded and forgets a failed
// load once it is collapsed, so expanding it again tries again.
func (s *state[K]) watchLoad(cx *core.Scope, n *node[K]) {
	if s.loadChildren == nil || s.hasChildren == nil {
		return
	}
	cx.Effect(func() {
		if !n.loadable() {
			return
		}
		open := n.open()
		l, has := s.loads.Get()[n.key]
		cx.Untrack(func() {
			switch {
			case open && !has:
				s.startLoad(n.key)
			case !open && has && l.state == loadFailed:
				s.setLoad(n.key, nil)
			}
		})
	})
}

// startLoad runs LoadChildren for k on a goroutine of its own.
func (s *state[K]) startLoad(k K) {
	s.loadGen++
	gen := s.loadGen
	s.setLoad(k, &load[K]{state: loadLoading, gen: gen})
	ctx, fn := s.ctx, s.loadChildren
	go func() {
		items, err := fn(k, ctx)
		if ctx.Err() != nil {
			return
		}
		s.cx.Post(func() {
			if l, ok := s.loads.GetUntracked()[k]; !ok || l.gen != gen {
				return
			}
			if err != nil {
				s.setLoad(k, &load[K]{state: loadFailed, gen: gen})
				return
			}
			s.setLoad(k, &load[K]{state: loadDone, items: items, gen: gen})
		})
	}()
}

// retry loads the children of n again after they failed to, and reports
// whether it did.
func (s *state[K]) retry(n *node[K]) bool {
	if core.Untracked(s.cx, n.loadState) != loadFailed {
		return false
	}
	s.setLoad(n.key, nil)
	if !core.Untracked(s.cx, n.open) {
		s.setExpanded(append(n.ancestors(), n), true, behavior.ReasonImperative)
	}
	return true
}

// loadNames returns the names of the items loading their children and of
// those that failed to.
func (s *state[K]) loadNames() (loading, failed []string) {
	for _, n := range s.sorted() {
		switch core.Untracked(s.cx, n.loadState) {
		case loadLoading:
			loading = append(loading, s.format(n.key))
		case loadFailed:
			failed = append(failed, s.format(n.key))
		}
	}
	return loading, failed
}

// loaded is the Group holding the children an item loads, rendered while
// the item has children to load.
type loaded[K comparable] struct{}

// Render implements core.Node.
func (loaded[K]) Render(cx *core.Scope) core.Node {
	n, ok := itemKey.Use(cx).(*node[K])
	if !ok {
		panic("tree: loaded children outside a tree.Item")
	}
	return n.s.loadedGroup(n)
}

func (s *state[K]) loadedGroup(n *node[K]) core.Node {
	return core.Show{When: n.loadable, Then: func(cx *core.Scope) core.Node {
		kids := core.Dynamic(func(cx *core.Scope) core.Node {
			l := s.loads.Get()[n.key]
			if l.state != loadDone {
				return nil
			}
			return s.dataItems(l.items, core.Untracked(cx, n.level)+1)
		})
		return n.bindGroup(cx, Group{View: core.View{Children: []core.Node{kids}}}, false)
	}}
}

// dataItems renders items, on level, with RenderItem.
func (s *state[K]) dataItems(items []behavior.TreeItem[K], level int) core.Node {
	out := make([]core.Node, 0, len(items))
	for _, it := range items {
		var group core.Node
		switch {
		case len(it.Children) > 0:
			group = Group{View: core.View{Children: []core.Node{s.dataItems(it.Children, level+1)}}}
		case s.hasChildren != nil:
			group = loaded[K]{}
		}
		d := ItemData[K]{Item: it, Level: level, Group: group}
		var v core.View
		if s.render != nil {
			v = s.render(d)
		} else {
			v.Children = []core.Node{core.Text{Content: it.Label}}
			if group != nil {
				v.Children = append(v.Children, group)
			}
		}
		if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
			v.Label = it.Label
		}
		if it.Disabled {
			v.Disabled = primitive.Any(func() bool { return true }, v.Disabled)
		}
		out = append(out, Item[K]{Value: it.Key, View: v, data: true})
	}
	return core.Group(out)
}
