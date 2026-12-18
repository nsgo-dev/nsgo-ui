package triggermenu_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo-ui/pkg/triggermenu"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var commands = []triggermenu.Suggestion{
	{Value: "status", Label: "status", Args: []triggermenu.Arg{
		{Name: "status", Hint: "<status>", Required: true, Items: []string{"available", "busy", "away"}},
		{Name: "until", Hint: "[until]", Items: []string{"30m", "1h", "today"}},
	}},
	{Value: "remind", Label: "remind", Args: []triggermenu.Arg{
		{Name: "what", Required: true},
	}},
	{Value: "away", Label: "away", After: triggermenu.AfterSubmit},
}

func commandParts() []core.Node {
	return []core.Node{
		triggermenu.Input{View: core.Input{TestID: "input"}},
		triggermenu.Hint{View: core.View{TestID: "hint"}},
		triggermenu.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
			triggermenu.List{
				View: core.View{TestID: "list"},
				Row: func(cx *core.Scope, s func() triggermenu.Suggestion) core.Node {
					it := s()
					return triggermenu.Item{Value: it.Value, View: core.View{
						TestID:   "item-" + it.Value,
						Children: []core.Node{triggermenu.ItemText{}},
					}}
				},
			},
		}}},
	}
}

func hintText(app *nsgotest.App, sel string) string {
	v := app.Find(sel)
	if len(v.Children) == 0 {
		return ""
	}
	return v.Children[len(v.Children)-1].Text
}

func hint(app *nsgotest.App) string {
	if !app.Exists("id:hint") {
		return ""
	}
	v := app.Find("id:hint")
	if len(v.Children) == 0 {
		return ""
	}
	return v.Children[len(v.Children)-1].Text
}

func TestCommandArgumentsHintsAndFinish(t *testing.T) {
	var (
		selects   []triggermenu.Selection
		submitted []string
		queries   []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Triggers: []triggermenu.Trigger{{Char: "/", Boundary: triggermenu.BoundaryStart, Items: commands, Filter: behavior.FilterStartsWith}},
			OnSelect: func(sel triggermenu.Selection, _ *primitive.Details) { selects = append(selects, sel) },
			OnSubmit: func(text string) { submitted = append(submitted, text) },
			OnQueryChange: func(q triggermenu.Query, _ behavior.Reason) {
				queries = append(queries, q.Argument+"="+q.Text)
			},
			View: core.View{Label: "Message", Children: commandParts()},
		}
	}, contract.Desktop)

	app.Type("id:input", "/st")
	if got := shown(app, commands); !slices.Equal(got, []string{"status"}) {
		t.Fatalf("/st shows %v", got)
	}
	app.Key("enter")
	if text(app) != "/status " || len(selects) != 0 {
		t.Fatalf("a command waits for its arguments: %q %v", text(app), selects)
	}
	if hint(app) != "<status> [until]" {
		t.Fatalf("hint = %q", hint(app))
	}
	// The first argument's suggestions show.
	if !app.Exists("id:item-busy") || !app.Exists("id:item-away") {
		t.Fatal("the status argument's suggestions should show")
	}
	app.Type("id:input", "bu")
	if hint(app) != "[until]" || app.Exists("id:item-away") || !app.Exists("id:item-busy") {
		t.Fatalf("typing an argument: hint=%q", hint(app))
	}
	// Tab takes the argument and moves on, without finishing.
	app.Key("tab")
	if text(app) != "/status busy " || len(selects) != 0 || hint(app) != "[until]" {
		t.Fatalf("tab: %q hint=%q selects=%v", text(app), hint(app), selects)
	}
	// Enter finishes once only optional arguments remain.
	app.Key("escape")
	if app.Exists("id:content") || hint(app) != "[until]" {
		t.Fatalf("escape closes the argument's list and keeps the command: open=%v hint=%q", app.Exists("id:content"), hint(app))
	}
	app.Key("enter")
	if len(selects) != 1 || selects[0].Value != "status" || !maps.Equal(selects[0].Args, map[string]string{"status": "busy"}) {
		t.Fatalf("enter finishes: %+v", selects)
	}
	if hint(app) != "" || text(app) != "/status busy " {
		t.Fatalf("after finishing: hint=%q text=%q", hint(app), text(app))
	}
	if !slices.Contains(queries, "status=bu") {
		t.Fatalf("queries = %v", queries)
	}

	// A required free-text argument: Enter does nothing until it is typed.
	app.Clear("id:input")
	app.Type("id:input", "/re")
	app.Key("enter")
	if text(app) != "/remind " || hint(app) != "<what>" || app.Exists("id:content") {
		t.Fatalf("/remind: %q hint=%q", text(app), hint(app))
	}
	app.Key("enter")
	if len(selects) != 1 {
		t.Fatal("enter without the required argument should not finish")
	}
	app.Type("id:input", "lunch")
	app.Key("enter")
	if len(selects) != 2 || selects[1].Args["what"] != "lunch" {
		t.Fatalf("free text argument: %+v", selects)
	}

	// AfterSubmit inserts and submits; Tab never submits.
	app.Clear("id:input")
	app.Type("id:input", "/aw")
	app.Key("tab")
	if len(submitted) != 0 || text(app) != "/away " {
		t.Fatalf("tab submitted: %v %q", submitted, text(app))
	}
	app.Clear("id:input")
	app.Type("id:input", "/aw")
	app.Key("enter")
	if !slices.Equal(submitted, []string{"/away "}) {
		t.Fatalf("enter should submit: %v", submitted)
	}
}

func TestContinueInsertAndCustomFilter(t *testing.T) {
	dirs := func() []triggermenu.Suggestion {
		return []triggermenu.Suggestion{{Value: "src/", Label: "src/"}, {Value: "docs/", Label: "docs/"}, {Value: "main.go", Label: "main.go", After: triggermenu.AfterCompose}}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Triggers: []triggermenu.Trigger{{
				Char:      "[[",
				ItemsFunc: dirs,
				After:     triggermenu.AfterContinue,
				FilterFunc: func(s triggermenu.Suggestion, q string) bool {
					return strings.HasPrefix(s.Label, q)
				},
				Pattern: nil,
			}},
			View: core.View{Label: "Note", Children: commandParts()},
		}
	}, contract.Desktop)
	app.Type("id:input", "see [[s")
	if got := shown(app, dirs()); !slices.Equal(got, []string{"src/"}) {
		t.Fatalf("[[s shows %v", got)
	}
	app.Key("enter")
	if text(app) != "see [[src/" || !app.Exists("id:content") {
		t.Fatalf("continue: %q open=%v", text(app), app.Exists("id:content"))
	}
	if got := shown(app, dirs()); len(got) != 3 {
		t.Fatalf("continue lists the trigger's suggestions again: %v", got)
	}
	app.Type("id:input", "m")
	app.Key("enter")
	if text(app) != "see [[src/main.go " || app.Exists("id:content") {
		t.Fatalf("compose after continue: %q", text(app))
	}
}

func TestInsertFuncOnSelectCancelAndItemHook(t *testing.T) {
	var hooked []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Triggers: []triggermenu.Trigger{{
				Char:  "@",
				Items: people,
				Insert: func(s triggermenu.Suggestion, d triggermenu.InsertDetails) string {
					return "<@" + s.Value + "> "
				},
			}},
			OnSelect: func(sel triggermenu.Selection, d *primitive.Details) {
				if sel.Value == "carol" {
					d.Cancel()
				}
			},
			View: core.View{Label: "Message", Children: []core.Node{
				triggermenu.Input{View: core.Input{TestID: "input"}},
				triggermenu.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
					triggermenu.List{Row: func(cx *core.Scope, s func() triggermenu.Suggestion) core.Node {
						it := s()
						return triggermenu.Item{Value: it.Value, OnSelect: func(d *primitive.Details) { hooked = append(hooked, it.Value) },
							View: core.View{TestID: "item-" + it.Value, Children: []core.Node{
								triggermenu.ItemIcon{View: core.View{TestID: "icon-" + it.Value, Children: []core.Node{core.Text{Content: "•"}}}, Mirror: true},
								triggermenu.ItemText{},
							}}}
					}},
				}}},
			}},
		}
	}, contract.Desktop)
	app.Type("id:input", "@ali")
	app.Key("enter")
	if text(app) != "<@alice> " || !slices.Equal(hooked, []string{"alice"}) {
		t.Fatalf("insert: %q hooked=%v", text(app), hooked)
	}
	app.Type("id:input", "@car")
	if app.Find("id:icon-carol").Props.Label != "" || !app.Find("id:icon-carol").Props.ElementsHidden {
		t.Fatalf("icon should be hidden from assistive technology: %+v", app.Find("id:icon-carol").Props)
	}
	app.Key("enter")
	if text(app) != "<@alice> @car" || app.Exists("id:content") {
		t.Fatalf("canceled select: %q open=%v", text(app), app.Exists("id:content"))
	}
}

func TestAsyncLoadAndResolve(t *testing.T) {
	var resolve func(string, error)
	// release holds the load of "r" until the test has seen it running.
	release := make(chan struct{})
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Debounce: -1,
			Triggers: []triggermenu.Trigger{{
				Char: "#",
				Load: func(ctx context.Context, q string, page int) ([]triggermenu.Suggestion, bool, error) {
					if q == "r" {
						select {
						case <-release:
						case <-ctx.Done():
							return nil, false, ctx.Err()
						}
					}
					if q == "zz" {
						return nil, false, errors.New("offline")
					}
					var out []triggermenu.Suggestion
					for _, c := range channels {
						if strings.HasPrefix(c.Value, q) {
							out = append(out, c)
						}
					}
					return out, false, nil
				},
			}},
			Resolve: func(sel triggermenu.Selection, d *primitive.Details, done func(string, error)) {
				resolve = done
			},
			View: core.View{Label: "Message", Children: []core.Node{
				triggermenu.Input{View: core.Input{TestID: "input"}},
				triggermenu.Status{View: core.View{TestID: "status"}},
				triggermenu.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
					triggermenu.List{View: core.View{TestID: "list"}, Row: func(cx *core.Scope, s func() triggermenu.Suggestion) core.Node {
						it := s()
						return triggermenu.Item{Value: it.Value, View: core.View{TestID: "item-" + it.Value, Children: []core.Node{triggermenu.ItemText{}}}}
					}},
				}}},
			}},
		}
	}, contract.Desktop)
	// Each character starts a load on a goroutine of its own, and a load
	// replaced by the next character may still finish first; the items of
	// the last finished load stay while the next loads. Typing the trigger
	// alone and waiting for its load makes that order the same every run.
	app.Type("id:input", "#")
	waitLoaded(t, app)
	if !app.Exists("id:item-general") || !app.Exists("id:item-random") {
		t.Fatalf("empty query loads every channel\n%s", app.Dump())
	}
	app.Type("id:input", "r")
	if hintText(app, "id:status") != "Loading" || !app.Exists("id:item-general") {
		t.Fatalf("the last items stay while the next load runs\n%s", app.Dump())
	}
	close(release)
	waitLoaded(t, app)
	if !app.Exists("id:item-random") || app.Exists("id:item-general") {
		t.Fatalf("loaded suggestions show as loaded\n%s", app.Dump())
	}
	app.Clear("id:input")
	app.Type("id:input", "#zz")
	waitLoaded(t, app)
	if !strings.Contains(hintText(app, "id:status"), "offline") {
		t.Fatalf("status: %q", hintText(app, "id:status"))
	}
	app.Clear("id:input")
	app.Type("id:input", "#g")
	waitLoaded(t, app)
	if !app.Exists("id:item-general") || app.Exists("id:item-random") {
		t.Fatalf("loaded suggestions show as loaded\n%s", app.Dump())
	}
	app.Key("enter")
	if text(app) != "#general " || resolve == nil {
		t.Fatalf("resolve: %q", text(app))
	}
	app.Post(func() { resolve("#general-2024 ", nil) })
	app.Settle()
	if text(app) != "#general-2024 " {
		t.Fatalf("resolved text: %q", text(app))
	}
}

// waitLoaded waits for the load of the query typed last to finish: the
// loader runs on a goroutine of its own, so this waits on real time.
func waitLoaded(t *testing.T, app *nsgotest.App) {
	t.Helper()
	app.WaitUntil(5*time.Second, func() bool { return hintText(app, "id:status") != "Loading" })
}

func TestTokenInputHostPendingTokenAndUndo(t *testing.T) {
	var (
		tokens  []string
		resolve func(string, error)
		ctl     = triggermenu.NewController()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return tokeninput.Root{
			OnValueChange: func(v []string, _ *primitive.Details) { tokens = v },
			View: core.View{Label: "To", Children: []core.Node{
				tokeninput.List{Row: func(cx *core.Scope, tok func() string) core.Node {
					info := tokeninput.TokenInfoOf(cx)
					return tokeninput.Token{View: core.View{TestID: "tok-" + core.Untracked(cx, tok), Label: core.Untracked(cx, tok),
						Children: []core.Node{core.Text{TestID: "tok-text-" + core.Untracked(cx, tok), ContentFunc: func() string {
							if info().Status == tokeninput.TokenPending {
								return "pending"
							}
							return tok()
						}}}}}
				}},
				triggermenu.Root{
					Controller: ctl,
					Triggers:   []triggermenu.Trigger{{Char: "@", Items: people}},
					Resolve: func(sel triggermenu.Selection, d *primitive.Details, done func(string, error)) {
						if sel.Value == "carol" {
							resolve = done
							return
						}
						done("", nil)
					},
					View: core.View{Label: "People", Children: commandParts()},
				},
			}},
		}
	}, contract.Desktop)
	app.Type("id:input", "@ali")
	if !app.Exists("id:content") || !app.Find("id:input").Props.Expanded {
		t.Fatal("the menu opens in the token input")
	}
	app.Key("enter")
	if text(app) != "" || !slices.Equal(tokens, []string{"@Alice"}) {
		t.Fatalf("token: draft=%q tokens=%v", text(app), tokens)
	}
	app.Key("mod+z")
	if text(app) != "@ali" || len(tokens) != 0 || !app.Exists("id:content") {
		t.Fatalf("undo: draft=%q tokens=%v open=%v", text(app), tokens, app.Exists("id:content"))
	}
	app.Clear("id:input")
	app.Type("id:input", "@ca")
	app.Key("enter")
	if !app.Exists("id:tok-text-@Carol") || app.Find("id:tok-text-@Carol").Text != "pending" {
		t.Fatalf("a pending token shows while Resolve runs\n%s", app.Dump())
	}
	app.Post(func() { resolve("Carol Danvers", nil) })
	app.Settle()
	if !slices.Equal(tokens, []string{"Carol Danvers"}) {
		t.Fatalf("resolved token: %v\n%s", tokens, app.Dump())
	}
	// A failed resolution removes the pending token.
	app.Type("id:input", "@ca")
	app.Key("enter")
	app.Post(func() { resolve("", errors.New("no")) })
	app.Settle()
	if app.Exists("id:tok-@Carol") || !slices.Equal(tokens, []string{"Carol Danvers"}) {
		t.Fatalf("failed resolution: %v", tokens)
	}
	var err error
	app.Post(func() { err = ctl.Open("@") })
	app.Settle()
	if err != nil || !app.Exists("id:content") || text(app) != "@" {
		t.Fatalf("controller open: %v %q", err, text(app))
	}
	var q triggermenu.Query
	app.Post(func() { q = ctl.Query() })
	app.Settle()
	if q.Trigger != "@" || q.Text != "" {
		t.Fatalf("controller query: %+v", q)
	}
	closed := false
	app.Post(func() { closed = ctl.Close() })
	app.Settle()
	if !closed || app.Exists("id:content") {
		t.Fatal("controller close")
	}
}

func TestCompositionDoesNotTriggerOrTakeKeys(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Triggers: []triggermenu.Trigger{{Char: "@", Items: []triggermenu.Suggestion{{Value: "zhang", Label: "张三"}, {Value: "li", Label: "李四"}}}},
			View:     core.View{Label: "Message", Children: commandParts()},
		}
	}, contract.Desktop)
	app.Type("id:input", "@")
	if !app.Exists("id:content") {
		t.Fatal("@ opens")
	}
	app.Compose("id:input", "zhang")
	if !app.Exists("id:content") {
		t.Fatal("composing keeps the menu")
	}
	// While composing, the keys are the input method's.
	for _, c := range app.KeyCommands() {
		if c.Key == "enter" || c.Key == "escape" || c.Key == "down" || c.Key == "tab" {
			t.Fatalf("the menu binds %q while composing", c.Key)
		}
	}
	app.Commit("id:input", "张")
	if got := shown(app, []triggermenu.Suggestion{{Value: "zhang"}, {Value: "li"}}); !slices.Equal(got, []string{"zhang"}) {
		t.Fatalf("committed text filters: %v", got)
	}
	app.Key("enter")
	if text(app) != "@张三 " {
		t.Fatalf("enter after composing: %q", text(app))
	}
	// Composing a trigger character opens nothing until it is committed.
	app.Type("id:input", "and ")
	app.Compose("id:input", "@")
	if app.Exists("id:content") {
		t.Fatal("a composing trigger opens nothing")
	}
	app.Commit("id:input", "@")
	if !app.Exists("id:content") {
		t.Fatal("a committed trigger opens the menu")
	}
}

func TestControlledValueFocusOutAndAgent(t *testing.T) {
	var (
		bridge *agent.Bridge
		val    *core.Signal[string]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		val = core.NewSignal(cx, "")
		return core.View{Children: []core.Node{
			triggermenu.Root{
				Triggers: []triggermenu.Trigger{
					{Char: "@", Items: people},
					{Char: "/", Boundary: triggermenu.BoundaryStart, Items: commands},
				},
				Value:         val.Get,
				OnValueChange: func(v string, _ *primitive.Details) { val.Set(v) },
				View:          core.View{Label: "Message", Children: commandParts()},
			},
			core.Input{TestID: "other", Label: "Other"},
		}}
	}, contract.Desktop)
	log := contract.Changes(app, bridge)
	app.Type("id:input", "@al")
	if val.Get() != "@al" || !app.Exists("id:content") {
		t.Fatalf("controlled: %q", val.Get())
	}
	// The app setting the text ends the match.
	app.Post(func() { val.Set("sent") })
	app.Settle()
	if app.Exists("id:content") {
		t.Fatal("a value the app set should close the menu")
	}
	app.Type("id:input", " @c")
	app.Focus("id:other")
	if app.Exists("id:content") {
		t.Fatal("focus leaving closes the menu")
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Message"},
		Components: []contract.ComponentCheck{{
			Ref: "Message", Kind: "triggermenu",
			Actions: []string{"setValue", "open", "close", "select", "insert"},
			State:   map[string]any{"value": "sent @c", "open": false},
		}},
	})
	act := func(steps ...agent.Step) agent.ActResult {
		var res agent.ActResult
		app.Post(func() { res = bridge.Act(context.Background(), steps) })
		app.Settle()
		return res
	}
	if res := act(agent.Step{Ref: "Message", Action: "setValue", Args: []any{""}}); !res.OK || val.Get() != "" {
		t.Fatalf("setValue: %+v", res)
	}
	if res := act(agent.Step{Ref: "Message", Action: "open", Args: []any{"/"}}); !res.OK || !app.Exists("id:content") {
		t.Fatalf("open: %+v", res)
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Message", Kind: "triggermenu",
			State: map[string]any{"open": true, "trigger": "/", "query": ""},
			Items: []string{"status", "remind", "away"},
		}},
	})
	if res := act(agent.Step{Ref: "Message", Action: "select", Args: []any{"status", "away", "1h"}}); !res.OK || val.Get() != "/status away 1h " {
		t.Fatalf("select a command with arguments: %+v %q", res, val.Get())
	}
	if res := act(agent.Step{Ref: "Message", Action: "select", Args: []any{"status"}}); res.OK {
		t.Fatal("select without an open match should fail")
	}
	act(agent.Step{Ref: "Message", Action: "open", Args: []any{"@"}})
	if res := act(agent.Step{Ref: "Message", Action: "select", Args: []any{"Bob"}}); res.OK {
		t.Fatal("selecting a disabled suggestion should fail")
	}
	if res := act(agent.Step{Ref: "Message", Action: "insert", Args: []any{"@team "}}); !res.OK || val.Get() != "/status away 1h @team " {
		t.Fatalf("insert: %+v %q", res, val.Get())
	}
	var keyboard, agentSet bool
	for _, ch := range log.All() {
		if ch.Key != "value" {
			continue
		}
		keyboard = keyboard || ch.Reason == "inputChange" && ch.Source == agent.SourceKeyboard.String()
		agentSet = agentSet || ch.Reason == "imperative" && ch.Source == agent.SourceAgent.String()
	}
	if !keyboard || !agentSet {
		t.Fatalf("changes: %+v", log.All())
	}
}

func TestPatternAndRTL(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Triggers: []triggermenu.Trigger{{Char: "@", Items: people}},
			View: core.View{Label: "Message", Children: []core.Node{
				triggermenu.Input{View: core.Input{TestID: "input"}},
				triggermenu.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
					triggermenu.List{Row: func(cx *core.Scope, s func() triggermenu.Suggestion) core.Node {
						it := s()
						return triggermenu.Item{Value: it.Value, View: core.View{TestID: "item-" + it.Value, Style: core.Style{Direction: core.Row, Width: core.Pt(200)}, Children: []core.Node{
							triggermenu.ItemIcon{View: core.View{TestID: "icon-" + it.Value, Class: "data-mirror:opacity-50", Children: []core.Node{core.Text{Content: "→"}}}, Mirror: true},
							triggermenu.ItemText{Text: core.Text{TestID: "text-" + it.Value}},
						}}}
					}},
				}}},
			}},
		}
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternTriggerMenu, contract.PatternOptions{
		Trigger:  "id:input",
		Content:  "id:content",
		Text:     "@",
		Items:    []string{"id:item-alice", "id:item-albert", "id:item-bob", "id:item-carol"},
		Disabled: []string{"id:item-bob"},
	})
	app.Clear("id:input")
	app.Type("id:input", "@")
	if app.Find("id:icon-alice").Style.Opacity == 0.5 {
		t.Fatal("an icon is not mirrored left to right")
	}
	contract.CheckRTL(t, app, contract.PatternOptions{LayoutOnly: true, Items: []string{"id:icon-alice", "id:text-alice"}})
	rtl := contract.PlatformApple.Env()
	rtl.RTL = true
	app.SetEnvironment(rtl)
	if app.Find("id:icon-alice").Style.Opacity != 0.5 || app.Find("id:icon-alice").Style.Transform.ScaleX != -1 {
		t.Fatal("a mirrored icon flips with the mirror data state in RTL")
	}
}
