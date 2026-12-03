package selectctl

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/internal/popuplist"
	"github.com/oneo-me/nsgo-ui/primitive"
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

// Trigger is the button that opens and closes the list, a
// base.SelectTrigger: a RoleCombobox named as the select, whose value is
// the chosen labels. Its Ref is the Root's TriggerRef. It shows
// "popup-open" while the list is open and "placeholder" while nothing is
// chosen.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx, "Trigger")
	v := t.View
	v.Ref = r.triggerRef()
	v = r.triggerStates(v)
	out := primitive.Adopt(cx, base.SelectTrigger{Ref: v.Ref, Hooks: primitive.Hooks(v),
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children, TestID: v.TestID}, v)
	if up := out.OnMouseUp; up != nil {
		out.OnMouseUp = func(e core.MouseButtonEvent) { r.release(func() { up(e) }) }
	}
	return primitive.Part{Scope: cx}.Bind(out)
}

// Value is the text of the chosen item's label, every chosen label joined
// with ", " with Multiple, or Placeholder while nothing is chosen, a
// base.SelectValue. With MaxLabels it shows that many labels and then
// Overflow's text for the rest, "+2" by default. It shows "placeholder"
// while nothing is chosen.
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
	states := primitive.MergeStates(primitive.SlotStates(primitive.Slot("select", "value")), t.PartStates)
	if v.MaxLabels <= 0 {
		return base.SelectValue{Ref: t.Ref, Hooks: base.Hooks{ClassFunc: t.ClassFunc, PartStates: states},
			Placeholder: v.Placeholder, PlaceholderFunc: v.PlaceholderFunc,
			Class: t.Class, Style: t.Style, StyleFunc: t.StyleFunc, TestID: t.TestID}
	}
	overflow := v.Overflow
	if overflow == nil {
		overflow = func(n int) string { return fmt.Sprintf("+%d", n) }
	}
	t.PartStates = primitive.MergeStates(states, func() core.PartStates {
		if !r.filled() {
			return core.PartStates{Data: []string{primitive.DataPlaceholder}}
		}
		return core.PartStates{}
	})
	t.Content, t.ContentFunc = "", func() string {
		labels := r.labels()
		if len(labels) == 0 {
			if v.PlaceholderFunc != nil {
				return v.PlaceholderFunc()
			}
			return v.Placeholder
		}
		if len(labels) <= v.MaxLabels {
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

// Clear is a button that empties the value, a base.SelectClear, for
// ReasonClearPress. It is mounted while something is chosen and the
// select is editable; base names it "Clear" unless View does.
type Clear struct {
	View core.View
}

// Render implements core.Node.
func (c Clear) Render(cx *core.Scope) core.Node {
	r := use(cx, "Clear")
	v := primitive.Part{Slot: primitive.Slot("select", "clear")}.Bind(c.View)
	return core.Show{When: r.editable, Then: func(*core.Scope) core.Node {
		return base.SelectClear{Ref: v.Ref, Hooks: primitive.Hooks(v), Label: v.Label, LabelFunc: v.LabelFunc, Children: v.Children,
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

// Input is the search field that filters the items by label, a
// base.SelectSearch: place it in the Content. base names it "Search"
// unless View does.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	use(cx, "Input")
	in := i.View
	return base.SelectSearch{Ref: in.Ref,
		Hooks: base.Hooks{ClassFunc: in.ClassFunc, OnFocus: in.OnFocus, OnBlur: in.OnBlur, OnKeyDown: in.OnKeyDown,
			PartStates: primitive.MergeStates(primitive.SlotStates(primitive.Slot("select", "input")), in.PartStates)},
		Placeholder: in.Placeholder, PlaceholderFunc: in.PlaceholderFunc, Label: in.Label, LabelFunc: in.LabelFunc,
		Class: in.Class, Style: in.Style, StyleFunc: in.StyleFunc, TestID: in.TestID}
}

// List is the rows of the items that match the search, a virtualized
// base.SelectList in View's place: Item makes each item's row, an Item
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

// Item is an item's row, a base.SelectOption made by a List's Item: an
// option the pointer highlights and a press chooses. It shows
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

// Empty shows View while no item matches the search and the items
// neither load nor failed, a base.SelectEmpty.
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

// SelectAll is a checkbox in the popup of a Multiple select that chooses
// every enabled item, or clears them once all are, for ReasonSelectAll, a
// base.SelectAll: checked while all are chosen and indeterminate while
// some are, as "checked", "unchecked" and "indeterminate" show. base
// names it "Select all" unless View does.
type SelectAll struct {
	View core.View
}

// Render implements core.Node.
func (s SelectAll) Render(cx *core.Scope) core.Node {
	r := use(cx, "SelectAll")
	v := primitive.Part{
		Slot: primitive.Slot("select", "all"),
		PartStates: primitive.DataStates(func() []string {
			switch all, some := r.allChosen(); {
			case all:
				return []string{primitive.DataChecked}
			case some:
				return []string{primitive.DataIndeterminate}
			}
			return []string{primitive.DataUnchecked}
		}),
	}.Bind(s.View)
	return base.SelectAll{Ref: v.Ref, Hooks: primitive.Hooks(v), Label: v.Label, LabelFunc: v.LabelFunc, Children: v.Children,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID}
}

// Arrow points from the popup at the trigger: place it in the Content. It
// lies outside the popup's edge facing the trigger, centered on it, shows
// "side", is hidden from assistive technology and hidden in a sheet.
type Arrow struct {
	View core.View
}

// Render implements core.Node.
func (a Arrow) Render(cx *core.Scope) core.Node { return popuplist.Arrow(cx, a.View) }
