---
title: Playground and examples
description: Run the interactive playground, inspect package APIs with go doc, and use the shipped AI coding agent skill.
group: Reference
order: 30
---

The repository includes an interactive workspace in `examples/playground` exercising every shipped component, interaction primitive, value package, and `agent.Bridge` feature.

## Run the playground

From the repository root:

```sh
go tool nsgo dev examples/playground
```

The playground groups demos into forms, navigation, overlays, collections, dates, display and layout, specialist controls (color picker, image cropper, waterfall, trigger menu), and `pkg/behavior` primitives.

Its built-in Agent Console (`examples/playground/console.go`) drives every section through `agent.Bridge` with snapshots, queries, batch actions, approval prompts, history stepping, source-filtered undo, staged previews, and slow actions.

## Run the headless test suite

Every playground section has a headless test (`*_test.go`) verified with `pkg/contract`. Run the repository checks and test suite from the root:

```sh
go tool nsgo check
go tool nsgo test ./...
```

Always run tests with `go tool nsgo test ./...` rather than plain `go test ./...`, because NSGo's automation and UI snapshot hooks run inside the `nsgo test` harness.

## Inspect package APIs

Every package documents its exported types, fields, states, and agent actions in Go doc comments:

```sh
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/tabs
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/agent
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/behavior
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/primitive
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/contract
```

## Use the AI coding agent skill

NSGo UI ships an agent skill under `skills/nsgo-ui/` (`SKILL.md` and references under `skills/nsgo-ui/references/`), backed by executable snippet tests in `internal/skilldocs`.

Copy `skills/nsgo-ui` into your coding agent's skills directory (for example `.claude/skills/nsgo-ui`) so agents pick the right packages, follow the styling contract, wire `agent.Bridge` safety wrappers, and write `pkg/contract` tests.
