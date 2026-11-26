package contract_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/dialog"
	"github.com/oneo-me/nsgo-ui/toolbar"
)

// recorder collects the failures a check reports instead of failing the test.
type recorder struct {
	testing.TB
	errs []string
}

type fatal struct{}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
	panic(fatal{})
}

func (r *recorder) Fatal(args ...any) { r.Fatalf("%s", fmt.Sprint(args...)) }

// failures runs check against a recorder and returns what it reported.
func failures(t *testing.T, check func(testing.TB)) []string {
	r := &recorder{TB: t}
	func() {
		defer func() {
			if v := recover(); v != nil {
				if _, ok := v.(fatal); !ok {
					panic(v)
				}
			}
		}()
		check(r)
	}()
	return r.errs
}

func wantFailure(t *testing.T, errs []string, substr string) {
	t.Helper()
	for _, e := range errs {
		if strings.Contains(e, substr) {
			return
		}
	}
	t.Errorf("expected a failure containing %q, got %q", substr, errs)
}

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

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
							Children: text("General"),
						},
						base.Tab{
							TestID:   "t2",
							Label:    "Disabled",
							Disabled: func() bool { return true },
							Selected: func() bool { return tab.Get() == "two" },
							OnPress:  func(core.PressEvent) { tab.Set("two") },
							Children: text("Disabled"),
						},
						base.Tab{
							TestID:   "t3",
							Label:    "Security",
							Selected: func() bool { return tab.Get() == "three" },
							OnPress:  func(core.PressEvent) { tab.Set("three") },
							Children: text("Security"),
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
				agent.Section{Label: "Danger", Children: []core.Node{
					agent.Confirm{
						Message: "Deletes workspace",
						Children: []core.Node{
							nsgoui.Button{Label: "Delete workspace", Text: "Delete workspace", OnPress: func() {}},
						},
					},
				}},
			},
		}
	}, contract.Desktop)

	opts := contract.PatternOptions{
		Items:    []string{"id:t1", "id:t2", "id:t3"},
		Disabled: []string{"id:t2"},
	}
	contract.CheckPattern(t, app, contract.PatternTabs, opts)
	contract.CheckPattern(t, app, contract.PatternSwitch, contract.PatternOptions{Selector: "id:sw"})
	contract.CheckRTL(t, app, opts)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Two-factor auth", "Password", "Danger > Delete workspace"},
		SecretLabels:   []string{"Password"},
		HiddenLabels:   []string{"Internal debug"},
		ConfirmSteps:   []agent.Step{{Ref: "Delete workspace", Action: "press"}},
		Components: []contract.ComponentCheck{
			{Ref: "Two-factor auth", Kind: "switch", State: map[string]any{"checked": true}},
			{Ref: "Danger > Delete workspace", Kind: "button", Actions: []string{"press"}},
		},
	})
}

func TestCheckRTLMirrorsRowLayout(t *testing.T) {
	item := func(id string) core.Node {
		return toolbar.Item{View: core.View{TestID: id, Label: id, OnPress: func(core.PressEvent) {}, Children: text(id)}}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return toolbar.Root{View: core.View{Label: "Tools", Style: core.Style{Direction: core.Row}, Children: []core.Node{
			item("a"), item("b"), item("c"),
		}}}
	}, contract.Desktop)
	if app.Find("id:a").Frame.Origin.X >= app.Find("id:b").Frame.Origin.X {
		t.Fatal("items should lay out left to right in LTR")
	}
	contract.CheckRTL(t, app, contract.PatternOptions{Items: []string{"id:a", "id:b", "id:c"}})
	if app.Find("id:a").Frame.Origin.X >= app.Find("id:b").Frame.Origin.X {
		t.Fatal("CheckRTL should restore LTR")
	}
}

func TestOverlayPatternAndReveals(t *testing.T) {
	var (
		bridge *agent.Bridge
		saved  int
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			dialog.Root{Label: "Rename", Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "trigger", Children: text("Rename")}},
				dialog.Backdrop{View: core.View{}},
				dialog.Content{View: core.View{TestID: "panel", Children: []core.Node{
					nsgoui.Button{Label: "Save", Text: "Save", OnPress: func() { saved++ }},
				}}},
			}},
			nsgoui.Button{TestID: "page", Label: "Page", Text: "Page", OnPress: func() {}},
		}}
	}, contract.Desktop)

	dialogOpts := contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"}
	contract.CheckPattern(t, app, contract.PatternDialog, dialogOpts)

	// The wrong pattern and wrong shapes are reported.
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternAlertDialog, dialogOpts)
	}), "has role")
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternMenu, contract.PatternOptions{
			Trigger: "id:trigger", Content: "id:panel", Items: []string{"id:page", "id:trigger"},
		})
	}), "did not open")
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckAgentReady(tb, app, bridge, contract.AgentReadyOptions{
			Components: []contract.ComponentCheck{{Ref: "Rename", Kind: "popover"}},
		})
	}), "want one popover component")
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckAgentReady(tb, app, bridge, contract.AgentReadyOptions{
			Components: []contract.ComponentCheck{{Ref: "Rename", Actions: []string{"setOpen"}}},
		})
	}), "actions")
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckAgentReady(tb, app, bridge, contract.AgentReadyOptions{
			Reveals: []contract.RevealCheck{{Step: agent.Step{Ref: "Page", Action: "press"}}},
		})
	}), "already visible")

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Rename", "Page"},
		HiddenLabels:   []string{"Save"},
		Components: []contract.ComponentCheck{{
			Ref: "Rename", Kind: "dialog", State: map[string]any{"open": false},
			Actions: []string{"close", "open", "setOpen", "toggle"},
		}},
		Reveals: []contract.RevealCheck{{Step: agent.Step{Ref: "Save", Action: "press"}, Shown: []string{"id:panel"}}},
	})
	if saved != 1 {
		t.Fatalf("saved = %d after the reveal", saved)
	}
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternDialog, dialogOpts)
	}), "must start closed")
}

func TestV02PatternsReportBrokenComponents(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		env := cx.Env()
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			nsgoui.Button{TestID: "plain", Label: "Plain", Text: "Plain", OnPress: func() {}},
			core.View{TestID: "bar", Role: core.RoleProgressBar, Label: "Upload", Style: core.Style{Height: core.Pt(4)}},
			core.View{TestID: "busy", Role: core.RoleProgressBar, Label: "Sync", Style: core.Style{Height: core.Pt(4)},
				AccessibilityValue: func() core.AccessibilityValue { return core.AccessibilityValue{Max: 100, NoNow: true} }},
			core.Input{TestID: "field", Label: "Amount"},
			// pinned undoes the mirroring, staying on the left in RTL.
			core.View{TestID: "pinned", Label: "Pinned", StyleFunc: func() core.Style {
				left := core.Points(10)
				if env.RTL() {
					left = 340
				}
				return core.Style{Position: core.Absolute, Left: core.Pt(left), Width: core.Pt(50), Height: core.Pt(20)}
			}},
			dialog.Root{Label: "Rename", Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "trigger", Children: text("Rename")}},
				dialog.Content{View: core.View{TestID: "panel", Children: text("Name")}},
			}},
		}}
	}, contract.Desktop)

	cases := []struct {
		name    string
		pattern contract.Pattern
		opts    contract.PatternOptions
		want    string
	}{
		{"button is no toggle", contract.PatternToggleButton, contract.PatternOptions{Selector: "id:plain"}, "left Pressed"},
		{"progress without a range", contract.PatternProgress, contract.PatternOptions{Selector: "id:bar"}, "reports no range"},
		{"meter without a value", contract.PatternMeter, contract.PatternOptions{Selector: "id:busy"}, "must report its value"},
		{"input is no spin button", contract.PatternSpinButton, contract.PatternOptions{Selector: "id:field"}, "has role"},
		{"dialog is no tooltip", contract.PatternTooltip, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"}, "did not show"},
		{"dialog does not swipe", contract.PatternDrawer, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"}, "no swipe closed"},
		{"button is no tree", contract.PatternTree, contract.PatternOptions{Selector: "id:plain", Items: []string{"id:plain", "id:trigger"}}, "has role"},
		{"toast region needs toasts", contract.PatternToastRegion, contract.PatternOptions{Selector: "id:bar"}, "need a shown toast"},
	}
	// The app belongs to this goroutine, so the cases do not run as subtests.
	for _, c := range cases {
		errs := failures(t, func(tb testing.TB) { contract.CheckPattern(tb, app, c.pattern, c.opts) })
		if !slices.ContainsFunc(errs, func(e string) bool { return strings.Contains(e, c.want) }) {
			t.Errorf("%s: expected a failure containing %q, got %q", c.name, c.want, errs)
		}
	}
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckRTL(tb, app, contract.PatternOptions{Content: "id:pinned"})
	}), "in RTL")
	if got := contract.PatternCommand.String(); got != "command" {
		t.Fatalf("PatternCommand = %q", got)
	}
}
