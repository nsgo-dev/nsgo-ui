package tree

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// checkCache holds the checked states of the mounted items for one version
// of the items and one checked value.
type checkCache[K comparable] struct {
	ok      bool
	ver     int
	checked []K
	coll    *behavior.TreeCollection[K]
	states  map[K]behavior.TreeCheck
}

// collection indexes the mounted items, tracked by the version of the
// items.
func (s *state[K]) collection() *behavior.TreeCollection[K] {
	s.ver.Get()
	nodes := s.sorted()
	kids := map[*node[K]][]*node[K]{}
	for _, n := range nodes {
		kids[n.parent] = append(kids[n.parent], n)
	}
	var build func(parent *node[K]) []behavior.TreeItem[K]
	build = func(parent *node[K]) []behavior.TreeItem[K] {
		var out []behavior.TreeItem[K]
		for _, n := range kids[parent] {
			out = append(out, behavior.TreeItem[K]{
				Key:      n.key,
				Disabled: core.Untracked(s.cx, n.disabled),
				Children: build(n),
			})
		}
		return out
	}
	return behavior.NewTreeCollection(build(nil))
}

// checkStates returns the collection of the mounted items and their
// checked states, tracked.
func (s *state[K]) checkStates() (*behavior.TreeCollection[K], map[K]behavior.TreeCheck) {
	ver, checked := s.ver.Get(), s.checked.Get()
	c := &s.checks
	if !c.ok || c.ver != ver || !slices.Equal(c.checked, checked) {
		coll := s.collection()
		*c = checkCache[K]{ok: true, ver: ver, checked: slices.Clone(checked), coll: coll,
			states: behavior.TreeCheckedStates(coll, checked, s.strategy)}
	}
	return c.coll, c.states
}

// check returns n's checked state, tracked.
func (n *node[K]) check() behavior.TreeCheck {
	if n.s.checked == nil {
		return behavior.TreeUnchecked
	}
	_, states := n.s.checkStates()
	return states[n.key]
}

// toggleCheck checks or unchecks n for reason, as CheckStrategy spreads it,
// and reports whether the change applied.
func (s *state[K]) toggleCheck(n *node[K], reason behavior.Reason) bool {
	if s.checked == nil || core.Untracked(s.cx, n.disabled) {
		return false
	}
	var coll *behavior.TreeCollection[K]
	s.cx.Untrack(func() { coll, _ = s.checkStates() })
	next := behavior.ToggleTreeChecked(coll, s.checked.Peek(), n.key, s.strategy)
	if next == nil {
		next = []K{}
	}
	return s.checked.Set(next, reason)
}

// setChecked requests keys checked for reason.
func (s *state[K]) setChecked(keys []K, reason behavior.Reason) error {
	if s.checked == nil {
		return fmt.Errorf("tree %q is not checkable", s.comp.Label())
	}
	keys = slices.Clone(keys)
	if keys == nil {
		keys = []K{}
	}
	if s.checked.Set(keys, reason) || slices.Equal(s.checked.Peek(), keys) {
		return nil
	}
	if err := primitive.Blocked(s.comp, s.checked, reason); err != nil {
		return err
	}
	return primitive.ErrCanceled
}

func (s *state[K]) checkedNames(keys []K) any {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = s.format(k)
	}
	return out
}

// registerChecks exposes the checked items as "checked" with the "check"
// and "setChecked" actions.
func (s *state[K]) registerChecks() {
	c := s.comp
	primitive.ExposeAs(c, "checked", s.checked, s.checkedNames)
	c.Action("check", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "check")
		if err != nil {
			return nil, err
		}
		n, err := s.find(want)
		if err != nil {
			return nil, err
		}
		if core.Untracked(s.cx, n.disabled) {
			return nil, fmt.Errorf("tree item %q is disabled", core.Untracked(s.cx, n.label))
		}
		before := slices.Clone(s.checked.Peek())
		if !s.toggleCheck(n, behavior.ReasonImperative) && slices.Equal(before, s.checked.Peek()) {
			if err := primitive.Blocked(c, s.checked, behavior.ReasonImperative); err != nil {
				return nil, err
			}
			return nil, primitive.ErrCanceled
		}
		return s.checkedNames(s.checked.Peek()), nil
	})
	c.Action("setChecked", func(args []any) (any, error) {
		wants, err := primitive.ArgStrings(args, "setChecked")
		if err != nil {
			return nil, err
		}
		keys := make([]K, 0, len(wants))
		for _, w := range wants {
			n, err := s.find(w)
			if err != nil {
				return nil, err
			}
			keys = append(keys, n.key)
		}
		if err := s.setChecked(keys, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		return s.checkedNames(s.checked.Peek()), nil
	})
}

// ItemCheckbox is the check box of the Item it is inside, in a Root with
// Checkable: pressing it checks or unchecks the item. It takes no keyboard
// focus and is hidden from screen readers, which hear the item's checked
// state and check it with Space. It shows the "checked", "unchecked" and
// "indeterminate" data states. In a Root without Checkable it renders
// nothing.
type ItemCheckbox struct {
	View core.View
}

// Render implements core.Node.
func (c ItemCheckbox) Render(cx *core.Scope) core.Node {
	b, ok := itemKey.Use(cx).(interface {
		bindCheckbox(*core.Scope, core.View) core.Node
	})
	if !ok {
		panic("tree.ItemCheckbox must be inside a tree.Item")
	}
	return b.bindCheckbox(cx, c.View)
}

func (n *node[K]) bindCheckbox(cx *core.Scope, v core.View) core.Node {
	if n.s.checked == nil {
		return nil
	}
	v = primitive.Part{
		Hidden:   func() bool { return true },
		NoFocus:  true,
		Disabled: n.disabled,
		OnPress:  func(core.PressEvent) { n.s.toggleCheck(n, behavior.ReasonItemPress) },
		PartStates: func() core.PartStates {
			return core.PartStates{Data: []string{n.check().String()}}
		},
	}.Bind(v)
	return primitive.TrackInput(cx, v)
}
