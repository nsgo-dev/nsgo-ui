package contract_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
)

func TestCheckPatternRTLAndAgentReady(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		tab := core.NewSignal(cx, "one")
		on := core.NewSignal(cx, false)
		return core.View{
			Children: []core.Node{
				base.Tabs{
					Label: "Sections",
					Children: []core.Node{
						base.Tab{
							TestID:   "t1",
							Label:    "General",
							Selected: func() bool { return tab.Get() == "one" },
							OnPress:  func(core.PressEvent) { tab.Set("one") },
							Children: []core.Node{core.Text{Content: "General"}},
						},
						base.Tab{
							TestID:   "t2",
							Label:    "Disabled",
							Disabled: func() bool { return true },
							Selected: func() bool { return tab.Get() == "two" },
							OnPress:  func(core.PressEvent) { tab.Set("two") },
							Children: []core.Node{core.Text{Content: "Disabled"}},
						},
						base.Tab{
							TestID:   "t3",
							Label:    "Security",
							Selected: func() bool { return tab.Get() == "three" },
							OnPress:  func(core.PressEvent) { tab.Set("three") },
							Children: []core.Node{core.Text{Content: "Security"}},
						},
					},
				},
				nsgoui.Switch{
					TestID:   "sw",
					Label:    "Two-factor auth",
					Checked:  on.Get,
					OnChange: on.Set,
				},
				nsgoui.Input{
					Label:  "Password",
					Masked: true,
				},
				agent.Hidden{
					Children: []core.Node{
						nsgoui.Button{Label: "Internal debug", Text: "Internal debug", OnPress: func() {}},
					},
				},
				agent.Confirm{
					Message: "Deletes workspace",
					Children: []core.Node{
						nsgoui.Button{Label: "Delete workspace", Text: "Delete workspace", OnPress: func() {}},
					},
				},
			},
		}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))

	opts := contract.PatternOptions{
		Items:    []string{"id:t1", "id:t2", "id:t3"},
		Disabled: []string{"id:t2"},
	}
	contract.CheckPattern(t, app, contract.PatternTabs, opts)
	contract.CheckPattern(t, app, contract.PatternSwitch, contract.PatternOptions{Selector: "id:sw"})
	contract.CheckRTL(t, app, opts)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Two-factor auth", "Password", "Delete workspace"},
		SecretLabels:   []string{"Password"},
		HiddenLabels:   []string{"Internal debug"},
		ConfirmSteps:   []agent.Step{{Ref: "Delete workspace", Action: "press"}},
	})
}
