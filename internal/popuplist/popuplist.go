// Package popuplist holds the parts the select and autocomplete packages
// share inside their popup: the content, the list and its rows, the row's
// text, icon and indicator, the group headers, the separators, the empty
// and status messages and the arrow. Each renders the base part of
// base.Select's and base.Combobox's popup (base.SelectContent,
// base.SelectList, base.SelectOption, ...), adding the slot of its
// component ("select-item", "autocomplete-item", ...) and nsgo-ui's states.
package popuplist

import (
	"reflect"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/internal/pick"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/text"
)

// Popup is what the parts read of the component around them.
type Popup struct {
	// Name is the component's slot name: "select" or "autocomplete".
	Name string
	// Open reports the list open, tracked.
	Open func() bool
	// Sheet reports the popup shown as a sheet.
	Sheet bool
	// Choosing, when set, runs a press on a row that chooses it.
	Choosing func(run func())
	pos      *core.Signal[base.SelectPosition]
	// placed is set once the popup reported where it went.
	placed *core.Signal[bool]
}

var key = core.NewKey[*Popup]("nsgo-ui/popuplist.popup", nil)

// New makes the Popup of a component named name.
func New(cx *core.Scope, name string, open func() bool, sheet bool) *Popup {
	p := &Popup{Name: name, Open: open, Sheet: sheet,
		pos: core.NewSignal(cx, base.SelectPosition{}), placed: core.NewSignal(cx, false)}
	cx.Effect(func() {
		if !open() {
			cx.Untrack(func() { p.placed.Set(false) })
		}
	})
	return p
}

// Provide makes p the popup the parts under cx read.
func Provide(cx *core.Scope, p *Popup) { key.Provide(cx, p) }

// Use returns the popup around cx; it panics outside one.
func Use(cx *core.Scope, part string) *Popup {
	p := key.Use(cx)
	if p == nil {
		panic(part + " must be inside a select.Root or an autocomplete.Root")
	}
	return p
}

// OnPosition hears where base put the popup.
func (p *Popup) OnPosition(pos base.SelectPosition) {
	p.pos.Set(pos)
	p.placed.Set(true)
}

// Slot is the slot of the component's part.
func (p *Popup) Slot(part string) string { return primitive.Slot(p.Name, part) }

// Side is the side of the trigger the popup took: "top", "bottom",
// "left" or "right", physically.
func (p *Popup) Side() string {
	switch p.pos.Get().Placement {
	case core.PlaceTop:
		return "top"
	case core.PlaceLeft:
		return "left"
	case core.PlaceRight:
		return "right"
	}
	return "bottom"
}

// Align is where the popup lines up along that side: "start", "center" or
// "end".
func (p *Popup) Align() string {
	switch p.pos.Get().Align {
	case core.AlignCenter:
		return "center"
	case core.AlignEnd:
		return "end"
	}
	return "start"
}

// anchorCenter is the anchor's center along the popup's edge facing it,
// from the popup's start.
func (p *Popup) anchorCenter() float64 {
	pos := p.pos.Get()
	anchor, popup := float64(pos.Anchor.Width), float64(pos.Popup.Width)
	if pos.Placement == core.PlaceLeft || pos.Placement == core.PlaceRight {
		anchor, popup = float64(pos.Anchor.Height), float64(pos.Popup.Height)
	}
	switch pos.Align {
	case core.AlignCenter:
		return popup / 2
	case core.AlignEnd:
		return popup - anchor/2
	}
	return anchor / 2
}

// Vars are the popup's numeric style variables: anchor-width and -height,
// available-width and -height, and transform-origin-x and -y, the point
// of the popup closest to the anchor's center.
func (p *Popup) Vars() primitive.Vars {
	origin := func(horizontal bool) float64 {
		pos := p.pos.Get()
		switch pos.Placement {
		case core.PlaceTop:
			if horizontal {
				return p.anchorCenter()
			}
			return float64(pos.Popup.Height)
		case core.PlaceLeft:
			if horizontal {
				return float64(pos.Popup.Width)
			}
			return p.anchorCenter()
		case core.PlaceRight:
			if horizontal {
				return 0
			}
			return p.anchorCenter()
		}
		if horizontal {
			return p.anchorCenter()
		}
		return 0
	}
	return primitive.Vars{
		"anchor-width":       func() float64 { return float64(p.pos.Get().Anchor.Width) },
		"anchor-height":      func() float64 { return float64(p.pos.Get().Anchor.Height) },
		"available-width":    func() float64 { return float64(p.pos.Get().Available.Width) },
		"available-height":   func() float64 { return float64(p.pos.Get().Available.Height) },
		"transform-origin-x": func() float64 { return origin(true) },
		"transform-origin-y": func() float64 { return origin(false) },
	}
}

// states are the popup's data states: open or closed, side and align
// once placed, and presentation=sheet.
func (p *Popup) states() []string {
	out := []string{primitive.OpenData(p.Open())}
	if p.Sheet {
		return append(out, primitive.DataValue(primitive.DataPresentation, "sheet"))
	}
	if p.placed.Get() {
		out = append(out, primitive.DataValue(primitive.DataSide, p.Side()), primitive.DataValue(primitive.DataAlign, p.Align()))
	}
	return out
}

// Content is the popup's content, a base.SelectContent holding v: its
// children mount while the list is open. v shows the slot "<name>-content",
// "open" or "closed", "side", "align" and "presentation=sheet", and what
// it renders reads the popup's variables.
func Content(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Content")
	v = primitive.Part{Slot: p.Slot("content"), PartStates: primitive.DataStates(p.states)}.Bind(v)
	vars := p.Vars()
	return base.SelectContent{Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
		primitive.ProvideVars(cx, vars)
		return v
	})}}
}

// Group is a group header's title, which the Group and GroupLabel parts
// read.
type Group struct{ Title func() string }

var groupKey = core.NewKey[*Group]("nsgo-ui/popuplist.group", nil)

// GroupOf returns the group header around cx, nil outside one.
func GroupOf(cx *core.Scope) *Group { return groupKey.Use(cx) }

// UseGroup returns the group header around cx; it panics outside one.
func UseGroup(cx *core.Scope, part string) *Group {
	g := groupKey.Use(cx)
	if g == nil {
		panic(part + " must be made by a List's Group")
	}
	return g
}

// List is the list's rows, a base.SelectList in v's place: item makes
// each item's row and group each group's header, Item and GroupHeader by
// default.
func List(cx *core.Scope, v core.View, item func(cx *core.Scope) core.Node, group func(cx *core.Scope) core.Node) core.Node {
	p := Use(cx, "List")
	if item == nil {
		item = func(cx *core.Scope) core.Node { return Item(cx, core.View{}) }
	}
	if group == nil {
		group = func(cx *core.Scope) core.Node { return GroupHeader(cx, core.View{}) }
	}
	v = primitive.Part{Slot: p.Slot("list")}.Bind(v)
	return base.SelectList{Ref: v.Ref, Hooks: primitive.Hooks(v),
		Item: func(func() base.SelectItemState) core.Node {
			return core.Func(item)
		},
		Group: func(g func() base.SelectGroup) core.Node {
			return core.Func(func(cx *core.Scope) core.Node {
				groupKey.Provide(cx, &Group{Title: func() string { return g().Title }})
				return group(cx)
			})
		},
		Label: v.Label, LabelFunc: v.LabelFunc,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID}
}

// State is the item of the row around cx, nil outside one.
func State(cx *core.Scope) func() base.SelectItemState { return base.SelectItemStateOf(cx) }

// Item is an item's row, a base.SelectOption of v: it shows the slot
// "<name>-item", "highlighted", "selected" and "disabled", and its parts
// (ItemText, ItemIcon, ItemIndicator) read the item. Without children it
// shows the item's text.
func Item(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Item")
	state := State(cx)
	if state == nil {
		panic(p.Name + ".Item must be made by a List's Item")
	}
	it := &pick.Item{
		Selected:    func() bool { return state().Selected },
		Highlighted: func() bool { return state().Highlighted },
		Disabled:    func() bool { return state().Disabled },
		Label:       func() string { return state().Title },
		Matches: func() []text.Range {
			m := state().Matches
			out := make([]text.Range, len(m))
			for i, r := range m {
				out[i] = text.Range{Start: r.Start, End: r.End}
			}
			return out
		},
	}
	pick.ProvideItem(cx, it)
	v = primitive.Part{Slot: p.Slot("item"), PartStates: primitive.DataStates(func() []string { return it.States().Data })}.Bind(v)
	children := v.Children
	if len(children) == 0 {
		children = []core.Node{ItemText(cx, core.Text{}, core.Style{})}
	}
	out := primitive.Adopt(cx, base.SelectOption{Ref: v.Ref, Hooks: primitive.Hooks(v),
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: children, TestID: v.TestID}, v)
	// The choice reports the device that pressed.
	out = primitive.TrackInput(cx, out)
	if p.Choosing != nil {
		down, press := out.OnPressDown, out.OnPress
		if down != nil {
			out.OnPressDown = func(e core.PressEvent) { p.Choosing(func() { down(e) }) }
		}
		if press != nil {
			out.OnPress = func(e core.PressEvent) { p.Choosing(func() { press(e) }) }
		}
	}
	return out
}

// ItemText is the item's title as t, with the parts the query matched in
// match's style (bold when zero), or t's own content.
func ItemText(cx *core.Scope, t core.Text, match core.Style) core.Node {
	p := Use(cx, "ItemText")
	it := pick.UseItem(cx, p.Name+".ItemText")
	if reflect.ValueOf(match).IsZero() {
		match.FontWeight = core.FontWeightBold
	}
	t.PartStates = primitive.MergeStates(primitive.SlotStates(p.Slot("item-text")), t.PartStates)
	return it.Text(t, match)
}

// ItemIcon is v as a decorative picture of the item, hidden from
// assistive technology, with the slot "<name>-item-icon" and the item's
// states.
func ItemIcon(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "ItemIcon")
	it := pick.UseItem(cx, p.Name+".ItemIcon")
	return it.Icon(primitive.Part{Slot: p.Slot("item-icon")}.Bind(v))
}

// ItemIndicator is v as the mark of a selected item, hidden from
// assistive technology, mounted while the item is selected or always with
// keepMounted.
func ItemIndicator(cx *core.Scope, v core.View, keepMounted bool) core.Node {
	p := Use(cx, "ItemIndicator")
	it := pick.UseItem(cx, p.Name+".ItemIndicator")
	return it.Indicator(primitive.Part{Slot: p.Slot("item-indicator")}.Bind(v), keepMounted)
}

// GroupHeader is a group's header row, a base.SelectGroupLabel of v with
// the slot "<name>-group"; without children it shows a GroupLabel.
func GroupHeader(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Group")
	UseGroup(cx, p.Name+".Group")
	v = primitive.Part{Slot: p.Slot("group")}.Bind(v)
	children := v.Children
	if len(children) == 0 {
		children = []core.Node{core.Func(func(cx *core.Scope) core.Node { return GroupLabel(cx, core.Text{}) })}
	}
	return primitive.Adopt(cx, base.SelectGroupLabel{Ref: v.Ref, Hooks: primitive.Hooks(v),
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: children, TestID: v.TestID}, v)
}

// GroupLabel is the group's title as t, with the slot "<name>-group-label".
func GroupLabel(cx *core.Scope, t core.Text) core.Node {
	p := Use(cx, "GroupLabel")
	g := UseGroup(cx, p.Name+".GroupLabel")
	t.PartStates = primitive.MergeStates(primitive.SlotStates(p.Slot("group-label")), t.PartStates)
	if t.Content == "" && t.ContentFunc == nil {
		t.ContentFunc = g.Title
	}
	return t
}

// Separator is a line between parts of the popup, a base.SelectSeparator
// of v hidden from screen readers, with the slot "<name>-separator".
func Separator(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Separator")
	v = primitive.Part{Slot: p.Slot("separator")}.Bind(v)
	return primitive.Adopt(cx, base.SelectSeparator{Ref: v.Ref, Hooks: primitive.Hooks(v),
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID}, v)
}

// Empty is v while no item matches and the items neither load nor failed,
// a base.SelectEmpty with the slot "<name>-empty".
func Empty(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Empty")
	v = primitive.Part{Slot: p.Slot("empty")}.Bind(v)
	return base.SelectEmpty{Ref: v.Ref, Hooks: primitive.Hooks(v),
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children, TestID: v.TestID}
}

// Status says the items load, with loading ("Loading" when nil), or why
// they failed, with failed (the message when nil): a base.SelectStatus of
// v, a status screen readers hear with the slot "<name>-status" and
// "loading" or "error".
func Status(cx *core.Scope, v core.View, loading core.Node, failed func(message string) core.Node) core.Node {
	p := Use(cx, "Status")
	if loading == nil {
		loading = core.Text{Content: "Loading"}
	}
	v = primitive.Part{Slot: p.Slot("status")}.Bind(v)
	return base.SelectStatus{Ref: v.Ref, Hooks: primitive.Hooks(v), Loading: loading, Error: failed,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID}
}

// Arrow is v as the popup's arrow, pointing at the trigger's center from
// the popup's edge facing it: place it in the Content. It shows the slot
// "<name>-arrow" and "side", is hidden from assistive technology and
// hidden in a sheet and until the popup is placed.
func Arrow(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Arrow")
	size := core.NewSignal(cx, core.Size{})
	layout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		size.Set(b.Size)
		if layout != nil {
			layout(b)
		}
	}
	style := v.StyleFunc
	own := v.Style
	v.StyleFunc = func() core.Style {
		s := own
		if style != nil {
			s = s.Merge(style())
		}
		s.Position = core.Absolute
		sz := size.Get()
		center := core.Points(p.anchorCenter())
		switch p.Side() {
		case "top":
			s.Top, s.Left = core.Pct(100), core.Pt(center-sz.Width/2)
		case "left":
			s.Left, s.Top = core.Pct(100), core.Pt(center-sz.Height/2)
		case "right":
			s.Right, s.Top = core.Pct(100), core.Pt(center-sz.Height/2)
		default:
			s.Bottom, s.Left = core.Pct(100), core.Pt(center-sz.Width/2)
		}
		if p.Sheet || !p.placed.Get() {
			s.Display = core.DisplayNone
		}
		return s
	}
	v.Style = core.Style{}
	v.NoFocus = true
	return primitive.Part{
		Slot:   p.Slot("arrow"),
		Hidden: func() bool { return true },
		PartStates: primitive.DataStates(func() []string {
			return []string{primitive.DataValue(primitive.DataSide, p.Side())}
		}),
	}.Bind(v)
}
