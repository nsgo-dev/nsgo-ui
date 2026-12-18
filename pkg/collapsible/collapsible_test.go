package collapsible_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/collapsible"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

func TestUncontrolledPressAndDisabled(t *testing.T) {
	var (
		disabled *core.Signal[bool]
		seen     []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		return collapsible.Root{
			OnOpenChange: func(open bool, d *primitive.Details) {
				seen = append(seen, d.Reason.String()+":"+d.Source.String())
			},
			View: core.View{Disabled: disabled.Get, Children: []core.Node{
				collapsible.Trigger{View: core.View{TestID: "trigger", Label: "Details", Children: text("Details")}},
				collapsible.Content{View: core.View{TestID: "content", Children: text("Body")}},
			}},
		}
	}, contract.Desktop)

	if trig := app.Find("id:trigger"); trig.Props.Expanded || !trig.Props.Expandable {
		t.Fatalf("closed trigger props = %+v", trig.Props)
	}
	// The pattern presses the trigger twice, leaving it closed.
	contract.CheckPattern(t, app, contract.PatternDisclosure, contract.PatternOptions{Trigger: "id:trigger", Content: "id:content"})
	app.Press("id:trigger")
	if c := app.Find("id:content"); c.Props.Role != core.RoleRegion || c.Props.Label != "Details" {
		t.Fatalf("content role=%v label=%q, want region labelled by the trigger", c.Props.Role, c.Props.Label)
	}

	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if trig := app.Find("id:trigger"); !trig.Props.Disabled || !trig.Props.Expanded {
		t.Fatalf("disabled trigger props = %+v", trig.Props)
	}
	if want := []string{"triggerPress:touch", "triggerPress:touch", "triggerPress:touch"}; !slices.Equal(seen, want) {
		t.Fatalf("changes = %v, want %v", seen, want)
	}
}

func TestControlledCancelAndUnmount(t *testing.T) {
	var (
		open    *core.Signal[bool]
		veto    bool
		mounted int
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, false)
		return collapsible.Root{
			Open: open.Get,
			OnOpenChange: func(next bool, d *primitive.Details) {
				if veto {
					d.Cancel()
					return
				}
				open.Set(next)
			},
			View: core.View{Children: []core.Node{
				collapsible.Trigger{View: core.View{TestID: "trigger", Children: text("More")}},
				collapsible.Content{Lazy: true, View: core.View{TestID: "content", Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
					mounted++
					return core.Text{Content: "Body"}
				})}}},
			}},
		}
	}, contract.Desktop)

	if app.Exists("id:content") {
		t.Fatal("Unmount content should not mount while closed")
	}
	app.Press("id:trigger")
	if !open.GetUntracked() || !app.Exists("id:content") || mounted != 1 {
		t.Fatalf("controlled open=%v mounted=%d", open.GetUntracked(), mounted)
	}
	veto = true
	app.Press("id:trigger")
	if !open.GetUntracked() || !app.Find("id:trigger").Props.Expanded {
		t.Fatal("canceled change applied")
	}
	veto = false
	app.Post(func() { open.Set(false) })
	app.Settle()
	if app.Exists("id:content") || app.Find("id:trigger").Props.Expanded {
		t.Fatal("controlled close not reflected")
	}
}

func TestAgentActionsAndReveals(t *testing.T) {
	var (
		bridge  *agent.Bridge
		name    *core.Signal[string]
		changes []agent.Change
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) { changes = append(changes, c) })
		name = core.NewSignal(cx, "")
		return core.View{Children: []core.Node{
			collapsible.Root{View: core.View{Children: []core.Node{
				collapsible.Trigger{View: core.View{TestID: "outer", Label: "Advanced", Children: text("Advanced")}},
				collapsible.Content{View: core.View{Children: []core.Node{
					collapsible.Root{View: core.View{Label: "Network", Children: []core.Node{
						collapsible.Trigger{View: core.View{TestID: "inner", Children: text("Network")}},
						collapsible.Content{View: core.View{TestID: "inner-content", Children: []core.Node{
							nsgoui.Input{Label: "Proxy", Value: name.Get, OnChange: name.Set},
						}}},
					}}},
				}}},
			}}},
		}}
	}, contract.Desktop)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Advanced"},
		HiddenLabels:   []string{"Network", "Proxy"},
		Components: []contract.ComponentCheck{{
			Ref: "Advanced", Kind: "collapsible", State: map[string]any{"open": false},
			Actions: []string{"close", "open", "setOpen", "toggle"},
		}},
	})

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Advanced", Action: "open"}})
		if !res.OK || len(res.Changes) != 1 || res.Changes[0].Key != "open" || res.Changes[0].After != true ||
			res.Changes[0].Source != "agent" {
			t.Fatalf("open: %+v", res)
		}
		res = bridge.Act(context.Background(), []agent.Step{
			{Ref: "Advanced", Action: "setOpen", Args: []any{false}},
			{Ref: "Advanced", Action: "toggle"},
			{Ref: "Advanced", Action: "close"},
			{Ref: "Advanced", Action: "expect", Args: []any{false}},
		})
		if !res.OK || len(res.Changes) != 3 {
			t.Fatalf("setOpen/toggle/close: %+v", res)
		}
	})
	app.Settle()

	// Targeting the input inside both closed collapsibles opens both.
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Proxy", Action: "setValue", Args: []any{"socks"}},
			Shown: []string{"id:inner-content"},
		}},
	})
	if name.GetUntracked() != "socks" || !app.Find("id:outer").Props.Expanded || !app.Find("id:inner").Props.Expanded {
		t.Fatal("reveal should open every enclosing collapsible")
	}
	var opened []string
	for _, c := range changes {
		if c.Key == "open" && c.After == true {
			opened = append(opened, c.Label+":"+c.Reason+":"+c.Source)
		}
	}
	if want := []string{"Advanced:imperative:agent", "Advanced:imperative:agent", "Advanced:imperative:agent", "Network:imperative:agent"}; !slices.Equal(opened, want) {
		t.Fatalf("opened = %v, want %v", opened, want)
	}
}

func TestDisabledRejectsAgent(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return collapsible.Root{View: core.View{Label: "Locked", Disabled: func() bool { return true }, Children: []core.Node{
			collapsible.Trigger{View: core.View{TestID: "locked", Children: text("Locked")}},
			collapsible.Content{View: core.View{Children: []core.Node{nsgoui.Button{Label: "Inside"}}}},
		}}}
	}, contract.Desktop)
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Locked", Action: "open"}}); res.OK || res.Error.Code != "disabled" {
			t.Fatalf("disabled open: %+v", res)
		}
		bridge.Act(context.Background(), []agent.Step{{Ref: "Inside", Action: "press"}})
	})
	app.Settle()
	if app.Find("id:locked").Props.Expanded {
		t.Fatal("disabled collapsible opened through reveal")
	}
}

func TestContentAnimatesAndReturnsFocus(t *testing.T) {
	var (
		complete []bool
		seen     []string
		mounted  int
	)
	grow := core.Style{Transition: core.Transition{Duration: 200 * time.Millisecond, Properties: core.TransitionLayout}}
	ctl := primitive.NewStateController[bool]()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return collapsible.Root{
			Controller: ctl,
			OnOpenChange: func(open bool, d *primitive.Details) {
				seen = append(seen, d.Reason.String()+":"+d.Source.String())
			},
			OnOpenChangeComplete: func(open bool) { complete = append(complete, open) },
			View: core.View{Style: core.Style{Width: core.Pt(300)}, Children: []core.Node{
				collapsible.Trigger{View: core.View{TestID: "trigger", Label: "Details", Children: text("Details")}},
				collapsible.Content{Lazy: true, View: core.View{TestID: "content", Style: grow, Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						mounted++
						return core.View{TestID: "field", Label: "Name", Focusable: func() bool { return true }, OnPress: func(core.PressEvent) {},
							Style: core.Style{Height: core.Pt(60)}}
					}),
				}}},
			}},
		}
	}, contract.Desktop, nsgotest.Offscreen())

	app.Focus("id:trigger")
	// A step waits for the transitions it starts: the content has grown
	// to its height and stopped clipping.
	app.Key("Enter")
	if c := app.Find("id:content"); c.Style.Clip || c.Frame.Size.Height != 60 || !slices.Equal(complete, []bool{true}) {
		t.Fatalf("opened: clip=%v frame=%v complete=%v", c.Style.Clip, c.Frame, complete)
	}

	// Closing outside a step keeps the lazy content mounted until the
	// exit ends.
	app.Post(func() { _ = ctl.SetValue(false) })
	app.Settle()
	if !app.Exists("id:content") || len(complete) != 1 {
		t.Fatalf("closing: mounted=%v complete=%v", app.Exists("id:content"), complete)
	}
	if !app.Find("id:content").Props.ElementsHidden {
		t.Fatal("closing content is not hidden from assistive technology")
	}
	app.Advance(300 * time.Millisecond)
	if app.Exists("id:content") || mounted != 1 || !slices.Equal(complete, []bool{true, false}) {
		t.Fatalf("closed: mounted=%v renders=%d complete=%v", app.Exists("id:content"), mounted, complete)
	}
	// The press opens it again, and the step waits for the enter.
	app.Press("id:trigger")
	if !slices.Equal(complete, []bool{true, false, true}) || mounted != 2 {
		t.Fatalf("reopened: complete=%v renders=%d", complete, mounted)
	}
	if want := []string{"triggerPress:keyboard", "imperative:programmatic", "triggerPress:touch"}; !slices.Equal(seen, want) {
		t.Fatalf("changes = %v, want %v", seen, want)
	}
}

func TestClosingWithFocusInsideFocusesTrigger(t *testing.T) {
	ctl := primitive.NewStateController[bool]()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return collapsible.Root{Controller: ctl, DefaultOpen: true, View: core.View{Children: []core.Node{
			collapsible.Trigger{View: core.View{TestID: "trigger", Label: "Details", Children: text("Details")}},
			collapsible.Content{View: core.View{TestID: "content", Style: core.Style{Transition: core.Transition{Duration: 200 * time.Millisecond, Properties: core.TransitionLayout}}, Children: []core.Node{
				core.View{TestID: "field", Label: "Name", Focusable: func() bool { return true }, OnPress: func(core.PressEvent) {}, Children: text("Name")},
			}}},
		}}}
	}, contract.Desktop)
	app.Focus("id:field")
	app.Post(func() { _ = ctl.SetValue(false) })
	app.Settle()
	if app.Exists("id:content") {
		t.Fatal("content without a transition stayed shown")
	}
	if !app.Find("id:trigger").Focused {
		t.Fatal("closing with the focus inside did not focus the trigger")
	}
}

func TestPanelOfAndWidth(t *testing.T) {
	var widths []core.Length
	slide := core.Style{Transition: core.Transition{Duration: 200 * time.Millisecond, Properties: core.TransitionLayout}}
	ctl := primitive.NewStateController[bool]()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return collapsible.Root{Controller: ctl, Size: behavior.PanelWidth, View: core.View{Style: core.Style{Direction: core.Row, Height: core.Pt(100)}, Children: []core.Node{
			collapsible.Trigger{View: core.View{TestID: "trigger", Label: "Side", Children: text("Side")}},
			collapsible.Content{View: core.View{TestID: "content", Style: slide, Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(120)}},
			}}},
			core.Func(func(cx *core.Scope) core.Node {
				p := collapsible.PanelOf(cx)
				cx.Effect(func() { widths = append(widths, p.Width()) })
				return nil
			}),
		}}}
	}, contract.Desktop, nsgotest.Offscreen())

	app.Post(func() { _ = ctl.SetValue(true) })
	app.Settle()
	if c := app.Find("id:content"); !c.Style.Clip || !slices.Contains(widths, core.Pt(120)) {
		t.Fatalf("opening sideways: clip=%v widths=%v", c.Style.Clip, widths)
	}
	app.Advance(300 * time.Millisecond)
	if c := app.Find("id:content"); c.Style.Clip || c.Frame.Size.Width != 120 || widths[len(widths)-1] != (core.Length{}) {
		t.Fatalf("opened: frame=%v widths=%v", c.Frame, widths)
	}
}

func TestFocusableWhenDisabledTrigger(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return collapsible.Root{FocusableWhenDisabled: true, View: core.View{Disabled: func() bool { return true }, Children: []core.Node{
			collapsible.Trigger{View: core.View{TestID: "trigger", Label: "Details", Children: text("Details")}},
			collapsible.Content{View: core.View{TestID: "content", Children: text("Body")}},
		}}}
	}, contract.Desktop)

	app.Key("tab")
	contract.CheckFocus(t, app, "id:trigger")
	app.Key("space")
	app.Press("id:trigger")
	if app.Exists("id:content") {
		t.Fatal("a disabled trigger opened the collapsible")
	}
}
