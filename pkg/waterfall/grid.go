package waterfall

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// The waterfall is a tree grid, as WAI-ARIA's treegrid pattern has it: its
// rows and their cells are one Tab stop, and the arrow keys move the focus
// among them. A row the list keeps in a spare cell (core.Scope.Spare) is
// out of the grid until it shows a row again.

// rendered returns the row at index i while it shows in the list, nil
// otherwise. Tracked.
func (s *state[K]) rendered(i int) *rowCtx {
	s.shownVer.Get()
	if rc := s.shown[i]; rc != nil && !rc.cx.Spare() {
		return rc
	}
	return nil
}

// usableRow reports whether the focus may move to the row at i: a row that
// is not disabled, rendered or not. Tracked.
func (s *state[K]) usableRow(i int) bool {
	rows := s.rows.Get()
	return i >= 0 && i < len(rows) && !s.disabled(rows[i].Key)
}

// usable reports whether p is a rendered row's or cell's that the focus
// may land on. Tracked.
func (s *state[K]) usable(p cellPos) bool {
	rc := s.rendered(p.row)
	return rc != nil && s.usableRow(p.row) && p.col >= 0 && p.col < len(rc.refs) && rc.refs[p.col] != nil
}

// stop is the grid's Tab stop: where the focus is, else where it was while
// that is rendered, else the first selected row, else the first row.
// Tracked.
func (s *state[K]) stop() cellPos {
	if f := s.focus.Get(); f != nil && s.usable(*f) {
		return *f
	}
	if p := s.active.Get(); p.row >= 0 && s.usable(p) {
		return p
	}
	first := cellPos{row: -1}
	for i, row := range s.rows.Get() {
		p := cellPos{row: i}
		if !s.usable(p) {
			continue
		}
		if s.isSelected(row.Key) {
			return p
		}
		if first.row < 0 {
			first = p
		}
	}
	return first
}

// from is where the keys move from: the focus, else where it last was.
func (s *state[K]) from() (cellPos, bool) {
	if f := s.focus.Get(); f != nil {
		return *f, true
	}
	if p := s.active.Get(); p.row >= 0 {
		return p, true
	}
	return cellPos{}, false
}

// moveTo moves the focus to p, revealing its row first when it is not
// rendered.
func (s *state[K]) moveTo(p cellPos) {
	s.active.Set(p)
	s.focusRow(p.row, p.col)
}

// colIn is col in the row at i: the row for 0, else col, or the last cell
// of a rendered row with fewer.
func (s *state[K]) colIn(i, col int) int {
	if col <= 0 {
		return 0
	}
	if rc := s.rendered(i); rc != nil {
		return max(min(col, len(rc.refs)-1), 0)
	}
	return col
}

// vertical moves to the next usable row from the focus's by step, keeping
// the column; with edge, to the first usable row from the start (step 1)
// or the end (-1).
func (s *state[K]) vertical(step int, edge bool) {
	cur, ok := s.from()
	if !ok {
		return
	}
	n := len(s.rows.Get())
	start := cur.row + step
	if edge {
		start = 0
		if step < 0 {
			start = n - 1
		}
	}
	for i := start; i >= 0 && i < n; i += step {
		if i == cur.row {
			return
		}
		if s.usableRow(i) {
			s.moveTo(cellPos{row: i, col: s.colIn(i, cur.col)})
			return
		}
	}
}

// horizontal moves within the row, forward or back: from the row to its
// first cell, from cell to cell, and from its first cell to the row.
func (s *state[K]) horizontal(forward bool) {
	cur, ok := s.from()
	if !ok {
		return
	}
	rc := s.rendered(cur.row)
	if rc == nil {
		return
	}
	col := cur.col - 1
	if forward {
		col = cur.col + 1
	}
	if col >= 0 && col < len(rc.refs) {
		s.moveTo(cellPos{row: cur.row, col: col})
	}
}

// edge is Home and End: to the first or last row from a row, else to the
// row's first or last cell.
func (s *state[K]) edge(last bool) {
	cur, ok := s.from()
	if !ok {
		return
	}
	if cur.col == 0 {
		if last {
			s.vertical(-1, true)
		} else {
			s.vertical(1, true)
		}
		return
	}
	rc := s.rendered(cur.row)
	if rc == nil {
		return
	}
	col := 1
	if last {
		col = len(rc.refs) - 1
	}
	if col != cur.col {
		s.moveTo(cellPos{row: cur.row, col: col})
	}
}

// right is Right: on a collapsed branch row it expands it, else the focus
// moves forward.
func (s *state[K]) right() {
	if f := s.focus.Get(); f != nil && f.col == 0 {
		if rows := s.rows.Get(); f.row < len(rows) && rows[f.row].Branch && !rows[f.row].Expanded {
			s.expandRow(f.row, true)
			return
		}
	}
	s.horizontal(true)
}

// left is Left: from a cell back, on an expanded branch row it collapses
// it, and on another row it moves to the row's parent.
func (s *state[K]) left() {
	f := s.focus.Get()
	if f == nil || f.col > 0 {
		s.horizontal(false)
		return
	}
	rows := s.rows.Get()
	if f.row >= len(rows) {
		return
	}
	row := rows[f.row]
	switch {
	case row.Branch && row.Expanded:
		s.expandRow(f.row, false)
	case row.HasParent:
		if i := s.rowIndex(row.Parent); i >= 0 {
			s.moveTo(cellPos{row: i})
		}
	}
}

// keys binds the grid's keys while the focus is in it; they read the grid
// untracked. Right and Left trade places right to left.
func (s *state[K]) keys() core.Node {
	return core.Show{
		When: func() bool { return s.focus.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			rtl := func() bool { return core.Untracked(cx, cx.Env().RTL) }
			bind := func(key string, repeat bool, run func()) {
				opts := core.KeyOptions{When: core.KeyNotEditing, Repeat: repeat}
				cx.OnKeyWith(key, opts, primitive.KeyHandler(cx, func() { cx.Untrack(run) }))
			}
			bind("up", true, func() { s.vertical(-1, false) })
			bind("down", true, func() { s.vertical(1, false) })
			bind("left", true, func() {
				if rtl() {
					s.right()
				} else {
					s.left()
				}
			})
			bind("right", true, func() {
				if rtl() {
					s.left()
				} else {
					s.right()
				}
			})
			bind("home", false, func() { s.edge(false) })
			bind("end", false, func() { s.edge(true) })
			bind("mod+home", false, func() { s.vertical(1, true) })
			bind("mod+end", false, func() { s.vertical(-1, true) })
			return nil
		},
	}
}

// bindItem makes v the view of the row's or a cell's place p: a stop of the
// focus while it is the grid's, or while the keys move the focus to it,
// reporting the focus to the grid; a press focuses it and selects the row.
func (rc *rowCtx) bindItem(cx *core.Scope, v core.View, p cellPos) core.View {
	root := rc.root
	ref := v.Ref
	v.Focusable = func() bool { return root.moving.Get() == ref || root.stop() == p }
	v = primitive.Part{
		Scope:     cx,
		OnKeyDown: func(ev core.KeyEvent) bool { return root.keyDown(p, ev) },
		OnFocus:   func() { root.focused(p, true) },
		OnBlur:    func() { root.focused(p, false) },
		OnPress: func(core.PressEvent) {
			if !core.Untracked(cx, rc.disabled) {
				root.focusAt(p)
			}
			root.press(rc.index)
		},
	}.Bind(v)
	return v
}

// focusAt focuses p unless the focus is there.
func (s *state[K]) focusAt(p cellPos) {
	if f := s.focus.GetUntracked(); f != nil && *f == p {
		return
	}
	s.moveTo(p)
}
