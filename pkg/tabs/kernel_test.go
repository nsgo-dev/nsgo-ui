package tabs_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tabs"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type tabsHarness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	changes []string
	commits []string
	ctl     *primitive.StateController[string]
}

func startTabs(t *testing.T, root tabs.Root) *tabsHarness {
	t.Helper()
	h := &tabsHarness{ctl: primitive.NewStateController[string]()}
	root.DefaultValue = "general"
	root.Controller = h.ctl
	root.OnValueChange = func(v string, d *primitive.Details) {
		h.changes = append(h.changes, v+":"+d.Reason.String()+":"+d.Source.String())
	}
	root.OnValueCommit = func(v string, d *primitive.Details) { h.commits = append(h.commits, v) }
	root.View = core.View{TestID: "root", Label: "Settings", Children: []core.Node{
		tabs.List{View: core.View{TestID: "list", Children: []core.Node{
			tab("general", "General", false),
			tab("billing", "Billing", true),
			tab("security", "Security", false),
		}}},
		panel("general", false),
		panel("billing", false),
		panel("security", false),
	}}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return root
	}, contract.Desktop)
	return h
}

func TestTabsReportSourcesAndCommit(t *testing.T) {
	h := startTabs(t, tabs.Root{})
	app := h.app
	if h.ctl.Value() != "general" {
		t.Fatalf("controller value = %q", h.ctl.Value())
	}
	app.MouseDown("id:t-security", core.MouseButtonLeft)
	app.Press("id:t-security")
	app.MouseUp("id:t-security", core.MouseButtonLeft)
	app.Touch("id:t-general", core.Point{X: 2, Y: 2}).Lift()
	app.AccessibilityAction("id:t-security", core.ActionActivate)
	app.Post(func() {
		if err := h.ctl.SetValue("general"); err != nil || h.ctl.Value() != "general" {
			t.Errorf("SetValue: %v %q", err, h.ctl.Value())
		}
		h.bridge.Act(context.Background(), []agent.Step{{Ref: "Settings", Action: "setValue", Args: []any{"Security"}}})
	})
	app.Settle()
	for _, want := range []string{"security:itemPress:mouse", "general:itemPress:touch", "security:itemPress:virtual",
		"general:imperative:programmatic", "security:imperative:agent"} {
		if !slices.Contains(h.changes, want) {
			t.Errorf("changes %v lack %q", h.changes, want)
		}
	}
	if len(h.commits) == 0 || h.commits[len(h.commits)-1] != "security" {
		t.Fatalf("commits = %v", h.commits)
	}
}

func TestTabsKeyboardSourceAndReadOnly(t *testing.T) {
	readOnly := false
	h := startTabs(t, tabs.Root{ReadOnly: func() bool { return readOnly }})
	app := h.app
	app.Focus("id:t-general")
	app.Key("right") // skips the disabled Billing
	if want := []string{"security:listNavigation:keyboard"}; !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
	readOnly = true
	app.Key("left")
	if !app.Find("id:t-general").Focused {
		t.Fatal("arrows still move the focus while read-only")
	}
	app.Press("id:t-general")
	if !app.Find("id:t-security").Props.Selected || len(h.changes) != 1 {
		t.Fatalf("a read-only tabs changed: %v", h.changes)
	}
	app.Post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Settings", Action: "setValue", Args: []any{"general"}}}); res.OK {
			t.Error("an agent changed read-only tabs")
		}
	})
	app.Settle()
}

func TestTabsFocusableWhenDisabled(t *testing.T) {
	h := startTabs(t, tabs.Root{FocusableWhenDisabled: true})
	app := h.app
	app.Focus("id:t-general")
	app.Key("shift+tab")
	if app.Find("id:root").Focused || app.Find("id:list").Focused {
		t.Fatal("the containers of focusable disabled tabs are no Tab stops")
	}
	app.Focus("id:t-general")
	app.Key("right")
	if !app.Find("id:t-billing").Focused || app.Find("id:t-billing").Props.Selected {
		t.Fatal("the arrows reach a disabled tab without selecting it")
	}
	app.Key("enter")
	app.Key("right")
	if !app.Find("id:t-security").Props.Selected {
		t.Fatal("navigation goes on past the disabled tab")
	}
	app.Press("id:t-billing")
	if !app.Find("id:t-security").Props.Selected || slices.ContainsFunc(h.changes, func(c string) bool { return c[:7] == "billing" }) {
		t.Fatalf("a disabled tab was selected: %v", h.changes)
	}
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{})
}
