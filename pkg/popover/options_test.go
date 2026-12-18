package popover_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// hovered renders a popover whose trigger opens it on hover, beside a
// button elsewhere on the page.
type hovered struct {
	app     *nsgotest.App
	changes []string
}

func startHovered(t *testing.T, trigger popover.Trigger) *hovered {
	h := &hovered{}
	trigger.OpenOnHover = true
	trigger.View = core.View{TestID: "trigger", Style: core.Style{Width: core.Pt(60), Height: core.Pt(20)}, Children: text("Share")}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			popover.Root{Label: "Share", OnOpenChange: func(open bool, d *primitive.Details) {
				state := "closed"
				if open {
					state = "open"
				}
				h.changes = append(h.changes, state+":"+d.Reason.String()+":"+d.Source.String())
			}, Children: []core.Node{
				trigger,
				popover.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(120), Height: core.Pt(40)}, Children: []core.Node{
					core.Input{TestID: "link", Label: "Link"},
				}}},
			}},
			core.View{TestID: "away", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, OnMouseEnter: func(core.MouseEvent) {},
				Style: core.Style{Margin: core.Edges{Top: 300}}, Children: text("Away")},
		}}
	}, contract.Desktop)
	return h
}

func (h *hovered) shown() bool { return h.app.Exists("id:panel") }

func TestPopoverOpenOnHoverWithDelays(t *testing.T) {
	h := startHovered(t, popover.Trigger{Delay: 200 * time.Millisecond, CloseDelay: 100 * time.Millisecond})
	app := h.app
	app.Hover("id:trigger")
	app.Advance(199 * time.Millisecond)
	if h.shown() {
		t.Fatal("popover opened before its Delay")
	}
	app.Advance(time.Millisecond)
	if !h.shown() {
		t.Fatal("popover did not open after its Delay")
	}
	if app.Find("id:panel").Focused || app.Find("id:link").Focused {
		t.Fatal("opening on hover moved the focus")
	}
	// The pointer crosses to the content, which keeps it open.
	app.Hover("id:panel")
	app.Advance(time.Second)
	if !h.shown() {
		t.Fatal("the pointer on the content closed the popover")
	}
	app.Hover("id:away")
	app.Advance(99 * time.Millisecond)
	if !h.shown() {
		t.Fatal("popover closed before its CloseDelay")
	}
	app.Advance(time.Millisecond)
	if h.shown() {
		t.Fatal("popover did not close after the pointer left")
	}
	want := []string{"open:hover:mouse", "closed:hover:mouse"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestPopoverPressKeepsHoverOpenedPopover(t *testing.T) {
	h := startHovered(t, popover.Trigger{})
	app := h.app
	app.Hover("id:trigger")
	app.Advance(600 * time.Millisecond)
	if !h.shown() {
		t.Fatal("popover did not open after the default delay")
	}
	app.Press("id:trigger")
	if !h.shown() {
		t.Fatal("pressing the trigger closed the popover its hover opened")
	}
	app.Hover("id:away")
	app.Advance(time.Second)
	if !h.shown() {
		t.Fatalf("the pressed popover closed as the pointer left: %v", h.changes)
	}
	// Now the trigger toggles it as usual.
	app.Press("id:trigger")
	if h.shown() {
		t.Fatal("pressing the trigger again did not close the popover")
	}

	// Opened by a press, the popover ignores the pointer.
	app.Press("id:trigger")
	app.Hover("id:trigger")
	app.Hover("id:away")
	app.Advance(time.Second)
	if !h.shown() {
		t.Fatal("leaving closed a popover a press opened")
	}
	app.Key("escape")
	if h.shown() {
		t.Fatal("Escape did not close the popover")
	}
	want := []string{"open:hover:mouse", "closed:triggerPress:touch", "open:triggerPress:touch", "closed:escapeKey:keyboard"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestPopoverHoverNegativeDelayAndShortcutHint(t *testing.T) {
	h := startHovered(t, popover.Trigger{Delay: -1, Shortcut: "mod+shift+s"})
	app := h.app
	app.Hover("id:trigger")
	if !h.shown() {
		t.Fatal("a negative Delay did not open the popover at once")
	}
	app.Hover("id:away")
	app.Advance(300 * time.Millisecond)
	if h.shown() {
		t.Fatal("the popover did not close after the default CloseDelay")
	}
	// The trigger's Shortcut opens it from anywhere on either platform.
	for _, p := range []contract.Platform{contract.PlatformApple, contract.PlatformOther} {
		contract.SetPlatform(app, p)
		app.Focus("id:away")
		app.Key("mod+shift+s")
		if !h.shown() {
			t.Fatalf("platform %d: the Shortcut did not open the popover", p)
		}
		app.Key("mod+shift+s")
		if h.shown() {
			t.Fatalf("platform %d: the Shortcut did not close the popover", p)
		}
	}
}

// parts renders a popover with a Title, a Description, an Arrow and two
// Close parts, Apply waiting on a save the test finishes.
type parts struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	ctl     *popover.Controller
	done    []func(error)
	results []popover.Result
}

func startParts(t *testing.T) *parts {
	h := &parts{ctl: popover.NewController()}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			popover.Root{Label: "Rename", Controller: h.ctl, Children: []core.Node{
				popover.Trigger{View: core.View{TestID: "trigger", Children: text("Rename")}},
				popover.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(160)}, Children: []core.Node{
					popover.Arrow{View: core.View{TestID: "arrow", Style: core.Style{Width: core.Pt(10), Height: core.Pt(5)}}},
					popover.Title{View: core.View{TestID: "title", Children: text("Rename file")}},
					popover.Description{View: core.View{TestID: "desc", Children: text("Names must be unique.")}},
					popover.Close{View: core.View{TestID: "apply", Children: text("Apply")}, ReturnValue: "applied",
						OnAction: func(d *primitive.Details, done func(error)) { h.done = append(h.done, done) }},
					popover.Close{View: core.View{TestID: "cancel", Children: text("Cancel")}, ReturnValue: "canceled"},
				}}},
			}},
		}}
	}, contract.Desktop)
	return h
}

func (h *parts) open(t *testing.T) {
	t.Helper()
	h.app.Post(func() {
		if err := h.ctl.Open(nil, func(r popover.Result) { h.results = append(h.results, r) }); err != nil {
			t.Errorf("Open: %v", err)
		}
	})
	h.app.Settle()
}

func (h *parts) finish(err error) {
	h.app.Post(func() { h.done[len(h.done)-1](err) })
	h.app.Settle()
}

func TestPopoverTitleDescriptionAndCloseParts(t *testing.T) {
	h := startParts(t)
	app := h.app
	h.open(t)
	panel := app.Find("id:panel")
	if panel.Props.Role != core.RoleDialog || panel.Props.Label != "Rename file" {
		t.Fatalf("panel role=%v label=%q, want a dialog named by its Title", panel.Props.Role, panel.Props.Label)
	}
	if app.Find("id:title").Props.Role != core.RoleHeader {
		t.Fatal("the Title is not a heading")
	}
	if !app.Exists("id:desc") || !app.Exists("id:arrow") {
		t.Fatal("the Description or the Arrow did not show")
	}

	// Each Close part returns its own value.
	app.Press("id:cancel")
	if h.ctl.IsOpen() || len(h.results) != 1 || h.results[0].ReturnValue != "canceled" || h.results[0].Reason != behavior.ReasonClosePress {
		t.Fatalf("Cancel: results = %+v", h.results)
	}

	// Apply waits for its action and closes only once it succeeds.
	h.open(t)
	app.Press("id:apply")
	if !h.ctl.IsOpen() || !app.Find("id:apply").Props.Busy {
		t.Fatal("Apply closed the popover before its action finished")
	}
	h.finish(errors.New("name taken"))
	if !h.ctl.IsOpen() {
		t.Fatal("a failed Apply closed the popover")
	}
	var st map[string]any
	app.Post(func() {
		for _, c := range h.bridge.Snapshot() {
			if c.Component == "popover" {
				st = c.State
			}
		}
	})
	app.Settle()
	if st["error"] != "name taken" {
		t.Fatalf("popover state = %v", st)
	}
	app.Press("id:apply")
	h.finish(nil)
	if h.ctl.IsOpen() || len(h.results) != 2 || h.results[1].ReturnValue != "applied" {
		t.Fatalf("Apply: results = %+v", h.results)
	}
}

func TestPopoverPartsPatternAndAgentReady(t *testing.T) {
	h := startParts(t)
	contract.CheckPattern(t, h.app, contract.PatternPopover, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	h.open(t)
	contract.CheckRTL(t, h.app, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	h.app.Key("escape")
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Rename"},
		HiddenLabels:   []string{"Apply", "Cancel"},
		Components: []contract.ComponentCheck{{
			Ref: "Rename", Kind: "popover", State: map[string]any{"open": false},
			Actions: []string{"close", "open", "setOpen", "toggle"},
		}},
	})
}
