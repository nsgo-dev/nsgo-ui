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
// Options render as children, or from Items: a VirtualList renders the rows
// near its viewport, the keys still reaching every option, and each
// option reports its position and the set's size. Group and GroupLabel
// group options; ItemIndicator and ItemIcon go inside an Option.
//
// The VirtualList renders base.List, without its selection and keys,
// which stay nsgo-ui's. Every part shows its slot ("listbox",
// "listbox-item", "listbox-item-indicator", "listbox-item-icon",
// "listbox-group", "listbox-group-label", "listbox-list"); the Root shows
// "orientation", and an Option and the parts inside it "selected",
// "disabled" and "highlighted".
//
// Agents read the value (the selected key's name, or a list of them when
// Multiple), the options as Items, and act with "setValue", "toggle" and
// "clear".
package listbox

import (
	"fmt"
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
	// virt is the mounted VirtualList's virtualizer.
	virt *core.Signal[*behavior.Virtualizer]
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
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "listbox",
		Slot:      primitive.Slot("listbox", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleListbox,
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
		virt:    core.NewSignalFunc[*behavior.Virtualizer](cx, nil, func(a, b *behavior.Virtualizer) bool { return a == b }),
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
	if r.VirtualFocus {
		v = s.lb.Host(cx, v)
		v.Focusable = func() bool { return !comp.Disabled() }
	}
	orientation := []string{primitive.DataValue(primitive.DataOrientation, r.Orientation.String())}
	return comp.Root(primitive.Part{
		Scope:           cx,
		MultiSelectable: r.Multiple,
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
		v.ScrollToIndex(index, core.ScrollAlignNearest, false)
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
		return v.Visible()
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

// position returns the 1-based place of option k among the options shown
// and their number, or 0 and 0 when it does not show. Tracked.
func (s *state[K]) position(k K) (int, int) {
	opts := s.options()
	i := slices.IndexFunc(opts, func(r behavior.ListRow[K]) bool { return r.Key == k })
	if i < 0 {
		return 0, 0
	}
	return i + 1, len(opts)
}

// Option is one selectable item of the Root it is inside. Its View defaults
// to RoleOption; View.Label names it for typeahead and agents (the key's name
// when empty) and View.Disabled keeps it from being focused by the arrow keys
// and selected. It shows the "highlighted" data state while highlighted,
// styled Focused too in virtual focus.
//
// Inside a VirtualList, which renders some options only, it tells
// assistive technology its position and the set's size ("3 of 600") as its
// description.
type Option[K comparable] struct {
	View core.View
	// Value is the option's key.
	Value K
}

// Render implements core.Node.
func (o Option[K]) Render(cx *core.Scope) core.Node {
	s := use[K](cx, "Option")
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
		Description: func() string {
			if s.virt.Get() == nil {
				return ""
			}
			if i, n := s.position(o.Value); i > 0 {
				return fmt.Sprintf("%d of %d", i, n)
			}
			return ""
		},
	}.Bind(v)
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

// VirtualList renders the Root's Items as rows of a core.List near its
// viewport (behavior.Virtualizer): an option the keys move to is scrolled
// into view and focused as it renders, the Tab stop stays rendered while
// scrolled away, and the list scrolled near its end runs the Root's
// OnLoadMore. Row builds an option's row, usually an Option; Heading,
// when set, a group's.
type VirtualList[K comparable] struct {
	View core.List
	// Row builds the row of item; row.Kept reports a copy rendered outside
	// the window so the keyboard reaches it, which needs a TestID of its
	// own.
	Row     func(cx *core.Scope, item Item[K], row behavior.VirtualRow) core.Node
	Heading func(cx *core.Scope, group string) core.Node
	// EstimatedSize is a row's expected size before it is measured; 40
	// when 0. Overscan keeps that many rows around the Tab stop rendered.
	EstimatedSize core.Points
	Overscan      int
}

// Render implements core.Node.
func (l VirtualList[K]) Render(cx *core.Scope) core.Node {
	s := use[K](cx, "VirtualList")
	v := behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
		Count:         func() int { return len(s.lb.Rows()) },
		Key:           func(i int) any { return s.lb.Rows()[i].ID() },
		EstimatedSize: l.EstimatedSize,
		Overscan:      max(l.Overscan, 1),
		Keep:          func() []int { return []int{s.lb.StopIndex()} },
		OnEnd:         s.r.OnLoadMore,
		Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
			rows := core.Untracked(cx, s.lb.Rows)
			i := core.Untracked(cx, row.Index)
			if i < 0 || i >= len(rows) {
				return nil
			}
			r := rows[i]
			switch r.Kind {
			case behavior.ListRowGroup:
				if l.Heading != nil {
					return l.Heading(cx, r.Label)
				}
				return nil
			case behavior.ListRowSeparator:
				return nil
			}
			items := core.Untracked(cx, s.items)
			if l.Row == nil || r.Item >= len(items) {
				return nil
			}
			return l.Row(cx, items[r.Item], row)
		},
	})
	s.virt.Set(v)
	cx.Cleanup(func() {
		if s.virt.GetUntracked() == v {
			s.virt.Set(nil)
		}
	})
	return renderList(cx, v.List(l.View))
}

// renderList renders vl, the list the Virtualizer made, as a base.List
// without a Selection, which holds no keys of its own: the listbox's keys,
// selection and focus stay nsgo-ui's, whose options base.List cannot
// disable, group or focus one by one. The fields of vl base.List takes no
// field for (the viewable items, the load-more threshold, a horizontal
// list) are adopted into the core.List it makes.
func renderList(cx *core.Scope, vl core.List) core.Node {
	out, ok := base.List{
		Count: vl.Count, Key: vl.Key, Row: vl.Row, EstimatedSize: vl.EstimatedSize, Gap: vl.Gap,
		Header: vl.Header, Footer: vl.Footer, Empty: vl.Empty, OnLoadMore: vl.OnLoadMore, Ref: vl.Ref,
		ListClass: vl.Class, ListStyle: vl.Style, ListStyleFunc: vl.StyleFunc,
		Style: core.Style{FlexShrink: core.Shrink(1)},
		Hooks: base.Hooks{PartStates: primitive.SlotStates(primitive.Slot("listbox", "list"))},
	}.Render(cx).(core.View)
	if !ok || len(out.Children) == 0 {
		panic("listbox: base.List did not render a view around its list")
	}
	inner, ok := out.Children[0].(core.List)
	if !ok {
		panic("listbox: base.List did not render a core.List")
	}
	// The visible rows are what a point of shows, as the Virtualizer
	// reads them, not only those all in view.
	inner.ViewabilityConfig = vl.ViewabilityConfig
	inner = primitive.AdoptList(inner, vl, "Count", "Key", "Row", "EstimatedSize", "Gap", "Header", "Footer",
		"Empty", "OnLoadMore", "Ref", "Class", "Style", "StyleFunc")
	out.Children = append([]core.Node{inner}, out.Children[1:]...)
	return out
}
