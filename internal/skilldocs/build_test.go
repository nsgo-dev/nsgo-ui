package skilldocs

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/combobox"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/listbox"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo-ui/pkg/tabs"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

// Settings is a screen built only from shipped components.
func Settings(cx *core.Scope) core.Node {
	name := core.NewSignal(cx, "")
	tab := core.NewSignal(cx, "general")
	plan := core.NewSignal(cx, "free")
	alerts := core.NewSignal(cx, false)
	return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
		agent.Section{Label: "Project", Children: []core.Node{
			field.Root{
				Label:    "Project name",
				Error:    "A project needs a name.",
				Required: func() bool { return true },
				Invalid:  func() bool { return name.Get() == "" },
				View: core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
					field.Label{},
					nsgoui.Input{TestID: "name", Value: name.Get, OnChange: name.Set},
					field.Error{},
				}},
			},
		}},
		tabs.Root{
			Value:         tab.Get,
			OnValueChange: func(v string, _ *primitive.Details) { tab.Set(v) },
			View: core.View{Label: "Settings", Children: []core.Node{
				tabs.List{View: core.View{Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
					tabs.Tab{Value: "general", View: core.View{TestID: "tab-general", Label: "General", Children: text("General")}},
					tabs.Tab{Value: "alerts", View: core.View{TestID: "tab-alerts", Label: "Alerts", Children: text("Alerts")}},
				}}},
				tabs.Panel{Value: "general", View: core.View{Children: []core.Node{
					radiogroup.Root{
						Value:         plan.Get,
						OnValueChange: func(v string, _ *primitive.Details) { plan.Set(v) },
						View: core.View{Label: "Plan", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
							radiogroup.Item{Value: "free", View: core.View{TestID: "plan-free", Label: "Free", Children: text("Free")}},
							radiogroup.Item{Value: "pro", View: core.View{TestID: "plan-pro", Label: "Pro", Children: text("Pro")}},
						}},
					},
				}}},
				tabs.Panel{Value: "alerts", View: core.View{TestID: "panel-alerts", Children: []core.Node{
					nsgoui.Switch{TestID: "email-alerts", Label: "Email alerts", Checked: alerts.Get, OnChange: alerts.Set},
				}}},
			}},
		},
	}}
}

// Pickers shows the overlay and selection components: their Roots take
// Children (overlays) or are generic over the key type (listbox, combobox).
func Pickers(cx *core.Scope) core.Node {
	renameOpen := core.NewSignal(cx, false)
	newName := core.NewSignal(cx, "")
	lastAction := core.NewSignal(cx, "")
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		dialog.Root{
			Label:        "Rename project",
			Open:         renameOpen.Get,
			OnOpenChange: func(open bool, _ *primitive.Details) { renameOpen.Set(open) },
			Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "rename", Children: text("Rename…")}},
				dialog.Backdrop{View: core.View{Style: core.Style{Background: core.RGBA(0x000000, 0.4)}}},
				dialog.Content{View: core.View{TestID: "rename-dialog", Style: core.Style{Width: core.Pt(320), Gap: 8}, Children: []core.Node{
					dialog.Title{View: core.View{Children: text("Rename project")}},
					nsgoui.Input{Label: "New name", Value: newName.Get, OnChange: newName.Set},
					dialog.Close{View: core.View{TestID: "rename-done", Children: text("Done")}},
				}}},
			},
		},
		menu.Root{
			Label:    "Actions",
			OnSelect: func(v string, _ *primitive.Details) { lastAction.Set(v) },
			Children: []core.Node{
				menu.Trigger{View: core.View{TestID: "actions", Children: text("Actions ▾")}},
				menu.Content{Side: behavior.SideBottom, Align: core.AlignStart, View: core.View{TestID: "actions-menu", Children: []core.Node{
					menu.Item{Value: "duplicate", View: core.View{TestID: "duplicate", Label: "Duplicate", Children: text("Duplicate")}},
					menu.Separator{},
					menu.Item{Value: "archive", View: core.View{TestID: "archive", Label: "Archive", Children: text("Archive")}},
				}}},
			},
		},
		listbox.Root[string]{
			DefaultValue: []string{"us"},
			View: core.View{TestID: "region", Label: "Region", Children: []core.Node{
				listbox.Option[string]{Value: "us", View: core.View{TestID: "region-us", Label: "US East", Children: text("US East")}},
				listbox.Option[string]{Value: "eu", View: core.View{TestID: "region-eu", Label: "EU West", Children: text("EU West")}},
			}},
		},
		combobox.Root[string]{
			Items: []combobox.Item[string]{{Value: "go", Label: "Go"}, {Value: "rust", Label: "Rust"}, {Value: "zig", Label: "Zig"}},
			View: core.View{Label: "Language", Children: []core.Node{
				combobox.Input{View: core.Input{TestID: "language", Placeholder: "Search"}},
				combobox.Content{View: core.Overlay{TestID: "language-popup", Placement: core.PlaceBottom, Children: []core.Node{
					combobox.Empty{View: core.View{Children: text("No match")}},
					combobox.List[string]{Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
						it := item()
						return combobox.Option[string]{Value: it.Value, View: core.View{TestID: "language-" + it.Value, Children: text(it.Label)}}
					}},
				}}},
			}},
		},
	}}
}

func TestSettings(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Settings(cx)
	}, contract.Desktop)

	tabsOpts := contract.PatternOptions{Items: []string{"id:tab-general", "id:tab-alerts"}}
	contract.CheckPattern(t, app, contract.PatternTabs, tabsOpts)
	contract.CheckRTL(t, app, tabsOpts)
	app.Press("id:tab-general")
	contract.CheckPattern(t, app, contract.PatternRadioGroup, contract.PatternOptions{Items: []string{"id:plan-free", "id:plan-pro"}})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Project > Project name", "Settings", "Plan"},
		HiddenLabels:   []string{"Email alerts"},
		Components: []contract.ComponentCheck{
			{Ref: "Project name", Kind: "input", State: map[string]any{"required": true, "invalid": true}},
			{Ref: "Settings", Kind: "tabs", Items: []string{"general", "alerts"}},
			{Ref: "Plan", Kind: "radiogroup", Actions: []string{"setValue"}},
		},
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Email alerts", Action: "setChecked", Args: []any{true}},
			Shown: []string{"id:panel-alerts"},
		}},
	})
}

func TestPickers(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Pickers(cx)
	}, contract.Desktop, nsgotest.Size(800, 900))

	contract.CheckPattern(t, app, contract.PatternDialog, contract.PatternOptions{Trigger: "id:rename", Content: "id:rename-dialog"})
	contract.CheckPattern(t, app, contract.PatternMenu, contract.PatternOptions{
		Trigger: "id:actions", Content: "id:actions-menu", Items: []string{"id:duplicate", "id:archive"},
	})
	contract.CheckPattern(t, app, contract.PatternListbox, contract.PatternOptions{
		Selector: "id:region", Items: []string{"id:region-us", "id:region-eu"},
	})
	contract.CheckPattern(t, app, contract.PatternCombobox, contract.PatternOptions{
		Trigger: "id:language", Content: "id:language-popup",
		Items: []string{"id:language-go", "id:language-rust", "id:language-zig"},
	})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Rename project", "Actions", "Region", "Language"},
		HiddenLabels:   []string{"New name"},
		Components: []contract.ComponentCheck{
			{Ref: "Rename project", Kind: "dialog", State: map[string]any{"open": false}},
			{Ref: "Actions", Kind: "menu", Items: []string{"duplicate", "archive"}},
			{Ref: "Region", Kind: "listbox", Actions: []string{"clear", "setValue", "toggle"}},
			{Ref: "Language", Kind: "combobox", Items: []string{"go", "rust", "zig"}},
		},
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "New name", Action: "setValue", Args: []any{"Atlas"}},
			Shown: []string{"id:rename-dialog"},
		}},
	})
}
