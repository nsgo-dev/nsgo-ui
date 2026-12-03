// Package listbox is a headless, always-visible list of selectable options.
//
// A Root holds the selected keys and registers a "listbox" component with the
// active agent.Bridge; each Option inside it is one selectable item:
//
//	listbox.Root[string]{
//		Multiple: true,
//		View: core.View{Label: "Fruit", Children: []core.Node{
//			listbox.Option[string]{Value: "apple", View: core.View{Label: "Apple", ...}},
//			listbox.Option[string]{Value: "pear", View: core.View{Label: "Pear", ...}},
//		}},
//	}
//
// Options form one Tab stop moved with the arrow keys along the Orientation
// (Up and Down, or Left and Right mirrored in RTL), Home, End, Page Up and
// Page Down (PageSize options, 10 by default) and by typing an option's
// label. With VirtualFocus the keyboard focus stays on the Root, which marks
// the highlighted option instead (active descendant). A single selection
// follows the arrows, and Enter, Space or a press select; with Deselectable
// they clear the selected option. A multiple selection keeps the
// highlight apart: Enter, Space or a press toggle an option, Shift with an
// arrow, Page Up, Page Down, Home, End or a press extends a range from the
// last toggled option (as do mod+Shift+Home and mod+Shift+End), and mod+A
// selects every enabled option, or clears them when all are selected.
// Disabled options are skipped and cannot be selected; ReadOnly keeps them
// reachable but unchanged.
//
// Options render as children, or from Items: a VirtualList renders them as
// the rows of a base.List near its viewport, which is then the listbox,
// the Root a group around it. base.List chooses its rows (base.Selection),
// moves its cursor with the keys and typeahead and tells each option's
// position and the set's size; the Root keeps the value, its Reason and
// source, and cancelable changes. Group and GroupLabel group options;
// ItemIndicator and ItemIcon go inside an Option.
//
// Every part shows its slot ("listbox", "listbox-item",
// "listbox-item-indicator", "listbox-item-icon", "listbox-group",
// "listbox-group-label", "listbox-list"); the Root and the VirtualList show
// "orientation", and an Option and the parts inside it "selected",
// "disabled" and "highlighted".
//
// Agents read the value (the selected key's name, or a list of them when
// Multiple), the options as Items, and act with "setValue", "toggle" and
// "clear".
package listbox

import (
	"cmp"
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/pick"
	"github.com/oneo-me/nsgo-ui/primitive"
)

var rootKey = core.NewKey[any]("nsgo-ui/listbox.root", nil)

// Orientation is the direction the options lie in and the arrow keys move
// along.
type Orientation uint8

const (
	// Vertical moves on Up and Down.
	Vertical Orientation = iota
	// Horizontal moves on Left and Right, mirrored in RTL layouts.
	Horizontal
)

func (o Orientation) String() string {
	if o == Horizontal {
		return "horizontal"
	}
	return "vertical"
}

// Item is one option of a listbox whose options are data, as a
// VirtualList renders them.
type Item[K comparable] struct {
	Value K
	// Label names the option for typeahead and agents; the key's name
	// when empty.
	Label    string
	Disabled bool
	// Group is the heading of the group the option is in: options next to
	// one another with the same Group form one group, which a
	// VirtualList's Heading shows above them.
	Group string
}

// Root is a listbox of options keyed by K. Its View defaults to RoleListbox;
// View.Label names it for agents and View.Disabled disables every option.
type Root[K comparable] struct {
	View core.View
	// Value makes the selection controlled; OnValueChange must store
	// accepted values. A single selection holds at most one key.
	Value func() []K
	// DefaultValue is the initial selection when Value is nil.
	DefaultValue []K
	// OnValueChange runs before each change; Details.Cancel keeps the value.
	OnValueChange func(value []K, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value []K, details *primitive.Details)
	// Controller, when set, reads and sets the selection from outside.
	Controller *primitive.StateController[[]K]
	// Name is what an enclosing form.Root submits each selected key under;
	// empty takes the enclosing field.Root's Name.
	Name string
	// ReadOnly keeps the options focusable but stops a person or an agent
	// from changing the selection.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps disabled options reachable with the arrow
	// keys; they still cannot be selected.
	FocusableWhenDisabled bool
	// Multiple allows several selected options.
	Multiple bool
	// Deselectable lets a press, Enter or Space on the selected option of a
	// single selection clear it.
	Deselectable bool
	// Loop wraps arrow navigation from the last option to the first.
	Loop bool
	// Orientation is Vertical by default.
	Orientation Orientation
	// VirtualFocus keeps the keyboard focus on the Root, a Tab stop, and
	// marks the highlighted option Focused with the "highlighted" data
	// state, as an active descendant; screen readers hear its label.
	VirtualFocus bool
	// PageSize is how many options Page Up and Page Down move; 10 when 0.
	PageSize int
	// Items, or ItemsFunc when non-nil, are every option ahead of
	// rendering, as a VirtualList needs; without them the options are the
	// Options rendered inside the Root, in tree order.
	Items     []Item[K]
	ItemsFunc func() []Item[K]
	// OnLoadMore runs as the keys reach the last option or a VirtualList
	// scrolls near its end, once per number of options: the moment to
	// load more.
	OnLoadMore func()
	// Format names a key for agents; fmt.Sprint when nil.
	Format func(K) string
}

type entry[K comparable] struct {
	ref      *core.Ref
	key      K
	label    func() string
	disabled func() bool
}

type state[K comparable] struct {
	cx      *core.Scope
	r       Root[K]
	comp    *primitive.Component
	set     *pick.Set[K]
	lb      *behavior.Listbox[K]
	entries []*entry[K]
	version *core.Signal[int]
	// virt is the mounted VirtualList's list of rows, sel its selection
	// and listRef the listbox it renders.
	virt    *core.Signal[*core.Ref]
	sel     *base.Selection
	listRef *core.Ref
	// mods are the modifiers of the press picking an option.
	mods core.Modifiers
}

func use[K comparable](cx *core.Scope, part string) *state[K] {
	s, ok := rootKey.Use(cx).(*state[K])
	if !ok {
		panic("listbox: " + part + " must be inside a listbox.Root of the same key type")
	}
	return s
}

// Render implements core.Node.
func (r Root[K]) Render(cx *core.Scope) core.Node {
	v := r.View
	v.Ref = primitive.RefOr(v.Ref)
	// With Items the VirtualList is the listbox, and the Root a group
	// around it.
	data := r.Items != nil || r.ItemsFunc != nil
	role := core.RoleListbox
	if data {
		role = core.RoleGroup
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "listbox",
		Slot:      primitive.Slot("listbox", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      role,
		Disabled:  v.Disabled,
		ReadOnly:  r.ReadOnly,
		Closed:    true,

		FocusableWhenDisabled: r.FocusableWhenDisabled,
	})
	s := &state[K]{
		cx:      cx,
		r:       r,
		comp:    comp,
		version: core.NewSignal(cx, 0),
		virt:    core.NewSignalFunc[*core.Ref](cx, nil, func(a, b *core.Ref) bool { return a == b }),
		listRef: new(core.Ref),
		set: pick.New(cx, pick.Options[K]{
			Kind:     "listbox",
			Value:    r.Value,
			Default:  r.DefaultValue,
			OnChange: r.OnValueChange,
			Multiple: r.Multiple,
			Disabled: comp.Disabled,
			ReadOnly: comp.ReadOnly,
			OnCommit: r.OnValueCommit,
			Format:   r.Format,
		}),
	}
	focus := behavior.ListFocusReal
	if r.VirtualFocus {
		focus = behavior.ListFocusVirtual
	}
	s.lb = behavior.NewListbox(cx, behavior.ListboxOptions[K]{
		Items:                 s.listItems,
		Focus:                 focus,
		Loop:                  r.Loop,
		Horizontal:            r.Orientation == Horizontal,
		PageSize:              r.PageSize,
		FocusableWhenDisabled: r.FocusableWhenDisabled,
		Announce:              true,
		OnHighlight:           s.highlighted,
		OnSelect:              s.pick,
		OnEnd:                 r.OnLoadMore,
		Reveal:                s.reveal,
		Visible:               s.visible,
		KeyHandler:            primitive.KeyHandler,
	})
	r.Controller.Attach(cx, s.set.State)
	primitive.RegisterState(comp, s.set.State, primitive.FormValue{Name: r.Name, Focus: s.focusFirst})
	rootKey.Provide(cx, s)
	s.set.Register(comp, pick.Agent[K]{
		Entries: s.agentEntries,
		State: func() map[string]any {
			return map[string]any{"orientation": r.Orientation.String()}
		},
	})
	s.followSelection()

	v.Children = append(slices.Clip(v.Children), s.lb.Keys(), s.keys())
	if r.VirtualFocus && !data {
		v = s.lb.Host(cx, v)
		v.Focusable = func() bool { return !comp.Disabled() }
	}
	orientation := []string{primitive.DataValue(primitive.DataOrientation, r.Orientation.String())}
	return comp.Root(primitive.Part{
		Scope:           cx,
		MultiSelectable: r.Multiple && !data,
		ReadOnly:        comp.ReadOnly,
		PartStates:      func() core.PartStates { return core.PartStates{Data: orientation} },
	}.Bind(v))
}

// items returns the options: Items, or the rendered Options in tree order.
// Tracked.
func (s *state[K]) items() []Item[K] {
	switch {
	case s.r.ItemsFunc != nil:
		return s.r.ItemsFunc()
	case s.r.Items != nil:
		return s.r.Items
	}
	s.version.Get()
	sorted := s.sorted()
	out := make([]Item[K], 0, len(sorted))
	for _, e := range sorted {
		if slices.ContainsFunc(out, func(it Item[K]) bool { return it.Value == e.key }) {
			continue
		}
		out = append(out, Item[K]{Value: e.key, Label: e.label(), Disabled: e.disabled()})
	}
	return out
}

func (s *state[K]) label(it Item[K]) string {
	if it.Label != "" {
		return it.Label
	}
	return s.set.Format(it.Value)
}

func (s *state[K]) listItems() []behavior.ListItem[K] {
	items := s.items()
	disabled := s.comp.Disabled()
	out := make([]behavior.ListItem[K], len(items))
	for i, it := range items {
		out[i] = behavior.ListItem[K]{Key: it.Value, Label: s.label(it), Disabled: it.Disabled || disabled, Group: it.Group}
	}
	return out
}

func (s *state[K]) sorted() []*entry[K] {
	out := slices.Clone(s.entries)
	slices.SortStableFunc(out, func(a, b *entry[K]) int {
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

// bump refilters the rendered Options once they are in place.
func (s *state[K]) bump() {
	if !s.cx.Disposed() {
		s.version.Update(func(n int) int { return n + 1 })
	}
}

// options returns the option rows shown. Tracked.
func (s *state[K]) options() []behavior.ListRow[K] {
	var out []behavior.ListRow[K]
	for _, r := range s.lb.Rows() {
		if r.Kind == behavior.ListRowOption {
			out = append(out, r)
		}
	}
	return out
}

func (s *state[K]) enabledKeys() []K {
	var keys []K
	for _, r := range core.Untracked(s.cx, s.options) {
		if !r.Disabled {
			keys = append(keys, r.Key)
		}
	}
	return keys
}

func (s *state[K]) disabled(k K) bool {
	for _, r := range s.lb.Rows() {
		if r.Kind == behavior.ListRowOption && r.Key == k {
			return r.Disabled
		}
	}
	return true
}

// followSelection keeps the first selected option highlighted while the
// keyboard is elsewhere, so Tab enters on it.
func (s *state[K]) followSelection() {
	s.cx.Effect(func() {
		sel := s.set.State.Get()
		focused := s.lb.Focused()
		rows := s.lb.Rows()
		s.cx.Untrack(func() {
			if focused || len(sel) == 0 {
				return
			}
			if k, ok := s.lb.Highlighted(); ok && slices.Contains(sel, k) {
				return
			}
			for _, r := range rows {
				if r.Kind == behavior.ListRowOption && slices.Contains(sel, r.Key) && s.lb.Highlight(r.Key, behavior.ReasonProgrammatic) {
					return
				}
			}
		})
	})
}

// highlighted moves the keyboard cursor and, for a single selection the
// arrows or typeahead move, the selection with the highlight.
func (s *state[K]) highlighted(k K, index int) {
	if index < 0 {
		return
	}
	s.set.Sel.SetCursor(k)
	if s.set.Multiple() || s.lb.Reason() != behavior.ReasonListNavigation || core.Untracked(s.cx, func() bool { return s.disabled(k) }) {
		return
	}
	_ = s.set.Select(k, behavior.ReasonListNavigation)
}

// pick selects or toggles k as a press, Enter or Space does.
func (s *state[K]) pick(k K, reason behavior.Reason) {
	mods := s.mods
	s.mods = core.Modifiers{}
	if reason == behavior.ReasonSelect {
		reason = behavior.ReasonItemPress
	}
	switch {
	case !s.set.Multiple() && s.r.Deselectable && s.set.Has(k):
		_ = s.set.Clear(reason)
	case !s.set.Multiple():
		_ = s.set.Select(k, reason)
	case mods.Shift:
		_ = s.set.Range(s.enabledKeys(), k, reason)
	default:
		_ = s.set.Toggle(k, reason)
	}
}

func (s *state[K]) reveal(index int) {
	if v := s.virt.GetUntracked(); v != nil {
		v.ScrollToIndex(index, false)
		return
	}
	rows := s.lb.Rows()
	if index < 0 || index >= len(rows) {
		return
	}
	for _, e := range s.entries {
		if e.key == rows[index].Key {
			e.ref.Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest, Horizontal: core.ScrollAlignNearest})
			return
		}
	}
}

func (s *state[K]) visible() (int, int) {
	if v := s.virt.Get(); v != nil {
		if first, last, ok := v.ListShownRows(); ok {
			return first, last
		}
	}
	return -1, -1
}

// keys binds Space in virtual focus and, for a multiple selection, the
// range and select-all keys while the keyboard is in the list.
func (s *state[K]) keys() core.Node {
	return core.Show{
		When: s.lb.Focused,
		Then: func(cx *core.Scope) core.Node {
			opts := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
			bind := func(key string, fn func()) { cx.OnKeyWith(key, opts, primitive.KeyHandler(cx, fn)) }
			if s.r.VirtualFocus {
				bind("space", func() { s.lb.Select(behavior.ReasonItemPress) })
			}
			if !s.set.Multiple() {
				return nil
			}
			extend := func(move func() bool) func() {
				return func() {
					if move() {
						var (
							k  K
							ok bool
						)
						cx.Untrack(func() { k, ok = s.lb.Highlighted() })
						if ok {
							_ = s.set.Range(s.enabledKeys(), k, behavior.ReasonListNavigation)
						}
					}
				}
			}
			step := func(st behavior.RovingStep) func() bool { return func() bool { return s.lb.Move(st) } }
			back, fwd := "up", "down"
			if s.r.Orientation == Horizontal {
				back, fwd = "left", "right"
			}
			rtl := cx.Env().RTL
			flip := func(st behavior.RovingStep) behavior.RovingStep {
				if s.r.Orientation != Horizontal || !core.Untracked(cx, rtl) {
					return st
				}
				if st == behavior.StepNext {
					return behavior.StepPrevious
				}
				return behavior.StepNext
			}
			bind("shift+"+back, extend(func() bool { return s.lb.Move(flip(behavior.StepPrevious)) }))
			bind("shift+"+fwd, extend(func() bool { return s.lb.Move(flip(behavior.StepNext)) }))
			bind("shift+pageup", extend(func() bool { return s.lb.MovePage(-1) }))
			bind("shift+pagedown", extend(func() bool { return s.lb.MovePage(1) }))
			for _, mod := range []string{"shift+", "mod+shift+"} {
				bind(mod+"home", extend(step(behavior.StepFirst)))
				bind(mod+"end", extend(step(behavior.StepLast)))
			}
			cx.OnKeyWith("mod+a", core.KeyOptions{When: core.KeyNotEditing}, primitive.KeyHandler(cx, s.toggleAll))
			return nil
		},
	}
}

// toggleAll selects every enabled option or, when they all are selected,
// clears them.
func (s *state[K]) toggleAll() {
	keys := s.enabledKeys()
	sel := s.set.State.Peek()
	all := len(keys) > 0
	for _, k := range keys {
		if !slices.Contains(sel, k) {
			all = false
			break
		}
	}
	// Options that are not enabled keep their state.
	next := slices.DeleteFunc(slices.Clone(sel), func(k K) bool { return slices.Contains(keys, k) })
	if !all {
		next = append(keys, next...)
	}
	_ = s.set.Commit(next, behavior.ReasonKeyboard)
}

// focusFirst focuses the first selected option, or else the first enabled
// one, as a form showing the listbox invalid does; the Root itself in
// virtual focus.
func (s *state[K]) focusFirst() {
	if s.r.VirtualFocus {
		s.comp.Ref().Focus()
		return
	}
	sel := s.set.State.Peek()
	opts := core.Untracked(s.cx, s.options)
	for _, r := range opts {
		if slices.Contains(sel, r.Key) && s.lb.Focus(r.Key) {
			return
		}
	}
	for _, r := range opts {
		if s.lb.Focus(r.Key) {
			return
		}
	}
}

func (s *state[K]) agentEntries() ([]agent.Item, []K) {
	all := core.Untracked(s.cx, s.items)
	disabled := core.Untracked(s.cx, s.comp.Disabled)
	items := make([]agent.Item, len(all))
	keys := make([]K, len(all))
	for i, it := range all {
		items[i] = agent.Item{Value: s.set.Format(it.Value), Label: s.label(it), Disabled: it.Disabled || disabled}
		keys[i] = it.Value
	}
	return items, keys
}

// Option is one selectable item of the Root it is inside. Its View defaults
// to RoleOption; View.Label names it for typeahead and agents (the key's name
// when empty) and View.Disabled keeps it from being focused by the arrow keys
// and selected. It shows the "highlighted" data state while highlighted,
// styled Focused too in virtual focus.
//
// Inside a VirtualList's row it is the content of the option base.List
// makes: the row is what assistive technology hears, takes the focus and
// presses, and the Item's Label and Disabled name and disable it, while
// the Option's View shows the option's states (its own role, label and
// press handlers are not used).
type Option[K comparable] struct {
	View core.View
	// Value is the option's key.
	Value K
}

// Render implements core.Node.
func (o Option[K]) Render(cx *core.Scope) core.Node {
	s := use[K](cx, "Option")
	if rowKey.Use(cx) {
		return o.content(cx, s)
	}
	e := &entry[K]{
		ref:      primitive.RefOr(o.View.Ref),
		key:      o.Value,
		label:    primitive.LabelOf(o.View, s.set.Format(o.Value)),
		disabled: o.View.Disabled,
	}
	if e.disabled == nil {
		e.disabled = func() bool { return false }
	}
	s.entries = append(s.entries, e)
	cx.Post(s.bump)
	cx.Cleanup(func() {
		s.entries = slices.DeleteFunc(s.entries, func(x *entry[K]) bool { return x == e })
		s.cx.Post(s.bump)
	})

	selected := func() bool { return s.set.Has(o.Value) }
	pick.ProvideItem(cx, &pick.Item{
		Selected:    selected,
		Highlighted: func() bool { return s.lb.IsHighlighted(o.Value) },
		Disabled:    func() bool { return s.disabled(o.Value) },
		Label:       e.label,
	})
	v := o.View
	v.Ref = e.ref
	v.OnPress = primitive.Chain(func(ev core.PressEvent) { s.mods = ev.Modifiers }, v.OnPress)
	v = s.lb.Item(cx, v, o.Value)
	item := pick.UseItem(cx, "listbox: Option")
	return primitive.Part{
		Slot:          primitive.Slot("listbox", "item"),
		PartStates:    item.States,
		Scope:         cx,
		ReadOnly:      s.comp.ReadOnly,
		Role:          core.RoleOption,
		LabelFunc:     e.label,
		Selected:      selected,
		SelectionItem: func() bool { return true },
	}.Bind(v)
}

// content renders the Option as the content of a VirtualList's row, which
// base.List makes the option: what assistive technology hears, presses
// and the focus are the row's, and the content shows the option's states.
func (o Option[K]) content(cx *core.Scope, s *state[K]) core.Node {
	label := primitive.LabelOf(o.View, s.set.Format(o.Value))
	pick.ProvideItem(cx, &pick.Item{
		Selected: func() bool { return s.set.Has(o.Value) },
		Highlighted: func() bool {
			return s.sel != nil && s.sel.Cursor() == any(o.Value)
		},
		Disabled: func() bool { return s.disabled(o.Value) },
		Label:    label,
	})
	item := pick.UseItem(cx, "listbox: Option")
	v := o.View
	v.Role, v.NoFocus = core.RoleNone, true
	v.Label, v.LabelFunc, v.OnPress = "", nil, nil
	return primitive.Part{Slot: primitive.Slot("listbox", "item"), PartStates: item.States}.Bind(v)
}

// ItemIndicator marks the selected state of the Option it is inside, as a
// check mark: it renders while the option is selected, or always with
// KeepMounted, styled by the option's states (Selected, Disabled, Focused
// and "highlighted"). Assistive technology skips it and hears the
// option's own state.
type ItemIndicator struct {
	View        core.View
	KeepMounted bool
}

// Render implements core.Node.
func (i ItemIndicator) Render(cx *core.Scope) core.Node {
	return pick.UseItem(cx, "listbox: ItemIndicator").Indicator(slot(i.View, "item-indicator"), i.KeepMounted)
}

// ItemIcon is a decorative picture inside an Option, styled by the
// option's states and skipped by assistive technology.
type ItemIcon struct {
	View core.View
}

// Render implements core.Node.
func (i ItemIcon) Render(cx *core.Scope) core.Node {
	return pick.UseItem(cx, "listbox: ItemIcon").Icon(slot(i.View, "item-icon"))
}

// slot returns v showing the slot of the listbox's part.
func slot(v core.View, part string) core.View {
	v.PartStates = primitive.MergeStates(primitive.SlotStates(primitive.Slot("listbox", part)), v.PartStates)
	return v
}

var groupKey = core.NewKey[*core.Ref]("nsgo-ui/listbox.group", nil)

// Group is a RoleGroup of options named by the GroupLabel inside it.
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	label := new(core.Ref)
	groupKey.Provide(cx, label)
	v := g.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelledBy = []*core.Ref{label}
	}
	return primitive.Part{Slot: primitive.Slot("listbox", "group"), Role: core.RoleGroup}.Bind(v)
}

// GroupLabel is the visible heading of a Group, which it names, or of the
// options under it in a VirtualList's Heading.
type GroupLabel struct {
	View core.View
}

// Render implements core.Node.
func (g GroupLabel) Render(cx *core.Scope) core.Node {
	v := slot(g.View, "group-label")
	if v.Ref == nil {
		v.Ref = groupKey.Use(cx)
	}
	return v
}

// VirtualList renders the Root's Items as the rows of a base.List, which
// builds only those near its viewport and is the listbox itself: its rows
// are the options, which it chooses (base.Selection), moves its cursor
// through with the keys and typeahead, and tells assistive technology
// their position and the set's size ("3 of 600"); a group's heading and a
// separator are rows it passes over. The row holding the keyboard focus
// stays built however far the list scrolls, and the list scrolled near
// its end, or the keys reaching its last option, run the Root's
// OnLoadMore. Row builds the content of an option's row, usually an
// Option, which then styles the row's content by its states; Heading,
// when set, a group's.
//
// The Root's orientation, Loop, PageSize, Deselectable and
// FocusableWhenDisabled apply. Without VirtualFocus the focus moves onto
// the rows; with it the list keeps the focus and marks the cursor's row.
type VirtualList[K comparable] struct {
	// View is the list of rows: its Class, Style, StyleFunc, Ref, Gap,
	// Header, Footer, Empty, LoadMoreThreshold, OnViewableItemsChange and
	// ViewabilityConfig go to base.List, its TestID to the listbox around
	// the rows, and the core.List fields base.List takes no field for to
	// the core.List it makes.
	View core.List
	// Row builds the content of item's row. row.Kept is always false: the
	// row holding the focus is the list's own row, kept built.
	Row     func(cx *core.Scope, item Item[K], row behavior.VirtualRow) core.Node
	Heading func(cx *core.Scope, group string) core.Node
	// EstimatedSize is a row's expected size before it is measured; 40
	// when 0.
	EstimatedSize core.Points
	// Overscan is ignored: base.List builds the rows near its viewport and
	// keeps the focused one.
	//
	// Deprecated: base.List decides which rows it builds.
	Overscan int
	// ItemClass and ItemStyle are every row's, around Row's content.
	ItemClass string
	ItemStyle core.Style
}

var rowKey = core.NewKey[bool]("nsgo-ui/listbox.row", false)

// Render implements core.Node.
func (l VirtualList[K]) Render(cx *core.Scope) core.Node {
	s := use[K](cx, "VirtualList")
	sel := base.NewSelection(cx, s.r.Multiple)
	s.sel = sel
	ref := l.View.Ref
	if ref == nil {
		ref = new(core.Ref)
	}
	s.virt.Set(ref)
	cx.Cleanup(func() {
		if s.virt.GetUntracked() == ref {
			s.virt.Set(nil)
			s.sel = nil
		}
	})
	rows := s.lb.Rows
	cx.Effect(func() {
		s.set.State.Get()
		cx.Untrack(func() { s.holdValue(sel) })
	})
	key := func(i int) any {
		rs := rows()
		if i < 0 || i >= len(rs) {
			return nil
		}
		if r := rs[i]; r.Kind == behavior.ListRowOption {
			return r.Key
		}
		return rs[i].ID()
	}
	row := func(i int) (behavior.ListRow[K], bool) {
		rs := rows()
		if i < 0 || i >= len(rs) {
			return behavior.ListRow[K]{}, false
		}
		return rs[i], true
	}
	content := func(cx *core.Scope, r core.ListRow) core.Node {
		rowKey.Provide(cx, true)
		// A cell shows other rows as the list scrolls: its content builds
		// anew as the row it shows does.
		id := core.NewMemoFunc(cx, func() any { return key(r.Index()) }, func(a, b any) bool { return a == b })
		return core.Dynamic(func(cx *core.Scope) core.Node {
			id.Get()
			var out core.Node
			cx.Untrack(func() {
				lr, ok := row(r.Index())
				if !ok {
					return
				}
				switch lr.Kind {
				case behavior.ListRowGroup:
					if l.Heading != nil {
						out = l.Heading(cx, lr.Label)
					}
					return
				case behavior.ListRowSeparator:
					return
				}
				items := s.items()
				if l.Row == nil || lr.Item >= len(items) {
					return
				}
				out = l.Row(cx, items[lr.Item], behavior.VirtualRow{Index: r.Index, Key: lr.ID()})
			})
			return out
		})
	}
	vl := l.View
	list := base.List{
		ViewRef:   s.listRef,
		Count:     func() int { return len(rows()) },
		Key:       key,
		Row:       content,
		Selection: sel,
		Label:     core.Untracked(cx, s.comp.Label),
		RowLabel: func(i int) string {
			if r, ok := row(i); ok {
				return r.Label
			}
			return ""
		},
		Disabled: func(i int) bool {
			r, ok := row(i)
			return ok && r.Disabled || s.comp.Disabled()
		},
		RowKind: func(i int) base.ListRowKind {
			r, _ := row(i)
			switch r.Kind {
			case behavior.ListRowGroup:
				return base.ListRowGroup
			case behavior.ListRowSeparator:
				return base.ListRowSeparator
			}
			return base.ListRowOption
		},
		OnSelectionChange:     s.chosen,
		OnCursorChange:        func(any, base.ListChange) {},
		CursorApart:           s.r.Multiple,
		Deselectable:          s.r.Deselectable,
		FocusableWhenDisabled: s.r.FocusableWhenDisabled,
		FocusRows:             !s.r.VirtualFocus,
		Horizontal:            s.r.Orientation == Horizontal,
		Loop:                  s.r.Loop,
		PageSize:              cmp.Or(s.r.PageSize, 10),
		EstimatedSize:         cmp.Or(l.EstimatedSize, 40),
		Gap:                   vl.Gap,
		Header:                vl.Header,
		Footer:                vl.Footer,
		Empty:                 vl.Empty,
		OnLoadMore:            s.r.OnLoadMore,
		LoadMoreThreshold:     vl.LoadMoreThreshold,
		OnViewableItemsChange: vl.OnViewableItemsChange,
		ViewabilityConfig:     vl.ViewabilityConfig,
		Ref:                   ref,
		TestID:                vl.TestID,
		Style:                 core.Style{FlexShrink: core.Shrink(1)},
		ListClass:             vl.Class,
		ListStyle:             vl.Style,
		ListStyleFunc:         vl.StyleFunc,
		ItemClass:             l.ItemClass,
		ItemStyle:             l.ItemStyle,
		Hooks: base.Hooks{PartStates: primitive.MergeStates(primitive.SlotStates(primitive.Slot("listbox", "list")), func() core.PartStates {
			return core.PartStates{Data: []string{primitive.DataValue(primitive.DataOrientation, s.r.Orientation.String())}}
		})},
	}
	if s.r.OnLoadMore == nil && vl.OnLoadMore != nil {
		list.OnLoadMore = vl.OnLoadMore
	}
	return adoptList(cx, list, vl, s.r.Multiple)
}

// adoptList renders list, giving the listbox it is what base.List sets no
// field for (MultiSelectable) and the core.List it makes the fields of vl
// base.List takes none for.
func adoptList(cx *core.Scope, list base.List, vl core.List, multiple bool) core.Node {
	out, ok := list.Render(cx).(core.View)
	if !ok || len(out.Children) == 0 {
		panic("listbox: base.List did not render a view around its list")
	}
	out.MultiSelectable = multiple
	inner, ok := out.Children[0].(core.List)
	if !ok {
		panic("listbox: base.List did not render a core.List")
	}
	inner = primitive.AdoptList(inner, vl, "Count", "Key", "Row", "EstimatedSize", "Gap", "Header", "Footer", "Empty",
		"OnLoadMore", "LoadMoreThreshold", "OnViewableItemsChange", "ViewabilityConfig", "Horizontal", "Ref", "TestID",
		"Class", "Style", "StyleFunc")
	out.Children = append([]core.Node{inner}, out.Children[1:]...)
	return out
}

// chosen requests the keys sel holds, as the person chose them in the
// VirtualList, then has sel hold the value again: what a change the
// Root's OnValueChange canceled, or a read-only or disabled Root, kept.
func (s *state[K]) chosen(sel *base.Selection, c base.ListChange) {
	var next []K
	for _, k := range sel.Keys() {
		if k, ok := k.(K); ok {
			next = append(next, k)
		}
	}
	reason := behavior.ReasonItemPress
	switch c.Reason {
	case base.ListChangeNavigate, base.ListChangeTypeahead:
		reason = behavior.ReasonListNavigation
	case base.ListChangeSelectAll:
		reason = behavior.ReasonKeyboard
		// Options nothing chooses keep their state.
		enabled := s.enabledKeys()
		for _, k := range s.set.State.Peek() {
			if !slices.Contains(enabled, k) && !slices.Contains(next, k) {
				next = append(next, k)
			}
		}
	}
	src := agent.SourceKeyboard
	if c.Reason == base.ListChangePress {
		src = primitive.SourceOf(s.cx, c.Press)
	}
	agent.WithSource(s.cx, src, func() { _ = s.set.Commit(next, reason) })
	s.holdValue(sel)
}

// holdValue has sel hold the State's keys, keeping its cursor, and its
// anchor while it holds them already.
func (s *state[K]) holdValue(sel *base.Selection) {
	want := s.set.State.Peek()
	have := sel.Keys()
	if len(have) == len(want) && !slices.ContainsFunc(want, func(k K) bool { return !slices.Contains(have, any(k)) }) {
		return
	}
	cursor := sel.Cursor()
	keys := make([]any, len(want))
	for i, k := range want {
		keys[i] = k
	}
	if len(keys) == 0 {
		sel.Clear()
	} else {
		sel.Set(keys...)
	}
	if cursor != nil {
		sel.SetCursor(cursor)
	}
}
