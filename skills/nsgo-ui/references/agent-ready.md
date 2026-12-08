# Make an app agent-ready

`agent.Bridge` lists the mounted, visible, labelled components (`Snapshot`, `Query`), runs semantic steps on them (`Act`) and reports changes (`Observe`). Everything is in process, and an agent outside reaches it over MCP or LLM tool calls. Every `nsgoui` wrapper, headless component and `primitive.Component` registers itself.

## Install the bridge

Create it in the root component before returning children. `Options.Allow(ctx, action)` is asked before every step but `expect` changes anything, and before each closed place a step opens on the way (an `Action` named `reveal`). `action.Confirm` carries the message of the `agent.Confirm` around the target: answering `true` without reading it approves for the person. `false` or an error stops the batch with `refused`; earlier steps stay applied. When `Allow` is nil, steps inside `agent.Confirm` fail with `needs_confirmation` ("needs a person: …").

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
| `agent.Section{Label}` | Renders a named region. Its controls are addressed as `"Label > Control"`, which keeps repeated labels apart. `agent.ProvideSection(cx, label)` does the same without an element. `agent.ProvideDescription(cx, fn)` gives the components below a `description`, as `tooltip.Trigger` does, and `agent.ProvideLabel(cx, fn)` names those without a label, as a `TypeLabel` tooltip does. |
| `agent.Secret` | Agents may write values inside but never read them: `Snapshot` lists these controls with `secret: true` and no value, `Observe` and `ActResult.Changes` redact them, and `expect` refuses them. A `Masked` `nsgoui.Input` and `Spec.Secret` are secret on their own. |
| `agent.Hidden` | Invisible to `Snapshot`, `Query`, `Act` and `Observe`. Use it for recovery codes and admin-only controls. |
| `agent.Confirm{Message}` | Every action inside, opening a dialog as much as confirming it, needs `Options.Allow`'s approval, otherwise `needs_confirmation`. `Spec.Confirm` and `alertdialog.Root.Confirm` do the same for one component. |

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

- **Refs.** A `Step.Ref` is a snapshot ref ID (`"c3"`), a label, a path, or a component kind. Visible components win over hidden ones. Among each, an exact label beats a label that contains the ref, and a kind matches last. A path `"A > B"` names `B` inside the place `A`: a `Section`, or a container holding it (a tab list, an accordion, a dialog) by label or kind, every word of `A` matched; places chain (`"Settings > Billing > Auto renew"`). Two equal matches fail with `ambiguous`, and `ActError.Matches` lists the candidate refs.
- **Refs that left.** A component that unmounts keeps its ref: one coming back with the same kind, sections and label gets it again, `Query` lists the departed ones with `offPage` as they last looked (secret values dropped), and a step on one fails with `gone`.
- **Actions.** Use the names listed in the snapshot: `setValue`, `setChecked`, `press`, `setOpen`, `toggle`, `clear`, `activate`, and so on. Verbs resolve without being listed: `open` / `show` and `close` / `hide` set `open`; `toggle` flips `checked`, `pressed` or `open` (or presses); `expand` / `collapse`, `play` / `pause`; `select` sets the value; `clear` empties it; `next`, `previous`, `first` and `last` move through the items or pages; `increment` and `decrement` step a number; `reset` restores the values held before the first change; `click` and `submit` press.
- **Checks.** A set that does not take (a controlled owner kept its value) fails with `not_applied` ("setValue on Region (c3) didn't take: it is still …"); a number outside `min` / `max` fails with `out_of_range` before anything changes; `increment`, `next`, `toggle` and the like that cannot move fail with `no_change`. Secret values are not compared. `expect` with `[value]` checks `value`, `checked`, `pressed`, `open`, … and with `[key, value]` a named key, matching an item's label too, without asking `Allow` or changing anything.
- **Reveals.** Acting on a control inside an inactive tab, a closed collapsible or accordion item, or a closed overlay first opens each closed place around it, outermost first, at most 24 for one step; `Allow` is asked about each.
- **Observe.** `Observe` reports committed changes: one per press or key, and one per held stepper or drag once it ends. `ObserveWith(agent.ObserveOptions{Live: true}, fn)` also reports the intermediate values, marked `Change.Live`. `Change.Reason` names the shared reason (`itemPress`, `escapeKey`, `imperative`, ...) and `Change.Source` the device. Changes of a component inside a closed place are left out, except popups opening and closing, which always come; `agent.Hidden` components never do; `Change.Secret` marks a redacted one.
- **Batches.** `Act` checks the batch first (a step without an action, or an `expect` without its value, fails before any step runs), then runs steps in order and stops at the first error. `ActResult.Error.Code` is one of `invalid_ref`, `not_found`, `gone`, `ambiguous`, `disabled`, `unknown_action`, `invalid_args`, `out_of_range`, `unreachable`, `not_applied`, `no_change`, `expectation_failed`, `needs_confirmation`, `refused`, `timeout`, `canceled`, `failed` or `pending`. `ActResult.Changes` lists what changed.
- **Slow actions.** A press whose action finishes later (an `OnAction`) leaves its component `pending`, then `error` with the failure's message until the next press. `ActAsync(ctx, steps, done)` waits for each such step before the next and reports a failure as `failed`; `Act`, which cannot wait on the graph goroutine it runs on, stops at a step still running with `pending`. Pressing a pending part fails. `ActAsync` batches run one at a time, in call order.
- **Snapshot and Query.** A snapshot lists at most 100 components (`Options.MaxSnapshot`), then a `more` entry (ref `"more"`) counting the rest. Entries carry `pending`, `error`, `disabled` (with no actions) and `confirm`, and `offPage` for components that are not shown. `Query(agent.QueryParams{Text, Kind})` searches every component in pages of 50 (`Limit`); `From` skips to the next page. `Query(agent.QueryParams{Within: "Framework", Text: "kit"})` filters and pages one component's items.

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

## Ask a person

`Act` and the MCP tools ask `Allow` on the graph goroutine, so there it must answer at once. `ActAsync` asks on a goroutine of its own, so `Allow` can show the step in the app and wait for the person; it reaches the graph through `cx.Post`. Either way its `ctx` ends after `Options.AllowTimeout` (5 minutes) and the step fails with `timeout`.

```go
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
```

The prompt's Approve and Deny buttons send `true` or `false` on `Answer`. Several bridges can share one registry (`agent.New` on the same scope), so an app can keep a bridge whose `Allow` answers at once for `Act` and MCP and another that asks a person for `ActAsync`.

## History and undo

`agent.NewHistory(bridge, agent.HistoryOptions{Keys, Within, NoCoalesce, Limit})` records every committed change of `value`, `checked` and `pressed` (or `Keys`), from people, agents and the app alike: `HistoryEntry` has the ref, label, key, `Value`, `Previous`, source and reason. Consecutive changes of one component and key with the same source and reason coalesce into one entry (typing a word), except for `itemPress` and `imperative`. A secret component's entry is `Redacted`, with no values, and is never put back.

- `Entries()` and `Position()` (0 at the start, `len(Entries())` at the end); `Seek(n)` moves the controls there through each component's `set<Key>` action for `SourceProgrammatic` (change callbacks and disabled states apply, `Allow` is not asked, restoring is not recorded); a change after seeking back drops the entries after the position.
- `UndoSource(agent.SourceAgent)` puts back what one source did: each key goes to the latest value another source left, or to its starting value; the entries stay, marked `Reverted`. `SourceUser` stands for all of a person's devices.
- `Seek` and `UndoSource` return the changes they could not put back (`Unrestored`). `Subscribe(fn)` hears every change of entries or position, `Clear()` forgets the entries, `Stop()` ends recording, and `DescribeEntry(e)` writes a sentence.

```go
failed := history.UndoSource(agent.SourceAgent) // a person's changes stay
```

To step through the history one entry at a time, `history.Seek(history.Position() - 1)` goes back and `+ 1` forward again; the playground's Agent Console does this with Step back and Step forward and lists `DescribeEntry` for each entry.

## Stage changes

`agent.StageChanges(ctx, bridge, changes)` tries values on the real controls, as a preview: each `StageChange{Ref, Key, Value}` runs the component's `set<Key>` action as an `Act` step (`Key` defaults to the main key), so `Allow` and change callbacks apply; what cannot be set is skipped. `Staged.Applied` lists the values set and those they replaced, and `Revert(ctx)` puts them back newest first, once, returning what it could not.

```go
staged := agent.StageChanges(ctx, bridge, []agent.StageChange{
	{Ref: "Profile > Email", Value: "preview@example.com"}, // Key defaults to the main key
})
// The person sees the real form with the change, then drops it.
failed := staged.Revert(ctx) // runs once
```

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

Prefer `primitive.New` ([create-component.md](create-component.md)). Call `agent.Register(cx, agent.Entry{Kind, Ref, Label, State, Actions, Items, Reveals, Visible, Disabled, Secret, Closed, Confirm, API})` directly only for a control that cannot use `primitive`. Then publish its changes yourself with `agent.EmitChange`.

A component that adds no actions can pass its API instead (`Entry.API`, `primitive.Spec.API`): agents then call its methods named `Set` plus a capital letter (`SetValue` becomes `setValue`) or a default verb (`Open`, `Close`, `Toggle`, `Select`, `Clear`, `Next`, `Previous`, `First`, `Last`, `Play`, `Pause`, `Show`, `Hide`, `Expand`, `Collapse`, `Increment`, `Decrement`, `Reset`, `Submit`, `Add`, `Remove`, `Insert`). Arguments convert to the parameter types (a JSON number to an `int` when whole), and a trailing `error` result fails the step.
