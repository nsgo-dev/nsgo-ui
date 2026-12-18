package skilldocs

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/alertdialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// NewBridge installs the bridge; call it before returning any child so
// every control below registers itself. approve asks a person about actions
// inside agent.Confirm.
func NewBridge(cx *core.Scope, approve func(agent.Action) bool) *agent.Bridge {
	bridge := agent.New(cx, agent.Options{
		Allow: func(ctx context.Context, a agent.Action) (bool, error) {
			return a.Confirm == "" || approve(a), nil
		},
	})
	if err := bridge.RegisterMCP(cx); err != nil { // ui_snapshot, ui_query, ui_act for `nsgo mcp`
		log.Print(err)
	}
	bridge.Observe(func(c agent.Change) { log.Printf("[%s] %s %q.%s", c.Source, c.Component, c.Label, c.Key) })
	return bridge
}

// App is the root component.
func App(cx *core.Scope) core.Node {
	NewBridge(cx, func(agent.Action) bool { return false })
	return Account(cx)
}

// Account marks what agents may read, write and do.
func Account(cx *core.Scope) core.Node {
	email := core.NewSignal(cx, "ada@example.com")
	editedBy := core.NewSignal(cx, "")
	token := core.NewSignal(cx, "")
	deleted := core.NewSignal(cx, false)
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		agent.Section{Label: "Profile", Children: []core.Node{
			nsgoui.Input{Label: "Email", Value: email.Get, OnChange: func(v string) {
				editedBy.Set(agent.Source(cx).String()) // "user", "agent" or "programmatic"
				email.Set(v)
			}},
		}},
		agent.Secret{Children: []core.Node{ // agents write it, never read it
			nsgoui.Input{Label: "API token", Value: token.Get, OnChange: token.Set},
		}},
		agent.Hidden{Children: []core.Node{ // agents never see it
			nsgoui.Button{Label: "Copy recovery code", Text: "Copy", OnPress: func() {}},
		}},
		agent.Confirm{Message: "Deletes the account", Children: []core.Node{
			alertdialog.Root{Label: "Delete account", Children: []core.Node{
				alertdialog.Trigger{View: core.View{TestID: "delete", Children: text("Delete…")}},
				alertdialog.Backdrop{},
				alertdialog.Content{View: core.View{TestID: "delete-dialog", Children: []core.Node{
					alertdialog.Title{View: core.View{Children: text("Delete account?")}},
					alertdialog.Cancel{View: core.View{Children: text("Keep")}},
					alertdialog.Action{View: core.View{OnPress: func(core.PressEvent) { deleted.Set(true) }, Children: text("Delete")}},
				}}},
			}},
		}},
		core.Text{TestID: "edited-by", ContentFunc: editedBy.Get},
	}}
}

func TestAccountAgentReady(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Account(cx)
	}, contract.Desktop)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Profile > Email", "API token", "Delete account"},
		SecretLabels:   []string{"API token"},
		HiddenLabels:   []string{"Copy recovery code"},
		ConfirmSteps:   []agent.Step{{Ref: "Delete account", Action: "confirm"}},
	})

	var res agent.ActResult
	app.Post(func() { // Act runs on the app's graph goroutine
		res = bridge.Act(context.Background(), []agent.Step{
			{Ref: "Profile > Email", Action: "setValue", Args: []any{"grace@example.com"}},
			{Ref: "Profile > Email", Action: "expect", Args: []any{"grace@example.com"}},
			{Ref: "API token", Action: "setValue", Args: []any{"tok-123"}},
		})
	})
	app.Settle()
	if !res.OK || len(res.Changes) != 2 || res.Changes[1].After != nil {
		t.Fatalf("act: %+v", res)
	}
	if got := app.Find("id:edited-by").Text; got != "agent" {
		t.Fatalf("edited by %q", got)
	}
}

func TestBridgeTools(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = NewBridge(cx, func(a agent.Action) bool { return a.Label == "Delete account" })
		return Account(cx)
	}, contract.Desktop)

	var (
		names []string
		out   []byte
		err   error
	)
	app.Post(func() {
		for _, def := range bridge.Tools() { // JSON Schema for LLM function calling
			names = append(names, def.Name)
		}
		var res any
		res, err = bridge.CallTool(context.Background(), "ui_act",
			json.RawMessage(`{"steps":[{"ref":"Delete account","action":"open"}]}`))
		out, _ = json.Marshal(res)
	})
	app.Settle()
	if strings.Join(names, ",") != "ui_snapshot,ui_query,ui_act" || err != nil {
		t.Fatalf("tools %v, err %v", names, err)
	}
	if !strings.Contains(string(out), `"ok":true`) || !app.Exists("id:delete-dialog") {
		t.Fatalf("the approved open should run: %s", out)
	}
}

func TestAppMounts(t *testing.T) {
	app := nsgotest.Start(t, App, contract.Desktop)
	app.Press("id:delete")
	if !app.Exists("id:delete-dialog") {
		t.Fatal("App should mount a working Account screen")
	}
}
