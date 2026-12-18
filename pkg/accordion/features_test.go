package accordion_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/accordion"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHeaderWrapsTrigger(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		item := func(value string, level int, disabled bool) core.Node {
			return accordion.Item{Value: value, View: core.View{Disabled: func() bool { return disabled }, Children: []core.Node{
				accordion.Header{Level: level, View: core.View{TestID: "h-" + value, Class: "data-open:opacity-50 disabled:opacity-25", Children: []core.Node{
					accordion.Trigger{View: core.View{TestID: "t-" + value, Label: value, Children: text(value)}},
				}}},
				accordion.Content{View: core.View{TestID: "c-" + value, Children: text(value + " body")}},
			}}}
		}
		return accordion.Root{View: core.View{Children: []core.Node{item("a", 0, false), item("b", 2, true), item("c", 0, false)}}}
	}, contract.Desktop)

	h := app.Find("id:h-a")
	if h.Props.Role != core.RoleHeader || h.Props.Level != 3 || app.Find("id:h-b").Props.Level != 2 {
		t.Fatalf("headers: role=%v level=%d, b level=%d", h.Props.Role, h.Props.Level, app.Find("id:h-b").Props.Level)
	}
	if app.Find("id:h-b").Style.Opacity != 0.25 || h.Style.Opacity == 0.5 {
		t.Fatal("header states before opening")
	}
	app.Press("id:t-a")
	if app.Find("id:h-a").Style.Opacity != 0.5 || !app.Exists("id:c-a") {
		t.Fatal("an open item's header does not show the open data state")
	}
	contract.CheckPattern(t, app, contract.PatternAccordion, contract.PatternOptions{
		Items:    []string{"id:t-a", "id:t-b", "id:t-c"},
		Disabled: []string{"id:t-b"},
	})
}

func TestItemOpenChangeAndComplete(t *testing.T) {
	var (
		log      []string
		veto     bool
		complete []string
	)
	grow := core.Style{Transition: core.Transition{Duration: 200 * time.Millisecond, Properties: core.TransitionLayout}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		item := func(value string) core.Node {
			return accordion.Item{
				Value: value,
				OnOpenChange: func(open bool, d *primitive.Details) {
					log = append(log, value+":"+boolText(open)+":"+d.Reason.String()+":"+d.Source.String())
					if veto && value == "a" {
						d.Cancel()
					}
				},
				OnOpenChangeComplete: func(open bool) { complete = append(complete, value+":"+boolText(open)) },
				View: core.View{Children: []core.Node{
					accordion.Trigger{View: core.View{TestID: "t-" + value, Label: value, Children: text(value)}},
					accordion.Content{View: core.View{TestID: "c-" + value, Style: grow, Children: []core.Node{
						core.View{Style: core.Style{Height: core.Pt(30)}},
					}}},
				}},
			}
		}
		return accordion.Root{
			Collapsible:   true,
			OnValueChange: func(v []string, d *primitive.Details) { log = append(log, "root:"+join(v)) },
			View:          core.View{Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{item("a"), item("b")}},
		}
	}, contract.Desktop, nsgotest.Offscreen())

	app.Focus("id:t-a")
	app.Key("Enter")
	if want := []string{"a:open:triggerPress:keyboard", "root:a"}; !slices.Equal(log, want) {
		t.Fatalf("open a: %v, want %v", log, want)
	}
	if !slices.Equal(complete, []string{"a:open"}) {
		t.Fatalf("complete after opening a = %v", complete)
	}

	// Opening b closes a, which refuses: a stays open, and b does not open
	// in its place.
	log, veto = nil, true
	app.Press("id:t-b")
	if want := []string{"a:closed:triggerPress:touch"}; !slices.Equal(log, want) {
		t.Fatalf("open b with a vetoing: %v, want %v", log, want)
	}
	if !app.Find("id:t-a").Props.Expanded || app.Find("id:t-b").Props.Expanded {
		t.Fatal("a vetoed close was applied")
	}
	veto, log, complete = false, nil, nil
	app.Press("id:t-b")
	app.Advance(300 * time.Millisecond)
	if !slices.Equal(log[len(log)-1:], []string{"root:b"}) || !slices.Contains(complete, "a:closed") || !slices.Contains(complete, "b:open") {
		t.Fatalf("open b: log=%v complete=%v", log, complete)
	}
}

func TestControllerOpenAllAndCloseAll(t *testing.T) {
	ctl := accordion.NewController()
	single := accordion.NewController()
	var bridge *agent.Bridge
	if err := ctl.OpenAll(); !errors.Is(err, primitive.ErrNotMounted) {
		t.Fatalf("before mounting: %v", err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			accordion.Root{Multiple: true, Controller: ctl, View: core.View{Label: "Many", Children: sections(abc...)}},
			accordion.Root{Controller: single, View: core.View{Label: "One", Children: sections(section{value: "x", title: "X"}, section{value: "y", title: "Y"})}},
		}}
	}, contract.Desktop)
	changes := contract.Changes(app, bridge)

	app.Post(func() {
		if err := ctl.OpenAll(); err != nil {
			t.Errorf("OpenAll: %v", err)
		}
	})
	app.Settle()
	// The disabled b stays closed.
	if !app.Exists("id:c-a") || app.Exists("id:c-b") || !app.Exists("id:c-c") {
		t.Fatal("OpenAll did not open every enabled item")
	}
	changes.Expect(t, contract.ChangeCheck{Label: "Many", Key: "value", After: "[a c]", Reason: "imperative", Source: "programmatic"})
	app.Post(func() {
		if !ctl.IsOpen("a") || ctl.IsOpen("b") {
			t.Error("IsOpen")
		}
		_ = ctl.Toggle("a")
		_ = ctl.Open("c")
	})
	app.Settle()
	if app.Exists("id:c-a") || !app.Exists("id:c-c") {
		t.Fatal("Toggle and Open")
	}
	app.Post(func() { _ = ctl.CloseAll() })
	app.Settle()
	if app.Exists("id:c-c") || len(ctl.Value()) != 0 {
		t.Fatalf("CloseAll left %v", ctl.Value())
	}

	app.Post(func() {
		if err := single.OpenAll(); !errors.Is(err, accordion.ErrNotMultiple) {
			t.Errorf("OpenAll on a single accordion: %v", err)
		}
		_ = single.Open("x")
		_ = single.Open("y")
		if !slices.Equal(single.Value(), []string{"y"}) {
			t.Errorf("single Open: %v", single.Value())
		}
		_ = single.CloseAll()
	})
	app.Settle()
	if app.Exists("id:c-y") {
		t.Fatal("CloseAll on a single accordion")
	}

	// Agents set the items the same way, through the items' callbacks.
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Many", Action: "setValue", Args: []any{"Gamma"}}})
		if !res.OK {
			t.Errorf("setValue: %+v", res)
		}
	})
	changes.Expect(t, contract.ChangeCheck{Label: "Many", After: "[c]", Reason: "imperative", Source: "agent"})
}

func TestPanelOfFollowsTheContent(t *testing.T) {
	var (
		heights []core.Length
		phase   behavior.MotionPhase
	)
	grow := core.Style{Transition: core.Transition{Duration: 200 * time.Millisecond, Properties: core.TransitionLayout}}
	ctl := accordion.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return accordion.Root{Controller: ctl, View: core.View{Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{
			accordion.Item{Value: "a", View: core.View{Children: []core.Node{
				accordion.Trigger{View: core.View{TestID: "t-a", Label: "A", Children: text("A")}},
				accordion.Content{View: core.View{TestID: "c-a", Style: grow, Children: []core.Node{
					core.View{Style: core.Style{Height: core.Pt(48)}},
				}}},
				core.Func(func(cx *core.Scope) core.Node {
					p := accordion.PanelOf(cx)
					cx.Effect(func() {
						heights = append(heights, p.Height())
						phase = p.Phase()
					})
					return core.View{TestID: "size", LabelFunc: func() string { return boolText(p.Open()) }}
				}),
			}}},
		}}}
	}, contract.Desktop, nsgotest.Offscreen())

	app.Post(func() { _ = ctl.Open("a") })
	app.Settle()
	if !slices.Contains(heights, core.Pt(48)) {
		t.Fatalf("heights while opening = %v", heights)
	}
	app.Advance(300 * time.Millisecond)
	if phase != behavior.MotionIdle || heights[len(heights)-1] != (core.Length{}) || app.Find("id:size").Props.Label != "open" {
		t.Fatalf("opened: phase=%v heights=%v", phase, heights)
	}
}

func boolText(open bool) string {
	if open {
		return "open"
	}
	return "closed"
}

func join(v []string) string {
	out := ""
	for i, s := range v {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}

func TestFocusableWhenDisabledKeepsArrowStops(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return accordion.Root{FocusableWhenDisabled: true, View: core.View{Children: sections(abc...)}}
	}, contract.Desktop)

	app.Focus("id:t-a")
	app.Key("down")
	contract.CheckFocus(t, app, "id:t-b") // disabled, still an arrow stop
	app.Key("space")
	if app.Exists("id:c-b") {
		t.Fatal("a disabled trigger opened its item")
	}
	app.Key("down")
	contract.CheckFocus(t, app, "id:t-c")
	app.Key("down")
	contract.CheckFocus(t, app, "id:t-a") // wraps around
	app.Press("id:t-b")
	if app.Exists("id:c-b") {
		t.Fatal("pressing a disabled trigger opened its item")
	}
}
