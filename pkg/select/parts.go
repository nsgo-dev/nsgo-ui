package selectctl

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/internal/popuplist"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Label is the select's visible label: pressing it focuses the trigger,
// which it names.
type Label struct {
	View core.View
}

// Render implements core.Node.
func (l Label) Render(cx *core.Scope) core.Node {
	r := use(cx, "Label")
	v := l.View
	if v.LabelFor == nil {
		v.LabelFor = r.triggerRef()
	}
	return primitive.Part{Slot: primitive.Slot("select", "label")}.Bind(v)
}

// Trigger is the button that opens and closes the list: a RoleCombobox
// named as the select, whose value is the chosen labels, which keeps the
// keyboard while the list is open. Its Ref is the Root's TriggerRef. It
// shows "popup-open" while the list is open and "placeholder" while
// nothing is chosen.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	return use(cx, "Trigger").bindTrigger(cx, t.View)
}

// Value is the text of the chosen item's label, every chosen label joined
// with ", " with Multiple, or Placeholder while nothing is chosen. With
// MaxLabels it shows that many labels and then Overflow's text for the
// rest, "+2" by default.
type Value struct {
	Text            core.Text
	Placeholder     string
	PlaceholderFunc func() string
	MaxLabels       int
	Overflow        func(hidden int) string
}

// Render implements core.Node.
func (v Value) Render(cx *core.Scope) core.Node {
	r := use(cx, "Value")
	t := v.Text
	overflow := v.Overflow
	if overflow == nil {
		overflow = func(n int) string { return fmt.Sprintf("+%d", n) }
	}
	t.Content, t.ContentFunc = "", func() string {
		labels := r.labels()
		if len(labels) == 0 {
			if v.PlaceholderFunc != nil {
				return v.PlaceholderFunc()
			}
			return v.Placeholder
		}
		if v.MaxLabels <= 0 || len(labels) <= v.MaxLabels {
			return strings.Join(labels, ", ")
		}
		return strings.Join(labels[:v.MaxLabels], ", ") + " " + overflow(len(labels)-v.MaxLabels)
	}
	return t
}

// ValueIcon is a decorative mark beside the value, such as a chevron,
// hidden from assistive technology. It shows "popup-open" while the list
// is open.
type ValueIcon struct {
	View core.View
}

// Render implements core.Node.
func (i ValueIcon) Render(cx *core.Scope) core.Node {
	r := use(cx, "ValueIcon")
	v := i.View
	v.NoFocus = true
	return primitive.Part{
		Slot:   primitive.Slot("select", "value-icon"),
		Hidden: func() bool { return true },
		PartStates: primitive.DataStates(func() []string {
			if r.isOpen() {
				return []string{primitive.DataPopupOpen}
			}
			return nil
		}),
	}.Bind(v)
}

// Clear is a button that empties the value, for ReasonClearPress, which
// takes no keyboard focus. It is mounted while something is chosen and the
// select is editable; it is named "Clear" unless View says otherwise.
type Clear struct {
	View core.View
}

// Render implements core.Node.
func (c Clear) Render(cx *core.Scope) core.Node {
	r := use(cx, "Clear")
	return core.Show{When: func() bool { return r.editable() && r.filled() }, Then: func(cx *core.Scope) core.Node {
		return primitive.Pressable(primitive.Part{
			Scope:   cx,
			Slot:    primitive.Slot("select", "clear"),
			Role:    core.RoleButton,
			Label:   "Clear",
			NoFocus: true,
			OnPress: func(core.PressEvent) { r.clear() },
		}.Bind(c.View))
	}}
}

// Content is the popup, or the sheet, holding View: its children mount
// while the list is open, from its first opening on with the Root's
// KeepMounted. View is as wide as the trigger unless its style says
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

// Input is the search field that filters the items by label: place it in
// the Content. A desktop's popup focuses it as it opens, and the list's
// keys work while it edits; each opening empties it. It is named "Search"
// unless View says otherwise.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	use(cx, "Input")
	return popuplist.Search(cx, i.View)
}

// List is the rows of the items that match the search, virtualized in
// View's place, a listbox in a scroll view as tall as its rows up to the
// popup's room: Item makes each item's row, an Item
// with ItemText by default, and Group each group's header, a Group with a
// GroupLabel by default. ItemOf reads the row's item.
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
type ItemState[K comparable] struct {
	Option[K]
	Index                           int
	Highlighted, Selected, Disabled bool
}

// ItemOf returns the item of the row cx is in, tracked, for a List's Item
// to read; nil outside a row.
func ItemOf[K comparable](cx *core.Scope) func() ItemState[K] {
	state := popuplist.State(cx)
	r, ok := rootKey.Use(cx).(*root[K])
	if state == nil || !ok {
		return nil
	}
	return func() ItemState[K] {
		s := state()
		var it Option[K]
		if items := r.items.Get(); s.Index >= 0 && s.Index < len(items) {
			it = items[s.Index]
		}
		return ItemState[K]{Option: it, Index: s.Index, Highlighted: s.Highlighted, Selected: s.Selected, Disabled: s.Disabled}
	}
}

// Item is an item's row made by a List's Item: an option the pointer
// highlights and a press chooses. It shows
// "highlighted", "selected" and "disabled"; without children it shows an
// ItemText.
type Item struct {
	View core.View
}

// Render implements core.Node.
func (i Item) Render(cx *core.Scope) core.Node {
	use(cx, "Item")
	return popuplist.Item(cx, i.View)
}

// ItemText shows the label of the Item it is inside, or Text's own
// content, with the parts the search matched in Match's style (bold when
// zero).
type ItemText struct {
	Text  core.Text
	Match core.Style
}

// Render implements core.Node.
func (i ItemText) Render(cx *core.Scope) core.Node { return popuplist.ItemText(cx, i.Text, i.Match) }

// ItemIcon is a decorative picture of the Item it is inside, hidden from
// assistive technology, styled by the item's states.
type ItemIcon struct {
	View core.View
}

// Render implements core.Node.
func (i ItemIcon) Render(cx *core.Scope) core.Node { return popuplist.ItemIcon(cx, i.View) }

// ItemIndicator marks the Item it is inside as chosen, hidden from
// assistive technology, which hears the item's selected state: it mounts
// while the item is chosen, or always with KeepMounted.
type ItemIndicator struct {
	View        core.View
	KeepMounted bool
}

// Render implements core.Node.
func (i ItemIndicator) Render(cx *core.Scope) core.Node {
	return popuplist.ItemIndicator(cx, i.View, i.KeepMounted)
}

// GroupOf returns the title of the group header cx is in, for a List's
// Group to read; nil outside one.
func GroupOf(cx *core.Scope) func() string {
	if g := popuplist.GroupOf(cx); g != nil {
		return g.Title
	}
	return nil
}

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

// Empty shows View while no item matches the search and the items
// neither load nor failed.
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

// SelectAll is a checkbox in the popup of a Multiple select that chooses
// every enabled item, or clears them once all are, for ReasonSelectAll:
// checked while all are chosen and indeterminate while some are, as
// "checked", "unchecked" and "indeterminate" show. It takes no keyboard
// focus and is named "Select all" unless View says otherwise.
type SelectAll struct {
	View core.View
}

// Render implements core.Node.
func (s SelectAll) Render(cx *core.Scope) core.Node {
	r := use(cx, "SelectAll")
	state := core.NewMemo(cx, func() [2]bool { all, some := r.allChosen(); return [2]bool{all, some} })
	checked := func() bool { return state.Get()[0] }
	mixed := func() bool { st := state.Get(); return st[1] && !st[0] }
	v := primitive.Part{
		Scope:      cx,
		Role:       core.RoleCheckbox,
		Label:      "Select all",
		NoFocus:    true,
		Checked:    checked,
		PartStates: primitive.CheckStates{Checked: checked, Indeterminate: mixed}.States(primitive.Slot("select", "all")),
		OnPress:    func(core.PressEvent) { r.selectAll() },
	}.Bind(s.View)
	v.Indeterminate = mixed
	return primitive.Pressable(v)
}

// Arrow points from the popup at the trigger: place it in the Content. It
// lies outside the popup's edge facing the trigger, pointing at its
// center, shows "side" and "clamped", is hidden from assistive technology
// and hidden in a sheet.
type Arrow struct {
	View core.View
}

// Render implements core.Node.
func (a Arrow) Render(cx *core.Scope) core.Node { return popuplist.Arrow(cx, a.View) }
