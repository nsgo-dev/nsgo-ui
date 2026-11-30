package behavior

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// sortEntry is a bound item of a Reorder, TreeReorder or Transfer.
type sortEntry[K comparable] struct {
	key      K
	ref      *core.Ref
	disabled func() bool
}

// sortItems holds the bound items of a sortable.
type sortItems[K comparable] struct {
	cx      *core.Scope
	entries []*sortEntry[K]
}

func (s *sortItems[K]) add(cx *core.Scope, e *sortEntry[K], gone func(K)) {
	s.entries = append(s.entries, e)
	cx.Cleanup(func() {
		s.entries = slices.DeleteFunc(s.entries, func(x *sortEntry[K]) bool { return x == e })
		if gone != nil && s.entry(e.key) == nil {
			gone(e.key)
		}
	})
}

func (s *sortItems[K]) entry(key K) *sortEntry[K] {
	for _, e := range s.entries {
		if e.key == key {
			return e
		}
	}
	return nil
}

// fixed reports whether key is a disabled item, which stays in place.
func (s *sortItems[K]) fixed(key K) bool {
	e := s.entry(key)
	return e != nil && e.disabled != nil && core.Untracked(s.cx, e.disabled)
}

// bounds returns key's box, when it is laid out.
func (s *sortItems[K]) bounds(key K) (core.Bounds, bool) {
	e := s.entry(key)
	if e == nil {
		return core.Bounds{}, false
	}
	b, ok := e.ref.Bounds()
	return b, ok && (b.Size.Width > 0 || b.Size.Height > 0)
}

// focused reports whether one of keys' views holds the focus.
func (s *sortItems[K]) focused(keys []K) bool {
	for _, k := range keys {
		if e := s.entry(k); e != nil && e.ref.HoldsFocus() {
			return true
		}
	}
	return false
}

// keepFocus keeps the focus on key's view as a change rebuilds it.
func (s *sortItems[K]) keepFocus(key K) {
	KeepFocus(s.cx, func() *core.Ref {
		if e := s.entry(key); e != nil {
			return e.ref
		}
		return nil
	})
}

// center returns the middle of b.
func center(b core.Bounds) core.Point {
	return core.Point{X: b.Origin.X + b.Size.Width/2, Y: b.Origin.Y + b.Size.Height/2}
}

// dragCenter is where the middle of the dragged view is now.
func dragCenter(ev DragEvent) core.Point {
	c := center(ev.Origin)
	return core.Point{X: c.X + ev.Offset.X, Y: c.Y + ev.Offset.Y}
}

// without returns order without keys.
func without[K comparable](order, keys []K) []K {
	return slices.DeleteFunc(slices.Clone(order), func(k K) bool { return slices.Contains(keys, k) })
}

// placeGroup moves group to the movable slot p of order: the movable
// items (those fixed does not hold in place) other than group run in
// order, group goes before the p-th of them, and the fixed items keep
// their indices.
func placeGroup[K comparable](order, group []K, fixed func(K) bool, p int) []K {
	var movable []K
	for _, k := range order {
		if !fixed(k) && !slices.Contains(group, k) {
			movable = append(movable, k)
		}
	}
	p = max(0, min(p, len(movable)))
	movable = slices.Insert(movable, p, group...)
	out := make([]K, 0, len(order))
	i := 0
	for _, k := range order {
		if fixed(k) && !slices.Contains(group, k) {
			out = append(out, k)
			continue
		}
		out = append(out, movable[i])
		i++
	}
	return out
}

// slotOf returns the movable slot group is in within order.
func slotOf[K comparable](order, group []K, fixed func(K) bool) int {
	p := 0
	for _, k := range order {
		if slices.Contains(group, k) {
			return p
		}
		if !fixed(k) {
			p++
		}
	}
	return p
}

// groupOf returns the keys a drag of key carries: every movable selected
// key, in order, when key is one of them, else key alone.
func groupOf[K comparable](order []K, key K, selected func() []K, fixed func(K) bool) []K {
	if selected == nil {
		return []K{key}
	}
	sel := selected()
	if !slices.Contains(sel, key) {
		return []K{key}
	}
	var out []K
	for _, k := range order {
		if slices.Contains(sel, k) && (k == key || !fixed(k)) {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return []K{key}
	}
	return out
}

// groupLabel names the dragged keys for announcements.
func groupLabel[K comparable](keys []K, label func(K) string) string {
	if len(keys) == 1 {
		return label(keys[0])
	}
	return fmt.Sprintf("%d items", len(keys))
}

// dragKey is what a key does during a keyboard drag.
type dragKey uint8

const (
	dragKeyNone dragKey = iota
	dragKeyPrev
	dragKeyNext
	// dragKeyBack and dragKeyForward are the cross axis: rows in a grid,
	// depth in a tree, lists in a Transfer.
	dragKeyBack
	dragKeyForward
	dragKeyHome
	dragKeyEnd
	dragKeyDrop
	dragKeyCancel
	dragKeyTab
)

// readDragKey maps ev to a dragKey: the main axis runs along horizontal
// (Left and Right, mirrored in RTL) or Up and Down, the cross axis along
// the other pair.
func readDragKey(ev core.KeyEvent, horizontal, rtl bool) dragKey {
	m := ev.Modifiers
	if m.Control || m.Alt || m.Platform {
		return dragKeyNone
	}
	left, right := dragKeyBack, dragKeyForward
	up, down := dragKeyPrev, dragKeyNext
	if horizontal {
		left, right, up, down = dragKeyPrev, dragKeyNext, dragKeyBack, dragKeyForward
	}
	if rtl {
		left, right = right, left
	}
	switch ev.Key {
	case "left":
		return left
	case "right":
		return right
	case "up":
		return up
	case "down":
		return down
	case "home":
		return dragKeyHome
	case "end":
		return dragKeyEnd
	case "space", "enter":
		if ev.Repeat {
			return dragKeyNone
		}
		return dragKeyDrop
	case "escape":
		return dragKeyCancel
	case "tab":
		return dragKeyTab
	}
	return dragKeyNone
}

// pickUpKey reports whether ev picks an item up: Space without modifiers.
func pickUpKey(ev core.KeyEvent) bool {
	m := ev.Modifiers
	return ev.Key == "space" && !ev.Repeat && !m.Shift && !m.Control && !m.Alt && !m.Platform
}

// sortStates adds the "dragging" data state to a bound view while dragged.
func sortStates(v core.View, dragging func() bool) core.View {
	states := v.PartStates
	v.PartStates = func() core.PartStates {
		var ps core.PartStates
		if states != nil {
			ps = states()
		}
		if dragging() {
			ps.Data = append(slices.Clip(ps.Data), "dragging")
		}
		return ps
	}
	return v
}

// before reports whether an item laid out in b comes before the point p
// in a vertical list, a horizontal one or a grid read in rows.
func before(b core.Bounds, p core.Point, layout ReorderLayout, rtl bool) bool {
	c := center(b)
	switch layout {
	case ReorderHorizontal:
		if rtl {
			return c.X > p.X
		}
		return c.X < p.X
	case ReorderGrid:
		if p.Y >= b.Origin.Y+b.Size.Height {
			return true
		}
		if p.Y < b.Origin.Y {
			return false
		}
		if rtl {
			return c.X > p.X
		}
		return c.X < p.X
	}
	return c.Y < p.Y
}
