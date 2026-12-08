package triggermenu

import (
	"reflect"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/pkg/behavior"
	"github.com/oneo-me/nsgo-ui/internal/pick"
	"github.com/oneo-me/nsgo-ui/pkg/primitive"
	"github.com/oneo-me/nsgo-ui/pkg/tokeninput"
	"github.com/oneo-me/nsgo-ui/pkg/value/text"
)

// Input is the text field the triggers are typed in. The Root owns its
// Value, OnChange, OnSelectionChange, OnCaretMove and OnCompositionChange
// run after the Root's own handling. A single-line field is a combobox
// marked Expanded while the menu is open; a Multiline one stays a text
// field. Inside a tokeninput.Root it renders the token input's Input.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	in := i.View
	if r.host == nil {
		if in.Ref != nil {
			r.inputRef = in.Ref
		} else {
			in.Ref = r.inputRef
		}
		r.dismiss.Layer().AddRef(in.Ref)
		role := core.RoleCombobox
		if in.Multiline {
			role = core.RoleTextField
		}
		in = primitive.Part{
			Role:      role,
			LabelFunc: r.comp.Label,
			Disabled:  r.comp.Disabled,
			ReadOnly:  r.comp.ReadOnly,
			Expanded:  r.open.Get,
		}.BindInput(in)
		in.Value = r.text.Get
		pasting := false
		in.OnPaste = primitive.Chain(func(core.PasteEvent) { pasting = true }, in.OnPaste)
		in.OnChange = primitive.Chain(func(t string) {
			reason := behavior.ReasonInputChange
			if pasting {
				reason, pasting = behavior.ReasonPaste, false
			}
			old := r.last
			r.last = t
			if !r.text.Set(t, reason) && r.text.Peek() != t {
				r.last = r.text.Peek()
				return
			}
			r.edited(old, t, reason)
		}, in.OnChange)
	} else {
		if in.Ref == nil {
			in.Ref = r.inputRef
		}
		in.OnChange = primitive.Chain(func(string) {
			old := r.last
			next := r.host.Draft()
			r.last = next
			r.edited(old, next, behavior.ReasonInputChange)
		}, in.OnChange)
	}
	in.OnFocus = primitive.Chain0(func() { r.focused.Set(true) }, in.OnFocus)
	in.OnBlur = primitive.Chain0(func() {
		r.focused.Set(false)
		r.composing.Set(false)
		r.composed = false
		r.cx.Post(r.closeOnFocusOut)
	}, in.OnBlur)
	in.OnSelectionChange = primitive.Chain(r.moved, in.OnSelectionChange)
	in.OnCaretMove = primitive.Chain(func(e core.CaretEvent) { r.bounds.Set(e.PageBounds) }, in.OnCaretMove)
	in.OnCompositionChange = primitive.Chain(r.compose, in.OnCompositionChange)
	if r.host != nil {
		return tokeninput.Input{View: in}
	}
	return in
}

// ref returns the field's Ref: the token input's inside one.
func (r *root) ref() *core.Ref {
	if r.host != nil {
		return r.host.InputRef()
	}
	return r.inputRef
}

// closeOnFocusOut closes the menu once the focus has moved somewhere other
// than the field and the menu.
func (r *root) closeOnFocusOut() {
	if r.cx.Disposed() || r.focused.GetUntracked() {
		return
	}
	if r.panelRef.HoldsFocus() {
		return
	}
	r.cmd.Set(nil)
	r.disarm(behavior.ReasonFocusOut)
}

// anchor is where the menu and the hint are placed: the caret, or the
// field before the caret is known.
func (r *root) anchor() core.Bounds {
	if b := r.bounds.Get(); b != (core.Bounds{}) {
		return b
	}
	b, _ := r.ref().Bounds()
	return b
}

// Content is the menu: an overlay mounted while a match shows suggestions
// (or an Empty, or suggestions loading), placed below the caret unless the
// caller anchors it. A press outside it closes it; Escape dismisses the
// match.
type Content struct {
	View core.Overlay
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx, "Content")
	r.hasEmpty.Set(hasEmpty(c.View.Children))
	return core.Show{
		When: r.open.Get,
		Then: func(cx *core.Scope) core.Node {
			o := c.View
			if o.Ref == nil {
				o.Ref = r.panelRef
			} else {
				r.panelRef = o.Ref
				r.dismiss.Layer().AddRef(o.Ref)
			}
			if o.Anchor == nil && o.AnchorBounds == nil {
				o.AnchorBounds = r.anchor
				if o.Align == 0 {
					o.Align = core.AlignStart
				}
			}
			return r.dismiss.BindOverlay(o)
		},
	}
}

// hasEmpty reports whether nodes hold an Empty part.
func hasEmpty(nodes []core.Node) bool {
	for _, n := range nodes {
		switch n := n.(type) {
		case Empty, *Empty:
			return true
		case core.View:
			if hasEmpty(n.Children) {
				return true
			}
		case core.Group:
			if hasEmpty(n) {
				return true
			}
		case List:
			if hasEmpty(n.View.Children) {
				return true
			}
		}
	}
	return false
}

// Empty is shown while the menu lists no suggestion and none is loading,
// with the "empty" data state. Rendering one in the Content keeps the menu
// open while nothing matches; without it the menu closes until something
// does.
type Empty struct {
	View core.View
}

// Render implements core.Node.
func (e Empty) Render(cx *core.Scope) core.Node {
	r := use(cx, "Empty")
	return core.Show{
		When: func() bool { return r.open.Get() && r.count() == 0 && !r.loading() },
		Then: func(*core.Scope) core.Node {
			return primitive.Part{Role: core.RoleStatus, PartStates: func() core.PartStates {
				return core.PartStates{Data: []string{"empty"}}
			}}.Bind(e.View)
		},
	}
}

// StatusState is what a Status part shows.
type StatusState struct {
	Open bool
	// Loading and Err are the state of suggestions that load.
	Loading bool
	Err     error
	// Count is the number of suggestions shown.
	Count int
	// Argument is the name of the command's argument being typed.
	Argument string
}

// Status is a polite live region (RoleStatus) for the state of suggestions
// that load: "Loading" while they load, the error's message once they
// failed, or what Text writes. It shows the "loading" and "error" data
// states and stays mounted so screen readers hear it change; render it
// visually hidden or at the top of the list.
type Status struct {
	View core.View
	Text func(st StatusState) string
}

// Render implements core.Node.
func (s Status) Render(cx *core.Scope) core.Node {
	r := use(cx, "Status")
	state := func() StatusState {
		return StatusState{Open: r.open.Get(), Loading: r.loading(), Err: r.loadError(), Count: r.count(), Argument: r.query().Argument}
	}
	content := func() string {
		st := state()
		if s.Text != nil {
			return s.Text(st)
		}
		switch {
		case st.Loading:
			return "Loading"
		case st.Err != nil:
			return st.Err.Error()
		}
		return ""
	}
	v := primitive.Part{Role: core.RoleStatus, PartStates: func() core.PartStates {
		st := state()
		var data []string
		if st.Loading {
			data = append(data, "loading")
		}
		if st.Err != nil {
			data = append(data, "error")
		}
		return core.PartStates{Data: data}
	}}.Bind(s.View)
	v.Children = append(slices.Clip(v.Children), core.Text{ContentFunc: content})
	return v
}

// List is the listbox of the suggestions shown, a Row per suggestion after
// the View's own children, below the Heading of its group, with Separator
// between groups. Without Row each suggestion is an Item showing its
// label, and without Heading each group a GroupLabel showing its name.
type List struct {
	View      core.View
	Row       func(cx *core.Scope, s func() Suggestion) core.Node
	Heading   func(cx *core.Scope, group string) core.Node
	Separator func(cx *core.Scope) core.Node
}

type listEntry struct {
	row behavior.ListRow[string]
	sep bool
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	r := use(cx, "List")
	v := primitive.Part{Role: core.RoleListbox, LabelFunc: r.comp.Label}.Bind(l.View)
	v.Busy = primitive.Any(r.loading, v.Busy)
	entries := func() []listEntry {
		var out []listEntry
		groups := 0
		for _, row := range r.rows.Get() {
			if row.Kind == behavior.ListRowGroup {
				if groups > 0 && l.Separator != nil {
					out = append(out, listEntry{row: row, sep: true})
				}
				groups++
			}
			out = append(out, listEntry{row: row})
		}
		return out
	}
	v.Children = append(slices.Clip(v.Children), core.Each(entries,
		func(e listEntry) any {
			if e.sep {
				return [2]any{"sep", e.row.ID()}
			}
			return e.row.ID()
		},
		func(cx *core.Scope, entry func() listEntry, _ func() int) core.Node {
			e := core.Untracked(cx, entry)
			switch {
			case e.sep:
				return l.Separator(cx)
			case e.row.Kind == behavior.ListRowGroup:
				if l.Heading != nil {
					return l.Heading(cx, e.row.Label)
				}
				return GroupLabel{View: core.View{Children: []core.Node{core.Text{Content: e.row.Label}}}}
			case e.row.Kind != behavior.ListRowOption:
				return nil
			}
			key := e.row.Key
			s := func() Suggestion {
				if s, ok := r.suggestion(key); ok {
					return s
				}
				return Suggestion{Value: key}
			}
			if l.Row != nil {
				return l.Row(cx, s)
			}
			return Item{Value: key, View: core.View{Children: []core.Node{ItemText{}}}}
		}))
	return v
}

// Item is the row of one suggestion; pressing it, or Enter or Tab while it
// is highlighted, chooses it, the focus and the caret staying in the
// field. The pointer resting on it highlights it. It is styled Focused,
// with the "highlighted" data attribute, while highlighted.
//
// View.Label names it; the suggestion's label when empty. OnSelect runs as
// it is chosen, before the Root's OnSelect; Details.Cancel skips the
// insertion.
type Item struct {
	View     core.View
	Value    string
	OnSelect func(details *primitive.Details)
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := use(cx, "Item")
	key := it.Value
	if it.OnSelect != nil {
		r.itemHooks[key] = it.OnSelect
		cx.Cleanup(func() { delete(r.itemHooks, key) })
	}
	row := func() (behavior.ListRow[string], bool) {
		for _, row := range r.rows.Get() {
			if row.Kind == behavior.ListRowOption && row.Key == key {
				return row, true
			}
		}
		return behavior.ListRow[string]{}, false
	}
	own := primitive.LabelOf(it.View, "")
	label := func() string {
		if l := own(); l != "" {
			return l
		}
		if s, ok := r.suggestion(key); ok {
			return s.label()
		}
		return key
	}
	disabled := func() bool {
		row, ok := row()
		return r.comp.Disabled() || !ok || row.Disabled
	}
	highlighted := func() bool { return r.lb.IsHighlighted(key) }
	pick.ProvideItem(cx, &pick.Item{
		Highlighted: highlighted,
		Disabled:    disabled,
		Label:       label,
		Matches: func() []text.Range {
			row, _ := row()
			return row.Matches
		},
	})
	v := it.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	r.refs[key] = append(r.refs[key], ref)
	cx.Cleanup(func() {
		r.refs[key] = slices.DeleteFunc(r.refs[key], func(x *core.Ref) bool { return x == ref })
		if len(r.refs[key]) == 0 {
			delete(r.refs, key)
		}
	})
	v = r.lb.Item(cx, v, key)
	return primitive.Part{
		Scope:     cx,
		Role:      core.RoleOption,
		LabelFunc: label,
		Disabled:  disabled,
		// The highlighted suggestion is the selected option, as screen
		// readers follow the active option of a list the focus stays out of.
		Selected:      highlighted,
		SelectionItem: func() bool { return true },
		PartStates: func() core.PartStates {
			if hasIcon(it.View.Children) {
				return core.PartStates{Data: []string{"has-icon"}}
			}
			return core.PartStates{}
		},
	}.Bind(v)
}

func hasIcon(nodes []core.Node) bool {
	for _, n := range nodes {
		switch n := n.(type) {
		case ItemIcon:
			return true
		case core.View:
			if hasIcon(n.Children) {
				return true
			}
		}
	}
	return false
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
	return pick.UseItem(cx, "triggermenu: ItemText").Text(i.Text, match)
}

// ItemIcon is a decorative picture of the Item it is inside, before its
// text: assistive technology, the filter and the inserted text skip it,
// and it is styled by the item's states. Mirror flips it in right-to-left
// layouts, with the "mirror" data state, for directional icons such as
// arrows.
type ItemIcon struct {
	View   core.View
	Mirror bool
}

// Render implements core.Node.
func (i ItemIcon) Render(cx *core.Scope) core.Node {
	v := i.View
	if i.Mirror {
		v = primitive.Mirror(cx, v)
	}
	return pick.UseItem(cx, "triggermenu: ItemIcon").Icon(v)
}

// Group is a group of Items, under a GroupLabel, in a List's own children.
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	use(cx, "Group")
	return primitive.Part{Role: core.RoleGroup}.Bind(g.View)
}

// GroupLabel is the heading of a group of suggestions, as a List's
// Heading renders.
type GroupLabel struct {
	View core.View
}

// Render implements core.Node.
func (g GroupLabel) Render(cx *core.Scope) core.Node { return g.View }

// Separator is a line between groups or items, hidden from assistive
// technology.
type Separator struct {
	View core.View
}

// Render implements core.Node.
func (s Separator) Render(cx *core.Scope) core.Node {
	return primitive.Part{Hidden: func() bool { return true }, NoFocus: true}.Bind(s.View)
}

// Hint is ghost text at the caret while a command's arguments are typed:
// the Hint of each argument still to type, "<status> [until]", in View
// after its own children, placed after the caret (before it in
// right-to-left layouts). Assistive technology skips it.
type Hint struct {
	View core.View
	// Text, when set, writes the hint of the arguments still to type.
	Text func(hints []string) string
}

// Render implements core.Node.
func (h Hint) Render(cx *core.Scope) core.Node {
	r := use(cx, "Hint")
	content := func() string {
		hints := r.hints()
		if h.Text != nil {
			return h.Text(hints)
		}
		return strings.Join(hints, " ")
	}
	env := cx.Env()
	return core.Show{
		When: func() bool { return len(r.hints()) > 0 },
		Then: func(cx *core.Scope) core.Node {
			v := primitive.Part{Hidden: func() bool { return true }, NoFocus: true}.Bind(h.View)
			v.Children = append(slices.Clip(v.Children), core.Text{ContentFunc: content})
			placement := core.PlaceRight
			if env.RTL() {
				placement = core.PlaceLeft
			}
			return core.Overlay{
				AnchorBounds: r.anchor,
				Placement:    placement,
				Children:     []core.Node{v},
			}
		},
	}
}

// hints returns the hints of the arguments still to type while the field
// has the focus. Tracked.
func (r *root) hints() []string {
	c := r.cmd.Get()
	if c == nil || !r.focused.Get() {
		return nil
	}
	caret := r.caret.Get()
	if caret < c.base {
		return nil
	}
	idx, _, partial := args(r.getText(), c.base, caret)
	var out []string
	for i := idx; i < len(c.item.Args); i++ {
		if i == idx && partial != "" {
			continue
		}
		out = append(out, c.item.Args[i].hint())
	}
	return out
}
