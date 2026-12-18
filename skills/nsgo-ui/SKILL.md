---
name: nsgo-ui
description: Build accessible, agent-operable interfaces for NSGo apps with nsgo-ui (github.com/nsgo-dev/nsgo-ui) — pick a shipped headless component (button, input, textarea, label, checkbox, switch, slider, rating, tabs, radiogroup, segmented, toggle, toolbar, collapsible, accordion, form, field, dialog, alertdialog, drawer, popover, menu, menubar, navigationmenu, tooltip, hovercard, toast, listbox, combobox, tree, command, progress, meter, pagination, separator, avatar, scrollarea, resizable, carousel, timeline, preferences, numberinput, passwordinput, otpinput, tokeninput, fileinput, select, autocomplete, calendar, dateinput, timeinput, datepicker, triggermenu, colorpicker, imagecropper, waterfall) or the agent-ready nsgoui wrappers, assemble a custom control from behavior and primitive, wire agent.Bridge with Section, Secret, Hidden and Confirm and expose it over MCP, and verify it all with contract tests. Use when code imports github.com/nsgo-dev/nsgo-ui or the user asks for nsgo-ui components, an agent bridge or contract tests in an NSGo app.
---

# Build with nsgo-ui

nsgo-ui (an NSGo port of Vercel's UI SDK) adds unstyled, keyboard-complete components to NSGo, and an in-process `agent.Bridge` through which AI agents read and operate them by label. It draws nothing: you style the `core.View` each part takes.

## Read first

- The Go source matching the module version is the truth; read a package's doc before using it rather than guessing fields:
  ```sh
  go doc -all github.com/nsgo-dev/nsgo-ui/pkg/tabs        # any package: tabs, primitive, agent, contract, ...
  go list -m -f '{{.Dir}}' github.com/nsgo-dev/nsgo-ui # examples/playground uses every package
  ```
- For NSGo itself (`core.View`, `core.Style`, signals, `nsgotest`, `nsgo dev`), use the NSGo skill or `skills/nsgo` in the nsgo module.
- `examples/playground` (in that directory) is a working example of every component, `behavior` primitive and `value` package, grouped as forms, navigation, overlays, collections, dates, display and layout, specialist controls and behaviors; its `console.go` drives them through `agent.Bridge` (approval, history, staged changes, slow actions). Each section has a headless test beside it.
- Read only the reference your task needs.

## Pick your path

1. **Build a screen** from shipped parts — read [references/build-interface.md](references/build-interface.md). It maps each need to a package and its parts; [references/more-components.md](references/more-components.md) wires up inputs, files, forms, feedback, listbox and combobox options, the command palette and the tree.
2. **No shipped component fits** (a custom container, a grid) — read [references/create-component.md](references/create-component.md) and assemble it from `behavior` + `primitive`. Do not hand-roll focus, keyboard or agent registration.
3. **Make the app operable by agents** (bridge, safety, approval prompts, history and undo, staged changes, MCP, LLM tools) — read [references/agent-ready.md](references/agent-ready.md).
4. **Test it** — read [references/testing.md](references/testing.md). Every component you add or assemble gets a contract test.

| Need | Use |
| --- | --- |
| Button, text input, switch, checkbox, select, slider | `nsgoui.Button`, `nsgoui.Input`, ... (`pkg/nsgoui`), never bare `ui.*` |
| Unstyled button (submit or reset a form, slow action), text input with clear button, growing textarea that sends on Mod+Enter, label for any control | `button`, `input` (`Group`, `Clear`), `textarea`, `label` ("Text controls" in [references/more-components.md](references/more-components.md)) |
| Unstyled select of one or several items (search, groups, typeahead, items loaded later, sheet on phones), free text with suggestions and inline completion | `select` (as `selectctl`), `autocomplete` ("Select and autocomplete" in [references/more-components.md](references/more-components.md)) |
| Unstyled checkbox (mixed state, group with a select-all), switch, slider with one or several thumbs, star rating with half stars | `checkbox` (`Group`, `Parent`), `switch` (as `switchctl`), `slider`, `rating` ("Choice controls" in [references/more-components.md](references/more-components.md)) |
| Label, help and error text for a control | `field` |
| Submit, reset and validate a group of controls | `form` with `field` constraints |
| Tabs, radio group, segmented control, toolbar | `tabs`, `radiogroup`, `segmented`, `toolbar` |
| Toggle button, group of toggle buttons | `toggle` (`Root`, `Group` > `Item`) |
| Show/hide one panel, or a stack of them | `collapsible`, `accordion` |
| Modal, confirm-or-cancel (queued with `alertdialog.Confirmer`), anchored panel, action list | `dialog`, `alertdialog`, `popover`, `menu` |
| Application menu bar, site navigation menu (shared viewport, indicator, sidebar variant) | `menubar`, `navigationmenu` |
| Always-visible list (rows or a row, virtual focus, virtualized), filtering input with options (chips, select all, create, custom values, options loaded from a server) | `listbox`, `combobox` ("Listbox and combobox" in [references/more-components.md](references/more-components.md)) |
| Hierarchy of expandable items: checked with cascading strategies, loaded as they expand, rendered from paths, marking the current page, optionally dragged to reorder and nest | `tree` ("Checked, data and lazy trees" in [references/more-components.md](references/more-components.md)) |
| Command palette, optionally in a Mod+K dialog | `command` |
| Side panel or bottom sheet with snap points, hover hint, hover preview, notifications | `drawer`, `tooltip`, `hovercard`, `toast` |
| Task progress, measurement in a range, page navigation, divider | `progress`, `meter`, `pagination`, `separator` |
| Person's picture with initials while it loads, scroll view with the app's own scroll bars (a log that follows its end), panes the user resizes and collapses (kept across launches) | `avatar`, `scrollarea`, `resizable` ("Avatars, scroll areas and panes" in [references/build-interface.md](references/build-interface.md)) |
| Paged slideshow on a native snapping scroll view (swipe, fling), autoplay and tablist indicators; ordered event timeline or paged feed; declarative persisted preference and color scheme | `carousel`, `timeline`, `preferences` ("Carousels, timelines and preferences" in [references/build-interface.md](references/build-interface.md)) |
| Number with steppers, password, one-time code, tags | `numberinput`, `passwordinput`, `otpinput`, `tokeninput` |
| Month grid to pick a date, several dates or a range: bounds, unavailable days, range lengths, several months | `calendar` ("Calendars" in [references/build-interface.md](references/build-interface.md)) |
| Date or time typed a segment at a time (day to second, 12- or 24-hour), a date typed or picked from a calendar popup or sheet, ranges and presets | `dateinput`, `timeinput`, `datepicker` ("Date and time inputs" in [references/build-interface.md](references/build-interface.md)) |
| Suggestions at the caret after `@`, `/` or `#`: mentions, commands with arguments, tags | `triggermenu` ("Trigger menu" in [references/more-components.md](references/more-components.md)) |
| Requests or trace spans as bars on a shared time axis, nested rows that expand, zoom and pan, virtualized | `waterfall` ("Waterfall" in [references/more-components.md](references/more-components.md)) |
| Color picker with 2D gamut area, channel sliders, inputs, eye dropper and preset swatches | `colorpicker` ("Color picker" in [references/more-components.md](references/more-components.md)) |
| Crop, zoom, turn and mirror a picture: a free or fixed-ratio crop, a round profile-picture frame | `imagecropper` ("Image cropper" in [references/more-components.md](references/more-components.md)) |
| Files chosen, dropped or pasted, folders read through, photos from the camera | `fileinput` ("Files" in [references/more-components.md](references/more-components.md)) |
| Reorder a list, row or grid, move outline rows between levels, move cards between columns | `behavior.Reorder`, `TreeReorder`, `Transfer` ("Drag and drop" in [references/create-component.md](references/create-component.md)) |
| Select with Shift and Mod ranges, a rectangle drawn on a canvas, ranges of cells copied and pasted | `behavior.Selection`, `Lasso`, `CellRange`, `CellsToText` / `TextToCells` ("Lassos, cell ranges and copying cells" in [references/create-component.md](references/create-component.md)) |
| Step, snap and scale a number, write or read it in the app's language, rank and highlight matches | `value/number`, `value/text` ("Numbers and matched text" in [references/create-component.md](references/create-component.md)) |
| Parse, convert, format, gamut-map, mix and compare colors; crop, turn, mirror and encode an image | `value/color`, `value/image` ("Colors and cropped images" in [references/create-component.md](references/create-component.md)) |
| Date math, a month's calendar grid, first day of the week, dates and times written, read and typed in a locale's way | `value/date` ("Dates and times" in [references/create-component.md](references/create-component.md)) |
| Move or resize items on a canvas, swipe actions on rows, hold to confirm, a value on two axes, bookings on tracks, previews before choosing | `behavior.MoveItems`, `Resize`, `SwipeActions`, `Hold`, `Area`, `Spans`, `Preview` ("Direct manipulation" in [references/create-component.md](references/create-component.md)) |
| A choice the app keeps and every window follows, light or dark mode, finger or mouse, the software keyboard, a canvas that pans, zooms, connects nodes and undoes | `primitive.Preference`, `ColorScheme`, `behavior.PointerKindOf`, `KeyboardInset`, `AvoidKeyboard`, `Viewport`, `Connect`, `UndoStack` ("Preferences, the platform and canvases" in [references/create-component.md](references/create-component.md)) |
| Virtualized or filtered lists, options loaded as the text changes, a log that sticks to its end, a wheel picker, inline rename, tree data and checked states | `behavior.Listbox`, `Virtualizer`, `AsyncOptions`, `StickToBottom`, `ScrollPicker`, `InlineEdit`, `TreeCollection` ("Lists, virtualized rows and tree data" in [references/create-component.md](references/create-component.md)) |
| Anything else | `behavior` + `primitive` (path 2) |

## Rules for every path

- **Parts take your element as a named field `View core.View`** (`combobox.Input` takes `core.Input`, `combobox.Content` takes `core.Overlay`, `progress.Value` and `meter.Value` take `core.Text`). Never embed `core.View` in your own component struct: NSGo then mounts it as a plain view and skips `Render`.
- **Style through the styling contract.** Every part takes `Class` / `ClassFunc` / `Style` / `StyleFunc` on its `View`, shows its slot as `data-slot` (`tabs`, `tabs-list`, `tabs-tab`, `dialog-content`, ...: `<component>-<part>`, the component's name for its root), and its states as `data-*` states named `open` / `closed`, `checked` / `unchecked`, `selected`, `highlighted`, `disabled`, `readonly`, `starting-style` / `ending-style`, `nested`, `popup-open`, ... (`primitive.Data*`). Style a boolean state with `data-open:`; a state with a value and `data-slot` with an attribute selector, `[&[data-side=top]]:` on the part itself and `[&_[data-slot=tabs-tab]]:` from an ancestor (`data-[side=top]:` does not work). Numeric variables (`active-tab-left`, `anchor-width`, `available-height`, `transform-origin-x`, `nested-open`, ...) are signals the views inside a part read with `primitive.Var(cx, name)`. See "Styling" in [references/build-interface.md](references/build-interface.md).
- **State fields:** `Value`/`DefaultValue`/`OnValueChange`, or `Open`/`DefaultOpen`/`OnOpenChange` for disclosures and overlays. Passing `Value` (or `Open`) makes it controlled, so the callback must store the value. Callbacks take `(value, *primitive.Details)`; `details.Cancel()` vetoes the change, `details.Reason` says why (`behavior.ReasonItemPress`, `ReasonEscapeKey`, `ReasonImperative`, ...; `details.IsDismissal()` for Escape, outside presses and close buttons) and `details.Source` who: `SourceKeyboard`, `SourceMouse`, `SourceTouch`, `SourcePen`, `SourceVirtual` (a screen reader), `SourceAgent` or `SourceProgrammatic`.
- **Commits:** `OnValueCommit` (`OnPressedCommit`, `OnPageCommit`) reports a value once its interaction ends — once for a held stepper, not per repeat — and cannot cancel. Save or validate there; `agent.Bridge.Observe` reports the same commits.
- **Controllers:** to read or set a component from outside, pass `primitive.NewStateController[T]()` in its `Controller` field (`SetValue` goes through `OnValueChange`; reads before mount return zero). Overlays take `dialog.NewController()` and friends: `Open(payload, func(Result))` opens from anywhere and hears `Result{Reason, ReturnValue}`, and several `Trigger{Payload: row}` can share one overlay, whose content reads `Controller.Payload()`.
- **Slow actions:** work that finishes later goes in an `OnAction primitive.AsyncAction` (`nsgoui.Button`, `button.Root`, overlay `Close`, `alertdialog.Cancel`/`Action`/`Request.OnConfirm`, `menu.Item`, `toast.MessageAction`, `toast.Close`) that calls `done(err)` once; the part stays pending, busy and focusable until then, a failure keeps its overlay open in the error state, and agents wait with `bridge.ActAsync`.
- **Common states:** `ReadOnly` keeps a value visible and submitted but unchangeable by people and agents (text fields become read-only inputs); `FocusableWhenDisabled` keeps disabled items reachable with the keyboard, while enabled items take the Tab stop.
- **Focus:** keep the focus on a view a change rebuilds with `behavior.KeepFocus`, and say what changed with `behavior.Announce(cx, text, behavior.Polite)` (`Assertive` for errors) rather than `cx.Announce`.
- **Overlay Roots** (`dialog`, `alertdialog`, `popover`, `menu`) have no element. Put `Label` and `Children` on the Root itself, and place the `Trigger` before the `Content`. They share `Modal` (modal, trap focus or none), `Dismissible`/`OnDismissAttempt`, `InitialFocus`/`FinalFocus`, anchored `Content{Side, Align, ...}` with an `Arrow`, sheet `Presentation`, nesting and `data-starting-style`/`data-ending-style` motion: see "Popup options" in [references/build-interface.md](references/build-interface.md). Menus add submenus, checkbox and radio items, context menus and items declared as data: see "Menus" there. Tooltips that name icon buttons or show shortcuts, tap-to-open tooltips, triggers sharing one tooltip or hover card, and popovers opening on hover: see "Tooltips and cards" there.
- **Forms:** put controls in a `form.Root` and their constraints (`Name`, `Required`, `Type`, `Pattern`, `MinLength`/`MaxLength`, `Min`/`Max`/`Step`, `Validate`) on the `field.Root` around each. Errors show only after a submit attempt; a failed submit focuses the first invalid control. Leave `field.Root.Invalid` nil to follow validation.
- **Name every control.** Agents and screen readers address it by `View.Label`, a `field.Root` label or the wrapper's `Label`. When labels repeat, wrap them in `agent.Section` so agents say `"Billing > Auto renew"`.
- **Install the bridge first.** Call `agent.New` in the root component before it returns children. Without a bridge everything still works, and the agent side does nothing.
- **Ask a person off the graph goroutine.** An `Options.Allow` that waits for a person in the app works with `bridge.ActAsync`, which asks on a goroutine of its own; `Act` and MCP ask on the graph goroutine and need an answer at once.
- **Keep closed content mounted** (the default for tab panels, collapsible and accordion content, and overlays). Agents can then reveal and act on controls inside; `Lazy: true` opts out and hides them from agents.
- Disabled items go through `View.Disabled`. Horizontal components mirror their arrow keys in RTL without extra code.

## When you're done

- [ ] `go tool nsgo check` and `go tool nsgo test ./...` pass.
- [ ] Each new screen or component has a test with `contract.CheckPattern` for its WAI-ARIA pattern, `contract.CheckRTL` if it is horizontal, and `contract.CheckAgentReady` listing its labels, kinds, secrets, hidden controls and reveals; `contract.Changes` and `contract.Announced` assert its change reasons, sources and announcements.
- [ ] Every interactive control has a label; repeated labels sit in distinct `agent.Section`s.
- [ ] Anything destructive is inside `agent.Confirm` (or `alertdialog.Root.Confirm`), credentials are inside `agent.Secret` or `Masked`, and UI agents must not touch is inside `agent.Hidden`.
- [ ] You checked the screen running (`go tool nsgo dev`; with `RegisterMCP`, `nsgo mcp` also offers `ui_snapshot`).
