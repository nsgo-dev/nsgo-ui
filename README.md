<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset=".github/banner/en-light.webp">
    <img alt="nsgo-ui — Headless UI components, interaction primitives, and semantic agent bridge for NSGo" src=".github/banner/en-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://nsgo.dev/ui/"><img alt="Website" src="https://img.shields.io/badge/Website-nsgo.dev%2Fui-0969da"></a>
  <a href="https://nsgo.dev/sponsors/"><img alt="Sponsors" src="https://img.shields.io/badge/Sponsors-nsgo.dev-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  An <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> port of <a href="https://github.com/vercel-labs/ui">Vercel's UI SDK</a>: headless UI components, composable interaction primitives, an in-process semantic agent bridge, and contract testing helpers. Built purely on NSGo public APIs with zero extra runtime dependencies.
</p>

## Install

Requires Go 1.27+ and an [NSGo](https://github.com/nsgo-dev/nsgo) module.

```sh
go get github.com/nsgo-dev/nsgo-ui
```

## Usage

Install an `agent.Bridge` in your root component, then compose screens from `pkg/nsgoui` wrappers or unstyled headless packages under `pkg/`:

```go
package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
)

func App(cx *core.Scope) core.Node {
	_ = agent.New(cx)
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

Inspect any package's full API with `go doc -all github.com/nsgo-dev/nsgo-ui/pkg/<name>` (for example, `pkg/tabs`, `pkg/dialog`, `pkg/behavior`, `pkg/primitive`, `pkg/agent`, or `pkg/contract`), or explore every shipped component and behavior in [`examples/playground`](examples/playground).

## Documentation

- [Website & Guides](https://nsgo.dev/ui/): getting started, composition and styling, component catalog, custom primitives, agent bridge, and contract testing.
- [Agent skill](skills/nsgo-ui/SKILL.md): task router and conventions for AI coding agents, with focused references under [`skills/nsgo-ui/references/`](skills/nsgo-ui/references/build-interface.md). Copy `skills/nsgo-ui` into your agent's skills directory (for example, `.claude/skills/nsgo-ui`).
- [Architecture](ARCHITECTURE.md): package map, boundaries, core flows, and verification model.
- [Changelog](CHANGELOG.md): release notes for the current release; see [GitHub Releases](https://github.com/nsgo-dev/nsgo-ui/releases) for published history and [GitHub Issues](https://github.com/nsgo-dev/nsgo-ui/issues) for planned work.

## Development

Run checks, headless tests, and the interactive playground from the repository root:

```sh
go tool nsgo check
go tool nsgo test ./...
go tool nsgo dev examples/playground
```

Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code and [AGENTS.md](AGENTS.md) for repository working rules.

## Sponsors

<a href="https://blacksmith.sh"><img src=".github/sponsors/blacksmith-powered-wob.png" alt="CI powered by Blacksmith" width="300"></a>

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) for the full text. Unless you explicitly state otherwise, any contribution intentionally submitted for inclusion in this work is licensed under Apache-2.0, without additional terms or conditions.
