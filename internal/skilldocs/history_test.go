package skilldocs

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Prompt is a step waiting for a person's answer.
type Prompt struct {
	Action agent.Action
	Answer chan bool
}

// AskPerson returns an Allow that shows each confirmed step in prompt and
// waits for the person's answer. Run steps with ActAsync, which asks off
// the graph goroutine, so the app stays live while it waits.
func AskPerson(cx *core.Scope, prompt *core.Signal[*Prompt]) func(context.Context, agent.Action) (bool, error) {
	return func(ctx context.Context, a agent.Action) (bool, error) {
		if a.Confirm == "" {
			return true, nil
		}
		p := &Prompt{Action: a, Answer: make(chan bool, 1)}
		cx.Post(func() { prompt.Set(p) }) // reach the graph through Post
		select {
		case ok := <-p.Answer:
			return ok, nil
		case <-ctx.Done(): // Options.AllowTimeout, 5 minutes by default
			return false, ctx.Err()
		}
	}
}

func TestAskPersonWaitsForTheAnswer(t *testing.T) {
	var (
		bridge *agent.Bridge
		prompt *core.Signal[*Prompt]
		res    *agent.ActResult
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		prompt = core.NewSignal[*Prompt](cx, nil)
		bridge = agent.New(cx, agent.Options{Allow: AskPerson(cx, prompt)})
		return Account(cx)
	}, contract.Desktop)
	app.Post(func() {
		bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Delete account", Action: "open"}},
			func(r agent.ActResult) { res = &r })
	})
	var asked *Prompt
	app.WaitUntil(time.Second, func() bool { asked = prompt.GetUntracked(); return asked != nil })
	if asked.Action.Confirm != "Deletes the account" {
		t.Fatalf("asked about %+v", asked.Action)
	}
	asked.Answer <- true // the person presses Approve
	app.WaitUntil(time.Second, func() bool { return res != nil })
	if !res.OK || !app.Exists("id:delete-dialog") {
		t.Fatalf("approved open: %+v", res)
	}
}

func TestHistoryUndoesTheAgent(t *testing.T) {
	var (
		bridge  *agent.Bridge
		history *agent.History
		lines   []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		history = agent.NewHistory(bridge, agent.HistoryOptions{}) // value, checked and pressed
		return Account(cx)
	}, contract.Desktop)
	app.Post(func() {
		bridge.Act(context.Background(), []agent.Step{
			{Ref: "Profile > Email", Action: "setValue", Args: []any{"agent@example.com"}},
		})
		for _, e := range history.Entries() {
			lines = append(lines, history.DescribeEntry(e)) // Agent set "Email" to "agent@example.com"
		}
		failed := history.UndoSource(agent.SourceAgent) // a person's changes stay
		if len(failed) > 0 {
			t.Errorf("not restored: %+v", failed)
		}
	})
	app.Settle()
	if len(lines) != 1 || lines[0] != `Agent set "Email" to "agent@example.com"` {
		t.Fatalf("lines = %q", lines)
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Email", Action: "expect", Args: []any{"ada@example.com"}}}); !res.OK {
			t.Fatalf("undo: %+v", res)
		}
	})
	app.Settle()
}

func TestStageChangesPreviewsAndReverts(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Account(cx)
	}, contract.Desktop)
	app.Post(func() {
		ctx := context.Background()
		staged := agent.StageChanges(ctx, bridge, []agent.StageChange{
			{Ref: "Profile > Email", Value: "preview@example.com"}, // Key defaults to the main key
		})
		// The person sees the real form with the change, then drops it.
		failed := staged.Revert(ctx) // runs once
		if len(staged.Applied) != 1 || len(failed) != 0 {
			t.Fatalf("applied %+v, failed %+v", staged.Applied, failed)
		}
		if res := bridge.Act(ctx, []agent.Step{{Ref: "Email", Action: "expect", Args: []any{"ada@example.com"}}}); !res.OK {
			t.Fatalf("revert: %+v", res)
		}
	})
	app.Settle()
}
