package agent_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/collapsible"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// permissionApp is a name input, a delete button inside agent.Confirm and
// a switch inside a closed collapsible.
type permissionApp struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	name    *core.Signal[string]
	deleted *core.Signal[bool]
	cache   *core.Signal[bool]
}

func startPermissions(t *testing.T, opts agent.Options) *permissionApp {
	t.Helper()
	p := &permissionApp{}
	p.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		p.bridge = agent.New(cx, opts)
		p.name = core.NewSignal(cx, "Starter")
		p.deleted = core.NewSignal(cx, false)
		p.cache = core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			nsgoui.Input{Label: "Project name", Value: p.name.Get, OnChange: p.name.Set},
			agent.Confirm{Message: "Deletes the project", Children: []core.Node{
				nsgoui.Button{Label: "Delete project", Text: "Delete project", OnPress: func() { p.deleted.Set(true) }},
			}},
			collapsible.Root{View: core.View{Label: "Advanced", Children: []core.Node{
				collapsible.Trigger{View: core.View{TestID: "advanced", Label: "Advanced"}},
				collapsible.Content{View: core.View{TestID: "advanced-content", Children: []core.Node{
					nsgoui.Switch{Label: "Cache", Checked: p.cache.Get, OnChange: p.cache.Set},
				}}},
			}}},
		}}
	}, contract.Desktop)
	return p
}

// await runs ActAsync and settles the app until done reports.
func (p *permissionApp) await(t *testing.T, ctx context.Context, steps []agent.Step, while func()) agent.ActResult {
	t.Helper()
	var (
		res  agent.ActResult
		done bool
	)
	p.app.Post(func() {
		p.bridge.ActAsync(ctx, steps, func(r agent.ActResult) { res, done = r, true })
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		finished := false
		p.app.Post(func() { finished = done })
		p.app.Settle()
		if finished {
			return res
		}
		if while != nil {
			while()
		}
		if time.Now().After(deadline) {
			t.Fatal("ActAsync did not finish")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestConfirmWithoutAllowNeedsAPerson(t *testing.T) {
	p := startPermissions(t, agent.Options{})
	contract.CheckAgentReady(t, p.app, p.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Project name", "Delete project", "Advanced"},
		ConfirmSteps:   []agent.Step{{Ref: "Delete project", Action: "press"}},
		Reveals: []contract.RevealCheck{
			{Step: agent.Step{Ref: "Cache", Action: "setChecked", Args: []any{true}}, Shown: []string{"id:advanced-content"}},
		},
	})
	p.app.Post(func() { p.cache.Set(false) })
	p.app.Settle()
	p.app.Post(func() {
		res := p.bridge.Act(context.Background(), []agent.Step{
			{Ref: "Project name", Action: "setValue", Args: []any{"Atlas"}},
			{Ref: "Delete project", Action: "press"},
			{Ref: "Project name", Action: "setValue", Args: []any{"Never"}},
		})
		if res.OK || res.Error.Code != "needs_confirmation" || res.Error.Step != 1 {
			t.Fatalf("res = %+v", res)
		}
		msg := res.Error.Message
		if !strings.HasPrefix(msg, "needs a person") || !strings.Contains(msg, `"Deletes the project"`) || !strings.Contains(msg, `press "Delete project"`) {
			t.Fatalf("message = %q", msg)
		}
		if p.deleted.GetUntracked() || p.name.GetUntracked() != "Atlas" {
			t.Fatalf("earlier steps stay applied and later ones do not run: deleted=%v name=%q", p.deleted.GetUntracked(), p.name.GetUntracked())
		}
	})
	p.app.Settle()
}

func TestAllowSeesResolvedStepsAndRefusalStops(t *testing.T) {
	var asked []agent.Action
	p := startPermissions(t, agent.Options{Allow: func(_ context.Context, act agent.Action) (bool, error) {
		asked = append(asked, act)
		return act.Confirm == "", nil
	}})
	p.app.Post(func() {
		res := p.bridge.Act(context.Background(), []agent.Step{
			{Ref: "Project name", Action: "setValue", Args: []any{"Atlas"}},
			{Ref: "Delete project", Action: "press"},
		})
		if res.OK || res.Error.Code != "refused" || res.Error.Message != `the person said no to "Deletes the project"` {
			t.Fatalf("res = %+v", res)
		}
		if len(asked) != 2 || asked[0].Label != "Project name" || asked[0].Ref == "Project name" || asked[1].Confirm != "Deletes the project" {
			t.Fatalf("asked = %+v", asked)
		}
		if p.deleted.GetUntracked() || p.name.GetUntracked() != "Atlas" {
			t.Fatal("a refusal must not press, and earlier steps stay applied")
		}
		// expect only reads, so Allow is not asked.
		asked = nil
		if res := p.bridge.Act(context.Background(), []agent.Step{{Ref: "Project name", Action: "expect", Args: []any{"Atlas"}}}); !res.OK || len(asked) != 0 {
			t.Fatalf("expect: %+v asked=%v", res, asked)
		}
	})
	p.app.Settle()
}

func TestAllowIsAskedAboutEachClosedPlace(t *testing.T) {
	var asked []string
	refuseReveal := true
	p := startPermissions(t, agent.Options{Allow: func(_ context.Context, act agent.Action) (bool, error) {
		asked = append(asked, act.Action+":"+act.Label)
		return !(refuseReveal && act.Action == "reveal"), nil
	}})
	p.app.Post(func() {
		res := p.bridge.Act(context.Background(), []agent.Step{{Ref: "Cache", Action: "setChecked", Args: []any{true}}})
		if res.OK || res.Error.Code != "refused" || p.cache.GetUntracked() {
			t.Fatalf("refused reveal: %+v", res)
		}
		if len(asked) != 1 || asked[0] != "reveal:Advanced" {
			t.Fatalf("asked = %v", asked)
		}
	})
	p.app.Settle()
	if p.app.Exists("id:advanced-content") {
		t.Fatal("a refused place stays closed")
	}
	refuseReveal, asked = false, nil
	p.app.Post(func() {
		if res := p.bridge.Act(context.Background(), []agent.Step{{Ref: "Advanced > Cache", Action: "setChecked", Args: []any{true}}}); !res.OK {
			t.Fatalf("approved reveal: %+v", res)
		}
		if len(asked) != 2 || asked[0] != "reveal:Advanced" || asked[1] != "setChecked:Cache" || !p.cache.GetUntracked() {
			t.Fatalf("asked = %v cache=%v", asked, p.cache.GetUntracked())
		}
	})
	p.app.Settle()
	if !p.app.FindMounted("id:advanced").Props.Expanded {
		t.Fatal("the approved place should be open")
	}
}

func TestActAsyncWaitsForAPersonInTheApp(t *testing.T) {
	answers := make(chan bool)
	var (
		mu    sync.Mutex
		asked []string
	)
	p := startPermissions(t, agent.Options{Allow: func(ctx context.Context, act agent.Action) (bool, error) {
		if act.Confirm == "" {
			return true, nil
		}
		mu.Lock()
		asked = append(asked, act.Confirm)
		mu.Unlock()
		select {
		case ok := <-answers:
			return ok, nil
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}})
	answered := false
	res := p.await(t, context.Background(), []agent.Step{{Ref: "Delete project", Action: "press"}}, func() {
		mu.Lock()
		waiting := len(asked) == 1
		mu.Unlock()
		if waiting && !answered {
			// The graph goroutine is free while Allow waits.
			p.app.Post(func() { p.name.Set("Typed meanwhile") })
			answered = true
			answers <- true
		}
	})
	if !res.OK {
		t.Fatalf("approved: %+v", res)
	}
	p.app.Post(func() {
		if !p.deleted.GetUntracked() || p.name.GetUntracked() != "Typed meanwhile" {
			t.Fatalf("deleted=%v name=%q", p.deleted.GetUntracked(), p.name.GetUntracked())
		}
	})
	p.app.Settle()
}

func TestAllowTimesOut(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	p := startPermissions(t, agent.Options{
		AllowTimeout: 20 * time.Millisecond,
		Allow: func(_ context.Context, act agent.Action) (bool, error) {
			if act.Confirm != "" {
				<-block // ignores ctx: the bridge stops waiting anyway
			}
			return true, nil
		},
	})
	res := p.await(t, context.Background(), []agent.Step{{Ref: "Delete project", Action: "press"}}, nil)
	if res.OK || res.Error.Code != "timeout" || !strings.Contains(res.Error.Message, "within 20ms") {
		t.Fatalf("res = %+v", res)
	}
	p.app.Post(func() {
		if p.deleted.GetUntracked() {
			t.Fatal("a timed out step must not run")
		}
	})
	p.app.Settle()
}

func TestActAsyncBatchesRunInCallOrder(t *testing.T) {
	release := make(chan bool)
	p := startPermissions(t, agent.Options{Allow: func(_ context.Context, act agent.Action) (bool, error) {
		if act.Confirm != "" {
			return <-release, nil
		}
		return true, nil
	}})
	var order []string
	p.app.Post(func() {
		p.bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Delete project", Action: "press"}}, func(r agent.ActResult) {
			order = append(order, "first:"+r.Error.Code)
		})
		p.bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Project name", Action: "setValue", Args: []any{"Second"}}}, func(r agent.ActResult) {
			order = append(order, "second:"+p.name.GetUntracked())
		})
	})
	p.app.Settle()
	p.app.Post(func() {
		if len(order) != 0 || p.name.GetUntracked() != "Starter" {
			t.Fatalf("the second batch must wait: %v", order)
		}
	})
	p.app.Settle()
	release <- false
	deadline := time.Now().Add(5 * time.Second)
	for {
		n := 0
		p.app.Post(func() { n = len(order) })
		p.app.Settle()
		if n == 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	p.app.Post(func() {
		if len(order) != 2 || order[0] != "first:refused" || order[1] != "second:Second" {
			t.Fatalf("order = %v", order)
		}
	})
	p.app.Settle()
}
