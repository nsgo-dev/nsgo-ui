# Make an app agent-ready

`agent.Bridge` lists the mounted, visible, labelled components (`Snapshot`, `Query`), runs semantic steps on them (`Act`) and reports changes (`Observe`). Everything is in process, and an agent outside reaches it over MCP or LLM tool calls. Every `nsgoui` wrapper, headless component and `primitive.Component` registers itself.

## Install the bridge

Create it in the root component before returning children. `Options.Allow` decides on actions inside `agent.Confirm`. When `Allow` is nil, those actions fail with `needs_confirmation`.

```go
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
```

`agent.New` on a scope that already has a registry reuses it. A test can therefore create its own bridge and then render the app root. `Options.MaxSnapshot` (100) and `MaxItems` (10) cap what a snapshot lists inline.

## Mark what agents may do

| Wrapper | Effect |
| --- | --- |
| `agent.Section{Label}` | Renders a named region. Its controls are addressed as `"Label > Control"`, which keeps repeated labels apart. `agent.ProvideSection(cx, label)` does the same without an element. `agent.ProvideDescription(cx, fn)` gives the components below a `description`, as `tooltip.Trigger` does. |
| `agent.Secret` | Agents may write values inside but never read them: `Snapshot` lists these controls with `secret: true` and no value, `Observe` and `ActResult.Changes` redact them, and `expect` refuses them. A `Masked` `nsgoui.Input` and `Spec.Secret` are secret on their own. |
| `agent.Hidden` | Invisible to `Snapshot`, `Query`, `Act` and `Observe`. Use it for recovery codes and admin-only controls. |
| `agent.Confirm{Message}` | Every action inside needs `Options.Allow`'s approval, otherwise `needs_confirmation`. `Spec.Confirm` and `alertdialog.Root.Confirm` do the same for one component. |

`Details.Source` in a component callback tells who made the change: `SourceAgent` inside `Act`, `SourceProgrammatic` for the app's own calls, and for a person the device — `SourceKeyboard`, `SourceMouse`, `SourceTouch`, `SourcePen` or `SourceVirtual` (assistive technology). `agent.Source(cx)` reads the source active while a handler runs, `SourceUser` when no device is known; `agent.WithSource(cx, src, fn)` sets it and `agent.KeepSource(cx, fn)` carries it into a timer or `cx.Post`.

```go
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
```

## Operate it

- **Refs.** A `Step.Ref` is a snapshot ref ID (`"c3"`), a label, a `"Section > Label"`, or a component kind. Visible components win over hidden ones. Among each, an exact label beats a label that contains the ref, and a kind matches last. Two equal matches fail with `ambiguous`.
- **Actions.** Use the names listed in the snapshot: `setValue`, `setChecked`, `press`, `setOpen`, `toggle`, `clear`, `activate`, and so on. Synonyms resolve: `open` or `close` reach `setOpen`, `select` reaches `setValue`, and `toggle` reaches `setChecked`, `setOpen` or `press`. `expect` with one argument checks `value`, `checked`, `open` or `selected` without changing anything.
- **Reveals.** Acting on a control inside an inactive tab, a closed collapsible or accordion item, or a closed overlay first switches or opens every container around it.
- **Observe.** `Observe` reports committed changes: one per press or key, and one per held stepper or drag once it ends. `ObserveWith(agent.ObserveOptions{Live: true}, fn)` also reports the intermediate values, marked `Change.Live`. `Change.Reason` names the shared reason (`itemPress`, `escapeKey`, `imperative`, ...) and `Change.Source` the device.
- **Batches.** `Act` runs steps in order and stops at the first error. `ActResult.Error.Code` is one of `not_found`, `ambiguous`, `invalid_ref`, `disabled`, `unknown_action`, `needs_confirmation`, `refused`, `canceled`, `expectation_failed`, `failed` or `pending`. `ActResult.Changes` lists what changed.
- **Slow actions.** A press whose action finishes later (an `OnAction`) leaves its component `pending`, then `error` with the failure's message until the next press. `ActAsync(ctx, steps, done)` waits for each such step before the next and reports a failure as `failed`; `Act`, which cannot wait on the graph goroutine it runs on, stops at a step still running with `pending`. Pressing a pending part fails.
- **Query.** `Query(agent.QueryParams{Text, Kind})` searches components. `Query(agent.QueryParams{Within: "Framework", Text: "kit"})` filters and pages one component's items (`From`, `Limit`).

```go
res = bridge.Act(context.Background(), []agent.Step{
	{Ref: "Profile > Email", Action: "setValue", Args: []any{"grace@example.com"}},
	{Ref: "Profile > Email", Action: "expect", Args: []any{"grace@example.com"}},
	{Ref: "API token", Action: "setValue", Args: []any{"tok-123"}},
})
```

```go
app.Post(func() { // ActAsync waits for the action an agent's press starts
	bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Sync", Action: "press"}},
		func(r agent.ActResult) { res = &r })
})
```

Run `Act`, `ActAsync`, `Snapshot` and `Query` on the app's graph goroutine: in event handlers, in `cx.Post`, or in tests in `app.Post`.

## Connect an agent

- **MCP.** `bridge.RegisterMCP(cx)` registers `ui_snapshot`, `ui_query` and `ui_act` through NSGo's `automation` package. While the app runs under `nsgo dev`, an MCP client started with `nsgo mcp` (for example `claude mcp add nsgo -- nsgo mcp`) sees them next to NSGo's own window tools.
- **LLM function calling.** `bridge.Tools()` returns the same three tools as JSON Schema `ToolDef`s. Hand them to the model, and pass each call back through `bridge.CallTool`:

```go
for _, def := range bridge.Tools() { // JSON Schema for LLM function calling
	names = append(names, def.Name)
}
var res any
res, err = bridge.CallTool(context.Background(), "ui_act",
	json.RawMessage(`{"steps":[{"ref":"Delete account","action":"open"}]}`))
```

## Custom registration

Prefer `primitive.New` ([create-component.md](create-component.md)). Call `agent.Register(cx, agent.Entry{Kind, Ref, Label, State, Actions, Items, Reveals, Visible, Disabled, Secret, Closed, Confirm})` directly only for a control that cannot use `primitive`. Then publish its changes yourself with `agent.EmitChange`.
