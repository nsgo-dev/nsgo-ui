package behavior_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func themes(t *testing.T, env ...nsgotest.Option) (*nsgotest.App, *behavior.Preview[string], *[]string) {
	t.Helper()
	log := new([]string)
	var p *behavior.Preview[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		chosen := core.NewSignal(cx, "light")
		p = behavior.NewPreview(cx, behavior.PreviewOptions[string]{
			Value:    chosen.Get,
			Disabled: func(k string) bool { return k == "sepia" },
			OnPreviewChange: func(k string, ok bool, r behavior.Reason) {
				if !ok {
					k = "-"
				}
				*log = append(*log, k+":"+r.String())
			},
			OnChoose: func(k string, r behavior.Reason) bool {
				*log = append(*log, "chose "+k+":"+r.String())
				chosen.Set(k)
				return true
			},
		})
		var opts []core.Node
		for _, k := range []string{"light", "dark", "sepia", "dim"} {
			opts = append(opts, p.Bind(cx, core.View{TestID: k, Label: k, Style: core.Style{Width: core.Pt(60), Height: core.Pt(30)}, Children: []core.Node{core.Text{Content: k}}}, k))
		}
		return core.View{Children: []core.Node{
			p.BindSurface(core.View{TestID: "themes", Style: core.Style{Direction: core.Row}, Children: opts}),
			core.Text{TestID: "page", ContentFunc: p.Current},
			core.View{TestID: "other", Label: "Other", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "Other"}}},
		}}
	}, append([]nsgotest.Option{contract.Desktop}, env...)...)
	return app, p, log
}

func TestPreviewHoverAndPress(t *testing.T) {
	app, _, log := themes(t)
	app.Hover("id:dark")
	if got := app.Find("id:page").Text; got != "dark" {
		t.Fatalf("hover shows %q", got)
	}
	app.Hover("id:sepia") // disabled: leaving dark clears
	app.Hover("id:other")
	if got := app.Find("id:page").Text; got != "light" {
		t.Fatalf("after leaving %q", got)
	}
	app.Hover("id:dim")
	app.Press("id:dim")
	if got := app.Find("id:page").Text; got != "dim" {
		t.Fatalf("chosen %q", got)
	}
	want := []string{"dark:hover", "-:hover", "dim:hover", "chose dim:itemPress", "-:itemPress"}
	if !slices.Equal(*log, want) {
		t.Fatalf("log %v", *log)
	}
}

func TestPreviewKeysAnnounceAndFocusOut(t *testing.T) {
	app, p, log := themes(t)
	app.Focus("id:light")
	app.Key("right")
	contract.CheckFocus(t, app, "id:dark")
	app.Key("right") // skips the disabled sepia
	contract.CheckFocus(t, app, "id:dim")
	contract.Announced(t, app, "Previewing dim.")
	app.Key("escape")
	if _, ok := p.Previewing(); ok {
		t.Fatal("escape kept the preview")
	}
	app.Key("home")
	app.Focus("id:other")
	if _, ok := p.Previewing(); ok {
		t.Fatal("focus out kept the preview")
	}
	app.Focus("id:dark")
	app.Key("end")
	app.Key("enter")
	want := []string{"dark:listNavigation", "dim:listNavigation", "-:escapeKey", "light:listNavigation", "-:focusOut", "dim:listNavigation", "chose dim:itemPress", "-:itemPress"}
	if !slices.Equal(*log, want) {
		t.Fatalf("log %v", *log)
	}
}

func TestPreviewPressAndSlide(t *testing.T) {
	app, _, log := themes(t)
	f := app.Touch("id:light", core.Point{X: 30, Y: 15})
	f.Move(core.Point{X: 50, Y: 15})
	f.Move(core.Point{X: 90, Y: 15})
	if got := app.Find("id:page").Text; got != "dark" {
		t.Fatalf("sliding shows %q", got)
	}
	f.Move(core.Point{X: 220, Y: 15})
	f.Lift()
	if got := app.Find("id:page").Text; got != "dim" {
		t.Fatalf("released on dim: %q", got)
	}
	// Released off the options, it clears.
	f = app.Touch("id:light", core.Point{X: 30, Y: 15})
	f.Move(core.Point{X: 90, Y: 15})
	f.Move(core.Point{X: 90, Y: 200})
	f.Lift()
	if got := app.Find("id:page").Text; got != "dim" {
		t.Fatalf("released off: %q", got)
	}
	if !slices.Contains(*log, "chose dim:itemPress") || (*log)[len(*log)-1] != "-:drag" {
		t.Fatalf("log %v", *log)
	}
}
