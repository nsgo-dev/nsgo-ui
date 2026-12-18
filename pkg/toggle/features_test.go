package toggle_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/toggle"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestToggleGroupDeselectable(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return toggle.Group{Deselectable: true, DefaultValue: []string{"left"}, View: core.View{Label: "Align", Children: []core.Node{
			item("left", "Left", false), item("right", "Right", false),
		}}}
	}, contract.Desktop)
	app.Press("id:left")
	if app.Find("id:left").Props.Pressed {
		t.Fatal("with Deselectable pressing the pressed item releases it")
	}
	app.Press("id:right")
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Align", Action: "setValue"}}); !res.OK {
			t.Fatalf("with Deselectable an agent may release every item: %+v", res)
		}
	})
	app.Settle()
	if app.Find("id:right").Props.Pressed {
		t.Fatal("agent clear not rendered")
	}
}

func TestToggleItemCallbacksRunBeforeGroup(t *testing.T) {
	var (
		calls []string
		veto  string
	)
	hook := func(value string) func(bool, *primitive.Details) {
		return func(pressed bool, d *primitive.Details) {
			calls = append(calls, value+":"+map[bool]string{true: "on", false: "off"}[pressed]+":"+d.Reason.String())
			if value == veto {
				d.Cancel()
			}
		}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return toggle.Group{
			DefaultValue: []string{"a"},
			OnValueChange: func(v []string, d *primitive.Details) {
				calls = append(calls, "group:"+strings.Join(v, ","))
			},
			View: core.View{Label: "Pick", Children: []core.Node{
				toggle.Item{Value: "a", OnPressedChange: hook("a"), View: core.View{TestID: "a", Label: "A", Children: []core.Node{core.Text{Content: "A"}}}},
				toggle.Item{Value: "b", OnPressedChange: hook("b"), View: core.View{TestID: "b", Label: "B", Children: []core.Node{core.Text{Content: "B"}}}},
			}},
		}
	}, contract.Desktop)
	app.Press("id:b")
	if want := []string{"a:off:itemPress", "b:on:itemPress", "group:b"}; !slices.Equal(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	calls, veto = nil, "a"
	app.Press("id:a")
	if want := []string{"a:on:itemPress"}; !slices.Equal(calls, want) || !app.Find("id:b").Props.Pressed || app.Find("id:a").Props.Pressed {
		t.Fatalf("an item canceling keeps the group's value and skips the group's callback: %v", calls)
	}
}

func TestToggleIconAndFocusableWhenDisabled(t *testing.T) {
	const marks = "data-pressed:opacity-50 data-unpressed:opacity-25"
	var disabled *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		icon := func(id string) core.Node {
			return toggle.Icon{View: core.View{TestID: id, Class: marks, Style: core.Style{Width: core.Pt(8), Height: core.Pt(8)}}}
		}
		return core.View{Children: []core.Node{
			toggle.Root{FocusableWhenDisabled: true, View: core.View{TestID: "star", Label: "Star", Disabled: disabled.Get, Children: []core.Node{icon("star-icon")}}},
			toggle.Group{FocusableWhenDisabled: true, Multiple: true, View: core.View{Label: "Format", Children: []core.Node{
				toggle.Item{Value: "bold", View: core.View{TestID: "bold", Label: "Bold", Children: []core.Node{icon("bold-icon")}}},
				toggle.Item{Value: "italic", View: core.View{TestID: "italic", Label: "Italic", Disabled: func() bool { return true }, Children: []core.Node{core.Text{Content: "I"}}}},
				toggle.Item{Value: "under", View: core.View{TestID: "under", Label: "Underline", Children: []core.Node{core.Text{Content: "U"}}}},
			}}},
		}}
	}, contract.Desktop)
	opacity := func(id string) float32 { return app.FindMounted("id:" + id).Style.Opacity }
	if !app.FindMounted("id:star-icon").Props.ElementsHidden || opacity("star-icon") != 0.25 {
		t.Fatal("Icon is decorative and shows unpressed")
	}
	app.Press("id:star")
	app.Press("id:bold")
	if opacity("star-icon") != 0.5 || opacity("bold-icon") != 0.5 {
		t.Fatal("Icon shows pressed inside a Root and an Item")
	}

	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if !app.Find("id:star").Props.Focusable {
		t.Fatal("a disabled toggle with FocusableWhenDisabled stays a Tab stop")
	}
	app.Press("id:star")
	if !app.Find("id:star").Props.Pressed {
		t.Fatal("pressing a disabled toggle does nothing")
	}
	app.Focus("id:bold")
	app.Key("right")
	contract.CheckFocus(t, app, "id:italic")
	app.Key("enter")
	if app.Find("id:italic").Props.Pressed {
		t.Fatal("the reachable disabled item cannot be pressed")
	}
	app.Key("right")
	contract.CheckFocus(t, app, "id:under")
}

func TestToggleGroupInForm(t *testing.T) {
	var (
		ctl     = form.NewController()
		values  form.Values
		changes []string
	)
	track := func(name string) func([]string, *primitive.Details) {
		return func(v []string, d *primitive.Details) { changes = append(changes, name+":"+d.Reason.String()) }
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{Controller: ctl, OnSubmit: func(v form.Values, _ *primitive.Details) { values = v }, View: core.View{Label: "Style", Children: []core.Node{
			toggle.Group{Name: "format", Multiple: true, DefaultValue: []string{"bold"}, OnValueChange: track("format"), View: core.View{Label: "Format", Children: []core.Node{
				item("bold", "Bold", false), item("italic", "Italic", false),
			}}},
			toggle.Group{Name: "align", OnValueChange: track("align"), View: core.View{Label: "Align", Children: []core.Node{
				item("left", "Left", false), item("right", "Right", false),
			}}},
		}}}
	}, contract.Desktop)
	submit := func() {
		app.Post(func() { ctl.Submit() })
		app.Settle()
	}
	submit()
	if !slices.Equal(values.All("format"), []any{"bold"}) || values.Has("align") {
		t.Fatalf("submitted %v", values)
	}
	app.Press("id:italic")
	app.Press("id:right")
	submit()
	if !slices.Equal(values.All("format"), []any{"bold", "italic"}) || !slices.Equal(values.All("align"), []any{"right"}) {
		t.Fatalf("one entry per pressed value: %v", values)
	}
	changes = nil
	app.Post(func() { ctl.Reset() })
	app.Settle()
	if !slices.Equal(changes, []string{"format:reset", "align:reset"}) || app.Find("id:italic").Props.Pressed || app.Find("id:right").Props.Pressed || !app.Find("id:bold").Props.Pressed {
		t.Fatalf("reset restores the defaults for reset: %v", changes)
	}
}
