---
title: Introduction
description: What NSGo UI provides, how its packages layer together, and where to start.
order: 1
---

NSGo UI is an [NSGo](https://nsgo.dev/) port of [Vercel's UI SDK](https://github.com/vercel-labs/ui), bringing headless UI components, interaction primitives, an in-process semantic agent bridge, and WAI-ARIA contract tests to NSGo apps. It uses only NSGo's public APIs with zero extra runtime dependencies.

Install an `agent.Bridge` in your root component, then compose screens from `pkg/nsgoui` wrappers or unstyled components under `pkg/`:

```go
package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
)

func App(cx *core.Scope) core.Node {
	_ = agent.New(cx, agent.Options{})
	name := core.NewSignal(cx, "")
	return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
		agent.Section{Label: "Project", Children: []core.Node{
			field.Root{
				Label: "Project name",
				View: core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
					field.Label{},
					nsgoui.Input{Value: name.Get, OnChange: name.Set},
				}},
			},
		}},
	}}
}
```

Headless components draw nothing on their own. Pass your own `core.View` to each part and style it with NSGo classes, styles, and `data-*` states.

## Package layers

| Path | Responsibility |
| --- | --- |
| `pkg/value/*` | Pure value helpers (`number`, `text`, `color`, `image`, `date`) with no scope ownership |
| `pkg/behavior` | Scope-owned interaction primitives (focus, selection, drag-and-drop, gestures, popups, lists, canvas) |
| `pkg/primitive` | Component assembly kernel: state, input provenance, async actions, controllers, styling hooks, forms, and agent registration |
| `pkg/agent` | Per-graph semantic runtime bridge (`Snapshot`, `Query`, `Act`, `ActAsync`, `Observe`, `History`, `StageChanges`, `Tools`, `RegisterMCP`) |
| `pkg/<component>` | 56 unstyled multi-part headless components composed from `pkg/behavior` and `pkg/primitive` |
| `pkg/nsgoui` | Agent-ready visual wrappers (`Button`, `Input`, `Switch`, `Checkbox`, `Select[T]`, `Slider`) matching `nsgo/ui` |
| `pkg/contract` | Headless WAI-ARIA pattern, RTL, focus, announcement, and agent-readiness verification over `nsgo/nsgotest` |

## Where to start

1. [Get started](getting-started.md): add `github.com/nsgo-dev/nsgo-ui` to an NSGo app, build a screen, and test it.
2. [Composition and styling](composition-and-styling.md): pass your own views, manage state, and style parts with `data-*` states.
3. [Components](components.md): browse `pkg/nsgoui` wrappers and all 56 headless component packages.
4. [Primitives and behaviors](primitives-and-behaviors.md): build custom controls with `pkg/primitive`, `pkg/behavior`, and `pkg/value/*`.
5. [Agent bridge](agent-bridge.md): wire `agent.Bridge`, safety wrappers, history, staged previews, MCP, and LLM tools.
6. [Contract testing](contract-testing.md): verify keyboard patterns, RTL mirroring, and agent readiness in headless tests.
7. [Playground and examples](playground.md): run `examples/playground` and inspect package APIs with `go doc`.

The [Go reference](https://pkg.go.dev/github.com/nsgo-dev/nsgo-ui) lists every exported type and field.
