---
title: Agent bridge
description: Expose mounted NSGo UI controls to AI agents in-process, over MCP, or through LLM tool calling with safety boundaries.
group: Guides
order: 23
---

`pkg/agent` provides an in-process semantic runtime bridge (`agent.Bridge`) over mounted NSGo UI controls. Every `pkg/nsgoui` wrapper, headless component, and `primitive.Component` registers automatically in tree order.

## Install the bridge

Call `agent.New` in your root component before returning children:

```go
func NewBridge(cx *core.Scope, approve func(agent.Action) bool) *agent.Bridge {
	bridge := agent.New(cx, agent.Options{
		Allow: func(ctx context.Context, a agent.Action) (bool, error) {
			return a.Confirm == "" || approve(a), nil
		},
	})
	if err := bridge.RegisterMCP(cx); err != nil {
		log.Print(err)
	}
	bridge.Observe(func(c agent.Change) {
		log.Printf("[%s] %s %q.%s", c.Source, c.Component, c.Label, c.Key)
	})
	return bridge
}
```

- `Options.Allow(ctx, action)` runs before mutating steps and container `reveal` steps; returning `false` stops with `refused`.
- When `Allow` is nil, actions inside `agent.Confirm` fail with `needs_confirmation`.
- Calling `agent.New` on a scope that already has a registry reuses it, letting tests or multiple bridges share one graph.

## Protect sensitive controls

| Wrapper | Effect |
| --- | --- |
| `agent.Section{Label}` | Groups controls under a path (`"Profile > Email"`) to disambiguate repeated labels. `agent.ProvideSection` adds no view. |
| `agent.Secret` | Lets agents write values without reading them: redacts `Snapshot`, `Observe`, and `ActResult.Changes`, and refuses `expect`. |
| `agent.Hidden` | Excludes the subtree from `Snapshot`, `Query`, `Act`, and `Observe`. |
| `agent.Confirm{Message}` | Requires `Options.Allow` approval for every action inside, passing `Message` in `action.Confirm`. |

```go
agent.Section{Label: "Profile", Children: []core.Node{
	nsgoui.Input{Label: "Email", Value: email.Get, OnChange: email.Set},
}},
agent.Secret{Children: []core.Node{
	nsgoui.Input{Label: "API token", Value: token.Get, OnChange: token.Set},
}},
agent.Hidden{Children: []core.Node{
	nsgoui.Button{Label: "Copy recovery code", Text: "Copy", OnPress: copyCode},
}},
agent.Confirm{Message: "Deletes the account", Children: []core.Node{
	deleteAccountDialog,
}},
```

## Snapshot, query, and act

Run `Snapshot`, `Query`, `Act`, and `ActAsync` on the app's graph goroutine (handlers, `cx.Post`, or `app.Post` in tests):

```go
res := bridge.Act(context.Background(), []agent.Step{
	{Ref: "Profile > Email", Action: "setValue", Args: []any{"grace@example.com"}},
	{Ref: "Profile > Email", Action: "expect", Args: []any{"grace@example.com"}},
	{Ref: "API token", Action: "setValue", Args: []any{"tok-123"}},
})
```

- **Refs:** Address controls by ref ID (`"c3"`), label, path (`"Settings > Billing > Auto renew"`), or kind; ties fail with `ambiguous`.
- **Automatic reveals:** Acting on a control inside a closed tab, disclosure, or overlay opens each enclosing container outermost first.
- **Async steps and approval:** Use `bridge.ActAsync(ctx, steps, done)` to wait on slow `OnAction` work and run `Options.Allow` off the graph goroutine.
- **Pagination:** `Snapshot` caps inline entries at `Options.MaxSnapshot` (100); use `Query(agent.QueryParams{Text, Kind, Within, From, Limit})` to search or page.

## Undo and stage changes

- **History:** `agent.NewHistory(bridge, agent.HistoryOptions{})` records committed changes across users, agents, and app code. Use `Seek(n)` to step or `UndoSource(agent.SourceAgent)` to revert only agent edits.
- **Staged previews:** `agent.StageChanges(ctx, bridge, changes)` applies preview values to real controls; call `Revert(ctx)` to restore previous values in reverse order.

## Connect external agents

- **MCP:** `bridge.RegisterMCP(cx)` registers `ui_snapshot`, `ui_query`, and `ui_act` for `nsgo mcp` while the app runs under `nsgo dev`.
- **LLM tools:** `bridge.Tools()` returns JSON Schema `ToolDef` definitions for those three tools; dispatch calls with `bridge.CallTool(ctx, name, rawArgs)`:

```go
tools := bridge.Tools()
res, err := bridge.CallTool(
	context.Background(),
	"ui_act",
	json.RawMessage(`{"steps":[{"ref":"Delete account","action":"open"}]}`),
)
```
