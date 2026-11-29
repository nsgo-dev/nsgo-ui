# nsgo-ui

Composable UI behaviors, headless primitives, an in-process semantic agent bridge, and contract testing helpers for [NSGo](https://github.com/nsgo-dev/nsgo) applications — built purely on NSGo's public APIs with zero modifications to `nsgo` core.

## Packages

- **`behavior`** (`github.com/oneo-me/nsgo-ui/behavior`): Scope-owned interaction primitives built on `nsgo/core` — `RovingFocus`, `FocusRecovery`, `Typeahead`, `Popup`, `GridFocus`, `InputHistory`, `Selection[K]`, `NumberRange` / `NumberFormat` (clamp, drift-free step snapping, key steps, fractions, locale-neutral format and parse), `Repeat` (press-and-hold auto-repeat), `HoverIntent` / `HoverGroup` (delayed hover open and close, one open per group), `Filter` (case- and diacritic-insensitive matching), `PageRange` (pagination pages with ellipses), `DragDrop[K]` (pointer and keyboard reordering and nesting with drop positions, edge auto-scroll and announcements), `Move` (a handle dragged by pointer deltas or the arrow keys) and `Swipe` (direction, distance and velocity thresholds, cancel on reverse).
- **`primitive`** (`github.com/oneo-me/nsgo-ui/primitive`): Assembly kernel for headless and custom components — controlled/uncontrolled `State[T]` with cancelable `Details` (a shared `behavior.Reason` and the `Source`: keyboard, mouse, touch, pen, assistive technology, agent or app code), commits reported once an interaction ends (`OnCommit`), cancelable action callbacks (`Dispatch`), `Controller` handles for calling a component from outside (`StateController[T]`, and `OpenController` with `Open(payload, done)` for overlays several triggers share), `ReadOnly` and `FocusableWhenDisabled`, `Part` binding that merges into caller views without clobbering their handlers and records each press's device, and `Component`/`Choice` that register with the active `agent.Bridge` automatically.
- **`tabs`**, **`radiogroup`**, **`toolbar`** (`github.com/oneo-me/nsgo-ui/tabs`, ...): Headless, unstyled multi-part components built on `behavior` and `primitive` — single Tab stop roving focus with RTL mirroring, controlled/uncontrolled values, disabled items and automatic agent registration (tabs reveal inactive panels for agents; toolbar labels act as agent sections).
- **`segmented`**, **`toggle`** (`github.com/oneo-me/nsgo-ui/segmented`, `.../toggle`): A segmented control holding one required choice and a toggle button with a single- or multiple-press `Group`, both with roving focus, RTL mirroring, disabled items skipped and agent actions (`setValue`, `toggle`, `setPressed`).
- **`progress`**, **`meter`**, **`pagination`**, **`separator`** (`github.com/oneo-me/nsgo-ui/progress`, ...): A progress bar (determinate or indeterminate) and a meter with low, high and optimum regions that agents read but cannot change, a page navigator built on `behavior.PageRange` that agents move with `setPage`, `next` and `previous`, and a semantic or decorative divider.
- **`collapsible`**, **`accordion`** (`github.com/oneo-me/nsgo-ui/collapsible`, `.../accordion`): Headless disclosures on `behavior.Disclosure` — controlled/uncontrolled open state, disabled items, single or multiple open accordion items with Up/Down/Home/End between triggers, and agent actions that reveal hidden descendants.
- **`field`** (`github.com/oneo-me/nsgo-ui/field`): Headless form field — `Root`, `Label`, `Description` and `Error` give nested controls their accessible name, agent label and disabled, required and invalid states.
- **`dialog`**, **`alertdialog`**, **`popover`**, **`menu`** (`github.com/oneo-me/nsgo-ui/dialog`, ...): Headless overlay components built on `behavior` and `primitive` — modal and alert dialogs, a non-modal popover and a dropdown menu with roving focus and typeahead; all dismiss top-down through one layer stack, keep their content mounted while closed, reveal it for agents and take the `open`, `close`, `toggle` and `setOpen` agent actions.
- **`tooltip`**, **`hovercard`**, **`drawer`** (`github.com/oneo-me/nsgo-ui/tooltip`, ...): Hover popups opened after a delay or on focus, shown one at a time inside a `tooltip.Group` (the tooltip text becomes its trigger's agent description, and closed tooltips stay out of snapshots), and a modal drawer against a side (`start`/`end` mirrored in RTL) that also closes when swiped toward it; they dismiss through the same layer stack, so Escape closes a tooltip inside a dialog first.
- **`toast`** (`github.com/oneo-me/nsgo-ui/toast`): A `Toaster` notification region fed by a `Manager` (`Add`, `Update`, `Dismiss`, `Clear`) — auto-dismiss timers that pause while hovered or focused and stop on unmount, a visible limit with queued toasts, swipe to dismiss, an F6 shortcut to focus the newest toast, and agent actions to list, act on and dismiss toasts.
- **`listbox`**, **`combobox`** (`github.com/oneo-me/nsgo-ui/listbox`, `.../combobox`): Headless single- and multiple-selection `Listbox` (keyboard navigation, typeahead, Shift ranges) and filtering `Combobox` (input, trigger, popup list, empty state), both keyed by a generic `K` and driven by agents through `setValue`, `toggle` and `clear`.
- **`tree`** (`github.com/oneo-me/nsgo-ui/tree`): Headless tree keyed by a generic `K` — `Root`, `Item`, `Group` and `Toggle`, full arrow, Home/End, `*` and typeahead navigation, single or multiple selection, controlled/uncontrolled expansion, optional pointer and keyboard drag to reorder and nest (`OnMove`), and agent actions `setValue`, `toggle`, `clear`, `expand`, `collapse` and `move`, with `Reveals` expanding every ancestor of a target.
- **`command`** (`github.com/oneo-me/nsgo-ui/command`): Headless command palette — `Input`, `List`, `Group`, `Item` and `Empty` filtered by label and keywords, with a keyboard highlight kept from the input, plus a `Dialog` opened by a shortcut (Mod+K) that closes after running a command; agents run any enabled command by label or `Group > Label` through `run`, even while the dialog is closed.
- **`numberinput`**, **`passwordinput`**, **`otpinput`**, **`tokeninput`** (`github.com/oneo-me/nsgo-ui/numberinput`, ...): Headless text inputs that take their label and states from `field` — a numeric spin button that clamps and snaps on commit with key, wheel and press-and-hold stepping; a password field with a show/hide toggle; one-time code slots with paste, Backspace across slots and `OnComplete`; and a token input with delimiters, validation, Backspace removal and arrow navigation. Password and one-time code values are agent secrets that agents can set but never read.
- **`agent`** (`github.com/oneo-me/nsgo-ui/agent`): Per-graph semantic runtime bridge using `core.NewKey` scope context — declarative safety and section wrappers (`Confirm`, `Secret`, `Hidden`, `Section`), inherited descriptions (`ProvideDescription`), provenance tracking (`Source`, `WithSource`, `KeepSource`), `Snapshot`, `Query`, `Act`, `Observe` (committed values, or live intermediate ones with `ObserveWith`), JSON Schema `Tools`, and `RegisterMCP`.
- **`nsgoui`** (`github.com/oneo-me/nsgo-ui`): Agent-ready wrappers over `nsgo/ui` controls (`Button`, `Input`, `Switch`, `Checkbox`, `Select[T]`, `Slider`).
- **`contract`** (`github.com/oneo-me/nsgo-ui/contract`): Headless verification helpers over `nsgo/nsgotest` — `CheckPattern` for every shipped pattern (tabs, radio group, toolbar, switch, checkbox, disclosure, accordion, dialog, alert dialog, popover, menu, listbox, combobox, toggle button and group, segmented control, progress, meter, pagination, spin button, one-time code, token input, tooltip, hover card, drawer, toast region, command palette and tree with drag reordering), `CheckRTL` (mirrored arrow keys and layout, and side-anchored panels), `CheckAgentReady` (names, component shapes, secrets, hidden subtrees, confirmation and `Reveals`), `CheckFocus` and the `Desktop` test environment.
- **`examples/playground`**: A workspace showing every headless component, a custom `Rating` control assembled from `behavior` and `primitive`, a Release section logging each change's reason and source (a read-only channel, workers committed once per held press, a disabled toolbar item kept focusable, and services sharing one restart dialog opened by a controller), and an Agent Console running `Snapshot`, `Query` (`Within`), `Act`, `Reveals`, `Confirm`, `Secret` and `Hidden` scenarios, plus running a command by label, setting a secret one-time code, moving a tree node and acting on a toast.

## Agent skill

[`skills/nsgo-ui/`](skills/nsgo-ui/SKILL.md) is a skill for AI coding agents. It ships with the module. `SKILL.md` helps an agent pick shipped components or assemble custom ones from `behavior` + `primitive`, lists the conventions and ends with a verification checklist. `references/` holds focused pages the agent reads when a task needs them:

- [Build an interface](skills/nsgo-ui/references/build-interface.md): components, parts and agent actions.
- [Inputs, feedback, command and tree](skills/nsgo-ui/references/more-components.md): the multi-part components wired together.
- [Create a component](skills/nsgo-ui/references/create-component.md): custom controls on `behavior` + `primitive`.
- [Make an app agent-ready](skills/nsgo-ui/references/agent-ready.md): `agent.Bridge`, safety wrappers, MCP and LLM tools.
- [Test with contract](skills/nsgo-ui/references/testing.md): `CheckPattern`, `CheckRTL` and `CheckAgentReady`.

Copy the directory into your agent's skills folder, for example `.claude/skills/nsgo-ui`. Its Go snippets are code from `internal/skilldocs` tests, so `go tool nsgo test ./...` compiles and runs them.

## Documentation

- [Requirements](docs/requirements.md)
- [Architecture](docs/architecture.md)
- [Roadmap](docs/roadmap.md)

## Running & Testing

```sh
go tool nsgo check
go tool nsgo test ./...
go tool nsgo dev examples/playground
```
