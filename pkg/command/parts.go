package command

import (
	"reflect"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/internal/pick"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
)

var (
	pageKey = core.NewKey[string]("nsgo-ui/command.page", "")
	itemKey = core.NewKey[*entry]("nsgo-ui/command.item", nil)
)

// hide adds DisplayNone to style while hidden reports true.
func hide(style func() core.Style, hidden func() bool) func() core.Style {
	return func() core.Style {
		var s core.Style
		if style != nil {
			s = style()
		}
		if hidden() {
			s.Display = core.DisplayNone
		}
		return s
	}
}

// Input is the palette's search field. It keeps the focus while the
// navigation keys move the highlight; the Root owns its Value and OnChange
// runs after the Root has taken the text. Escape clears the text, then goes
// back a page; Backspace in the empty field goes back a page.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	in := i.View
	if in.Ref != nil {
		r.inputRef = in.Ref
		if r.dlg != nil {
			r.dlg.input = in.Ref
		}
	}
	in = primitive.Part{
		Ref:       r.inputRef,
		Role:      core.RoleCombobox,
		LabelFunc: r.comp.Label,
		Disabled:  r.disabled,
		Expanded:  func() bool { return true },
		OnFocus:   func() { r.focused.Set(true) },
		OnBlur:    func() { r.focused.Set(false) },
	}.BindInput(in)
	in.Value = r.query.Get
	in.OnChange = primitive.Chain(r.typed, in.OnChange)
	return in
}

// List is the listbox holding the Pages, Groups and Items; it is busy while
// Root.Loading reports true.
type List struct {
	View core.View
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	r := use(cx, "List")
	v := primitive.Part{Role: core.RoleListbox, LabelFunc: r.comp.Label}.Bind(l.View)
	if r.opts.Loading != nil {
		v.Busy = primitive.Any(r.opts.Loading, v.Busy)
	}
	return v
}

// Page holds the Items of one page and shows while it is the current one;
// Value names it for the Items opening it, empty for the first page. Its
// Items stay mounted on the other pages, so their shortcuts run. View.Label
// names the page for agents, which run its items as "Page > Label"; the
// label of an Item opening it when empty.
type Page struct {
	Value string
	View  core.View
}

// Render implements core.Node.
func (p Page) Render(cx *core.Scope) core.Node {
	r := use(cx, "Page")
	pageKey.Provide(cx, p.Value)
	if p.View.Label != "" || p.View.LabelFunc != nil {
		r.pageLabels[p.Value] = primitive.LabelOf(p.View, "")
		cx.Cleanup(func() { delete(r.pageLabels, p.Value) })
	}
	hidden := func() bool { return r.page() != p.Value }
	v := p.View
	v.Label, v.LabelFunc = "", nil
	v = primitive.Part{Hidden: hidden}.Bind(v)
	v.StyleFunc = hide(v.StyleFunc, hidden)
	return v
}

// Group holds related Items and hides while none of them matches the query.
// View.Label names it for screen readers and for agents, which can run its
// items as "Group > Label".
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	r := use(cx, "Group")
	gr := &group{label: primitive.LabelOf(g.View, "")}
	groupKey.Provide(cx, gr)
	hidden := func() bool {
		for _, e := range r.sorted() {
			if e.group == gr && r.matched(e) {
				return false
			}
		}
		return true
	}
	v := primitive.Part{Role: core.RoleGroup, Hidden: hidden}.Bind(g.View)
	v.StyleFunc = hide(v.StyleFunc, hidden)
	return v
}

// Separator is a line dividing Items or Groups, which assistive technology
// skips; it hides unless items that match the query show both before and
// after it on its page.
type Separator struct {
	View core.View
}

// Render implements core.Node.
func (s Separator) Render(cx *core.Scope) core.Node {
	r := use(cx, "Separator")
	page := pageKey.Use(cx)
	v := s.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	hidden := func() bool {
		if r.page() != page {
			return true
		}
		before, after := false, false
		for _, e := range r.listed() {
			if e.ref == nil {
				continue
			}
			if e.ref.Before(ref) {
				before = true
			} else {
				after = true
			}
		}
		return !before || !after
	}
	v = primitive.Part{Hidden: func() bool { return true }, NoFocus: true}.Bind(v)
	v.StyleFunc = hide(v.StyleFunc, hidden)
	return v
}

// Item is one command. View.Label names it for the filter, agents and
// screen readers, and View.Disabled keeps it from being highlighted or run.
// It is styled Focused, with the "highlighted" data attribute, while
// highlighted, Busy with the "pending" data attribute while its action
// runs and with "error" after it failed, and hidden while it does not
// match the query or its Page is not the current one. The pointer moving
// over it highlights it.
type Item struct {
	View core.View
	// Value identifies the command to OnSelect, the highlight and agents;
	// its label, or "Group > Label" inside a labelled Group, when empty.
	// Values must be unique within a Root.
	Value string
	// Keywords are more words the query matches the command by.
	Keywords []string
	// Shortcut is a key chord running the command while the item is
	// mounted, even while the query or the page hides it; inside a Dialog,
	// while the dialog is open. A Shortcut part shows it.
	Shortcut string
	// Page is the Page the command opens in place of running an action.
	Page string
	// OnSelect runs first when the command runs; Details.Cancel skips
	// Root.OnSelect, the action and the page, and keeps a Dialog open.
	OnSelect func(value string, details *primitive.Details)
	// OnAction runs after OnSelect, in place of Root.OnAction, and may
	// finish later: until it does the item is pending (busy, its presses
	// ignored) and a Dialog stays open, closing once it succeeds; a
	// failure leaves the item in the error state until it runs again.
	OnAction primitive.AsyncAction
}

// Render implements core.Node.
func (i Item) Render(cx *core.Scope) core.Node {
	r := use(cx, "Item")
	v := i.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	e := &entry{
		ref:      v.Ref,
		value:    i.Value,
		label:    primitive.LabelOf(v, i.Value),
		keywords: i.Keywords,
		group:    groupKey.Use(cx),
		page:     pageKey.Use(cx),
		opens:    i.Page,
		shortcut: i.Shortcut,
		onSelect: i.OnSelect,
		onAction: i.OnAction,
	}
	if e.value == "" {
		e.value = r.qualified(e)
	}
	hidden := func() bool { return !r.matched(e) }
	v = r.bindItem(cx, v, e, nil)
	v.AccessibilityElementsHidden = primitive.Any(hidden, v.AccessibilityElementsHidden)
	v.StyleFunc = hide(v.StyleFunc, hidden)
	e.disabled = v.Disabled
	r.add(cx, e)
	if e.shortcut != "" {
		r.shortcut(cx, e.shortcut, func() *entry { return e })
	}
	return v
}

// bindItem binds v as the view of command e: an option highlighted by the
// keys and the pointer, run by a press, with the parts inside reading it.
func (r *root) bindItem(cx *core.Scope, v core.View, e *entry, describe func() string) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	if e.data {
		ref := v.Ref
		r.dataRefs[e.value] = ref
		cx.Cleanup(func() {
			if r.dataRefs[e.value] == ref {
				delete(r.dataRefs, e.value)
			}
		})
	}
	highlighted := func() bool {
		cur := r.value.Get()
		return cur != "" && cur == e.value
	}
	label := e.label
	if v.Label != "" || v.LabelFunc != nil {
		label = primitive.LabelOf(v, e.value)
	}
	// A data command's row outlives the Entry it was made from as the
	// items change: it reads the current one of its value.
	cur := func() *entry { return e }
	if e.data {
		cur = func() *entry {
			for _, x := range r.tree.Get() {
				if x.value == e.value && x.empty == e.empty && !x.sep {
					return x
				}
			}
			return e
		}
	}
	userDisabled := v.Disabled
	disabled := func() bool {
		x := cur()
		return r.disabled() || x.data && x.src.Disabled || userDisabled != nil && userDisabled()
	}
	itemKey.Provide(cx, e)
	pick.ProvideItem(cx, &pick.Item{
		Highlighted: highlighted,
		Disabled:    disabled,
		Label:       label,
		Matches:     func() []text.Range { return r.matches(e) },
	})
	hover := func(core.MouseEvent) {
		if !core.Untracked(cx, disabled) && r.value.Peek() != e.value {
			r.value.Set(e.value, behavior.ReasonHover)
		}
	}
	v.OnMouseEnter = primitive.Chain(v.OnMouseEnter, hover)
	v.OnMouseMove = primitive.Chain(v.OnMouseMove, hover)
	v = primitive.Part{
		Scope:         cx,
		Role:          core.RoleOption,
		LabelFunc:     label,
		Description:   describe,
		Disabled:      disabled,
		Selected:      highlighted,
		SelectionItem: func() bool { return true },
		NoFocus:       true,
		PartStates: func() core.PartStates {
			if !highlighted() {
				return core.PartStates{}
			}
			return core.PartStates{Focused: true, Data: []string{"highlighted"}}
		},
		OnPress: func(core.PressEvent) { _, _ = r.run(core.Untracked(cx, cur), behavior.ReasonItemPress, false) },
	}.Bind(v)
	return r.action(e).Bind(v)
}

// ItemText shows the label of the Item it is inside, or Text's own
// content, with the parts the query matched in Match's style (bold when
// zero).
type ItemText struct {
	Text  core.Text
	Match core.Style
}

// Render implements core.Node.
func (i ItemText) Render(cx *core.Scope) core.Node {
	match := i.Match
	if reflect.ValueOf(match).IsZero() {
		match.FontWeight = core.FontWeightBold
	}
	return pick.UseItem(cx, "command: ItemText").Text(i.Text, match)
}

// ItemIcon is a decorative picture of the Item it is inside, styled by the
// item's states and skipped by assistive technology. Mirror flips it in
// right-to-left layouts, with the "mirror" data state, for arrows and
// chevrons.
type ItemIcon struct {
	View   core.View
	Mirror bool
}

// Render implements core.Node.
func (i ItemIcon) Render(cx *core.Scope) core.Node {
	it := pick.UseItem(cx, "command: ItemIcon")
	v := i.View
	if i.Mirror {
		env := cx.Env()
		style := v.StyleFunc
		v.StyleFunc = func() core.Style {
			s := v.Style
			if style != nil {
				s = style()
			}
			if env.RTL() {
				s = s.Merge(core.Style{Transform: core.Transform{ScaleX: -1, ScaleY: 1}})
			}
			return s
		}
		v.PartStates = mergeData(v.PartStates, func() []string {
			if env.RTL() {
				return []string{"mirror"}
			}
			return nil
		})
	}
	return it.Icon(v)
}

// Shortcut shows the Item's Shortcut as the platform writes it, "⇧⌘S" on
// Apple platforms and "Ctrl+Shift+S" elsewhere, unless its View has
// children of its own; screen readers skip it.
type Shortcut struct {
	View core.View
}

// Render implements core.Node.
func (s Shortcut) Render(cx *core.Scope) core.Node {
	e := itemKey.Use(cx)
	if e == nil {
		panic("command: Shortcut must be inside an Item")
	}
	v := s.View
	v.NoFocus = true
	if len(v.Children) == 0 && e.shortcut != "" {
		v.Children = []core.Node{core.Text{ContentFunc: func() string { return behavior.FormatShortcut(cx, e.shortcut) }}}
	}
	return primitive.Part{Hidden: func() bool { return true }}.Bind(v)
}

// Empty is shown while no command matches the query and none is loading.
type Empty struct {
	View core.View
}

// Render implements core.Node.
func (e Empty) Render(cx *core.Scope) core.Node {
	r := use(cx, "Empty")
	return core.Show{
		When: func() bool { return len(r.listed()) == 0 && !r.loading() },
		Then: func(*core.Scope) core.Node {
			return primitive.Part{Role: core.RoleStatus}.Bind(e.View)
		},
	}
}

// StatusState is what a Status part shows.
type StatusState struct {
	// Loading and Err are the Root's Loading and Error.
	Loading bool
	Err     error
	// Count is the number of commands listed.
	Count int
}

// Status is a polite live region (RoleStatus) for the results: "Loading"
// while Root.Loading reports true, the error's message once Root.Error
// returns one, or what Text writes, with the "loading" and "error" data
// states. It stays mounted so screen readers hear it change, and the Root
// announces no count of results while it is.
type Status struct {
	View core.View
	Text func(st StatusState) string
}

// Render implements core.Node.
func (st Status) Render(cx *core.Scope) core.Node {
	r := use(cx, "Status")
	r.statuses++
	cx.Cleanup(func() { r.statuses-- })
	state := func() StatusState {
		return StatusState{Loading: r.loading(), Err: r.loadError(), Count: len(r.listed())}
	}
	content := func() string {
		x := state()
		if st.Text != nil {
			return st.Text(x)
		}
		switch {
		case x.Loading:
			return "Loading"
		case x.Err != nil:
			return x.Err.Error()
		}
		return ""
	}
	v := primitive.Part{Role: core.RoleStatus, PartStates: func() core.PartStates {
		x := state()
		var data []string
		if x.Loading {
			data = append(data, "loading")
		}
		if x.Err != nil {
			data = append(data, "error")
		}
		return core.PartStates{Data: data}
	}}.Bind(st.View)
	v.Children = append(slices.Clip(v.Children), core.Text{ContentFunc: content})
	return v
}
