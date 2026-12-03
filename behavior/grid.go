package behavior

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// GridOptions configures 2D GridFocus navigation.
type GridOptions struct {
	// WrapRows wraps horizontal movement to the previous/next row at row edges.
	WrapRows bool
	// Manual moves focus without calling a cell's Activate callback.
	Manual bool
	// PageSize returns how many rows Page Up and Page Down move, usually
	// the rows in view; nil or below 1 leaves those keys alone.
	PageSize func() int
	// Rows and Cols give the size of a grid that renders only some of its
	// cells, as a virtualized one: the keys then move through every cell
	// within them, rendered or not, and Reveal renders a cell before it
	// takes the focus. Without them the grid is the cells bound.
	Rows, Cols func() int
	// CellDisabled reports whether a cell that is not rendered is
	// disabled; rendered cells use their own Disabled.
	CellDisabled func(cell GridPosition) bool
	// Reveal brings a cell that is not rendered into view, as scrolling a
	// virtualized list to its row. The focus lands as the cell binds,
	// unless the focus moved meanwhile.
	Reveal func(cell GridPosition)
	// OnMove runs as the active cell moves by a key, a press or FocusCell,
	// with where it came from and whether Shift was held, as a range
	// selection extends.
	OnMove func(cell GridPosition, details GridMove)
}

// GridPosition is a cell's row and column, from zero.
type GridPosition struct {
	Row, Col int
}

// GridMove tells GridOptions.OnMove how the active cell moved.
type GridMove struct {
	// From is the cell left; HasFrom is false when the grid had none.
	From    GridPosition
	HasFrom bool
	// Reason is ReasonListNavigation for a key, ReasonItemPress for a
	// press and ReasonImperative for FocusCell.
	Reason Reason
	// Shift reports Shift held with the key or press.
	Shift bool
}

// GridCell configures one cell in a GridFocus grid.
type GridCell struct {
	Row      int
	Col      int
	Current  func() bool
	Disabled func() bool
	Activate func()
	// Live, when set, reports whether the cell still shows the cell at Row
	// and Col: a virtualized list keeps a row it no longer shows mounted,
	// waiting to show another, and the grid leaves its cells out until it
	// is gone.
	Live func() bool
}

type gridEntry struct {
	pos      GridPosition
	ref      *core.Ref
	current  func() bool
	disabled func() bool
	activate func()
	live     func() bool
	stop     *core.Signal[bool]
}

// isLive reports whether e is a cell of the grid, not a row's left in a
// list's spare cell.
func (e *gridEntry) isLive() bool { return e.live == nil || e.live() }

// GridFocus maintains a single keyboard Tab stop across a 2D grid of cells,
// supporting arrow keys (with RTL horizontal mirroring), Home/End per row,
// Mod+Home/End (Ctrl, or Command on Apple platforms) to the grid's
// corners, Page Up/Down by PageSize rows and Shift with any of them for
// range selection.
type GridFocus struct {
	cx      *core.Scope
	opts    GridOptions
	cells   []*gridEntry
	changed *core.Signal[int]
	focus   *core.Signal[*gridEntry]
	// active is the cell the focus is on or moving to; pending is a
	// revealed cell to focus as it binds, from where the focus was.
	active      *core.Signal[*GridPosition]
	pending     *GridPosition
	pendingFrom *core.Ref
}

// NewGridFocus creates a 2D roving focus controller owned by cx.
func NewGridFocus(cx *core.Scope, opts GridOptions) *GridFocus {
	g := &GridFocus{
		cx:      cx,
		opts:    opts,
		changed: core.NewSignal(cx, 0),
		focus:   core.NewSignal[*gridEntry](cx, nil),
		active:  core.NewSignal[*GridPosition](cx, nil),
	}
	var shown *gridEntry
	cx.Effect(func() {
		next := g.stop()
		if next == shown {
			return
		}
		if shown != nil {
			shown.stop.Set(false)
		}
		if next != nil {
			next.stop.Set(true)
		}
		shown = next
	})
	return g
}

func (g *GridFocus) virtual() bool { return g.opts.Rows != nil && g.opts.Cols != nil }

func (g *GridFocus) sorted() {
	slices.SortStableFunc(g.cells, func(a, b *gridEntry) int {
		if a.pos.Row != b.pos.Row {
			if a.pos.Row < b.pos.Row {
				return -1
			}
			return 1
		}
		if a.pos.Col != b.pos.Col {
			if a.pos.Col < b.pos.Col {
				return -1
			}
			return 1
		}
		return 0
	})
}

func (g *GridFocus) entryAt(p GridPosition) *gridEntry {
	for _, e := range g.cells {
		if e.pos == p && core.Untracked(g.cx, e.isLive) {
			return e
		}
	}
	return nil
}

func (g *GridFocus) stop() *gridEntry {
	g.changed.Get()
	g.sorted()
	enabled := func(e *gridEntry) bool { return e.isLive() && !e.disabled() }
	if e := g.focus.Get(); e != nil && slices.Contains(g.cells, e) && enabled(e) {
		return e
	}
	if g.virtual() {
		// A virtualized grid keeps the stop on the active cell while it is
		// rendered: it may scroll away and back.
		if p := g.active.Get(); p != nil {
			if e := g.entryAt(*p); e != nil && enabled(e) {
				return e
			}
		}
	}
	var first *gridEntry
	for _, e := range g.cells {
		if !enabled(e) {
			continue
		}
		if e.current() {
			return e
		}
		if first == nil {
			first = e
		}
	}
	return first
}

// Focused returns the Ref of the currently focused cell, or nil.
func (g *GridFocus) Focused() *core.Ref {
	if e := g.focus.Get(); e != nil {
		return e.ref
	}
	return nil
}

// Active returns the cell the focus is on or moving to, and false before
// the grid had one. Tracked.
func (g *GridFocus) Active() (GridPosition, bool) {
	if p := g.active.Get(); p != nil {
		return *p, true
	}
	return GridPosition{}, false
}

// Bind enrolls v as a grid cell at (cell.Row, cell.Col) for cx's lifetime.
// A press on the cell focuses it and reports OnMove for ReasonItemPress.
func (g *GridFocus) Bind(cx *core.Scope, v core.View, cell GridCell) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	current := cell.Current
	if current == nil {
		current = func() bool { return false }
	}
	disabled := cell.Disabled
	if disabled == nil {
		disabled = v.Disabled
	}
	if disabled == nil {
		disabled = func() bool { return false }
	}
	entry := &gridEntry{
		pos:      GridPosition{Row: cell.Row, Col: cell.Col},
		ref:      v.Ref,
		current:  current,
		disabled: disabled,
		activate: cell.Activate,
		live:     cell.Live,
		stop:     core.NewSignal(cx, false),
	}
	g.cells = append(g.cells, entry)
	cx.Untrack(func() { g.changed.Update(func(n int) int { return n + 1 }) })
	if p := g.pending; p != nil && *p == entry.pos {
		from := g.pendingFrom
		g.pending, g.pendingFrom = nil, nil
		cx.Post(func() {
			if slices.Contains(g.cells, entry) && focusStayed(g.cx, from) {
				g.focusEntry(entry, true)
			}
		})
	}
	cx.Cleanup(func() {
		g.cells = slices.DeleteFunc(g.cells, func(e *gridEntry) bool { return e == entry })
		cx.Untrack(func() {
			if g.focus.GetUntracked() == entry {
				g.focus.Set(nil)
			}
			g.changed.Update(func(n int) int { return n + 1 })
		})
	})

	v.Focusable = entry.stop.Get
	onFocus, onBlur := v.OnFocus, v.OnBlur
	v.OnFocus = func() {
		g.focus.Set(entry)
		if p := g.active.GetUntracked(); p == nil || *p != entry.pos {
			pos := entry.pos
			g.active.Set(&pos)
		}
		if onFocus != nil {
			onFocus()
		}
	}
	v.OnBlur = func() {
		if g.focus.GetUntracked() == entry {
			g.focus.Set(nil)
		}
		if onBlur != nil {
			onBlur()
		}
	}
	if press := v.OnPress; press != nil || g.opts.OnMove != nil {
		v.OnPress = func(ev core.PressEvent) {
			if !core.Untracked(g.cx, entry.disabled) {
				g.moveTo(entry.pos, ReasonItemPress, ev.Modifiers.Shift)
			}
			if press != nil {
				press(ev)
			}
		}
	}
	return v
}

// size is the grid's rows and columns: Rows and Cols, or past the bound
// cells.
func (g *GridFocus) size() (rows, cols int) {
	if g.virtual() {
		return core.Untracked(g.cx, g.opts.Rows), core.Untracked(g.cx, g.opts.Cols)
	}
	for _, e := range g.cells {
		if core.Untracked(g.cx, e.isLive) {
			rows, cols = max(rows, e.pos.Row+1), max(cols, e.pos.Col+1)
		}
	}
	return rows, cols
}

// usable reports whether p is a cell the keys can focus: a bound enabled
// cell, or in a virtualized grid one not disabled.
func (g *GridFocus) usable(p GridPosition) bool {
	if e := g.entryAt(p); e != nil {
		return !core.Untracked(g.cx, e.disabled)
	}
	if !g.virtual() {
		return false
	}
	rows, cols := g.size()
	if p.Row < 0 || p.Col < 0 || p.Row >= rows || p.Col >= cols {
		return false
	}
	return g.opts.CellDisabled == nil || !core.Untracked(g.cx, func() bool { return g.opts.CellDisabled(p) })
}

// from is the cell moves start at.
func (g *GridFocus) from() (GridPosition, bool) {
	if e := g.focus.GetUntracked(); e != nil {
		return e.pos, true
	}
	if p := g.active.GetUntracked(); p != nil && g.virtual() {
		return *p, true
	}
	return GridPosition{}, false
}

// scan returns the first usable cell from p on in reading order, by step
// (1 or -1), within the row unless across.
func (g *GridFocus) scan(p GridPosition, step int, across bool) (GridPosition, bool) {
	rows, cols := g.size()
	if cols == 0 {
		return GridPosition{}, false
	}
	for i := p.Row*cols + p.Col; i >= 0 && i < rows*cols; i += step {
		q := GridPosition{Row: i / cols, Col: i % cols}
		if !across && q.Row != p.Row {
			break
		}
		if g.usable(q) {
			return q, true
		}
	}
	return GridPosition{}, false
}

// nearestInRow returns the usable cell in row nearest to col.
func (g *GridFocus) nearestInRow(row, col int) (GridPosition, bool) {
	_, cols := g.size()
	for d := 0; d < cols+col+1; d++ {
		for _, c := range []int{col - d, col + d} {
			if c >= 0 && c < cols && g.usable(GridPosition{Row: row, Col: c}) {
				return GridPosition{Row: row, Col: c}, true
			}
		}
	}
	return GridPosition{}, false
}

// rowsFrom returns the first row from start on, by step, holding a usable
// cell, and that cell nearest to col.
func (g *GridFocus) rowsFrom(start, step, col int) (GridPosition, bool) {
	rows, _ := g.size()
	for r := start; r >= 0 && r < rows; r += step {
		if q, ok := g.nearestInRow(r, col); ok {
			return q, true
		}
	}
	return GridPosition{}, false
}

// first is the grid's first usable cell, or its last.
func (g *GridFocus) corner(first bool) (GridPosition, bool) {
	if first {
		return g.scan(GridPosition{}, 1, true)
	}
	rows, cols := g.size()
	return g.scan(GridPosition{Row: rows - 1, Col: cols - 1}, -1, true)
}

// Move moves focus by (dRow, dCol) from the currently focused cell, skipping
// disabled cells.
func (g *GridFocus) Move(dRow, dCol int) bool { return g.move(dRow, dCol, false) }

func (g *GridFocus) move(dRow, dCol int, shift bool) bool {
	g.sorted()
	cur, ok := g.from()
	if !ok {
		if p, ok := g.corner(true); ok {
			return g.moveTo(p, ReasonListNavigation, shift)
		}
		return false
	}
	var target GridPosition
	found := false
	switch {
	case dRow == 0 && dCol != 0:
		step := 1
		if dCol < 0 {
			step = -1
		}
		_, cols := g.size()
		next := cur.Row*cols + cur.Col + step
		if next >= 0 && cols > 0 {
			target, found = g.scan(GridPosition{Row: next / cols, Col: next % cols}, step, g.opts.WrapRows)
			if found && !g.opts.WrapRows && target.Row != cur.Row {
				found = false
			}
		}
	case dRow != 0 && dCol == 0:
		step := 1
		if dRow < 0 {
			step = -1
		}
		target, found = g.rowsFrom(cur.Row+step, step, cur.Col)
	}
	if !found || target == cur {
		return false
	}
	return g.moveTo(target, ReasonListNavigation, shift)
}

// MovePage moves focus PageSize rows down (pages > 0) or up, keeping the
// column, to the last row with a usable cell when the grid ends first.
func (g *GridFocus) MovePage(pages int) bool { return g.movePage(pages, false) }

func (g *GridFocus) movePage(pages int, shift bool) bool {
	if g.opts.PageSize == nil || pages == 0 {
		return false
	}
	n := core.Untracked(g.cx, g.opts.PageSize)
	if n < 1 {
		return false
	}
	g.sorted()
	cur, ok := g.from()
	if !ok {
		return false
	}
	rows, _ := g.size()
	step := 1
	if pages < 0 {
		step = -1
	}
	row := min(max(cur.Row+pages*n, 0), rows-1)
	// The row a page lands on, or the nearest before it with a usable cell.
	target, found := g.rowsFrom(row, -step, cur.Col)
	if found && (target.Row-cur.Row)*step <= 0 {
		found = false
	}
	if !found || target == cur {
		return false
	}
	return g.moveTo(target, ReasonListNavigation, shift)
}

// MoveRowEdge moves to the first (start=true) or last (start=false) enabled
// cell in the current row.
func (g *GridFocus) MoveRowEdge(start bool) bool { return g.moveRowEdge(start, false) }

func (g *GridFocus) moveRowEdge(start, shift bool) bool {
	g.sorted()
	cur, ok := g.from()
	if !ok {
		return false
	}
	_, cols := g.size()
	var target GridPosition
	var found bool
	if start {
		target, found = g.scan(GridPosition{Row: cur.Row}, 1, false)
	} else {
		target, found = g.scan(GridPosition{Row: cur.Row, Col: cols - 1}, -1, false)
	}
	if !found || target == cur {
		return false
	}
	return g.moveTo(target, ReasonListNavigation, shift)
}

// MoveGridEdge moves to the first (first=true) or last (first=false) enabled
// cell in the entire grid: its top-left and bottom-right corners.
func (g *GridFocus) MoveGridEdge(first bool) bool { return g.moveGridEdge(first, false) }

func (g *GridFocus) moveGridEdge(first, shift bool) bool {
	g.sorted()
	target, found := g.corner(first)
	if cur, ok := g.from(); !found || ok && target == cur {
		return false
	}
	return g.moveTo(target, ReasonListNavigation, shift)
}

// FocusCell moves the focus to the cell at p, revealing it first when it
// is not rendered, for ReasonImperative; a pointer handler passes Shift
// as range selection needs it. It reports false for a cell the keys
// cannot reach.
func (g *GridFocus) FocusCell(p GridPosition, shift bool) bool {
	if !g.usable(p) {
		return false
	}
	return g.moveTo(p, ReasonImperative, shift)
}

// moveTo makes p the active cell and focuses it, through Reveal when it is
// not rendered, then reports OnMove.
func (g *GridFocus) moveTo(p GridPosition, reason Reason, shift bool) bool {
	prev := g.active.GetUntracked()
	pos := p
	g.active.Set(&pos)
	if e := g.entryAt(p); e != nil {
		g.pending, g.pendingFrom = nil, nil
		// A press runs the cell's own handler instead of Activate.
		g.focusEntry(e, reason != ReasonItemPress)
	} else {
		var from *core.Ref
		if e := g.focus.GetUntracked(); e != nil {
			from = e.ref
		} else {
			from = core.FocusedRef(g.cx)
		}
		g.pending, g.pendingFrom = &pos, from
		pending := g.pending
		g.cx.AfterFunc(pendingFocusWait, func() {
			if g.pending == pending {
				g.pending, g.pendingFrom = nil, nil
			}
		})
		if g.opts.Reveal != nil {
			g.opts.Reveal(p)
		}
	}
	if g.opts.OnMove != nil {
		d := GridMove{Reason: reason, Shift: shift}
		if prev != nil {
			d.From, d.HasFrom = *prev, true
		}
		g.opts.OnMove(p, d)
	}
	return true
}

func (g *GridFocus) focusEntry(target *gridEntry, activate bool) {
	g.focus.Set(target)
	target.ref.Focus()
	if activate && !g.opts.Manual && target.activate != nil {
		target.activate()
	}
}

// Keys returns a node binding 2D grid keys while a cell in the grid is focused.
func (g *GridFocus) Keys() core.Node {
	return core.Show{
		When: func() bool { return g.focus.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			opts := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
			env := cx.Env()
			rtl := func() bool { return core.Untracked(cx, env.RTL) }
			for _, shift := range []bool{false, true} {
				prefix := ""
				if shift {
					prefix = "shift+"
				}
				cx.OnKeyWith(prefix+"left", opts, func() {
					if rtl() {
						g.move(0, 1, shift)
					} else {
						g.move(0, -1, shift)
					}
				})
				cx.OnKeyWith(prefix+"right", opts, func() {
					if rtl() {
						g.move(0, -1, shift)
					} else {
						g.move(0, 1, shift)
					}
				})
				cx.OnKeyWith(prefix+"up", opts, func() { g.move(-1, 0, shift) })
				cx.OnKeyWith(prefix+"down", opts, func() { g.move(1, 0, shift) })
				cx.OnKeyWith(prefix+"home", opts, func() { g.moveRowEdge(true, shift) })
				cx.OnKeyWith(prefix+"end", opts, func() { g.moveRowEdge(false, shift) })
				cx.OnKeyWith(prefix+"mod+home", opts, func() { g.moveGridEdge(true, shift) })
				cx.OnKeyWith(prefix+"mod+end", opts, func() { g.moveGridEdge(false, shift) })
				if g.opts.PageSize != nil {
					cx.OnKeyWith(prefix+"pageup", opts, func() { g.movePage(-1, shift) })
					cx.OnKeyWith(prefix+"pagedown", opts, func() { g.movePage(1, shift) })
				}
			}
			return nil
		},
	}
}
