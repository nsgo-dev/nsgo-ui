package nsgoui

import (
	"cmp"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// nsgo/ui's controls render nsgo/base's, which take no part of a headless
// component's view, so the wrappers render the headless components with
// nsgo/ui's look made here from what ui exports. The measures and styles
// follow ui's ButtonVariant, Size, Checkbox, Slider and Select.

// quick is ui's transition of a control's fill and edge between states.
var quick = core.Transition{Duration: 120 * time.Millisecond, Easing: core.EaseOut,
	Properties: core.TransitionBackground | core.TransitionBorder}

// iconSize is ui's icon beside text of the body's size, and its
// checkbox's box.
const iconSize core.Points = 16

// selectionGroup is the group a checkbox's row styles its box and label
// by.
const selectionGroup = "nsgoui-selection"

// pick returns standard, small or large by the size.
func pick[T any](s ui.Size, standard, small, large T) T {
	switch s {
	case ui.SizeSmall:
		return small
	case ui.SizeLarge:
		return large
	}
	return standard
}

// buttonHeight is a button's height at s, taller where it is reached by
// touch.
func buttonHeight(s ui.Size, touch bool) core.Points {
	if !touch {
		return s.Height()
	}
	return pick[core.Points](s, 44, 40, 48)
}

// buttonLook is ui.Button's look for b: the pressable's style and focus
// ring, and its face, which follows the pressable's press and expanded states.
func buttonLook(cx *core.Scope, b Button) (core.Style, func() core.Style, core.Node) {
	height := buttonHeight(b.Size, ui.Touch(cx))
	colors := ui.ColorsOf(cx)
	fg := colors.Text
	switch {
	case b.Color != nil:
		fg = func() core.Color { return core.RGB(0xffffff) }
	case b.Variant == ui.ButtonPrimary:
		fg = colors.OnAccent
	case b.Variant == ui.ButtonTinted:
		fg = colors.Accent
	case b.Variant == ui.ButtonDanger:
		fg = colors.Danger
	}
	fill := func() (rest, expanded, pressed core.Color) {
		switch {
		case b.Color != nil:
			c := b.Color()
			return c, ui.Mix(c, ui.Black(1), 0.14), ui.Mix(c, ui.Black(1), 0.24)
		case b.Variant == ui.ButtonPrimary:
			p := cx.Palette()
			return p.Accent, p.AccentPressed, p.AccentPressed
		case b.Variant == ui.ButtonSecondary:
			text := colors.Text()
			return ui.Alpha(text, 0.08), ui.Alpha(text, 0.14), ui.Alpha(text, 0.18)
		case b.Variant == ui.ButtonTinted, b.Variant == ui.ButtonDanger:
			tone := fg()
			return ui.Alpha(tone, 0.11), ui.Alpha(tone, 0.18), ui.Alpha(tone, 0.25)
		case b.Variant == ui.ButtonOutline:
			return colors.Surface(), colors.Inset(), colors.Pressed()
		}
		return 0, colors.Inset(), colors.Pressed()
	}
	var children []core.Node
	if b.Icon != nil {
		glyph, tint := b.IconSize, b.Tint
		if glyph == 0 {
			glyph = pick[core.Points](b.Size, 14, 12, 16)
		}
		if tint == nil {
			tint = fg
		}
		children = append(children, core.Icon{
			SVGFunc:   b.Icon,
			Style:     core.Style{Width: core.Pt(glyph), Height: core.Pt(glyph)},
			StyleFunc: func() core.Style { return core.Style{Color: tint()} },
		})
	}
	text := pick(b.Size, ui.TypeBody, ui.TypeCaption, core.Style{FontSize: 14, LineHeight: 20})
	textStyle := core.Style{FontSize: text.FontSize, FontWeight: ui.Regular}.Merge(b.TextStyle)
	labelStyle := func() core.Style { return core.Style{Color: cmp.Or(b.TextStyle.Color, fg())} }
	hasText := b.Text != "" || b.TextFunc != nil
	hasShortcut := hasText && b.Shortcut != ""
	if hasText || b.Icon == nil {
		content := core.Text{Content: b.Text, ContentFunc: b.TextFunc, Style: textStyle, StyleFunc: labelStyle}
		if content.ContentFunc != nil {
			content.Content = ""
		}
		if hasShortcut {
			content.MaxLines = 1
			content.Style = core.Style{FontSize: text.FontSize, FontWeight: ui.Regular, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}.Merge(b.TextStyle)
		}
		children = append(children, content)
	}
	if hasShortcut {
		children = append(children, core.Show{
			When: func() bool { return cx.Env().HardwareKeyboard() },
			Then: func(cx *core.Scope) core.Node {
				id := ""
				if b.TestID != "" {
					id = b.TestID + "-shortcut"
				}
				return core.Text{
					ContentFunc: func() string { return cx.KeyLabel(b.Shortcut) },
					MaxLines:    1,
					TestID:      id,
					Style:       core.Style{FontSize: text.FontSize, FontWeight: ui.Regular, FlexShrink: core.NoShrink},
					StyleFunc:   func() core.Style { return core.Style{Color: ui.Alpha(cmp.Or(b.TextStyle.Color, fg()), 0.6)} },
				}
			},
		})
	}
	withBusyLabel := b.Busy != nil && (b.BusyLabel != "" || b.BusyLabelFunc != nil)
	if b.Busy != nil {
		children = busyContent(b, children, textStyle, labelStyle, withBusyLabel)
	}
	shape := core.Style{Height: core.Pt(height), Padding: core.Symmetric(0, pick[core.Points](b.Size, 14, 10, 18))}
	var minWidth core.Length
	if !hasText && b.Icon != nil {
		side := cmp.Or(b.Side, height)
		shape = core.Style{Width: core.Pt(side), Height: core.Pt(side)}
		if withBusyLabel {
			minWidth, shape.Width = shape.Width, core.Length{}
		}
	}
	style := core.Style{Group: "button", FlexGrow: b.Flex, FlexShrink: core.Shrink(b.Flex), CornerRadius: ui.RadiusControl,
		Height: shape.Height, Width: shape.Width, MinWidth: minWidth, FocusVisible: ui.FocusRing(2),
		Disabled: &core.Style{Opacity: core.Alpha(0.4)}}.Merge(b.Style)
	// Only the pressable takes the app's layout style; the face fills it
	// and follows its corners.
	shape.Height, shape.Width = core.Length{}, core.Length{}
	shape.FlexGrow, shape.FlexShrink, shape.MinHeight = 1, core.Shrink(1), core.Pt(0)
	if hasShortcut {
		shape.MinWidth = core.Pt(0)
	}
	face := func() core.Style {
		rest, expanded, pressed := fill()
		s := core.Style{CornerRadius: style.CornerRadius, BorderCurve: core.BorderCurveContinuous,
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6,
			Background: rest, Transition: quick,
			GroupStyle: &core.GroupStyle{Active: &core.Style{Background: pressed}, Expanded: &core.Style{Background: expanded}}}
		if b.Variant == ui.ButtonOutline && b.Color == nil {
			s.BorderWidth, s.BorderColor = 1, colors.Border()
		}
		return shape.Merge(s)
	}
	return style, nil, core.View{StyleFunc: face, Children: children}
}

// busyContent is a busy button's face: its content kept in place, under a
// spinner, with the busy label beside it when there is one.
func busyContent(b Button, children []core.Node, textStyle core.Style, labelStyle func() core.Style, withLabel bool) []core.Node {
	busyLabel := func() string { return cmp.Or(call(b.BusyLabelFunc), b.BusyLabel) }
	row := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, FlexShrink: core.Shrink(1)}
	content := core.View{Style: row, Children: children, AccessibilityElementsHidden: b.Busy,
		StyleFunc: func() core.Style {
			if b.Busy() {
				return core.Style{Opacity: core.Alpha(0)}
			}
			return core.Style{}
		}}
	spinner := ui.Spinner{Size: pick[core.Points](b.Size, 14, 12, 16), Tint: func() core.Color { return labelStyle().Color }}
	if !withLabel {
		return []core.Node{content, core.Show{When: b.Busy, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{spinner}}
		}}}
	}
	// The two rows share a grid cell, so the resting content still sets
	// the least width while the busy label can make the button wider.
	slot := core.GridLines{Start: core.GridLine(1)}
	row.GridColumn, row.GridRow = slot, slot
	content.Style = row
	busy := core.Show{When: b.Busy, Then: func(*core.Scope) core.Node {
		return core.View{Style: row, Children: []core.Node{spinner,
			core.Show{When: func() bool { return busyLabel() != "" }, Then: func(*core.Scope) core.Node {
				return core.Text{ContentFunc: busyLabel, Style: textStyle, StyleFunc: labelStyle}
			}},
		}}
	}}
	return []core.Node{core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "auto", AlignItems: core.AlignCenter,
		JustifyItems: core.AlignCenter, FlexShrink: core.Shrink(1)}, Children: []core.Node{content, busy}}}
}

// selectionRow is ui's selection control's row: its box, then its label,
// all of it pressable.
var selectionRow = core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinHeight: core.Pt(24),
	CornerRadius: ui.RadiusSmall, Group: selectionGroup, Disabled: &core.Style{Cursor: core.CursorDefault}}

// selectionLabel is a selection control's label: the app's children, or
// its text, faint while the control is disabled.
func selectionLabel(cx *core.Scope, content string, contentFunc func() string, children []core.Node) []core.Node {
	if children != nil {
		return children
	}
	if content == "" && contentFunc == nil {
		return nil
	}
	if contentFunc != nil {
		content = ""
	}
	colors := ui.ColorsOf(cx)
	return []core.Node{core.Text{Content: content, ContentFunc: contentFunc, Style: ui.TypeBody.Merge(core.Style{FlexShrink: core.Shrink(1)}), StyleFunc: func() core.Style {
		return core.Style{Color: colors.Text(), GroupStyle: &core.GroupStyle{Name: selectionGroup, Disabled: &core.Style{Color: colors.Faint()}}}
	}}}
}

// checkboxBox is ui.Checkbox's box: a check while checked and a dash while
// indeterminate, following the row's states.
func checkboxBox(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	shown := func(on func(*core.GroupStyle, *core.Style)) core.Style {
		gs := &core.GroupStyle{Name: selectionGroup}
		on(gs, &core.Style{Display: core.DisplayFlex})
		return core.Style{Display: core.DisplayNone, GroupStyle: gs}
	}
	check := core.View{Style: shown(func(gs *core.GroupStyle, s *core.Style) { gs.Checked = s }),
		Children: []core.Node{core.Canvas{
			Style: core.Style{Width: core.Pt(iconSize - 4), Height: core.Pt(iconSize - 4)},
			Draw: func(d *core.Drawing, s core.Size) {
				scale := float32(min(s.Width, s.Height)) / 24
				var p core.Path
				p.MoveTo(20*scale, 6*scale)
				p.LineTo(9*scale, 17*scale)
				p.LineTo(4*scale, 12*scale)
				d.SetStrokeColor(colors.OnAccent())
				d.SetLineWidth(2 * scale)
				d.SetLineCap(core.CapRound)
				d.SetLineJoin(core.JoinRound)
				d.StrokePath(&p)
			},
		}}}
	dash := core.View{Style: core.Style{Width: core.Pt(iconSize / 2), Height: core.Pt(2), CornerRadius: 1, Background: core.ColorAccentText}.
		Merge(shown(func(gs *core.GroupStyle, s *core.Style) { gs.Indeterminate = s }))}
	return core.View{
		Style: core.Style{Width: core.Pt(iconSize), Height: core.Pt(iconSize), CornerRadius: ui.RadiusSmall, BorderWidth: 1, FlexShrink: core.NoShrink,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Transition: quick},
		StyleFunc: func() core.Style {
			on := &core.Style{Background: colors.AccentFill(), BorderColor: colors.AccentFill()}
			return core.Style{BorderColor: colors.FieldBorder(), Background: colors.Field(), Shadows: ui.FinOf(cx).Raised().Shadows,
				GroupStyle: &core.GroupStyle{Name: selectionGroup, Active: &core.Style{Opacity: core.Alpha(0.78)},
					Checked: on, Indeterminate: on, Disabled: &core.Style{Opacity: core.Alpha(0.45)}}}
		},
		Children: []core.Node{check, dash},
	}
}

// ui.Slider's geometry: a 4-point track under a white capsule knob 20 ×
// 16, which grows by a third while held, and at most 60 step marks.
const (
	sliderTrack core.Points = 4
	sliderKnobW core.Points = 20
	sliderKnobH core.Points = 16
	sliderTicks             = 60
)

// sliderMarks are a stepped slider's marks under its track, from lo to hi,
// at most sliderTicks of them; flipped reports whether lo is at the end
// the layout places last.
func sliderMarks(bounds func() (lo, hi float64), step func() float64, vertical bool, flipped func() bool) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		lo, hi := bounds()
		st := step()
		var marks []core.Node
		n := math.Floor((hi - lo) / st)
		flip := flipped()
		if st > 0 && !math.IsInf(st, 0) && hi > lo && n >= 0 && n <= sliderTicks {
			for i := 0; i <= int(n); i++ {
				f := float32(float64(i) * st / (hi - lo))
				if flip {
					f = 1 - f
				}
				mark := core.Style{Position: core.Absolute, Width: core.Pt(2), Height: core.Pt(2), CornerRadius: 1, Background: ui.ColorTrack}
				if vertical {
					mark.Left, mark.Top, mark.Margin = core.Pt(sliderTrack/2+10), core.Pct(f*100), core.Edges{Top: -1}
				} else {
					mark.Top, mark.Left, mark.Margin = core.Pt(sliderTrack/2+10), core.Pct(f*100), core.Edges{Left: -1}
				}
				marks = append(marks, core.View{PointerEvents: core.PointerEventsNone, Style: mark})
			}
		}
		return core.Group(marks)
	})
}

// textOf is fn's text when set, else s.
func textOf(s string, fn func() string) string {
	if fn != nil {
		return fn()
	}
	return s
}

// pickerStyle splits a picker's Style as ui does: the height, padding and
// type are the field's, the rest lays out the view around it, 200 pt wide
// unless it says otherwise.
func pickerStyle(s core.Style) (root, field core.Style) {
	field = core.Style{Height: s.Height, MinHeight: s.MinHeight, MaxHeight: s.MaxHeight, Padding: s.Padding, FontSize: s.FontSize, LineHeight: s.LineHeight}
	s.Padding, s.FontSize, s.LineHeight = core.Edges{}, 0, 0
	return core.Style{Width: core.Pt(200), AlignSelf: core.AlignStart}.Merge(s), field
}

// clearStyle places a field's clear button over its end, before its mark.
var clearStyle = core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Right: core.Pt(26), Width: core.Pt(20),
	AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}

// menuRow is ui's menu row, a list's: 26 pt tall in a popup and 44 in a
// sheet, lit by the highlight (Focus) and the choice (Selected), faded
// while disabled.
func menuRow(cx *core.Scope, sheet bool) (core.Style, func() core.Style) {
	colors := ui.ColorsOf(cx)
	s := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Disabled: ui.Dimmed(),
		MinHeight: core.Pt(26), Padding: core.Symmetric(0, 8), Gap: 6, CornerRadius: ui.RadiusControl - 2}
	if sheet {
		s.MinHeight, s.Padding, s.Gap, s.CornerRadius = core.Pt(44), core.Symmetric(0, 20), 12, 0
	}
	return s, func() core.Style {
		return core.Style{Color: colors.Text(), Focus: &core.Style{Background: colors.Inset()},
			Active:   &core.Style{Background: colors.Pressed()},
			Selected: &core.Style{Background: ui.Alpha(colors.Text(), 0.10)}}
	}
}

// popupSurface is ui's menu popup, or its sheet along the window's bottom.
func popupSurface(cx *core.Scope, sheet bool) func() core.Style {
	colors := ui.ColorsOf(cx)
	if !sheet {
		return func() core.Style {
			return ui.FinOf(cx).Menu().Over(core.Style{Padding: core.All(4), MinWidth: core.Pt(180), CornerRadius: ui.RadiusControl + 2,
				BorderWidth: 1, Color: colors.Text()})
		}
	}
	safe := core.Untracked(cx, cx.Env().SafeArea)
	return func() core.Style {
		return core.Style{Background: colors.Surface(), Color: colors.Text(), Shadows: ui.FinOf(cx).Menu().Shadows,
			CornerRadii: core.Corners{TopLeft: 16, TopRight: 16},
			Padding:     core.Edges{Top: 8, Bottom: 8 + safe.Bottom, Left: safe.Left, Right: safe.Right}}
	}
}

// inputLook applies ui.Input's styling to in without hover visual effects:
// a crisp bordered field whose rim takes the accent while focused.
func inputLook(cx *core.Scope, in core.Input) core.Input {
	focused := core.NewSignal(cx, false)
	in.OnFocus = primitive.Chain0(func() { focused.Set(true) }, in.OnFocus)
	in.OnBlur = primitive.Chain0(func() { focused.Set(false) }, in.OnBlur)
	height := ui.ButtonHeight
	if ui.Touch(cx) {
		height = 44
	}
	shape := core.Style{Height: core.Pt(height), Padding: core.Symmetric(0, 10), FontSize: 13}
	if in.Multiline {
		shape = core.Style{Padding: core.Symmetric(6, 10), TextAlignVertical: core.TextAlignVerticalTop, FontSize: 13}
	}
	static, own := in.Style, in.StyleFunc
	in.Style = shape.Merge(static)
	in.StyleFunc = func() core.Style {
		s := core.Style{
			PlaceholderColor: ui.ColorFaint,
			SelectionColor:   core.ColorSelection,
			CaretColor:       core.ColorAccent,
			Color:            core.ColorText,
			Background:       ui.ColorField,
			BorderWidth:      1,
			BorderColor:      ui.ColorFieldBorder,
			CornerRadius:     ui.RadiusControl,
		}
		if focused.Get() {
			s.BorderColor = core.ColorAccent
		}
		s = s.Merge(static)
		if own != nil {
			s = s.Merge(own())
		}
		if in.Multiline && s.Height == (core.Length{}) && s.MinHeight == (core.Length{}) {
			s.MinHeight = core.Pt(ui.ButtonHeight + 2*ui.TypeBody.LineHeight)
		}
		return s
	}
	return in
}

// searchInput is ui.Input's look on in, a list's search field: 28 pt
// tall, its rim the accent while focused.
func searchInput(cx *core.Scope, in core.Input) core.Input {
	colors := ui.ColorsOf(cx)
	focused := core.NewSignal(cx, false)
	in.OnFocus = primitive.Chain0(func() { focused.Set(true) }, in.OnFocus)
	in.OnBlur = primitive.Chain0(func() { focused.Set(false) }, in.OnBlur)
	in.Style = core.Style{Height: core.Pt(ui.ButtonHeight), Padding: core.Symmetric(0, 10), FontSize: 13, Margin: core.Edges{Bottom: 4}}.Merge(in.Style)
	in.StyleFunc = func() core.Style {
		s := core.Style{PlaceholderColor: colors.Faint(), SelectionColor: cx.Palette().Selection, CaretColor: colors.Accent(),
			Color: colors.Text(), Background: colors.Field(), BorderWidth: 1, BorderColor: colors.FieldBorder(), CornerRadius: ui.RadiusControl}
		if focused.Get() {
			s.BorderColor = colors.Accent()
		}
		return s
	}
	return in
}
