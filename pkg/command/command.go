// Package command is a headless command palette: a search Input over an
// always-open List of Items, optionally in Groups and on Pages, that the
// query filters by label and keywords. Focus stays in the input while Up,
// Down, Home and End move a highlighted item, and Enter or a press runs it.
//
//	command.Root{View: core.View{Label: "Commands", Children: []core.Node{
//		command.Input{View: core.Input{Placeholder: "Type a command"}},
//		command.List{View: core.View{Children: []core.Node{
//			command.Empty{View: core.View{Children: text("No results")}},
//			command.Page{View: core.View{Children: []core.Node{
//				command.Group{View: core.View{Label: "File", Children: []core.Node{
//					core.Text{Content: "File"},
//					command.Item{OnSelect: newFile, Shortcut: "mod+n", Keywords: []string{"create"}, View: core.View{Label: "New file", ...}},
//					command.Item{Page: "theme", View: core.View{Label: "Change theme…", ...}},
//				}}},
//			}}},
//			command.Page{Value: "theme", View: core.View{Children: []core.Node{
//				command.Item{OnAction: setDark, View: core.View{Label: "Dark", ...}},
//			}}},
//		}}},
//	}}}
//
// The query matches fuzzily by default (letters in order, "nf" finds "New
// file"), case- and diacritic-insensitively; FilterMode picks contains,
// word start or no filtering, and Score a ranking of your own. Items that
// do not match, Groups left with no matching item and Separators with
// nothing to separate stay mounted but hidden; Empty shows while nothing
// matches. Typing highlights the best match unless NoAutoHighlight, the
// arrows wrap unless NoLoop, and disabled items are skipped and never run.
// The number of results is announced as the typing pauses.
//
// An Item with Page opens that Page: the pages opened form a stack (Pages),
// Escape clears the query and then goes back a page, and Backspace in an
// empty query goes back, putting the query typed on that page back.
//
// Running an item runs its OnSelect, which may cancel the rest, then
// Root.OnSelect, then its OnAction (or Root.OnAction): until an action that
// finishes later does, the item is pending, and a failure leaves it in the
// error state. An item's Shortcut runs it while it is mounted, even while
// the query or the page hides it.
//
// Commands may be data too: Root.Items, with groups, separators and nested
// pages, rendered by an Entries part or a VirtualList that renders the rows
// near its viewport. EmptyItems list in place of Items while the first
// page's query is empty, and Loading, Error, OnLoadMore and Status serve
// results that load as the query changes (behavior.AsyncOptions).
//
// Dialog puts a Root in a modal dialog opened by a keyboard shortcut, Mod+K
// by default, which closes after running a command.
//
// Agents see a "command" component whose items are every command, filtered
// out or on another page or not, its "query", highlighted "value" and
// "pages" states, a "run" action taking a command's value, its label or
// "Page > Group > Label", and a "back" action. Inside a Dialog the
// component stays visible while the dialog is closed, so "run" works
// without typing a query or opening the dialog.
package command

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
)

// FilterMode is how a Root's query matches its commands.
type FilterMode uint8

const (
	// FilterFuzzy matches the query's letters in order with gaps between
	// them, across words; data commands rank best first.
	FilterFuzzy FilterMode = iota
	// FilterContains matches each query word anywhere in the label or
	// keywords.
	FilterContains
	// FilterStartsWith matches each query word at the start of a word.
	FilterStartsWith
	// FilterNone keeps every command as it is, as results a server already
	// filtered for the query.
	FilterNone
)

func (m FilterMode) behavior() behavior.FilterMode {
	switch m {
	case FilterContains:
		return behavior.FilterContains
	case FilterStartsWith:
		return behavior.FilterStartsWith
	}
	return behavior.FilterFuzzy
}

// CountAnnounceDelay is how long the number of results has to stay the same
// after the query changed before it is announced.
const CountAnnounceDelay = 500 * time.Millisecond

type entry struct {
	// ref is a markup item's view; nil for a data command.
	ref      *core.Ref
	value    string
	label    func() string
	keywords []string
	disabled func() bool
	// group is a markup item's Group; heading a data command's.
	group   *group
	heading string
	// page is the page the command is on, opens the page it opens.
	page     string
	opens    string
	shortcut string
	onSelect func(string, *primitive.Details)
	onAction primitive.AsyncAction
	// data commands: sep marks a separator, empty one of EmptyItems, src
	// is the Entry.
	data  bool
	sep   bool
	empty bool
	src   Entry
}

type group struct {
	label func() string
}

type root struct {
	cx       *core.Scope
	comp     *primitive.Component
	opts     Root
	disabled func() bool
	query    *primitive.State[string]
	value    *primitive.State[string]
	pages    *primitive.State[[]string]
	// saved[i] is the query typed on the page at depth i, put back as the
	// palette goes back to it.
	saved []string
	// entries are the markup items, version counts their changes.
	entries []*entry
	version *core.Signal[int]
	// tree is every data command and separator, marks the markup items
	// matching the query on the current page with their matched ranges,
	// rows the data rows of the current page.
	tree  *core.Memo[[]*entry]
	marks *core.Memo[map[*entry][]text.Range]
	rows  *core.Memo[[]behavior.ListRow[int]]
	// block is the view of the Entries or VirtualList rendering the data
	// rows, which the keys reach where it is among the markup items.
	block *core.Signal[*core.Ref]
	virt  *core.Signal[*behavior.Virtualizer]
	// dataRefs are the rendered views of data commands.
	dataRefs map[string]*core.Ref
	// pageLabels name the markup Pages for agents.
	pageLabels map[string]func() string
	inputRef   *core.Ref
	focused    *core.Signal[bool]
	acts       map[string]*primitive.Action
	runs       map[string]primitive.AsyncAction
	statuses   int
	loadedAt   int
	dlg        *dialogCtx
}

var rootKey = core.NewKey[*root]("nsgo-ui/command.root", nil)
var groupKey = core.NewKey[*group]("nsgo-ui/command.group", nil)

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("command: " + part + " must be inside a command.Root")
	}
	return r
}

// Root holds the query, the highlighted item, the pages opened and the
// commands, and registers a "command" component with the active
// agent.Bridge. Its View is the element holding the parts, with the
// "loading" data state while Loading reports true; View.Label names the
// palette for agents and its input and list, and View.Disabled disables
// every command.
type Root struct {
	View core.View
	// Value makes the highlighted item's value controlled; OnValueChange
	// must store accepted values. Empty highlights nothing.
	Value func() string
	// DefaultValue is the item highlighted at first when Value is nil; the
	// first enabled match when empty.
	DefaultValue string
	// OnValueChange runs before the highlight moves; Details.Cancel keeps it.
	OnValueChange func(value string, details *primitive.Details)
	// Query makes the search text controlled; OnQueryChange must store
	// accepted text.
	Query func() string
	// DefaultQuery is the initial search text when Query is nil.
	DefaultQuery string
	// OnQueryChange runs before each change of the search text: typing,
	// Escape, opening a page and going back.
	OnQueryChange func(query string, details *primitive.Details)
	// Pages makes the stack of pages opened controlled, from the first
	// opened to the current one; OnPagesChange must store accepted stacks.
	// Empty is the first page.
	Pages func() []string
	// DefaultPages is the initial stack when Pages is nil.
	DefaultPages []string
	// OnPagesChange runs before a page opens or the palette goes back.
	OnPagesChange func(pages []string, details *primitive.Details)
	// FilterMode is how the query matches the commands: fuzzy by default.
	FilterMode FilterMode
	// Score, when set, ranks the commands for the query in place of
	// FilterMode's: those above 0 match, data commands best first.
	Score func(query, label string) float64
	// NoAutoHighlight highlights nothing until the arrows or the pointer
	// do; by default the first command is highlighted, and the best match
	// as the query changes, so Enter runs it.
	NoAutoHighlight bool
	// NoLoop stops the arrows at the first and last commands; by default
	// they wrap around.
	NoLoop bool
	// OnSelect runs for every command run after the item's own OnSelect
	// unless that canceled it; Details.Cancel skips the action.
	OnSelect func(value string, details *primitive.Details)
	// OnAction is the action of the commands without an OnAction of their
	// own, run after OnSelect unless that canceled it. It may finish later:
	// until it does the command is pending, and a Dialog closes once it
	// succeeds.
	OnAction func(value string, details *primitive.Details, done func(err error))
	// PendingAnnouncement is what screen readers are told once a command
	// has been pending for a second; primitive's default when empty.
	PendingAnnouncement string
	// Items, or ItemsFunc when non-nil, are commands declared as data,
	// which an Entries part or a VirtualList renders. Their shortcuts run
	// while the Root is mounted.
	Items     []Entry
	ItemsFunc func() []Entry
	// EmptyItems, or EmptyItemsFunc when non-nil, list in place of Items
	// on the first page while the query is empty, as recent commands.
	EmptyItems     []Entry
	EmptyItemsFunc func() []Entry
	// Loading and Error report the state of results loading for the
	// query, as behavior.AsyncOptions' Loading and Err do: Status shows
	// them, Empty waits while loading and the List is busy.
	Loading func() bool
	Error   func() error
	// OnLoadMore runs as the highlight reaches the last command or a
	// VirtualList scrolls near its end, once per number of commands
	// unless the last load failed: the moment to load the next page.
	OnLoadMore func()
	// CountMessage is what screen readers are told as the number of
	// results settles after the query changed, unless a Status part is
	// mounted; English ("3 results") when nil. NoCountAnnouncement says
	// nothing.
	CountMessage        func(count int) string
	NoCountAnnouncement bool
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	r := &root{
		cx:         cx,
		opts:       c,
		dlg:        dialogKey.Use(cx),
		version:    core.NewSignal(cx, 0),
		inputRef:   new(core.Ref),
		focused:    core.NewSignal(cx, false),
		block:      core.NewSignalFunc[*core.Ref](cx, nil, func(a, b *core.Ref) bool { return a == b }),
		virt:       core.NewSignalFunc[*behavior.Virtualizer](cx, nil, func(a, b *behavior.Virtualizer) bool { return a == b }),
		dataRefs:   map[string]*core.Ref{},
		pageLabels: map[string]func() string{},
		acts:       map[string]*primitive.Action{},
		runs:       map[string]primitive.AsyncAction{},
		loadedAt:   -1,
	}
	spec := primitive.Spec{
		Kind:      "command",
		Label:     c.View.Label,
		LabelFunc: c.View.LabelFunc,
		Ref:       primitive.RefOr(c.View.Ref),
		Disabled:  c.View.Disabled,
	}
	reg := cx
	if r.dlg != nil {
		// Register outside the dialog's content, whose closed Region hides
		// its components, so agents run commands without opening it.
		r.dlg.cx.Run(func() { reg = r.dlg.cx.Child() })
		cx.Cleanup(reg.Dispose)
		spec.Visible = func() bool { return true }
		r.dlg.input = r.inputRef
	}
	reg.Run(func() { r.comp = primitive.New(reg, spec) })
	r.disabled = r.comp.Disabled
	r.query = primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    c.Query,
		Default:  c.DefaultQuery,
		Disabled: r.disabled,
		OnChange: c.OnQueryChange,
	})
	r.value = primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    c.Value,
		Default:  c.DefaultValue,
		OnChange: c.OnValueChange,
	})
	r.pages = primitive.NewStateFunc(cx, primitive.StateOptions[[]string]{
		Value:    c.Pages,
		Default:  slices.Clone(c.DefaultPages),
		Disabled: r.disabled,
		OnChange: c.OnPagesChange,
	}, slices.Equal[[]string])
	r.tree = core.NewMemoFunc(cx, r.flatten, func(a, b []*entry) bool { return false })
	r.marks = core.NewMemoFunc(cx, r.markup, func(a, b map[*entry][]text.Range) bool {
		return maps.EqualFunc(a, b, slices.Equal[[]text.Range])
	})
	r.rows = core.NewMemoFunc(cx, r.dataRows, func(a, b []behavior.ListRow[int]) bool {
		return slices.EqualFunc(a, b, func(x, y behavior.ListRow[int]) bool {
			return x.Kind == y.Kind && x.Key == y.Key && x.Label == y.Label && x.Group == y.Group &&
				x.Disabled == y.Disabled && slices.Equal(x.Matches, y.Matches)
		})
	})
	rootKey.Provide(cx, r)
	r.followList()
	r.announceCount()
	r.resetOnClose()

	primitive.Expose(r.comp, "query", r.query)
	primitive.Expose(r.comp, "value", r.value)
	primitive.Expose(r.comp, "pages", r.pages)
	r.comp.SetItems(r.agentItems)
	r.comp.SetState(r.agentState)
	r.comp.Action("run", func(args []any) (any, error) {
		var e *entry
		if len(args) == 0 {
			e = r.highlighted()
			if e == nil {
				return nil, fmt.Errorf("no command is highlighted")
			}
		} else {
			want, err := primitive.ArgString(args, "run")
			if err != nil {
				return nil, err
			}
			if e, err = r.find(want); err != nil {
				return nil, err
			}
		}
		return r.run(e, behavior.ReasonImperative, true)
	})
	r.comp.Action("back", func([]any) (any, error) {
		if len(r.pages.Peek()) == 0 {
			return nil, fmt.Errorf("the palette is on its first page")
		}
		if !r.pop(behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return r.pages.Peek(), nil
	})

	v := c.View
	v.Ref = r.comp.Ref()
	if c.Loading != nil {
		v.PartStates = mergeData(v.PartStates, func() []string {
			if c.Loading() {
				return []string{"loading"}
			}
			return nil
		})
	}
	v.Children = append(slices.Clip(v.Children), r.keys(), r.dataShortcuts())
	return r.comp.Root(v)
}

// mergeData adds the data states data returns to states.
func mergeData(states func() core.PartStates, data func() []string) func() core.PartStates {
	return func() core.PartStates {
		var s core.PartStates
		if states != nil {
			s = states()
		}
		s.Data = append(slices.Clip(s.Data), data()...)
		return s
	}
}

// add enrolls markup item e until cx is cleaned up.
func (r *root) add(cx *core.Scope, e *entry) {
	r.entries = append(r.entries, e)
	r.bump()
	cx.Cleanup(func() {
		r.entries = slices.DeleteFunc(r.entries, func(x *entry) bool { return x == e })
		r.bump()
	})
}

func (r *root) bump() {
	if !r.cx.Disposed() {
		r.cx.Untrack(func() { r.version.Update(func(n int) int { return n + 1 }) })
	}
}

func blank(q string) bool { return strings.TrimSpace(text.Fold(q)) == "" }

// page is the current page, "" for the first. Tracked.
func (r *root) page() string {
	p := r.pages.Get()
	if len(p) == 0 {
		return ""
	}
	return p[len(p)-1]
}

func (r *root) loading() bool { return r.opts.Loading != nil && r.opts.Loading() }

func (r *root) loadError() error {
	if r.opts.Error == nil {
		return nil
	}
	return r.opts.Error()
}

// markup returns the markup items on the current page matching the query,
// with the ranges of their labels it matched.
func (r *root) markup() map[*entry][]text.Range {
	r.version.Get()
	page := r.page()
	q := r.query.Get()
	var (
		list []behavior.ListItem[int]
		on   []*entry
	)
	for _, e := range r.entries {
		if e.page != page {
			continue
		}
		list = append(list, behavior.ListItem[int]{Key: len(on), Label: e.label(), Keywords: e.keywords})
		on = append(on, e)
	}
	out := make(map[*entry][]text.Range, len(on))
	if blank(q) || r.opts.FilterMode == FilterNone {
		for _, e := range on {
			out[e] = nil
		}
		return out
	}
	for _, row := range behavior.ListRows(list, q, r.opts.FilterMode.behavior(), r.opts.Score) {
		if row.Kind == behavior.ListRowOption {
			out[on[row.Key]] = row.Matches
		}
	}
	return out
}

// dataRows returns the rows of the data commands on the current page that
// match the query: commands, group headings and separators.
func (r *root) dataRows() []behavior.ListRow[int] {
	tree := r.tree.Get()
	page := r.page()
	q := r.query.Get()
	empty := page == "" && blank(q) && r.hasEmptyItems()
	var list []behavior.ListItem[int]
	for i, e := range tree {
		if e.page != page || e.empty != empty {
			continue
		}
		list = append(list, behavior.ListItem[int]{Key: i, Label: e.src.Label, Keywords: e.keywords,
			Group: e.heading, Disabled: e.src.Disabled, Separator: e.sep})
	}
	mode := r.opts.FilterMode.behavior()
	if blank(q) || r.opts.FilterMode == FilterNone {
		rows := behavior.ListRows(list, "", mode, nil)
		if !blank(q) {
			for i := range rows {
				if rows[i].Kind == behavior.ListRowOption {
					rows[i].Matches = behavior.MatchRanges(q, rows[i].Label, mode)
				}
			}
		}
		return rows
	}
	return behavior.ListRows(list, q, mode, r.opts.Score)
}

func (r *root) matched(e *entry) bool {
	_, ok := r.marks.Get()[e]
	return ok
}

// matches returns the ranges of e's label the query matched. Tracked.
func (r *root) matches(e *entry) []text.Range {
	if !e.data {
		return r.marks.Get()[e]
	}
	tree := r.tree.Get()
	for _, row := range r.rows.Get() {
		if row.Kind == behavior.ListRowOption && tree[row.Key].value == e.value {
			return row.Matches
		}
	}
	return nil
}

// shown reports whether data command e is listed now. Tracked.
func (r *root) shown(e *entry) bool {
	tree := r.tree.Get()
	for _, row := range r.rows.Get() {
		if row.Kind == behavior.ListRowOption && tree[row.Key].value == e.value {
			return true
		}
	}
	return false
}

func (r *root) enabled(e *entry) bool {
	return !r.disabled() && (e.disabled == nil || !e.disabled())
}

// sorted returns the markup items in tree order.
func (r *root) sorted() []*entry {
	r.version.Get()
	out := slices.Clone(r.entries)
	slices.SortStableFunc(out, func(a, b *entry) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	return out
}

// listed returns the commands listed now, matching the query on the
// current page, in the order the keys reach them: the markup items in tree
// order with the data rows where their Entries or VirtualList is. Tracked.
func (r *root) listed() []*entry {
	var markup []*entry
	for _, e := range r.sorted() {
		if r.matched(e) {
			markup = append(markup, e)
		}
	}
	tree := r.tree.Get()
	var data []*entry
	for _, row := range r.rows.Get() {
		if row.Kind == behavior.ListRowOption {
			data = append(data, tree[row.Key])
		}
	}
	if len(data) == 0 {
		return markup
	}
	at := len(markup)
	if block := r.block.Get(); block != nil {
		if i := slices.IndexFunc(markup, func(e *entry) bool { return block.Before(e.ref) }); i >= 0 {
			at = i
		}
	}
	return slices.Concat(markup[:at], data, markup[at:])
}

// navigable returns the enabled commands listed now. Tracked.
func (r *root) navigable() []*entry {
	return slices.DeleteFunc(r.listed(), func(e *entry) bool { return !r.enabled(e) })
}

func (r *root) highlighted() *entry {
	v := r.value.Peek()
	if v == "" {
		return nil
	}
	for _, e := range core.Untracked(r.cx, r.navigable) {
		if e.value == v {
			return e
		}
	}
	return nil
}

func values(list []*entry) []string {
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = e.value
	}
	return out
}

// best is what the palette highlights as its list changes: the first
// command, or nothing with NoAutoHighlight.
func (r *root) best(list []*entry) string {
	if len(list) == 0 || r.opts.NoAutoHighlight {
		return ""
	}
	return list[0].value
}

// followList keeps the highlight on an enabled listed command, moving it to
// the first one when the highlighted one stops matching or goes away.
func (r *root) followList() {
	r.cx.Effect(func() {
		list := values(r.navigable())
		cur := r.value.Get()
		r.cx.Untrack(func() {
			if cur != "" && slices.Contains(list, cur) {
				return
			}
			next := ""
			if len(list) > 0 && !r.opts.NoAutoHighlight {
				next = list[0]
			}
			if next != cur {
				r.value.Set(next, behavior.ReasonProgrammatic)
			}
		})
	})
}

// highlight highlights the command of value v, or the best one when v is
// not listed.
func (r *root) highlight(v string, reason behavior.Reason) {
	list := core.Untracked(r.cx, r.navigable)
	if !slices.ContainsFunc(list, func(e *entry) bool { return e.value == v }) {
		v = r.best(list)
	}
	r.value.Set(v, reason)
	r.revealValue()
}

// revealValue scrolls the highlighted command into view.
func (r *root) revealValue() {
	if e := r.highlighted(); e != nil {
		r.reveal(e)
	}
}

// move highlights the command delta places away, wrapping around unless
// NoLoop, or the first (to -1) or last (to 1) one.
func (r *root) move(delta, to int) {
	list := core.Untracked(r.cx, r.navigable)
	if len(list) == 0 {
		return
	}
	i := slices.IndexFunc(list, func(e *entry) bool { return e.value == r.value.Peek() })
	switch {
	case to < 0:
		i = 0
	case to > 0:
		i = len(list) - 1
	case i < 0 && delta > 0:
		i = 0
	case i < 0:
		i = len(list) - 1
	case r.opts.NoLoop:
		i = min(max(i+delta, 0), len(list)-1)
	default:
		i = (i + delta + len(list)) % len(list)
	}
	r.value.Set(list[i].value, behavior.ReasonListNavigation)
	r.reveal(list[i])
	if i == len(list)-1 {
		r.loadMore(len(list))
	}
}

// loadMore runs OnLoadMore for a list of n commands, once per n unless the
// last load failed.
func (r *root) loadMore(n int) {
	if r.opts.OnLoadMore == nil {
		return
	}
	if n == r.loadedAt && core.Untracked(r.cx, r.loadError) == nil {
		return
	}
	r.loadedAt = n
	r.opts.OnLoadMore()
}

// reveal scrolls e's view into view.
func (r *root) reveal(e *entry) {
	if e.ref != nil {
		e.ref.Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest})
		return
	}
	if v := r.virt.GetUntracked(); v != nil {
		tree := r.tree.GetUntracked()
		for i, row := range r.rows.GetUntracked() {
			if row.Kind == behavior.ListRowOption && tree[row.Key].value == e.value {
				v.ScrollToIndex(i, core.ScrollAlignNearest, false)
				return
			}
		}
	}
	if ref := r.dataRefs[e.value]; ref != nil {
		ref.Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest})
	}
}

// keys binds the navigation keys, Enter and Escape while the input has
// the focus.
func (r *root) keys() core.Node {
	return core.Show{
		When: func() bool { return r.focused.Get() && !r.disabled() },
		Then: func(cx *core.Scope) core.Node {
			bind := func(key string, repeat bool, fn func()) {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: repeat}, primitive.KeyHandler(cx, fn))
			}
			bind("down", true, func() { r.move(1, 0) })
			bind("up", true, func() { r.move(-1, 0) })
			bind("home", false, func() { r.move(0, -1) })
			bind("end", false, func() { r.move(0, 1) })
			bind("enter", false, func() {
				if e := r.highlighted(); e != nil {
					_, _ = r.run(e, behavior.ReasonItemPress, false)
				}
			})
			// Escape is the palette's while there is a query to clear or
			// a page to leave, a Dialog's otherwise; Backspace the field's
			// unless the query is empty on a page to leave.
			return core.Group{
				core.Show{
					When: func() bool { return r.query.Get() != "" || len(r.pages.Get()) > 0 },
					Then: func(cx *core.Scope) core.Node {
						cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, r.escape))
						return nil
					},
				},
				core.Show{
					When: func() bool { return r.query.Get() == "" && len(r.pages.Get()) > 0 },
					Then: func(cx *core.Scope) core.Node {
						cx.OnKeyWith("backspace", core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, r.backspace))
						return nil
					},
				},
			}
		},
	}
}

// escape clears the query, or goes back a page when it is empty.
func (r *root) escape() {
	if r.query.Peek() != "" {
		if r.query.Set("", behavior.ReasonEscapeKey) {
			r.highlight(r.value.Peek(), behavior.ReasonEscapeKey)
		}
		return
	}
	r.pop(behavior.ReasonEscapeKey)
}

// backspace goes back a page as Backspace does in the empty input.
func (r *root) backspace() {
	if r.query.Peek() == "" && len(r.pages.Peek()) > 0 {
		r.pop(behavior.ReasonBack)
	}
}

// typed applies text the user typed and highlights the best match.
func (r *root) typed(text string) {
	if r.query.Set(text, behavior.ReasonInputChange) {
		r.value.Set(r.best(core.Untracked(r.cx, r.navigable)), behavior.ReasonInputChange)
		r.revealValue()
	}
}

// push opens page, keeping the query typed so far for the way back, and
// reports whether it did.
func (r *root) push(page string, reason behavior.Reason) bool {
	cur := r.pages.Peek()
	q := r.query.Peek()
	if !r.pages.Set(append(slices.Clone(cur), page), reason) {
		return false
	}
	r.saved = append(r.saved[:min(len(r.saved), len(cur))], q)
	r.query.Set("", reason)
	r.highlight("", reason)
	return true
}

// pop goes back a page, putting its query back and highlighting the command
// that opened the page left, and reports whether it did.
func (r *root) pop(reason behavior.Reason) bool {
	cur := r.pages.Peek()
	if len(cur) == 0 {
		return false
	}
	n := len(cur) - 1
	left := cur[n]
	if !r.pages.Set(slices.Clone(cur[:n]), reason) {
		return false
	}
	q := ""
	if n < len(r.saved) {
		q = r.saved[n]
		r.saved = r.saved[:n]
	}
	r.query.Set(q, reason)
	opener := ""
	for _, e := range core.Untracked(r.cx, r.navigable) {
		if e.opens == left {
			opener = e.value
			break
		}
	}
	r.highlight(opener, reason)
	return true
}

// pageLabel names page for agents: its Page's label, else the label of the
// command opening it.
func (r *root) pageLabel(page string) string {
	if page == "" {
		return ""
	}
	if l, ok := r.pageLabels[page]; ok {
		if s := strings.TrimSpace(core.Untracked(r.cx, l)); s != "" {
			return s
		}
	}
	for _, e := range r.all() {
		if e.opens == page {
			return strings.TrimSpace(core.Untracked(r.cx, e.label))
		}
	}
	return page
}

func (r *root) groupLabel(e *entry) string {
	if e.group != nil {
		return strings.TrimSpace(core.Untracked(r.cx, e.group.label))
	}
	return strings.TrimSpace(e.heading)
}

// qualified is e's label after its page's and its group's.
func (r *root) qualified(e *entry) string {
	parts := []string{r.pageLabel(e.page), r.groupLabel(e), strings.TrimSpace(core.Untracked(r.cx, e.label))}
	parts = slices.DeleteFunc(parts, func(s string) bool { return s == "" })
	return strings.Join(parts, " > ")
}

// all returns every command: the markup items in tree order, then the data
// commands, those of EmptyItems that Items lacks last.
func (r *root) all() []*entry {
	out := core.Untracked(r.cx, r.sorted)
	var empty []*entry
	for _, e := range core.Untracked(r.cx, r.tree.Get) {
		switch {
		case e.sep:
		case e.empty:
			empty = append(empty, e)
		default:
			out = append(out, e)
		}
	}
	for _, e := range empty {
		if !slices.ContainsFunc(out, func(x *entry) bool { return x.value == e.value }) {
			out = append(out, e)
		}
	}
	return out
}

func (r *root) agentItems() []agent.Item {
	all := r.all()
	out := make([]agent.Item, len(all))
	for i, e := range all {
		out[i] = agent.Item{Value: e.value, Label: r.qualified(e), Disabled: !r.enabled(e)}
	}
	return out
}

func (r *root) agentState() map[string]any {
	st := map[string]any{}
	if r.loading() {
		st["loading"] = true
	}
	if err := r.loadError(); err != nil {
		st["loadError"] = err.Error()
	}
	for _, e := range r.all() {
		if a := r.acts[e.value]; a != nil {
			if a.Pending() {
				st["pending"] = e.value
			}
			if err := a.Error(); err != nil {
				st["error"] = err.Error()
			}
		}
	}
	return st
}

// normalize folds want's case and the spaces around ">".
func normalize(s string) string {
	parts := strings.Split(s, ">")
	for i, p := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(p))
	}
	return strings.Join(parts, ">")
}

// find returns the enabled command whose value, qualified label or label
// is want, or whose qualified label ends with want, refusing a name
// several commands share.
func (r *root) find(want string) (*entry, error) {
	all := r.all()
	if i := slices.IndexFunc(all, func(e *entry) bool { return e.value == want }); i >= 0 {
		return r.usable(all[i])
	}
	norm := normalize(want)
	if i := slices.IndexFunc(all, func(e *entry) bool { return normalize(r.qualified(e)) == norm }); i >= 0 {
		return r.usable(all[i])
	}
	var named []*entry
	for _, e := range all {
		q := normalize(r.qualified(e))
		if q == norm || strings.HasSuffix(q, ">"+norm) || strings.EqualFold(e.value, strings.TrimSpace(want)) {
			named = append(named, e)
		}
	}
	switch len(named) {
	case 0:
		return nil, fmt.Errorf("unknown command %q", want)
	case 1:
		return r.usable(named[0])
	}
	names := make([]string, len(named))
	for i, e := range named {
		names[i] = fmt.Sprintf("%q", r.qualified(e))
	}
	return nil, fmt.Errorf("command %q is ambiguous: %s", want, strings.Join(names, ", "))
}

func (r *root) usable(e *entry) (*entry, error) {
	if !core.Untracked(r.cx, func() bool { return r.enabled(e) }) {
		return nil, fmt.Errorf("command %q is disabled", r.qualified(e))
	}
	return e, nil
}

// action returns the Action running e's OnAction, or Root.OnAction, kept
// by e's value so its pending and error states outlive the views; nil
// without either.
func (r *root) action(e *entry) *primitive.Action {
	run := e.onAction
	if run == nil && r.opts.OnAction != nil {
		v, fn := e.value, r.opts.OnAction
		run = func(d *primitive.Details, done func(error)) { fn(v, d, done) }
	}
	if run == nil {
		return nil
	}
	r.runs[e.value] = run
	a := r.acts[e.value]
	if a == nil {
		v := e.value
		a = primitive.NewAction(r.cx, primitive.ActionOptions{
			Run:                 func(d *primitive.Details, done func(error)) { r.runs[v](d, done) },
			PendingAnnouncement: r.opts.PendingAnnouncement,
		})
		r.acts[v] = a
	}
	return a
}

// run runs e for reason: its OnSelect and the Root's, then, unless one of
// them canceled, opens the page e opens or runs its action, closing the
// Dialog holding the palette once that succeeds. For an agent it returns
// the action's agent.Pending.
func (r *root) run(e *entry, reason behavior.Reason, forAgent bool) (any, error) {
	if _, err := r.usable(e); err != nil {
		return nil, err
	}
	a := r.action(e)
	if a != nil && core.Untracked(r.cx, a.Pending) {
		return nil, primitive.ErrPending
	}
	var d *primitive.Details
	if !primitive.Dispatch(r.cx, reason, func(dd *primitive.Details) {
		d = dd
		if e.onSelect != nil {
			e.onSelect(e.value, d)
		}
		if !d.Canceled() && r.opts.OnSelect != nil {
			r.opts.OnSelect(e.value, d)
		}
	}) {
		return e.value, nil
	}
	r.comp.Emit("ran", nil, e.value, d)
	if e.opens != "" {
		if !r.push(e.opens, reason) {
			return nil, primitive.ErrCanceled
		}
		return e.value, nil
	}
	done := func(d *primitive.Details, err error) {
		if err == nil && !d.Canceled() && r.dlg != nil && !r.dlg.noClose {
			r.dlg.open.Set(false, reason)
		}
	}
	switch {
	case a == nil:
		done(d, nil)
	case forAgent:
		return a.Agent(reason, done)
	default:
		a.Start(reason, done)
	}
	return e.value, nil
}

// resetOnClose empties the query and goes back to the first page as the
// Dialog holding the palette closes, so it opens afresh.
func (r *root) resetOnClose() {
	if r.dlg == nil {
		return
	}
	r.cx.Effect(func() {
		open := r.dlg.open.Get()
		r.cx.Untrack(func() {
			if open {
				return
			}
			reason := r.dlg.open.LastReason()
			if len(r.pages.Peek()) > 0 && r.pages.Set(nil, reason) {
				r.saved = nil
			}
			r.query.Set("", reason)
		})
	})
}

// announceCount tells screen readers the number of results once it has
// stayed the same for CountAnnounceDelay after the query or the results
// changed, while the palette shows and no Status part does.
func (r *root) announceCount() {
	if r.opts.NoCountAnnouncement {
		return
	}
	type key struct {
		n           int
		query, page string
	}
	var stop func() bool
	var said key
	first := true
	r.cx.Effect(func() {
		k := key{len(r.listed()), r.query.Get(), r.page()}
		open := r.dlg == nil || r.dlg.open.Get()
		loading := r.loading()
		r.cx.Untrack(func() {
			if stop != nil {
				stop()
				stop = nil
			}
			if first || !open {
				// Nothing changed for the user yet.
				first = false
				said = k
				return
			}
			if loading || k == said {
				return
			}
			stop = r.cx.AfterFunc(CountAnnounceDelay, func() {
				stop = nil
				said = k
				if r.statuses == 0 {
					behavior.Announce(r.cx, r.countMessage(k.n), behavior.Polite)
				}
			})
		})
	})
}

func (r *root) countMessage(n int) string {
	if r.opts.CountMessage != nil {
		return r.opts.CountMessage(n)
	}
	switch n {
	case 0:
		return "No results"
	case 1:
		return "1 result"
	}
	return fmt.Sprintf("%d results", n)
}
