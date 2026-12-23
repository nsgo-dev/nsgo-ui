package main

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Design tokens for the playground: refined multi-layer neutral surfaces,
// hairline borders, whisper-soft elevation, and crisp Default + Active/Click
// states with zero hover visual effects.
const (
	// Radii
	radiusRow     core.Points = 7
	radiusControl core.Points = 8
	radiusSurface core.Points = 12
	radiusPopup   core.Points = 12

	// Spacing
	space1 core.Points = 4
	space2 core.Points = 8
	space3 core.Points = 12
	space4 core.Points = 16
	space5 core.Points = 20
	space6 core.Points = 24
	space8 core.Points = 32

	// Control sizes
	sizeSm   core.Points = 30
	sizeMd   core.Points = 34
	sizeLg   core.Points = 38
	sizeItem core.Points = 32
	sizeIcon core.Points = 16

	// Typography
	textXS      core.Points = 12
	textSM      core.Points = 13
	textMD      core.Points = 14
	textLG      core.Points = 15
	textXL      core.Points = 20
	textLeading core.Points = 20
)

type uiTokens struct {
	ink          core.Color
	paper        core.Color
	chrome       core.Color
	surface1     core.Color
	surface2     core.Color
	surface3     core.Color
	line         core.Color
	lineFaint    core.Color
	lineDisabled core.Color
	tint         core.Color
	pressed      core.Color
	muted        core.Color
	danger       core.Color
	accent       core.Color
	halo         core.Color
	dangerTint   core.Color
	backdrop     core.Color

	shadowDrop        []core.BoxShadow
	shadowDropPressed []core.BoxShadow
	shadow1           []core.BoxShadow
	shadowFloat       []core.BoxShadow
	shadow2           []core.BoxShadow
	shadow3           []core.BoxShadow
}

// mixColor blends a into b with weight w in [0, 1] in sRGB space.
func mixColor(a, b core.Color, w float32) core.Color {
	ar, ag, ab := float64((a>>24)&0xff), float64((a>>16)&0xff), float64((a>>8)&0xff)
	br, bg, bb := float64((b>>24)&0xff), float64((b>>16)&0xff), float64((b>>8)&0xff)
	wf := float64(w)
	r := uint32(math.Round(ar*wf + br*(1-wf)))
	g := uint32(math.Round(ag*wf + bg*(1-wf)))
	bl := uint32(math.Round(ab*wf + bb*(1-wf)))
	return core.RGB(r<<16 | g<<8 | bl)
}

func makeUITokens(dark bool) uiTokens {
	var (
		ink, paper, chrome, surface1, surface2, surface3 core.Color
		line, lineFaint, lineDisabled                    core.Color
		tint, pressed, muted, danger, backdrop           core.Color
		dropColor, dropPressedColor, s1Color             core.Color
		floatNear, floatFar                              core.Color
		s3Near, s3Far                                    core.Color
	)
	if !dark {
		ink = core.RGB(0x111114)
		paper = core.RGB(0xf6f6f8)
		chrome = core.RGB(0xf0f0f4)
		surface1 = core.RGB(0xffffff)
		surface2 = core.RGB(0xffffff)
		surface3 = core.RGB(0xf2f2f6)
		line = core.RGB(0xd4d4dc)
		lineFaint = core.RGB(0xe6e6ec)
		lineDisabled = core.RGB(0xa8a8b4)
		tint = core.RGB(0xeeeef3)
		pressed = core.RGB(0xe4e4ec)
		muted = core.RGB(0x666672)
		danger = core.RGB(0xd92638)
		backdrop = core.RGBA(0x111114, 0.36)

		dropColor = core.RGBA(0x111114, 0.06)
		dropPressedColor = core.RGBA(0x111114, 0.04)
		s1Color = core.RGBA(0x111114, 0.04)
		floatNear = core.RGBA(0x111114, 0.06)
		floatFar = core.RGBA(0x111114, 0.12)
		s3Near = core.RGBA(0x111114, 0.08)
		s3Far = core.RGBA(0x111114, 0.18)
	} else {
		ink = core.RGB(0xf2f2f6)
		paper = core.RGB(0x0e0e11)
		chrome = core.RGB(0x131317)
		surface1 = core.RGB(0x17171c)
		surface2 = core.RGB(0x1f1f26)
		surface3 = core.RGB(0x25252e)
		line = core.RGB(0x343440)
		lineFaint = core.RGB(0x24242d)
		lineDisabled = core.RGB(0x585866)
		tint = core.RGB(0x23232c)
		pressed = core.RGB(0x2d2d38)
		muted = core.RGB(0x90909e)
		danger = core.RGB(0xf26b6b)
		backdrop = core.RGBA(0x050508, 0.68)

		dropColor = core.RGBA(0x000000, 0.28)
		dropPressedColor = core.RGBA(0x000000, 0.18)
		s1Color = core.RGBA(0x000000, 0.24)
		floatNear = core.RGBA(0x000000, 0.36)
		floatFar = core.RGBA(0x000000, 0.56)
		s3Near = core.RGBA(0x000000, 0.42)
		s3Far = core.RGBA(0x000000, 0.68)
	}

	accent := ink
	halo := accent.Faded(0.20)
	if dark {
		halo = accent.Faded(0.24)
	}
	dangerTint := mixColor(danger, surface2, 0.08)
	if dark {
		dangerTint = mixColor(danger, surface2, 0.12)
	}

	shadowDrop := []core.BoxShadow{
		{Offset: core.Point{Y: 1}, Blur: 2, Color: dropColor},
	}
	shadowDropPressed := []core.BoxShadow{
		{Offset: core.Point{Y: 0}, Blur: 1, Color: dropPressedColor},
	}
	shadow1 := []core.BoxShadow{
		core.Ring(1, lineFaint),
		{Offset: core.Point{Y: 1}, Blur: 3, Color: s1Color},
	}
	shadowFloat := []core.BoxShadow{
		{Offset: core.Point{Y: 2}, Blur: 6, Spread: -1, Color: floatNear},
		{Offset: core.Point{Y: 12}, Blur: 28, Spread: -6, Color: floatFar},
	}
	shadow2 := append([]core.BoxShadow{core.Ring(1, line)}, shadowFloat...)
	shadow3 := []core.BoxShadow{
		core.Ring(1, line),
		{Offset: core.Point{Y: 4}, Blur: 10, Spread: -2, Color: s3Near},
		{Offset: core.Point{Y: 20}, Blur: 44, Spread: -10, Color: s3Far},
	}

	return uiTokens{
		ink:               ink,
		paper:             paper,
		chrome:            chrome,
		surface1:          surface1,
		surface2:          surface2,
		surface3:          surface3,
		line:              line,
		lineFaint:         lineFaint,
		lineDisabled:      lineDisabled,
		tint:              tint,
		pressed:           pressed,
		muted:             muted,
		danger:            danger,
		accent:            accent,
		halo:              halo,
		dangerTint:        dangerTint,
		backdrop:          backdrop,
		shadowDrop:        shadowDrop,
		shadowDropPressed: shadowDropPressed,
		shadow1:           shadow1,
		shadowFloat:       shadowFloat,
		shadow2:           shadow2,
		shadow3:           shadow3,
	}
}

var (
	lightTokens = makeUITokens(false)
	darkTokens  = makeUITokens(true)

	// adaptiveTokens references the active core.Palette through semantic
	// core.Color tokens so every statically styled view updates in place
	// when switching between Light, Dark, and System appearances without
	// rebuilding the tree or adding StyleFunc closures.
	adaptiveTokens = uiTokens{
		ink:          core.ColorText,
		paper:        core.ColorBackground,
		chrome:       core.ThemeColor("chrome"),
		surface1:     core.ColorSurface,
		surface2:     core.ThemeColor("surface-2"),
		surface3:     core.ThemeColor("surface-3"),
		line:         core.ColorBorder,
		lineFaint:    core.ThemeColor("line-faint"),
		lineDisabled: core.ThemeColor("line-disabled"),
		tint:         core.ColorSurfaceHover,
		pressed:      core.ColorSurfacePressed,
		muted:        core.ColorTextMuted,
		danger:       core.ColorDanger,
		accent:       core.ColorAccent,
		halo:         core.ColorFocus,
		dangerTint:   core.ThemeColor("danger-tint"),
		backdrop:     core.ThemeColor("backdrop"),

		shadowDrop: []core.BoxShadow{
			{Offset: core.Point{Y: 1}, Blur: 2, Color: core.ThemeColor("shadow-drop")},
		},
		shadowDropPressed: []core.BoxShadow{
			{Offset: core.Point{Y: 0}, Blur: 1, Color: core.ThemeColor("shadow-drop-pressed")},
		},
		shadow1: []core.BoxShadow{
			core.Ring(1, core.ThemeColor("line-faint")),
			{Offset: core.Point{Y: 1}, Blur: 3, Color: core.ThemeColor("shadow-1")},
		},
		shadowFloat: []core.BoxShadow{
			{Offset: core.Point{Y: 2}, Blur: 6, Spread: -1, Color: core.ThemeColor("shadow-float-near")},
			{Offset: core.Point{Y: 12}, Blur: 28, Spread: -6, Color: core.ThemeColor("shadow-float-far")},
		},
		shadow2: []core.BoxShadow{
			core.Ring(1, core.ColorBorder),
			{Offset: core.Point{Y: 2}, Blur: 6, Spread: -1, Color: core.ThemeColor("shadow-float-near")},
			{Offset: core.Point{Y: 12}, Blur: 28, Spread: -6, Color: core.ThemeColor("shadow-float-far")},
		},
		shadow3: []core.BoxShadow{
			core.Ring(1, core.ColorBorder),
			{Offset: core.Point{Y: 4}, Blur: 10, Spread: -2, Color: core.ThemeColor("shadow-3-near")},
			{Offset: core.Point{Y: 20}, Blur: 44, Spread: -10, Color: core.ThemeColor("shadow-3-far")},
		},
	}
)

func applyTokensToPalette(p *core.Palette, tk uiTokens, dark bool) {
	p.Background = tk.paper
	p.Surface = tk.surface1
	p.SurfaceHover = tk.tint
	p.SurfacePressed = tk.pressed
	p.Border = tk.line
	p.Text = tk.ink
	p.TextMuted = tk.muted
	p.Accent = tk.accent
	p.AccentHover = mixColor(tk.ink, tk.paper, 0.88)
	p.AccentPressed = mixColor(tk.ink, tk.paper, 0.78)
	p.AccentText = tk.paper
	p.Danger = tk.danger
	p.Selection = tk.halo
	p.Focus = tk.halo
	if dark {
		p.Scrollbar = tk.ink.Faded(0.28)
	} else {
		p.Scrollbar = tk.ink.Faded(0.24)
	}

	track := tk.line
	knob := tk.surface1
	if dark {
		track = mixColor(tk.ink, tk.surface1, 0.24)
		knob = tk.surface1
	}
	for name, c := range map[string]core.Color{
		"chrome":              tk.chrome,
		"inset":               tk.surface3,
		"raised":              tk.surface2,
		"field":               tk.surface1,
		"fieldBorder":         tk.line,
		"line":                tk.lineFaint,
		"faint":               tk.lineDisabled,
		"accentFill":          tk.accent,
		"light":               tk.ink,
		"onLight":             tk.paper,
		"track":               track,
		"knob":                knob,
		"code":                tk.ink,
		"down":                tk.danger,
		"ink":                 tk.ink,
		"paper":               tk.paper,
		"surface-1":           tk.surface1,
		"surface-2":           tk.surface2,
		"surface-3":           tk.surface3,
		"line-faint":          tk.lineFaint,
		"line-disabled":       tk.lineDisabled,
		"tint":                tk.tint,
		"pressed":             tk.pressed,
		"halo":                tk.halo,
		"danger-tint":         tk.dangerTint,
		"backdrop":            tk.backdrop,
		"shadow-drop":         tk.shadowDrop[0].Color,
		"shadow-drop-pressed": tk.shadowDropPressed[0].Color,
		"shadow-1":            tk.shadow1[1].Color,
		"shadow-float-near":   tk.shadowFloat[0].Color,
		"shadow-float-far":    tk.shadowFloat[1].Color,
		"shadow-3-near":       tk.shadow3[1].Color,
		"shadow-3-far":        tk.shadow3[2].Color,
	} {
		p.SetColor(name, c)
	}
}

// uiSDKTheme returns a core.Theme whose Light and Dark palettes follow the
// playground's multi-layer neutral design tokens so both nsgoui widgets and
// headless component styles resolve coherently across light, dark, and
// system color schemes.
func uiSDKTheme() *core.Theme {
	th := core.DefaultTheme().Clone()
	th.Radius = radiusControl
	applyTokensToPalette(&th.Light, lightTokens, false)
	applyTokensToPalette(&th.Dark, darkTokens, true)
	return th
}

// theme styles the headless components with multi-layer neutral light/dark
// tokens. Components report their states (active, selected, checked,
// expanded, disabled, focused, highlighted) on their elements, so one style
// with state styles covers every part without reading component state.
type theme struct {
	cx *core.Scope
	ui.Colors
}

func newTheme(cx *core.Scope) theme { return theme{cx: cx, Colors: ui.ColorsOf(cx)} }

func (t theme) tokens() uiTokens { return adaptiveTokens }

// Neutral surface and semantic tokens resolved dynamically against the active palette.
func (t theme) Ink() core.Color           { return adaptiveTokens.ink }
func (t theme) Paper() core.Color         { return adaptiveTokens.paper }
func (t theme) Chrome() core.Color        { return adaptiveTokens.chrome }
func (t theme) Surface1() core.Color      { return adaptiveTokens.surface1 }
func (t theme) Surface2() core.Color      { return adaptiveTokens.surface2 }
func (t theme) Surface3() core.Color      { return adaptiveTokens.surface3 }
func (t theme) LineStrong() core.Color    { return adaptiveTokens.line }
func (t theme) LineFaint() core.Color     { return adaptiveTokens.lineFaint }
func (t theme) LineDisabled() core.Color  { return adaptiveTokens.lineDisabled }
func (t theme) Tint() core.Color          { return adaptiveTokens.tint }
func (t theme) Halo() core.Color          { return adaptiveTokens.halo }
func (t theme) DangerTint() core.Color    { return adaptiveTokens.dangerTint }
func (t theme) BackdropColor() core.Color { return adaptiveTokens.backdrop }

// Semantic overrides of ui.Colors methods so static core.Style fields follow
// Light/Dark switches without StyleFunc closures.
func (t theme) Background() core.Color  { return core.ColorBackground }
func (t theme) Surface() core.Color     { return core.ColorSurface }
func (t theme) Border() core.Color      { return core.ColorBorder }
func (t theme) Text() core.Color        { return core.ColorText }
func (t theme) Muted() core.Color       { return core.ColorTextMuted }
func (t theme) Accent() core.Color      { return core.ColorAccent }
func (t theme) OnAccent() core.Color    { return core.ColorAccentText }
func (t theme) Hover() core.Color       { return core.ColorSurfaceHover }
func (t theme) Pressed() core.Color     { return core.ColorSurfacePressed }
func (t theme) Danger() core.Color      { return core.ColorDanger }
func (t theme) Warn() core.Color        { return core.ColorWarning }
func (t theme) Up() core.Color          { return core.ColorSuccess }
func (t theme) Inset() core.Color       { return ui.ColorInset }
func (t theme) Raised() core.Color      { return ui.ColorRaised }
func (t theme) Field() core.Color       { return ui.ColorField }
func (t theme) FieldBorder() core.Color { return ui.ColorFieldBorder }
func (t theme) Line() core.Color        { return ui.ColorLine }
func (t theme) Faint() core.Color       { return ui.ColorFaint }
func (t theme) AccentFill() core.Color  { return ui.ColorAccentFill }
func (t theme) Light() core.Color       { return ui.ColorLight }
func (t theme) OnLight() core.Color     { return ui.ColorOnLight }
func (t theme) Track() core.Color       { return ui.ColorTrack }
func (t theme) Knob() core.Color        { return ui.ColorKnob }
func (t theme) Code() core.Color        { return ui.ColorCode }
func (t theme) Info() core.Color        { return ui.ColorInfo }
func (t theme) Down() core.Color        { return ui.ColorDown }

// Shadow hierarchy matching the elevation layers.
func (t theme) ShadowDrop() []core.BoxShadow        { return t.tokens().shadowDrop }
func (t theme) ShadowDropPressed() []core.BoxShadow { return t.tokens().shadowDropPressed }
func (t theme) Shadow1() []core.BoxShadow           { return t.tokens().shadow1 }
func (t theme) ShadowFloat() []core.BoxShadow       { return t.tokens().shadowFloat }
func (t theme) Shadow2() []core.BoxShadow           { return t.tokens().shadow2 }
func (t theme) Shadow3() []core.BoxShadow           { return t.tokens().shadow3 }

func (t theme) card() core.Style {
	tk := t.tokens()
	return core.Style{
		Background:   tk.surface1,
		BorderWidth:  1,
		BorderColor:  tk.lineFaint,
		CornerRadius: radiusSurface,
		Padding:      core.All(space5),
		Gap:          space3,
		Shadows:      []core.BoxShadow{tk.shadow1[1]},
	}
}

// grow is a card that shares a row with others.
func (t theme) grow() core.Style {
	return t.card().Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0)})
}

func (t theme) focusRing() *core.Style {
	return &core.Style{
		OutlineWidth:  3,
		OutlineOffset: 2,
		OutlineColor:  t.Halo(),
	}
}

// control is a bordered pressable part: a tab, a radio, a toolbar item, a
// trigger. It has crisp Default and Active/Click states with zero hover
// visual effect; selected, checked, and pressed parts fill with the accent
// (ink) color.
func (t theme) control() core.Style {
	tk := t.tokens()
	on := &core.Style{Background: tk.ink, BorderColor: tk.ink, Color: tk.paper}
	return core.Style{
		Direction:      core.Row,
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Gap:            space2,
		MinHeight:      core.Pt(sizeSm),
		Padding:        core.Symmetric(5, space3),
		CornerRadius:   radiusControl,
		BorderWidth:    1,
		BorderColor:    tk.line,
		Background:     tk.surface1,
		Color:          tk.ink,
		FontSize:       textSM,
		FontWeight:     core.FontWeightMedium,
		LineHeight:     textLeading,
		Shadows:        tk.shadowDrop,
		Active: &core.Style{
			Background:  tk.pressed,
			BorderColor: tk.line,
			Color:       tk.ink,
			Shadows:     tk.shadowDropPressed,
		},
		Selected:     on,
		Checked:      on,
		Pressed:      on,
		Expanded:     &core.Style{Background: tk.tint, BorderColor: tk.ink, Color: tk.ink},
		FocusVisible: t.focusRing(),
		Disabled: &core.Style{
			Background:  tk.surface3,
			BorderColor: tk.lineFaint,
			Color:       tk.lineDisabled,
		},
	}
}

// input styles plain core.Input controls consistently with nsgoui.Input:
// clean hairline border, surface1 well, crisp focus highlight, zero hover.
func (t theme) input() core.Style {
	tk := t.tokens()
	return core.Style{
		MinHeight:        core.Pt(sizeMd),
		Padding:          core.Symmetric(6, 10),
		CornerRadius:     radiusControl,
		BorderWidth:      1,
		BorderColor:      tk.line,
		Background:       tk.surface1,
		Color:            tk.ink,
		PlaceholderColor: tk.lineDisabled,
		SelectionColor:   tk.halo,
		CaretColor:       tk.accent,
		FontSize:         textSM,
		LineHeight:       textLeading,
		Focus:            &core.Style{BorderColor: tk.ink},
		FocusVisible:     t.focusRing(),
		Disabled: &core.Style{
			Background:  tk.surface3,
			BorderColor: tk.lineFaint,
			Color:       tk.lineDisabled,
		},
	}
}

// row is an option or menu item in a list: pressed rows depress with a
// tactile fill, keyboard-focused rows tint, and selected rows fill with ink.
func (t theme) row() core.Style {
	tk := t.tokens()
	return core.Style{
		Direction:    core.Row,
		AlignItems:   core.AlignCenter,
		Gap:          space2,
		MinHeight:    core.Pt(sizeItem),
		Padding:      core.Symmetric(6, 10),
		CornerRadius: radiusRow,
		Color:        tk.ink,
		FontSize:     textMD,
		LineHeight:   textLeading,
		Active:       &core.Style{Background: tk.pressed, Color: tk.ink},
		Focus:        &core.Style{Background: tk.tint, Color: tk.ink},
		Selected:     &core.Style{Background: tk.ink, Color: tk.paper},
		Disabled:     &core.Style{Color: tk.lineDisabled},
	}
}

// navItem is a catalog group entry in the left sidebar.
func (t theme) navItem() core.Style {
	tk := t.tokens()
	return core.Style{
		Direction:    core.Row,
		AlignItems:   core.AlignCenter,
		MinHeight:    core.Pt(34),
		Padding:      core.Symmetric(7, 12),
		CornerRadius: radiusControl,
		Color:        tk.muted,
		FontSize:     textSM,
		FontWeight:   core.FontWeightMedium,
		LineHeight:   textLeading,
		Active:       &core.Style{Background: tk.pressed, Color: tk.ink},
		Selected:     &core.Style{Background: tk.ink, Color: tk.paper},
		FocusVisible: t.focusRing(),
	}
}

// segmentTrack is a recessed pill container for segmented sidebar controls.
func (t theme) segmentTrack() core.Style {
	tk := t.tokens()
	return core.Style{
		Direction:    core.Row,
		Gap:          2,
		Padding:      core.All(3),
		CornerRadius: radiusControl + 2,
		Background:   tk.surface3,
		BorderWidth:  1,
		BorderColor:  tk.lineFaint,
	}
}

// segmentItem is one pill option inside a segmentTrack.
func (t theme) segmentItem() core.Style {
	tk := t.tokens()
	return core.Style{
		Direction:      core.Row,
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		FlexGrow:       1,
		FlexShrink:     core.Shrink(1),
		FlexBasis:      core.Pt(0),
		MinHeight:      core.Pt(26),
		Padding:        core.Symmetric(4, 6),
		CornerRadius:   radiusRow,
		Color:          tk.muted,
		FontSize:       textXS,
		FontWeight:     core.FontWeightMedium,
		LineHeight:     16,
		Active:         &core.Style{Background: tk.pressed, Color: tk.ink},
		Selected: &core.Style{
			Background: tk.surface1,
			Color:      tk.ink,
			Shadows:    tk.shadowDrop,
		},
		FocusVisible: t.focusRing(),
	}
}

// list frames a listbox, a menu or a popup list.
func (t theme) list() core.Style {
	tk := t.tokens()
	return core.Style{
		Padding:      core.All(space1),
		Gap:          2,
		CornerRadius: radiusSurface,
		BorderWidth:  1,
		BorderColor:  tk.line,
		Background:   tk.surface2,
		Color:        tk.ink,
		FocusVisible: t.focusRing(),
	}
}

// panel is a floating overlay panel: a popover, a menu, a dialog.
func (t theme) panel() core.Style {
	tk := t.tokens()
	return t.list().Merge(core.Style{
		Padding:      core.All(space3),
		Gap:          space3,
		CornerRadius: radiusPopup,
		Background:   tk.surface2,
		BorderColor:  tk.line,
		Color:        tk.ink,
		Shadows:      tk.shadowFloat,
	})
}

func (t theme) backdrop() core.Style {
	return core.Style{Background: t.BackdropColor()}
}

func (t theme) caption() core.Style {
	return core.Style{
		FontSize:   textSM,
		LineHeight: textLeading,
		Color:      t.tokens().muted,
	}
}

func (t theme) mono() core.Style {
	return core.Style{
		FontFamily: ui.Mono,
		FontSize:   textXS,
		LineHeight: textLeading,
		Color:      t.tokens().ink,
	}
}

func (t theme) codeBox() core.Style {
	tk := t.tokens()
	return core.Style{
		Background:   tk.surface3,
		BorderWidth:  1,
		BorderColor:  tk.lineFaint,
		CornerRadius: radiusControl,
		Padding:      core.Symmetric(10, 12),
		Gap:          space1,
	}
}

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

// labelled stacks a caption over its control.
func labelled(t theme, caption string, control core.Node) core.Node {
	return core.View{
		Style: core.Style{Gap: space1},
		Children: []core.Node{
			core.Text{Content: caption, Style: t.caption()},
			control,
		},
	}
}

// title is a card's heading.
func title(s string) core.Node {
	return core.Text{
		Content: s,
		Style: core.Style{
			FontSize:   textLG,
			FontWeight: core.FontWeightSemibold,
			LineHeight: 22,
		},
	}
}

// pageHeading is a catalog group's top heading.
func pageHeading(testID, s string) core.Node {
	return core.Text{
		TestID:  testID,
		Content: s,
		Style: core.Style{
			FontSize:   textXL,
			FontWeight: core.FontWeightSemibold,
			LineHeight: 28,
		},
	}
}

func hstack(gap core.Points, children ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, Gap: gap, AlignItems: core.AlignCenter, Wrap: core.Wrap}, Children: children}
}
