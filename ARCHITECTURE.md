# nsgo-ui architecture

`nsgo-ui` is a headless UI behavior, component, and agent-runtime module for [NSGo](https://github.com/nsgo-dev/nsgo). It layers interaction controllers, a component assembly kernel, unstyled multi-part components, an in-process semantic agent bridge, and contract testing helpers on top of NSGo's public APIs without modifying NSGo core.

## Code map

| Path | Responsibility |
| --- | --- |
| `pkg/value/*` | Pure value helpers (`number`, `text`, `color`, `image`, `date`) with no scope ownership |
| `pkg/behavior` | Scope-owned interaction primitives (focus, selection, drag-and-drop, gestures, popups, lists, canvas) and shared `Reason` vocabulary |
| `pkg/primitive` | Component assembly kernel: controlled/uncontrolled state, input provenance, async actions, controllers, styling hooks, forms/fields, preferences, and agent registration |
| `pkg/agent` | Per-graph semantic runtime bridge (`Snapshot`, `Query`, `Act`, `ActAsync`, `Observe`, `History`, `StageChanges`, `Tools`, `RegisterMCP`) and safety wrappers |
| `pkg/<component>` | Unstyled multi-part headless components composed from `pkg/behavior` and `pkg/primitive` |
| `pkg/nsgoui` | Agent-ready visual wrappers (`Button`, `Input`, `Switch`, `Checkbox`, `Select[T]`, `Slider`) matching `nsgo/ui` styling |
| `pkg/contract` | Headless WAI-ARIA pattern, RTL, focus, announcement, and agent-readiness verification over `nsgo/nsgotest` |
| `internal/*` | Shared module internals (`overlay`, `popuplist`, `pick`, `gauge`, `segment`, `textfield`, `datelink`, `menubar`, `skilldocs`) |
| `skills/nsgo-ui` | Shipped AI coding agent skill and reference guides backed by executable snippets in `internal/skilldocs` |
| `examples/playground` | Interactive workspace exercising every component, behavior primitive, value package, and the Agent Console |

## Boundaries

- **Public NSGo APIs only.** Production packages depend only on NSGo's public APIs (`core`, `i18n`, `automation`, `nsgotest`, and `nsgo/ui` in `pkg/nsgoui`). Non-test code must not import `nsgo/base`, enforced by `TestNoBaseImports` in `pkg/nsgoui/imports_test.go`.
- **Zero extra runtime dependencies.** Do not add third-party runtime libraries outside `github.com/nsgo-dev/nsgo` and its existing dependency graph.
- **No web or DOM abstractions.** Interfaces follow Go and NSGo `core.Scope`, `core.Ref`, and `core.Signal` semantics.
- **Named view fields only.** Component parts accept caller views as named fields (such as `View core.View`) and never embed `core.View`, because embedding causes NSGo to skip `Render`.
- **Scope-owned lifecycle.** Every behavior controller, part binding, and agent registration attaches to a `*core.Scope` and cleans up on unmount via `cx.Cleanup`.
- **Unified styling contract.** Parts emit `data-slot` (`<component>-<part>`) and `data-*` states via `core.PartStates.Data`, and expose numeric layout signals via `primitive.ProvideVars` / `primitive.Var`.
- **Wrapper-emitted states for leaf primitives.** Because `core.Input`, `core.Scroll`, `core.Text`, and `core.Image` do not accept part states, their enclosing wrapper part emits the slot and states.
- **Mounted closed content by default.** Inactive tab panels, collapsed disclosures, and closed overlays stay mounted unless `Lazy: true` is set, allowing `agent.Bridge` to reveal and operate hidden descendants.

## Core flows

### Component state and input provenance

`primitive.State[T]` unifies controlled and uncontrolled state. Every change carries a `*primitive.Details` containing a `behavior.Reason` and an `agent.ChangeSource` (keyboard, mouse, touch, pen, virtual/screen reader, agent, or programmatic) and can be vetoed via `details.Cancel()`. Continuous interactions such as drags or held steppers emit intermediate updates and report one non-cancelable `OnCommit` when the interaction finishes. Long-running actions use `primitive.Action` (`AsyncAction`), keeping the trigger busy, pending, and focusable until `done(err)` runs.

### Overlays and layer stack

Modal dialogs, alert dialogs, popovers, menus, drawers, tooltips, hover cards, and popup lists share `internal/overlay` on top of `core.Overlay` and `behavior.LayerStack`. The shared kernel enforces modality (`Modal`, `TrapFocus`, `None`), nested parent-child dismissal, top-down Escape handling, anchored placement with collision flipping, sheet presentation with swipe-to-dismiss, and enter/exit motion phases (`starting-style` / `ending-style`). `toast` manages its own top-level `core.Overlay` region so notifications never steal focus from modal dialogs.

### Form and field participation

`field.Root` provides labels, descriptions, errors, names, constraints, and disabled/read-only/invalid states down the scope tree through `primitive.FieldContext`. Value controls register themselves with the enclosing `form.Root` via `primitive.FormContext`. Submitting a form validates all enabled controls in tree order, exposes errors only after a submit attempt, focuses the first invalid control on failure, and resets registered controls with `ReasonReset`.

### Agent runtime and safety

`agent.New` installs a per-graph `agent.Bridge` in scope context via `core.NewKey`. Mounted components register automatically through `primitive.Component` and are ordered by tree order (`core.Ref.Before`).

Declarative wrappers enforce boundaries: `Section` builds disambiguating paths (`"Section > Label"`), `Secret` redacts values, `Hidden` excludes subtrees, and `Confirm` requires `Options.Allow`. When `Act` or `ActAsync` targets a closed region, the bridge walks `Reveals` from outermost to innermost container before acting.

## Data and state

- `primitive.Preference[T]` and `primitive.ColorScheme` persist user choices in NSGo application storage and sync updates across windows with `ReasonStorageSync`.
- `pkg/resizable` persists panel layouts under `nsgo.resizable.<id>` in application storage when `AutoSaveID` is configured.
- All other component state, focus tracking, overlay layers, undo stacks, and agent bridge history live in memory for the lifetime of their `*core.Scope`.

## Verification

- **Automated headless suite:** `go tool nsgo check` and `go tool nsgo test ./...` run without a display server. `pkg/contract` verifies WAI-ARIA patterns, RTL mirroring, focus movement, announcements, change reasons/sources, and agent readiness.
- **Strict pattern checks:** Contract checks go beyond authoring-practice minimums, requiring Home/End in listboxes, tabs, and toolbars, named tab lists, and modal marking on modal dialogs and sheets.
- **Executable skill snippets:** `internal/skilldocs` compiles and tests the Go examples in `skills/nsgo-ui/`, and `TestSnippetsMatchSkill` fails if the skill documentation drifts from tested code.
- **Manual and on-device review:** Native file drops, clipboard paste, folder pickers, touch drag/fling, pinch zoom, and OS accessibility announcements require verification on macOS, Linux (Wayland), Windows 11, and Android.
- **Platform behaviors:** macOS `NSButton` clicks do not take focus (`KeepFocus` applies to keyboard activation); desktop drops deliver file lists only on drop; touch-only gestures fall back to wheel, buttons, or keys on mouse-only desktops.
