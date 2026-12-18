package skilldocs

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/command"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/drawer"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/otpinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/toast"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo-ui/pkg/tooltip"
	"github.com/nsgo-dev/nsgo-ui/pkg/tree"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Inputs shows the number, one-time code and token inputs.
func Inputs(cx *core.Scope) core.Node {
	replicas := core.NewSignal(cx, 2.0)
	verified := core.NewSignal(cx, false)
	var slots []core.Node
	for i := range 6 {
		slots = append(slots, otpinput.Slot{Index: i, View: core.Input{TestID: fmt.Sprint("code-", i), Style: core.Style{Width: core.Pt(32)}}})
	}
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		numberinput.Root{
			Min: 1, Max: 10, Step: 1,
			Value:         replicas.Get,
			OnValueChange: func(v float64, _ *primitive.Details) { replicas.Set(v) },
			View: core.View{Label: "Replicas", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
				numberinput.Decrement{View: core.View{TestID: "fewer", Label: "Fewer replicas", Children: text("−")}},
				numberinput.Input{View: core.Input{TestID: "replicas"}},
				numberinput.Increment{View: core.View{TestID: "more", Label: "More replicas", Children: text("+")}},
			}},
		},
		otpinput.Root{
			Length:     6,
			OnComplete: func(string) { verified.Set(true) },
			View:       core.View{Label: "Verification code", Style: core.Style{Direction: core.Row, Gap: 4}, Children: slots},
		},
		tokeninput.Root{
			DefaultValue: []string{"example.com"},
			View: core.View{Label: "Domains", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 4}, Children: []core.Node{
				tokeninput.List{View: core.View{TestID: "domains"}, Row: func(cx *core.Scope, token func() string) core.Node {
					return tokeninput.Token{View: core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
						core.Text{ContentFunc: token},
						tokeninput.Remove{View: core.View{LabelFunc: func() string { return "Remove " + token() }, Children: text("×")}},
					}}}
				}},
				tokeninput.Input{View: core.Input{TestID: "domain", Placeholder: "Add a domain"}},
			}},
		},
	}}
}

func TestInputs(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Inputs(cx)
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternSpinButton, contract.PatternOptions{Selector: "id:replicas", Next: "id:more", Previous: "id:fewer"})
	slots := []string{"id:code-0", "id:code-1", "id:code-2", "id:code-3", "id:code-4", "id:code-5"}
	contract.CheckPattern(t, app, contract.PatternOTP, contract.PatternOptions{Items: slots})
	contract.CheckRTL(t, app, contract.PatternOptions{Items: slots})
	contract.CheckPattern(t, app, contract.PatternTokenInput, contract.PatternOptions{Trigger: "id:domain", Content: "id:domains", Text: "docs.example.com"})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		SecretLabels: []string{"Verification code"},
		Components: []contract.ComponentCheck{
			{Ref: "Replicas", Kind: "numberinput", State: map[string]any{"min": 1, "max": 10}},
			{Ref: "Verification code", Kind: "otpinput", State: map[string]any{"complete": true}},
			{Ref: "Domains", Kind: "tokeninput", State: map[string]any{"value": []string{"example.com"}}},
		},
	})
}

// Feedback shows a tooltip, a drawer and a toast with an action.
func Feedback(cx *core.Scope) core.Node {
	toasts := toast.NewManager(cx)
	undone := core.NewSignal(cx, false)
	return core.View{Style: core.Style{Gap: 12, Width: core.Pt(390), Height: core.Pt(600)}, Children: []core.Node{
		tooltip.Root{Label: "Copies the deploy URL", Children: []core.Node{
			tooltip.Trigger{View: core.View{Children: []core.Node{
				nsgoui.Button{TestID: "copy", Label: "Copy URL", Text: "Copy URL", OnPress: func() {}},
			}}},
			tooltip.Content{Side: behavior.SideTop, SideOffset: 4, View: core.View{TestID: "copy-tip", Children: text("Copies the deploy URL")}},
		}},
		drawer.Root{Label: "Environment", Children: []core.Node{
			drawer.Trigger{View: core.View{TestID: "environment", Children: text("Environment")}},
			drawer.Backdrop{View: core.View{Style: core.Style{Background: core.RGBA(0x000000, 0.4)}}},
			drawer.Content{Side: drawer.SideEnd, View: core.View{TestID: "environment-panel", Style: core.Style{Width: core.Pt(280)}, Children: []core.Node{
				drawer.Title{View: core.View{Children: text("Environment")}},
				drawer.Close{View: core.View{Children: text("Done")}},
			}}},
		}},
		nsgoui.Button{TestID: "deploy", Label: "Deploy", Text: "Deploy", OnPress: func() {
			toasts.Add(toast.Message{Title: "Deployed", Action: &toast.MessageAction{Label: "Undo", OnPress: func() { undone.Set(true) }}})
		}},
		toast.Toaster{Manager: toasts, View: core.View{TestID: "toasts"}},
	}}
}

func TestFeedback(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Feedback(cx)
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternTooltip, contract.PatternOptions{Trigger: "id:copy", Content: "id:copy-tip"})
	panel := contract.PatternOptions{Trigger: "id:environment", Content: "id:environment-panel"}
	contract.CheckPattern(t, app, contract.PatternDrawer, panel)
	app.Press("id:environment")
	contract.CheckRTL(t, app, panel)
	app.Key("escape")
	app.Press("id:deploy")
	contract.CheckPattern(t, app, contract.PatternToastRegion, contract.PatternOptions{Selector: "id:toasts", Items: []string{"label:Deployed"}})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Environment", Kind: "drawer", State: map[string]any{"open": false}},
			{Ref: "Notifications", Kind: "toaster", State: map[string]any{"count": 1}},
		},
	})
	var res agent.ActResult
	app.Post(func() {
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Notifications", Action: "act", Args: []any{"Deployed"}}})
	})
	app.Settle()
	if !res.OK || app.Exists("label:Deployed") {
		t.Fatalf("act on the toast: %+v", res)
	}
}

// Workspace shows a Mod+K command palette and a file tree users and agents
// reorder.
func Workspace(cx *core.Scope) core.Node {
	ran := core.NewSignal(cx, "")
	kids := core.NewSignalFunc(cx, map[string][]string{"": {"docs", "src", "README.md"}, "docs": {"guide.md"}},
		func(a, b map[string][]string) bool { return false })
	move := func(m tree.Move[string], _ *primitive.Details) {
		next := map[string][]string{}
		for parent, keys := range kids.GetUntracked() {
			next[parent] = slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return k == m.Key })
		}
		next[m.Parent] = slices.Insert(next[m.Parent], m.Index, m.Key)
		kids.Set(next)
	}
	var item func(key string) core.Node
	item = func(key string) core.Node {
		children := []core.Node{tree.Toggle{View: core.View{Children: text("▸")}}, core.Text{Content: key}}
		if keys := kids.Get()[key]; len(keys) > 0 {
			var nodes []core.Node
			for _, k := range keys {
				nodes = append(nodes, item(k))
			}
			children = append(children, tree.Group{View: core.View{Children: nodes}})
		}
		return tree.Item[string]{Value: key, View: core.View{TestID: "file-" + key, Label: key, Children: children}}
	}
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		command.Dialog{Label: "Command palette", Children: []core.Node{
			dialog.Trigger{View: core.View{TestID: "palette", Children: text("Commands ⌘K")}},
			dialog.Content{View: core.View{TestID: "palette-dialog", Children: []core.Node{
				command.Root{View: core.View{Label: "Commands", Children: []core.Node{
					command.Input{View: core.Input{TestID: "query", Placeholder: "Type a command"}},
					command.List{View: core.View{TestID: "commands", Children: []core.Node{
						command.Empty{View: core.View{Children: text("No results")}},
						command.Group{View: core.View{Label: "Project", Children: []core.Node{
							command.Item{OnSelect: func(v string, _ *primitive.Details) { ran.Set(v) }, View: core.View{TestID: "duplicate", Label: "Duplicate", Children: text("Duplicate")}},
							command.Item{OnSelect: func(v string, _ *primitive.Details) { ran.Set(v) }, View: core.View{TestID: "archive", Label: "Archive", Children: text("Archive")}},
						}}},
					}}},
				}}},
			}}},
		}},
		tree.Root[string]{OnMove: move, View: core.View{TestID: "files", Label: "Files", Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				var nodes []core.Node
				for _, k := range kids.Get()[""] {
					nodes = append(nodes, item(k))
				}
				return core.Group(nodes)
			}),
		}}},
	}}
}

func TestWorkspace(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Workspace(cx)
	}, contract.Desktop)
	app.Press("id:palette")
	contract.CheckPattern(t, app, contract.PatternCommand, contract.PatternOptions{
		Trigger: "id:query", Content: "id:commands", Items: []string{"id:duplicate", "id:archive"},
	})
	app.Key("escape")
	contract.CheckPattern(t, app, contract.PatternTree, contract.PatternOptions{
		Selector: "id:files", Items: []string{"id:file-docs", "id:file-src", "id:file-README.md"}, Reorder: true,
	})
	var res agent.ActResult
	app.Post(func() {
		res = bridge.Act(context.Background(), []agent.Step{
			{Ref: "Commands", Action: "run", Args: []any{"Project > Archive"}},
			{Ref: "Files", Action: "move", Args: []any{"README.md", "docs", "inside"}},
		})
	})
	app.Settle()
	if !res.OK || !app.Exists("id:file-README.md") {
		t.Fatalf("run and move: %+v", res)
	}
}
