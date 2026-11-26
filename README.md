# nsgo-ui

Composable UI behaviors, an in-process semantic agent bridge, and contract testing helpers for [NSGo](https://github.com/nsgo-dev/nsgo) applications — built purely on NSGo's public APIs with zero modifications to `nsgo` core.

## Packages

- **`behavior`** (`github.com/oneo-me/nsgo-ui/behavior`): Scope-owned interaction controllers built on `nsgo/core` — `RovingFocus`, `FocusRecovery`, `Typeahead`, `Popup`, `GridFocus`, `InputHistory`, and generic `Selection[K]`.
- **`agent`** (`github.com/oneo-me/nsgo-ui/agent`): Per-graph semantic runtime bridge using `core.NewKey` scope context:
  - Declarative safety & section wrappers: `agent.Confirm`, `agent.Secret`, `agent.Hidden`, `agent.Section`
  - Change provenance: `agent.Source(cx)` (`SourceUser`, `SourceAgent`, `SourceProgrammatic`)
  - Runtime operations: `Snapshot`, `Query`, `Act` (multi-step batch, section-qualified labels, `expect` guards, `Allow` approval gate), `Observe`, `Tools` (JSON Schema), and `RegisterMCP` (via `nsgo/automation`)
- **`nsgoui`** (`github.com/oneo-me/nsgo-ui`): Agent-ready wrappers over `nsgo/ui` (`Button`, `Input`, `Switch`, `Checkbox`, `Select[T]`, `Slider`).
- **`contract`** (`github.com/oneo-me/nsgo-ui/contract`): Headless verification helpers over `nsgo/nsgotest` — `CheckPattern`, `CheckRTL`, and `CheckAgentReady`.
- **`examples/playground`**: Interactive workspace + in-process Agent Console app.

## Running & Testing

```sh
go tool nsgo check
go tool nsgo test ./...
go tool nsgo dev examples/playground
```
