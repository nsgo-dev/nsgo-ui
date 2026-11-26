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
}

// GridCell configures one cell in a GridFocus grid.
type GridCell struct {
	Row      int
	Col      int
	Current  func() bool
	Disabled func() bool
	Activate func()
}

type gridEntry struct {
	row, col int
	ref      *core.Ref
	current  func() bool
	disabled func() bool
	activate func()
	stop     *core.Signal[bool]
}

// GridFocus maintains a single keyboard Tab stop across a 2D grid of cells,
// supporting arrow keys (with RTL horizontal mirroring), Home/End per row and
// Mod+Home/End across the grid.
type GridFocus struct {
	cx      *core.Scope
	opts    GridOptions
	cells   []*gridEntry
	changed *core.Signal[int]
	focus   *core.Signal[*gridEntry]
}

// NewGridFocus creates a 2D roving focus controller owned by cx.
func NewGridFocus(cx *core.Scope, opts GridOptions) *GridFocus {
	g := &GridFocus{
		cx:      cx,
		opts:    opts,
		changed: core.NewSignal(cx, 0),
		focus:   core.NewSignal[*gridEntry](cx, nil),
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

func (g *GridFocus) sorted() {
	slices.SortStableFunc(g.cells, func(a, b *gridEntry) int {
		if a.row != b.row {
			if a.row < b.row {
				return -1
			}
			return 1
		}
		if a.col != b.col {
			if a.col < b.col {
				return -1
			}
			return 1
		}
		return 0
	})
}

func (g *GridFocus) stop() *gridEntry {
	g.changed.Get()
	g.sorted()
	enabled := func(e *gridEntry) bool { return !e.disabled() }
	if e := g.focus.Get(); e != nil && slices.Contains(g.cells, e) && enabled(e) {
		return e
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

// Bind enrolls v as a grid cell at (cell.Row, cell.Col) for cx's lifetime.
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
		row:      cell.Row,
		col:      cell.Col,
		ref:      v.Ref,
		current:  current,
		disabled: disabled,
		activate: cell.Activate,
		stop:     core.NewSignal(cx, false),
	}
	g.cells = append(g.cells, entry)
	cx.Untrack(func() { g.changed.Update(func(n int) int { return n + 1 }) })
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
	return v
}

// Move moves focus by (dRow, dCol) from the currently focused cell, skipping
// disabled cells.
func (g *GridFocus) Move(dRow, dCol int) bool {
	g.sorted()
	enabled := slices.DeleteFunc(slices.Clone(g.cells), func(e *gridEntry) bool {
		return core.Untracked(g.cx, e.disabled)
	})
	if len(enabled) == 0 {
		return false
	}
	cur := g.focus.GetUntracked()
	if cur == nil {
		return g.focusEntry(enabled[0])
	}

	var target *gridEntry
	switch {
	case dRow == 0 && dCol != 0:
		idx := slices.Index(enabled, cur)
		if idx >= 0 {
			for i := idx + dCol; i >= 0 && i < len(enabled); i += dCol {
				if !g.opts.WrapRows && enabled[i].row != cur.row {
					break
				}
				target = enabled[i]
				break
			}
		}
	case dRow != 0 && dCol == 0:
		bestDist := int(^uint(0) >> 1)
		bestRowDist := int(^uint(0) >> 1)
		for _, e := range enabled {
			if (dRow > 0 && e.row <= cur.row) || (dRow < 0 && e.row >= cur.row) {
				continue
			}
			rd := absInt(e.row - cur.row)
			cd := absInt(e.col - cur.col)
			if rd < bestRowDist || (rd == bestRowDist && cd < bestDist) {
				bestRowDist, bestDist, target = rd, cd, e
			}
		}
	}
	if target == nil || target == cur {
		return false
	}
	return g.focusEntry(target)
}

// MoveRowEdge moves to the first (start=true) or last (start=false) enabled
// cell in the current row.
func (g *GridFocus) MoveRowEdge(start bool) bool {
	g.sorted()
	cur := g.focus.GetUntracked()
	if cur == nil {
		return false
	}
	var target *gridEntry
	for _, e := range g.cells {
		if e.row != cur.row || core.Untracked(g.cx, e.disabled) {
			continue
		}
		if start {
			target = e
			break
		}
		target = e
	}
	if target == nil || target == cur {
		return false
	}
	return g.focusEntry(target)
}

// MoveGridEdge moves to the first (first=true) or last (first=false) enabled
// cell in the entire grid.
func (g *GridFocus) MoveGridEdge(first bool) bool {
	g.sorted()
	var target *gridEntry
	for _, e := range g.cells {
		if core.Untracked(g.cx, e.disabled) {
			continue
		}
		if first {
			target = e
			break
		}
		target = e
	}
	if target == nil || target == g.focus.GetUntracked() {
		return false
	}
	return g.focusEntry(target)
}

func (g *GridFocus) focusEntry(target *gridEntry) bool {
	g.focus.Set(target)
	target.ref.Focus()
	if !g.opts.Manual && target.activate != nil {
		target.activate()
	}
	return true
}

// Keys returns a node binding 2D grid keys while a cell in the grid is focused.
func (g *GridFocus) Keys() core.Node {
	return core.Show{
		When: func() bool { return g.focus.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			opts := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
			env := cx.Env()
			cx.OnKeyWith("left", opts, func() {
				if core.Untracked(cx, env.RTL) {
					g.Move(0, 1)
				} else {
					g.Move(0, -1)
				}
			})
			cx.OnKeyWith("right", opts, func() {
				if core.Untracked(cx, env.RTL) {
					g.Move(0, -1)
				} else {
					g.Move(0, 1)
				}
			})
			cx.OnKeyWith("up", opts, func() { g.Move(-1, 0) })
			cx.OnKeyWith("down", opts, func() { g.Move(1, 0) })
			cx.OnKeyWith("home", opts, func() { g.MoveRowEdge(true) })
			cx.OnKeyWith("end", opts, func() { g.MoveRowEdge(false) })
			cx.OnKeyWith("mod+home", opts, func() { g.MoveGridEdge(true) })
			cx.OnKeyWith("mod+end", opts, func() { g.MoveGridEdge(false) })
			return nil
		},
	}
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
