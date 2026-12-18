---
title: Contract testing
description: Verify WAI-ARIA keyboard patterns, RTL mirroring, data states, announcements, and agent readiness headlessly with pkg/contract.
group: Guides
order: 24
---

`pkg/contract` drives a mounted headless `nsgotest.App` like a keyboard user, a screen reader, and an AI agent, reporting broken invariants through `testing.TB`. Run tests with:

```sh
go tool nsgo test ./...
```

## Write a contract test

Create `agent.Bridge` inside the root function passed to `nsgotest.Start` with `contract.Desktop`, and select parts by `"id:<TestID>"`:

```go
func TestCustomComponents(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Custom(cx)
	}, contract.Desktop)

	stars := contract.PatternOptions{
		Items: []string{"id:star-1", "id:star-2", "id:star-3", "id:star-4", "id:star-5"},
	}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, stars)
	contract.CheckRTL(t, app, stars)
	contract.CheckPattern(t, app, contract.PatternDisclosure, contract.PatternOptions{
		Trigger: "id:network",
		Content: "id:network-body",
	})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Rating", "Network"},
		HiddenLabels:   []string{"Proxy"},
		Components: []contract.ComponentCheck{
			{Ref: "Rating", Kind: "rating", Actions: []string{"setValue"}, Items: []string{"1", "2", "3", "4", "5"}},
			{Ref: "Network", Kind: "expander", State: map[string]any{"open": false}, Actions: []string{"setOpen", "toggle"}},
		},
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Proxy", Action: "setValue", Args: []any{"10.0.0.1"}},
			Shown: []string{"id:network-body"},
		}},
	})
}
```

## Check WAI-ARIA patterns

`contract.CheckPattern` enforces strict WAI-ARIA keyboard and role invariants, including `Home`/`End` in listboxes, tabs, and toolbars, named tab lists, and modal roles on modal dialogs, drawers, and sheets.

| Category | Patterns |
| --- | --- |
| Choice & navigation | `PatternTabs`, `PatternRadioGroup`, `PatternToolbar`, `PatternSwitch`, `PatternCheckbox`, `PatternToggleButton`, `PatternToggleGroup`, `PatternSegmented`, `PatternPagination`, `PatternNavigationDisclosure`, `PatternCarousel`, `PatternFeed` |
| Disclosures & overlays | `PatternDisclosure`, `PatternAccordion`, `PatternDialog`, `PatternAlertDialog`, `PatternPopover`, `PatternDrawer`, `PatternTooltip`, `PatternHoverCard`, `PatternToastRegion` |
| Menus & lists | `PatternMenu`, `PatternNestedMenu`, `PatternSubmenu`, `PatternMenuCheckItems`, `PatternSheetMenu`, `PatternMenubar`, `PatternListbox`, `PatternCombobox`, `PatternSelect`, `PatternCommand`, `PatternTriggerMenu`, `PatternTree`, `PatternTreeGrid` |
| Inputs, ranges & dates | `PatternFormControl`, `PatternSlider`, `PatternMultiThumbSlider`, `PatternSpinButton`, `PatternSpinButtonSegments`, `PatternDateGrid`, `PatternDatePickerDialog`, `PatternOTP`, `PatternTokenInput` |
| Feedback & layout | `PatternProgress`, `PatternMeter`, `PatternWindowSplitter` |

## Check RTL and agent readiness

- **`contract.CheckRTL(t, app, opts)`:** Verifies horizontal composites mirror layout and arrow keys in RTL, then restores LTR (`LayoutOnly: true` for independent Tab stops).
- **`contract.CheckAgentReady(t, app, bridge, opts)`:** Verifies `RequiredLabels`, `SecretLabels`, `HiddenLabels`, `ConfirmSteps`, `Components`, and `Reveals`.
- **`contract.CheckFocus(t, app, selector)`:** Asserts the target view holds focus (for example after `FocusRecovery`).

## Inspect states, changes, and announcements

| Helper | Purpose |
| --- | --- |
| `contract.NewDataProbe(cx)` | Captures `data-*` states during render; assert with `probe.CheckData(t, app, sel, want, absent...)` |
| `contract.Changes(app, bridge)` | Records committed changes and verifies `Label`, `Key`, `After`, `Reason`, and `Source` in order via `Expect` |
| `contract.Announced(t, app, want...)` | Checks screen-reader announcements since the last call |
| `contract.Drag(app, sel, target)` | Drags a view `contract.By(point)` or `contract.To(selector)` |
| `contract.SetPlatform(app, p)` | Switches between `PlatformApple` and `PlatformOther` to verify shortcut labels (`⌘K` vs `Ctrl+K`) |

```go
changes := contract.Changes(app, bridge)
app.Focus("id:list")
app.Key("right")
changes.Expect(t, contract.ChangeCheck{
	Label:  "Layout",
	Key:    "value",
	After:  "grid",
	Reason: "listNavigation",
	Source: "keyboard",
})
```

## Follow test rules

- Run `bridge.Act` inside `app.Post`, call `app.Settle()`, and assert outside `Post` (never call `t.Fatal` inside `app.Post`).
- Use `app.Find` for visible views and `app.FindMounted` for hidden mounted views (`Props.ElementsHidden`).
- Keep one `nsgotest.App` on the test goroutine; run multiple cases sequentially rather than in parallel subtests sharing one app.
