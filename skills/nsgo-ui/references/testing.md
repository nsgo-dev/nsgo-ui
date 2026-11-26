# Test with contract

`contract` drives a headless `nsgotest.App` the way a keyboard user, a screen reader and an agent would. It reports every broken invariant through `t`. Run the tests with `go tool nsgo test ./...`.

## Setup

Create the bridge inside the root func so the test holds it. Start in `contract.Desktop` (a macOS desktop environment), and select parts by `"id:<TestID>"`:

```go
func TestCustomComponents(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Custom(cx)
	}, contract.Desktop)

	segments := contract.PatternOptions{
		Items:    []string{"id:segment-low", "id:segment-medium", "id:segment-urgent", "id:segment-high"},
		Disabled: []string{"id:segment-urgent"},
	}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, segments)
	contract.CheckRTL(t, app, segments)
	contract.CheckPattern(t, app, contract.PatternDisclosure, contract.PatternOptions{Trigger: "id:network", Content: "id:network-body"})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Priority", "Network"},
		HiddenLabels:   []string{"Proxy"},
		Components: []contract.ComponentCheck{
			{Ref: "Priority", Kind: "segmented", Actions: []string{"setValue"}, Items: []string{"low", "medium", "urgent", "high"}},
			{Ref: "Network", Kind: "expander", State: map[string]any{"open": false}, Actions: []string{"setOpen", "toggle"}},
		},
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Proxy", Action: "setValue", Args: []any{"10.0.0.1"}},
			Shown: []string{"id:network-body"},
		}},
	})
}
```

Add `nsgotest.Size(w, h)` when the screen does not fit the test window, so every part is laid out where the checks press it.

## CheckPattern

| Pattern | `PatternOptions` to set |
| --- | --- |
| `PatternTabs`, `PatternRadioGroup`, `PatternToolbar` | `Items` (tabs, radios, items in order), `Disabled` |
| `PatternSwitch`, `PatternCheckbox` | `Selector` |
| `PatternDisclosure` | `Trigger`, `Content` |
| `PatternAccordion` | `Items` (the triggers), `Disabled` |
| `PatternDialog`, `PatternAlertDialog`, `PatternPopover` | `Trigger`, `Content` |
| `PatternMenu` | `Trigger`, `Content`, `Items`, `Disabled` |
| `PatternListbox` | `Selector` (the list), `Items`, `Disabled` |
| `PatternCombobox` | `Trigger` (the input), `Content` (the popup), `Items`, `Disabled` |

`ForwardKey` and `BackwardKey` override the arrow keys (`"down"`/`"up"` for vertical items). A custom control is checked against the pattern it implements: a segmented control is a radio group, an expander a disclosure.

## Other checks

- `contract.CheckRTL(t, app, opts)` runs for horizontal composites with the same `Items`. It checks that the items lay out mirrored and that Left moves forward, then restores LTR.
- `contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{...})` checks:
  - `RequiredLabels`: visible and named; `"Section > Label"` works.
  - `SecretLabels`: no value exposed.
  - `HiddenLabels`: not in the snapshot. This covers `agent.Hidden` and controls in closed containers.
  - `ConfirmSteps`: each refused with `needs_confirmation`.
  - `Components`: `ComponentCheck{Ref, Kind, Actions, State, Items}` against the snapshot. `State` values are compared by `fmt.Sprint`.
  - `Reveals`: `RevealCheck{Step, Shown}`. These run last, so each target must be hidden before its step and shown after.
- `contract.CheckFocus(t, app, selector)` checks that the view holds the focus, for example after a delete with `FocusRecovery`.

## Rules

- `CheckPattern` changes state, though overlays end closed. Order the checks, and press parts back (`app.Press("id:tab-general")`) when a later check needs them.
- One `App` belongs to the test goroutine. Run several cases in a loop, not in `t.Run` subtests that share the app.
- Run `bridge.Act` inside `app.Post`, call `app.Settle()`, then check the result. Never call `t.Fatal` inside `Post`:

```go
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
```

- Closed content stays mounted. `app.Exists` and `app.Find` see only shown views, while `app.FindMounted` also finds hidden ones (`Props.ElementsHidden`).
- Assert on props: `app.Find(sel).Props.Selected`, `.Checked`, `.Expanded`, `.Role`, and `.Text` for inputs and text.
