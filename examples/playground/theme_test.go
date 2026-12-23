package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestPlaygroundThemeTokensLightAndDark(t *testing.T) {
	checkScheme := func(t *testing.T, appearance core.Appearance, dark bool) {
		t.Helper()
		var got theme
		var pal core.Palette
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			cx.SetTheme(uiSDKTheme())
			cx.SetSubtreeAppearance(appearance)
			got = newTheme(cx)
			pal = cx.Palette()
			return core.View{
				TestID: "root",
				Style:  core.Style{Background: got.Paper(), Color: got.Ink()},
				Children: []core.Node{
					core.View{TestID: "chrome", Style: core.Style{Height: core.Pt(10), Background: got.Chrome()}},
					core.View{TestID: "card", Style: got.card()},
					core.View{TestID: "control", Style: got.control()},
					core.View{TestID: "row", Style: got.row()},
					core.View{TestID: "nav", Style: got.navItem()},
					core.View{TestID: "seg-track", Style: got.segmentTrack()},
					core.View{TestID: "seg-item", Style: got.segmentItem()},
					core.View{TestID: "panel", Style: got.panel()},
					core.View{TestID: "backdrop", Style: got.backdrop().Merge(core.Style{Height: core.Pt(10)})},
					core.View{TestID: "codebox", Style: got.codeBox()},
					core.View{TestID: "surface3", Style: core.Style{Height: core.Pt(10), Background: got.Surface3(), BorderWidth: 1, BorderColor: got.LineDisabled()}},
					core.View{TestID: "danger-tint", Style: core.Style{Height: core.Pt(10), Background: got.DangerTint(), OutlineWidth: 3, OutlineColor: got.Halo()}},
					core.Text{TestID: "caption", Content: "Caption", Style: got.caption()},
					core.Text{TestID: "mono", Content: "Mono", Style: got.mono()},
				},
			}
		}, desktopOpts...)

		want := lightTokens
		if dark {
			want = darkTokens
		}

		// Active core.Palette stays in sync with the playground theme.
		if pal.Background != want.paper || pal.Surface != want.surface1 || pal.Text != want.ink ||
			pal.TextMuted != want.muted || pal.Border != want.line || pal.Accent != want.ink ||
			pal.AccentText != want.paper || pal.Danger != want.danger || pal.Focus != want.halo ||
			pal.SurfaceHover != want.tint || pal.SurfacePressed != want.pressed {
			t.Fatalf("core.Palette mismatch for dark=%v: %+v", dark, pal)
		}

		// Multi-layer surface hierarchy separates canvas, chrome panes, cards, and wells.
		if want.paper == want.chrome || want.paper == want.surface1 || want.chrome == want.surface1 {
			t.Fatalf("expected distinct paper/chrome/surface1 layers for dark=%v: paper=%#x chrome=%#x surface1=%#x",
				dark, want.paper, want.chrome, want.surface1)
		}

		// Statically styled views resolve semantic tokens against the active palette.
		if root := app.Find("id:root"); root.Style.Background != want.paper {
			t.Fatalf("root bg = %#x, want %#x", root.Style.Background, want.paper)
		}
		if ch := app.Find("id:chrome"); ch.Style.Background != want.chrome {
			t.Fatalf("chrome bg = %#x, want %#x", ch.Style.Background, want.chrome)
		}
		card := app.Find("id:card")
		if card.Style.CornerRadius != radiusSurface || card.Style.Background != want.surface1 || card.Style.BorderColor != want.lineFaint || card.Style.Effects == nil || len(card.Style.Effects.Shadows) != 1 || card.Style.Effects.Shadows[0].Color != want.shadow1[1].Color {
			t.Fatalf("unexpected resolved card style: %+v", card.Style)
		}
		ctrl := app.Find("id:control")
		if ctrl.Style.CornerRadius != radiusControl || ctrl.Style.Background != want.surface1 || ctrl.Style.BorderColor != want.line || ctrl.Style.Effects == nil || len(ctrl.Style.Effects.Shadows) != 1 || ctrl.Style.Effects.Shadows[0].Color != want.shadowDrop[0].Color {
			t.Fatalf("unexpected resolved control style: %+v", ctrl.Style)
		}
		if raw := got.control(); raw.FocusVisible == nil || raw.FocusVisible.OutlineWidth != 3 {
			t.Fatalf("unexpected control focus ring: %+v", raw.FocusVisible)
		}
		if row := got.row(); row.CornerRadius != radiusRow || row.MinHeight != core.Pt(sizeItem) {
			t.Fatalf("unexpected row style: %+v", row)
		}
		panel := app.Find("id:panel")
		if panel.Style.CornerRadius != radiusPopup || panel.Style.Background != want.surface2 || panel.Style.BorderColor != want.line || panel.Style.Effects == nil || len(panel.Style.Effects.Shadows) != 2 || panel.Style.Effects.Shadows[0].Color != want.shadowFloat[0].Color || panel.Style.Effects.Shadows[1].Color != want.shadowFloat[1].Color {
			t.Fatalf("unexpected resolved panel style: %+v", panel.Style)
		}
		if bd := app.Find("id:backdrop"); bd.Style.Background != want.backdrop {
			t.Fatalf("backdrop bg = %#x, want %#x", bd.Style.Background, want.backdrop)
		}
		if cb := app.Find("id:codebox"); cb.Style.CornerRadius != radiusControl || cb.Style.Background != want.surface3 || cb.Style.BorderColor != want.lineFaint {
			t.Fatalf("unexpected resolved codeBox style: %+v", cb.Style)
		}
		if s3 := app.Find("id:surface3"); s3.Style.Background != want.surface3 || s3.Style.BorderColor != want.lineDisabled {
			t.Fatalf("surface3 = bg:%#x border:%#x, want bg:%#x border:%#x", s3.Style.Background, s3.Style.BorderColor, want.surface3, want.lineDisabled)
		}
		if dt := app.Find("id:danger-tint"); dt.Style.Background != want.dangerTint || dt.Style.Outline.Color != want.halo {
			t.Fatalf("danger-tint = bg:%#x outline:%#x, want bg:%#x outline:%#x", dt.Style.Background, dt.Style.Outline.Color, want.dangerTint, want.halo)
		}
		if cap := app.Find("id:caption"); cap.TextStyle.Color != want.muted || cap.TextStyle.Font.Size != textSM || cap.TextStyle.LineHeight != textLeading {
			t.Fatalf("unexpected resolved caption text style: %+v", cap.TextStyle)
		}
		if mono := app.Find("id:mono"); mono.TextStyle.Font.Family != ui.Mono || mono.TextStyle.Font.Size != textXS || mono.TextStyle.LineHeight != textLeading || mono.TextStyle.Color != want.ink {
			t.Fatalf("unexpected resolved mono text style: %+v", mono.TextStyle)
		}
		if len(got.ShadowDrop()) != 1 || len(got.ShadowDropPressed()) != 1 || len(got.Shadow1()) != 2 || len(got.ShadowFloat()) != 2 || len(got.Shadow2()) != 3 || len(got.Shadow3()) != 3 {
			t.Fatalf("unexpected shadow hierarchy lengths")
		}
	}

	t.Run("light", func(t *testing.T) { checkScheme(t, core.AppearanceLight, false) })
	t.Run("dark", func(t *testing.T) { checkScheme(t, core.AppearanceDark, true) })
}

func TestPlaygroundThemeHasNoHoverAndHasActiveStyles(t *testing.T) {
	var th theme
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(uiSDKTheme())
		th = newTheme(cx)
		return core.View{}
	}, desktopOpts...)

	// Zero Hover styles on every playground theme helper.
	for name, s := range map[string]core.Style{
		"card":         th.card(),
		"grow":         th.grow(),
		"control":      th.control(),
		"input":        th.input(),
		"row":          th.row(),
		"navItem":      th.navItem(),
		"segmentTrack": th.segmentTrack(),
		"segmentItem":  th.segmentItem(),
		"list":         th.list(),
		"panel":        th.panel(),
		"codeBox":      th.codeBox(),
	} {
		if s.Hover != nil {
			t.Fatalf("theme.%s() unexpectedly defines Hover style: %+v", name, s.Hover)
		}
		if s.GroupStyle != nil && s.GroupStyle.Hover != nil {
			t.Fatalf("theme.%s() unexpectedly defines GroupStyle.Hover: %+v", name, s.GroupStyle.Hover)
		}
	}

	// Crisp Active (pressed/click) styles on all interactive helpers.
	for name, s := range map[string]core.Style{
		"control":     th.control(),
		"row":         th.row(),
		"navItem":     th.navItem(),
		"segmentItem": th.segmentItem(),
	} {
		if s.Active == nil {
			t.Fatalf("theme.%s() missing Active style", name)
		}
		if s.Active.Background != core.ColorSurfacePressed {
			t.Fatalf("theme.%s().Active.Background = %#x, want core.ColorSurfacePressed (%#x)", name, s.Active.Background, core.ColorSurfacePressed)
		}
	}
}

func TestPlaygroundThemeToggleUpdatesWorkspaceViews(t *testing.T) {
	app := nsgotest.Start(t, Root, contract.Desktop, nsgotest.Size(1180, 800))

	// Mutate workspace state before switching theme so we also confirm state
	// is preserved (no tree rebuild).
	app.Clear("id:project-name")
	app.Type("id:project-name", "Horizon")

	checkPalette := func(label string, want uiTokens) {
		t.Helper()
		if got := app.Find("id:window").Style.Background; got != want.paper {
			t.Fatalf("%s window bg = %#x, want %#x", label, got, want.paper)
		}
		if got := app.Find("id:catalog-sidebar").Style.Background; got != want.chrome {
			t.Fatalf("%s sidebar bg = %#x, want %#x", label, got, want.chrome)
		}
		if got := app.Find("id:agent-console").Style.Background; got != want.chrome {
			t.Fatalf("%s console bg = %#x, want %#x", label, got, want.chrome)
		}
		// Workspace card (static Style: t.card() on agent.Section).
		panel := app.Find("id:catalog-panel-forms")
		if len(panel.Children) < 2 {
			t.Fatalf("%s catalog-panel-forms has %d children", label, len(panel.Children))
		}
		card := panel.Children[1]
		if card.Style.Background != want.surface1 || card.Style.BorderColor != want.lineFaint {
			t.Fatalf("%s workspace card = bg:%#x border:%#x, want bg:%#x border:%#x",
				label, card.Style.Background, card.Style.BorderColor, want.surface1, want.lineFaint)
		}
		if card.Style.Effects == nil || len(card.Style.Effects.Shadows) == 0 || card.Style.Effects.Shadows[0].Color != want.shadow1[1].Color {
			t.Fatalf("%s workspace card shadow mismatch: %+v", label, card.Style.Effects)
		}
		// Workspace control (static Style: t.control()).
		ctrl := app.Find("id:tc-send")
		if ctrl.Style.Background != want.surface1 || ctrl.Style.BorderColor != want.line {
			t.Fatalf("%s workspace control = bg:%#x border:%#x, want bg:%#x border:%#x",
				label, ctrl.Style.Background, ctrl.Style.BorderColor, want.surface1, want.line)
		}
		// Workspace caption text (static Style: t.caption()).
		cap := app.Find("id:code-state")
		if cap.TextStyle.Color != want.muted {
			t.Fatalf("%s workspace caption color = %#x, want %#x", label, cap.TextStyle.Color, want.muted)
		}
		// Workspace heading text inherits window text color.
		heading := app.Find("id:catalog-heading-forms")
		if heading.TextStyle.Color != want.ink {
			t.Fatalf("%s workspace heading color = %#x, want %#x", label, heading.TextStyle.Color, want.ink)
		}
	}

	app.Press("id:sidebar-scheme-light")
	checkPalette("light", lightTokens)

	app.Press("id:sidebar-scheme-dark")
	checkPalette("dark", darkTokens)
	if got := app.Find("id:project-name").Text; got != "Horizon" {
		t.Fatalf("project name lost after switching to dark: %q", got)
	}

	app.Press("id:sidebar-scheme-light")
	checkPalette("light-again", lightTokens)
	if got := app.Find("id:project-name").Text; got != "Horizon" {
		t.Fatalf("project name lost after switching back to light: %q", got)
	}
}
