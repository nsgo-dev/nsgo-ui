package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// theme styles the headless components with the app's palette. The
// components report their states (selected, checked, expanded, disabled,
// focused, highlighted) on their elements, so one style with state styles
// covers every part without reading component state.
type theme struct {
	cx *core.Scope
	ui.Colors
}

func newTheme(cx *core.Scope) theme { return theme{cx: cx, Colors: ui.ColorsOf(cx)} }

func (t theme) card() core.Style {
	return core.Style{
		Background:   t.Surface(),
		BorderWidth:  1,
		BorderColor:  t.Border(),
		CornerRadius: 10,
		Padding:      core.All(16),
		Gap:          12,
	}
}

// grow is a card that shares a row with others.
func (t theme) grow() core.Style {
	return t.card().Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0)})
}

func (t theme) focusRing() *core.Style {
	return &core.Style{BorderColor: t.Accent(), BorderWidth: 2}
}

// control is a bordered pressable part: a tab, a radio, a toolbar item, a
// trigger. Selected, checked, pressed and expanded parts fill with the
// accent color.
func (t theme) control() core.Style {
	on := &core.Style{Background: t.Accent(), BorderColor: t.Accent(), Color: t.OnAccent()}
	return core.Style{
		Direction:    core.Row,
		AlignItems:   core.AlignCenter,
		Gap:          6,
		Padding:      core.Symmetric(6, 12),
		CornerRadius: 6,
		BorderWidth:  1,
		BorderColor:  t.Border(),
		Background:   t.Background(),
		Color:        t.Text(),
		Hover:        &core.Style{Background: t.Hover()},
		Selected:     on,
		Checked:      on,
		Pressed:      on,
		Expanded:     &core.Style{BorderColor: t.Accent()},
		FocusVisible: t.focusRing(),
		Disabled:     &core.Style{Opacity: core.Alpha(0.45)},
	}
}

// row is an option or menu item in a list: highlighted and focused rows
// tint, selected rows show the accent color.
func (t theme) row() core.Style {
	return core.Style{
		Direction:    core.Row,
		AlignItems:   core.AlignCenter,
		Padding:      core.Symmetric(6, 10),
		CornerRadius: 6,
		Color:        t.Text(),
		Hover:        &core.Style{Background: t.Hover()},
		Focus:        &core.Style{Background: t.Hover()},
		Selected:     &core.Style{Background: t.Accent(), Color: t.OnAccent()},
		Disabled:     &core.Style{Opacity: core.Alpha(0.45)},
	}
}

// list frames a listbox, a menu or a popup list.
func (t theme) list() core.Style {
	return core.Style{
		Padding:      core.All(4),
		Gap:          2,
		CornerRadius: 8,
		BorderWidth:  1,
		BorderColor:  t.Border(),
		Background:   t.Background(),
		FocusVisible: t.focusRing(),
	}
}

// panel is a floating overlay panel: a popover, a menu, a dialog.
func (t theme) panel() core.Style {
	return t.list().Merge(core.Style{
		Padding:      core.All(12),
		Gap:          10,
		Background:   t.Surface(),
		ShadowColor:  core.RGBA(0x000000, 0.25),
		ShadowOffset: core.Point{Y: 4},
		ShadowRadius: 12,
	})
}

func (t theme) backdrop() core.Style {
	return core.Style{Background: core.RGBA(0x000000, 0.35)}
}

func (t theme) caption() core.Style {
	return ui.TypeCaption.Merge(core.Style{Color: t.Muted()})
}

func (t theme) mono() core.Style {
	return core.Style{FontFamily: ui.Mono, FontSize: 11, LineHeight: 15}
}

func (t theme) codeBox() core.Style {
	return core.Style{
		Background:   t.Background(),
		BorderWidth:  1,
		BorderColor:  t.Border(),
		CornerRadius: 8,
		Padding:      core.All(10),
		Gap:          4,
	}
}

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

// labelled stacks a caption over its control.
func labelled(t theme, caption string, control core.Node) core.Node {
	return core.View{
		Style: core.Style{Gap: 6},
		Children: []core.Node{
			core.Text{Content: caption, Style: t.caption()},
			control,
		},
	}
}

// title is a card's heading.
func title(s string) core.Node { return core.Text{Content: s, Style: ui.TypeTitle} }

func hstack(gap core.Points, children ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, Gap: gap, AlignItems: core.AlignCenter, Wrap: core.Wrap}, Children: children}
}
