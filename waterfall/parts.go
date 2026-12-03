package waterfall

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// DataBranch is a row's data state while its item has children, and
// DataOutside a Row's, Cell's, Bar's or Mark's while its time lies outside
// the Range.
const (
	DataBranch  = "branch"
	DataOutside = "outside"
)

// rowCtx is what the parts of a row read of it.
type rowCtx struct {
	root            *rootCtx
	cx              *core.Scope
	index, level    int
	pos, size       int
	branch          bool
	label           string
	start, duration float64
	expanded        func() bool
	selected        func() bool
	disabled        func() bool
	barLabel        func() string
	// refs are the views of the row (0) and its cells, in order, as they
	// render.
	refs []*core.Ref
	// nextCol is the column the next cell takes.
	nextCol int
}

// focusable makes v, a row's or a cell's view base.Table rendered, a stop
// of the focus while the waterfall's own keys move the focus to it.
func (rc *rowCtx) focusable(v core.View) core.View {
	stop, ref, moving := v.Focusable, v.Ref, rc.root.moving
	v.Focusable = func() bool { return moving.Get() == ref || stop != nil && stop() }
	return v
}

var rowKeyCtx = core.NewKey[*rowCtx]("nsgo-ui/waterfall.Row", nil)

func useRow(cx *core.Scope, part string) *rowCtx {
	r := rowKeyCtx.Use(cx)
	if r == nil {
		panic("waterfall." + part + " must be rendered inside a row the waterfall.Root builds")
	}
	return r
}

// outside reports whether the row's bar lies outside the Range. Tracked.
func (rc *rowCtx) outside() bool {
	r := rc.root.rng()
	return rc.start+rc.duration < r.Start || rc.start > r.End
}

// data is the data states every part of the row shows.
func (rc *rowCtx) data(outside bool) []string {
	out := []string{primitive.DataValue(primitive.DataLevel, strconv.Itoa(rc.level))}
	if rc.branch {
		out = append(out, DataBranch)
		if rc.expanded() {
			out = append(out, primitive.DataExpanded)
		}
	}
	if rc.selected() {
		out = append(out, primitive.DataSelected)
	}
	if rc.disabled() {
		out = append(out, primitive.DataDisabled)
	}
	if outside && rc.outside() {
		out = append(out, DataOutside)
	}
	return out
}

func (rc *rowCtx) states(outside bool) func() core.PartStates {
	return func() core.PartStates {
		return core.PartStates{Selected: rc.selected(), Disabled: rc.disabled(), Data: rc.data(outside)}
	}
}

// hooks binds v as the row's view (col 0) or the next cell's: the
// waterfall's keys and where the focus is. It returns v and its column.
func (rc *rowCtx) hooks(v core.View, cell bool) (core.View, int) {
	col := 0
	if cell {
		rc.nextCol++
		col = rc.nextCol
	}
	pos := cellPos{rc.index, col}
	v.Ref = primitive.RefOr(v.Ref)
	rc.root.placed(rc, col, v.Ref)
	return primitive.Part{
		OnKeyDown: func(ev core.KeyEvent) bool { return rc.root.keyDown(pos, ev) },
		OnFocus:   func() { rc.root.focused(pos, true) },
		OnBlur:    func() { rc.root.focused(pos, false) },
	}.Bind(v), col
}

// row builds the visible row at i.
func (s *state[K]) row(cx *core.Scope, row behavior.TreeRow[K], i int) core.Node {
	it := s.item(row.Key)
	key := row.Key
	rc := &rowCtx{
		root:     s.shared,
		cx:       cx,
		index:    i,
		level:    row.Level,
		pos:      row.Position,
		size:     row.Size,
		branch:   row.Branch,
		label:    it.Label,
		start:    it.Start,
		duration: it.Duration,
		expanded: func() bool { return s.isExpanded(key) },
		selected: func() bool { return s.isSelected(key) },
		disabled: func() bool { return s.disabled(key) },
		barLabel: func() string { return s.barLabel(it) },
	}
	s.shown[i] = rc
	cx.Cleanup(func() {
		if s.shown[i] == rc {
			delete(s.shown, i)
		}
	})
	rowKeyCtx.Provide(cx, rc)
	primitive.ProvideVars(cx, primitive.Vars{"waterfall-level": func() float64 { return float64(row.Level) }})
	if s.root.Row != nil {
		return s.root.Row(RowData[K]{
			Item: it, Index: i, Count: func() int { return len(s.rows.Get()) },
			Level: row.Level, Position: row.Position, Size: row.Size, Branch: row.Branch,
			Expanded: rc.expanded, Selected: rc.selected,
		})
	}
	return Row{View: core.View{Children: []core.Node{
		RowHeader{View: core.View{Children: []core.Node{Indicator{}, core.Text{Content: it.Label}}}},
		Cell{View: core.View{Children: []core.Node{Bar{}}}},
	}}}
}

// Row is a row of the waterfall, built in Root.Row: a base.TableRow of
// the tree grid, named by its item's label, at its level, expanded or
// collapsed when it is a branch and selected. It holds the RowHeader and
// the Cells.
type Row struct {
	View core.View
}

// Render implements core.Node.
func (r Row) Render(cx *core.Scope) core.Node {
	rc := useRow(cx, "Row")
	v := r.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = rc.label
	}
	v = primitive.Part{Slot: primitive.Slot("waterfall", "row"), PartStates: rc.states(true)}.Bind(v)
	v, _ = rc.hooks(v, false)
	row := base.TableRow{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Index:       func() int { return rc.index },
		Level:       func() int { return rc.level },
		SetPosition: func() (int, int) { return rc.pos, rc.size },
		Selected:    rc.selected,
		Disabled:    rc.disabled,
		OnPress:     func() { rc.root.press(rc.index) },
		Class:       v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children, TestID: v.TestID,
		OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}
	if rc.branch {
		row.Expanded = rc.expanded
		row.OnExpandedChange = func(open bool) { rc.root.expand(rc.index, open) }
	}
	// A press reports its device as the selection's source.
	return rc.focusable(primitive.TrackInput(cx, primitive.Adopt(cx, row, v)))
}

// RowHeader is a row's first cell, naming it (a RoleRowHeader): its
// label, after an Indicator.
type RowHeader struct {
	View core.View
}

// Render implements core.Node.
func (h RowHeader) Render(cx *core.Scope) core.Node {
	rc := useRow(cx, "RowHeader")
	v := primitive.Part{Slot: primitive.Slot("waterfall", "row-header"), PartStates: rc.states(false)}.Bind(h.View)
	v, _ = rc.hooks(v, true)
	return rc.focusable(primitive.TrackInput(cx, primitive.Adopt(cx, base.TableRowHeader(partOf(v)), v)))
}

// Indicator shows whether a branch row is expanded, as a chevron; a press
// on it expands or collapses the row. Screen readers hear the row's
// expanded state instead.
type Indicator struct {
	View core.View
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	rc := useRow(cx, "Indicator")
	return primitive.Part{
		Slot:       primitive.Slot("waterfall", "indicator"),
		Scope:      cx,
		NoFocus:    true,
		Hidden:     func() bool { return true },
		PartStates: rc.states(false),
		OnPress: func(core.PressEvent) {
			rc.root.toggle(rc.index, behavior.ReasonTriggerPress)
		},
	}.Bind(i.View)
}

// Cell is a cell of a row after its RowHeader, in the order they render:
// the timeline's, holding the Bar, or another column's.
type Cell struct {
	View core.View
}

// Render implements core.Node.
func (c Cell) Render(cx *core.Scope) core.Node {
	rc := useRow(cx, "Cell")
	v := primitive.Part{Slot: primitive.Slot("waterfall", "cell"), PartStates: rc.states(true)}.Bind(c.View)
	v, _ = rc.hooks(v, true)
	return rc.focusable(primitive.TrackInput(cx, primitive.Adopt(cx, base.TableCell(partOf(v)), v)))
}

// Bar is the item's bar on the axis, which screen readers hear as
// GetBarLabel says. The views inside it read "waterfall-start" and
// "waterfall-size", its offset into the Range and its length as
// percentages of it, to place it.
type Bar struct {
	View core.View
}

// Render implements core.Node.
func (b Bar) Render(cx *core.Scope) core.Node {
	rc := useRow(cx, "Bar")
	primitive.ProvideVars(cx, primitive.Vars{
		"waterfall-start": func() float64 { return rc.root.rng().percent(rc.start) },
		"waterfall-size": func() float64 {
			r := rc.root.rng()
			if r.empty() {
				return 0
			}
			return rc.duration / r.Span() * 100
		},
	})
	return primitive.Part{
		Slot:       primitive.Slot("waterfall", "bar"),
		Role:       core.RoleImage,
		LabelFunc:  rc.barLabel,
		NoFocus:    true,
		PartStates: rc.states(true),
	}.Bind(b.View)
}

// HeaderRow is the row of ColumnHeaders above the rows.
type HeaderRow struct {
	View core.View
}

// Render implements core.Node.
func (h HeaderRow) Render(cx *core.Scope) core.Node {
	useRoot(cx, "HeaderRow")
	v := primitive.Part{Slot: primitive.Slot("waterfall", "header-row")}.Bind(h.View)
	// The row renders inside the header, which counts it apart from the
	// body's rows.
	return base.TableHeader{Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
		return primitive.Adopt(cx, base.TableRow{Ref: v.Ref, Hooks: primitive.Hooks(v),
			Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children, TestID: v.TestID,
			OnLayout: v.OnLayout, Tooltip: v.Tooltip}, v)
	})}}
}

// ColumnHeader names a column: the names', or the timeline's, which holds
// the Axis.
type ColumnHeader struct {
	View core.View
}

// Render implements core.Node.
func (h ColumnHeader) Render(cx *core.Scope) core.Node {
	useRoot(cx, "ColumnHeader")
	v := primitive.Part{Slot: primitive.Slot("waterfall", "column-header")}.Bind(h.View)
	return primitive.Adopt(cx, base.TableHead(partOf(v)), v)
}

// TickData is a tick of the Axis: a round time in the Range and how Format
// writes it.
type TickData struct {
	Value float64
	Label string
}

// Axis is the time axis over the timeline's column: it holds a Tick for
// each round time in the Range, and pans and zooms it. The wheel pans it
// and zooms it with Control or Command held, a pinch zooms it and a drag
// pans it, each for its reason (ReasonWheel, ReasonPinch, ReasonDrag).
type Axis struct {
	View core.View
	// Count is about how many ticks show; 5 when 0.
	Count int
	// Tick builds a tick: a Tick showing its label when nil.
	Tick func(tick TickData) core.Node
	// NoGestures leaves the wheel, pinches and drags to the app.
	NoGestures bool
}

// Render implements core.Node.
func (a Axis) Render(cx *core.Scope) core.Node {
	root := useRoot(cx, "Axis")
	count := a.Count
	if count <= 0 {
		count = 5
	}
	v := primitive.Part{Slot: primitive.Slot("waterfall", "axis"), Hidden: func() bool { return true }}.Bind(a.View)
	tick := a.Tick
	if tick == nil {
		tick = func(t TickData) core.Node {
			return Tick{View: core.View{Children: []core.Node{core.Text{Content: t.Label}}}}
		}
	}
	v.Children = append(v.Children, core.Each(func() []float64 { return Ticks(root.rng(), count) },
		func(t float64) float64 { return t },
		func(cx *core.Scope, value func() float64, _ func() int) core.Node {
			t := core.Untracked(cx, value)
			tickKey.Provide(cx, &tickCtx{root: root, value: t})
			return tick(TickData{Value: t, Label: root.format(t)})
		}))
	if !a.NoGestures {
		v = root.viewport(cx, v)
	}
	return v
}

// viewport binds v as a frame whose canvas is the time: a unit of time is
// Zoom points wide, and the Range starts at the frame's left edge.
func (root *rootCtx) viewport(cx *core.Scope, v core.View) core.View {
	var vp *behavior.Viewport
	width := func() float64 {
		if vp == nil {
			// NewViewport reads the value as it makes the viewport.
			return 0
		}
		return float64(vp.Size().Width)
	}
	vp = behavior.NewViewport(cx, behavior.ViewportOptions{
		Value: func() behavior.ViewportValue {
			r, w := root.rng(), width()
			if w <= 0 || r.empty() {
				return behavior.ViewportValue{Zoom: 1}
			}
			zoom := w / r.Span()
			return behavior.ViewportValue{X: core.Points(-r.Start * zoom), Zoom: zoom}
		},
		OnChange: func(val behavior.ViewportValue, reason behavior.Reason) {
			w := core.Untracked(cx, width)
			if w <= 0 || !(val.Zoom > 0) {
				return
			}
			start := -float64(val.X) / val.Zoom
			root.setRange(Range{start, start + w/val.Zoom}, reason, true)
		},
		OnCommit: func(_ behavior.ViewportValue, reason behavior.Reason) { root.commit(reason) },
		MinZoom: func() float64 {
			if w := width(); w > 0 {
				return w / (root.extent().Span() * 10)
			}
			return math.SmallestNonzeroFloat64
		},
		MaxZoom: func() float64 {
			if w := width(); w > 0 {
				return w / root.minSpan()
			}
			return math.MaxFloat64
		},
		NoInertia: true,
	})
	if v.Focusable == nil {
		// The grid is the Tab stop; the keyboard zooms through agents and
		// the Controller.
		v.Focusable = func() bool { return false }
	}
	return vp.Bind(v)
}

type tickCtx struct {
	root  *rootCtx
	value float64
}

var tickKey = core.NewKey[*tickCtx]("nsgo-ui/waterfall.Tick", nil)

// Tick is a tick of the Axis. The views inside it read "waterfall-tick",
// its place in the Range as a percentage of it.
type Tick struct {
	View core.View
}

// Render implements core.Node.
func (t Tick) Render(cx *core.Scope) core.Node {
	tc := tickKey.Use(cx)
	if tc == nil {
		panic("waterfall.Tick must be rendered by a waterfall.Axis")
	}
	primitive.ProvideVars(cx, primitive.Vars{"waterfall-tick": func() float64 { return tc.root.rng().percent(tc.value) }})
	return primitive.Part{Slot: primitive.Slot("waterfall", "tick")}.Bind(t.View)
}

// Mark is a line at a time of the app's across the timeline, such as a
// page's load event. The views inside it read "waterfall-mark", its place
// in the Range as a percentage of it; it shows "outside" while At lies
// outside the Range.
type Mark struct {
	View core.View
	At   float64
}

// Render implements core.Node.
func (m Mark) Render(cx *core.Scope) core.Node {
	root := useRoot(cx, "Mark")
	primitive.ProvideVars(cx, primitive.Vars{"waterfall-mark": func() float64 { return root.rng().percent(m.At) }})
	return primitive.Part{
		Slot: primitive.Slot("waterfall", "mark"),
		PartStates: func() core.PartStates {
			if r := root.rng(); m.At < r.Start || m.At > r.End {
				return core.PartStates{Data: []string{DataOutside}}
			}
			return core.PartStates{}
		},
	}.Bind(m.View)
}
