// Package combobox is a headless text input that filters a popup list of
// options as the user types.
//
// A Root holds the items, the selected keys, the input's text and the open
// state, and registers a "combobox" component with the active agent.Bridge.
// Its parts are an Input, an optional Trigger toggling the popup, a Content
// overlay mounted while the popup is open, a List rendering a row per item
// that matches the input (or a VirtualList rendering those near its
// viewport), an Option for each row and an Empty shown when none matches:
//
//	combobox.Root[string]{
//		Items: []combobox.Item[string]{{Value: "apple", Label: "Apple"}, ...},
//		View: core.View{Label: "Fruit", Children: []core.Node{
//			combobox.Input{},
//			combobox.Trigger{View: core.View{...}},
//			combobox.Content{View: core.Overlay{Children: []core.Node{
//				combobox.Empty{View: core.View{...}},
//				combobox.List[string]{Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
//					return combobox.Option[string]{Value: item().Value, View: core.View{...}}
//				}},
//			}}},
//		}},
//	}
//
// The keyboard focus stays in the input, which marks the highlighted option
// (active descendant): typing opens the popup and filters the items, Up and
// Down open it and move the highlight, Page Up and Page Down move it ten
// options, Enter picks the highlighted option and Escape or a press outside
// closes it. Filter matches by contains, word start, fuzzy or a score of your
// own, Highlight picks what is highlighted as the list changes and ItemText
// shows the parts of a label the text matched. A single selection puts the
// option's label in the input and closes the popup; a multiple one toggles
// the option, keeps the popup open and clears the text unless KeepQuery,
// with Chips showing what is selected. SelectAll, Create, Clear, Value,
// Label, GroupLabel, ItemIndicator and Status are further parts. Without
// AllowCustomValue, text left in the input as the popup closes goes back to
// the selection's label. Disabled items are skipped and cannot be selected.
//
// Items may load as the text changes (behavior.AsyncOptions): Loading and
// Error drive Status, and OnLoadMore runs near the list's end. The number
// of results is announced as the text changes.
//
// Agents read the value (the selected key's name, or a list of them when
// Multiple), the input's text as "inputValue", "open" and every item as
// Items (Bridge.Query with Within filters and pages them), and act with
// "setValue", "toggle", "clear", "selectAll" (Multiple) and "create" (with
// OnCreate).
package combobox

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo-ui/internal/pick"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
)

// Reasons of the changes only a combobox makes.
var (
	// ReasonChipRemove is a chip removed by its ChipRemove part, Backspace
	// in the empty input or Backspace and Delete on a focused chip.
	ReasonChipRemove = behavior.NewReason("chipRemove")
	// ReasonClearPress is the Clear part pressed.
	ReasonClearPress = behavior.NewReason("clearPress")
	// ReasonCreate is an item OnCreate made, selected as it is created.
	ReasonCreate = behavior.NewReason("create")
	// ReasonSelectAll is the SelectAll part pressed.
	ReasonSelectAll = behavior.NewReason("selectAll")
)

var rootKey = core.NewKey[*base]("nsgo-ui/combobox.root", nil)

// Item is one option of a combobox.
type Item[K comparable] struct {
	Value K
	// Label is the text shown, matched by the input and put in it when the
	// item is selected; the key's name when empty.
	Label    string
	Disabled bool
	// Group is the heading of the group the item is in: items next to one
	// another with the same Group form one group, which a List's Heading
	// shows above those that match.
	Group string
	// Keywords are more words the filter matches the item by.
	Keywords []string
}

// HighlightMode is which option a combobox highlights as its list changes.
type HighlightMode uint8

const (
	// HighlightNone highlights nothing until the arrow keys or the pointer
	// do; a single selection's option is highlighted as the popup opens.
	HighlightNone HighlightMode = iota
	// HighlightOnInput highlights the first match while the input holds
	// text, so Enter picks it, and nothing while it is empty.
	HighlightOnInput
	// HighlightAlways keeps an option highlighted whenever one shows: the
	// first one as the list changes.
	HighlightAlways
)

// Root is a combobox of items keyed by K. Its View is the element holding
// the parts; View.Label names the combobox for agents and its input, and
// View.Disabled disables every part.
type Root[K comparable] struct {
	View core.View
	// Items, or ItemsFunc when non-nil, are every option in order.
	Items     []Item[K]
	ItemsFunc func() []Item[K]
	// EmptyItems, or EmptyItemsFunc when non-nil, are the options listed
	// while the input is empty in place of Items, as recent picks; they
	// show as they are, unfiltered.
	EmptyItems     []Item[K]
	EmptyItemsFunc func() []Item[K]
	// Value makes the selection controlled; OnValueChange must store
	// accepted values. A single selection holds at most one key.
	Value func() []K
	// DefaultValue is the initial selection when Value is nil.
	DefaultValue []K
	// OnValueChange runs before each change; Details.Cancel keeps the value.
	OnValueChange func(value []K, details *primitive.Details)
	// OnValueCommit reports each selection change once it is applied; it
	// cannot cancel it.
	OnValueCommit func(value []K, details *primitive.Details)
	// Controller, when set, reads and sets the selection from outside.
	Controller *primitive.StateController[[]K]
	// Name is what an enclosing form.Root submits each selected key under;
	// empty takes the enclosing field.Root's Name. A form reset puts the
	// input text back with the selection.
	Name string
	// ReadOnly makes the input read-only, its text still selectable, and
	// stops a person or an agent from changing the selection.
	ReadOnly func() bool
	// Multiple allows several selected options.
	Multiple bool
	// MaxSelected, with Multiple, is how many options may be selected;
	// once reached the others are disabled. 0 is no limit.
	MaxSelected int
	// KeepQuery keeps the text in the input of a multiple combobox after an
	// option is picked or created; by default it clears for the next
	// search.
	KeepQuery bool
	// AllowCustomValue keeps text that names no item in the input as the
	// popup closes, clearing a single selection whose label it no longer
	// is, and a form submits it while nothing is selected; without it the
	// text goes back to the selected label, or empty. Agents may then set
	// any text with setValue.
	AllowCustomValue bool
	// InputValue makes the input's text controlled; OnInputValueChange must
	// store accepted text.
	InputValue func() string
	// DefaultInputValue is the input's initial text when InputValue is nil.
	DefaultInputValue string
	// OnInputValueChange runs before each change of the input's text.
	OnInputValueChange func(text string, details *primitive.Details)
	// Open makes the popup's open state controlled; OnOpenChange must store
	// accepted states.
	Open func() bool
	// DefaultOpen is the initial open state when Open is nil.
	DefaultOpen bool
	// OnOpenChange runs before the popup opens or closes.
	OnOpenChange func(open bool, details *primitive.Details)
	// FilterMode is how the input's words match an item's label and
	// keywords, case- and diacritic-insensitively: contains (default),
	// word start or fuzzy, which ranks the matches best first. An empty
	// text, or with a single selection the selected item's label, matches
	// every item.
	FilterMode behavior.FilterMode
	// Score, when set, ranks the items for the text: those above 0 show,
	// best first (value/text's FuzzyScore is one).
	Score func(query, label string) float64
	// Filter, when set, reports whether item matches the text in place of
	// FilterMode and Score.
	Filter func(item Item[K], text string) bool
	// NoFilter lists the items as they are, as items a server already
	// filtered for the text.
	NoFilter bool
	// Highlight is which option is highlighted as the list changes.
	Highlight HighlightMode
	// AutoHighlight is the former HighlightAlways.
	AutoHighlight bool
	// Loop wraps the highlight from the last option to the first.
	Loop bool
	// PageSize is how many options Page Up and Page Down move; 10 when 0.
	PageSize int
	// OnCreate, when set, makes the item text names, as the Create part
	// or the agent action "create" asks: call done once, now or later from
	// any goroutine, with its key or an error. The key is then selected
	// for ReasonCreate.
	OnCreate func(text string, done func(value K, err error))
	// Loading and Error report the state of items loading for the text,
	// as behavior.AsyncOptions' Loading and Err do: Status shows them.
	Loading func() bool
	Error   func() error
	// OnLoadMore runs as the highlight reaches the last option or a
	// VirtualList scrolls near its end, once per number of options: the
	// moment to load the next page.
	OnLoadMore func()
	// CountMessage is what screen readers are told as the number of
	// matches changes while the popup is open; English ("3 results") when
	// nil. NoCountAnnouncement says nothing.
	CountMessage        func(count int) string
	NoCountAnnouncement bool
	// Format names a key for agents; fmt.Sprint when nil.
	Format func(K) string
}

// CountAnnounceDelay is how long the number of matches has to stay the same
// before it is announced.
const CountAnnounceDelay = 500 * time.Millisecond

// rowKind is what a highlighted row of the popup does.
type rowKind uint8

const (
	rowOption rowKind = iota
	rowSelectAll
	rowCreate
)

// navKey identifies a row the keys move through: an option, a SelectAll
// part (of a group, or of every option) or the Create part.
type navKey[K comparable] struct {
	kind  rowKind
	key   K
	group string
}

// base is the state the parts not keyed by K use.
type base struct {
	cx       *core.Scope
	comp     *primitive.Component
	disabled func() bool
	input    *primitive.State[string]
	open     *primitive.State[bool]
	popup    *behavior.Popup
	dismiss  *behavior.Dismiss
	rootRef  *core.Ref
	inputRef *core.Ref
	panelRef *core.Ref
	labelRef *core.Ref
	// sheetInput is an Input inside a sheet's Content.
	sheetInput *core.Ref
	sheet      *core.Signal[bool]
	focused    *core.Signal[bool]
	multiple   bool
	empty      func() bool
	count      func() int
	hasValue   func() bool
	typed      func(text string)
	backspace  func() bool
	clear      func(reason behavior.Reason) error
	// the SelectAll and Create parts reach the keyed state through these.
	selectAll    func(group string, reason behavior.Reason) error
	allSelected  func(group string) (all, some bool)
	bindRow      func(cx *core.Scope, v core.View, kind rowKind, group string) core.View
	selectAllAt  *core.Signal[map[string]int]
	creates      *core.Signal[int]
	createMin    int
	canCreate    func() bool
	create       func(reason behavior.Reason) error
	createAction *primitive.Action
	// hidden is the number of chips the Chips' Limit hides.
	hidden   func() int
	typedKey any
}

type state[K comparable] struct {
	*base
	r    Root[K]
	set  *pick.Set[K]
	lb   *behavior.Listbox[navKey[K]]
	rows *core.Memo[[]behavior.ListRow[K]]
	// refs are the rendered views of each row, to reveal them.
	refs map[navKey[K]][]*core.Ref
	virt *core.Signal[*behavior.Virtualizer]
	// created is the key OnCreate made, read once its action finishes.
	mu      sync.Mutex
	created K
	// chip is the chip holding the focus, chipRefs the mounted chips and
	// chipLimit the Chips' Limit.
	chip      *core.Signal[chipFocus[K]]
	chipRefs  map[K]*core.Ref
	chipLimit *core.Signal[int]
}

type chipFocus[K comparable] struct {
	key K
	ok  bool
}

func use(cx *core.Scope, part string) *base {
	b := rootKey.Use(cx)
	if b == nil {
		panic("combobox: " + part + " must be inside a combobox.Root")
	}
	return b
}

func useKeyed[K comparable](cx *core.Scope, part string) *state[K] {
	s, ok := use(cx, part).typedKey.(*state[K])
	if !ok {
		panic("combobox: " + part + " must be inside a combobox.Root of the same key type")
	}
	return s
}

// Render implements core.Node.
func (r Root[K]) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "combobox",
		Label:     r.View.Label,
		LabelFunc: r.View.LabelFunc,
		Ref:       primitive.RefOr(r.View.Ref),
		Disabled:  r.View.Disabled,
		ReadOnly:  r.ReadOnly,
		Closed:    true,
	})
	disabled := comp.Disabled
	if r.AutoHighlight && r.Highlight == HighlightNone {
		r.Highlight = HighlightAlways
	}
	b := &base{
		cx:          cx,
		comp:        comp,
		disabled:    disabled,
		multiple:    r.Multiple,
		rootRef:     comp.Ref(),
		inputRef:    new(core.Ref),
		panelRef:    new(core.Ref),
		focused:     core.NewSignal(cx, false),
		sheet:       core.NewSignal(cx, false),
		selectAllAt: core.NewSignalFunc(cx, map[string]int{}, func(a, b map[string]int) bool { return false }),
		creates:     core.NewSignal(cx, 0),
		createMin:   1,
		input: primitive.NewState(cx, primitive.StateOptions[string]{
			Value:    r.InputValue,
			Default:  r.DefaultInputValue,
			Disabled: disabled,
			ReadOnly: comp.ReadOnly,
			OnChange: r.OnInputValueChange,
		}),
		open: primitive.NewState(cx, primitive.StateOptions[bool]{
			Value:    r.Open,
			Default:  r.DefaultOpen,
			Disabled: disabled,
			OnChange: r.OnOpenChange,
		}),
	}
	s := &state[K]{
		base:      b,
		r:         r,
		refs:      map[navKey[K]][]*core.Ref{},
		virt:      core.NewSignalFunc[*behavior.Virtualizer](cx, nil, func(a, b *behavior.Virtualizer) bool { return a == b }),
		chip:      core.NewSignal(cx, chipFocus[K]{}),
		chipRefs:  map[K]*core.Ref{},
		chipLimit: core.NewSignal(cx, 0),
		set: pick.New(cx, pick.Options[K]{
			Kind:     "combobox",
			Value:    r.Value,
			Default:  r.DefaultValue,
			OnChange: r.OnValueChange,
			Multiple: r.Multiple,
			Disabled: disabled,
			ReadOnly: comp.ReadOnly,
			OnCommit: r.OnValueCommit,
			Format:   r.Format,
		}),
	}
	r.Controller.Attach(cx, s.set.State)
	form := primitive.FormValue{
		Name: r.Name,
		Reset: func() bool {
			changed := s.set.State.Reset()
			return b.input.Reset() || changed
		},
		Focus: func() { b.inputRef.Focus() },
	}
	if r.AllowCustomValue {
		form.Value = func() any {
			if sel := s.set.State.Get(); len(sel) > 0 || r.Multiple {
				return sel
			}
			return b.input.Get()
		}
	}
	primitive.RegisterState(comp, s.set.State, form)
	b.typedKey = s
	b.popup = behavior.NewPopup(cx, behavior.PopupOptions{
		Open:         b.open.Get,
		OnOpenChange: func(open bool, reason behavior.Reason) { b.open.Set(open, reason) },
	})
	b.dismiss = behavior.NewDismiss(cx, behavior.DismissOptions{
		Popup:       b.popup,
		Trigger:     b.rootRef,
		Panel:       b.panelRef,
		ReturnFocus: func() *core.Ref { return b.inputRef },
	})
	s.rows = core.NewMemoFunc(cx, s.match, func(a, b []behavior.ListRow[K]) bool {
		return slices.EqualFunc(a, b, func(x, y behavior.ListRow[K]) bool {
			return x.Kind == y.Kind && x.Key == y.Key && x.Item == y.Item && x.Label == y.Label &&
				x.Group == y.Group && x.Disabled == y.Disabled && slices.Equal(x.Matches, y.Matches)
		})
	})
	s.lb = behavior.NewListbox(cx, behavior.ListboxOptions[navKey[K]]{
		Items:         s.navItems,
		Focus:         behavior.ListFocusVirtual,
		Loop:          r.Loop,
		PageSize:      r.PageSize,
		AutoHighlight: r.Highlight == HighlightAlways,
		Announce:      true,
		OnSelect:      s.onSelect,
		OnEnd:         r.OnLoadMore,
		Reveal:        s.reveal,
	})
	b.empty = func() bool { return !slices.ContainsFunc(s.rows.Get(), isOption[K]) }
	b.count = func() int { return len(s.options()) }
	b.hasValue = func() bool { return len(s.set.State.Get()) > 0 }
	b.hidden = s.hiddenChips
	b.typed = s.typed
	b.backspace = s.backspace
	b.clear = s.clear
	b.selectAll = s.selectAll
	b.allSelected = s.allSelected
	b.bindRow = func(cx *core.Scope, v core.View, kind rowKind, group string) core.View {
		return s.bindRow(cx, v, navKey[K]{kind: kind, group: group})
	}
	b.canCreate = s.canCreate
	b.create = s.create
	if r.OnCreate != nil {
		b.createAction = primitive.NewAction(cx, primitive.ActionOptions{Run: s.runCreate})
	}
	rootKey.Provide(cx, b)
	s.followOpen()
	s.followInput()
	s.announceCount()
	s.revertOnClose()

	s.set.Register(b.comp, pick.Agent[K]{
		Entries: s.agentEntries,
		Set: func(keys []K) error {
			if s.set.Multiple() {
				if m := r.MaxSelected; m > 0 && len(keys) > m {
					return fmt.Errorf("combobox allows %d selected options", m)
				}
				return s.set.Commit(keys, behavior.ReasonImperative)
			}
			return s.choose(keys[0], behavior.ReasonImperative)
		},
		Toggle: func(k K) error {
			if s.set.Multiple() || !s.set.Has(k) {
				return s.choose(k, behavior.ReasonImperative)
			}
			return s.clear(behavior.ReasonImperative)
		},
		Clear: func() error { return s.clear(behavior.ReasonImperative) },
		Custom: func(want string) error {
			if !r.AllowCustomValue || r.Multiple {
				return fmt.Errorf("unknown combobox option %q", want)
			}
			if err := s.set.Clear(behavior.ReasonImperative); err != nil {
				return err
			}
			b.input.Set(want, behavior.ReasonImperative)
			return nil
		},
		State: func() map[string]any {
			st := map[string]any{}
			if r.Loading != nil && r.Loading() {
				st["loading"] = true
			}
			if r.Error != nil {
				if err := r.Error(); err != nil {
					st["error"] = err.Error()
				}
			}
			return b.createAction.State(st)
		},
	})
	primitive.Expose(b.comp, "inputValue", b.input)
	primitive.Expose(b.comp, "open", b.open)
	if r.Multiple {
		b.comp.Action("selectAll", func([]any) (any, error) {
			if err := s.selectAll("", behavior.ReasonImperative); err != nil {
				return nil, err
			}
			return s.set.View(s.set.State.Peek()), nil
		})
	}
	if r.OnCreate != nil {
		b.comp.Action("create", func(args []any) (any, error) {
			want, err := primitive.ArgString(args, "create")
			if err != nil {
				return nil, err
			}
			if err := s.creatable(want); err != nil {
				return nil, err
			}
			b.input.Set(want, behavior.ReasonImperative)
			return b.createAction.Agent(behavior.ReasonImperative, s.afterCreate)
		})
	}

	v := r.View
	v.Ref = b.rootRef
	v.Children = append(slices.Clip(v.Children), s.keys())
	return b.comp.Root(v)
}

func isOption[K comparable](r behavior.ListRow[K]) bool { return r.Kind == behavior.ListRowOption }

func (s *state[K]) items() []Item[K] {
	if s.r.ItemsFunc != nil {
		return s.r.ItemsFunc()
	}
	return s.r.Items
}

func (s *state[K]) emptyItems() ([]Item[K], bool) {
	if s.r.EmptyItemsFunc != nil {
		return s.r.EmptyItemsFunc(), true
	}
	return s.r.EmptyItems, s.r.EmptyItems != nil
}

func (s *state[K]) label(it Item[K]) string {
	if it.Label != "" {
		return it.Label
	}
	return s.set.Format(it.Value)
}

// find returns the item of k among the items and the empty items.
func (s *state[K]) find(k K) (Item[K], bool) {
	for _, it := range s.items() {
		if it.Value == k {
			return it, true
		}
	}
	if empty, ok := s.emptyItems(); ok {
		for _, it := range empty {
			if it.Value == k {
				return it, true
			}
		}
	}
	return Item[K]{}, false
}

// full reports a multiple selection holding MaxSelected keys. Tracked.
func (s *state[K]) full() bool {
	return s.set.Multiple() && s.r.MaxSelected > 0 && len(s.set.State.Get()) >= s.r.MaxSelected
}

// query is the text the items are filtered by: the input's, but nothing
// while it shows a single selection's label. Tracked.
func (s *state[K]) query() string {
	t := s.input.Get()
	if !s.set.Multiple() {
		if sel := s.set.State.Get(); len(sel) == 1 {
			if it, ok := s.find(sel[0]); ok && s.label(it) == t {
				return ""
			}
		}
	}
	return t
}

func blank(q string) bool { return strings.TrimSpace(text.Fold(q)) == "" }

// source returns the items listed for query: the empty items for a blank
// one when there are any.
func (s *state[K]) source(query string) []Item[K] {
	if blank(query) {
		if empty, ok := s.emptyItems(); ok {
			return empty
		}
	}
	return s.items()
}

// match returns the rows matching the input's text: options and the
// headings of their groups.
func (s *state[K]) match() []behavior.ListRow[K] {
	query := s.query()
	src := s.source(query)
	full := s.full()
	sel := s.set.State.Get()
	list := make([]behavior.ListItem[K], 0, len(src))
	for _, it := range src {
		if s.r.Filter != nil && !blank(query) && !s.r.NoFilter && !s.r.Filter(it, query) {
			continue
		}
		list = append(list, behavior.ListItem[K]{
			Key: it.Value, Label: s.label(it), Keywords: it.Keywords, Group: it.Group,
			Disabled: it.Disabled || full && !slices.Contains(sel, it.Value),
		})
	}
	if blank(query) || s.r.NoFilter || s.r.Filter != nil {
		rows := behavior.ListRows(list, "", s.r.FilterMode, nil)
		if !blank(query) {
			for i := range rows {
				if rows[i].Kind == behavior.ListRowOption {
					rows[i].Matches = behavior.MatchRanges(query, rows[i].Label, s.r.FilterMode)
				}
			}
		}
		return rows
	}
	return behavior.ListRows(list, query, s.r.FilterMode, s.r.Score)
}

// options returns the option rows shown. Tracked.
func (s *state[K]) options() []behavior.ListRow[K] {
	var out []behavior.ListRow[K]
	for _, r := range s.rows.Get() {
		if r.Kind == behavior.ListRowOption {
			out = append(out, r)
		}
	}
	return out
}

func (s *state[K]) row(k K) (behavior.ListRow[K], bool) {
	for _, r := range s.rows.Get() {
		if r.Kind == behavior.ListRowOption && r.Key == k {
			return r, true
		}
	}
	return behavior.ListRow[K]{}, false
}

// navItems are the rows the keys move through: a SelectAll part of every
// option first, a group's ahead of its options, and Create last.
func (s *state[K]) navItems() []behavior.ListItem[navKey[K]] {
	alls := s.selectAllAt.Get()
	multiple := s.set.Multiple()
	var out []behavior.ListItem[navKey[K]]
	if multiple && alls[""] > 0 {
		out = append(out, behavior.ListItem[navKey[K]]{Key: navKey[K]{kind: rowSelectAll}, Label: "Select all"})
	}
	for _, r := range s.rows.Get() {
		switch r.Kind {
		case behavior.ListRowGroup:
			if multiple && alls[r.Label] > 0 {
				out = append(out, behavior.ListItem[navKey[K]]{Key: navKey[K]{kind: rowSelectAll, group: r.Label}, Label: "Select all " + r.Label, Group: r.Label})
			}
		case behavior.ListRowOption:
			out = append(out, behavior.ListItem[navKey[K]]{Key: navKey[K]{kind: rowOption, key: r.Key}, Label: r.Label, Disabled: r.Disabled, Group: r.Group})
		}
	}
	if s.creates.Get() > 0 {
		out = append(out, behavior.ListItem[navKey[K]]{Key: navKey[K]{kind: rowCreate}, Label: strings.TrimSpace(s.input.Get())})
	}
	return out
}

// bindRow binds v as the view of row key: highlighted, hovered and
// pressed through the Listbox, revealed as the keys reach it.
func (s *state[K]) bindRow(cx *core.Scope, v core.View, key navKey[K]) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	s.refs[key] = append(s.refs[key], ref)
	cx.Cleanup(func() {
		s.refs[key] = slices.DeleteFunc(s.refs[key], func(r *core.Ref) bool { return r == ref })
		if len(s.refs[key]) == 0 {
			delete(s.refs, key)
		}
	})
	return s.lb.Item(cx, v, key)
}

// reveal brings Listbox row index into view: the VirtualList's row, or the
// rendered view.
func (s *state[K]) reveal(index int) {
	rows := s.lb.Rows()
	if index < 0 || index >= len(rows) {
		return
	}
	key := rows[index].Key
	if v := s.virt.GetUntracked(); v != nil {
		at := -1
		for i, r := range s.rows.GetUntracked() {
			if key.kind == rowOption && r.Kind == behavior.ListRowOption && r.Key == key.key ||
				key.kind == rowSelectAll && key.group != "" && r.Kind == behavior.ListRowGroup && r.Label == key.group {
				at = i
				break
			}
		}
		if at >= 0 {
			v.ScrollToIndex(at, core.ScrollAlignNearest, false)
			return
		}
	}
	if refs := s.refs[key]; len(refs) > 0 {
		refs[len(refs)-1].Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest})
	}
}

// onSelect picks the row the Listbox picked: a press or Enter.
func (s *state[K]) onSelect(key navKey[K], reason behavior.Reason) {
	if reason == behavior.ReasonSelect {
		reason = behavior.ReasonItemPress
	}
	switch key.kind {
	case rowSelectAll:
		_ = s.selectAll(key.group, ReasonSelectAll)
	case rowCreate:
		_ = s.create(ReasonCreate)
	default:
		_ = s.choose(key.key, reason)
	}
}

// highlightFirst highlights the first enabled row, or clears the highlight
// when none shows.
func (s *state[K]) highlightFirst(reason behavior.Reason) {
	for _, r := range s.lb.Rows() {
		if r.Kind == behavior.ListRowOption && !r.Disabled {
			s.lb.Highlight(r.Key, reason)
			return
		}
	}
	s.lb.ClearHighlight(reason)
}

// initial highlights what a list just opened shows first: a single
// selection's option, else the first option with HighlightAlways, or the
// first match with HighlightOnInput and text. It reports whether it
// highlighted anything.
func (s *state[K]) initial() bool {
	if sel := s.set.State.Peek(); len(sel) > 0 && !s.set.Multiple() {
		if s.lb.Highlight(navKey[K]{kind: rowOption, key: sel[0]}, behavior.ReasonProgrammatic) {
			return true
		}
	}
	if s.r.Highlight == HighlightAlways || s.r.Highlight == HighlightOnInput && !blank(s.input.Peek()) {
		s.highlightFirst(behavior.ReasonProgrammatic)
	} else {
		s.lb.ClearHighlight(behavior.ReasonProgrammatic)
	}
	_, ok := s.highlightedKey()
	return ok
}

func (s *state[K]) highlightedKey() (navKey[K], bool) {
	var (
		k  navKey[K]
		ok bool
	)
	s.cx.Untrack(func() { k, ok = s.lb.Highlighted() })
	return k, ok
}

// followOpen sets the initial highlight as the popup opens and clears it
// as it closes.
func (s *state[K]) followOpen() {
	s.cx.Effect(func() {
		open := s.open.Get()
		s.cx.Untrack(func() {
			if open {
				s.initial()
			} else {
				s.lb.ClearHighlight(behavior.ReasonProgrammatic)
			}
		})
	})
}

// followInput, with HighlightOnInput, highlights the first match as the
// text changes and clears the highlight as the text goes.
func (s *state[K]) followInput() {
	if s.r.Highlight != HighlightOnInput {
		return
	}
	last := s.input.Peek()
	s.cx.Effect(func() {
		t := s.input.Get()
		rows := s.lb.Rows()
		open := s.open.Get()
		s.cx.Untrack(func() {
			changed := t != last
			last = t
			if !open {
				return
			}
			if blank(t) {
				if changed {
					s.lb.ClearHighlight(behavior.ReasonInputChange)
				}
				return
			}
			k, ok := s.highlightedKey()
			shows := ok && slices.ContainsFunc(rows, func(r behavior.ListRow[navKey[K]]) bool { return r.Kind == behavior.ListRowOption && r.Key == k })
			if changed || !shows {
				s.highlightFirst(behavior.ReasonInputChange)
			}
		})
	})
}

// announceCount tells screen readers the number of matches once it has
// stayed the same for CountAnnounceDelay after the text or the items
// changed while the popup is open.
func (s *state[K]) announceCount() {
	if s.r.NoCountAnnouncement {
		return
	}
	var stop func() bool
	said := -1
	s.cx.Effect(func() {
		n := len(s.options())
		open := s.open.Get()
		loading := s.r.Loading != nil && s.r.Loading()
		s.cx.Untrack(func() {
			if stop != nil {
				stop()
				stop = nil
			}
			if !open {
				said = -1
				return
			}
			if loading || n == said {
				return
			}
			stop = s.cx.AfterFunc(CountAnnounceDelay, func() {
				stop = nil
				said = n
				behavior.Announce(s.cx, s.countMessage(n), behavior.Polite)
			})
		})
	})
}

func (s *state[K]) countMessage(n int) string {
	if s.r.CountMessage != nil {
		return s.r.CountMessage(n)
	}
	switch n {
	case 0:
		return "No results"
	case 1:
		return "1 result"
	}
	return fmt.Sprintf("%d results", n)
}

// revertOnClose puts the selection's label back in the input as the popup
// is dismissed with other text, unless AllowCustomValue, which clears a
// single selection the text no longer names.
func (s *state[K]) revertOnClose() {
	was := s.open.Peek()
	s.cx.Effect(func() {
		open := s.open.Get()
		s.cx.Untrack(func() {
			closed := was && !open
			was = open
			if !closed || !behavior.IsDismissal(s.open.LastReason()) {
				return
			}
			reason := s.open.LastReason()
			t := s.input.Peek()
			want := ""
			if sel := s.set.State.Peek(); len(sel) == 1 && !s.set.Multiple() {
				if it, ok := s.find(sel[0]); ok {
					want = s.label(it)
				}
			}
			switch {
			case t == want:
			case s.r.AllowCustomValue && !s.set.Multiple():
				if len(s.set.State.Peek()) > 0 {
					_ = s.set.Clear(reason)
				}
			case s.r.AllowCustomValue, s.set.Multiple() && s.r.KeepQuery:
			default:
				s.input.Set(want, reason)
			}
		})
	})
}

// keys binds the keys of the input: Up and Down open the popup; while open
// they, Page Up and Page Down move the highlight and Enter picks it.
func (s *state[K]) keys() core.Node {
	return core.Show{
		When: func() bool { return s.focused.Get() && !s.disabled() },
		Then: func(cx *core.Scope) core.Node {
			opts := core.KeyOptions{When: core.KeyAlways, Repeat: true}
			bind := func(key string, o core.KeyOptions, fn func()) {
				cx.OnKeyWith(key, o, primitive.KeyHandler(cx, fn))
			}
			nav := func(key string, step behavior.RovingStep, page int) {
				bind(key, opts, func() {
					if !s.open.Peek() {
						s.popup.Set(true, behavior.ReasonTriggerPress)
						if !s.open.Peek() || s.initial() {
							return
						}
					}
					if page != 0 {
						s.lb.MovePage(page)
						return
					}
					s.lb.Move(step)
				})
			}
			nav("down", behavior.StepNext, 0)
			nav("up", behavior.StepPrevious, 0)
			return core.Group{s.chipKeys(cx), core.Show{
				When: s.open.Get,
				Then: func(cx *core.Scope) core.Node {
					nav("pagedown", behavior.StepNext, 1)
					nav("pageup", behavior.StepPrevious, -1)
					bind("enter", core.KeyOptions{When: core.KeyAlways}, func() {
						if s.lb.Select(behavior.ReasonItemPress) {
							return
						}
						if core.Untracked(cx, s.canCreate) {
							_ = s.create(ReasonCreate)
						}
					})
					return nil
				},
			}}
		},
	}
}

// typed applies text the user typed in the input and opens the popup.
func (s *state[K]) typed(text string) {
	if s.input.Set(text, behavior.ReasonInputChange) {
		s.popup.Set(true, behavior.ReasonInputChange)
	}
}

// backspace removes the last chip as Backspace does in the empty input of
// a multiple combobox; it reports whether it did.
func (s *state[K]) backspace() bool {
	sel := s.set.State.Peek()
	if !s.set.Multiple() || len(sel) == 0 || s.input.Peek() != "" {
		return false
	}
	_ = s.set.Commit(sel[:len(sel)-1], ReasonChipRemove)
	return true
}

// choose selects k: a single selection puts its label in the input and closes
// the popup, a multiple one toggles k and clears the text unless KeepQuery.
func (s *state[K]) choose(k K, reason behavior.Reason) error {
	if s.set.Multiple() {
		if !s.set.Has(k) && core.Untracked(s.cx, s.full) {
			return fmt.Errorf("combobox allows %d selected options", s.r.MaxSelected)
		}
		if err := s.set.Toggle(k, reason); err != nil {
			return err
		}
		if !s.r.KeepQuery {
			s.input.Set("", reason)
		}
		return nil
	}
	if err := s.set.Select(k, reason); err != nil {
		return err
	}
	var (
		it Item[K]
		ok bool
	)
	s.cx.Untrack(func() { it, ok = s.find(k) })
	if ok {
		s.input.Set(s.label(it), reason)
	}
	s.popup.Set(false, reason)
	return nil
}

func (s *state[K]) clear(reason behavior.Reason) error {
	if err := s.set.Clear(reason); err != nil {
		return err
	}
	s.input.Set("", reason)
	return nil
}

// groupKeys returns the options shown in group, every group's for "",
// that are not disabled by their item.
func (s *state[K]) groupKeys(group string) []K {
	var keys []K
	for _, r := range s.options() {
		if group != "" && r.Group != group {
			continue
		}
		if it, ok := s.find(r.Key); ok && it.Disabled {
			continue
		}
		keys = append(keys, r.Key)
	}
	return keys
}

// allSelected reports whether every option groupKeys returns is selected,
// and whether some are. Tracked.
func (s *state[K]) allSelected(group string) (all, some bool) {
	sel := s.set.State.Get()
	keys := s.groupKeys(group)
	all = len(keys) > 0
	for _, k := range keys {
		if slices.Contains(sel, k) {
			some = true
		} else {
			all = false
		}
	}
	return all, some
}

// selectAll selects every enabled option shown in group, up to
// MaxSelected, or clears them when they all are selected.
func (s *state[K]) selectAll(group string, reason behavior.Reason) error {
	if !s.set.Multiple() {
		return fmt.Errorf("combobox selects one option")
	}
	keys := core.Untracked(s.cx, func() []K { return s.groupKeys(group) })
	if len(keys) == 0 {
		return nil
	}
	sel := s.set.State.Peek()
	next := slices.DeleteFunc(slices.Clone(sel), func(k K) bool { return slices.Contains(keys, k) })
	all := false
	s.cx.Untrack(func() { all, _ = s.allSelected(group) })
	if !all {
		next = slices.Clone(sel)
		for _, k := range keys {
			if m := s.r.MaxSelected; m > 0 && len(next) >= m {
				break
			}
			if !slices.Contains(next, k) {
				next = append(next, k)
			}
		}
	}
	return s.set.Commit(next, reason)
}

// creatable reports why text cannot be created, or nil.
func (s *state[K]) creatable(want string) error {
	want = strings.TrimSpace(want)
	switch {
	case s.r.OnCreate == nil:
		return fmt.Errorf("combobox creates no items")
	case core.Untracked(s.cx, s.disabled):
		return fmt.Errorf("combobox is disabled")
	case core.Untracked(s.cx, s.comp.ReadOnly):
		return fmt.Errorf("combobox is read-only")
	case utf8.RuneCountInString(want) < max(s.createMin, 1):
		return fmt.Errorf("combobox creates items of %d characters or more", max(s.createMin, 1))
	case core.Untracked(s.cx, s.full):
		return fmt.Errorf("combobox allows %d selected options", s.r.MaxSelected)
	}
	fold := text.Fold(want)
	for _, it := range core.Untracked(s.cx, s.items) {
		if text.Fold(s.label(it)) == fold {
			return fmt.Errorf("combobox has an item %q", s.label(it))
		}
	}
	return nil
}

// canCreate reports whether the text names no item and OnCreate may make
// one. Tracked.
func (s *state[K]) canCreate() bool {
	if s.r.OnCreate == nil || s.disabled() || s.comp.ReadOnly() || s.full() {
		return false
	}
	want := strings.TrimSpace(s.input.Get())
	if utf8.RuneCountInString(want) < max(s.createMin, 1) {
		return false
	}
	fold := text.Fold(want)
	for _, it := range s.items() {
		if text.Fold(s.label(it)) == fold {
			return false
		}
	}
	return true
}

// create runs OnCreate for the input's text.
func (s *state[K]) create(reason behavior.Reason) error {
	if err := s.creatable(s.input.Peek()); err != nil {
		return err
	}
	if !s.createAction.Start(reason, s.afterCreate) {
		return primitive.ErrPending
	}
	return nil
}

// runCreate is the create action: OnCreate for the input's text.
func (s *state[K]) runCreate(_ *primitive.Details, done func(error)) {
	want := strings.TrimSpace(s.input.Peek())
	s.r.OnCreate(want, func(k K, err error) {
		if err == nil {
			s.mu.Lock()
			s.created = k
			s.mu.Unlock()
		}
		done(err)
	})
}

// afterCreate selects the key OnCreate made once the action succeeded.
func (s *state[K]) afterCreate(d *primitive.Details, err error) {
	if err != nil || d.Canceled() {
		return
	}
	s.mu.Lock()
	k := s.created
	s.mu.Unlock()
	want := strings.TrimSpace(s.input.Peek())
	if err := s.choose(k, ReasonCreate); err != nil {
		return
	}
	found := false
	s.cx.Untrack(func() { _, found = s.find(k) })
	if !found && !s.set.Multiple() {
		s.input.Set(want, ReasonCreate)
	}
}

func (s *state[K]) agentEntries() ([]agent.Item, []K) {
	all := s.items()
	items := make([]agent.Item, len(all))
	keys := make([]K, len(all))
	for i, it := range all {
		items[i] = agent.Item{Value: s.set.Format(it.Value), Label: s.label(it), Disabled: it.Disabled}
		keys[i] = it.Value
	}
	return items, keys
}
