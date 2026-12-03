package behavior

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/value/text"
)

// ListItem is an entry of a Listbox: an option, or with Separator a
// divider between options.
type ListItem[K comparable] struct {
	// Key identifies the option; keys are unique among a list's options.
	Key K
	// Label is what the option shows, the filter matches and typeahead
	// finds.
	Label string
	// Keywords are more words the filter matches the option by.
	Keywords []string
	// Disabled options are never highlighted or selected, and the keys
	// skip them unless ListboxOptions.FocusableWhenDisabled.
	Disabled bool
	// Group is the heading of the group the option is in; options next
	// to one another with the same Group form one group, which shows a
	// ListRowGroup row above its first option that matches.
	Group string
	// Separator makes the entry a divider instead of an option: it shows
	// between options that match, never first, last or twice in a row.
	Separator bool
}

// ListRowKind is what a ListRow shows.
type ListRowKind uint8

const (
	ListRowOption ListRowKind = iota
	ListRowGroup
	ListRowSeparator
)

// ListRow is a row a filtered list shows: an option, a group's heading
// or a separator, in the order they render.
type ListRow[K comparable] struct {
	Kind ListRowKind
	// Key is the option's or the separator's.
	Key K
	// Item is the entry's index in the items; a group row's is its first
	// option's.
	Item int
	// Label is the option's label, or the group's heading.
	Label string
	// Group is the group an option is in.
	Group    string
	Disabled bool
	// Matches are the parts of Label the query matched, to highlight with
	// value/text's MatchSegments; nil without a query.
	Matches []text.Range
	// Score is how well the option matched, 1 without a query.
	Score float64
}

type listRowID[K comparable] struct {
	kind  ListRowKind
	key   K
	label string
	item  int
}

// ID returns the row's identity among the rows, a comparable value to key
// them by in a Virtualizer or core.Each: an option's key, a group's
// heading and place, a separator's key.
func (r ListRow[K]) ID() any {
	switch r.Kind {
	case ListRowOption:
		return listRowID[K]{kind: r.Kind, key: r.Key}
	case ListRowGroup:
		return listRowID[K]{kind: r.Kind, label: r.Label, item: r.Item}
	}
	return listRowID[K]{kind: r.Kind, key: r.Key, item: r.Item}
}

// ListRows filters items by query as a Listbox does: case- and
// diacritic-insensitively, each word of the query matching the label or a
// keyword in mode; score, when set, ranks options instead (FilterFuzzy
// without one ranks with value/text's FuzzyScore), keeping those above 0,
// best first within their groups and the groups by their best option,
// without separators. Groups with no option left and separators with no
// option on one side are dropped. A blank query keeps every entry.
func ListRows[K comparable](items []ListItem[K], query string, mode FilterMode, score func(query, label string) float64) []ListRow[K] {
	query = strings.TrimSpace(query)
	if score == nil && mode == FilterFuzzy {
		score = text.FuzzyScore
	}
	blank := strings.TrimSpace(FoldText(query)) == ""
	type match struct {
		i     int
		score float64
	}
	matched := make([]match, 0, len(items))
	for i, it := range items {
		if it.Separator {
			continue
		}
		switch {
		case blank:
			matched = append(matched, match{i, 1})
		case score != nil:
			best := score(query, it.Label)
			for _, k := range it.Keywords {
				best = max(best, score(query, k))
			}
			if best > 0 {
				matched = append(matched, match{i, best})
			}
		case matchesAll(strings.Fields(FoldText(query)), i,
			func(i int) string { return items[i].Label },
			func(i int) []string { return items[i].Keywords }, mode):
			matched = append(matched, match{i, 1})
		}
	}
	option := func(m match) ListRow[K] {
		it := items[m.i]
		r := ListRow[K]{Kind: ListRowOption, Key: it.Key, Item: m.i, Label: it.Label, Group: it.Group, Disabled: it.Disabled, Score: m.score}
		if !blank {
			r.Matches = text.MatchRanges(query, it.Label, textMode(mode))
		}
		return r
	}
	var out []ListRow[K]
	if score != nil && !blank {
		// Rank: groups by their best option, options by score.
		type group struct {
			name  string
			best  float64
			first int
			ms    []match
		}
		var groups []*group
		byName := map[string]*group{}
		for _, m := range matched {
			name := items[m.i].Group
			g := byName[name]
			if g == nil {
				g = &group{name: name, first: m.i}
				byName[name] = g
				groups = append(groups, g)
			}
			g.best = max(g.best, m.score)
			g.ms = append(g.ms, m)
		}
		slices.SortStableFunc(groups, func(a, b *group) int { return cmp.Compare(b.best, a.best) })
		for _, g := range groups {
			slices.SortStableFunc(g.ms, func(a, b match) int { return cmp.Compare(b.score, a.score) })
			if g.name != "" {
				out = append(out, ListRow[K]{Kind: ListRowGroup, Item: g.ms[0].i, Label: g.name})
			}
			for _, m := range g.ms {
				out = append(out, option(m))
			}
		}
		return out
	}
	keep := make(map[int]float64, len(matched))
	for _, m := range matched {
		keep[m.i] = m.score
	}
	var sep *ListRow[K]
	lastGroup, any := "", false
	for i, it := range items {
		if it.Separator {
			if any && sep == nil {
				sep = &ListRow[K]{Kind: ListRowSeparator, Key: it.Key, Item: i}
			}
			continue
		}
		s, ok := keep[i]
		if !ok {
			continue
		}
		if sep != nil {
			out = append(out, *sep)
			sep = nil
		}
		if it.Group != "" && (!any || it.Group != lastGroup) {
			out = append(out, ListRow[K]{Kind: ListRowGroup, Item: i, Label: it.Group})
		}
		out = append(out, option(match{i, s}))
		lastGroup, any = it.Group, true
	}
	return out
}

// ListFocus is where a Listbox keeps the keyboard focus.
type ListFocus uint8

const (
	// ListFocusReal moves the focus to the highlighted option: the
	// options are one Tab stop, as a listbox's.
	ListFocusReal ListFocus = iota
	// ListFocusVirtual keeps the focus on the host, an input or the list
	// itself, and marks the highlighted option instead (active
	// descendant), as a combobox or a command palette does.
	ListFocusVirtual
)

// ListboxOptions configures a Listbox.
type ListboxOptions[K comparable] struct {
	// Items returns the entries in order. It is read in a reactive
	// computation, so items in signals refilter as they change.
	Items func() []ListItem[K]
	// Focus is real (default) or virtual.
	Focus ListFocus
	// Query returns the filter's text; nil or blank keeps every option.
	Query func() string
	// Mode is how a query word matches: contains (default), word start or
	// fuzzy.
	Mode FilterMode
	// Score, when set, ranks the options for a query: those above 0 stay,
	// best first. It gets the query and a label or keyword as they are;
	// value/text's FuzzyScore ignores case and accents.
	Score func(query, label string) float64
	// Loop wraps the arrow keys from the last option to the first.
	Loop bool
	// Horizontal moves the highlight with Left and Right, mirrored in
	// right-to-left layouts, in place of Up and Down, as a row of options.
	Horizontal bool
	// Highlighted makes the highlight controlled: it returns the
	// highlighted key and whether there is one, and OnHighlight must
	// store what it reports.
	Highlighted func() (K, bool)
	// DefaultHighlighted is the key highlighted first when Highlighted is
	// nil.
	DefaultHighlighted *K
	// AutoHighlight keeps an option highlighted while any shows: the
	// first one when the query changes, the highlighted option goes, or
	// none is.
	AutoHighlight bool
	// OnHighlight runs as the highlight moves, with the key and its index
	// in Rows (what Virtualizer.ScrollToIndex takes); a cleared highlight
	// reports the zero key and -1. Reason says why.
	OnHighlight func(key K, index int)
	// OnSelect runs as the user picks an option: a press on it, Enter in
	// virtual focus, or Enter and Space on a focused option, which press
	// it. Disabled options are never picked.
	OnSelect func(key K, reason Reason)
	// OnEnd runs as the keys highlight the last option, once per number of
	// rows: the moment to load more.
	OnEnd func()
	// Reveal brings row index into view before it is highlighted, as a
	// Virtualizer's ScrollToIndex does for a row it may not render; nil
	// reveals a rendered option with core.Ref.Reveal.
	Reveal func(index int)
	// Visible returns the first and last rows in view, as a Virtualizer's
	// Visible: while the Tab stop is scrolled out of them, the first
	// enabled option in view takes it, so Tab enters where the list
	// shows. -1 for first leaves the stop as it is. Tracked.
	Visible func() (first, last int)
	// PageSize is how many options Page Up and Page Down move; 10 when 0.
	PageSize int
	// FocusableWhenDisabled lets the keys reach disabled options, which
	// still cannot be selected.
	FocusableWhenDisabled bool
	// Announce says the label of an option the keys highlight in virtual
	// focus, where the focus does not move to it.
	Announce bool
	// TypeaheadTimeout is how long typed letters build one prefix in real
	// focus; a second when 0.
	TypeaheadTimeout time.Duration
	// KeyHandler, when set, wraps the handler of each key Keys binds, as
	// primitive.KeyHandler does so the changes it makes report the
	// keyboard as their source.
	KeyHandler func(cx *core.Scope, fn func()) func()
}

type listHighlight[K comparable] struct {
	key K
	ok  bool
}

// Listbox is the behavior of a list of options a person moves through
// and picks from: the filtered rows with their groups and separators, a
// highlight the arrow keys, Home, End, Page Up and Page Down move (with
// Loop wrapping), typeahead, hovering and pressing, and the focus, on the
// highlighted option itself or kept on a host input with the option
// marked. It renders nothing: bind each option's view with Item, the host
// with Host or HostInput in virtual focus, and place Keys in the tree.
// Options may be virtualized: the keys move through every row, and an
// option not rendered takes the focus as it renders.
type Listbox[K comparable] struct {
	cx   *core.Scope
	opts ListboxOptions[K]
	rows *core.Memo[[]ListRow[K]]
	own  *core.Signal[listHighlight[K]]
	// reason is why the highlight last moved.
	reason *core.Signal[Reason]
	// focus is the option holding the keyboard focus in real focus.
	focus *core.Signal[listHighlight[K]]
	host  *core.Signal[bool]
	// mounts are the refs of the rendered views of each option.
	mounts  map[K][]*core.Ref
	pending listHighlight[K]
	from    *core.Ref
	endAt   int
	ta      *Typeahead
}

// NewListbox creates a Listbox owned by cx.
func NewListbox[K comparable](cx *core.Scope, opts ListboxOptions[K]) *Listbox[K] {
	if opts.PageSize <= 0 {
		opts.PageSize = 10
	}
	l := &Listbox[K]{
		cx:     cx,
		opts:   opts,
		own:    core.NewSignalFunc(cx, listHighlight[K]{}, func(a, b listHighlight[K]) bool { return a == b }),
		reason: core.NewSignal(cx, Reason(0)),
		focus:  core.NewSignalFunc(cx, listHighlight[K]{}, func(a, b listHighlight[K]) bool { return a == b }),
		host:   core.NewSignal(cx, false),
		mounts: map[K][]*core.Ref{},
		endAt:  -1,
		ta:     NewTypeahead(cx, TypeaheadOptions{Timeout: opts.TypeaheadTimeout}),
	}
	if opts.DefaultHighlighted != nil {
		l.own.Set(listHighlight[K]{key: *opts.DefaultHighlighted, ok: true})
	}
	l.rows = core.NewMemoFunc(cx, func() []ListRow[K] {
		var items []ListItem[K]
		if opts.Items != nil {
			items = opts.Items()
		}
		return ListRows(items, l.query(), opts.Mode, opts.Score)
	}, func(a, b []ListRow[K]) bool {
		return slices.EqualFunc(a, b, func(x, y ListRow[K]) bool {
			return x.Kind == y.Kind && x.Key == y.Key && x.Item == y.Item && x.Label == y.Label &&
				x.Group == y.Group && x.Disabled == y.Disabled && slices.Equal(x.Matches, y.Matches)
		})
	})
	lastQuery, first := "", true
	cx.Effect(func() {
		rows := l.rows.Get()
		query := strings.TrimSpace(l.query())
		cx.Untrack(func() {
			changed := !first && query != lastQuery
			first, lastQuery = false, query
			nav := l.navigable(rows)
			cur, ok := l.Highlighted()
			shows := ok && slices.ContainsFunc(nav, func(r ListRow[K]) bool { return r.Key == cur })
			switch {
			case opts.AutoHighlight && changed && len(nav) > 0:
				l.set(l.firstEnabled(nav), true, ReasonInputChange)
			case shows:
			case opts.AutoHighlight && len(nav) > 0:
				l.set(l.firstEnabled(nav), true, ReasonProgrammatic)
			case ok:
				var zero K
				l.set(zero, false, ReasonProgrammatic)
			}
		})
	})
	return l
}

func (l *Listbox[K]) query() string {
	if l.opts.Query == nil {
		return ""
	}
	return l.opts.Query()
}

func (l *Listbox[K]) virtual() bool { return l.opts.Focus == ListFocusVirtual }

// Rows returns the rows that show, filtered, grouped and ranked. Tracked.
func (l *Listbox[K]) Rows() []ListRow[K] { return l.rows.Get() }

// Empty reports whether no option shows, the moment to show an empty
// state. Tracked.
func (l *Listbox[K]) Empty() bool {
	return !slices.ContainsFunc(l.rows.Get(), func(r ListRow[K]) bool { return r.Kind == ListRowOption })
}

// Index returns the index in Rows of the option key, or -1. Tracked.
func (l *Listbox[K]) Index(key K) int {
	return slices.IndexFunc(l.rows.Get(), func(r ListRow[K]) bool { return r.Kind == ListRowOption && r.Key == key })
}

// navigable returns the options the keys reach, in order.
func (l *Listbox[K]) navigable(rows []ListRow[K]) []ListRow[K] {
	out := make([]ListRow[K], 0, len(rows))
	for _, r := range rows {
		if r.Kind == ListRowOption && (!r.Disabled || l.opts.FocusableWhenDisabled) {
			out = append(out, r)
		}
	}
	return out
}

// firstEnabled returns the first enabled option of nav, or its first.
func (l *Listbox[K]) firstEnabled(nav []ListRow[K]) K {
	for _, r := range nav {
		if !r.Disabled {
			return r.Key
		}
	}
	return nav[0].Key
}

func (l *Listbox[K]) row(key K) (ListRow[K], int, bool) {
	rows := l.rows.GetUntracked()
	for i, r := range rows {
		if r.Kind == ListRowOption && r.Key == key {
			return r, i, true
		}
	}
	return ListRow[K]{}, -1, false
}

// Highlighted returns the highlighted option and whether there is one.
// Tracked.
func (l *Listbox[K]) Highlighted() (K, bool) {
	if l.opts.Highlighted != nil {
		return l.opts.Highlighted()
	}
	h := l.own.Get()
	return h.key, h.ok
}

func (l *Listbox[K]) current() listHighlight[K] {
	return core.Untracked(l.cx, func() listHighlight[K] {
		k, ok := l.Highlighted()
		return listHighlight[K]{k, ok}
	})
}

// IsHighlighted reports whether key is highlighted. Tracked.
func (l *Listbox[K]) IsHighlighted(key K) bool {
	k, ok := l.Highlighted()
	return ok && k == key
}

// HighlightedIndex returns the highlighted option's index in Rows, or -1.
// Tracked.
func (l *Listbox[K]) HighlightedIndex() int {
	k, ok := l.Highlighted()
	if !ok {
		return -1
	}
	return l.Index(k)
}

// Reason returns why the highlight last moved: ReasonListNavigation for
// the keys, ReasonHover, ReasonItemPress, ReasonFocus, ReasonInputChange
// for a new query, ReasonProgrammatic or what Highlight got. Tracked.
func (l *Listbox[K]) Reason() Reason { return l.reason.Get() }

// set moves the highlight, reporting whether it changed.
func (l *Listbox[K]) set(key K, ok bool, reason Reason) bool {
	cur := l.current()
	if cur.ok == ok && (!ok || cur.key == key) {
		return false
	}
	l.reason.Set(reason)
	if l.opts.Highlighted == nil {
		l.own.Set(listHighlight[K]{key: key, ok: ok})
	}
	index := -1
	r, i, found := l.row(key)
	if ok && found {
		index = i
	}
	if l.opts.OnHighlight != nil {
		l.opts.OnHighlight(key, index)
	}
	if ok && found && l.virtual() && l.opts.Announce && reason == ReasonListNavigation {
		Announce(l.cx, r.Label, Polite)
	}
	return true
}

// Highlight highlights the option key for reason without moving the
// focus, as an app or a test does; it reports false for a key that does
// not show or cannot be highlighted.
func (l *Listbox[K]) Highlight(key K, reason Reason) bool {
	r, _, ok := l.row(key)
	if !ok || r.Disabled && !l.opts.FocusableWhenDisabled {
		return false
	}
	l.set(key, true, reason)
	return true
}

// ClearHighlight leaves no option highlighted.
func (l *Listbox[K]) ClearHighlight(reason Reason) {
	var zero K
	l.set(zero, false, reason)
}

// nav is base.ListNav over rows, the options the keys move through.
func (l *Listbox[K]) nav(rows []ListRow[K]) base.ListNav {
	return base.ListNav{
		Count:                 func() int { return len(rows) },
		Disabled:              func(i int) bool { return rows[i].Disabled },
		FocusableWhenDisabled: l.opts.FocusableWhenDisabled,
		Kind: func(i int) base.ListRowKind {
			switch rows[i].Kind {
			case ListRowGroup:
				return base.ListRowGroup
			case ListRowSeparator:
				return base.ListRowSeparator
			}
			return base.ListRowOption
		},
		Loop:     l.opts.Loop,
		PageSize: l.opts.PageSize,
	}
}

// highlightedRow returns the highlighted option's index in rows, -1 for none.
func (l *Listbox[K]) highlightedRow(rows []ListRow[K]) int {
	cur := l.current()
	if !cur.ok {
		return -1
	}
	return slices.IndexFunc(rows, func(r ListRow[K]) bool { return r.Kind == ListRowOption && r.Key == cur.key })
}

// Move highlights the option step says: the previous or next (wrapping
// with Loop), the first or the last, and in real focus focuses it. It
// reports whether the highlight moved.
func (l *Listbox[K]) Move(step RovingStep) bool {
	rows := l.rows.GetUntracked()
	nav := l.nav(rows)
	from := l.highlightedRow(rows)
	to := -1
	switch step {
	case StepFirst:
		to = nav.First()
	case StepLast:
		to = nav.Last()
	case StepNext:
		to = nav.Step(from, 1)
	case StepPrevious:
		if from < 0 {
			to = nav.Last()
		} else {
			to = nav.Step(from, -1)
		}
	}
	return l.moveTo(rows, nav, to)
}

// MovePage highlights the option PageSize options down (pages > 0) or
// up, stopping at the ends.
func (l *Listbox[K]) MovePage(pages int) bool {
	if pages == 0 {
		return false
	}
	rows := l.rows.GetUntracked()
	nav := l.nav(rows)
	from := l.highlightedRow(rows)
	if from < 0 {
		from = nav.First()
		if pages < 0 {
			from = nav.Last()
		}
	}
	dir := 1
	if pages < 0 {
		dir, pages = -1, -pages
	}
	to := from
	for range pages {
		to = nav.Page(to, dir)
	}
	return l.moveTo(rows, nav, to)
}

// moveTo highlights row to from the keys, reveals and focuses it.
func (l *Listbox[K]) moveTo(rows []ListRow[K], nav base.ListNav, to int) bool {
	if to < 0 || to >= len(rows) {
		return false
	}
	key := rows[to].Key
	focused := core.Untracked(l.cx, l.focus.Get)
	moved := l.set(key, true, ReasonListNavigation)
	if !moved && (l.virtual() || focused.ok && focused.key == key) {
		return false
	}
	l.reveal(key, to)
	if !l.virtual() {
		l.focusOption(key)
	}
	if to == nav.Last() && l.opts.OnEnd != nil {
		if n := len(rows); n != l.endAt {
			l.endAt = n
			l.opts.OnEnd()
		}
	}
	return true
}

func (l *Listbox[K]) reveal(key K, index int) {
	if l.opts.Reveal != nil {
		l.opts.Reveal(index)
		return
	}
	if ref := l.ref(key); ref != nil {
		ref.Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest})
	}
}

// ref returns the last rendered view of key, or nil.
func (l *Listbox[K]) ref(key K) *core.Ref {
	if refs := l.mounts[key]; len(refs) > 0 {
		return refs[len(refs)-1]
	}
	return nil
}

// focusOption focuses the option key, or the view it renders next.
func (l *Listbox[K]) focusOption(key K) {
	if ref := l.ref(key); ref != nil {
		l.pending = listHighlight[K]{}
		l.focusRef(key, ref)
		return
	}
	l.await(key, core.FocusedRef(l.cx))
}

// focusRef focuses ref, a view of option key, making the option the stop
// first so it can take the focus.
func (l *Listbox[K]) focusRef(key K, ref *core.Ref) {
	l.focus.Set(listHighlight[K]{key: key, ok: true})
	ref.Focus()
}

func (l *Listbox[K]) await(key K, from *core.Ref) {
	p := listHighlight[K]{key: key, ok: true}
	l.pending, l.from = p, from
	l.cx.AfterFunc(pendingFocusWait, func() {
		if l.pending == p {
			l.pending, l.from = listHighlight[K]{}, nil
		}
	})
}

// Focus highlights the option key and, in real focus, moves the keyboard
// focus to it, revealing it first, as a typeahead match or an app
// restoring the focus does; an option not rendered yet takes it as it
// renders. It reports false for a key that does not show or cannot be
// highlighted.
func (l *Listbox[K]) Focus(key K) bool {
	if !l.Highlight(key, ReasonImperative) {
		return false
	}
	_, index, _ := l.row(key)
	l.reveal(key, index)
	if !l.virtual() {
		l.focusOption(key)
	}
	return true
}

// Select picks the highlighted option for reason, as Enter does in virtual
// focus; it reports false when none is highlighted or it is disabled.
func (l *Listbox[K]) Select(reason Reason) bool {
	cur := l.current()
	if !cur.ok {
		return false
	}
	return l.pick(cur.key, reason)
}

func (l *Listbox[K]) pick(key K, reason Reason) bool {
	r, _, ok := l.row(key)
	if !ok || r.Disabled {
		return false
	}
	if l.opts.OnSelect != nil {
		l.opts.OnSelect(key, reason)
	}
	return true
}

// stop returns the option that is the Tab stop in real focus: the focused
// one, the highlighted one, or the first enabled. Tracked.
func (l *Listbox[K]) stop() (K, bool) {
	if f := l.focus.Get(); f.ok {
		return f.key, true
	}
	nav := l.navigable(l.rows.Get())
	if len(nav) == 0 {
		var zero K
		return zero, false
	}
	stop := l.firstEnabled(nav)
	if k, ok := l.Highlighted(); ok && slices.ContainsFunc(nav, func(r ListRow[K]) bool { return r.Key == k }) {
		stop = k
	}
	if l.opts.Visible == nil {
		return stop, true
	}
	first, last := l.opts.Visible()
	if first < 0 {
		return stop, true
	}
	rows := l.rows.Get()
	if i := l.Index(stop); i >= first && i <= last {
		return stop, true
	}
	for i := max(first, 0); i <= last && i < len(rows); i++ {
		if r := rows[i]; r.Kind == ListRowOption && !r.Disabled {
			return r.Key, true
		}
	}
	return stop, true
}

// StopIndex returns the index in Rows of the option the keyboard enters
// on: the Tab stop in real focus, the highlighted option in virtual
// focus; -1 for none. Pass it to Virtualizer's Keep so the stop renders
// while it is scrolled away. Tracked.
func (l *Listbox[K]) StopIndex() int {
	if l.virtual() {
		return l.HighlightedIndex()
	}
	k, ok := l.stop()
	if !ok {
		return -1
	}
	return l.Index(k)
}

// Focused reports whether the keyboard is in the list: on an option in
// real focus, on the host in virtual focus. Tracked.
func (l *Listbox[K]) Focused() bool {
	if l.virtual() {
		return l.host.Get()
	}
	return l.focus.Get().ok
}

// Item binds v as the view of option key for cx's lifetime: its role,
// highlighted and disabled states (the "highlighted" data state, and
// Focused in virtual focus), presses that pick it, hovering that
// highlights it in virtual focus, and in real focus the Tab stop,
// the focus and typeahead. One option may render in several views, as a
// Virtualizer's kept row: the focus follows from one to the next.
func (l *Listbox[K]) Item(cx *core.Scope, v core.View, key K) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	l.mounts[key] = append(l.mounts[key], ref)
	if l.pending.ok && l.pending.key == key {
		from := l.from
		l.pending, l.from = listHighlight[K]{}, nil
		cx.Post(func() {
			if slices.Contains(l.mounts[key], ref) && focusStayed(l.cx, from) {
				l.focusRef(key, ref)
			}
		})
	}
	cx.Cleanup(func() {
		held := ref.HoldsFocus()
		l.mounts[key] = slices.DeleteFunc(l.mounts[key], func(r *core.Ref) bool { return r == ref })
		if len(l.mounts[key]) == 0 {
			delete(l.mounts, key)
		}
		if l.virtual() {
			return
		}
		// The focused view went, as a kept row back in the list: focus the
		// option's other view, now or as it renders. The focus may still be
		// on its way to the view that went.
		f := l.focus.GetUntracked()
		if other := l.ref(key); other != nil && (held || f.ok && f.key == key) {
			l.cx.Post(func() {
				f := l.focus.GetUntracked()
				if (focusStayed(l.cx, nil) || f.ok && f.key == key) && slices.Contains(l.mounts[key], other) {
					l.focusRef(key, other)
				}
			})
			return
		}
		if held {
			l.await(key, nil)
		}
	})

	data := func() (ListRow[K], bool) {
		r, _, ok := l.row(key)
		return r, ok
	}
	disabled := func() bool {
		l.rows.Get()
		r, ok := data()
		return ok && r.Disabled
	}
	highlighted := func() bool { return l.IsHighlighted(key) }
	if v.Role == core.RoleNone {
		v.Role = core.RoleOption
	}
	if v.SelectionItem == nil {
		v.SelectionItem = func() bool { return true }
	}
	userDisabled := v.Disabled
	isDisabled := func() bool { return disabled() || userDisabled != nil && userDisabled() }
	if !l.opts.FocusableWhenDisabled {
		v.Disabled = isDisabled
	}
	partStates := v.PartStates
	v.PartStates = func() core.PartStates {
		var s core.PartStates
		if partStates != nil {
			s = partStates()
		}
		if highlighted() {
			s.Data = append(slices.Clip(s.Data), "highlighted")
			if l.virtual() {
				s.Focused = true
			}
		}
		if l.opts.FocusableWhenDisabled && isDisabled() {
			s.Disabled = true
		}
		return s
	}
	onPress := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if onPress != nil {
			onPress(ev)
		}
		if core.Untracked(cx, isDisabled) {
			return
		}
		l.set(key, true, ReasonItemPress)
		l.pick(key, ReasonItemPress)
	}
	if l.virtual() {
		v.NoFocus = true
		hover := func() {
			if !core.Untracked(cx, isDisabled) {
				l.set(key, true, ReasonHover)
			}
		}
		onEnter, onMove := v.OnMouseEnter, v.OnMouseMove
		v.OnMouseEnter = func(ev core.MouseEvent) {
			if onEnter != nil {
				onEnter(ev)
			}
			hover()
		}
		v.OnMouseMove = func(ev core.MouseEvent) {
			if onMove != nil {
				onMove(ev)
			}
			hover()
		}
		return v
	}
	v.Focusable = func() bool {
		k, ok := l.stop()
		return ok && k == key
	}
	onFocus, onBlur, onKey := v.OnFocus, v.OnBlur, v.OnKeyDown
	v.OnFocus = func() {
		l.focus.Set(listHighlight[K]{key: key, ok: true})
		l.set(key, true, ReasonFocus)
		if onFocus != nil {
			onFocus()
		}
	}
	v.OnBlur = func() {
		if f := l.focus.GetUntracked(); f.ok && f.key == key {
			l.focus.Set(listHighlight[K]{})
		}
		if onBlur != nil {
			onBlur()
		}
	}
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if onKey != nil && onKey(ev) {
			return true
		}
		return l.Typeahead(ev)
	}
	return v
}

// Typeahead moves the highlight, and in real focus the focus, to the next
// option whose label starts with the letters typed so far, as a key on a
// focused option or a list host does; it reports whether ev was a
// typeahead key that found one. Bind it to the OnKeyDown of a host that
// is not an input.
func (l *Listbox[K]) Typeahead(ev core.KeyEvent) bool {
	ch, ok := IsTypeaheadKey(ev)
	if !ok {
		return false
	}
	nav := l.navigable(l.rows.GetUntracked())
	current := -1
	if cur := l.current(); cur.ok {
		current = slices.IndexFunc(nav, func(r ListRow[K]) bool { return r.Key == cur.key })
	}
	i, found := l.ta.Match(ch, len(nav), func(i int) string { return nav[i].Label },
		func(i int) bool { return nav[i].Disabled }, current)
	if found {
		rows := l.rows.GetUntracked()
		_, to, _ := l.row(nav[i].Key)
		l.moveTo(rows, l.nav(rows), to)
	}
	return found
}

// Host binds v as the view keeping the focus in virtual focus, the list
// itself: the keys and typeahead work while it is focused.
func (l *Listbox[K]) Host(cx *core.Scope, v core.View) core.View {
	onFocus, onBlur, onKey := v.OnFocus, v.OnBlur, v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if onKey != nil && onKey(ev) {
			return true
		}
		return l.Typeahead(ev)
	}
	v.OnFocus = func() {
		l.host.Set(true)
		if onFocus != nil {
			onFocus()
		}
	}
	v.OnBlur = func() {
		l.host.Set(false)
		if onBlur != nil {
			onBlur()
		}
	}
	return v
}

// HostInput binds in as the input keeping the focus in virtual focus, as
// a combobox's: the arrows, Page Up, Page Down and Enter work while it is
// focused, and Home and End stay the caret's.
func (l *Listbox[K]) HostInput(cx *core.Scope, in core.Input) core.Input {
	onFocus, onBlur := in.OnFocus, in.OnBlur
	in.OnFocus = func() {
		l.host.Set(true)
		if onFocus != nil {
			onFocus()
		}
	}
	in.OnBlur = func() {
		l.host.Set(false)
		if onBlur != nil {
			onBlur()
		}
	}
	return in
}

// Keys returns a node binding the navigation keys while the keyboard is in
// the list: Up and Down (Left and Right when Horizontal), Home, End, Page
// Up and Page Down, and in virtual focus Enter, which picks the
// highlighted option.
func (l *Listbox[K]) Keys() core.Node {
	return core.Show{
		When: l.Focused,
		Then: func(cx *core.Scope) core.Node {
			move := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
			edge := core.KeyOptions{When: core.KeyNotEditing}
			bind := func(key string, opts core.KeyOptions, fn func()) {
				if l.opts.KeyHandler != nil {
					fn = l.opts.KeyHandler(cx, fn)
				}
				cx.OnKeyWith(key, opts, fn)
			}
			if l.virtual() {
				move.When = core.KeyAlways
				bind("enter", core.KeyOptions{When: core.KeyAlways}, func() { l.Select(ReasonSelect) })
			}
			if l.opts.Horizontal {
				rtl := cx.Env().RTL
				bind("left", move, func() {
					if core.Untracked(cx, rtl) {
						l.Move(StepNext)
					} else {
						l.Move(StepPrevious)
					}
				})
				bind("right", move, func() {
					if core.Untracked(cx, rtl) {
						l.Move(StepPrevious)
					} else {
						l.Move(StepNext)
					}
				})
			} else {
				bind("up", move, func() { l.Move(StepPrevious) })
				bind("down", move, func() { l.Move(StepNext) })
			}
			bind("pageup", move, func() { l.MovePage(-1) })
			bind("pagedown", move, func() { l.MovePage(1) })
			bind("home", edge, func() { l.Move(StepFirst) })
			bind("end", edge, func() { l.Move(StepLast) })
			return nil
		},
	}
}
