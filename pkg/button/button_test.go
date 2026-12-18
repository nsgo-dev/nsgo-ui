package button_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/button"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/input"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

func yes() bool { return true }

func snapshot(app *nsgotest.App, bridge *agent.Bridge, label string) map[string]any {
	var st map[string]any
	app.Post(func() {
		for _, c := range bridge.Snapshot() {
			if c.Label == label {
				st = c.State
			}
		}
	})
	app.Settle()
	return st
}

func TestPressSources(t *testing.T) {
	var got []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return button.Root{
			View: core.View{TestID: "save", Label: "Save", Children: text("Save"),
				OnPress: func(core.PressEvent) { got = append(got, "press") }},
			OnAction: func(d *primitive.Details, done func(error)) {
				got = append(got, d.Reason.String()+":"+d.Source.String())
				done(nil)
			},
		}
	}, contract.Desktop)

	app.MouseDown("id:save", core.MouseButtonLeft)
	app.Press("id:save")
	app.MouseUp("id:save", core.MouseButtonLeft)
	app.Touch("id:save", core.Point{X: 4, Y: 4}).Lift()
	app.Focus("id:save")
	app.Key("enter")
	app.Key("space")
	app.AccessibilityAction("id:save", core.ActionActivate)
	want := []string{"press", "triggerPress:mouse", "press", "triggerPress:touch", "press", "triggerPress:keyboard",
		"press", "triggerPress:keyboard", "press", "triggerPress:virtual"}
	if !slices.Equal(got, want) {
		t.Fatalf("presses = %v, want %v", got, want)
	}
	if v := app.Find("id:save"); v.Props.Role != core.RoleButton || v.Props.Label != "Save" {
		t.Fatalf("the button has role %v and label %q", v.Props.Role, v.Props.Label)
	}
}

func TestTouchPress(t *testing.T) {
	var sources []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return button.Root{
			View: core.View{TestID: "go", Label: "Go", Children: text("Go")},
			OnAction: func(d *primitive.Details, done func(error)) {
				sources = append(sources, d.Source.String())
				done(nil)
			},
		}
	}, nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}))
	app.Press("id:go")
	if !slices.Equal(sources, []string{"touch"}) {
		t.Fatalf("a tap's source = %v, want touch", sources)
	}
}

func TestPendingAndError(t *testing.T) {
	var (
		bridge *agent.Bridge
		probe  *contract.DataProbe
		done   []func(error)
		starts []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		probe = contract.NewDataProbe(cx)
		return button.Root{
			View: probe.Bind(core.View{TestID: "save", Label: "Save", Children: text("Save")}),
			OnAction: func(d *primitive.Details, fn func(error)) {
				starts = append(starts, d.Source.String())
				done = append(done, fn)
			},
			PendingAnnouncement: "Saving",
		}
	}, contract.Desktop)
	finish := func(err error) {
		app.Post(func() { done[len(done)-1](err) })
		app.Settle()
	}

	app.Focus("id:save")
	app.Key("enter")
	save := app.Find("id:save")
	if !save.Props.Busy || save.Props.Disabled || !save.Focused {
		t.Fatalf("a pending button is busy, enabled and focused: %+v focused=%v", save.Props, save.Focused)
	}
	probe.CheckData(t, app, "id:save", []string{"slot=button", primitive.DataPending}, "error", primitive.DataDisabled)
	if st := snapshot(app, bridge, "Save"); st["pending"] != true || st["busy"] != true {
		t.Fatalf("pending agent state = %v", st)
	}
	app.Key("enter")
	app.Press("id:save")
	if len(starts) != 1 {
		t.Fatalf("a pending button started again: %v", starts)
	}
	app.Advance(primitive.PendingAnnouncementDelay)
	contract.Announced(t, app, "Saving")

	finish(errors.New("offline"))
	probe.CheckData(t, app, "id:save", []string{"error"}, primitive.DataPending)
	if st := snapshot(app, bridge, "Save"); st["error"] != "offline" || st["busy"] != false {
		t.Fatalf("failed agent state = %v", st)
	}

	var got *agent.ActResult
	app.Post(func() {
		bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}}, func(r agent.ActResult) { got = &r })
	})
	app.Settle()
	if got != nil || snapshot(app, bridge, "Save")["error"] != nil {
		t.Fatalf("the agent's press finished early or kept the error: %+v", got)
	}
	var again agent.ActResult
	app.Post(func() { again = bridge.Act(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}}) })
	app.Settle()
	if again.OK || again.Error == nil || again.Error.Code != "failed" {
		t.Fatalf("an agent's press of a pending button = %+v", again)
	}
	finish(nil)
	if got == nil || !got.OK {
		t.Fatalf("agent press = %+v", got)
	}
	if !slices.Equal(starts, []string{"keyboard", "agent"}) {
		t.Fatalf("sources = %v", starts)
	}
}

func TestBusyView(t *testing.T) {
	var busy *core.Signal[bool]
	presses := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		busy = core.NewSignal(cx, true)
		return button.Root{View: core.View{TestID: "b", Label: "Upload", Busy: busy.Get, Children: text("Upload"),
			OnPress: func(core.PressEvent) { presses++ }}}
	}, contract.Desktop)
	app.Press("id:b")
	if presses != 0 || !app.Find("id:b").Props.Busy {
		t.Fatalf("a busy button took a press (%d)", presses)
	}
	busy.Set(false)
	app.Settle()
	app.Press("id:b")
	if presses != 1 {
		t.Fatalf("presses = %d once idle", presses)
	}
}

func TestFocusableWhenDisabled(t *testing.T) {
	var probe *contract.DataProbe
	presses := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return core.View{Children: []core.Node{
			core.Input{TestID: "before", Label: "Before"},
			button.Root{FocusableWhenDisabled: true,
				View: probe.Bind(core.View{TestID: "off", Label: "Archive", Disabled: yes, Children: text("Archive"),
					OnPress: func(core.PressEvent) { presses++ }})},
			button.Root{View: probe.Bind(core.View{TestID: "gone", Label: "Delete", Disabled: yes, Children: text("Delete")})},
			core.Input{TestID: "after", Label: "After"},
		}}
	}, contract.Desktop)
	app.Focus("id:before")
	app.Key("tab")
	if !app.Find("id:off").Focused {
		t.Fatal("Tab skipped a disabled button kept focusable")
	}
	app.Key("enter")
	app.Key("space")
	if presses != 0 {
		t.Fatalf("a disabled button took %d presses", presses)
	}
	app.Key("tab")
	if !app.Find("id:after").Focused {
		t.Fatal("Tab stopped on a disabled button")
	}
	probe.CheckData(t, app, "id:off", []string{"slot=button", primitive.DataDisabled})
	probe.CheckData(t, app, "id:gone", []string{primitive.DataDisabled})
	if !app.FindMounted("id:gone").Props.Disabled {
		t.Fatal("a disabled button is not disabled for the platform")
	}
}

func TestSubmitAndReset(t *testing.T) {
	var (
		bridge    *agent.Bridge
		submitted []string
		sources   []string
		resets    int
		done      func(error)
		cancel    bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return form.Root{
			OnSubmit: func(v form.Values, d *primitive.Details) {
				submitted = append(submitted, v.String("name"))
				sources = append(sources, d.Source.String())
			},
			OnReset: func(*primitive.Details) { resets++ },
			View: core.View{Label: "Profile", Children: []core.Node{
				field.Root{Label: "Name", Name: "name", Required: yes, View: core.View{Children: []core.Node{
					input.Root{View: core.Input{TestID: "name"}, DefaultValue: "Ada"},
				}}},
				button.Root{Type: button.Submit, View: core.View{TestID: "submit", Label: "Save", Children: text("Save")}},
				button.Root{Type: button.Reset, View: core.View{TestID: "reset", Label: "Reset", Children: text("Reset")}},
				button.Root{Type: button.Submit, View: core.View{TestID: "slow", Label: "Publish", Children: text("Publish")},
					OnAction: func(d *primitive.Details, fn func(error)) {
						if cancel {
							d.Cancel()
						}
						done = fn
					}},
			}},
		}
	}, contract.Desktop)

	app.Press("id:submit")
	if !slices.Equal(submitted, []string{"Ada"}) || sources[0] != "touch" {
		t.Fatalf("a submit button sent %v from %v", submitted, sources)
	}
	app.Type("id:name", " Lovelace")
	app.Press("id:reset")
	if resets != 1 || app.Find("id:name").Text != "Ada" {
		t.Fatalf("a reset button: %d resets, name %q", resets, app.Find("id:name").Text)
	}

	app.Press("id:slow")
	if len(submitted) != 1 {
		t.Fatal("a submit button submitted before its action finished")
	}
	app.Post(func() { done(errors.New("offline")) })
	app.Settle()
	if len(submitted) != 1 {
		t.Fatal("a submit button submitted after its action failed")
	}
	cancel = true
	app.Press("id:slow")
	app.Post(func() { done(nil) })
	app.Settle()
	if len(submitted) != 1 {
		t.Fatal("a submit button submitted after its action canceled")
	}
	cancel = false
	app.Post(func() { bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Publish", Action: "press"}}, nil) })
	app.Settle()
	app.Post(func() { done(nil) })
	app.Settle()
	if !slices.Equal(submitted, []string{"Ada", "Ada"}) || sources[1] != "agent" {
		t.Fatalf("an agent's press of a submit button sent %v from %v", submitted, sources)
	}

	app.Clear("id:name")
	app.Press("id:submit")
	if len(submitted) != 2 || !app.Find("id:name").Focused {
		t.Fatal("a submit with a missing value went through or did not focus the field")
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Save", "Reset", "Publish", "Name"},
		Components: []contract.ComponentCheck{
			{Ref: "Save", Kind: "button", Actions: []string{"press"}, State: map[string]any{"type": "submit"}},
			{Ref: "Reset", Kind: "button", Actions: []string{"press"}, State: map[string]any{"type": "reset"}},
			{Ref: "Name", Kind: "input", Actions: []string{"setValue", "clear", "submit"}},
		},
	})
}

func TestOutsideForm(t *testing.T) {
	presses := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return button.Root{Type: button.Submit, View: core.View{TestID: "b", Label: "Send", Children: text("Send"),
			OnPress: func(core.PressEvent) { presses++ }}}
	}, contract.Desktop)
	app.Press("id:b")
	if presses != 1 {
		t.Fatalf("a submit button outside a form took %d presses", presses)
	}
}

func TestFieldLabel(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			field.Root{Label: "Avatar", View: core.View{Children: []core.Node{
				field.Label{},
				button.Root{View: core.View{TestID: "pick", Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}}},
			}}},
			button.Root{View: core.View{TestID: "upload", Children: []core.Node{core.View{Children: text("Upload")}, core.Text{Content: "a file"}}}},
			field.Root{Label: "Banner", Disabled: yes, View: core.View{Children: []core.Node{
				button.Root{View: core.View{TestID: "banner", Children: text("Choose…")}},
			}}},
		}}
	}, contract.Desktop)
	if v := app.FindMounted("id:banner"); !v.Props.Disabled {
		t.Fatal("a button in a disabled field is enabled")
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Avatar", Kind: "button", Actions: []string{"press"}},
			{Ref: "Upload a file", Kind: "button", Actions: []string{"press"}},
		},
	})
}

func TestAs(t *testing.T) {
	var probe *contract.DataProbe
	presses := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return button.Root{
			View: probe.Bind(core.View{TestID: "b", Label: "Link", OnPress: func(core.PressEvent) { presses++ }}),
			As: func(v core.View) core.Node {
				v.Role = core.RoleLink
				v.Children = text("Open")
				return primitive.Pressable(v)
			},
		}
	}, contract.Desktop)
	app.Press("id:b")
	if presses != 1 || app.Find("id:b").Props.Role != core.RoleLink {
		t.Fatalf("As: %d presses, role %v", presses, app.Find("id:b").Props.Role)
	}
	probe.CheckData(t, app, "id:b", []string{"slot=button"})
}
