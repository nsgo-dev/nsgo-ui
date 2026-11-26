package behavior

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// Selection is a generic, reactive single- or multi-key selection model with
// keyboard cursor and Shift-range anchor tracking.
type Selection[K comparable] struct {
	multiple bool
	version  *core.Signal[int]
	chosen   map[K]struct{}
	order    []K
	cursor   K
	hasCur   bool
	anchor   K
	hasAnc   bool
}

// NewSelection creates an empty Selection owned by cx.
func NewSelection[K comparable](cx *core.Scope, multiple bool) *Selection[K] {
	return &Selection[K]{
		multiple: multiple,
		version:  core.NewSignal(cx, 0),
		chosen:   map[K]struct{}{},
	}
}

func (s *Selection[K]) bump() { s.version.Update(func(n int) int { return n + 1 }) }

// Multiple reports whether multiple keys may be selected at once.
func (s *Selection[K]) Multiple() bool { return s.multiple }

// Has reports whether key is currently selected.
func (s *Selection[K]) Has(key K) bool {
	s.version.Get()
	_, ok := s.chosen[key]
	return ok
}

// Keys returns the selected keys in selection order.
func (s *Selection[K]) Keys() []K {
	s.version.Get()
	return slices.Clone(s.order)
}

// Len returns the number of selected keys.
func (s *Selection[K]) Len() int {
	s.version.Get()
	return len(s.order)
}

// Cursor returns the focused key and whether one is set.
func (s *Selection[K]) Cursor() (K, bool) {
	s.version.Get()
	return s.cursor, s.hasCur
}

// Anchor returns the range anchor key and whether one is set.
func (s *Selection[K]) Anchor() (K, bool) {
	s.version.Get()
	return s.anchor, s.hasAnc
}

// Set replaces the selection with keys (keeping only the last when !Multiple).
func (s *Selection[K]) Set(keys ...K) {
	if !s.multiple && len(keys) > 1 {
		keys = keys[len(keys)-1:]
	}
	clear(s.chosen)
	s.order = s.order[:0]
	for _, k := range keys {
		if _, ok := s.chosen[k]; !ok {
			s.chosen[k] = struct{}{}
			s.order = append(s.order, k)
		}
	}
	if len(keys) > 0 {
		last := keys[len(keys)-1]
		s.cursor, s.hasCur = last, true
		s.anchor, s.hasAnc = last, true
	}
	s.bump()
}

// Toggle adds or removes key and moves the cursor to it.
func (s *Selection[K]) Toggle(key K) {
	if _, ok := s.chosen[key]; ok {
		delete(s.chosen, key)
		s.order = slices.DeleteFunc(s.order, func(k K) bool { return k == key })
		s.cursor, s.hasCur = key, true
		s.anchor, s.hasAnc = key, true
		s.bump()
		return
	}
	if !s.multiple {
		s.Set(key)
		return
	}
	s.chosen[key] = struct{}{}
	s.order = append(s.order, key)
	s.cursor, s.hasCur = key, true
	s.anchor, s.hasAnc = key, true
	s.bump()
}

// SelectRange selects all keys in ordered between the current anchor (or
// target if unset) and target inclusive, keeping anchor and moving cursor.
func (s *Selection[K]) SelectRange(ordered []K, target K) {
	if !s.multiple {
		s.Set(target)
		return
	}
	anc := target
	if s.hasAnc {
		anc = s.anchor
	}
	from := slices.Index(ordered, anc)
	to := slices.Index(ordered, target)
	if from < 0 || to < 0 {
		s.Set(target)
		return
	}
	lo, hi := min(from, to), max(from, to)
	clear(s.chosen)
	s.order = s.order[:0]
	for _, k := range ordered[lo : hi+1] {
		if _, ok := s.chosen[k]; !ok {
			s.chosen[k] = struct{}{}
			s.order = append(s.order, k)
		}
	}
	s.anchor, s.hasAnc = anc, true
	s.cursor, s.hasCur = target, true
	s.bump()
}

// Clear removes all selected keys without clearing the cursor.
func (s *Selection[K]) Clear() {
	clear(s.chosen)
	s.order = s.order[:0]
	s.bump()
}

// SetCursor moves the keyboard cursor without changing selection.
func (s *Selection[K]) SetCursor(key K) {
	s.cursor, s.hasCur = key, true
	s.bump()
}
