---
title: 简介
description: NSGo UI 提供哪些能力、各包如何分层协作，以及从哪里开始。
order: 1
---

NSGo UI 是 [Vercel UI SDK](https://github.com/vercel-labs/ui) 的 [NSGo](https://nsgo.dev/zh/) 移植版本，为 NSGo 应用提供无头 UI 组件、交互原语、进程内语义 Agent 桥接与 WAI-ARIA 契约测试。它只使用 NSGo 公开 API，零额外运行时依赖。

在根组件中安装 `agent.Bridge`，然后使用 `pkg/nsgoui` 包装控件或 `pkg/` 下的无头组件组合界面：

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

无头组件本身不绘制外观。为每个部件传入自己的 `core.View`，并用 NSGo 样式类、样式对象与 `data-*` 状态控制视觉效果。

## 包的分层

| 路径 | 职责 |
| --- | --- |
| `pkg/value/*` | 纯值计算工具（`number`、`text`、`color`、`image`、`date`），不依赖 Scope 生命周期 |
| `pkg/behavior` | 归属 Scope 的交互原语（焦点、选择、拖放、手势、弹层、列表、画布） |
| `pkg/primitive` | 组件装配内核：状态、输入来源追踪、异步操作、控制器、样式钩子、表单与 Agent 注册 |
| `pkg/agent` | 按视图树隔离的进程内语义桥接（`Snapshot`、`Query`、`Act`、`ActAsync`、`Observe`、`History`、`StageChanges`、`Tools`、`RegisterMCP`） |
| `pkg/<component>` | 56 个基于 `pkg/behavior` 和 `pkg/primitive` 组合而成的无样式多部件无头组件 |
| `pkg/nsgoui` | 与 `nsgo/ui` 外观一致且内置 Agent 能力的视觉包装控件（`Button`、`Input`、`Switch`、`Checkbox`、`Select[T]`、`Slider`） |
| `pkg/contract` | 基于 `nsgo/nsgotest` 的无头 WAI-ARIA 模式、RTL、焦点、播报与 Agent 就绪度验证工具 |

## 从哪里开始

1. [快速开始](getting-started.md)：将 `github.com/nsgo-dev/nsgo-ui` 加入 NSGo 应用，搭建界面并运行测试。
2. [组合与样式](composition-and-styling.md)：传入自定义视图、管理状态，并用 `data-*` 状态为部件着色。
3. [组件](components.md)：浏览 `pkg/nsgoui` 包装控件与全部 56 个无头组件包。
4. [原语与行为](primitives-and-behaviors.md)：使用 `pkg/primitive`、`pkg/behavior` 与 `pkg/value/*` 组装自定义控件。
5. [Agent 桥接](agent-bridge.md)：接入 `agent.Bridge`、安全包装器、历史撤销、暂存预览、MCP 与 LLM 工具调用。
6. [契约测试](contract-testing.md)：在无头测试中验证键盘模式、RTL 镜像与 Agent 就绪度。
7. [演示场与示例](playground.md)：运行 `examples/playground` 并用 `go doc` 查阅各包完整 API。

所有导出类型与字段见 [Go 参考文档](https://pkg.go.dev/github.com/nsgo-dev/nsgo-ui)。
