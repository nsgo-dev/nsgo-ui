package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestPlaygroundThemeTokensLightAndDark(t *testing.T) {
	checkScheme := func(t *testing.T, appearance core.Appearance, dark bool) {
		t.Helper()
		var got theme
		var pal core.Palette
		nsgotest.Start(t, func(cx *core.Scope) core.Node {
			cx.SetTheme(uiSDKTheme())
			cx.SetSubtreeAppearance(appearance)
			got = newTheme(cx)
			pal = cx.Palette()
			return core.View{
				Style: core.Style{Background: got.Paper(), Color: got.Ink()},
			}
		}, desktopOpts...)

		want := lightTokens
		if dark {
			want = darkTokens
		}

		// Warm-neutral tokens
		if got.Ink() != want.ink {
			t.Fatalf("Ink = %#x, want %#x", got.Ink(), want.ink)
		}
		if got.Paper() != want.paper {
			t.Fatalf("Paper = %#x, want %#x", got.Paper(), want.paper)
		}
		if got.Surface1() != want.surface1 {
			t.Fatalf("Surface1 = %#x, want %#x", got.Surface1(), want.surface1)
		}
		if got.Surface2() != want.surface2 {
			t.Fatalf("Surface2 = %#x, want %#x", got.Surface2(), want.surface2)
		}
		if got.Surface3() != want.surface3 {
			t.Fatalf("Surface3 = %#x, want %#x", got.Surface3(), want.surface3)
		}
		if got.LineStrong() != want.line {
			t.Fatalf("LineStrong = %#x, want %#x", got.LineStrong(), want.line)
		}
		if got.LineFaint() != want.lineFaint {
			t.Fatalf("LineFaint = %#x, want %#x", got.LineFaint(), want.lineFaint)
		}
		if got.LineDisabled() != want.lineDisabled {
			t.Fatalf("LineDisabled = %#x, want %#x", got.LineDisabled(), want.lineDisabled)
		}
		if got.Tint() != want.tint {
			t.Fatalf("Tint = %#x, want %#x", got.Tint(), want.tint)
		}
		if got.Muted() != want.muted {
			t.Fatalf("Muted = %#x, want %#x", got.Muted(), want.muted)
		}
		if got.Danger() != want.danger {
			t.Fatalf("Danger = %#x, want %#x", got.Danger(), want.danger)
		}
		if got.Accent() != want.ink {
			t.Fatalf("Accent = %#x, want Ink %#x", got.Accent(), want.ink)
		}
		if got.Halo() != want.ink.Faded(0.22) {
			t.Fatalf("Halo = %#x, want %#x", got.Halo(), want.ink.Faded(0.22))
		}
		if got.DangerTint() != mixColor(want.danger, want.surface2, 0.09) {
			t.Fatalf("DangerTint = %#x, want %#x", got.DangerTint(), mixColor(want.danger, want.surface2, 0.09))
		}
		if got.BackdropColor() != want.backdrop {
			t.Fatalf("BackdropColor = %#x, want %#x", got.BackdropColor(), want.backdrop)
		}

		// Active core.Palette stays in sync with the ui-sdk theme.
		if pal.Background != want.paper || pal.Surface != want.surface1 || pal.Text != want.ink || pal.Border != want.line || pal.Accent != want.ink || pal.AccentText != want.paper || pal.Danger != want.danger {
			t.Fatalf("core.Palette mismatch for dark=%v: %+v", dark, pal)
		}

		// Component helper styles use aligned radii, typography, focus halo, and shadows.
		if card := got.card(); card.CornerRadius != radiusSurface || card.Background != want.surface1 || card.BorderColor != want.lineFaint || len(card.Shadows) == 0 {
			t.Fatalf("unexpected card style: %+v", card)
		}
		if ctrl := got.control(); ctrl.CornerRadius != radiusControl || ctrl.Background != want.surface1 || ctrl.BorderColor != want.line || ctrl.Color != want.ink || len(ctrl.Shadows) != 1 || ctrl.FocusVisible == nil || ctrl.FocusVisible.OutlineColor != want.halo || ctrl.FocusVisible.OutlineWidth != 3 {
			t.Fatalf("unexpected control style: %+v", ctrl)
		}
		if row := got.row(); row.CornerRadius != radiusRow || row.Color != want.ink || row.MinHeight != core.Pt(sizeItem) {
			t.Fatalf("unexpected row style: %+v", row)
		}
		if panel := got.panel(); panel.CornerRadius != radiusPopup || panel.Background != want.surface2 || panel.BorderColor != want.line || len(panel.Shadows) != 2 {
			t.Fatalf("unexpected panel style: %+v", panel)
		}
		if bd := got.backdrop(); bd.Background != want.backdrop {
			t.Fatalf("unexpected backdrop style: %+v", bd)
		}
		if cb := got.codeBox(); cb.CornerRadius != radiusControl || cb.Background != want.tint || cb.BorderColor != want.lineFaint {
			t.Fatalf("unexpected codeBox style: %+v", cb)
		}
		if cap := got.caption(); cap.Color != want.muted || cap.FontSize != textSM || cap.LineHeight != textLeading {
			t.Fatalf("unexpected caption style: %+v", cap)
		}
		if mono := got.mono(); mono.FontFamily != ui.Mono || mono.FontSize != textXS || mono.LineHeight != textLeading || mono.Color != want.ink {
			t.Fatalf("unexpected mono style: %+v", mono)
		}
		if len(got.ShadowDrop()) != 1 || len(got.ShadowDropPressed()) != 1 || len(got.Shadow1()) != 2 || len(got.ShadowFloat()) != 2 || len(got.Shadow2()) != 3 || len(got.Shadow3()) != 3 {
			t.Fatalf("unexpected shadow hierarchy lengths")
		}
	}

	t.Run("light", func(t *testing.T) { checkScheme(t, core.AppearanceLight, false) })
	t.Run("dark", func(t *testing.T) { checkScheme(t, core.AppearanceDark, true) })
}
