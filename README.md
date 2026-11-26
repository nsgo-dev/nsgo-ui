# nsgo-ui

Composable UI behaviors, headless primitives, an in-process semantic agent bridge, and contract testing helpers for [NSGo](https://github.com/nsgo-dev/nsgo) applications — built purely on NSGo's public APIs with zero modifications to `nsgo` core.

## Packages

- **`behavior`** (`github.com/oneo-me/nsgo-ui/behavior`): Scope-owned interaction primitives built on `nsgo/core` — `RovingFocus`, `FocusRecovery`, `Typeahead`, `Popup`, `GridFocus`, `InputHistory`, and `Selection[K]`.
- **`primitive`** (`github.com/oneo-me/nsgo-ui/primitive`): Assembly kernel for headless and custom components — controlled/uncontrolled `State[T]` with cancelable `Details` (`Reason`, `Source`), `Part` binding that merges into caller views without clobbering their handlers, and `Component`/`Choice` that register with the active `agent.Bridge` automatically.
- **`tabs`**, **`radiogroup`**, **`toolbar`** (`github.com/oneo-me/nsgo-ui/tabs`, ...): Headless, unstyled multi-part components built on `behavior` and `primitive` — single Tab stop roving focus with RTL mirroring, controlled/uncontrolled values, disabled items and automatic agent registration (tabs reveal inactive panels for agents; toolbar labels act as agent sections).
- **`agent`** (`github.com/oneo-me/nsgo-ui/agent`): Per-graph semantic runtime bridge using `core.NewKey` scope context — declarative safety and section wrappers (`Confirm`, `Secret`, `Hidden`, `Section`), provenance tracking (`Source`), `Snapshot`, `Query`, `Act`, `Observe`, JSON Schema `Tools`, and `RegisterMCP`.
- **`nsgoui`** (`github.com/oneo-me/nsgo-ui`): Agent-ready wrappers over `nsgo/ui` controls (`Button`, `Input`, `Switch`, `Checkbox`, `Select[T]`, `Slider`).
- **`contract`** (`github.com/oneo-me/nsgo-ui/contract`): Headless verification helpers over `nsgo/nsgotest` — `CheckPattern`, `CheckRTL`, and `CheckAgentReady`.
- **`examples/playground`**: Interactive workspace and in-process Agent Console app.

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
