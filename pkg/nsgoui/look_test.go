package nsgoui

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func assertNoHover(t *testing.T, name string, s core.Style) {
	t.Helper()
	if s.Hover != nil {
		t.Fatalf("%s unexpectedly defines Hover style: %+v", name, s.Hover)
	}
	if s.GroupStyle != nil && s.GroupStyle.Hover != nil {
		t.Fatalf("%s unexpectedly defines GroupStyle.Hover: %+v", name, s.GroupStyle.Hover)
	}
}

func TestControlLooksHaveNoHoverAndHaveActiveStyles(t *testing.T) {
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		variants := []struct {
			name    string
			variant ui.ButtonVariant
		}{
			{"primary", ui.ButtonPrimary},
			{"secondary", ui.ButtonSecondary},
			{"outline", ui.ButtonOutline},
			{"ghost", ui.ButtonGhost},
			{"tinted", ui.ButtonTinted},
			{"danger", ui.ButtonDanger},
		}
		for _, v := range variants {
			style, _, face := buttonLook(cx, Button{Text: "Run", Variant: v.variant})
			assertNoHover(t, "Button("+v.name+") root", style)
			fv := face.(core.View)
			fs := fv.StyleFunc()
			assertNoHover(t, "Button("+v.name+") face", fs)
			if fs.GroupStyle == nil || fs.GroupStyle.Active == nil {
				t.Fatalf("Button(%s) face missing GroupStyle.Active", v.name)
			}
			if fs.GroupStyle.Expanded == nil {
				t.Fatalf("Button(%s) face missing GroupStyle.Expanded", v.name)
			}
		}

		// Checkbox box: no Hover, has Active press feedback.
		cb := checkboxBox(cx).(core.View)
		assertNoHover(t, "Checkbox static", cb.Style)
		cbs := cb.StyleFunc()
		assertNoHover(t, "Checkbox dynamic", cbs)
		if cbs.GroupStyle == nil || cbs.GroupStyle.Active == nil {
			t.Fatal("Checkbox box missing GroupStyle.Active")
		}

		// Menu row (popup & sheet): no Hover, has Active press feedback.
		for _, sheet := range []bool{false, true} {
			ms, mfn := menuRow(cx, sheet)
			assertNoHover(t, "menuRow static", ms)
			md := mfn()
			assertNoHover(t, "menuRow dynamic", md)
			if md.Active == nil {
				t.Fatalf("menuRow(sheet=%v) missing Active style", sheet)
			}
		}

		// Select trigger field: no Hover, has Active press feedback.
		sf := selectField(cx, core.Style{}, func() []ui.Option[string] { return nil }, func() int { return -1 }, ui.Select[string]{}, func() bool { return false }).(core.View)
		assertNoHover(t, "Select field static", sf.Style)
		sfd := sf.StyleFunc()
		assertNoHover(t, "Select field dynamic", sfd)
		if sfd.GroupStyle == nil || sfd.GroupStyle.Active == nil {
			t.Fatal("Select field missing GroupStyle.Active")
		}

		// Input and searchInput: no Hover.
		in := inputLook(cx, core.Input{})
		assertNoHover(t, "Input static", in.Style)
		assertNoHover(t, "Input dynamic", in.StyleFunc())

		si := searchInput(cx, core.Input{})
		assertNoHover(t, "searchInput static", si.Style)
		assertNoHover(t, "searchInput dynamic", si.StyleFunc())

		return core.View{}
	}, contract.Desktop)
}
