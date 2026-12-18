package tooltip_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tooltip"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTooltipLabelTypeNamesIconTrigger(t *testing.T) {
	h := start(t, func(h *harness) core.Node {
		return tooltip.Root{Label: "Bold", Type: tooltip.TypeLabel, Shortcut: "mod+b", OnOpenChange: h.record, Children: []core.Node{
			tooltip.Trigger{View: core.View{TestID: "bold", Children: []core.Node{
				nsgoui.Button{TestID: "icon", OnPress: func() {}},
			}}},
			tooltip.Content{View: core.View{TestID: "bold-tip", Children: []core.Node{
				core.Text{Content: "Bold"},
				tooltip.Shortcut{View: core.View{TestID: "keys"}},
			}}},
		}}
	})
	app := h.app
	trigger := app.Find("id:bold")
	if trigger.Props.Label != "Bold" || trigger.Props.Description != "⌘B" {
		t.Fatalf("trigger label=%q description=%q, want the text as its name and the shortcut as its description", trigger.Props.Label, trigger.Props.Description)
	}
	app.Post(func() {
		snap := h.bridge.Snapshot()
		if len(snap) != 1 || snap[0].Label != "Bold" || snap[0].Description != "⌘B" {
			t.Fatalf("snapshot = %+v, want the button named by its tooltip", snap)
		}
	})
	app.Settle()

	app.Focus("id:bold")
	if !h.shown("bold-tip") {
		t.Fatal("focus did not open the tooltip")
	}
	keys := app.Find("id:keys")
	if !keys.Props.ElementsHidden || !slices.Contains(app.Texts(), "⌘B") {
		t.Fatalf("Shortcut part: hidden=%v texts=%q", keys.Props.ElementsHidden, app.Texts())
	}
	contract.SetPlatform(app, contract.PlatformOther)
	if !slices.Contains(app.Texts(), "Ctrl+B") || app.Find("id:bold").Props.Description != "Ctrl+B" {
		t.Fatalf("other platforms: texts=%q description=%q", app.Texts(), app.Find("id:bold").Props.Description)
	}
}

func TestTooltipDescriptionTypeReadsShortcut(t *testing.T) {
	h := start(t, func(h *harness) core.Node {
		return tooltip.Root{Label: "Bold", Shortcut: "mod+b", Children: []core.Node{
			tooltip.Trigger{View: core.View{TestID: "bold", Children: []core.Node{
				nsgoui.Button{Label: "B", Text: "B", OnPress: func() {}},
			}}},
			tooltip.Content{View: core.View{TestID: "bold-tip", Children: text("Bold")}},
		}}
	})
	if got := h.app.Find("id:bold").Props.Description; got != "Bold (⌘B)" {
		t.Fatalf("trigger description = %q", got)
	}
	h.app.Post(func() {
		snap := h.bridge.Snapshot()
		if len(snap) != 1 || snap[0].Label != "B" || snap[0].Description != "Bold (⌘B)" {
			t.Fatalf("snapshot = %+v", snap)
		}
	})
	h.app.Settle()
}

// touchTip renders a tooltip on a phone, where nothing hovers.
func touchTip(t *testing.T, root tooltip.Root) (*nsgotest.App, *[]string) {
	var changes []string
	root.Label = "Sync status"
	root.OnOpenChange = func(open bool, d *primitive.Details) {
		state := "closed"
		if open {
			state = "open"
		}
		changes = append(changes, state+":"+d.Reason.String()+":"+d.Source.String())
	}
	root.Children = []core.Node{
		tooltip.Trigger{View: core.View{TestID: "info", Role: core.RoleButton, Label: "Info", OnPress: func(core.PressEvent) {}, Children: text("i")}},
		tooltip.Content{View: core.View{TestID: "tip", Children: text("Synced a minute ago")}},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(300), Height: core.Pt(400), Padding: core.Edges{Top: 80, Left: 40}}, Children: []core.Node{
			root,
			core.View{TestID: "away", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Style: core.Style{Margin: core.Edges{Top: 200}}, Children: text("Away")},
		}}
	}, nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}))
	return app, &changes
}

func TestToggleableTooltipOpensOnTap(t *testing.T) {
	app, changes := touchTip(t, tooltip.Root{Toggleable: true})
	app.Press("id:info")
	if !app.Exists("id:tip") {
		t.Fatalf("a tap did not open the toggleable tooltip: %v", *changes)
	}
	app.Advance(time.Second)
	if !app.Exists("id:tip") {
		t.Fatal("the tapped tooltip closed by itself")
	}
	app.Press("id:info")
	if app.Exists("id:tip") {
		t.Fatal("a second tap did not close the tooltip")
	}
	app.Press("id:info")
	app.PressAt("id:away", core.Point{X: 2, Y: 2})
	if app.Exists("id:tip") {
		t.Fatal("a tap outside did not close the tooltip")
	}
	want := []string{"open:triggerPress:touch", "closed:triggerPress:touch", "open:triggerPress:touch", "closed:outsidePress:touch"}
	if !slices.Equal(*changes, want) {
		t.Fatalf("changes = %v, want %v", *changes, want)
	}

	// Without Toggleable a tap leaves it closed.
	app, _ = touchTip(t, tooltip.Root{})
	app.Press("id:info")
	if app.Exists("id:tip") {
		t.Fatal("a tap opened a tooltip that is not toggleable")
	}
}

func TestTooltipNoCloseOnPressAndCloseDelay(t *testing.T) {
	h := start(t, func(h *harness) core.Node {
		return tooltip.Root{Label: "Copy", NoCloseOnPress: true, CloseDelay: 50 * time.Millisecond, OpenDelay: -1, OnOpenChange: h.record, Children: []core.Node{
			tooltip.Trigger{View: core.View{TestID: "copy", Children: []core.Node{
				nsgoui.Button{Label: "Copy", Text: "Copy", OnPress: func() {}},
			}}},
			tooltip.Content{View: core.View{TestID: "copy-tip", Children: text("Copy")}},
		}}
	})
	app := h.app
	app.Hover("id:copy")
	if !h.shown("copy-tip") {
		t.Fatal("a negative OpenDelay did not open the tooltip at once")
	}
	app.MouseDown("id:copy >> label:Copy", core.MouseButtonLeft)
	app.MouseUp("id:copy >> label:Copy", core.MouseButtonLeft)
	if !h.shown("copy-tip") {
		t.Fatal("pressing the trigger closed a NoCloseOnPress tooltip")
	}
	app.Hover("id:away")
	app.Advance(49 * time.Millisecond)
	if !h.shown("copy-tip") {
		t.Fatal("the tooltip closed before its CloseDelay")
	}
	app.Advance(time.Millisecond)
	if h.shown("copy-tip") {
		t.Fatal("the tooltip did not close after its CloseDelay")
	}
	want := []string{"open:hover:mouse", "closed:hover:mouse"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestTooltipTriggersSharePayload(t *testing.T) {
	ctl := tooltip.NewController()
	var seen []any
	veto := false
	h := start(t, func(h *harness) core.Node {
		names := map[any]string{"cut": "Cut", "copy": "Copy", "paste": "Paste"}
		trigger := func(id string) core.Node {
			return tooltip.Trigger{Payload: id, View: core.View{TestID: id, Style: core.Style{Width: core.Pt(40)}, Children: []core.Node{
				nsgoui.Button{Label: names[id], Text: names[id], OnPress: func() {}},
			}}}
		}
		return tooltip.Root{Label: "Edit", Controller: ctl, OnOpenChange: h.record,
			OnPayloadChange: func(p any, d *primitive.Details) {
				seen = append(seen, p)
				if veto {
					d.Cancel()
				}
			},
			Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{trigger("cut"), trigger("copy"), trigger("paste")}},
				tooltip.Content{View: core.View{TestID: "tip", Children: []core.Node{
					core.Text{ContentFunc: func() string { return names[ctl.Payload()] }},
				}}},
			}}
	})
	app := h.app
	app.Hover("id:cut")
	app.Advance(600 * time.Millisecond)
	if !h.shown("tip") || ctl.Payload() != "cut" || !slices.Contains(app.Texts(), "Cut") {
		t.Fatalf("cut: shown=%v payload=%v", h.shown("tip"), ctl.Payload())
	}
	tip, cut := app.Find("id:tip").Bounds(), app.Find("id:cut").Bounds()
	// The next trigger moves the open tooltip at once.
	app.Hover("id:copy")
	if !h.shown("tip") || ctl.Payload() != "copy" || !slices.Contains(app.Texts(), "Copy") {
		t.Fatalf("copy: shown=%v payload=%v", h.shown("tip"), ctl.Payload())
	}
	moved, copyAt := app.Find("id:tip").Bounds(), app.Find("id:copy").Bounds()
	center := func(b core.Bounds) core.Points { return b.Origin.X + b.Size.Width/2 }
	if center(moved)-center(tip) != center(copyAt)-center(cut) {
		t.Fatalf("tooltip at %+v did not follow the trigger from %+v to %+v", moved, cut, copyAt)
	}
	// A refused payload keeps the tooltip where it is.
	veto = true
	app.Hover("id:paste")
	if ctl.Payload() != "copy" {
		t.Fatalf("a refused payload changed it to %v", ctl.Payload())
	}
	veto = false
	app.Hover("id:away")
	app.Advance(time.Second)
	if h.shown("tip") {
		t.Fatal("the tooltip stayed after the pointer left")
	}
	if want := []any{"cut", "copy", "paste"}; !slices.Equal(seen, want) {
		t.Fatalf("OnPayloadChange saw %v, want %v", seen, want)
	}
	// Keyboard focus opens it with the focused trigger's payload.
	app.Focus("label:Paste")
	if !h.shown("tip") || ctl.Payload() != "paste" {
		t.Fatalf("focus: shown=%v payload=%v", h.shown("tip"), ctl.Payload())
	}
	want := []string{"open:hover:mouse", "closed:hover:mouse", "open:focus:keyboard"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestTooltipPayloadGroupOpensNextAtOnce(t *testing.T) {
	ctl := tooltip.NewController()
	h := start(t, func(h *harness) core.Node {
		return tooltip.Group{Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
				h.tip("bold"),
				tooltip.Root{Label: "Align", Controller: ctl, Children: []core.Node{
					tooltip.Trigger{Payload: "left", View: core.View{TestID: "left", Children: text("L")}},
					tooltip.Trigger{Payload: "right", View: core.View{TestID: "right", Children: text("R")}},
					tooltip.Content{View: core.View{TestID: "align-tip", Children: text("Align")}},
				}},
			}},
		}}
	})
	app := h.app
	app.Hover("id:bold")
	app.Advance(600 * time.Millisecond)
	app.Hover("id:right")
	if !h.shown("align-tip") || h.shown("bold-tip") || ctl.Payload() != "right" {
		t.Fatalf("warm group: align=%v bold=%v payload=%v", h.shown("align-tip"), h.shown("bold-tip"), ctl.Payload())
	}
	app.Key("escape")
	app.HoverOut()
	app.Advance(time.Second)
	contract.CheckPattern(t, app, contract.PatternTooltip, contract.PatternOptions{Trigger: "id:left", Content: "id:align-tip"})
}
