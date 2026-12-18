package popuplist

import (
	"reflect"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/internal/pick"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
)

// Content is the popup, or the sheet, an overlay panel of v placed against
// the trigger: its children mount while the list shows, from its first
// opening on with KeepMounted, and the list's keys are bound while it is
// open. v shows the slot "<name>-content", "open" or "closed", the motion
// phases, "side", "align" and "presentation=sheet", is as wide as the
// trigger unless its style says otherwise, and what it renders reads the
// overlay's variables.
func Content(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Content")
	v = primitive.Part{Slot: p.Slot("content")}.Bind(v)
	children := slices.Clip(v.Children)
	v.Children = []core.Node{
		core.Show{
			When: func() bool { return p.ov.Shown() || p.o.KeepMounted && p.ever.Get() },
			Then: func(*core.Scope) core.Node { return core.Group(children) },
		},
		p.Keys(),
	}
	own, style := v.Style, v.StyleFunc
	v.Style = core.Style{}
	v.StyleFunc = func() core.Style {
		var s core.Style
		if w := p.width.Get(); w > 0 && !p.ov.Sheet() {
			s.Width = core.Pt(w)
		}
		s = s.Merge(own)
		if style != nil {
			s = s.Merge(style())
		}
		return s
	}
	placement := p.o.Placement
	if placement == 0 {
		placement = core.PlaceBottom
	}
	align := p.o.Align
	if align == 0 {
		align = core.AlignStart
	}
	at := overlay.Placement{
		Anchor:       behavior.Anchor{Ref: p.anchor},
		Side:         behavior.SideOf(placement),
		Align:        align,
		SideOffset:   p.o.Offset,
		HoldToRoom:   true,
		Presentation: p.o.Presentation,
	}
	if p.cover != nil {
		at.Cover, at.CoverShown = p.cover, p.coverShown.Get
	}
	return p.ov.Anchored(cx, at, v, core.RoleNone)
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

// RowState is an item's row as a List's Item draws it.
type RowState struct {
	Value, Title, Group string
	// Index is the item's in the items, -1 none.
	Index int
	// Highlighted follows the keyboard and the pointer, Selected the
	// value.
	Highlighted, Selected, Disabled bool
	// Matches are the parts of Title the query matched.
	Matches []text.Range
}

// row is the state of an item's row, which its parts read.
type itemRow struct {
	entry *core.Memo[row]
	state *core.Memo[RowState]
}

var rowKey = core.NewKey[*itemRow]("nsgo-ui/popuplist.row", nil)

// State is the item of the row around cx, nil outside one.
func State(cx *core.Scope) func() RowState {
	if r := rowKey.Use(cx); r != nil {
		return r.state.Get
	}
	return nil
}

// List is the list's rows in v's place: a core.Scroll with the listbox
// role, named as the component unless v is, holding a virtualized
// core.List, so the popup is as tall as its rows up to its room. item
// makes each item's row and group each group's header, Item and
// GroupHeader by default. v's class and style are the scroll's; the view
// around it shows the slot "<name>-list".
func List(cx *core.Scope, v core.View, item func(cx *core.Scope) core.Node, group func(cx *core.Scope) core.Node) core.Node {
	p := Use(cx, "List")
	if item == nil {
		item = func(cx *core.Scope) core.Node { return Item(cx, core.View{}) }
	}
	if group == nil {
		group = func(cx *core.Scope) core.Node { return GroupHeader(cx, core.View{}) }
	}
	virt := behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
		Count: func() int { return len(p.rows.Get().rows) },
		Key: func(i int) any {
			if keys := p.rows.GetUntracked().keys; i < len(keys) {
				return keys[i]
			}
			return i
		},
		EstimatedSize: rowSize,
		OnEnd:         p.o.OnLoadMore,
		Row:           func(cx *core.Scope, r behavior.VirtualRow) core.Node { return p.row(cx, r, item, group) },
	})
	p.virt = virt
	cx.Cleanup(func() {
		if p.virt == virt {
			p.virt = nil
		}
	})
	list := virt.List(core.List{
		Viewport:              core.ListViewportParent,
		ViewabilityConfig:     core.ViewabilityConfig{ItemVisiblePercentThreshold: 99.5},
		OnViewableItemsChange: p.viewable,
	})
	label, labelFunc := v.Label, v.LabelFunc
	if label == "" && labelFunc == nil && p.o.Component != nil {
		labelFunc = p.o.Component.Label
	}
	scroll := core.Scroll{Role: core.RoleListbox, Label: label, LabelFunc: labelFunc,
		Class: v.Class, Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}.Merge(v.Style), StyleFunc: v.StyleFunc,
		Children: []core.Node{list}}
	v.Label, v.LabelFunc, v.Class, v.StyleFunc = "", nil, "", nil
	v.Style = core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}
	v.Children = []core.Node{scroll}
	return primitive.Part{Slot: p.Slot("list")}.Bind(v)
}

// row is the row at r: a group's header or an item's.
func (p *Popup) row(cx *core.Scope, vr behavior.VirtualRow, item, group func(cx *core.Scope) core.Node) core.Node {
	entry := core.NewMemo(cx, func() row {
		if rows := p.rows.Get().rows; vr.Index() >= 0 && vr.Index() < len(rows) {
			return rows[vr.Index()]
		}
		return row{item: -1}
	})
	if core.Untracked(cx, entry.Get).header {
		groupKey.Provide(cx, &Group{Title: func() string { return entry.Get().title }})
		return group(cx)
	}
	r := &itemRow{entry: entry}
	highlighted := core.NewMemo(cx, func() bool { i := entry.Get().item; return i >= 0 && p.isHighlighted(i) })
	selected := core.NewMemo(cx, func() bool {
		i, items := entry.Get().item, p.items.Get()
		return p.o.Selected != nil && i >= 0 && i < len(items) && p.o.Selected(items[i].Value)
	})
	r.state = core.NewMemoFunc(cx, func() RowState {
		i, items := entry.Get().item, p.items.Get()
		if i < 0 || i >= len(items) {
			return RowState{Index: -1}
		}
		it := items[i]
		s := RowState{Value: it.Value, Title: it.Title, Group: it.Group, Index: i, Disabled: it.Disabled,
			Highlighted: highlighted.Get(), Selected: selected.Get()}
		if p.Searchable() {
			s.Matches = p.ranges(it.Title, p.Query())
		}
		return s
	}, func(a, b RowState) bool {
		return a.Value == b.Value && a.Title == b.Title && a.Group == b.Group && a.Index == b.Index && a.Disabled == b.Disabled &&
			a.Highlighted == b.Highlighted && a.Selected == b.Selected && slices.Equal(a.Matches, b.Matches)
	})
	rowKey.Provide(cx, r)
	return item(cx)
}

// Item is an item's row of v, made by a List's item: an option the
// pointer highlights and a press chooses, which keeps the keyboard where it
// is. It shows the slot "<name>-item", "highlighted", "selected" and
// "disabled", and its parts (ItemText, ItemIcon, ItemIndicator) read the
// item. Without children it shows the item's text.
func Item(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Item")
	r := rowKey.Use(cx)
	if r == nil {
		panic(p.Name + ".Item must be made by a List's Item")
	}
	state := r.state.Get
	it := &pick.Item{
		Selected:    func() bool { return state().Selected },
		Highlighted: func() bool { return state().Highlighted },
		Disabled:    func() bool { return state().Disabled },
		Label:       func() string { return state().Title },
		Matches:     func() []text.Range { return state().Matches },
	}
	pick.ProvideItem(cx, it)
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	me := v.Ref
	cx.Effect(func() {
		if i := r.entry.Get().item; i >= 0 && p.a11y.Get() == i {
			cx.Untrack(func() {
				me.SetAccessibilityFocus()
				p.a11y.Set(-1)
			})
		}
	})
	if len(v.Children) == 0 {
		v.Children = []core.Node{ItemText(cx, core.Text{}, core.Style{})}
	}
	if p.cover != nil {
		v.Children = append(slices.Clip(v.Children), core.Show{When: it.Selected, Then: func(*core.Scope) core.Node {
			return core.View{Ref: p.cover, NoFocus: true, PointerEvents: core.PointerEventsNone,
				Style:    core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)},
				OnLayout: func(core.Bounds) { p.coverShown.Set(true) }}
		}})
	}
	desktop := core.Untracked(cx, cx.Env().Desktop)
	downed := false
	item := func() int { return r.entry.GetUntracked().item }
	choose := func() {
		if p.ov.Peek() {
			p.choose(item(), behavior.ReasonItemPress)
		}
	}
	v = primitive.Part{
		Slot:       p.Slot("item"),
		Role:       core.RoleOption,
		NoFocus:    true,
		LabelFunc:  it.Label,
		Disabled:   it.Disabled,
		Selected:   it.Selected,
		PartStates: it.States,
		// Desktops choose as the button goes down, so a Search part keeps
		// the keyboard; the press that ends it chooses nothing more.
		OnPress: func(core.PressEvent) {
			if !downed {
				choose()
			}
			downed = false
		},
	}.Bind(v)
	// The pointer highlights a row while no button is down, or while a
	// press on the trigger drags over the rows.
	v.OnMouseMove = primitive.Chain(func(e core.MouseEvent) {
		switch i := item(); {
		case i < 0:
		case e.PressedButton == core.MouseButtonNone:
			p.hovered(i, e.PagePosition)
		case p.drag.active:
			p.dragged(i, e.PagePosition)
		}
	}, v.OnMouseMove)
	v.OnMouseLeave = primitive.Chain(func(core.MouseEvent) {
		if p.drag.active && p.drag.over == item() {
			p.drag.over = -1
		}
	}, v.OnMouseLeave)
	// A platform that reports the release where it is, rather than to the
	// trigger the press began on.
	v.OnMouseUp = primitive.Chain(func(core.MouseButtonEvent) {
		if p.drag.active {
			p.released()
		}
	}, v.OnMouseUp)
	v = primitive.TrackInput(cx, v)
	v.OnPressDown = primitive.Chain(v.OnPressDown, func(e core.PressEvent) {
		if desktop && !e.Keyboard {
			downed = true
			agent.WithSource(cx, primitive.SourceOf(cx, e), choose)
		}
	})
	return v
}

// ItemText is the item's title as t, with the parts the query matched in
// match's style (bold when zero), or t's own content.
func ItemText(cx *core.Scope, t core.Text, match core.Style) core.Node {
	p := Use(cx, "ItemText")
	it := pick.UseItem(cx, p.Name+".ItemText")
	if reflect.ValueOf(match).IsZero() {
		match.FontWeight = core.FontWeightBold
	}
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

// GroupHeader is a group's header row of v, a heading with the slot
// "<name>-group"; without children it shows a GroupLabel.
func GroupHeader(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Group")
	UseGroup(cx, p.Name+".Group")
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Func(func(cx *core.Scope) core.Node { return GroupLabel(cx, core.Text{}) })}
	}
	return primitive.Part{Slot: p.Slot("group"), Role: core.RoleHeader, NoFocus: true}.Bind(v)
}

// GroupLabel is the group's title as t, unless t has content of its own.
func GroupLabel(cx *core.Scope, t core.Text) core.Node {
	Use(cx, "GroupLabel")
	g := UseGroup(cx, "GroupLabel")
	if t.Content == "" && t.ContentFunc == nil {
		t.ContentFunc = g.Title
	}
	return t
}

// Separator is a line between parts of the popup, v hidden from screen
// readers, with the slot "<name>-separator".
func Separator(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Separator")
	return primitive.Part{Slot: p.Slot("separator"), Hidden: func() bool { return true }}.Bind(v)
}

// Empty is v while no item matches and the items neither load nor failed,
// with the slot "<name>-empty".
func Empty(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Empty")
	v = primitive.Part{Slot: p.Slot("empty")}.Bind(v)
	return core.Show{When: func() bool { return p.empty() && !p.busy() }, Then: func(*core.Scope) core.Node { return v }}
}

// Status says the items load, with loading ("Loading" when nil), or why
// they failed, with failed (the message when nil): v as a status screen
// readers hear, with the slot "<name>-status" and "loading" or "error". It
// shows nothing otherwise.
func Status(cx *core.Scope, v core.View, loading core.Node, failed func(message string) core.Node) core.Node {
	p := Use(cx, "Status")
	if loading == nil {
		loading = core.Text{Content: "Loading"}
	}
	v = primitive.Part{Slot: p.Slot("status"), Role: core.RoleStatus, PartStates: primitive.DataStates(func() []string {
		if p.failed() != "" {
			return []string{"error"}
		}
		return []string{primitive.DataLoading}
	})}.Bind(v)
	v.Children = append(slices.Clip(v.Children), core.Dynamic(func(*core.Scope) core.Node {
		if message := p.failed(); message != "" {
			if failed != nil {
				return failed(message)
			}
			return core.Text{Content: message}
		}
		return loading
	}))
	return core.Show{When: p.busy, Then: func(*core.Scope) core.Node { return v }}
}

// Search is in as the field that filters the rows by title: the query is
// its text, which each opening empties, and a desktop's popup focuses it as
// it opens. It is named "Search" unless in is.
func Search(cx *core.Scope, in core.Input) core.Node {
	p := Use(cx, "Input")
	cx.Untrack(func() { p.searches.Update(func(n int) int { return n + 1 }) })
	if in.Ref == nil {
		in.Ref = new(core.Ref)
	}
	ref := in.Ref
	p.search = ref
	cx.Cleanup(func() {
		if p.cx.Disposed() {
			return
		}
		p.searches.Update(func(n int) int { return n - 1 })
		if p.search == ref {
			p.search = nil
		}
	})
	if in.Label == "" && in.LabelFunc == nil && len(in.LabelledBy) == 0 {
		in.Label = "Search"
	}
	in.Value = p.Query
	in.OnChange = primitive.Chain(p.edited, in.OnChange)
	return in
}

// Arrow is v as the popup's arrow, pointing at the trigger from the
// popup's edge facing it: place it in the Content. It shows the slot
// "<name>-arrow", "side" and "clamped", is hidden from assistive
// technology and hidden in a sheet and until the popup is placed.
func Arrow(cx *core.Scope, v core.View) core.Node {
	p := Use(cx, "Arrow")
	return primitive.Part{Slot: p.Slot("arrow")}.Bind(p.ov.Arrow(cx, v))
}
