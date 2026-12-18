package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo/automation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestAgentSnapshotQueryActAndGuardrails(t *testing.T) {
	var (
		rootScope      *core.Scope
		bridge         *agent.Bridge
		projectName    *core.Signal[string]
		apiSecret      *core.Signal[string]
		billingRenew   *core.Signal[bool]
		alertsRenew    *core.Signal[bool]
		visibility     *core.Signal[string]
		deleted        *core.Signal[bool]
		lastSource     agent.ChangeSource
		approveConfirm bool
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rootScope = cx
		bridge = agent.New(cx, agent.Options{
			Allow: func(_ context.Context, act agent.Action) (bool, error) {
				if act.Confirm != "" {
					return approveConfirm, nil
				}
				return true, nil
			},
		})
		if err := bridge.RegisterMCP(cx); err != nil {
			t.Fatalf("RegisterMCP: %v", err)
		}

		projectName = core.NewSignal(cx, "Starter")
		apiSecret = core.NewSignal(cx, "sk-live-secret")
		billingRenew = core.NewSignal(cx, false)
		alertsRenew = core.NewSignal(cx, false)
		visibility = core.NewSignal(cx, "private")
		deleted = core.NewSignal(cx, false)

		return core.View{
			Children: []core.Node{
				nsgoui.Input{
					Label: "Project name",
					Value: projectName.Get,
					OnChange: func(v string) {
						lastSource = agent.Source(cx)
						projectName.Set(v)
					},
				},
				nsgoui.Input{
					Label:    "API key",
					Masked:   true,
					Value:    apiSecret.Get,
					OnChange: apiSecret.Set,
				},
				agent.Hidden{
					Children: []core.Node{
						nsgoui.Button{Label: "Recovery code", Text: "Recovery code", OnPress: func() {}},
					},
				},
				agent.Section{
					Label: "Billing",
					Children: []core.Node{
						nsgoui.Switch{
							Label:    "Auto renew",
							Checked:  billingRenew.Get,
							OnChange: billingRenew.Set,
						},
					},
				},
				agent.Section{
					Label: "Alerts",
					Children: []core.Node{
						nsgoui.Switch{
							Label:    "Auto renew",
							Checked:  alertsRenew.Get,
							OnChange: alertsRenew.Set,
						},
					},
				},
				nsgoui.Select[string]{
					Label: "Visibility",
					Value: visibility.Get,
					Options: []ui.Option[string]{
						{Value: "private", Label: "Private"},
						{Value: "internal", Label: "Internal"},
						{Value: "public", Label: "Public"},
					},
					OnChange: visibility.Set,
				},
				agent.Confirm{
					Message: "Deletes the project permanently",
					Children: []core.Node{
						nsgoui.Button{
							Label:   "Delete project",
							Text:    "Delete project",
							OnPress: func() { deleted.Set(true) },
						},
					},
				},
			},
		}
	})

	app.Post(func() {
		snap := bridge.Snapshot()
		foundSecret := false
		foundConfirm := false
		for _, c := range snap {
			if c.Label == "Recovery code" {
				t.Fatalf("hidden component leaked into snapshot: %+v", c)
			}
			if c.Label == "API key" {
				foundSecret = true
				if _, leaked := c.State["value"]; leaked {
					t.Fatalf("secret input value leaked in snapshot: %+v", c.State)
				}
				if c.State["secret"] != true {
					t.Fatalf("expected secret=true in snapshot state: %+v", c.State)
				}
			}
			if c.Label == "Delete project" {
				foundConfirm = true
				if c.Confirm != "Deletes the project permanently" {
					t.Fatalf("expected confirm text, got %q", c.Confirm)
				}
			}
		}
		if !foundSecret || !foundConfirm {
			t.Fatalf("snapshot missing expected entries: secret=%v confirm=%v", foundSecret, foundConfirm)
		}

		q := bridge.Query(agent.QueryParams{Within: "Visibility", Text: "int"})
		if len(q.Items) != 1 || q.Items[0].Value != "internal" {
			t.Fatalf("Query within Visibility = %+v, want [internal]", q.Items)
		}

		amb := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Auto renew", Action: "setChecked", Args: []any{true}},
		})
		if amb.OK || amb.Error == nil || amb.Error.Code != "ambiguous" || len(amb.Error.Matches) != 2 {
			t.Fatalf("expected ambiguous error with 2 matches, got %+v", amb)
		}

		var observed []agent.Change
		stop := bridge.Observe(func(c agent.Change) { observed = append(observed, c) })
		defer stop()

		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Project name", Action: "setValue", Args: []any{"Atlas"}},
			{Ref: "Billing > Auto renew", Action: "setChecked", Args: []any{true}},
			{Ref: "Visibility", Action: "setValue", Args: []any{"Internal"}},
			{Ref: "Project name", Action: "expect", Args: []any{"Atlas"}},
			{Ref: "API key", Action: "setValue", Args: []any{"sk-rotated"}},
		})
		if !res.OK {
			t.Fatalf("Act batch failed: %v", res.Error)
		}
		if lastSource != agent.SourceAgent {
			t.Fatalf("expected SourceAgent during Act, got %v", lastSource)
		}
		if projectName.Get() != "Atlas" || !billingRenew.Get() || alertsRenew.Get() || visibility.Get() != "internal" {
			t.Fatalf("unexpected state: project=%q billing=%v alerts=%v vis=%q", projectName.Get(), billingRenew.Get(), alertsRenew.Get(), visibility.Get())
		}
		if apiSecret.Get() != "sk-rotated" {
			t.Fatalf("agent should be able to write secret input, got %q", apiSecret.Get())
		}
		if len(observed) < 4 {
			t.Fatalf("expected observed changes for each mutated control, got %d: %+v", len(observed), observed)
		}
		for _, ch := range observed {
			if ch.Label == "API key" && (ch.Before != nil || ch.After != nil) {
				t.Fatalf("secret input value leaked into Observe: %+v", ch)
			}
		}

		refused := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Delete project", Action: "press"},
		})
		if refused.OK || refused.Error == nil || refused.Error.Code != "refused" || !strings.Contains(refused.Error.Message, "Deletes the project permanently") || deleted.Get() {
			t.Fatalf("expected a refusal naming the confirmation, got %+v deleted=%v", refused, deleted.Get())
		}
		approveConfirm = true
		approved := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Delete project", Action: "press"},
		})
		if !approved.OK || !deleted.Get() {
			t.Fatalf("expected approved delete to succeed, got %+v deleted=%v", approved, deleted.Get())
		}
	})
	app.Settle()

	app.Post(func() {
		raw, err := automation.Call(rootScope, context.Background(), "ui_snapshot", json.RawMessage(`{}`))
		if err != nil {
			t.Fatalf("automation.Call ui_snapshot: %v", err)
		}
		var comps []agent.Component
		if err := json.Unmarshal(raw, &comps); err != nil {
			t.Fatalf("unmarshal ui_snapshot: %v", err)
		}
		if len(comps) == 0 {
			t.Fatal("expected non-empty ui_snapshot result")
		}
	})
	app.Settle()
}
