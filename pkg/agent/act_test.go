package agent_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/collapsible"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestActVerifiesSetsRangesAndMoves(t *testing.T) {
	var (
		bridge *agent.Bridge
		seats  *core.Signal[float64]
		locked *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		seats = core.NewSignal(cx, 10.0)
		locked = core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			nsgoui.Slider{Label: "Seats", Min: 1, Max: 20, Step: 1, Value: seats.Get, OnChange: seats.Set},
			// A controlled switch whose owner ignores every change.
			nsgoui.Switch{Label: "Locked", Checked: locked.Get, OnChange: func(bool) {}},
		}}
	}, contract.Desktop)
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Seats", Action: "setValue", Args: []any{25}}})
		if res.OK || res.Error.Code != "out_of_range" || seats.GetUntracked() != 10 {
			t.Fatalf("out of range: %+v seats=%v", res, seats.GetUntracked())
		}
		if !strings.Contains(res.Error.Message, "takes a number from 1 to 20, not 25") {
			t.Fatalf("message = %q", res.Error.Message)
		}
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Locked", Action: "setChecked", Args: []any{true}}})
		if res.OK || res.Error.Code != "not_applied" || !strings.Contains(res.Error.Message, "didn't take: it is still false") {
			t.Fatalf("not applied: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Seats", Action: "setValue", Args: []any{20}}}); !res.OK {
			t.Fatalf("max: %+v", res)
		}
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Seats", Action: "increment"}})
		if res.OK || res.Error.Code != "no_change" || !strings.Contains(res.Error.Message, "changed nothing: it is still 20") {
			t.Fatalf("no change: %+v", res)
		}
		// expect checks a named key, and does not change anything.
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Seats", Action: "expect", Args: []any{"max", 20}}}); !res.OK {
			t.Fatalf("expect max: %+v", res)
		}
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Seats", Action: "expect", Args: []any{3}}})
		if res.OK || res.Error.Code != "expectation_failed" || res.Error.Message != "value of Seats (c1) is 20, not 3" {
			t.Fatalf("expect: %+v", res)
		}
		// The batch is checked before any step runs.
		res = bridge.Act(context.Background(), []agent.Step{
			{Ref: "Seats", Action: "setValue", Args: []any{5}},
			{Ref: "Seats", Action: "expect"},
		})
		if res.OK || res.Error.Code != "invalid_args" || seats.GetUntracked() != 20 {
			t.Fatalf("pre-flight: %+v seats=%v", res, seats.GetUntracked())
		}
	})
	app.Settle()
}

func TestRefsPathsAmbiguityAndDepartedComponents(t *testing.T) {
	var (
		bridge *agent.Bridge
		shown  *core.Signal[bool]
		renew  *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		shown = core.NewSignal(cx, true)
		renew = core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			nsgoui.Switch{Label: "Auto renew", Checked: renew.Get, OnChange: renew.Set},
			collapsible.Root{View: core.View{Label: "Billing details", Children: []core.Node{
				collapsible.Trigger{View: core.View{Label: "Billing details"}},
				collapsible.Content{View: core.View{Children: []core.Node{
					agent.Section{Label: "Card", Children: []core.Node{
						nsgoui.Switch{Label: "Auto renew", Checked: func() bool { return false }, OnChange: func(bool) {}},
					}},
				}}},
			}}},
			core.Show{When: shown.Get, Then: func(*core.Scope) core.Node {
				return nsgoui.Button{Label: "Save", Text: "Save", OnPress: func() {}}
			}},
		}}
	}, contract.Desktop)
	var saveRef string
	app.Post(func() {
		// The visible switch wins over the one in the closed collapsible.
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Auto renew", Action: "toggle"}}); !res.OK || !renew.GetUntracked() {
			t.Fatalf("toggle: %+v", res)
		}
		// A container's label and a section both serve as places.
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "billing > card > Auto renew", Action: "expect", Args: []any{false}}})
		if !res.OK {
			t.Fatalf("path: %+v", res)
		}
		// A partial label also prefers what is shown.
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "renew", Action: "setChecked", Args: []any{false}}})
		if !res.OK || renew.GetUntracked() {
			t.Fatalf("partial label: %+v", res)
		}
		for _, c := range bridge.Snapshot() {
			if c.Label == "Save" {
				saveRef = c.Ref
			}
		}
	})
	app.Settle()
	app.Post(func() { shown.Set(false) })
	app.Settle()
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: saveRef, Action: "press"}})
		if res.OK || res.Error.Code != "gone" || !strings.Contains(res.Error.Message, "Save ("+saveRef+") left the screen") {
			t.Fatalf("departed: %+v", res)
		}
		q := bridge.Query(agent.QueryParams{Text: "save"})
		if len(q.Components) != 1 || q.Components[0].Ref != saveRef || !q.Components[0].OffPage || len(q.Components[0].Actions) != 0 {
			t.Fatalf("remembered: %+v", q)
		}
	})
	app.Settle()
	app.Post(func() { shown.Set(true) })
	app.Settle()
	app.Post(func() {
		for _, c := range bridge.Snapshot() {
			if c.Label == "Save" && c.Ref != saveRef {
				t.Fatalf("returning component got ref %s, want %s", c.Ref, saveRef)
			}
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: saveRef, Action: "press"}}); !res.OK {
			t.Fatalf("press the returned ref: %+v", res)
		}
	})
	app.Settle()
}

func TestAmbiguousNamesListCandidateRefs(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		sw := func() core.Node {
			return nsgoui.Switch{Label: "Auto renew", Checked: func() bool { return false }, OnChange: func(bool) {}}
		}
		return core.View{Children: []core.Node{
			agent.Section{Label: "Billing", Children: []core.Node{sw()}},
			agent.Section{Label: "Alerts", Children: []core.Node{sw()}},
		}}
	}, contract.Desktop)
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Auto renew", Action: "toggle"}})
		if res.OK || res.Error.Code != "ambiguous" || !slices.Equal(res.Error.Matches, []string{"c1", "c2"}) {
			t.Fatalf("res = %+v", res)
		}
		if want := `"Auto renew" names 2 components: c1 Billing > Auto renew, c2 Alerts > Auto renew.`; !strings.HasPrefix(res.Error.Message, want) {
			t.Fatalf("message = %q", res.Error.Message)
		}
	})
	app.Settle()
}

func TestSnapshotCapsAndQueryPages(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{MaxSnapshot: 3})
		var rows []core.Node
		for i := range 120 {
			rows = append(rows, nsgoui.Button{Label: fmt.Sprintf("Row %d", i), Text: "Row", OnPress: func() {}})
		}
		return core.Scroll{Children: rows}
	}, contract.Desktop)
	app.Post(func() {
		snap := bridge.Snapshot()
		if len(snap) != 4 || snap[3].Ref != "more" || snap[3].Component != "more" || snap[3].More <= 0 {
			t.Fatalf("snapshot tail = %+v", snap[len(snap)-1])
		}
		first := bridge.Query(agent.QueryParams{Kind: "button"})
		if len(first.Components) != 50 || first.More != 70 {
			t.Fatalf("first page: %d more=%d", len(first.Components), first.More)
		}
		last := bridge.Query(agent.QueryParams{Kind: "button", From: 100})
		if len(last.Components) != 20 || last.More != 0 || last.Components[0].Label != "Row 100" {
			t.Fatalf("last page: %d more=%d", len(last.Components), last.More)
		}
	})
	app.Settle()
}

func TestSnapshotCarriesPendingErrorDisabledAndConfirm(t *testing.T) {
	var (
		bridge *agent.Bridge
		finish func(error)
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{Allow: func(context.Context, agent.Action) (bool, error) { return true, nil }})
		return core.View{Children: []core.Node{
			nsgoui.Button{Label: "Save", Text: "Save", OnAction: func(_ *primitive.Details, done func(error)) { finish = done }},
			nsgoui.Button{Label: "Archive", Text: "Archive", Disabled: func() bool { return true }, OnPress: func() {}},
			agent.Confirm{Message: "Publishes now", Children: []core.Node{
				nsgoui.Button{Label: "Publish", Text: "Publish", OnPress: func() {}},
			}},
		}}
	}, contract.Desktop)
	byLabel := func() map[string]agent.Component {
		out := map[string]agent.Component{}
		for _, c := range bridge.Snapshot() {
			out[c.Label] = c
		}
		return out
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}}); res.OK || res.Error.Code != "pending" {
			t.Fatalf("press: %+v", res)
		}
		snap := byLabel()
		if !snap["Save"].Pending || !snap["Archive"].Disabled || len(snap["Archive"].Actions) != 0 || snap["Publish"].Confirm != "Publishes now" {
			t.Fatalf("snapshot = %+v", snap)
		}
		finish(errors.New("disk full"))
	})
	app.Settle()
	app.Post(func() {
		if save := byLabel()["Save"]; save.Pending || save.Error != "disk full" {
			t.Fatalf("save = %+v", save)
		}
	})
	app.Settle()
}

// seatsAPI is a custom component's API: with no actions declared, agents
// call its Set and verb methods.
type seatsAPI struct {
	value *core.Signal[int]
	open  *core.Signal[bool]
	emit  func(key string, before, after any)
}

func (a *seatsAPI) SetValue(n int) error {
	if n < 0 {
		return errors.New("seats cannot be negative")
	}
	before := a.value.GetUntracked()
	a.value.Set(n)
	a.emit("value", before, n)
	return nil
}
func (a *seatsAPI) Increment()       { _ = a.SetValue(a.value.GetUntracked() + 1) }
func (a *seatsAPI) Reset()           { _ = a.SetValue(0) }
func (a *seatsAPI) SetOpen(o bool)   { a.open.Set(o) }
func (a *seatsAPI) Value() int       { return a.value.GetUntracked() }
func (a *seatsAPI) Focus()           {}
func (a *seatsAPI) MoveBy(n int) int { return n }

func TestInferredVerbsFromAnAPI(t *testing.T) {
	var (
		bridge *agent.Bridge
		api    *seatsAPI
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		api = &seatsAPI{value: core.NewSignal(cx, 2), open: core.NewSignal(cx, false)}
		var id string
		api.emit = func(key string, before, after any) {
			agent.EmitChange(cx, agent.ChangeEvent{Ref: id, Kind: "seats", Label: "Seats", Key: key, Before: before, After: after})
		}
		id = agent.Register(cx, agent.Entry{
			Kind:  "seats",
			Label: func() string { return "Seats" },
			State: func() map[string]any {
				return map[string]any{"value": api.value.GetUntracked(), "open": api.open.GetUntracked()}
			},
			API: api,
		})
		return core.View{}
	}, contract.Desktop)
	app.Post(func() {
		snap := bridge.Snapshot()
		if len(snap) != 1 || !slices.Equal(snap[0].Actions, []string{"increment", "reset", "setOpen", "setValue"}) {
			t.Fatalf("actions = %+v", snap)
		}
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Seats", Action: "setValue", Args: []any{5.0}}, // JSON numbers convert to int
			{Ref: "Seats", Action: "increment"},
			{Ref: "Seats", Action: "open"}, // an alias of setOpen
			{Ref: "Seats", Action: "expect", Args: []any{"open", true}},
		})
		if !res.OK || api.value.GetUntracked() != 6 || !api.open.GetUntracked() {
			t.Fatalf("res = %+v value=%d", res, api.value.GetUntracked())
		}
		for _, bad := range []agent.Step{
			{Ref: "Seats", Action: "setValue", Args: []any{2.5}},
			{Ref: "Seats", Action: "setValue", Args: []any{"many"}},
			{Ref: "Seats", Action: "setValue", Args: []any{-1}},
			{Ref: "Seats", Action: "focus"},
		} {
			if res := bridge.Act(context.Background(), []agent.Step{bad}); res.OK {
				t.Fatalf("%+v should fail", bad)
			}
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Seats", Action: "reset"}}); !res.OK || api.value.GetUntracked() != 0 {
			t.Fatalf("reset: %+v", res)
		}
	})
	app.Settle()
}

func TestPrimitiveComponentAPIAndVerbAliases(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return collapsible.Root{View: core.View{Label: "Filters", Children: []core.Node{
			collapsible.Trigger{View: core.View{Label: "Filters"}},
		}}}
	}, contract.Desktop)
	app.Post(func() {
		for _, step := range []agent.Step{
			{Ref: "Filters", Action: "show"},
			{Ref: "Filters", Action: "expect", Args: []any{true}},
			{Ref: "Filters", Action: "hide"},
			{Ref: "Filters", Action: "expect", Args: []any{false}},
		} {
			if res := bridge.Act(context.Background(), []agent.Step{step}); !res.OK {
				t.Fatalf("%+v: %+v", step, res)
			}
		}
	})
	app.Settle()
}

func TestObserveSkipsHiddenChangesButAlwaysReportsPopups(t *testing.T) {
	var (
		bridge *agent.Bridge
		open   *core.Signal[bool]
		name   *core.Signal[string]
		got    []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		open = core.NewSignal(cx, false)
		name = core.NewSignal(cx, "")
		bridge.Observe(func(c agent.Change) { got = append(got, c.Component+"."+c.Key) })
		return collapsible.Root{Open: open.Get, OnOpenChange: func(v bool, _ *primitive.Details) { open.Set(v) }, View: core.View{Label: "More", Children: []core.Node{
			collapsible.Trigger{View: core.View{Label: "More"}},
			collapsible.Content{View: core.View{Children: []core.Node{
				nsgoui.Input{Label: "Nickname", Value: name.Get, OnChange: name.Set},
			}}},
			agent.Hidden{Children: []core.Node{
				nsgoui.Switch{Label: "Secret switch", Checked: func() bool { return false }, OnChange: func(bool) {}},
			}},
		}}}
	}, contract.Desktop)
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Nickname", Action: "setValue", Args: []any{"Ada"}}}); !res.OK {
			t.Fatalf("reveal and set: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "More", Action: "close"}}); !res.OK {
			t.Fatalf("close: %+v", res)
		}
	})
	app.Settle()
	app.Post(func() {
		q := bridge.Query(agent.QueryParams{Text: "Nickname"}).Components
		if len(q) != 1 || !q[0].OffPage {
			t.Fatalf("nickname should be off page: %+v", q)
		}
		// A change while the pane is closed is not reported; open is.
		agent.EmitChange(bridge.Scope(), agent.ChangeEvent{Ref: q[0].Ref, Kind: "input", Key: "value", Before: "Ada", After: "Bob"})
		agent.EmitChange(bridge.Scope(), agent.ChangeEvent{Ref: q[0].Ref, Kind: "input", Key: "open", Before: false, After: true})
		before := len(got)
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Nickname", Action: "expect", Args: []any{"Ada"}}})
		if !res.OK || len(got) != before {
			t.Fatalf("expect: %+v", res)
		}
	})
	app.Settle()
	want := []string{"collapsible.open", "input.value", "collapsible.open", "input.open"}
	if !slices.Equal(got, want) {
		t.Fatalf("observed = %v, want %v", got, want)
	}
}
