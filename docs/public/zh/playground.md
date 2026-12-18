---
title: 演示场与示例
description: 运行交互演示场、通过 go doc 查阅包 API，以及使用随仓分发的 AI 编程代理技能。
group: 参考
order: 30
---

仓库在 `examples/playground` 中提供了完整的交互工作区，涵盖全部内置组件、交互原语、值工具包与 `agent.Bridge` 能力。

## 运行演示场

在仓库根目录执行：

```sh
go tool nsgo dev examples/playground
```

演示场按表单、导航、弹层、集合、日期、展示与布局、专业控件（拾色器、图片裁剪、瀑布时间轴、触发菜单）以及 `pkg/behavior` 原语分区组织。

内置的 Agent 控制台（`examples/playground/console.go`）通过 `agent.Bridge` 驱动所有分区，完整展示快照、查询、批量操作、人工审批弹窗、历史步进、按来源撤销、暂存预览与慢异步操作。

## 运行无头测试套件

`examples/playground` 中的每个分区都配有基于 `pkg/contract` 的无头测试（`*_test.go`）。在仓库根目录运行检查与测试：

```sh
go tool nsgo check
go tool nsgo test ./...
```

请始终通过 `go tool nsgo test ./...` 而不是直接运行 `go test ./...`，因为 NSGo 的自动化与 UI 快照钩子运行在 `nsgo test` 测试框架内。

## 查阅包 API

每个包都在 Go 文档注释中记录了导出的类型、字段、状态与 Agent 操作：

```sh
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/tabs
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/agent
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/behavior
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/primitive
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/contract
```

## 使用 AI 编程代理技能

NSGo UI 在 `skills/nsgo-ui/` 下随仓分发编程代理技能（`SKILL.md` 及 `skills/nsgo-ui/references/` 下的专题参考），并由 `internal/skilldocs` 中的可执行代码片段测试保持同步。

将 `skills/nsgo-ui` 复制到你的编程代理技能目录（例如 `.claude/skills/nsgo-ui`），即可让代理准确选型组件包、遵循样式契约、接入 `agent.Bridge` 安全包装器并编写 `pkg/contract` 测试。
