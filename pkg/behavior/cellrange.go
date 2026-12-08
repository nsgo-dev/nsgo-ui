package behavior

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// CellArea is a rectangle of cells from Anchor, where it started, to End,
// where it was extended to; either may be the top or the bottom, the
// start or the end.
type CellArea struct {
	Anchor, End GridPosition
}

// Bounds returns the rows and columns the area covers.
func (a CellArea) Bounds() CellBounds {
	return CellBounds{
		Top: min(a.Anchor.Row, a.End.Row), Bottom: max(a.Anchor.Row, a.End.Row),
		Start: min(a.Anchor.Col, a.End.Col), End: max(a.Anchor.Col, a.End.Col),
	}
}

// CellBounds are the inclusive rows (Top to Bottom) and columns (Start to
// End, from the start side, the left one unless right to left) of a range.
type CellBounds struct {
	Top, Bottom, Start, End int
}

// Contains reports whether p is inside b.
func (b CellBounds) Contains(p GridPosition) bool {
	return p.Row >= b.Top && p.Row <= b.Bottom && p.Col >= b.Start && p.Col <= b.End
}

// Rows and Cols return how many rows and columns b covers.
func (b CellBounds) Rows() int { return b.Bottom - b.Top + 1 }
func (b CellBounds) Cols() int { return b.End - b.Start + 1 }

// CellEdges are the sides of a range a cell lies on, for drawing the
// range's outline.
type CellEdges uint8

const (
	CellEdgeTop CellEdges = 1 << iota
	CellEdgeBottom
	CellEdgeStart
	CellEdgeEnd
)

// Has reports whether e includes every edge of edge.
func (e CellEdges) Has(edge CellEdges) bool { return e&edge == edge }

// String names the edges as their data states do, without the "range-"
// prefix: "top start".
func (e CellEdges) String() string {
	var out []string
	for _, x := range []struct {
		e    CellEdges
		name string
	}{{CellEdgeTop, "top"}, {CellEdgeBottom, "bottom"}, {CellEdgeStart, "start"}, {CellEdgeEnd, "end"}} {
		if e.Has(x.e) {
			out = append(out, x.name)
		}
	}
	return strings.Join(out, " ")
}

// CellRangeChange is a range selected, or cleared when Area is nil, for
// Reason: ReasonListNavigation (Shift with a key moving the focus),
// ReasonKeyboard (Shift+Space, Control+Space, Mod+A), ReasonItemPress (a
// press, Shift extending), ReasonDrag (dragging across cells),
// ReasonEscapeKey or ReasonImperative.
type CellRangeChange struct {
	Area   *CellArea
	Reason Reason
}

// CellRangeMessage is the English text a CellRange announces for a range
// changed by a key unless CellRangeOptions.Message is set: "Rows 2 to 4,
// columns 1 to 3 selected.", counting from 1.
func CellRangeMessage(b CellBounds) string {
	part := func(one, many string, lo, hi int) string {
		if lo == hi {
			return fmt.Sprintf("%s %d", one, lo+1)
		}
		return fmt.Sprintf("%s %d to %d", many, lo+1, hi+1)
	}
	return part("Row", "Rows", b.Top, b.Bottom) + ", " + part("column", "columns", b.Start, b.End) + " selected."
}

// CellRangeOptions configures a CellRange.
type CellRangeOptions struct {
	// Grid configures the GridFocus the range moves on; its OnMove still
	// runs, after the range follows the move, and also for ReasonDrag as
	// a drag extends the range.
	Grid GridOptions
	// Value makes the range controlled: the area selected, nil when only
	// the active cell is, which OnChange must store.
	Value func() *CellArea
	// Default is the initial range when Value is nil.
	Default *CellArea
	// OnChange runs as the range changes.
	OnChange func(CellRangeChange)
	// Message is the text screen readers hear after a key changes the
	// range; CellRangeMessage when nil, nothing when it returns "".
	Message func(CellBounds) string
	// Threshold is how far a pointer moves before a drag across cells
	// starts; 3 points when zero.
	Threshold core.Points
	// NoDrag leaves drags across cells alone, so a finger dragging over
	// the cells scrolls the scroll view around them instead.
	NoDrag bool
	// Scroll is the scroll view holding the grid, which a pointer
	// dragging near its edges scrolls (AutoScroll); Edge is that band, 32
	// points when zero.
	Scroll *core.Ref
	Edge   core.Points
}

// CellRange selects a rectangle of cells over a GridFocus, as a sheet
// does. The selection is the area, or the active cell alone without one.
// Shift with an arrow, Home, End, Page Up or Down or a press extends the
// area from its anchor to the cell the focus moves to, and a move without
// Shift drops it; dragging across cells selects from where the drag
// started. Shift+Space widens it to whole rows, Control+Space to whole
// columns, Mod+A (Control, or Command on Apple platforms) selects every
// cell, and Escape drops it. Ranges changed by a key are announced.
//
// Bind each cell with Bind (not the grid's own) and render Keys; cells
// report Selected and carry the data states "range-top", "range-bottom",
// "range-start" and "range-end" on the area's edges. Text reads the
// selected cells as tab-separated text to copy, and TextToCells reads text
// to paste.
type CellRange struct {
	cx       *core.Scope
	opts     CellRangeOptions
	grid     *GridFocus
	own      *core.Signal[*CellArea]
	value    func() *CellArea
	drag     *Drag
	scroll   *AutoScroll
	dragFrom GridPosition
	dragging bool
	at       core.Point
}

func areaEqual(a, b *CellArea) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// NewCellRange creates a CellRange and its GridFocus owned by cx.
func NewCellRange(cx *core.Scope, opts CellRangeOptions) *CellRange {
	if opts.Message == nil {
		opts.Message = CellRangeMessage
	}
	r := &CellRange{cx: cx, opts: opts}
	r.value = opts.Value
	if r.value == nil {
		var start *CellArea
		if opts.Default != nil {
			a := *opts.Default
			start = &a
		}
		r.own = core.NewSignalFunc(cx, start, areaEqual)
		r.value = r.own.Get
	}
	gopts := opts.Grid
	gopts.OnMove = func(cell GridPosition, d GridMove) {
		r.follow(cell, d)
		if opts.Grid.OnMove != nil {
			opts.Grid.OnMove(cell, d)
		}
	}
	r.grid = NewGridFocus(cx, gopts)
	r.scroll = NewAutoScroll(cx, AutoScrollOptions{Scroll: opts.Scroll, Edge: opts.Edge, OnScroll: func() { r.aim(r.at) }})
	r.drag = NewDrag(cx, DragOptions{
		Threshold: opts.Threshold,
		CanStart: func(tag any) bool {
			p, ok := tag.(GridPosition)
			return ok && r.grid.usable(p)
		},
		OnStart: func(ev DragEvent) {
			p := ev.Tag.(GridPosition)
			r.dragging, r.dragFrom = true, p
			r.grid.moveTo(p, ReasonItemPress, false)
			r.at = ev.At
			r.aim(ev.At)
			r.scroll.Follow(ev.At)
		},
		OnMove: func(ev DragEvent) {
			r.at = ev.At
			r.aim(ev.At)
			r.scroll.Follow(ev.At)
		},
		OnEnd: func(ev DragEvent) {
			r.aim(ev.At)
			r.endDrag()
		},
		OnCancel: func(DragEvent) { r.endDrag() },
	})
	return r
}

func (r *CellRange) endDrag() {
	r.dragging = false
	r.scroll.Stop()
}

// Grid returns the GridFocus the range moves on.
func (r *CellRange) Grid() *GridFocus { return r.grid }

// Drag returns the Drag that selects across cells.
func (r *CellRange) Drag() *Drag { return r.drag }

// Area returns the selected area, nil when only the active cell is
// selected. Tracked.
func (r *CellRange) Area() *CellArea {
	if a := r.value(); a != nil {
		c := *a
		return &c
	}
	return nil
}

// Bounds returns the selected rows and columns: the area's, or the active
// cell's without one; false before the grid has an active cell. Tracked.
func (r *CellRange) Bounds() (CellBounds, bool) {
	if a := r.value(); a != nil {
		return a.Bounds(), true
	}
	if p, ok := r.grid.Active(); ok {
		return CellBounds{Top: p.Row, Bottom: p.Row, Start: p.Col, End: p.Col}, true
	}
	return CellBounds{}, false
}

// Selected reports whether p is selected. Tracked.
func (r *CellRange) Selected(p GridPosition) bool {
	b, ok := r.Bounds()
	return ok && b.Contains(p)
}

// Edges returns the sides of the selection p lies on, none for a cell
// outside it. Tracked.
func (r *CellRange) Edges(p GridPosition) CellEdges {
	b, ok := r.Bounds()
	if !ok || !b.Contains(p) {
		return 0
	}
	var e CellEdges
	if p.Row == b.Top {
		e |= CellEdgeTop
	}
	if p.Row == b.Bottom {
		e |= CellEdgeBottom
	}
	if p.Col == b.Start {
		e |= CellEdgeStart
	}
	if p.Col == b.End {
		e |= CellEdgeEnd
	}
	return e
}

// set makes area the range for reason, reporting OnChange unless it is
// the range already.
func (r *CellRange) set(area *CellArea, reason Reason) bool {
	if area != nil {
		a := *area
		area = &a
	}
	if areaEqual(core.Untracked(r.cx, r.value), area) {
		return false
	}
	if r.own != nil {
		r.own.Set(area)
	}
	if r.opts.OnChange != nil {
		r.opts.OnChange(CellRangeChange{Area: area, Reason: reason})
	}
	return true
}

// announce has screen readers hear the range after a key changed it.
func (r *CellRange) announce() {
	if b, ok := r.peek(); ok {
		Announce(r.cx, r.opts.Message(b), Polite)
	}
}

// follow moves the range with the active cell.
func (r *CellRange) follow(cell GridPosition, d GridMove) {
	if !d.Shift {
		r.set(nil, d.Reason)
		return
	}
	anchor := cell
	switch a := core.Untracked(r.cx, r.value); {
	case r.dragging:
		anchor = r.dragFrom
	case a != nil:
		anchor = a.Anchor
	case d.HasFrom:
		anchor = d.From
	}
	area := &CellArea{Anchor: anchor, End: cell}
	if anchor == cell {
		area = nil
	}
	if r.set(area, d.Reason) && d.Reason == ReasonListNavigation {
		r.announce()
	}
}

// aim extends a drag's range to the cell under at.
func (r *CellRange) aim(at core.Point) {
	if !r.dragging {
		return
	}
	for _, e := range r.grid.cells {
		b, ok := e.ref.Bounds()
		if !ok || !contains(b, at) {
			continue
		}
		if cur, ok := r.grid.from(); ok && cur == e.pos || !r.grid.usable(e.pos) {
			return
		}
		r.grid.moveTo(e.pos, ReasonDrag, true)
		return
	}
}

// size is the grid's rows and columns.
func (r *CellRange) size() (rows, cols int) {
	r.grid.sorted()
	return r.grid.size()
}

// Select makes area the range without moving the focus, for
// ReasonImperative; nil drops it.
func (r *CellRange) Select(area *CellArea) { r.set(area, ReasonImperative) }

// Clear drops the range, leaving the active cell selected, for
// ReasonImperative.
func (r *CellRange) Clear() { r.set(nil, ReasonImperative) }

// SelectAll selects every cell, for ReasonImperative.
func (r *CellRange) SelectAll() { r.selectAll(ReasonImperative) }

func (r *CellRange) selectAll(reason Reason) bool {
	rows, cols := r.size()
	if rows == 0 || cols == 0 {
		return false
	}
	return r.set(&CellArea{End: GridPosition{Row: rows - 1, Col: cols - 1}}, reason)
}

// SelectRows selects whole rows from one to another, for
// ReasonImperative.
func (r *CellRange) SelectRows(from, to int) {
	_, cols := r.size()
	if cols > 0 {
		r.set(&CellArea{Anchor: GridPosition{Row: from}, End: GridPosition{Row: to, Col: cols - 1}}, ReasonImperative)
	}
}

// SelectColumns selects whole columns from one to another, for
// ReasonImperative.
func (r *CellRange) SelectColumns(from, to int) {
	rows, _ := r.size()
	if rows > 0 {
		r.set(&CellArea{Anchor: GridPosition{Col: from}, End: GridPosition{Row: rows - 1, Col: to}}, ReasonImperative)
	}
}

// widen widens the selection to whole rows or whole columns.
func (r *CellRange) widen(rows bool) bool {
	b, ok := r.peek()
	n, m := r.size()
	if !ok || n == 0 || m == 0 {
		return false
	}
	if rows {
		return r.set(&CellArea{Anchor: GridPosition{Row: b.Top}, End: GridPosition{Row: b.Bottom, Col: m - 1}}, ReasonKeyboard)
	}
	return r.set(&CellArea{Anchor: GridPosition{Col: b.Start}, End: GridPosition{Row: n - 1, Col: b.End}}, ReasonKeyboard)
}

// Text returns the selected cells as tab-separated text, read from read,
// as CellsToText writes it; "" without a selection.
func (r *CellRange) Text(read func(GridPosition) string) string {
	b, ok := r.peek()
	if !ok {
		return ""
	}
	cells := make([][]string, 0, b.Rows())
	for row := b.Top; row <= b.Bottom; row++ {
		line := make([]string, 0, b.Cols())
		for col := b.Start; col <= b.End; col++ {
			line = append(line, read(GridPosition{Row: row, Col: col}))
		}
		cells = append(cells, line)
	}
	return CellsToText(cells)
}

// Bind enrolls v as a cell of the grid, as GridFocus.Bind does, which a
// pointer drags across to select, reporting Selected (unless v sets it)
// and the edge data states.
func (r *CellRange) Bind(cx *core.Scope, v core.View, cell GridCell) core.View {
	p := GridPosition{Row: cell.Row, Col: cell.Col}
	if v.Selected == nil {
		v.Selected = func() bool { return r.Selected(p) }
	}
	states := v.PartStates
	v.PartStates = func() core.PartStates {
		var ps core.PartStates
		if states != nil {
			ps = states()
		}
		if e := r.Edges(p); e != 0 {
			for _, x := range strings.Fields(e.String()) {
				ps.Data = append(ps.Data[:len(ps.Data):len(ps.Data)], "range-"+x)
			}
		}
		return ps
	}
	if !r.opts.NoDrag {
		v = r.drag.Bind(v, p)
	}
	return r.grid.Bind(cx, v, cell)
}

// Keys returns a node binding the grid's keys and the range's while a cell
// of the grid is focused.
func (r *CellRange) Keys() core.Node {
	return core.Group{
		r.grid.Keys(),
		r.drag.Keys(),
		core.Show{
			When: func() bool { return r.grid.focus.Get() != nil },
			Then: func(cx *core.Scope) core.Node {
				opts := core.KeyOptions{When: core.KeyNotEditing}
				key := func(name string, fn func() bool) {
					cx.OnKeyWith(name, opts, func() {
						if fn() {
							r.announce()
						}
					})
				}
				key("shift+space", func() bool { return r.widen(true) })
				key("ctrl+space", func() bool { return r.widen(false) })
				key("mod+a", func() bool { return r.selectAll(ReasonKeyboard) })
				return core.Show{
					When: func() bool { return r.value() != nil },
					Then: func(cx *core.Scope) core.Node {
						cx.OnKeyWith("escape", opts, func() { r.set(nil, ReasonEscapeKey) })
						return nil
					},
				}
			},
		},
	}
}

// CellsToText writes rows of cells as tab-separated text, one line a
// row, as sheets copy them: a cell holding a tab, a line break or a double
// quote is put in double quotes, its quotes doubled.
func CellsToText(rows [][]string) string {
	var b strings.Builder
	for i, row := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		for j, cell := range row {
			if j > 0 {
				b.WriteByte('\t')
			}
			if strings.ContainsAny(cell, "\t\n\r\"") {
				b.WriteByte('"')
				b.WriteString(strings.ReplaceAll(cell, `"`, `""`))
				b.WriteByte('"')
				continue
			}
			b.WriteString(cell)
		}
	}
	return b.String()
}

// TextToCells reads tab-separated text into rows of cells, as sheets paste
// it: lines end in "\n" or "\r\n", a final line break ends the last row
// rather than starting an empty one, and a cell starting with a double
// quote runs to its closing quote, across tabs and lines, "" being a
// quote. Empty text has no rows.
func TextToCells(text string) [][]string {
	if text == "" {
		return nil
	}
	var (
		rows [][]string
		row  []string
		cell strings.Builder
	)
	endCell := func() { row = append(row, cell.String()); cell.Reset() }
	endRow := func() { endCell(); rows = append(rows, row); row = nil }
	start := true
	for i := 0; i < len(text); i++ {
		c := text[i]
		if start && c == '"' {
			// A quoted cell, if its closing quote ends it.
			if j, s, ok := quoted(text, i); ok {
				cell.WriteString(s)
				i = j - 1
				start = false
				continue
			}
		}
		start = false
		switch c {
		case '\t':
			endCell()
			start = true
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				continue
			}
			endRow()
			start = true
		case '\n':
			endRow()
			start = true
		default:
			cell.WriteByte(c)
		}
	}
	if !start || len(row) > 0 || cell.Len() > 0 {
		endRow()
	}
	return rows
}

// quoted reads the quoted cell starting at text[i]: its text, and where it
// ends, which must be the end of the text, a tab or a line break.
func quoted(text string, i int) (end int, s string, ok bool) {
	var b strings.Builder
	for j := i + 1; j < len(text); j++ {
		if text[j] != '"' {
			b.WriteByte(text[j])
			continue
		}
		if j+1 < len(text) && text[j+1] == '"' {
			b.WriteByte('"')
			j++
			continue
		}
		if k := j + 1; k == len(text) || text[k] == '\t' || text[k] == '\n' || text[k] == '\r' {
			return k, b.String(), true
		}
		return 0, "", false
	}
	return 0, "", false
}

// peek is Bounds untracked.
func (r *CellRange) peek() (b CellBounds, ok bool) {
	r.cx.Untrack(func() { b, ok = r.Bounds() })
	return b, ok
}
