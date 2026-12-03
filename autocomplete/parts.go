package autocomplete

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/popuplist"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Label is the autocomplete's visible label: pressing it focuses the
// input, which it names.
type Label struct {
	View core.View
}

// Render implements core.Node.
func (l Label) Render(cx *core.Scope) core.Node {
	r := use(cx, "Label")
	v := l.View
	if v.LabelFor == nil {
		v.LabelFor = r.input
	}
	return primitive.Part{Slot: primitive.Slot("autocomplete", "label")}.Bind(v)
}

// Input is the text input, a base.ComboboxInput: a RoleCombobox named as
// the autocomplete, holding the text. Its Ref is the Root's InputRef; the
// Root owns View.Value. It shows "disabled", "readonly" and "invalid".
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	v := i.View
	states := primitive.DataStates(func() []string {
		var out []string
		if r.disabled() {
			out = append(out, primitive.DataDisabled)
		}
		if r.readOnly() {
			out = append(out, primitive.DataReadOnly)
		}
		if r.comp.Invalid() {
			out = append(out, primitive.DataInvalid)
		}
		return out
	})
	in, ok := base.ComboboxInput{Ref: r.input,
		Hooks: base.Hooks{ClassFunc: v.ClassFunc, OnFocus: v.OnFocus, OnBlur: v.OnBlur, OnKeyDown: v.OnKeyDown,
			PartStates: primitive.MergeStates(primitive.MergeStates(primitive.SlotStates(primitive.Slot("autocomplete", "input")), states), v.PartStates)},
		Placeholder: v.Placeholder, PlaceholderFunc: v.PlaceholderFunc,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
	}.Render(cx).(core.Input)
	if !ok {
		panic("autocomplete.Input: base.ComboboxInput did not render a core.Input")
	}
	in.ReadonlyFunc = primitive.Any(in.ReadonlyFunc, r.readOnly)
	in.LabelFunc, in.LabelledBy = v.LabelFunc, v.LabelledBy
	if v.Label != "" {
		in.Label = v.Label
	}
	shown := in.Value
	if change := in.OnChange; change != nil {
		in.OnChange = func(s string) {
			if r.readOnly() {
				return
			}
			r.typed.Set(s)
			opening := s != "" && !r.open.Peek() && r.cfg.InlineComplete
			r.under(behavior.ReasonInputChange, func() { change(s) })
			if opening {
				// base highlights the first match as typing opens the list,
				// not the one whose text starts with what was typed: once
				// open, the edit again highlights that one.
				cx.Post(func() {
					if !cx.Disposed() && r.open.Peek() && r.typed.GetUntracked() == s && core.Untracked(cx, shown) == s {
						r.under(behavior.ReasonInputChange, func() { change(s) })
					}
				})
			}
			if v := r.state.Peek(); v != s {
				r.typed.Set(v)
			}
		}
	}
	// End or Right taking the completion is an edit of the text.
	if key := in.OnKeyDown; key != nil {
		in.OnKeyDown = func(e core.KeyEvent) bool {
			handled := false
			r.under(behavior.ReasonInputChange, func() { handled = key(e) })
			return handled
		}
	}
	return in
}

// Trigger is a button that opens and closes the list, a
// base.ComboboxTrigger hidden from screen readers, as the input says
// whether the list is open. It shows "popup-open" while it is.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx, "Trigger")
	v := primitive.Part{
		Slot: primitive.Slot("autocomplete", "trigger"),
		PartStates: primitive.DataStates(func() []string {
			if r.open.Get() {
				return []string{primitive.DataPopupOpen}
			}
			return nil
		}),
	}.Bind(t.View)
	return base.ComboboxTrigger{Ref: v.Ref, Hooks: primitive.Hooks(v), Children: v.Children,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID}
}

// Clear is a button that empties the text, a base.ComboboxClear, for
// ReasonClearPress. It is mounted while there is text and the
// autocomplete is editable; base names it "Clear" unless View does.
type Clear struct {
	View core.View
}

// Render implements core.Node.
func (c Clear) Render(cx *core.Scope) core.Node {
	r := use(cx, "Clear")
	v := primitive.Part{Slot: primitive.Slot("autocomplete", "clear")}.Bind(c.View)
	return core.Show{When: r.editable, Then: func(*core.Scope) core.Node {
		return base.ComboboxClear{Ref: v.Ref, Hooks: primitive.Hooks(v), Label: v.Label, LabelFunc: v.LabelFunc, Children: v.Children,
			Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID}
	}}
}

// Content is the popup, or the sheet, a base.SelectContent holding View:
// its children mount while the list is open, from its first opening on
// with the Root's KeepMounted. View shows "open" or "closed", "side",
// "align" and "presentation=sheet", and its children read the
// anchor-width / -height, available-width / -height and
// transform-origin-x / -y variables (primitive.Var).
type Content struct {
	View core.View
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	use(cx, "Content")
	return popuplist.Content(cx, c.View)
}

// List is the rows of the items that match the text, a virtualized
// base.SelectList in View's place: Item makes each item's row, an Item
// with ItemText by default, and Group each group's header, a Group with a
// GroupLabel by default. ItemOf and GroupOf read them.
type List struct {
	View  core.View
	Item  func(cx *core.Scope) core.Node
	Group func(cx *core.Scope) core.Node
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	use(cx, "List")
	return popuplist.List(cx, l.View, l.Item, l.Group)
}

// ItemState is the item a row shows and its state.
type ItemState struct {
	Option
	Index                 int
	Highlighted, Disabled bool
}

// ItemOf returns the item of the row cx is in, tracked, for a List's Item
// to read; nil outside a row.
func ItemOf(cx *core.Scope) func() ItemState {
	state := popuplist.State(cx)
	if state == nil {
		return nil
	}
	return func() ItemState {
		s := state()
		return ItemState{Option: Option{Value: s.Title, Disabled: s.Disabled, Group: s.Group}, Index: s.Index,
			Highlighted: s.Highlighted, Disabled: s.Disabled}
	}
}

// GroupOf returns the title of the group header cx is in, for a List's
// Group to read; nil outside one.
func GroupOf(cx *core.Scope) func() string {
	if g := popuplist.GroupOf(cx); g != nil {
		return g.Title
	}
	return nil
}

// Item is an item's row, a base.SelectOption made by a List's Item:
// an option the pointer highlights and a press chooses. It shows
// "highlighted" and "disabled"; without children it shows an ItemText.
type Item struct {
	View core.View
}

// Render implements core.Node.
func (i Item) Render(cx *core.Scope) core.Node {
	use(cx, "Item")
	return popuplist.Item(cx, i.View)
}

// ItemText shows the text of the row it is inside, or Text's own content,
// with the parts the input's text matched in Match's style (bold when
// zero).
type ItemText struct {
	Text  core.Text
	Match core.Style
}

// Render implements core.Node.
func (i ItemText) Render(cx *core.Scope) core.Node { return popuplist.ItemText(cx, i.Text, i.Match) }

// ItemIcon is a decorative picture of the row it is inside, hidden from
// assistive technology, styled by the item's states.
type ItemIcon struct {
	View core.View
}

// Render implements core.Node.
func (i ItemIcon) Render(cx *core.Scope) core.Node { return popuplist.ItemIcon(cx, i.View) }

// Group is the header row of a group of items, a base.SelectGroupLabel
// made by a List's Group; without children it shows a GroupLabel.
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node { return popuplist.GroupHeader(cx, g.View) }

// GroupLabel is the title of the Group it is inside, or Text's own
// content.
type GroupLabel struct {
	Text core.Text
}

// Render implements core.Node.
func (g GroupLabel) Render(cx *core.Scope) core.Node { return popuplist.GroupLabel(cx, g.Text) }

// Separator is a line between parts of the popup, a base.SelectSeparator
// hidden from screen readers.
type Separator struct {
	View core.View
}

// Render implements core.Node.
func (s Separator) Render(cx *core.Scope) core.Node { return popuplist.Separator(cx, s.View) }

// Empty shows View while no item matches the text and the items neither
// load nor failed, a base.SelectEmpty.
type Empty struct {
	View core.View
}

// Render implements core.Node.
func (e Empty) Render(cx *core.Scope) core.Node { return popuplist.Empty(cx, e.View) }

// Status says the items load, showing Loading ("Loading" when nil), or
// why they failed, showing Error's node for the message (the message when
// nil): a base.SelectStatus, a status screen readers hear, showing
// "loading" or "error". It shows nothing otherwise.
type Status struct {
	View    core.View
	Loading core.Node
	Error   func(message string) core.Node
}

// Render implements core.Node.
func (s Status) Render(cx *core.Scope) core.Node {
	return popuplist.Status(cx, s.View, s.Loading, s.Error)
}

// Arrow points from the popup at the Root's View: place it in the
// Content. It lies outside the popup's edge facing it, centered on it,
// shows "side", is hidden from assistive technology and hidden in a
// sheet.
type Arrow struct {
	View core.View
}

// Render implements core.Node.
func (a Arrow) Render(cx *core.Scope) core.Node { return popuplist.Arrow(cx, a.View) }
