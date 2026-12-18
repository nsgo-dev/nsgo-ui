package agent_test

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type historyApp struct {
	app    *nsgotest.App
	bridge *agent.Bridge
	name   *core.Signal[string]
	renew  *core.Signal[bool]
	key    *core.Signal[string]
}

func startHistory(t *testing.T) *historyApp {
	t.Helper()
	h := &historyApp{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		h.name = core.NewSignal(cx, "Starter")
		h.renew = core.NewSignal(cx, false)
		h.key = core.NewSignal(cx, "sk-initial")
		return core.View{Children: []core.Node{
			nsgoui.Input{TestID: "name", Label: "Project name", Value: h.name.Get, OnChange: h.name.Set},
			nsgoui.Switch{TestID: "renew", Label: "Auto renew", Checked: h.renew.Get, OnChange: h.renew.Set},
			nsgoui.Input{Label: "API key", Masked: true, Value: h.key.Get, OnChange: h.key.Set},
		}}
	}, contract.Desktop)
	return h
}

func (h *historyApp) act(t *testing.T, steps ...agent.Step) {
	t.Helper()
	if res := h.bridge.Act(context.Background(), steps); !res.OK {
		t.Fatalf("act: %+v", res)
	}
}

func TestHistoryRecordsCoalescesAndSeeks(t *testing.T) {
	h := startHistory(t)
	var (
		history *agent.History
		notes   int
	)
	h.app.Post(func() {
		history = agent.NewHistory(h.bridge, agent.HistoryOptions{})
		history.Subscribe(func() { notes++ })
	})
	h.app.Settle()

	// A person types after the text: each keystroke is one change,
	// coalesced into one entry.
	h.app.Type("id:name", "Nova")
	h.app.Post(func() {
		h.act(t,
			agent.Step{Ref: "Auto renew", Action: "setChecked", Args: []any{true}},
			agent.Step{Ref: "API key", Action: "setValue", Args: []any{"sk-agent"}},
		)
		entries := history.Entries()
		if len(entries) != 3 || history.Position() != 3 || notes < 3 {
			t.Fatalf("entries = %+v position=%d notes=%d", entries, history.Position(), notes)
		}
		typed := entries[0]
		if typed.Label != "Project name" || typed.Key != "value" || typed.Value != "StarterNova" || typed.Previous != "Starter" || typed.Reason != "inputChange" || typed.Source == "agent" {
			t.Fatalf("typed entry = %+v", typed)
		}
		if got := history.DescribeEntry(entries[1]); got != `Agent set "Auto renew" checked to true` {
			t.Fatalf("describe = %q", got)
		}
		secret := entries[2]
		if !secret.Redacted || secret.Value != nil || secret.Previous != nil {
			t.Fatalf("secret entry leaks: %+v", secret)
		}

		// Back to the start: the secret cannot be put back, the rest can.
		failed := history.Seek(0)
		if len(failed) != 1 || failed[0].Key != "value" || history.Position() != 0 {
			t.Fatalf("seek 0: failed=%+v position=%d", failed, history.Position())
		}
		if h.name.GetUntracked() != "Starter" || h.renew.GetUntracked() || h.key.GetUntracked() != "sk-agent" {
			t.Fatalf("after seek 0: name=%q renew=%v key=%q", h.name.GetUntracked(), h.renew.GetUntracked(), h.key.GetUntracked())
		}
		if len(history.Entries()) != 3 {
			t.Fatal("restoring must not be recorded")
		}
		history.Seek(2)
		if h.name.GetUntracked() != "StarterNova" || !h.renew.GetUntracked() || history.Position() != 2 {
			t.Fatalf("after seek 2: name=%q renew=%v", h.name.GetUntracked(), h.renew.GetUntracked())
		}
		// A new change after seeking back drops the entries after the position.
		history.Seek(1)
		h.act(t, agent.Step{Ref: "Project name", Action: "setValue", Args: []any{"Atlas"}})
		entries = history.Entries()
		if len(entries) != 2 || entries[1].Value != "Atlas" || history.Position() != 2 {
			t.Fatalf("after branching: %+v", entries)
		}
		history.Clear()
		if len(history.Entries()) != 0 || history.Position() != 0 || h.name.GetUntracked() != "Atlas" {
			t.Fatal("Clear forgets entries and keeps the controls")
		}
	})
	h.app.Settle()
}

func TestHistoryUndoSourceKeepsOtherSourcesValues(t *testing.T) {
	h := startHistory(t)
	var history *agent.History
	h.app.Post(func() { history = agent.NewHistory(h.bridge, agent.HistoryOptions{Keys: []string{"value", "checked"}}) })
	h.app.Settle()
	h.app.Post(func() {
		h.act(t, agent.Step{Ref: "Project name", Action: "setValue", Args: []any{"Agent 1"}})
	})
	h.app.Settle()
	h.app.Type("id:name", "Person")
	h.app.Post(func() {
		h.act(t,
			agent.Step{Ref: "Project name", Action: "setValue", Args: []any{"Agent 2"}},
			agent.Step{Ref: "Auto renew", Action: "setChecked", Args: []any{true}},
		)
		if failed := history.UndoSource(agent.SourceAgent); len(failed) != 0 {
			t.Fatalf("failed = %+v", failed)
		}
		// The name goes back to what the person typed; the switch, only
		// changed by the agent, to where it started.
		if h.name.GetUntracked() != "Agent 1Person" || h.renew.GetUntracked() {
			t.Fatalf("name=%q renew=%v", h.name.GetUntracked(), h.renew.GetUntracked())
		}
		reverted := 0
		for _, e := range history.Entries() {
			if e.Reverted {
				reverted++
				if e.Source != "agent" {
					t.Fatalf("only agent entries are reverted: %+v", e)
				}
			}
		}
		if reverted != 3 {
			t.Fatalf("reverted = %d, entries %+v", reverted, history.Entries())
		}
		// Undoing a person's changes now goes back to the starting value.
		history.UndoSource(agent.SourceUser)
		if h.name.GetUntracked() != "Starter" {
			t.Fatalf("name = %q", h.name.GetUntracked())
		}
	})
	h.app.Settle()
}

func TestStageChangesRevertsOnce(t *testing.T) {
	h := startHistory(t)
	h.app.Post(func() {
		staged := agent.StageChanges(context.Background(), h.bridge, []agent.StageChange{
			{Ref: "Project name", Value: "Preview"},
			{Ref: "Auto renew", Value: true}, // the key defaults to "checked"
			{Ref: "API key", Value: "sk-staged"},
			{Ref: "Missing", Value: 1},
			{Ref: "Project name", Key: "color", Value: "red"},
		})
		if len(staged.Applied) != 3 || staged.Applied[0].Before != "Starter" || staged.Applied[1].Key != "checked" || !staged.Applied[2].Redacted {
			t.Fatalf("applied = %+v", staged.Applied)
		}
		if h.name.GetUntracked() != "Preview" || !h.renew.GetUntracked() || h.key.GetUntracked() != "sk-staged" {
			t.Fatal("staged values should be on the controls")
		}
		h.name.Set("Edited by a person")
		failed := staged.Revert(context.Background())
		if len(failed) != 1 || !failed[0].Redacted {
			t.Fatalf("failed = %+v", failed)
		}
		if h.name.GetUntracked() != "Starter" || h.renew.GetUntracked() || h.key.GetUntracked() != "sk-staged" {
			t.Fatalf("after revert: name=%q renew=%v", h.name.GetUntracked(), h.renew.GetUntracked())
		}
		h.name.Set("Again")
		if failed := staged.Revert(context.Background()); failed != nil || h.name.GetUntracked() != "Again" {
			t.Fatal("Revert runs once")
		}
	})
	h.app.Settle()
}
