package radiogroup_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const dot = "transition-opacity duration-200 data-starting-style:opacity-0 data-ending-style:opacity-10"

func radio(value string, keep bool) core.Node {
	class := dot
	if keep {
		class = "data-unchecked:opacity-20"
	}
	return radiogroup.Item{Value: value, View: core.View{
		TestID: value, Label: value, Style: core.Style{Width: core.Pt(40), Height: core.Pt(20)},
		Children: []core.Node{radiogroup.Indicator{KeepMounted: keep, View: core.View{TestID: "dot-" + value, Class: class, Style: core.Style{Width: core.Pt(6), Height: core.Pt(6)}}}},
	}}
}

func TestRadioGroupIndicatorMotion(t *testing.T) {
	ctl := primitive.NewStateController[string]()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return radiogroup.Root{Controller: ctl, DefaultValue: "a", View: core.View{Label: "Size", Children: []core.Node{radio("a", false), radio("b", false), radio("c", true)}}}
	}, contract.Desktop, nsgotest.Offscreen())
	mounted := func(id string) bool { return len(app.QueryMounted("id:"+id)) == 1 }
	opacity := func(id string) float32 { return app.FindMounted("id:" + id).Style.Opacity }
	if !mounted("dot-a") || mounted("dot-b") || !mounted("dot-c") {
		t.Fatal("the checked radio's indicator is mounted, and an unchecked one only with KeepMounted")
	}
	if v := app.FindMounted("id:dot-a"); !v.Props.ElementsHidden || opacity("dot-a") != 1 || opacity("dot-c") != 0.2 {
		t.Fatalf("indicators are hidden from assistive technology and show checked or unchecked: %v %v", opacity("dot-a"), opacity("dot-c"))
	}

	app.Post(func() { _ = ctl.SetValue("b") })
	app.Settle()
	if !mounted("dot-b") {
		t.Fatal("the new indicator mounts at once")
	}
	if !mounted("dot-a") || opacity("dot-a") != 0.1 {
		t.Fatal("the old indicator stays mounted in data-ending-style through its transition")
	}
	app.Advance(300 * time.Millisecond)
	if mounted("dot-a") || opacity("dot-b") != 1 {
		t.Fatal("after the transition the old indicator unmounts and the new one rests")
	}
}

func TestRadioGroupNoLoopAndReadOnly(t *testing.T) {
	var changes []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			radiogroup.Root{DefaultValue: "a", NoLoop: true, View: core.View{Label: "Edge", Children: []core.Node{radio("a", false), radio("b", false)}}},
			radiogroup.Root{
				DefaultValue:  "x",
				ReadOnly:      func() bool { return true },
				OnValueChange: func(v string, d *primitive.Details) { changes = append(changes, v) },
				View:          core.View{Label: "Locked", Children: []core.Node{radio("x", false), radio("y", false)}},
			},
		}}
	}, contract.Desktop)

	app.Focus("id:a")
	app.Key("down")
	contract.CheckFocus(t, app, "id:b")
	app.Key("down")
	contract.CheckFocus(t, app, "id:b")
	app.Key("up")
	contract.CheckFocus(t, app, "id:a")
	app.Key("up")
	contract.CheckFocus(t, app, "id:a")
	if !app.Find("id:a").Props.Checked {
		t.Fatal("arrows still check the radio they reach")
	}

	app.Focus("id:x")
	app.Key("down")
	contract.CheckFocus(t, app, "id:y")
	app.Press("id:y")
	if !app.Find("id:x").Props.Checked || app.Find("id:y").Props.Checked || !slices.Equal(changes, nil) {
		t.Fatalf("read-only: arrows move the focus only: %v", changes)
	}
}
