package autocomplete

import (
	"github.com/nsgo-dev/nsgo-ui/internal/popuplist"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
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

// Input is the text input: a RoleCombobox named as the autocomplete,
// holding the text, which keeps the keyboard while the list is open. Its
// Ref is the Root's InputRef; the Root owns View.Value, and View.OnChange
// runs after the Root has taken the text.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	in := i.View
	in.Ref = r.input
	in = r.comp.Field().Control(primitive.Part{
		Role:      core.RoleCombobox,
		LabelFunc: r.comp.Label,
		Disabled:  r.disabled,
		Invalid:   r.comp.Invalid,
		ReadOnly:  r.readOnly,
		Expanded:  r.popup.IsOpen,
		OnFocus: func() {
			r.focused.Set(true)
			// A tap on the input opens the list on a touch screen, as the
			// focus does with OpenOnFocus; with a keyboard typing or the
			// arrow keys do.
			desktop := core.Untracked(cx, cx.Env().Desktop)
			if (r.cfg.OpenOnFocus || !desktop) && !r.popup.Refocusing() && !r.popup.IsOpenUntracked() {
				reason := behavior.ReasonTriggerPress
				if r.cfg.OpenOnFocus {
					reason = behavior.ReasonFocus
				}
				r.popup.SetOpen(true, reason, popuplist.OpenByPress)
			}
		},
		OnBlur: func() { r.focused.Set(false) },
	}).BindInput(in)
	in.NoAutoCorrect = true
	in.Value = func() string { return r.state.Get() + r.popup.Completion() }
	in.OnChange = primitive.Chain(func(s string) { primitive.KeyHandler(cx, func() { r.typed(s) })() }, in.OnChange)
	// A platform that puts the caret after the typed text once the input
	// shows the completion: it is selected again.
	in.OnSelectionChange = primitive.Chain(func(t core.TextRange) {
		if core.Untracked(cx, r.popup.Completion) != "" && t.Start == t.End && t.Start == len([]rune(r.state.Peek())) {
			r.popup.SelectCompletion()
		}
	}, in.OnSelectionChange)
	in.OnSubmit = primitive.Chain(func(text string) {
		if !r.popup.IsOpenUntracked() {
			r.submit(r.state.Peek())
		}
	}, in.OnSubmit)
	return in
}

// Trigger is a button that opens and closes the list, hidden from screen
// readers, as the input says whether the list is open, and taking no
// keyboard focus. It shows "popup-open" while the list is open.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx, "Trigger")
	return primitive.Pressable(primitive.Part{
		Scope:    cx,
		Slot:     primitive.Slot("autocomplete", "trigger"),
		Role:     core.RoleButton,
		NoFocus:  true,
		Hidden:   func() bool { return true },
		Disabled: r.disabled,
		PartStates: primitive.DataStates(func() []string {
			if r.popup.IsOpen() {
				return []string{primitive.DataPopupOpen}
			}
			return nil
		}),
		OnPress: func(core.PressEvent) {
			r.popup.Toggle()
			if core.Untracked(cx, cx.Env().Desktop) {
				r.input.Focus()
			}
		},
	}.Bind(t.View))
}

// Clear is a button that empties the text, for ReasonClearPress, taking
// no keyboard focus and keeping it in the input. It is mounted while there
// is text and the autocomplete is editable; it is named "Clear" unless
// View says otherwise.
type Clear struct {
	View core.View
}

// Render implements core.Node.
func (c Clear) Render(cx *core.Scope) core.Node {
	r := use(cx, "Clear")
	return core.Show{When: func() bool { return r.editable() && r.state.Get() != "" }, Then: func(cx *core.Scope) core.Node {
		return primitive.Pressable(primitive.Part{
			Scope:   cx,
			Slot:    primitive.Slot("autocomplete", "clear"),
			Role:    core.RoleButton,
			Label:   "Clear",
			NoFocus: true,
			OnPress: func(core.PressEvent) {
				r.state.Set("", ReasonClearPress)
				r.input.Focus()
			},
		}.Bind(c.View))
	}}
}

// Content is the popup, or the sheet, holding View: its children mount
// while the list is open, from its first opening on with the Root's
// KeepMounted. View is as wide as the Root's View unless its style says
// otherwise, shows "open" or "closed", "starting-style" and
// "ending-style", "side", "align" and "presentation=sheet", and its
// children read the anchor-width / -height, available-width / -height and
// transform-origin-x / -y variables (primitive.Var).
type Content struct {
	View core.View
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	use(cx, "Content")
	return popuplist.Content(cx, c.View)
}

// List is the rows of the items that match the text, virtualized in
// View's place, a listbox in a scroll view as tall as its rows up to the
// popup's room: Item makes each item's row, an Item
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

// Item is an item's row made by a List's Item:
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

// Group is the header row of a group of items made by a List's Group; without children it shows a GroupLabel.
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

// Separator is a line between parts of the popup, hidden from screen
// readers.
type Separator struct {
	View core.View
}

// Render implements core.Node.
func (s Separator) Render(cx *core.Scope) core.Node { return popuplist.Separator(cx, s.View) }

// Empty shows View while no item matches the text and the items neither
// load nor failed.
type Empty struct {
	View core.View
}

// Render implements core.Node.
func (e Empty) Render(cx *core.Scope) core.Node { return popuplist.Empty(cx, e.View) }

// Status says the items load, showing Loading ("Loading" when nil), or
// why they failed, showing Error's node for the message (the message when
// nil): a status screen readers hear, showing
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
