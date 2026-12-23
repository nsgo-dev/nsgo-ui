package behavior

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// VirtualRow is the row a Virtualizer's Row builds.
type VirtualRow struct {
	// Index returns the row's index, which follows the row as rows are
	// added or removed before it. Tracked.
	Index func() int
	// Key is the row's identity, as VirtualizerOptions.Key gave it; the
	// row is built again when its view shows another key.
	Key any
	// Kept reports a copy rendered outside the list's window because Keep
	// asked for it: it is clipped away, but the focus and the keys reach it.
	Kept bool
}

// VirtualizerOptions configures a Virtualizer.
type VirtualizerOptions struct {
	// Count returns the number of rows. Tracked by the list.
	Count func() int
	// Key returns row i's identity, a comparable value such as an ID; the
	// index when nil. With keys, a row keeps its view and measured size as
	// rows come and go, and rows added above the viewport keep the
	// visible rows in place.
	Key func(i int) any
	// RowType optionally returns row i's reusable cell kind, a comparable
	// value such as a string or enum. When set, spare cells are pooled and
	// recycled in place across rows of the same kind without rebuilding
	// views; read row.Index in reactive getters for content that follows
	// the row. When nil, cells are pooled by Key so Row runs once per key.
	RowType func(i int) any
	// Row builds a row's content. When RowType is nil, it runs once per
	// key; when RowType is set, it runs once per recycled cell of that
	// kind. What it reads is not tracked; read row.Index in a reactive
	// getter for content that follows the index.
	Row func(cx *core.Scope, row VirtualRow) core.Node
	// EstimatedSize is a row's expected size along the list before it is
	// measured; 40 when 0.
	EstimatedSize core.Points
	// Keep returns the rows that stay rendered wherever the list is
	// scrolled, as the Tab stop of a list's options (Listbox.StopIndex)
	// or a row with an open menu. The row holding the keyboard focus
	// always stays. Tracked.
	Keep func() []int
	// Overscan keeps that many rows on either side of each Keep row
	// rendered too, so the arrow keys move to a rendered row; the list
	// itself renders a viewport's length past either end of its viewport.
	Overscan int
	// OnEnd runs as the viewport comes within EndThreshold viewports of
	// the end (1 when 0), once per row count, also as the list opens: the
	// moment to load more.
	OnEnd        func()
	EndThreshold float32
}

// Virtualizer renders the rows of a long list near its viewport, on
// core.List: rows measured as they render after an estimate, stable keys,
// rows kept rendered while scrolled away, scrolling to a row with an
// alignment and a callback near the end. Build the list with List.
type Virtualizer struct {
	cx         *core.Scope
	opts       VirtualizerOptions
	ref        *core.Ref
	horizontal bool
	sizes      map[any]core.Points
	measured   *core.Signal[int]
	shown      *core.Signal[[2]int]
}

// NewVirtualizer creates a Virtualizer owned by cx.
func NewVirtualizer(cx *core.Scope, opts VirtualizerOptions) *Virtualizer {
	if opts.EstimatedSize <= 0 {
		opts.EstimatedSize = 40
	}
	if opts.Count == nil {
		opts.Count = func() int { return 0 }
	}
	return &Virtualizer{
		cx:       cx,
		opts:     opts,
		sizes:    map[any]core.Points{},
		measured: core.NewSignal(cx, 0),
		shown:    core.NewSignal(cx, [2]int{-1, -1}),
	}
}

func (v *Virtualizer) key(i int) any {
	// A cell may read its index once more as the rows shrink under it.
	if v.opts.Key != nil && i < core.Untracked(v.cx, v.opts.Count) {
		return v.opts.Key(i)
	}
	return i
}

// defaultVirtualMaxCells bounds spare cells kept by core.List when
// Virtualizer pools cells by per-row Key without an explicit RowType.
const defaultVirtualMaxCells = 32

// List returns l, a core.List, with the virtualizer's rows: Count, Key,
// RowType, Row, EstimatedSize, OnLoadMore and the kept rows (after l's Footer)
// set, its Ref kept or made, and OnViewableItemsChange and OnLayout chained.
// Style, Class, Header, Gap and the scroll options stay l's.
func (v *Virtualizer) List(l core.List) core.List {
	if l.Ref == nil {
		l.Ref = new(core.Ref)
	}
	v.ref = l.Ref
	v.horizontal = l.Horizontal
	l.Count = v.opts.Count
	l.Key = v.opts.Key
	l.EstimatedSize = v.opts.EstimatedSize
	rowType := v.opts.RowType
	if rowType == nil {
		rowType = l.RowType
	}
	if rowType != nil {
		l.RowType = rowType
	} else {
		l.RowType = func(i int) any { return core.Untracked(v.cx, func() any { return v.key(i) }) }
		if l.MaxCells == 0 {
			l.MaxCells = defaultVirtualMaxCells
		}
	}
	l.Row = func(cx *core.Scope, row core.ListRow) core.Node {
		k := core.Untracked(cx, func() any { return v.key(row.Index()) })
		return core.Untracked(cx, func() core.Node { return v.row(cx, VirtualRow{Index: row.Index, Key: k}) })
	}
	if v.opts.OnEnd != nil {
		l.OnLoadMore = v.opts.OnEnd
		l.LoadMoreThreshold = v.opts.EndThreshold
	}
	onViewable := l.OnViewableItemsChange
	l.OnViewableItemsChange = func(items core.ViewableItems) {
		r := [2]int{-1, -1}
		for _, t := range items.Viewable {
			if r[0] < 0 || t.Index < r[0] {
				r[0] = t.Index
			}
			r[1] = max(r[1], t.Index)
		}
		v.shown.Set(r)
		if onViewable != nil {
			onViewable(items)
		}
	}
	footer := l.Footer
	l.Footer = core.Group{footer, v.keptRows()}
	return l
}

// row wraps a row's content in a view that measures it.
func (v *Virtualizer) row(cx *core.Scope, row VirtualRow) core.Node {
	var content core.Node
	if v.opts.Row != nil {
		content = v.opts.Row(cx, row)
	}
	if row.Kept {
		return content
	}
	var lastSize core.Points
	record := func(size core.Points) {
		k := core.Untracked(cx, func() any { return v.key(row.Index()) })
		if size > 0 && v.sizes[k] != size {
			v.sizes[k] = size
			v.measured.Update(func(n int) int { return n + 1 })
		}
	}
	cx.Effect(func() {
		row.Index()
		if !cx.Spare() && lastSize > 0 {
			cx.Untrack(func() { record(lastSize) })
		}
	})
	return core.View{
		OnLayout: func(b core.Bounds) {
			size := b.Size.Height
			if v.horizontal {
				size = b.Size.Width
			}
			if size > 0 {
				lastSize = size
				record(size)
			}
		},
		Children: []core.Node{content},
	}
}

// keptRows renders the Keep rows the list's viewport does not show in a
// clipped, empty view.
func (v *Virtualizer) keptRows() core.Node {
	kept := core.NewMemoFunc(v.cx, func() []int {
		if v.opts.Keep == nil {
			return nil
		}
		count := v.opts.Count()
		first, last := v.Visible()
		var out []int
		for _, k := range v.opts.Keep() {
			for i := k - v.opts.Overscan; i <= k+v.opts.Overscan; i++ {
				if i >= 0 && i < count && (i < first || i > last) && !slices.Contains(out, i) {
					out = append(out, i)
				}
			}
		}
		slices.Sort(out)
		return out
	}, slices.Equal[[]int])
	type keyed struct {
		i   int
		key any
	}
	rows := func() []keyed {
		var out []keyed
		for _, i := range kept.Get() {
			// Tracked: the rows at the kept indices may change while the
			// indices stay, as rows above them come and go.
			out = append(out, keyed{i, v.key(i)})
		}
		return out
	}
	return core.View{
		Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Width: core.Pt(0), Height: core.Pt(0), Overflow: core.Hidden},
		Children: []core.Node{core.Each(rows, func(k keyed) any { return k.key }, func(cx *core.Scope, k func() keyed, _ func() int) core.Node {
			return v.row(cx, VirtualRow{Index: func() int { return k().i }, Key: k().key, Kept: true})
		})},
	}
}

// Ref returns the list's Ref, once List has run.
func (v *Virtualizer) Ref() *core.Ref { return v.ref }

// Visible returns the first and last rows with a point in the viewport,
// -1 and -1 before the list reports them. Tracked.
func (v *Virtualizer) Visible() (first, last int) {
	r := v.shown.Get()
	return r[0], r[1]
}

// Size returns row i's size along the list: measured once it rendered,
// the estimate before. Tracked.
func (v *Virtualizer) Size(i int) core.Points {
	v.measured.Get()
	if s, ok := v.sizes[v.key(i)]; ok {
		return s
	}
	return v.opts.EstimatedSize
}

// Measured reports whether row i has rendered and been measured. Tracked.
func (v *Virtualizer) Measured(i int) bool {
	v.measured.Get()
	_, ok := v.sizes[v.key(i)]
	return ok
}

// TotalSize returns the rows' summed sizes, estimates for those not
// measured. Tracked.
func (v *Virtualizer) TotalSize() core.Points {
	var total core.Points
	for i := range v.opts.Count() {
		total += v.Size(i)
	}
	return total
}

// ScrollToIndex scrolls row index into the viewport: to its start, middle
// or end, or with ScrollAlignNearest (and ScrollAlignDefault) the least
// that shows it, not at all while it shows. The list follows the row as
// the rows around it are measured.
func (v *Virtualizer) ScrollToIndex(index int, align core.ScrollAlignment, animated bool) {
	if v.ref == nil {
		return
	}
	var at float32
	switch align {
	case core.ScrollAlignCenter:
		at = 0.5
	case core.ScrollAlignEnd:
		at = 1
	case core.ScrollAlignStart:
	default:
		r := v.shown.GetUntracked()
		first, last := r[0], r[1]
		switch {
		case first < 0:
		case index > first && index < last:
			return
		case index >= last:
			at = 1
		}
	}
	v.ref.ScrollToIndexAt(index, at, 0, animated)
}
