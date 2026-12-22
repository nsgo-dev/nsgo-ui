<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset="../../.github/banner/zh-light.webp">
    <img alt="nsgo-ui — 面向 NSGo 的无头 UI 组件、交互原语与语义 Agent 桥接" src="../../.github/banner/zh-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://nsgo.dev/zh/ui/"><img alt="官网" src="https://img.shields.io/badge/%E5%AE%98%E7%BD%91-nsgo.dev%2Fzh%2Fui-0969da"></a>
  <a href="https://nsgo.dev/sponsors/"><img alt="赞助" src="https://img.shields.io/badge/%E8%B5%9E%E5%8A%A9-nsgo.dev-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  <a href="https://github.com/vercel-labs/ui">Vercel UI SDK</a> 的 <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> 移植版本：无头 UI 组件库、可组合交互原语、进程内语义 Agent 桥接与契约测试工具。纯基于 NSGo 公开 API 构建，零额外运行时依赖。
</p>

## 安装

需要 Go 1.27+ 与 [NSGo](https://github.com/nsgo-dev/nsgo) 模块。

```sh
go get github.com/nsgo-dev/nsgo-ui
```

## 使用

在根组件中安装 `agent.Bridge`，然后使用 `pkg/nsgoui` 视觉包装控件或 `pkg/` 下的无头组件组合界面：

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

可通过 `go doc -all github.com/nsgo-dev/nsgo-ui/pkg/<name>` 查看任意包的完整 API（如 `pkg/tabs`、`pkg/dialog`、`pkg/behavior`、`pkg/primitive`、`pkg/agent`、`pkg/contract`），或在 [`examples/playground`](../../examples/playground) 中体验全部已交付的组件与行为原语。

## 文档

- [官网与文档](https://nsgo.dev/zh/ui/)：快速开始、组合与样式、组件目录、自定义原语、Agent 桥接与契约测试指南。
- [Agent 技能](../../skills/nsgo-ui/SKILL.md)：面向 AI 编程代理的选型路由与约定，按需参考位于 [`skills/nsgo-ui/references/`](../../skills/nsgo-ui/references/build-interface.md)。可将 `skills/nsgo-ui` 复制到代理的技能目录（例如 `.claude/skills/nsgo-ui`）。
- [架构设计](../../ARCHITECTURE.md)：代码目录职责、设计边界、核心流程与验证体系。
- [更新日志](../../CHANGELOG.md)：当前版本的发布说明；历史版本见 [GitHub Releases](https://github.com/nsgo-dev/nsgo-ui/releases)，后续规划见 [GitHub Issues](https://github.com/nsgo-dev/nsgo-ui/issues)。

## 开发

在仓库根目录运行检查、无头测试与交互演示场：

```sh
go tool nsgo check
go tool nsgo test ./...
go tool nsgo dev examples/playground
```

修改代码前请先阅读 [ARCHITECTURE.md](../../ARCHITECTURE.md)，协作与文档规则见 [AGENTS.md](../../AGENTS.md)。

## 赞助

<a href="https://blacksmith.sh"><img src="../../.github/sponsors/blacksmith-powered-wob.png" alt="CI powered by Blacksmith" width="300"></a>

## 许可证

采用 Apache License 2.0 许可，完整条款见 [LICENSE](../../LICENSE)。除非另有明确声明，任何有意提交以纳入本项目的贡献均默认按 Apache-2.0 许可，不附加额外条款或条件。
