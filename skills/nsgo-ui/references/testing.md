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

	stars := contract.PatternOptions{Items: []string{"id:star-1", "id:star-2", "id:star-3", "id:star-4", "id:star-5"}}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, stars)
	contract.CheckRTL(t, app, stars)
	contract.CheckPattern(t, app, contract.PatternDisclosure, contract.PatternOptions{Trigger: "id:network", Content: "id:network-body"})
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

Add `nsgotest.Size(w, h)` when the screen does not fit the test window, so every part is laid out where the checks press it.

## CheckPattern

| Pattern | `PatternOptions` to set |
| --- | --- |
| `PatternTabs`, `PatternRadioGroup`, `PatternToolbar` | `Items` (tabs, radios, items in order), `Disabled`; tabs must lie in a named tab list |
| `PatternSwitch`, `PatternCheckbox` | `Selector` |
| `PatternDisclosure` | `Trigger`, `Content` |
| `PatternAccordion` | `Items` (the triggers), `Disabled` |
| `PatternDialog`, `PatternAlertDialog`, `PatternPopover` | `Trigger`, `Content` |
| `PatternMenu` | `Trigger`, `Content`, `Items`, `Disabled` |
| `PatternListbox` | `Selector` (the list), `Items`, `Disabled` |
| `PatternCombobox` | `Trigger` (the input), `Content` (the popup), `Items`, `Disabled` |
| `PatternSelect` | `Trigger` (a `select.Trigger` or `nsgoui.Select`), `Content` (the popup), `Items` (an enabled one last, which it chooses), `Disabled` |
| `PatternToggleButton` | `Selector` |
| `PatternToggleGroup`, `PatternSegmented` | `Selector` (the group), `Items`, `Disabled` |
| `PatternProgress`, `PatternMeter` | `Selector` |
| `PatternPagination` | `Selector` (the nav), `Items` (pages from 1, at least 3), `Next`, `Previous` |
| `PatternDateGrid` | `Selector` (a `calendar.Grid`), `Items` (at least two weeks of its days by label, `"label:Sunday, November 1, 2026"`, from a week's first day, none disabled or unavailable), optional `Next`/`Previous`; `CheckRTL` with one week's days as `Items` |
| `PatternSpinButton` | `Selector` (a `numberinput.Input` with finite `Min` and `Max`, or one segment of a `dateinput` / `timeinput`), optional `Next`/`Previous` (increment and decrement) |
| `PatternSpinButtonSegments` | `Selector` (the `dateinput.Root` / `timeinput.Root`), `Items` (its segments by name in visual order, `"label:Month"`), optional `Text` (digits that fill them all); `CheckRTL` with the segments as `Items` |
| `PatternDatePickerDialog` | `Selector` (the `datepicker.Input`), `Trigger`, `Content`, `Items` (a day to pick by label) |
| `PatternOTP` | `Items` (the empty slots in order), optional `Text` (the code typed, digits by default) |
| `PatternTokenInput` | `Trigger` (the input), `Content` (the `tokeninput.List`), optional `Text` (a token it accepts) |
| `PatternTooltip`, `PatternHoverCard` | `Trigger` (the focusable control inside `Trigger`), `Content` |
| `PatternDrawer` | `Trigger`, `Content`; also swipes the panel closed. A drawer below its `ModalAbove` snap point is not modal, so check it resting at or above it |
| `PatternToastRegion` | `Selector` (the `Toaster`'s view), `Items` (the shown toasts, oldest first), optional `Shortcut` |
| `PatternCommand` | `Trigger` (the input), `Content` (the list), `Items`, `Disabled`; the palette must be shown |
| `PatternTree` | `Selector` (the tree), `Items` (top-level items, the first a collapsed branch), `Disabled`, `Reorder` to drag with the keyboard, `Checkboxes` (visible items one below the other) that Space checks in a `Checkable` tree |
| `PatternTreeGrid` | `Selector` (the `waterfall.Root`), `Items` (every top-level row in order, the first a collapsed branch), `Disabled`; `CheckRTL` with one row's cells as `Items` once the focus is in them |
| `PatternNestedMenu` | `PatternMenu`'s options and `Parent`, the open overlay's content holding the menu; Escape must close the menu alone |
| `PatternSubmenu` | `Trigger`, `Content`, `Items` (the menu's, the `SubTrigger` among them), `SubTrigger`, `SubContent`, `SubItems`; Right opens the submenu at its first item, Left and Escape close it alone |
| `PatternMenuCheckItems` | `Trigger`, `Content`, `Checkboxes`, `Radios` (one group); presses and Enter toggle and choose while the menu stays open |
| `PatternSheetMenu` | `PatternMenu`'s options for a menu presented as a sheet (`Presentation: behavior.PresentSheet`); also checks it is marked modal, keeps Tab and closes on a swipe down |
| `PatternFormControl` | `Selector` (a control inside a `form.Root` whose value starts invalid, as an empty required field), `Trigger` (the `form.Submit`), `Text` (a valid value for an input) or `Items` (the part to press for a valid value) |
| `PatternMenubar` | `Selector` (the `menubar.Root`), `Items` (menu triggers in order), `Disabled`, optional `Content` (first menu's content), `SubItems` (items inside it), `SubContent` (second menu's content for Right-switch) |
| `PatternTriggerMenu` | `Trigger` (the input, empty), `Content`, `Text` (a trigger, as `"@"`), `Items` (its suggestions in order), `Disabled`, optional `Shortcut` (`"ctrl+space"` by default) |
| `PatternNavigationDisclosure` | `Selector` (the `navigationmenu.Root`), `Trigger`, `Content`, `Items` (top-level triggers and links, each a Tab stop), `SubItems` (links inside `Content`) |
| `PatternWindowSplitter` | `Selector` (a `resizable.Handle`), `Items` (the panes before and after it), `ForwardKey`/`BackwardKey` (`"down"`/`"up"` for a vertical group), `Collapsible` when Enter should collapse and restore the pane |
| `PatternCarousel` | `Selector` (`carousel.Root`, named `RoleRegion`), `Items` (`carousel.Item` slides labelled `"N of M"`, off-screen inert), optional `Previous`/`Next`, `Content` (`IndicatorGroup` tablist) + `SubItems` (`Indicator` tabs), and `Trigger` (`PlayToggle`) |
| `PatternFeed` | `Selector` (`timeline.Root{Feed: true}`, named `RoleRegion`/`RoleGroup`), `Items` (roving focus entries), optional `Disabled`, verifying arrows, `Home`/`End` and `PageDown`/`PageUp` |
| `PatternSlider` | `Selector` (a `RoleAdjustable` slider thumb, e.g. `colorpicker.SliderThumb`, `imagecropper.Selection` or `Handle`), optional `ForwardKey`/`BackwardKey` (`"up"`/`"down"` for a vertical slider, `"left"`/`"right"` for a left-edge crop handle); checks range, value text, Home/End, arrow and PageUp/PageDown stepping |
| `PatternMultiThumbSlider` | `Items` (two or more `slider.Thumb`s from the minimum), optional `ForwardKey`/`BackwardKey`; checks each thumb is a named Tab stop in order whose range ends at its neighbors, Home/End stop at them, arrows move only the focused thumb; `CheckRTL` with one thumb as `Selector` |

The checks are stricter than the minimum of the authoring practices: listboxes, tabs and toolbars need Home and End, every tab list needs a name, and a modal dialog, drawer or sheet must be marked modal. NSGo marks a view modal for screen readers by its dialog role, so the open panel must have `core.RoleDialog` or `core.RoleAlertDialog`, or lie inside a view that has one (a sheet menu does).

`ForwardKey` and `BackwardKey` override the arrow keys (`"down"`/`"up"` for vertical items), as `"right"`/`"left"` for a `listbox.Horizontal` listbox. A custom control is checked against the pattern it implements: a rating is a radio group, an expander a disclosure. `PatternListbox` moves the focus between options, so check a `VirtualFocus` listbox with keys and `contract.Announced` instead, and its mirrored layout with `CheckRTL`'s `LayoutOnly`. A combobox popup's results announcement waits `combobox.CountAnnounceDelay`, and `behavior.AsyncOptions` loads after `behavior.DefaultAsyncDebounce` on a goroutine: `app.Advance` past the delay, then `app.WaitUntil` the rows show.

## Helpers

- `contract.NewDataProbe(cx)` reads the `data-*` states parts show: wrap each part's `View` in `probe.Bind(v)` while building the tree, then `probe.CheckData(t, app, "id:tab", []string{"slot=tabs-tab", "selected"}, "disabled")` checks the states shown and those absent (`probe.Shows` for one). Assert a new part's `data-slot` and state names this way.
- `contract.Changes(app, bridge)` records the committed changes agents observe. `Expect(t, contract.ChangeCheck{...})` checks the changes since the last `Expect` include each in order: `Label`, `Key`, `After` (by `fmt.Sprint`), `Reason` (the `behavior.Reason` name) and `Source` (`keyboard`, `mouse`, `touch`, `pen`, `virtual`, `agent`, `programmatic`, `user`); empty fields match anything, and `Expect(t)` checks that nothing changed.
- `contract.Announced(t, app, want...)` checks what screen readers were asked to say since the last call, in order; with no `want`, that nothing was said.
- `contract.Drag(app, sel, contract.To(target))` drags onto another view, `contract.By(core.Point{...})` by a distance.
- To check a drag halfway, `f := app.Touch(sel, at)`, `f.Move(to)` (a `behavior.Drag` reports a move on the next display frame, which the next step runs), assert, then `app.Key("escape")` or `f.Lift()`. A reorder's keyboard path is Space, the arrows, then Space or Escape; check its announcements with `contract.Announced`.
- A lasso starts on the surface's empty space: `app.DragAt("id:surface", at, by)`, or `app.Touch` there and `Move` to check `Hit` halfway. Hold Shift around it with `app.KeyDown("shift")` and `app.KeyUp("shift")`. A cell range's keys need a focused cell: `app.Focus` the active one, then `shift+right`, `shift+space`, `ctrl+space`, `mod+a`.
- A drawer's drag: `app.Pan(sel, core.Point{Y: -20}, core.Point{Y: -300})` lets go at rest, settling at the nearest snap point, where `app.Drag` moves 10 points a frame and lets go moving, a flick that may coast past it or close. Read where the panel rests from `app.Find(panel).Style.Transform`. Pull a `drawer.SwipeArea` the same way. On a real finger or mouse, run the drag with `go tool nsgo test -target android` (or `macos`) from a package whose tests call `nsgotest.Main` in `TestMain` and import `github.com/nsgo-dev/nsgo`, skipping the test when `nsgotest.Target() == ""`.
- A held press: `app.PressDown(sel)`, `app.Advance(delay)`, `app.PressUp(sel)` is a mouse; `f := app.Touch(sel, at)`, `f.Hold(d)`, `f.Lift()` a finger, which a `Repeat` steps only as it lifts or once held; `app.KeyDown("space")`, `app.Advance`, `app.KeyUp("space")` the keyboard. A finger dragged from a button inside a `core.Scroll` scrolls and never steps.
- A canvas: `app.Wheel(sel, delta, core.Modifiers{Platform: true})` zooms where `Modifiers{}` pans, `app.Pinch(sel, 1, 1.5, 2)` pinches through each scale, `app.DragAt(frame, at, by)` drags its empty space; a pan or a pinch coasts on, so `app.Advance` past it before checking `OnCommit`. A view a clipped frame hides is not found or tabbed to: focus a node off screen with its `Ref` inside `app.Post`.
- A preference: start with `nsgotest.Storage(map[string]string{key: json})` to restore, read `app.Storage().GetItem(key)` for what was kept, and reach another window with `app.Surface("title:...")`. `app.SetEnvironment` changes `Dark`, `Pointer`, `Idiom` and `KeyboardHeight` for a color scheme, a pointer kind and the software keyboard; check the real keyboard on a phone with `go tool nsgo test -target android`, skipping environment-setting tests there (`nsgotest.Target() != ""`).
- `contract.SetPlatform(app, contract.PlatformApple)` or `contract.PlatformOther` switches to a macOS or Windows desktop, so shortcut labels from `behavior.FormatShortcut` read `⌘K` or `Ctrl+K`. `contract.OtherDesktop` starts there.

```go
// Changes checks each committed change's reason and source, in order.
changes := contract.Changes(app, bridge)
app.Focus("id:list")
app.Key("right")
changes.Expect(t, contract.ChangeCheck{Label: "Layout", Key: "value", After: "grid", Reason: "listNavigation", Source: "keyboard"})

// Announced checks what screen readers heard since the last call.
app.Press("id:publish")
contract.Announced(t, app) // nothing yet: pending for under a second
app.Advance(time.Second)
contract.Announced(t, app, "Publishing")
app.Post(func() { done(nil) })
app.Settle()

// Drag moves a view By a distance or To another view.
contract.Drag(app, "id:splitter", contract.By(core.Point{X: 40}))
if len(moved) != 1 || moved[0] != (core.Point{X: 40}) {
	t.Fatalf("moved %v", moved)
}

// Shortcuts read ⌘K on Apple platforms and Ctrl+K on the others.
contract.SetPlatform(app, contract.PlatformOther)
if got := app.Find("id:search-hint").Text; got != "Search Ctrl+K" {
	t.Fatalf("hint = %q", got)
}
```

## Other checks

- `contract.CheckRTL(t, app, opts)` runs for horizontal composites with the same `Items`. It checks that the items lay out mirrored and that Left moves forward, then restores LTR. Set `LayoutOnly` for items that are each a Tab stop (pagination). With `Content` and no `Items` it checks that a shown, side-anchored part (an open drawer's panel) mirrors across the window. With a window splitter as `Selector` and its two panes as `Items` it checks the panes mirror and that Left raises the splitter's value while Right lowers it.
- `contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{...})` checks:
  - `RequiredLabels`: visible and named; `"Section > Label"` works.
  - `SecretLabels`: no value exposed.
  - `HiddenLabels`: not in the snapshot. This covers `agent.Hidden` and controls in closed containers.
  - `ConfirmSteps`: each refused with `needs_confirmation`.
  - `Components`: `ComponentCheck{Ref, Kind, Actions, State, Items}` against the snapshot. `State` values are compared by `fmt.Sprint`.
  - `Reveals`: `RevealCheck{Step, Shown}`. These run last, so each target must be hidden before its step and shown after.
- `contract.CheckFocus(t, app, selector)` checks that the view holds the focus, for example after a delete with `FocusRecovery`.

## Rules

- A step (`Press`, `Key`, `Drag`) waits for the transitions it starts, so an animated overlay is already shown or hidden after it; `Post` a change and `Settle` to see its `data-starting-style` / `data-ending-style` phase, then `Advance` past the transition.
- `CheckPattern` changes state, though overlays end closed. Order the checks, and press parts back (`app.Press("id:tab-general")`) when a later check needs them.
- A slow action: keep its `done` and call it inside `app.Post`, then `app.Settle()`. `app.Advance(time.Second)` makes the pending announcement due, and `contract.Announced` checks what was said. Wait on agents with `bridge.ActAsync`.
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

- Each input reports its own source, so tests can assert `Details.Source`: `app.Key` (and Return or Space on the focused part) is `keyboard`, `app.Press` and `app.Touch(...).Lift()` are `touch` (a pointer holding no mouse button), `app.MouseDown(sel, core.MouseButtonLeft)` before `app.Press(sel)` makes it `mouse`, `app.AccessibilityAction(sel, core.ActionActivate)` is `virtual`, a call in `app.Post` is `programmatic` and `bridge.Act` is `agent`.
- Closed content stays mounted. `app.Exists` and `app.Find` see only shown views, while `app.FindMounted` also finds hidden ones (`Props.ElementsHidden`).
- Assert on props: `app.Find(sel).Props.Selected`, `.Checked`, `.Expanded`, `.Role`, and `.Text` for inputs and text.
