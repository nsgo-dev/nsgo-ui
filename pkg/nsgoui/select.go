package nsgoui

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	selectctl "github.com/nsgo-dev/nsgo-ui/pkg/select"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Select wraps ui.Select[T] and registers a semantic "select" entry: a
// select.Root (selectctl) in ui.Select's look.
type Select[T comparable] ui.Select[T]

// Render implements core.Node.
func (s Select[T]) Render(cx *core.Scope) core.Node {
	return compactForms(cx, func(cx *core.Scope, sheet bool) core.Node { return s.render(cx, sheet) })
}

// render builds the select, opening as a sheet in a small window's forms.
func (s Select[T]) render(cx *core.Scope, sheet bool) core.Node {
	us := ui.Select[T](s)
	field := primitive.FieldOf(cx)
	options := func() []ui.Option[T] {
		if us.OptionsFunc != nil {
			return us.OptionsFunc()
		}
		return us.Options
	}
	items := func() []selectctl.Option[T] {
		opts := options()
		out := make([]selectctl.Option[T], len(opts))
		for i, o := range opts {
			out[i] = selectctl.Option[T]{Value: o.Value, Label: optionLabel(o), Disabled: is(o.Disabled), Group: o.Group}
		}
		return out
	}
	// chosen is the index of the option Value holds, -1 none.
	chosen := core.NewMemo(cx, func() int {
		if us.Value == nil {
			return -1
		}
		v := us.Value()
		for i, o := range options() {
			if o.Value == v {
				return i
			}
		}
		return -1
	})
	open := core.NewSignal(cx, false)
	presentation := behavior.PresentPopover
	if sheet {
		presentation = behavior.PresentSheet
	}
	root, own := pickerStyle(us.Style)
	trigger := core.View{TestID: us.TestID, Invalid: us.Invalid,
		LabelledBy: field.LabelledBy(us.LabelledBy, us.Label != "" || us.LabelFunc != nil),
		Style:      core.Style{Group: "button", CornerRadius: ui.RadiusControl, FocusVisible: ui.FocusRing(2)},
		Children:   []core.Node{selectField(cx, own, options, chosen.Get, us, open.Get)}}
	children := []core.Node{selectctl.Trigger{View: trigger}}
	if us.OnClear != nil {
		children = append(children, selectctl.Clear{View: core.View{Style: clearStyle,
			Children: []core.Node{core.Icon{SVGFunc: lucide.X, Style: core.Style{Width: core.Pt(iconSize - 2), Height: core.Pt(iconSize - 2), Color: core.ColorTextMuted}}}}})
	}
	children = append(children, selectctl.Content{View: selectPopup(cx, us, options, sheet)})
	selectRoot := selectctl.Root[T]{
		View: core.View{Disabled: us.Disabled, Style: root, LabelFunc: func() string {
			for _, l := range []string{call(us.LabelFunc), us.Label, field.LabelText()} {
				if l != "" {
					return l
				}
			}
			return textOf(us.Placeholder, us.PlaceholderFunc)
		}, Children: children},
		ItemsFunc:    items,
		TriggerRef:   us.Ref,
		Presentation: presentation,
		NoItemAlign:  us.Placement != core.PlaceDefault,
		Placement:    us.Placement,
		Align:        us.Align,
		Offset:       4,
		Open:         open.Get,
		OnOpenChange: func(v bool, _ *primitive.Details) { open.Set(v) },
		Value: func() []T {
			if i := chosen.Get(); i >= 0 {
				if opts := options(); i < len(opts) {
					return []T{opts[i].Value}
				}
			}
			return nil
		},
		OnValueChange: func(next []T, d *primitive.Details) {
			switch {
			case len(next) > 0 && us.OnChange != nil:
				us.OnChange(next[0])
			case len(next) == 0 && us.OnClear != nil:
				us.OnClear()
			default:
				d.Cancel()
			}
		},
	}
	if us.Searchable {
		selectRoot.DefaultQuery = us.DefaultQuery
		if us.Query != nil {
			ownQuery := core.NewSignal(cx, us.DefaultQuery)
			selectRoot.Query = func() string {
				if q := us.Query(); q != nil {
					return *q
				}
				return ownQuery.Get()
			}
			onOpen := selectRoot.OnOpenChange
			selectRoot.OnOpenChange = func(v bool, d *primitive.Details) {
				ownQuery.Set(us.DefaultQuery)
				onOpen(v, d)
			}
			selectRoot.OnQueryChange = func(q string, _ *primitive.Details) {
				if core.Untracked(cx, us.Query) == nil {
					ownQuery.Set(q)
				}
				if us.OnQueryChange != nil {
					us.OnQueryChange(q)
				}
			}
		} else if us.OnQueryChange != nil {
			selectRoot.OnQueryChange = func(q string, _ *primitive.Details) { us.OnQueryChange(q) }
		}
	}
	return selectRoot
}

// optionLabel is what an option of a ui.Select shows.
func optionLabel[T comparable](o ui.Option[T]) string {
	if l := call(o.LabelFunc); l != "" {
		return l
	}
	if o.Label != "" {
		return o.Label
	}
	return fmt.Sprint(o.Value)
}

// selectField is ui.Select's field: the chosen option's Leading, its label
// or the placeholder, and a chevron, its rim the accent while open.
func selectField[T comparable](cx *core.Scope, own core.Style, options func() []ui.Option[T], chosen func() int, us ui.Select[T], open func() bool) core.Node {
	colors := ui.ColorsOf(cx)
	leading := core.Dynamic(func(*core.Scope) core.Node {
		opts := options()
		if i := chosen(); i >= 0 && i < len(opts) && opts[i].Leading != nil {
			return opts[i].Leading
		}
		return core.Group(nil)
	})
	filled := func() bool { return chosen() >= 0 }
	text := selectctl.Value{Placeholder: us.Placeholder, PlaceholderFunc: us.PlaceholderFunc, Text: core.Text{MaxLines: 1,
		Style: ui.TypeBody.Merge(core.Style{FontSize: own.FontSize, LineHeight: own.LineHeight, FlexGrow: 1, FlexShrink: core.Shrink(1)}),
		StyleFunc: func() core.Style {
			if filled() {
				return core.Style{Color: colors.Text()}
			}
			return core.Style{Color: colors.Faint()}
		}}}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pt(ui.ButtonHeight),
		Padding: core.Edges{Left: 10, Right: 8}, CornerRadius: ui.RadiusControl, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1,
		Transition: quick}.Merge(own),
		StyleFunc: func() core.Style {
			border := colors.FieldBorder()
			if open() {
				border = colors.Accent()
			}
			return core.Style{Background: colors.Surface(), BorderColor: border,
				GroupStyle: &core.GroupStyle{Hover: &core.Style{Background: colors.Hover()}, Active: &core.Style{Background: colors.Pressed()}}}
		},
		Children: []core.Node{leading, text, core.Icon{SVGFunc: lucide.ChevronDown, Style: core.Style{Width: core.Pt(iconSize - 2), Height: core.Pt(iconSize - 2), Color: core.ColorTextMuted}}}}
}

// selectPopup is ui.Select's popup, or its sheet: the search field and
// what shows while nothing matches with Searchable, and the rows.
func selectPopup[T comparable](cx *core.Scope, us ui.Select[T], options func() []ui.Option[T], sheet bool) core.View {
	var children []core.Node
	if us.Searchable {
		children = append(children, selectctl.Input{View: searchInput(cx, core.Input{Placeholder: us.SearchPlaceholder, PlaceholderFunc: us.SearchPlaceholderFunc,
			LabelFunc: func() string {
				if p := textOf(us.SearchPlaceholder, us.SearchPlaceholderFunc); p != "" {
					return p
				}
				return "Search"
			}})})
	}
	row, rowLook := menuRow(cx, sheet)
	children = append(children, selectctl.List{View: core.View{Style: core.Style{MaxHeight: core.Pt(320)}},
		Item: func(cx *core.Scope) core.Node {
			it := core.Untracked(cx, selectctl.ItemOf[T](cx))
			opts := core.Untracked(cx, options)
			if it.Index < 0 || it.Index >= len(opts) {
				return nil
			}
			o := opts[it.Index]
			id := o.TestID
			if id == "" && us.TestID != "" {
				id = us.TestID + "-" + strconv.Itoa(it.Index)
			}
			content := []core.Node{}
			if o.Leading != nil {
				content = append(content, o.Leading)
			}
			content = append(content, selectctl.ItemText{Text: core.Text{MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), Color: core.ColorText})}})
			if o.Trailing != nil {
				content = append(content, o.Trailing)
			}
			return selectctl.Item{View: core.View{TestID: id, Style: row, StyleFunc: rowLook, Children: content}}
		},
		Group: func(cx *core.Scope) core.Node {
			return selectctl.Group{View: core.View{Style: ui.TypeCaption.Merge(core.Style{Padding: core.Edges{Top: 6, Right: 8, Bottom: 3, Left: 8}}),
				Children: []core.Node{selectctl.GroupLabel{Text: core.Text{Style: core.Style{Color: core.ColorTextMuted}}}}}}
		}})
	if us.Searchable {
		children = append(children, selectctl.Empty{View: core.View{Children: []core.Node{core.Text{
			Style: ui.TypeBody.Merge(core.Style{Padding: core.All(12), TextAlign: core.TextAlignCenter, Color: core.ColorTextMuted}),
			ContentFunc: func() string {
				if e := textOf(us.Empty, us.EmptyFunc); e != "" {
					return e
				}
				return "Nothing found"
			}}}}})
	}
	surface := popupSurface(cx, sheet)
	if !sheet {
		base := surface
		surface = func() core.Style { return base().Merge(us.PopupStyle) }
	}
	return core.View{StyleFunc: surface, Children: children}
}
