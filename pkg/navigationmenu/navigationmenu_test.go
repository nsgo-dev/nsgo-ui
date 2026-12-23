package navigationmenu_test

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/navigationmenu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

func triggerView(id, label string) core.View {
	return core.View{TestID: id, Label: label, Style: core.Style{Width: core.Pt(100), Height: core.Pt(32)}, Children: text(label)}
}

func linkView(id, label string, extra ...core.Node) core.View {
	ch := append(text(label), extra...)
	return core.View{TestID: id, Label: label, Style: core.Style{Width: core.Pt(120), Height: core.Pt(28)}, Children: ch}
}

func TestNavigationMenuContractAndRTL(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page := core.NewSignal(cx, "pricing")
		return navigationmenu.Root{
			ClickOnly: true,
			View: core.View{TestID: "nav", Label: "Main", Style: core.Style{Width: core.Pt(400)}, Children: []core.Node{
				navigationmenu.List{View: core.View{TestID: "list", Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					navigationmenu.Item{Value: "docs", View: core.View{Children: []core.Node{
						navigationmenu.Trigger{View: triggerView("trig-docs", "Docs")},
						navigationmenu.Content{View: core.View{TestID: "panel-docs", Style: core.Style{Width: core.Pt(240), Height: core.Pt(100)}, Children: []core.Node{
							navigationmenu.Link{CloseOnSelect: true, View: linkView("link-start", "Getting started")},
							navigationmenu.Link{View: linkView("link-api", "API reference")},
						}}},
					}}},
					navigationmenu.Item{Value: "guides", View: core.View{Children: []core.Node{
						navigationmenu.Trigger{View: triggerView("trig-guides", "Guides")},
						navigationmenu.Content{View: core.View{TestID: "panel-guides", Style: core.Style{Width: core.Pt(300), Height: core.Pt(140)}, Children: []core.Node{
							navigationmenu.Link{CloseOnSelect: true, View: linkView("link-layout", "Layout")},
						}}},
					}}},
					navigationmenu.Item{View: core.View{Children: []core.Node{
						navigationmenu.Link{
							Current: func() bool { return page.Get() == "pricing" },
							View:    linkView("link-pricing", "Pricing"),
						},
					}}},
				}}},
				navigationmenu.Viewport{View: core.View{TestID: "vp"}},
			}},
		}
	}, contract.Desktop)

	contract.CheckPattern(t, app, contract.PatternNavigationDisclosure, contract.PatternOptions{
		Selector: "nav",
		Trigger:  "trig-docs",
		Content:  "panel-docs",
		Items:    []string{"trig-docs", "trig-guides", "link-pricing"},
		SubItems: []string{"link-start", "link-api"},
	})

	contract.CheckRTL(t, app, contract.PatternOptions{
		Items: []string{"trig-docs", "trig-guides", "link-pricing"},
	})
}

func TestNavigationMenuViewportMotionSizeAndIndicator(t *testing.T) {
	var vpState *navigationmenu.ViewportState
	var ind *primitive.Indicator
	var chosen string

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return navigationmenu.Root{
			ClickOnly: true,
			View: core.View{TestID: "nav", Label: "Site", Style: core.Style{Width: core.Pt(420)}, Children: []core.Node{
				navigationmenu.List{View: core.View{TestID: "list", Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					navigationmenu.Item{Value: "docs", View: core.View{Children: []core.Node{
						navigationmenu.Trigger{View: triggerView("trig-docs", "Docs")},
						navigationmenu.Content{View: core.View{TestID: "panel-docs", Style: core.Style{Width: core.Pt(200), Height: core.Pt(80)}, Children: []core.Node{
							navigationmenu.Link{
								CloseOnSelect: true,
								View: core.View{
									TestID:   "link-start",
									Label:    "Start",
									OnPress:  func(core.PressEvent) { chosen = "start" },
									Children: append(text("Start"), navigationmenu.LinkIcon{Mirror: true, View: core.View{TestID: "start-icon"}}),
								},
							},
						}}},
					}}},
					navigationmenu.Item{Value: "guides", View: core.View{Children: []core.Node{
						navigationmenu.Trigger{View: triggerView("trig-guides", "Guides")},
						navigationmenu.Content{View: core.View{TestID: "panel-guides", Style: core.Style{Width: core.Pt(320), Height: core.Pt(140)}, Children: []core.Node{
							navigationmenu.Link{View: linkView("link-layout", "Layout")},
						}}},
					}}},
					navigationmenu.Indicator{FollowHover: true, View: core.View{TestID: "ind", Children: []core.Node{
						core.Func(func(cx *core.Scope) core.Node {
							ind = primitive.IndicatorOf(cx)
							return nil
						}),
					}}},
				}}},
				navigationmenu.Viewport{View: core.View{TestID: "vp", Class: "[&[data-activation-direction=left]]:opacity-10 [&[data-activation-direction=right]]:opacity-20", Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						vpState = navigationmenu.ViewportOf(cx)
						return nil
					}),
				}}},
			}},
		}
	}, contract.Desktop)

	if vpState == nil || ind == nil {
		t.Fatalf("ViewportOf=%v IndicatorOf=%v, want both non-nil", vpState, ind)
	}
	if vpState.Open() || app.Exists("vp") {
		t.Fatal("viewport should start closed")
	}

	// Open Docs: viewport measures Docs panel size (200x80).
	app.Press("trig-docs")
	if !vpState.Open() || !app.Exists("panel-docs") {
		t.Fatal("pressing Docs should open panel-docs in viewport")
	}
	if s := vpState.Size(); s.Width != 200 || s.Height != 80 {
		t.Fatalf("viewport size = %v, want 200x80", s)
	}
	if !ind.Shown() || ind.Rect().Size.Width != 100 {
		t.Fatalf("indicator shown=%v rect=%v, want width 100", ind.Shown(), ind.Rect())
	}

	// Switch to Guides: direction becomes right and size updates to 320x140.
	app.Press("trig-guides")
	if !app.Exists("panel-guides") || app.Exists("panel-docs") {
		t.Fatalf("after switching to Guides: guides=%v docs=%v", app.Exists("panel-guides"), app.Exists("panel-docs"))
	}
	if dir := vpState.Direction(); dir != primitive.ActivationRight {
		t.Fatalf("direction = %v, want ActivationRight", dir)
	}
	if vpState.Previous() != "docs" || vpState.Active() != "guides" {
		t.Fatalf("prev=%q active=%q, want docs/guides", vpState.Previous(), vpState.Active())
	}
	if s := vpState.Size(); s.Width != 320 || s.Height != 140 {
		t.Fatalf("viewport size = %v, want 320x140", s)
	}
	if got := app.Find("vp").Style.Opacity; got != 0.2 {
		t.Fatalf("viewport opacity = %v, want 0.2 (data-activation-right)", got)
	}

	// FollowHover moves indicator hover rect to Docs trigger.
	app.Hover("trig-docs")
	if !ind.Hovered() || ind.HoverRect().Origin.X >= ind.Rect().Origin.X {
		t.Fatalf("hover indicator hovered=%v hoverRect=%v rect=%v", ind.Hovered(), ind.HoverRect(), ind.Rect())
	}

	// Switch back to Docs and press CloseOnSelect link.
	app.Press("trig-docs")
	if dir := vpState.Direction(); dir != primitive.ActivationLeft {
		t.Fatalf("direction back to docs = %v, want ActivationLeft", dir)
	}
	app.Press("link-start")
	if chosen != "start" {
		t.Fatalf("chosen = %q, want start", chosen)
	}
	if vpState.Open() || app.Exists("panel-docs") {
		t.Fatal("CloseOnSelect link did not close navigation menu")
	}
}

func TestNavigationMenuHoverDelaysAndClickOnly(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			navigationmenu.Root{
				Delay:      20 * time.Millisecond,
				CloseDelay: 30 * time.Millisecond,
				View: core.View{TestID: "nav", Label: "HoverNav", Children: []core.Node{
					navigationmenu.List{View: core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
						navigationmenu.Item{Value: "docs", View: core.View{Children: []core.Node{
							navigationmenu.Trigger{View: triggerView("trig-docs", "Docs")},
							navigationmenu.Content{View: core.View{TestID: "panel-docs", Style: core.Style{Width: core.Pt(180), Height: core.Pt(60)}, Children: []core.Node{
								navigationmenu.Link{View: linkView("link-a", "A")},
							}}},
						}}},
						navigationmenu.Item{Value: "guides", View: core.View{Children: []core.Node{
							navigationmenu.Trigger{View: triggerView("trig-guides", "Guides")},
							navigationmenu.Content{View: core.View{TestID: "panel-guides", Style: core.Style{Width: core.Pt(180), Height: core.Pt(60)}, Children: []core.Node{
								navigationmenu.Link{View: linkView("link-b", "B")},
							}}},
						}}},
						navigationmenu.Item{Value: "clickonly", View: core.View{Children: []core.Node{
							navigationmenu.Trigger{ClickOnly: true, View: triggerView("trig-click", "Click")},
							navigationmenu.Content{View: core.View{TestID: "panel-click", Style: core.Style{Width: core.Pt(180), Height: core.Pt(60)}, Children: []core.Node{
								navigationmenu.Link{View: linkView("link-c", "C")},
							}}},
						}}},
					}}},
					navigationmenu.Viewport{View: core.View{TestID: "vp"}},
				}},
			},
			core.View{TestID: "away", Style: core.Style{Margin: core.Edges{Top: 120}, Width: core.Pt(80), Height: core.Pt(24)}},
		}}
	}, contract.Desktop)

	// Per-trigger ClickOnly does not open on hover.
	app.Hover("trig-click")
	app.Advance(50 * time.Millisecond)
	if app.Exists("panel-click") {
		t.Fatal("ClickOnly trigger should not open on hover")
	}

	// Hovering Docs opens after Delay.
	app.Hover("trig-docs")
	app.Advance(19 * time.Millisecond)
	if app.Exists("panel-docs") {
		t.Fatal("Docs should wait for Delay before opening")
	}
	app.Advance(time.Millisecond)
	if !app.Exists("panel-docs") {
		t.Fatal("Docs did not open after Delay")
	}

	// Hovering Guides while open switches immediately.
	app.Hover("trig-guides")
	if !app.Exists("panel-guides") || app.Exists("panel-docs") {
		t.Fatalf("immediate hover switch: guides=%v docs=%v", app.Exists("panel-guides"), app.Exists("panel-docs"))
	}

	// Leaving Guides into Viewport keeps it open.
	app.Hover("vp")
	app.Advance(50 * time.Millisecond)
	if !app.Exists("panel-guides") {
		t.Fatal("hovering Viewport should keep panel-guides open")
	}

	// Leaving Viewport closes after CloseDelay.
	app.Hover("away")
	app.Advance(29 * time.Millisecond)
	if !app.Exists("panel-guides") {
		t.Fatal("panel-guides closed before CloseDelay")
	}
	app.Advance(time.Millisecond)
	if app.Exists("panel-guides") {
		t.Fatal("panel-guides did not close after CloseDelay")
	}

	// Hover open again, then pressing the hover-opened trigger pins it open.
	app.Hover("trig-guides")
	app.Advance(20 * time.Millisecond)
	if !app.Exists("panel-guides") {
		t.Fatal("Docs/Guides did not reopen on hover")
	}
	app.Press("trig-guides")
	app.Hover("away")
	app.Advance(50 * time.Millisecond)
	if !app.Exists("panel-guides") {
		t.Fatal("pressing hover-opened trigger should pin it open")
	}
}

func TestNavigationMenuVerticalSidebar(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return navigationmenu.Root{
			Orientation: primitive.Vertical,
			ClickOnly:   true,
			View: core.View{TestID: "sidebar", Label: "Sidebar", Style: core.Style{Width: core.Pt(220)}, Children: []core.Node{
				navigationmenu.List{View: core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
					navigationmenu.Item{Value: "basics", View: core.View{Children: []core.Node{
						navigationmenu.Trigger{View: triggerView("side-basics", "Basics")},
						navigationmenu.Content{View: core.View{TestID: "side-basics-panel", Children: []core.Node{
							navigationmenu.Link{CloseOnSelect: true, View: linkView("side-intro", "Intro")},
						}}},
					}}},
					navigationmenu.Item{Value: "advanced", View: core.View{Children: []core.Node{
						navigationmenu.Trigger{View: triggerView("side-adv", "Advanced")},
						navigationmenu.Content{View: core.View{TestID: "side-adv-panel", Children: []core.Node{
							navigationmenu.Link{View: linkView("side-perf", "Performance")},
						}}},
					}}},
				}}},
			}},
		}
	}, contract.Desktop)

	contract.CheckPattern(t, app, contract.PatternNavigationDisclosure, contract.PatternOptions{
		Selector: "sidebar",
		Trigger:  "side-basics",
		Content:  "side-basics-panel",
		Items:    []string{"side-basics", "side-adv"},
		SubItems: []string{"side-intro"},
	})

	// Up/Down move between vertical sidebar items.
	app.Focus("side-basics")
	app.Key("down")
	contract.CheckFocus(t, app, "side-adv")
	app.Key("up")
	contract.CheckFocus(t, app, "side-basics")
}

func TestNavigationMenuControlledControllerAndAgentReveals(t *testing.T) {
	var bridge *agent.Bridge
	var val *core.Signal[string]
	var reasons []behavior.Reason
	var pressed string
	ctl := primitive.NewStateController[string]()

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		val = core.NewSignal(cx, "")
		return navigationmenu.Root{
			Value:      val.Get,
			Controller: ctl,
			ClickOnly:  true,
			OnValueChange: func(next string, d *primitive.Details) {
				reasons = append(reasons, d.Reason)
				val.Set(next)
			},
			View: core.View{TestID: "nav", Label: "Site", Children: []core.Node{
				navigationmenu.List{View: core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					navigationmenu.Item{Value: "docs", View: core.View{Children: []core.Node{
						navigationmenu.Trigger{View: triggerView("trig-docs", "Docs")},
						navigationmenu.Content{View: core.View{TestID: "panel-docs", Children: []core.Node{
							navigationmenu.Link{
								View: core.View{
									TestID:   "link-start",
									Label:    "Getting started",
									OnPress:  func(core.PressEvent) { pressed = "start" },
									Children: text("Getting started"),
								},
							},
						}}},
					}}},
					navigationmenu.Item{View: core.View{Children: []core.Node{
						navigationmenu.Link{
							Current: func() bool { return true },
							View:    linkView("link-home", "Home"),
						},
					}}},
				}}},
				navigationmenu.Viewport{View: core.View{TestID: "vp"}},
			}},
		}
	}, contract.Desktop)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Site", "Site > Home"},
		Components: []contract.ComponentCheck{
			{
				Ref:     "Site",
				Kind:    "navigationmenu",
				Actions: []string{"setValue", "open", "close"},
				State:   map[string]any{"orientation": "horizontal", "open": false, "value": ""},
				Items:   []string{"docs"},
			},
			{
				Ref:     "Site > Home",
				Kind:    "link",
				Actions: []string{"press"},
				State:   map[string]any{"current": true},
			},
		},
		Reveals: []contract.RevealCheck{
			{
				Step:  agent.Step{Ref: "Site > Getting started", Action: "press"},
				Shown: []string{"panel-docs"},
			},
		},
	})
	if pressed != "start" {
		t.Fatalf("Reveals press on Getting started did not run OnPress (got %q)", pressed)
	}

	// Controller opens and closes.
	app.Post(func() { ctl.SetValue("docs") })
	app.Settle()
	if !app.Exists("panel-docs") || val.GetUntracked() != "docs" {
		t.Fatal("Controller.SetValue did not open docs")
	}
	if len(reasons) == 0 || reasons[len(reasons)-1] != behavior.ReasonImperative {
		t.Fatalf("controller reason = %v, want ReasonImperative", reasons)
	}

	// Agent open & close actions.
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Site", Action: "close"}})
		if !res.OK {
			t.Fatalf("agent close failed: %+v", res.Error)
		}
	})
	app.Settle()
	if app.Exists("panel-docs") {
		t.Fatal("agent close did not close docs")
	}
	// Closing while already closed succeeds idempotently.
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Site", Action: "close"}})
		if !res.OK {
			t.Fatalf("idempotent agent close failed: %+v", res.Error)
		}
	})
	app.Settle()
	if app.Exists("panel-docs") {
		t.Fatal("idempotent close reopened panel-docs")
	}
}
