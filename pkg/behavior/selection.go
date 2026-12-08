package behavior

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// SelectionOptions configures a Selection made with NewSelectionWith.
type SelectionOptions[K comparable] struct {
	// Multiple lets several keys be selected at once.
	Multiple bool
	// Selectable reports whether key may be chosen, toggled or added by a
	// range or ToggleAll; every key may when nil. It does not pin a key:
	// replacing the selection still removes one that is not selectable.
	Selectable func(key K) bool
}

// Selection is a generic, reactive single- or multi-key selection model with
// keyboard cursor and Shift-range anchor tracking.
//
// The anchor is the key a range starts at: the last key set or toggled,
// or the one SetAnchor moves it to. SelectRange replaces the selection
// with a range, as Shift with a press or an arrow does; AddRange adds the
// range to what was selected as the anchor was set, as Shift with Control
// or Command does, so extending again replaces only the range.
type Selection[K comparable] struct {
	multiple   bool
	selectable func(K) bool
	version    *core.Signal[int]
	chosen     map[K]struct{}
	order      []K
	cursor     K
	hasCur     bool
	anchor     K
	hasAnc     bool
	// base is the selection as the anchor was set, which AddRange keeps.
	base []K
}

// NewSelection creates an empty Selection owned by cx.
func NewSelection[K comparable](cx *core.Scope, multiple bool) *Selection[K] {
	return NewSelectionWith(cx, SelectionOptions[K]{Multiple: multiple})
}

// NewSelectionWith creates an empty Selection owned by cx as opts say.
func NewSelectionWith[K comparable](cx *core.Scope, opts SelectionOptions[K]) *Selection[K] {
	return &Selection[K]{
		multiple:   opts.Multiple,
		selectable: opts.Selectable,
		version:    core.NewSignal(cx, 0),
		chosen:     map[K]struct{}{},
	}
}

func (s *Selection[K]) bump() { s.version.Update(func(n int) int { return n + 1 }) }

// Multiple reports whether multiple keys may be selected at once.
func (s *Selection[K]) Multiple() bool { return s.multiple }

// Selectable reports whether key may be chosen, toggled or added by a
// range or ToggleAll.
func (s *Selection[K]) Selectable(key K) bool {
	return s.selectable == nil || s.selectable(key)
}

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

// SetAnchor moves the range anchor to key without changing the selection,
// as an arrow moving the focus without Shift does; the next AddRange keeps
// what is selected now.
func (s *Selection[K]) SetAnchor(key K) {
	s.setAnchor(key)
	s.bump()
}

// ClearAnchor removes the range anchor: the next range starts at its
// target.
func (s *Selection[K]) ClearAnchor() {
	var zero K
	s.anchor, s.hasAnc = zero, false
	s.base = nil
	s.bump()
}

func (s *Selection[K]) setAnchor(key K) {
	s.anchor, s.hasAnc = key, true
	s.base = slices.Clone(s.order)
}

// replace makes keys the selection, without touching cursor or anchor.
func (s *Selection[K]) replace(keys []K) {
	clear(s.chosen)
	s.order = s.order[:0]
	for _, k := range keys {
		if _, ok := s.chosen[k]; !ok {
			s.chosen[k] = struct{}{}
			s.order = append(s.order, k)
		}
	}
}

// Set replaces the selection with keys (keeping only the last when
// !Multiple), leaving out keys that are not Selectable.
func (s *Selection[K]) Set(keys ...K) {
	if s.selectable != nil {
		keys = slices.DeleteFunc(slices.Clone(keys), func(k K) bool { return !s.selectable(k) })
	}
	if !s.multiple && len(keys) > 1 {
		keys = keys[len(keys)-1:]
	}
	s.replace(keys)
	if len(keys) > 0 {
		last := keys[len(keys)-1]
		s.cursor, s.hasCur = last, true
		s.setAnchor(last)
	}
	s.bump()
}

// Toggle adds or removes key and moves the cursor to it. A key that is not
// Selectable is left as it is.
func (s *Selection[K]) Toggle(key K) {
	if _, ok := s.chosen[key]; ok {
		delete(s.chosen, key)
		s.order = slices.DeleteFunc(s.order, func(k K) bool { return k == key })
		s.cursor, s.hasCur = key, true
		s.setAnchor(key)
		s.bump()
		return
	}
	if !s.Selectable(key) {
		return
	}
	if !s.multiple {
		s.Set(key)
		return
	}
	s.chosen[key] = struct{}{}
	s.order = append(s.order, key)
	s.cursor, s.hasCur = key, true
	s.setAnchor(key)
	s.bump()
}

// span returns the Selectable keys of ordered between the anchor (or
// target when unset) and target, and the anchor; ok is false when either
// is not in ordered.
func (s *Selection[K]) span(ordered []K, target K) (keys []K, anc K, ok bool) {
	anc = target
	if s.hasAnc {
		anc = s.anchor
	}
	from := slices.Index(ordered, anc)
	to := slices.Index(ordered, target)
	if from < 0 || to < 0 {
		return nil, anc, false
	}
	lo, hi := min(from, to), max(from, to)
	for _, k := range ordered[lo : hi+1] {
		if s.Selectable(k) {
			keys = append(keys, k)
		}
	}
	return keys, anc, true
}

// SelectRange selects all keys in ordered between the current anchor (or
// target if unset) and target inclusive, keeping anchor and moving cursor.
// Keys that are not Selectable are skipped.
func (s *Selection[K]) SelectRange(ordered []K, target K) {
	s.selectRange(ordered, target, false)
}

// AddRange is SelectRange keeping what was selected as the anchor was set:
// the range is added to it, and extending again replaces only the range.
func (s *Selection[K]) AddRange(ordered []K, target K) {
	s.selectRange(ordered, target, true)
}

func (s *Selection[K]) selectRange(ordered []K, target K, additive bool) {
	if !s.multiple {
		s.Set(target)
		return
	}
	keys, anc, ok := s.span(ordered, target)
	if !ok {
		s.Set(target)
		return
	}
	if !s.hasAnc {
		s.setAnchor(anc)
	}
	if additive {
		keys = append(slices.Clone(s.base), keys...)
	}
	s.replace(keys)
	s.anchor, s.hasAnc = anc, true
	s.cursor, s.hasCur = target, true
	s.bump()
}

// ToggleAll selects every Selectable key of ordered or, when they all are
// selected already, deselects them, as Control or Command with A does.
// Keys that are not Selectable keep their state. It does nothing unless
// Multiple.
func (s *Selection[K]) ToggleAll(ordered []K) {
	if !s.multiple {
		return
	}
	var avail []K
	all := true
	for _, k := range ordered {
		if !s.Selectable(k) {
			continue
		}
		avail = append(avail, k)
		if _, ok := s.chosen[k]; !ok {
			all = false
		}
	}
	if len(avail) == 0 {
		return
	}
	if all {
		s.order = slices.DeleteFunc(s.order, func(k K) bool { return slices.Contains(avail, k) })
		for _, k := range avail {
			delete(s.chosen, k)
		}
	} else {
		for _, k := range avail {
			if _, ok := s.chosen[k]; !ok {
				s.chosen[k] = struct{}{}
				s.order = append(s.order, k)
			}
		}
	}
	s.base = slices.Clone(s.order)
	s.bump()
}

// AllSelected reports whether every Selectable key of ordered is selected,
// and there is at least one, as a "select all" checkbox shows.
func (s *Selection[K]) AllSelected(ordered []K) bool {
	s.version.Get()
	n := 0
	for _, k := range ordered {
		if !s.Selectable(k) {
			continue
		}
		if _, ok := s.chosen[k]; !ok {
			return false
		}
		n++
	}
	return n > 0
}

// Clear removes all selected keys without clearing the cursor.
func (s *Selection[K]) Clear() {
	clear(s.chosen)
	s.order = s.order[:0]
	s.base = nil
	s.bump()
}

// SetCursor moves the keyboard cursor without changing selection.
func (s *Selection[K]) SetCursor(key K) {
	s.cursor, s.hasCur = key, true
	s.bump()
}
