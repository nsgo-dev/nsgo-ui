// Package waterfall is a headless waterfall: the bars of requests or the
// spans of a trace on a shared time axis, as a tree grid whose rows nest.
//
// A Root holds the items (each with a start, a duration and children), the
// selected and expanded rows and the Range of time the axis shows, and
// registers a "waterfall" component with the active agent.Bridge. The rows
// come from data and are virtualized; the app lays out the header and each
// row from parts:
//
//	waterfall.Root[string]{
//		View:  core.View{Label: "Requests", Children: []core.Node{
//			waterfall.HeaderRow{View: core.View{Children: []core.Node{
//				waterfall.ColumnHeader{View: core.View{Children: []core.Node{core.Text{Content: "Name"}}}},
//				waterfall.ColumnHeader{View: core.View{Children: []core.Node{
//					waterfall.Axis{View: core.View{Class: "..."}},
//				}}},
//			}}},
//		}},
//		List:  core.List{Style: core.Style{Height: core.Pt(320)}},
//		Items: func() []waterfall.Item[string] { return spans },
//		Row: func(row waterfall.RowData[string]) core.Node {
//			return waterfall.Row{View: core.View{Children: []core.Node{
//				waterfall.RowHeader{View: core.View{Children: []core.Node{
//					waterfall.Indicator{View: core.View{Class: "..."}},
//					core.Text{Content: row.Item.Label},
//				}}},
//				waterfall.Cell{View: core.View{Children: []core.Node{
//					waterfall.Bar{View: core.View{Class: "..."}},
//				}}},
//			}}}
//		},
//	}
//
// Without Row each row is a RowHeader with an Indicator and the label, and
// a Cell with a Bar. Axis draws a Tick for each round time in the Range
// and Mark draws a line at a time of the app's, such as a page's load
// event.
//
// The grid is a tree grid (core.RoleTreeGrid) reporting its row count,
// its rows their level, index and place among their siblings, and one
// Tab stop. A row and each of its cells (the RowHeader, then the Cells)
// take the focus: Up and Down move to the row or cell below and above, Page Up and Page Down by a page of rows,
// and Mod+Home and Mod+End (Control, or Command on Apple platforms) to the
// first and last row. On a row, Right expands a collapsed branch or else
// enters its first cell, Left collapses an expanded branch or else goes to
// the parent row, and Home and End go to the first and last row; on a
// cell, Right and Left move between the cells, Left on the first going
// back to the row, and Home and End go to the row's first and last cell.
// Right and Left are mirrored in RTL. Typing focuses the next row whose
// label starts with what was typed. Enter, Space or a press selects the
// row (toggles it with Multiple); a press on the Indicator expands and
// collapses it. Disabled rows are skipped.
//
// Range is the time the axis shows: the items' extent while it is zero.
// On the Axis the wheel pans it and zooms it with Control or Command held,
// a pinch zooms it and a drag pans it (behavior.Viewport); a Controller
// and agents zoom and pan it too. Format writes the times (milliseconds,
// as FormatMilliseconds, by default) for Locale, and GetBarLabel says
// what screen readers hear on a Bar: its start and duration.
//
// Every part shows its slot as data-slot: "waterfall",
// "waterfall-header-row", "waterfall-column-header", "waterfall-axis",
// "waterfall-tick", "waterfall-mark", "waterfall-row",
// "waterfall-row-header", "waterfall-indicator", "waterfall-cell" and
// "waterfall-bar". A Row and the parts inside it show "level=N" (1 at the
// top), "branch" for a row with children, "expanded", "selected" and
// "disabled"; the Row, Cell and Bar show "outside" while the item lies
// outside the Range, and a Mark while its time does. The views inside a
// Row read "waterfall-level", inside a Bar "waterfall-start" and
// "waterfall-size" (the bar's offset into the Range and its length,
// percentages of the Range), inside a Tick "waterfall-tick" and inside a
// Mark "waterfall-mark" (their place in the Range, a percentage), with
// primitive.Var.
//
// Agents read "value" (the selected rows' keys), "expanded", "range"
// (start and end), "rowCount" and the visible rows as items, and act with
// "setValue", "clear", "expand", "collapse", "expandAll", "collapseAll",
// "setRange", "zoom", "pan" and "fit".
package waterfall

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
)

// Item is one request or span: a bar from Start lasting Duration, in the
// axis's unit (milliseconds for the default Format), with the items under
// it.
type Item[K comparable] struct {
	// Key identifies the item: unique in the whole waterfall.
	Key K
	// Label names its row for people, screen readers, typeahead and
	// agents.
	Label           string
	Start, Duration float64
	// Disabled can't be focused, selected, expanded or collapsed.
	Disabled bool
	Children []Item[K]
}

// End returns Start+Duration.
func (it Item[K]) End() float64 { return it.Start + it.Duration }

// Range is the span of time the axis shows, from Start to End. The zero
// Range shows the items' extent.
type Range struct{ Start, End float64 }

// Span returns End-Start.
func (r Range) Span() float64 { return r.End - r.Start }

func (r Range) empty() bool { return !(r.End > r.Start) }

// percent returns where v lies in r, a percentage of its span.
func (r Range) percent(v float64) float64 {
	if r.empty() {
		return 0
	}
	return (v - r.Start) / r.Span() * 100
}

// RowData is a row the Row factory builds: its item and its place.
type RowData[K comparable] struct {
	Item Item[K]
	// Index is the row's place among the visible rows, from 0; Count
	// returns how many rows show.
	Index int
	Count func() int
	// Level is 1 at the top; Position and Size are the item's 1-based
	// place among its siblings and their count.
	Level          int
	Position, Size int
	// Branch reports an item with children.
	Branch   bool
	Expanded func() bool
	Selected func() bool
}

// Root is a waterfall of items keyed by K. Its View is the grid:
// View.Label names it, View.Disabled disables every row, and its Children
// (the HeaderRow) go before the rows.
type Root[K comparable] struct {
	View core.View
	// Items returns the top-level items. Tracked.
	Items func() []Item[K]
	// Row builds a visible row: a Row with a RowHeader and Cells. A
	// RowHeader with an Indicator and the label, and a Cell with a Bar,
	// when nil.
	Row func(row RowData[K]) core.Node
	// List is the body that scrolls the rows: size it with its Style or
	// Class. Its rows, keys and sizes are the waterfall's.
	List core.List
	// EstimatedRowSize is a row's height before it is measured; 32 when 0.
	EstimatedRowSize core.Points

	// Value makes the selection controlled; OnValueChange must store
	// accepted values. A single selection holds at most one key.
	Value func() []K
	// DefaultValue is the initial selection when Value is nil.
	DefaultValue []K
	// OnValueChange runs before each selection change; Details.Cancel
	// keeps the selection.
	OnValueChange func(value []K, details *primitive.Details)
	// OnValueCommit reports each applied selection change.
	OnValueCommit func(value []K, details *primitive.Details)
	// Multiple lets Enter, Space and presses toggle several rows.
	Multiple bool
	// ReadOnly keeps the rows focusable and expandable but stops people
	// and agents from changing the selection.
	ReadOnly func() bool

	// Expanded makes the expanded rows controlled; OnExpandedChange must
	// store accepted values.
	Expanded func() []K
	// DefaultExpanded is the initially expanded rows when Expanded is nil.
	DefaultExpanded []K
	// OnExpandedChange runs before each expansion change; Details.Cancel
	// keeps the rows as they are.
	OnExpandedChange func(expanded []K, details *primitive.Details)

	// Range makes the shown time controlled; OnRangeChange must store
	// accepted ranges. The zero Range shows the items' extent.
	Range func() Range
	// DefaultRange is the initial Range when Range is nil.
	DefaultRange Range
	// OnRangeChange runs before each change of the Range, for every step
	// of a gesture too; Details.Cancel keeps it.
	OnRangeChange func(r Range, details *primitive.Details)
	// OnRangeCommit reports the Range once a gesture, a key or a call
	// that changed it ends.
	OnRangeCommit func(r Range, details *primitive.Details)
	// MinSpan is the shortest Range zooming in reaches; a ten-thousandth
	// of the extent when 0.
	MinSpan float64

	// Format writes a time or a duration for locale; FormatMilliseconds
	// when nil.
	Format func(v float64, locale string) string
	// Locale is the BCP 47 tag the times are written for;
	// i18n.Language(cx) when empty.
	Locale string
	// GetBarLabel returns what screen readers hear on an item's Bar, from
	// its start and duration as Format writes them; "Start 120 ms,
	// duration 30 ms" when nil.
	GetBarLabel func(item Item[K], start, duration string) string
	// KeyText names a key for agents; fmt.Sprint when nil.
	KeyText func(K) string
	// Controller, when set, reads and sets the selection, the expanded
	// rows and the Range from outside.
	Controller *Controller[K]
}

// data is the items indexed once per change of them.
type data[K comparable] struct {
	coll   *behavior.TreeCollection[K]
	items  map[K]*Item[K]
	extent Range
}

func index[K comparable](items []Item[K]) *data[K] {
	d := &data[K]{items: map[K]*Item[K]{}}
	lo, hi := math.Inf(1), math.Inf(-1)
	var walk func(items []Item[K]) []behavior.TreeItem[K]
	walk = func(items []Item[K]) []behavior.TreeItem[K] {
		out := make([]behavior.TreeItem[K], len(items))
		for i := range items {
			it := &items[i]
			if _, dup := d.items[it.Key]; !dup {
				d.items[it.Key] = it
			}
			lo, hi = min(lo, it.Start, it.End()), max(hi, it.Start, it.End())
			out[i] = behavior.TreeItem[K]{Key: it.Key, Label: it.Label, Disabled: it.Disabled, Children: walk(it.Children)}
		}
		return out
	}
	d.coll = behavior.NewTreeCollection(walk(items))
	if lo < hi {
		d.extent = Range{lo, hi}
	} else if !math.IsInf(lo, 0) {
		d.extent = Range{lo, lo + 1}
	} else {
		d.extent = Range{0, 1}
	}
	return d
}

// state is a mounted Root's.
type state[K comparable] struct {
	cx       *core.Scope
	root     Root[K]
	comp     *primitive.Component
	data     *core.Memo[*data[K]]
	rows     *core.Memo[[]behavior.TreeRow[K]]
	selected *primitive.State[[]K]
	expanded *primitive.State[[]K]
	rng      *primitive.State[Range]
	virt     *behavior.Virtualizer
	ta       *behavior.Typeahead
	shared   *rootCtx
	locale   string
	// shown are the rendered rows by index, shownVer counting their
	// changes; focus is where the focus is in the grid, active where it
	// was or is moving to.
	shown    map[int]*rowCtx
	shownVer *core.Signal[int]
	focus    *core.Signal[*cellPos]
	active   *core.Signal[cellPos]
	pending  *cellPos
	stopAt   *core.Memo[cellPos]
	// moving is a view the keys focus, a stop of the focus until it
	// lands: only the grid's Tab stop takes the focus otherwise.
	moving *core.Signal[*core.Ref]
	// headRows counts the HeaderRows, which come before the rows.
	headRows *core.Signal[int]
}

// cellPos is a row's index and a column in it: 0 for the row itself, then
// its cells in order.
type cellPos struct{ row, col int }

// rootCtx is what the parts read of their Root, whatever its K.
type rootCtx struct {
	rng      func() Range
	setRange func(r Range, reason behavior.Reason, gesture bool) bool
	commit   func(reason behavior.Reason)
	extent   func() Range
	minSpan  func() float64
	format   func(v float64) string
	keyDown  func(p cellPos, ev core.KeyEvent) bool
	press    func(row int)
	toggle   func(row int, reason behavior.Reason)
	expand   func(row int, open bool)
	focused  func(p cellPos, on bool)
	focusAt  func(p cellPos)
	stop     func() cellPos
	placed   func(rc *rowCtx, col int, ref *core.Ref)
	moving   *core.Signal[*core.Ref]
	headRows *core.Signal[int]
	rowCount func() int
	scope    *core.Scope
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/waterfall.Root", nil)

func useRoot(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("waterfall." + part + " must be rendered inside waterfall.Root")
	}
	return r
}

func equalKeys[K comparable](a, b []K) bool { return slices.Equal(a, b) }

// Render implements core.Node.
func (r Root[K]) Render(cx *core.Scope) core.Node {
	v := r.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "waterfall",
		Slot:      primitive.Slot("waterfall", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  v.Disabled,
		ReadOnly:  r.ReadOnly,
	})
	s := &state[K]{cx: cx, root: r, comp: comp, ta: behavior.NewTypeahead(cx, behavior.TypeaheadOptions{}),
		shown: map[int]*rowCtx{}, shownVer: core.NewSignal(cx, 0), focus: core.NewSignal[*cellPos](cx, nil),
		active: core.NewSignal(cx, cellPos{row: -1}), moving: core.NewSignal[*core.Ref](cx, nil), headRows: core.NewSignal(cx, 0)}
	s.locale = r.Locale
	if s.locale == "" {
		s.locale = core.Untracked(cx, func() string { return i18n.Language(cx) })
	}
	items := r.Items
	if items == nil {
		items = func() []Item[K] { return nil }
	}
	s.data = core.NewMemoFunc(cx, func() *data[K] { return index(items()) }, func(a, b *data[K]) bool { return a == b })
	s.selected = primitive.NewStateFunc(cx, primitive.StateOptions[[]K]{
		Value: r.Value, Default: slices.Clone(r.DefaultValue),
		Disabled: comp.Disabled, ReadOnly: comp.ReadOnly,
		OnChange: r.OnValueChange, OnCommit: r.OnValueCommit,
	}, equalKeys[K])
	s.expanded = primitive.NewStateFunc(cx, primitive.StateOptions[[]K]{
		Value: r.Expanded, Default: slices.Clone(r.DefaultExpanded),
		Disabled: comp.Disabled, OnChange: r.OnExpandedChange,
	}, equalKeys[K])
	s.rng = primitive.NewState(cx, primitive.StateOptions[Range]{
		Value: r.Range, Default: r.DefaultRange,
		OnChange: r.OnRangeChange, OnCommit: r.OnRangeCommit,
	})
	s.rows = core.NewMemoFunc(cx, func() []behavior.TreeRow[K] {
		open := s.expanded.Get()
		return s.data.Get().coll.VisibleRows(func(k K) bool { return slices.Contains(open, k) })
	}, slices.Equal[[]behavior.TreeRow[K]])

	estimate := r.EstimatedRowSize
	if estimate <= 0 {
		estimate = 32
	}
	s.virt = behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
		Count:         func() int { return len(s.rows.Get()) },
		Key:           func(i int) any { return rowKey[K]{s.rows.Get()[i].Key, i} },
		EstimatedSize: estimate,
		Overscan:      1,
		// The Tab stop's row stays while the focus is elsewhere; the
		// focused row stays anyway, and a row the keys move to is revealed.
		Keep: func() []int {
			if s.focus.Get() != nil {
				return nil
			}
			return []int{s.stopRow()}
		},
		Row: func(cx *core.Scope, vr behavior.VirtualRow) core.Node {
			rows := core.Untracked(cx, s.rows.Get)
			i := core.Untracked(cx, vr.Index)
			if i < 0 || i >= len(rows) {
				return nil
			}
			return s.row(cx, rows[i], i)
		},
	})
	s.shared = &rootCtx{
		rng:      s.currentRange,
		setRange: s.setRange,
		commit:   func(reason behavior.Reason) { s.rng.Commit(reason) },
		extent:   func() Range { return s.data.Get().extent },
		minSpan:  s.minSpan,
		format:   s.format,
		keyDown:  s.keyDown,
		press:    func(row int) { s.choose(row, behavior.ReasonItemPress) },
		toggle:   func(row int, reason behavior.Reason) { s.toggleRow(row, reason) },
		expand:   s.expandRow,
		focused:  s.focused,
		focusAt:  s.focusAt,
		stop:     func() cellPos { return s.stopAt.Get() },
		moving:   s.moving,
		headRows: s.headRows,
		placed:   s.placed,
		rowCount: func() int { return len(s.rows.Get()) },
		scope:    cx,
	}
	s.stopAt = core.NewMemoFunc(cx, s.stop, func(a, b cellPos) bool { return a == b })
	rootKey.Provide(cx, s.shared)
	r.Controller.attach(s)
	s.register()

	v = comp.Root(v)
	v = primitive.Part{Role: core.RoleTreeGrid, MultiSelectable: r.Multiple}.Bind(v)
	if v.AccessibilityPosition == nil {
		v.AccessibilityPosition = func() core.AccessibilityPosition {
			return core.AccessibilityPosition{RowCount: s.headRows.Get() + s.shared.rowCount()}
		}
	}
	// The rows' group, after the HeaderRows.
	body := core.View{Role: core.RoleRowGroup, Children: []core.Node{s.virt.List(r.List)}}
	v.Children = append(slices.Clone(v.Children), body, s.keys())
	return v
}

// rowKey is a row's identity in the list: a row moved to another index is
// built again, its index, level and item being fixed as it builds.
type rowKey[K comparable] struct {
	key   K
	index int
}

func (s *state[K]) keyText(k K) string {
	if s.root.KeyText != nil {
		return s.root.KeyText(k)
	}
	return fmt.Sprint(k)
}

func (s *state[K]) disabled(k K) bool {
	return s.comp.Disabled() || s.data.Get().coll.Disabled(k)
}

func (s *state[K]) item(k K) Item[K] {
	if it := s.data.Get().items[k]; it != nil {
		return *it
	}
	return Item[K]{Key: k}
}

func (s *state[K]) isExpanded(k K) bool { return slices.Contains(s.expanded.Get(), k) }
func (s *state[K]) isSelected(k K) bool { return slices.Contains(s.selected.Get(), k) }

// currentRange is the Range shown: the state's, or the extent while it is
// zero. Tracked.
func (s *state[K]) currentRange() Range {
	if r := s.rng.Get(); !r.empty() {
		return r
	}
	return s.data.Get().extent
}

func (s *state[K]) minSpan() float64 {
	if s.root.MinSpan > 0 {
		return s.root.MinSpan
	}
	return s.data.Get().extent.Span() / 1e4
}

// setRange requests r, its span kept at MinSpan or more; gesture keeps
// the commit for the gesture's end.
func (s *state[K]) setRange(r Range, reason behavior.Reason, gesture bool) bool {
	if math.IsNaN(r.Start) || math.IsNaN(r.End) || math.IsInf(r.Start, 0) || math.IsInf(r.End, 0) {
		return false
	}
	if lo := core.Untracked(s.cx, s.minSpan); r.Span() < lo {
		mid := (r.Start + r.End) / 2
		r = Range{mid - lo/2, mid + lo/2}
	}
	if gesture {
		s.rng.Begin()
	}
	return s.rng.Set(r, reason)
}

func (s *state[K]) format(v float64) string {
	if s.root.Format != nil {
		return s.root.Format(v, s.locale)
	}
	return FormatMilliseconds(v, s.locale)
}

func (s *state[K]) barLabel(it Item[K]) string {
	start, dur := s.format(it.Start), s.format(it.Duration)
	if s.root.GetBarLabel != nil {
		return s.root.GetBarLabel(it, start, dur)
	}
	return "Start " + start + ", duration " + dur
}

// pageSize is the rows in view, 10 before the list lays out.
func (s *state[K]) pageSize() int {
	first, last := s.virt.Visible()
	if first < 0 || last < first {
		return 10
	}
	return max(last-first, 1)
}

// stopRow is the row holding the Tab stop while the focus is elsewhere:
// the one it was last on, else the first selected one that shows, else 0.
func (s *state[K]) stopRow() int {
	rows := s.rows.Get()
	if p := s.active.Get(); p.row >= 0 && p.row < len(rows) {
		return p.row
	}
	for i, row := range rows {
		if s.isSelected(row.Key) {
			return i
		}
	}
	return 0
}

// focused records the focus coming to or leaving the cell at p.
func (s *state[K]) focused(p cellPos, on bool) {
	s.cx.Untrack(func() {
		if on {
			s.active.Set(p)
			s.focus.Set(&p)
			s.moving.Set(nil)
		} else if f := s.focus.Get(); f != nil && *f == p {
			s.focus.Set(nil)
		}
	})
}

// placed records the view of a row's column as it renders, which takes a
// focus the keys asked for before it rendered.
func (s *state[K]) placed(rc *rowCtx, col int, ref *core.Ref) {
	for len(rc.refs) <= col {
		rc.refs = append(rc.refs, nil)
	}
	rc.refs[col] = ref
	if p := s.pending; p != nil && *p == (cellPos{rc.index, col}) {
		s.pending = nil
		s.cx.Post(func() { s.focusRef(ref) })
	}
}

func (s *state[K]) rowIndex(k K) int {
	return slices.IndexFunc(s.rows.Get(), func(r behavior.TreeRow[K]) bool { return r.Key == k })
}

// setExpanded expands or collapses keys, the branches among them, and
// reports whether the expanded rows changed.
func (s *state[K]) setExpanded(keys []K, open bool, reason behavior.Reason) bool {
	return s.expanded.Set(s.nextExpanded(keys, open), reason)
}

// nextExpanded is the expanded rows with keys, the branches among them,
// expanded or collapsed.
func (s *state[K]) nextExpanded(keys []K, open bool) []K {
	d := core.Untracked(s.cx, s.data.Get)
	next := slices.Clone(s.expanded.Peek())
	for _, k := range keys {
		if !d.coll.Has(k) || d.coll.IsLeaf(k) {
			continue
		}
		if open && !slices.Contains(next, k) {
			next = append(next, k)
		}
		if !open {
			next = slices.DeleteFunc(next, func(x K) bool { return x == k })
		}
	}
	return next
}

// expandAll expands or collapses every branch.
func (s *state[K]) expandAll(open bool, reason behavior.Reason) bool {
	if !open {
		return s.expanded.Set(nil, reason)
	}
	d := core.Untracked(s.cx, s.data.Get)
	var keys []K
	for _, k := range d.coll.Keys() {
		if !d.coll.IsLeaf(k) {
			keys = append(keys, k)
		}
	}
	return s.setExpanded(keys, true, reason)
}

// choose selects the row at i, or toggles it with Multiple.
func (s *state[K]) choose(i int, reason behavior.Reason) {
	rows := core.Untracked(s.cx, s.rows.Get)
	if i < 0 || i >= len(rows) || core.Untracked(s.cx, func() bool { return s.disabled(rows[i].Key) }) {
		return
	}
	_ = s.selectKey(rows[i].Key, reason)
}

func (s *state[K]) selectKey(k K, reason behavior.Reason) error {
	if err := primitive.Blocked(s.comp, s.selected, reason); err != nil {
		return err
	}
	cur := s.selected.Peek()
	next := []K{k}
	if s.root.Multiple {
		if slices.Contains(cur, k) {
			next = slices.DeleteFunc(slices.Clone(cur), func(x K) bool { return x == k })
		} else {
			next = append(slices.Clone(cur), k)
		}
	}
	if slices.Equal(cur, next) {
		return nil
	}
	if !s.selected.Set(next, reason) {
		return primitive.ErrCanceled
	}
	return nil
}

// expandRow expands or collapses the row at i for Right and Left.
func (s *state[K]) expandRow(i int, open bool) {
	rows := core.Untracked(s.cx, s.rows.Get)
	if i < 0 || i >= len(rows) || !rows[i].Branch || core.Untracked(s.cx, func() bool { return s.disabled(rows[i].Key) }) {
		return
	}
	s.setExpanded([]K{rows[i].Key}, open, behavior.ReasonKeyboard)
}

func (s *state[K]) toggleRow(i int, reason behavior.Reason) {
	rows := core.Untracked(s.cx, s.rows.Get)
	if i < 0 || i >= len(rows) || !rows[i].Branch || core.Untracked(s.cx, func() bool { return s.disabled(rows[i].Key) }) {
		return
	}
	s.setExpanded([]K{rows[i].Key}, !rows[i].Expanded, reason)
}

// focusRow focuses the cell in column col of the row at i, the row's
// last cell when it has fewer, scrolling to it first when it is not
// rendered.
func (s *state[K]) focusRow(i, col int) {
	if rc := s.shown[i]; rc != nil && !rc.cx.Spare() {
		col = min(col, len(rc.refs)-1)
		if col >= 0 && rc.refs[col] != nil {
			s.focusRef(rc.refs[col])
			return
		}
	}
	p := &cellPos{i, col}
	s.pending = p
	s.cx.AfterFunc(time.Second, func() {
		if s.pending == p {
			s.pending = nil
		}
	})
	s.virt.ScrollToIndex(i, core.ScrollAlignNearest, false)
}

// focusRef focuses a row's or a cell's view, a stop of the focus until
// the focus lands on it.
func (s *state[K]) focusRef(ref *core.Ref) {
	s.moving.Set(ref)
	ref.Focus()
}

// page moves the focus a page of rows down (by 1) or up (-1), keeping its
// column, to the nearest enabled row before the page's end.
func (s *state[K]) page(p cellPos, by int) {
	rows := core.Untracked(s.cx, s.rows.Get)
	if len(rows) == 0 {
		return
	}
	target := min(max(p.row+by*core.Untracked(s.cx, s.pageSize), 0), len(rows)-1)
	for i := target; i != p.row; i -= by {
		if !core.Untracked(s.cx, func() bool { return s.disabled(rows[i].Key) }) {
			s.focusRow(i, p.col)
			return
		}
	}
}

// keyDown handles the keys the grid's bindings leave on the focused cell
// at p: Page Up and Page Down, Enter and Space, which select
// the row, and typeahead.
func (s *state[K]) keyDown(p cellPos, ev core.KeyEvent) bool {
	m := ev.Modifiers
	if m.Control || m.Platform || m.Alt {
		return false
	}
	switch ev.Key {
	case "pageup":
		s.page(p, -1)
	case "pagedown":
		s.page(p, 1)
	case "enter", "space":
		if m.Shift {
			return false
		}
		s.choose(p.row, behavior.ReasonKeyboard)
	default:
		return s.typeahead(p, ev)
	}
	return true
}

// typeahead focuses the next row whose label starts with what was typed,
// in the same column.
func (s *state[K]) typeahead(p cellPos, ev core.KeyEvent) bool {
	ch, ok := behavior.IsTypeaheadKey(ev)
	if !ok {
		return false
	}
	rows := core.Untracked(s.cx, s.rows.Get)
	i, ok := s.ta.Match(text.Fold(ch), len(rows),
		func(i int) string {
			return text.Fold(core.Untracked(s.cx, func() string { return s.item(rows[i].Key).Label }))
		},
		func(i int) bool { return core.Untracked(s.cx, func() bool { return s.disabled(rows[i].Key) }) },
		p.row)
	if ok {
		s.focusRow(i, p.col)
	}
	return ok
}

// register publishes the waterfall to agents.
func (s *state[K]) register() {
	c := s.comp
	keys := func(ks []K) []string {
		out := make([]string, len(ks))
		for i, k := range ks {
			out[i] = s.keyText(k)
		}
		return out
	}
	primitive.ExposeAs(c, "value", s.selected, func(ks []K) any { return keys(ks) })
	primitive.ExposeAs(c, "expanded", s.expanded, func(ks []K) any { return keys(ks) })
	primitive.ExposeAs(c, "range", s.rng, func(Range) any {
		r := core.Untracked(s.cx, s.currentRange)
		return map[string]any{"start": r.Start, "end": r.End}
	})
	c.SetState(func() map[string]any { return map[string]any{"rowCount": len(s.rows.Get())} })
	c.SetItems(func() []agent.Item {
		rows := s.rows.Get()
		out := make([]agent.Item, len(rows))
		for i, row := range rows {
			out[i] = agent.Item{Value: s.keyText(row.Key), Label: s.item(row.Key).Label, Disabled: s.disabled(row.Key)}
		}
		return out
	})
	find := func(args []any, action string) ([]K, error) {
		var names []string
		if len(args) == 1 {
			if list, err := primitive.ArgStrings(args, action); err == nil {
				names = list
			}
		}
		if names == nil {
			name, err := primitive.ArgString(args, action)
			if err != nil {
				return nil, err
			}
			names = []string{name}
		}
		d := core.Untracked(s.cx, s.data.Get)
		var out []K
		for _, name := range names {
			found := false
			for _, k := range d.coll.Keys() {
				if s.keyText(k) == name || d.items[k].Label == name {
					out = append(out, k)
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("waterfall has no item %q", name)
			}
		}
		return out, nil
	}
	c.Action("setValue", func(args []any) (any, error) {
		ks, err := find(args, "setValue")
		if err != nil {
			return nil, err
		}
		if err := primitive.Blocked(c, s.selected, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if !s.root.Multiple && len(ks) > 1 {
			return nil, fmt.Errorf("waterfall selects one item")
		}
		for _, k := range ks {
			if core.Untracked(s.cx, func() bool { return s.disabled(k) }) {
				return nil, fmt.Errorf("waterfall item %q is disabled", s.keyText(k))
			}
		}
		if !slices.Equal(s.selected.Peek(), ks) && !s.selected.Set(ks, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return keys(s.selected.Peek()), nil
	})
	c.Action("clear", func([]any) (any, error) {
		if err := primitive.Blocked(c, s.selected, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if len(s.selected.Peek()) > 0 && !s.selected.Set(nil, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return nil, nil
	})
	for _, open := range []bool{true, false} {
		name := "collapse"
		if open {
			name = "expand"
		}
		c.Action(name, func(args []any) (any, error) {
			ks, err := find(args, name)
			if err != nil {
				return nil, err
			}
			next := s.nextExpanded(ks, open)
			if slices.Equal(next, s.expanded.Peek()) {
				return nil, nil
			}
			if !s.expanded.Set(next, behavior.ReasonImperative) {
				return nil, primitive.ErrCanceled
			}
			return nil, nil
		})
		all := name + "All"
		c.Action(all, func([]any) (any, error) {
			s.expandAll(open, behavior.ReasonImperative)
			return nil, nil
		})
	}
	c.Action("setRange", func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("setRange takes a start and an end")
		}
		start, err := primitive.ArgFloat(args[:1], "setRange")
		if err != nil {
			return nil, err
		}
		end, err := primitive.ArgFloat(args[1:], "setRange")
		if err != nil {
			return nil, err
		}
		if !(end > start) {
			return nil, fmt.Errorf("setRange: the end must come after the start")
		}
		if err := s.request(Range{start, end}); err != nil {
			return nil, err
		}
		r := core.Untracked(s.cx, s.currentRange)
		return map[string]any{"start": r.Start, "end": r.End}, nil
	})
	c.Action("zoom", func(args []any) (any, error) {
		f, err := primitive.ArgFloat(args, "zoom")
		if err != nil {
			return nil, err
		}
		return nil, s.zoom(f, math.NaN())
	})
	c.Action("pan", func(args []any) (any, error) {
		d, err := primitive.ArgFloat(args, "pan")
		if err != nil {
			return nil, err
		}
		return nil, s.pan(d)
	})
	c.Action("fit", func([]any) (any, error) { return nil, s.request(Range{}) })
}

// request sets r for ReasonImperative.
func (s *state[K]) request(r Range) error {
	if r.empty() {
		if s.rng.Peek() == (Range{}) {
			return nil
		}
		if !s.rng.Set(Range{}, behavior.ReasonImperative) {
			return primitive.ErrCanceled
		}
		return nil
	}
	if core.Untracked(s.cx, s.currentRange) == r {
		return nil
	}
	if !s.setRange(r, behavior.ReasonImperative, false) {
		return primitive.ErrCanceled
	}
	return nil
}

// zoom shows factor times as much of the axis in, around at (the middle
// when NaN): above 1 zooms in.
func (s *state[K]) zoom(factor, at float64) error {
	if !(factor > 0) {
		return fmt.Errorf("zoom: the factor must be above 0")
	}
	r := core.Untracked(s.cx, s.currentRange)
	if math.IsNaN(at) {
		at = (r.Start + r.End) / 2
	}
	span := r.Span() / factor
	f := (at - r.Start) / r.Span()
	start := at - f*span
	return s.request(Range{start, start + span})
}

// pan moves the Range by delta, toward later times when positive.
func (s *state[K]) pan(delta float64) error {
	r := core.Untracked(s.cx, s.currentRange)
	return s.request(Range{r.Start + delta, r.End + delta})
}
