package tabs_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/tabs"
)

var desktopEnv = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

func tab(value, label string, disabled bool) core.Node {
	v := core.View{TestID: "t-" + value, Label: label, Children: []core.Node{core.Text{Content: label}}}
	if disabled {
		v.Disabled = func() bool { return true }
	}
	return tabs.Tab{Value: value, View: v}
}

func panel(value string, lazy bool, children ...core.Node) core.Node {
	return tabs.Panel{Value: value, Lazy: lazy, View: core.View{TestID: "p-" + value, Children: children}}
}

func TestTabsPatternRTLAndAgent(t *testing.T) {
	var (
		bridge *agent.Bridge
		twoFA  *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		twoFA = core.NewSignal(cx, false)
		return tabs.Root{
			DefaultValue: "general",
			View: core.View{TestID: "root", Label: "Settings", Children: []core.Node{
				tabs.List{View: core.View{TestID: "list", Children: []core.Node{
					tab("general", "General", false),
					tab("billing", "Billing", true),
					tab("security", "Security", false),
				}}},
				panel("general", false, nsgoui.Button{Label: "Rename", Text: "Rename", OnPress: func() {}}),
				panel("billing", false),
				panel("security", false, nsgoui.Switch{TestID: "2fa", Label: "Two-factor auth", Checked: twoFA.Get, OnChange: twoFA.Set}),
			}},
		}
	}, desktopEnv)

	if r := app.Find("id:list").Props.Role; r != core.RoleTabList {
		t.Fatalf("list role = %v", r)
	}
	if !app.Find("id:t-general").Props.Selected || app.Find("id:t-security").Props.Selected {
		t.Fatal("default tab not selected")
	}
	if !app.FindMounted("id:p-security").Props.ElementsHidden || app.Exists("id:p-security") || !app.Exists("id:p-general") {
		t.Fatal("inactive panel must stay mounted but hidden, the active one shown")
	}

	opts := contract.PatternOptions{
		Items:    []string{"id:t-general", "id:t-billing", "id:t-security"},
		Disabled: []string{"id:t-billing"},
	}
	contract.CheckPattern(t, app, contract.PatternTabs, opts)
	contract.CheckRTL(t, app, opts)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Settings", "Rename"},
		HiddenLabels:   []string{"Two-factor auth"},
	})

	app.Post(func() {
		var tc agent.Component
		for _, c := range bridge.Snapshot() {
			if c.Component == "tabs" {
				tc = c
			}
		}
		if tc.State["value"] != "general" || len(tc.Items) != 3 || !tc.Items[1].Disabled || tc.Items[2].Label != "Security" {
			t.Fatalf("tabs component = %+v", tc)
		}

		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Two-factor auth", Action: "setChecked", Args: []any{true}}})
		if !res.OK || !twoFA.GetUntracked() {
			t.Fatalf("act inside inactive panel: %+v", res)
		}
		if len(res.Changes) == 0 || res.Changes[0].Component != "tabs" || res.Changes[0].After != "security" || res.Changes[0].Source != "agent" {
			t.Fatalf("reveal change = %+v", res.Changes)
		}

		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Settings", Action: "setValue", Args: []any{"billing"}}})
		if res.OK {
			t.Fatal("disabled tab selected by agent")
		}
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Settings", Action: "select", Args: []any{"General"}}})
		if !res.OK {
			t.Fatalf("select by label: %+v", res)
		}
	})
	app.Settle()
	if !app.Find("id:t-general").Props.Selected || app.Exists("id:p-security") {
		t.Fatal("agent setValue did not switch panels")
	}
}

func TestTabsControlledCancelAndManual(t *testing.T) {
	var (
		value   *core.Signal[string]
		veto    bool
		details []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignal(cx, "a")
		return tabs.Root{
			Value:  value.Get,
			Manual: true,
			OnValueChange: func(next string, d *primitive.Details) {
				details = append(details, next+":"+d.Reason.String()+":"+d.Source.String())
				if veto {
					d.Cancel()
					return
				}
				value.Set(next)
			},
			View: core.View{Label: "Views", Children: []core.Node{
				tabs.List{View: core.View{Children: []core.Node{tab("a", "A", false), tab("b", "B", false), tab("c", "C", false)}}},
				panel("a", true, core.Text{Content: "A body"}),
				panel("b", true, core.Text{Content: "B body"}),
			}},
		}
	}, desktopEnv)

	mounted := func(sel string) bool { return len(app.QueryMounted(sel)) > 0 }
	if !mounted("id:p-a") || mounted("id:p-b") {
		t.Fatal("lazy panels should mount only while active")
	}
	app.Focus("id:t-a")
	app.Key("right")
	if !app.Find("id:t-b").Focused || value.GetUntracked() != "a" {
		t.Fatal("manual activation must move focus without selecting")
	}
	app.Press("id:t-b")
	if value.GetUntracked() != "b" || !mounted("id:p-b") || mounted("id:p-a") {
		t.Fatalf("press did not select b: %q", value.GetUntracked())
	}
	veto = true
	app.Press("id:t-c")
	if value.GetUntracked() != "b" || app.Find("id:t-c").Props.Selected {
		t.Fatal("canceled change applied")
	}
	veto = false
	app.Post(func() { value.Set("c") })
	app.Settle()
	if !app.Find("id:t-c").Props.Selected {
		t.Fatal("controlled value not reflected")
	}
	want := []string{"b:select:user", "c:select:user"}
	if !slices.Equal(details, want) {
		t.Fatalf("details = %v, want %v", details, want)
	}
}

func TestTabsVerticalAutomaticAndDisabledRoot(t *testing.T) {
	var (
		disabled *core.Signal[bool]
		reasons  []behavior.Reason
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		return tabs.Root{
			DefaultValue:  "a",
			Orientation:   primitive.Vertical,
			OnValueChange: func(_ string, d *primitive.Details) { reasons = append(reasons, d.Reason) },
			View: core.View{Label: "Side", Disabled: disabled.Get, Children: []core.Node{
				tabs.List{View: core.View{Children: []core.Node{tab("a", "A", false), tab("b", "B", false)}}},
			}},
		}
	}, desktopEnv)

	app.Focus("id:t-a")
	app.Key("right")
	if !app.Find("id:t-a").Focused {
		t.Fatal("vertical tabs must ignore Right")
	}
	app.Key("down")
	if !app.Find("id:t-b").Focused || !app.Find("id:t-b").Props.Selected {
		t.Fatal("Down should focus and select the next tab")
	}
	if !slices.Equal(reasons, []behavior.Reason{behavior.ReasonFocus}) {
		t.Fatalf("reasons = %v", reasons)
	}
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if app.Enabled("id:t-a") || app.Enabled("id:t-b") {
		t.Fatal("disabled root must disable its tabs")
	}
}

func TestTabsNestedReveal(t *testing.T) {
	var (
		bridge *agent.Bridge
		on     *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		on = core.NewSignal(cx, false)
		inner := tabs.Root{DefaultValue: "x", View: core.View{Label: "Inner", Children: []core.Node{
			tabs.List{View: core.View{Children: []core.Node{tab("x", "X", false), tab("y", "Y", false)}}},
			panel("x", false),
			panel("y", false, nsgoui.Switch{Label: "Deep switch", Checked: on.Get, OnChange: on.Set}),
		}}}
		return tabs.Root{DefaultValue: "a", View: core.View{Label: "Outer", Children: []core.Node{
			tabs.List{View: core.View{Children: []core.Node{tab("a", "A", false), tab("b", "B", false)}}},
			panel("a", false),
			panel("b", false, inner),
		}}}
	}, desktopEnv)

	app.Post(func() {
		for _, c := range bridge.Snapshot() {
			if c.Label == "Inner" || c.Label == "Deep switch" {
				t.Fatalf("%q inside an inactive panel is in the snapshot", c.Label)
			}
		}
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Deep switch", Action: "setChecked", Args: []any{true}}})
		if !res.OK || !on.GetUntracked() {
			t.Fatalf("nested reveal: %+v", res)
		}
	})
	app.Settle()
	if !app.Find("id:t-b").Props.Selected || !app.Find("id:t-y").Props.Selected || !app.Exists("id:p-y") {
		t.Fatal("both outer and inner tabs should switch to the target's panels")
	}
}
