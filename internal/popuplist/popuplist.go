// Package popuplist is the list the select and autocomplete packages open
// in a popup, or a sheet, on core: the items, what the query shows of them
// (filtered, grouped under headers), the highlight the keys and the
// pointer move, typeahead, a press on the trigger dragged onto a row and
// released there, an autocomplete's inline completion, and the popup's
// parts: the content, the virtualized list and its rows, the row's text,
// icon and indicator, the group headers, the separators, the empty and
// status messages and the arrow. The popup is an internal/overlay Root
// that belongs to the component's own agent component; the parts show the
// slot of their component ("select-item", "autocomplete-item", ...) and
// nsgo-ui's states.
package popuplist

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// lit is how many signals the highlight is spread over, more than the
	// rows a popup shows, so a move wakes only the two rows it leaves and
	// reaches.
	lit = 32
	// page is the rows a page moves by before the list says how many show.
	page = 10
	// rowSize is a row's expected height before it is measured.
	rowSize = 32
	// announceDelay is how long typing pauses before screen readers hear
	// how many items match.
	announceDelay = 500 * time.Millisecond
)

// Entry is an item of the list.
type Entry struct {
	// Value names the item apart from the others; Title is what it shows
	// and what the query and typeahead match.
	Value, Title string
	Disabled     bool
	// Group is the header of the group it is in: adjacent items of one
	// group show under one header.
	Group string
}

// Filter is how the query matches an item's title, letter case and
// diacritics aside.
type Filter uint8

const (
	// FilterContains matches a title holding each word of the query.
	FilterContains Filter = iota
	// FilterWordStart matches a title with words starting with the query's.
	FilterWordStart
	// FilterPrefix matches a title starting with the query.
	FilterPrefix
	// FilterFuzzy matches a title holding the query's characters in order.
	FilterFuzzy
	// FilterNone shows every item: the app filters them itself.
	FilterNone
)

// Options configures a Popup.
type Options struct {
	// Name is the component's slot name: "select" or "autocomplete".
	Name string
	// Component is the component's agent component, which the popup's
	// overlay belongs to.
	Component *primitive.Component
	// Items are every item in order, tracked.
	Items func() []Entry
	// Open, DefaultOpen and OnOpenChange are the open state's, as a
	// primitive.State's.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Editable, when set, reports whether the list may open.
	Editable func() bool
	// Selected, when set, reports whether the item of value is chosen,
	// tracked: the list starts on the first chosen item shown.
	Selected func(value string) bool
	// Query, when set, is the text the items match, which the component
	// holds, as an autocomplete's text; else it is the Search part's, which
	// each opening starts at DefaultQuery.
	Query         func() string
	DefaultQuery  string
	OnQueryChange func(query string, details *primitive.Details)
	// Filter is how the query matches the items, and Match, when set, the
	// app's own way, which hears the query as typed.
	Filter Filter
	Match  func(item Entry, query string) bool
	// InlineComplete highlights, as the query changes, the first match
	// whose title starts with it, which Completion completes it to.
	InlineComplete bool
	// NoFirst leaves a new query highlighting nothing.
	NoFirst bool
	// Choose takes the item at index of Items chosen for reason:
	// behavior.ReasonItemPress for a press, or a release of a press dragged
	// from the trigger, and behavior.ReasonKeyboard for Return or Space. It
	// runs under the device that made it.
	Choose func(index int, reason behavior.Reason)
	// None, when set, runs for Return with nothing highlighted.
	None func()
	// Typeahead jumps the highlight of the open list as letters are typed,
	// while it has no Search part.
	Typeahead bool
	// Loading and Error say the items load, or why they failed; OnLoadMore
	// runs as the rows' end comes near.
	Loading    func() bool
	Error      func() error
	OnLoadMore func()
	// Presentation, Placement, Align and Offset say where the popup goes:
	// below the anchor at its start by default.
	Presentation behavior.Presentation
	Placement    core.Placement
	Align        core.Align
	Offset       core.Points
	// ItemAlign lays the chosen row over the trigger rather than placing
	// the popup by Placement and Align.
	ItemAlign bool
	// KeepMounted keeps the content, with its state, from its first
	// opening on.
	KeepMounted bool
	// Focus is what the keyboard goes back to as the list closes on a
	// desktop, the trigger or the input.
	Focus func() *core.Ref
}

// Opening is how the list was asked to open: which item it starts on when
// none is chosen.
type Opening uint8

const (
	// OpenByPress starts on nothing.
	OpenByPress Opening = iota
	// OpenByDown starts on the first item.
	OpenByDown
	// OpenByUp starts on the last item.
	OpenByUp
)

// row is a row of the list: a group's header, or the item at index item.
type row struct {
	header bool
	title  string
	item   int
}

// rowItem is an item shown and its row.
type rowItem struct{ row, item int }

// headerKey keeps a header's key whatever the query hides.
type headerKey struct {
	title string
	first int
}

// shown is the rows the items show for a query.
type shown struct {
	rows []row
	// items are the items shown, in order, and enabled the enabled ones.
	items, enabled []rowItem
	keys           []any
}

// rowOf is item's row, -1 when it is not shown.
func (s *shown) rowOf(item int) int {
	i, ok := slices.BinarySearchFunc(s.items, item, func(e rowItem, t int) int { return e.item - t })
	if ok {
		return s.items[i].row
	}
	return -1
}

func (s *shown) isEnabled(item int) bool {
	_, ok := slices.BinarySearchFunc(s.enabled, item, func(e rowItem, t int) int { return e.item - t })
	return ok
}

// move is a move of the highlight.
type move uint8

const (
	moveNext move = iota
	movePrevious
	moveFirst
	moveLast
	movePageDown
	movePageUp
)

// step is where the highlight goes from item from by a move of n rows for
// the Page keys among the enabled items shown, -1 when none is.
func (s *shown) step(from int, by move, n int) int {
	order := s.enabled
	last := len(order) - 1
	if last < 0 {
		return -1
	}
	at := s.rowOf(from)
	before, on := 0, false
	if at >= 0 {
		before, on = slices.BinarySearchFunc(order, at, func(e rowItem, t int) int { return e.row - t })
	}
	n = max(n, 1)
	var k int
	switch {
	case by == moveFirst:
	case by == moveLast:
		k = last
	case at < 0:
		if by == movePrevious || by == movePageUp {
			k = last
		}
	case by == moveNext:
		k = before
		if on {
			k++
		}
		if k > last {
			k = 0
		}
	case by == movePrevious:
		k = before - 1
		if k < 0 {
			k = last
		}
	case by == movePageDown:
		from := before
		if !on {
			from = max(before-1, 0)
		}
		k = min(from+n, last)
	default:
		k = max(min(before, last)-n, 0)
	}
	return order[k].item
}

// drag is a press on the trigger that opened the list, dragged onto the
// rows while the button is down: over is the item of the row it is on, -1
// none.
type drag struct {
	active bool
	over   int
}

// Popup is the list's state and its overlay.
type Popup struct {
	cx *core.Scope
	o  Options
	ov *overlay.Root
	// Name is the component's slot name.
	Name string
	// items are the items, folded their folded titles.
	items  *core.Memo[[]Entry]
	folded *core.Memo[[]string]
	own    *core.Signal[string]
	rows   *core.Memo[*shown]
	// highlight is the highlighted item, -1 none, and lits the same as
	// each row reads it; highlighted is its value, which it follows as the
	// items change, and byKeys whether a key or an edit put it there.
	highlight   *core.Signal[int]
	lits        [lit]*core.Signal[int]
	highlighted *string
	byKeys      *core.Signal[bool]
	// kept is set while an edit deleted text, which keeps the completion
	// off.
	kept     *core.Signal[bool]
	searches *core.Signal[int]
	search   *core.Ref
	ahead    *behavior.Typeahead
	drag     drag
	pointer  *core.Point
	virt     *behavior.Virtualizer
	reveal   int
	a11y     *core.Signal[int]
	// anchor is what the popup lines up with, width its width.
	anchor *core.Ref
	width  *core.Signal[core.Points]
	// how is how the next opening was asked for, open the open state as
	// the popup last saw it, and closedBy why it last closed.
	how       Opening
	open      bool
	closedBy  behavior.Reason
	announced int
	// cover is the view in the chosen row laid over the trigger, shown
	// once it laid out.
	cover      *core.Ref
	coverShown *core.Signal[bool]
	ever       *core.Signal[bool]
	// downOpened is set when the trigger's last button down opened the
	// list, so its press keeps it open.
	downOpened bool
	refocus    bool
}

var key = core.NewKey[*Popup]("nsgo-ui/popuplist.popup", nil)

// New makes the Popup of a component, owned by cx.
func New(cx *core.Scope, o Options) *Popup {
	p := &Popup{cx: cx, o: o, Name: o.Name, own: core.NewSignal(cx, o.DefaultQuery),
		highlight: core.NewSignal(cx, -1), byKeys: core.NewSignal(cx, false), kept: core.NewSignal(cx, false),
		searches: core.NewSignal(cx, 0), ahead: behavior.NewTypeahead(cx, behavior.TypeaheadOptions{}),
		reveal: -1, a11y: core.NewSignal(cx, -1), width: core.NewSignal[core.Points](cx, 0),
		coverShown: core.NewSignal(cx, false), ever: core.NewSignal(cx, false)}
	for i := range p.lits {
		p.lits[i] = core.NewSignal(cx, -1)
	}
	if o.ItemAlign {
		p.cover = new(core.Ref)
	}
	p.items = core.NewMemoFunc(cx, func() []Entry {
		if o.Items == nil {
			return nil
		}
		return o.Items()
	}, slices.Equal[[]Entry])
	p.folded = core.NewMemoFunc(cx, func() []string {
		items := p.items.Get()
		out := make([]string, len(items))
		for i, it := range items {
			out[i] = text.Fold(it.Title)
		}
		return out
	}, slices.Equal[[]string])
	p.rows = core.NewMemoFunc(cx, p.match, func(a, b *shown) bool { return a == b })
	p.ov = overlay.New(cx, overlay.Options{
		Component:    o.Component,
		Open:         o.Open,
		DefaultOpen:  o.DefaultOpen,
		OnOpenChange: p.openChange,
		Modality:     behavior.ModalityNone,
		InitialFocus: p.initialFocus,
		// closed() is the single canonical focus-restoration path for
		// popuplist so desktop focus returns once (even when the panel
		// never held focus), respects refocus suppression, and skips
		// non-desktop platforms without racing Dismiss's ReturnFocus.
		FinalFocus: func() *core.Ref { return nil },
	})
	// Other items or rows: the highlight follows its value.
	cx.Effect(func() {
		s := p.rows.Get()
		items := p.items.Get()
		cx.Untrack(func() {
			if p.highlighted == nil {
				return
			}
			next := p.highlight.GetUntracked()
			if !s.isEnabled(next) || items[next].Value != *p.highlighted {
				next = follow(s, items, *p.highlighted)
			}
			if next != p.highlight.GetUntracked() {
				p.setHighlight(next, false)
			}
		})
	})
	// The component's query changed while open: as a typed one.
	if o.Query != nil {
		last := core.Untracked(cx, o.Query)
		cx.Effect(func() {
			now := o.Query()
			if now == last {
				return
			}
			last = now
			if p.open {
				cx.Untrack(p.queried)
			}
		})
	}
	// Each opening starts on the chosen item, else as it was asked for.
	cx.Effect(func() {
		now := p.ov.Open()
		if now == p.open {
			return
		}
		p.open = now
		cx.Untrack(func() {
			if now {
				p.opened()
				return
			}
			p.closed()
		})
	})
	if o.InlineComplete {
		// The completion shows selected after what was typed, once the
		// input shows it.
		cx.Effect(func() {
			rest := p.Completion()
			if rest == "" {
				return
			}
			cx.Post(func() {
				if core.Untracked(cx, p.Completion) == rest {
					p.SelectCompletion()
				}
			})
		})
	}
	return p
}

// Provide makes p the popup the parts under cx read.
func Provide(cx *core.Scope, p *Popup) { key.Provide(cx, p) }

// Use returns the popup around cx; it panics outside one.
func Use(cx *core.Scope, part string) *Popup {
	p := key.Use(cx)
	if p == nil {
		panic(part + " must be inside a select.Root or an autocomplete.Root")
	}
	return p
}

// Slot is the slot of the component's part.
func (p *Popup) Slot(part string) string { return primitive.Slot(p.Name, part) }

// OpenState is the open state, which the component may expose to agents.
func (p *Popup) OpenState() *primitive.State[bool] { return p.ov.State() }

// Refocusing reports whether the list just closed and gives the keyboard
// back, which opens nothing as it takes the focus.
func (p *Popup) Refocusing() bool { return p.refocus }

// IsOpenUntracked reports whether the list is open, untracked.
func (p *Popup) IsOpenUntracked() bool { return p.ov.Peek() }

// IsOpen reports whether the list is open, tracked.
func (p *Popup) IsOpen() bool { return p.ov.Open() }

// SetOpen asks to open or close the list for reason, opened as how says,
// and reports whether it is now as asked.
func (p *Popup) SetOpen(open bool, reason behavior.Reason, how Opening) bool {
	if open {
		p.how = how
	}
	return p.ov.SetOpen(open, reason) == nil
}

// openChange hears the open state about to change: a list that may not
// open stays closed.
func (p *Popup) openChange(open bool, d *primitive.Details) {
	if open && p.o.Editable != nil && !core.Untracked(p.cx, p.o.Editable) {
		d.Cancel()
		return
	}
	prev := p.closedBy
	if !open {
		p.closedBy = d.Reason
	}
	if p.o.OnOpenChange != nil {
		p.o.OnOpenChange(open, d)
	}
	if !open && d.Canceled() {
		p.closedBy = prev
	}
}

func (p *Popup) focus() *core.Ref {
	if p.o.Focus != nil {
		return p.o.Focus()
	}
	return nil
}

// initialFocus is the Search part on a popup, which desktops type into at
// once; a sheet's waits for the user to ask for its keyboard.
func (p *Popup) initialFocus() *core.Ref {
	if p.search == nil || core.Untracked(p.cx, p.ov.Sheet) {
		return nil
	}
	return p.search
}

// opened starts the query, the pointer and typeahead again and
// highlights the first chosen item shown, the inline completion's item or
// the item the opening asked for.
func (p *Popup) opened() {
	asked := p.how
	p.how = OpenByPress
	p.ever.Set(true)
	if p.o.Query == nil {
		p.own.Set(p.o.DefaultQuery)
	}
	p.pointer, p.reveal = nil, -1
	p.a11y.Set(-1)
	p.ahead.Reset()
	p.kept.Set(false)
	p.coverShown.Set(false)
	s, items := p.rows.GetUntracked(), p.items.GetUntracked()
	start := -1
	if p.o.InlineComplete {
		if q := p.query(); q != "" {
			start = p.completable(q)
		}
	}
	if start < 0 && p.o.Selected != nil {
		for _, e := range s.enabled {
			if core.Untracked(p.cx, func() bool { return p.o.Selected(items[e.item].Value) }) {
				start = e.item
				break
			}
		}
	}
	if start < 0 {
		switch asked {
		case OpenByDown:
			start = s.step(-1, moveFirst, 0)
		case OpenByUp:
			start = s.step(-1, moveLast, 0)
		}
	}
	p.setHighlight(start, start >= 0)
}

// closed leaves the query at its default and gives the keyboard back to
// the trigger or the input on a desktop, unless a press outside or the
// focus leaving closed the list.
func (p *Popup) closed() {
	p.drag = drag{}
	p.downOpened = false
	if p.o.Query == nil {
		p.own.Set(p.o.DefaultQuery)
	}
	p.a11y.Set(-1)
	p.ahead.Reset()
	p.setHighlight(-1, false)
	by := p.closedBy
	p.closedBy = 0
	if by == behavior.ReasonOutsidePress || by == behavior.ReasonFocusOut || !core.Untracked(p.cx, p.cx.Env().Desktop) {
		return
	}
	if ref := p.focus(); ref != nil && !ref.HoldsFocus() {
		p.refocus = true
		ref.Focus()
		p.refocus = false
	}
}

// query is the query, untracked.
func (p *Popup) query() string { return core.Untracked(p.cx, p.Query) }

// Query is the query the rows match, tracked.
func (p *Popup) Query() string {
	if p.o.Query != nil {
		return p.o.Query()
	}
	return p.own.Get()
}

// Searchable reports whether the query is typed: a Search part is
// mounted, or the component holds the query. Tracked.
func (p *Popup) Searchable() bool { return p.o.Query != nil || p.searches.Get() > 0 }

// mode is the value/text mode of the filter.
func (p *Popup) mode() text.Mode {
	switch p.o.Filter {
	case FilterWordStart, FilterPrefix:
		return text.StartsWith
	case FilterFuzzy:
		return text.Fuzzy
	}
	return text.Contains
}

// hit reports whether the item at i matches query.
func (p *Popup) hit(items []Entry, folded []string, i int, query string) bool {
	if p.o.Match != nil {
		return p.o.Match(items[i], query)
	}
	switch p.o.Filter {
	case FilterNone:
		return true
	case FilterPrefix:
		return strings.HasPrefix(folded[i], text.Fold(query))
	}
	return text.Match(query, items[i].Title, p.mode())
}

// ranges are the parts of title query matches, nil for none or for the
// app's own filter.
func (p *Popup) ranges(title, query string) []text.Range {
	if strings.TrimSpace(query) == "" || p.o.Match != nil || p.o.Filter == FilterNone {
		return nil
	}
	r := text.MatchRanges(query, title, p.mode())
	if p.o.Filter == FilterPrefix {
		if len(r) == 0 || r[0].Start != 0 {
			return nil
		}
		return r[:1]
	}
	return r
}

// match is the rows the query shows: the matches in their order, adjacent
// items of one group under a header, a group with no match dropped.
func (p *Popup) match() *shown {
	items, folded := p.items.Get(), p.folded.Get()
	query := p.Query()
	blank := strings.TrimSpace(query) == ""
	s := &shown{rows: make([]row, 0, len(items)), keys: make([]any, 0, len(items))}
	start, last := 0, -1
	for i, it := range items {
		if i > 0 && items[i-1].Group != it.Group {
			start = i
		}
		if !blank && !p.hit(items, folded, i, query) {
			continue
		}
		if start != last {
			last = start
			if it.Group != "" {
				s.keys = append(s.keys, headerKey{it.Group, start})
				s.rows = append(s.rows, row{header: true, title: it.Group, item: -1})
			}
		}
		at := rowItem{len(s.rows), i}
		s.rows = append(s.rows, row{item: i})
		s.keys = append(s.keys, it.Value)
		s.items = append(s.items, at)
		if !it.Disabled {
			s.enabled = append(s.enabled, at)
		}
	}
	return s
}

// follow is where the highlight goes as the rows change: to value's item
// while it is shown and enabled, else to the first enabled item.
func follow(s *shown, items []Entry, value string) int {
	for _, e := range s.enabled {
		if items[e.item].Value == value {
			return e.item
		}
	}
	if len(s.enabled) > 0 {
		return s.enabled[0].item
	}
	return -1
}

// Highlighted returns the highlighted item's index in the items, -1
// none, tracked.
func (p *Popup) Highlighted() int { return p.highlight.Get() }

// setHighlight highlights item; by a key it is revealed and screen readers
// hear of it.
func (p *Popup) setHighlight(item int, keyboard bool) {
	p.byKeys.Set(keyboard && item >= 0)
	p.highlighted = nil
	items := p.items.GetUntracked()
	if item >= 0 && item < len(items) {
		v := items[item].Value
		p.highlighted = &v
	} else {
		item = -1
	}
	if was := p.highlight.GetUntracked(); was != item {
		p.cx.Batch(func() {
			if was >= 0 {
				p.lits[was%lit].Set(-1)
			}
			if item >= 0 {
				p.lits[item%lit].Set(item)
			}
			p.highlight.Set(item)
		})
	}
	if keyboard && item >= 0 {
		p.revealItem(item)
		p.tellScreenReader(item)
	}
}

// isHighlighted reports it, tracked: a move wakes only its two rows.
func (p *Popup) isHighlighted(item int) bool { return p.lits[item%lit].Get() == item }

// moveBy moves the highlight by a key.
func (p *Popup) moveBy(by move) {
	n := 0
	if by == movePageUp || by == movePageDown {
		n = p.page()
	}
	if next := p.rows.GetUntracked().step(p.highlight.GetUntracked(), by, n); next >= 0 {
		p.setHighlight(next, true)
	}
}

// page is how many rows a page is: those in view.
func (p *Popup) page() int {
	if p.virt == nil {
		return page
	}
	first, last := p.visible()
	if first < 0 {
		return page
	}
	return max(last+1-first, 1)
}

// visible returns the first and last rows in view, -1 before the list
// reports them.
func (p *Popup) visible() (first, last int) {
	first, last = -1, -1
	p.cx.Untrack(func() { first, last = p.virt.Visible() })
	return first, last
}

// revealItem brings item's row into view.
func (p *Popup) revealItem(item int) {
	r := p.rows.GetUntracked().rowOf(item)
	switch {
	case r < 0:
	case p.virt == nil:
		p.reveal = r
	default:
		first, _ := p.visible()
		if first < 0 {
			p.reveal = r
			return
		}
		p.scrollTo(r)
	}
}

// scrollTo scrolls row r into view, with its section's header when it is
// the first of its section.
func (p *Popup) scrollTo(r int) {
	first, _ := p.visible()
	if rows := p.rows.GetUntracked().rows; r > 0 && r <= first && rows[r-1].header {
		p.virt.ScrollToIndex(r-1, core.ScrollAlignStart, false)
		return
	}
	p.virt.ScrollToIndex(r, core.ScrollAlignNearest, false)
}

// viewable hears which rows are in view: a row waiting to be revealed is.
func (p *Popup) viewable(v core.ViewableItems) {
	if len(v.Viewable) == 0 || p.virt == nil {
		return
	}
	if r := p.reveal; r >= 0 {
		p.reveal = -1
		p.cx.Post(func() {
			if p.virt != nil {
				p.scrollTo(r)
			}
		})
	}
}

// tellScreenReader moves its focus to item's row or, while a query is
// typed, announces the title, so the field keeps the focus.
func (p *Popup) tellScreenReader(item int) {
	if !core.Untracked(p.cx, p.cx.Env().ScreenReader) {
		return
	}
	if core.Untracked(p.cx, p.Searchable) {
		behavior.Announce(p.cx, p.items.GetUntracked()[item].Title, behavior.Polite)
		return
	}
	p.a11y.Set(item)
}

// hovered is the pointer moving over item's row, to at: it is highlighted
// unless the pointer is where it was, a row scrolled under a still pointer.
func (p *Popup) hovered(item int, at core.Point) {
	if p.pointer != nil && *p.pointer == at {
		return
	}
	p.pointer = &at
	items := p.items.GetUntracked()
	if item < len(items) && !items[item].Disabled && p.highlight.GetUntracked() != item {
		p.setHighlight(item, false)
	}
}

// dragged is a drag from the trigger moving over item's row, to at: it is
// highlighted, and a release chooses it.
func (p *Popup) dragged(item int, at core.Point) {
	p.pointer = nil
	p.hovered(item, at)
	p.drag.over = -1
	if p.highlight.GetUntracked() == item {
		p.drag.over = item
	}
}

// released ends a drag from the trigger: the row it is over is chosen with
// the mouse, none keeping the list open.
func (p *Popup) released() {
	d := p.drag
	p.drag = drag{}
	if d.active && d.over >= 0 {
		agent.WithSource(p.cx, agent.SourceMouse, func() { p.choose(d.over, behavior.ReasonItemPress) })
	}
}

// choose chooses the enabled item at index while the list is open.
func (p *Popup) choose(index int, reason behavior.Reason) {
	items := p.items.GetUntracked()
	if index < 0 || index >= len(items) || items[index].Disabled || p.o.Choose == nil {
		return
	}
	p.kept.Set(false)
	p.o.Choose(index, reason)
}

// Typed is the item letter r leads to among the enabled items shown, with
// what was typed before it, from the item at from (-1 none): the next one
// starting with what was typed. -1 when none does.
func (p *Popup) Typed(r rune, from int) int {
	s, items := p.rows.GetUntracked(), p.items.GetUntracked()
	current := -1
	if at := s.rowOf(from); at >= 0 {
		current = slices.IndexFunc(s.enabled, func(e rowItem) bool { return e.row >= at })
	}
	i, ok := p.ahead.Match(string(r), len(s.enabled), func(i int) string { return items[s.enabled[i].item].Title }, nil, current)
	if !ok {
		return -1
	}
	return s.enabled[i].item
}

// queried follows a new query: the inline completion's item, else the
// first match, is highlighted, and screen readers hear how many items
// match.
func (p *Popup) queried() {
	preferred := -1
	if p.o.InlineComplete {
		preferred = p.completable(p.query())
	}
	switch {
	case preferred >= 0:
		p.setHighlight(preferred, true)
	case p.o.NoFirst:
		p.setHighlight(-1, false)
	default:
		p.setHighlight(p.rows.GetUntracked().step(-1, moveFirst, 0), true)
	}
	if !core.Untracked(p.cx, p.cx.Env().ScreenReader) {
		return
	}
	p.announced++
	at := p.announced
	p.cx.AfterFunc(announceDelay, func() {
		if at == p.announced && p.open {
			behavior.Announce(p.cx, results(len(p.rows.GetUntracked().items)), behavior.Polite)
		}
	})
}

// results says how many items match.
func results(n int) string {
	switch n {
	case 0:
		return "No results"
	case 1:
		return "1 result"
	}
	return fmt.Sprintf("%d results", n)
}

// edited is the user typing query in the Search part.
func (p *Popup) edited(query string) {
	if p.o.OnQueryChange != nil {
		if !primitive.Dispatch(p.cx, behavior.ReasonInputChange, func(d *primitive.Details) {
			p.o.OnQueryChange(query, d)
		}) {
			return
		}
	}
	if p.o.Query != nil {
		return
	}
	p.own.Set(query)
	p.queried()
}

// completable is the first enabled match whose title starts with s, -1
// none.
func (p *Popup) completable(s string) int {
	if s == "" {
		return -1
	}
	fs, folded := text.Fold(s), p.folded.GetUntracked()
	for _, e := range p.rows.GetUntracked().enabled {
		if strings.HasPrefix(folded[e.item], fs) {
			return e.item
		}
	}
	return -1
}

// Completion is the inline completion, tracked: the rest of the
// highlighted item's title after the query, which a key or an edit
// highlighted.
func (p *Popup) Completion() string {
	if !p.o.InlineComplete || p.kept.Get() || !p.byKeys.Get() {
		return ""
	}
	i, q := p.highlight.Get(), p.Query()
	items := p.items.Get()
	if i < 0 || i >= len(items) || q == "" {
		return ""
	}
	title := items[i].Title
	if n, ok := foldedPrefix(title, q); ok && n < len(title) {
		return title[n:]
	}
	return ""
}

// foldedPrefix reports whether s starts with query, letter case aside, and
// how many bytes of s that is.
func foldedPrefix(s, query string) (int, bool) {
	n := 0
	for _, q := range strings.ToLower(query) {
		r, size := utf8.DecodeRuneInString(s[n:])
		if size == 0 || []rune(strings.ToLower(string(r)))[0] != q {
			return 0, false
		}
		n += size
	}
	return n, true
}

// SelectCompletion selects the completion after the query in the focused
// input.
func (p *Popup) SelectCompletion() {
	ref := p.focus()
	if ref == nil {
		return
	}
	at := utf8.RuneCountInString(p.query())
	ref.SetSelection(at, at+utf8.RuneCountInString(core.Untracked(p.cx, p.Completion)))
}

// TakeCompletion reports the query with the completion, and whether there
// is one, keeping it off until the next edit adds text.
func (p *Popup) TakeCompletion() (string, bool) {
	rest := core.Untracked(p.cx, p.Completion)
	if rest == "" {
		return "", false
	}
	return p.query() + rest, true
}

// Edit takes text typed in an input showing the query and its completion:
// it reports false when Backspace took only the completion, which leaves
// the query as it is.
func (p *Popup) Edit(next string) bool {
	q := p.query()
	if rest := core.Untracked(p.cx, p.Completion); rest != "" && len(next) >= len(q) && len(next) < len(q+rest) && strings.HasPrefix(q+rest, next) {
		p.kept.Set(true)
		return false
	}
	p.kept.Set(len(next) < len(q))
	return true
}

// Keys returns what binds the keys of the open list, rendering nothing:
// Up and Down move the highlight around the ends, Home and End to the
// first and last, Page Up and Page Down by a page, Return chooses and,
// without a typed query, Space and letters (typeahead). With a typed query
// they fire while its input edits, Home and End staying the input's.
func (p *Popup) Keys() core.Node {
	return core.Show{When: p.ov.Open, Then: func(*core.Scope) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			searchable := p.Searchable()
			when := core.KeyNotEditing
			if searchable {
				when = core.KeyAlways
			}
			bind := func(k string, when core.KeyWhen, repeat bool, f func()) {
				cx.OnKeyWith(k, core.KeyOptions{When: when, Repeat: repeat}, primitive.KeyHandler(cx, f))
			}
			moves := func(k string, when core.KeyWhen, by move) { bind(k, when, true, func() { p.moveBy(by) }) }
			moves("up", when, movePrevious)
			moves("down", when, moveNext)
			moves("home", core.KeyNotEditing, moveFirst)
			moves("end", core.KeyNotEditing, moveLast)
			moves("pageup", when, movePageUp)
			moves("pagedown", when, movePageDown)
			accept := func() {
				if item := p.highlight.GetUntracked(); item >= 0 {
					p.choose(item, behavior.ReasonKeyboard)
				} else if p.o.None != nil {
					p.o.None()
				}
			}
			bind("enter", when, false, accept)
			if searchable {
				return nil
			}
			bind("space", core.KeyNotEditing, false, accept)
			if p.o.Typeahead {
				for _, r := range "abcdefghijklmnopqrstuvwxyz0123456789" {
					bind(string(r), core.KeyNotEditing, false, func() {
						if item := p.Typed(r, p.highlight.GetUntracked()); item >= 0 {
							p.setHighlight(item, true)
						}
					})
				}
			}
			return nil
		})
	}}
}

// Measure returns v reporting its width as the popup's anchor's, while it
// is the anchor.
func (p *Popup) Measure(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	v.OnLayout = primitive.Chain(func(b core.Bounds) {
		if p.anchor == ref {
			p.width.Set(b.Size.Width)
		}
	}, v.OnLayout)
	return v
}

// Anchor makes v, Measure binds, the view the popup lines up with: the
// component's root view until a trigger takes over.
func (p *Popup) Anchor(v core.View) core.View {
	v = p.Measure(v)
	p.anchor = v.Ref
	if b, ok := v.Ref.Bounds(); ok {
		p.width.Set(b.Size.Width)
	}
	if !p.ov.Mount(v.Ref) {
		p.ov.Anchor(v)
	}
	return p.ov.Dismiss().BindTrigger(v)
}

// Trigger binds v as the button that opens and closes the list, the view
// the popup lines up with: on a desktop a press opens it as the button goes
// down, so a drag onto a row and a release there chooses it.
func (p *Popup) Trigger(cx *core.Scope, v core.View) core.View {
	v = p.Measure(v)
	p.anchor = v.Ref
	v = p.ov.Anchor(v)
	desktop := core.Untracked(cx, cx.Env().Desktop)
	v.OnMouseDown = primitive.Chain(func(e core.MouseButtonEvent) {
		p.downOpened = false
		if !desktop || e.Button != core.MouseButtonLeft || p.ov.Peek() {
			return
		}
		if p.SetOpen(true, behavior.ReasonTriggerPress, OpenByPress) {
			p.downOpened = true
			p.drag = drag{active: true, over: -1}
		}
	}, v.OnMouseDown)
	v.OnMouseUp = primitive.Chain(func(core.MouseButtonEvent) { p.released() }, v.OnMouseUp)
	v.OnPress = primitive.Chain(func(e core.PressEvent) {
		if p.downOpened && !e.Keyboard {
			p.downOpened = false
			return
		}
		p.downOpened = false
		p.SetOpen(!p.ov.Peek(), behavior.ReasonTriggerPress, OpenByPress)
	}, v.OnPress)
	return v
}

// Toggle opens or closes the list for a press of a button beside the
// input, as an autocomplete's Trigger.
func (p *Popup) Toggle() { p.SetOpen(!p.ov.Peek(), behavior.ReasonTriggerPress, OpenByPress) }

// AddRef counts ref, a view outside the popup such as a clear button, as
// inside it, so a press on it is no press outside.
func (p *Popup) AddRef(ref *core.Ref) { p.ov.Dismiss().Layer().AddRef(ref) }

// loading reports whether the items load, tracked.
func (p *Popup) loading() bool { return p.o.Loading != nil && p.o.Loading() }

// failed is why the items failed to load, "" when they did not, tracked.
func (p *Popup) failed() string {
	if p.o.Error == nil {
		return ""
	}
	if err := p.o.Error(); err != nil {
		return err.Error()
	}
	return ""
}

// busy reports whether the items load or failed, tracked.
func (p *Popup) busy() bool { return p.loading() || p.failed() != "" }

// empty reports whether no row shows, tracked.
func (p *Popup) empty() bool { return len(p.rows.Get().rows) == 0 }

// Count is the number of items the query shows, tracked.
func (p *Popup) Count() int { return len(p.rows.Get().items) }

// Busy reports whether the items load, for agents, tracked.
func (p *Popup) Busy() bool { return p.loading() }

// Failure is why the items failed, "" when they did not, tracked.
func (p *Popup) Failure() string { return p.failed() }
