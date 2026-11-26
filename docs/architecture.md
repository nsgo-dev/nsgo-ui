# 架构设计

## 技术栈与交付形态

- **语言与平台**：Go（1.27+），基于 `github.com/nsgo-dev/nsgo` 公开 API（`core`、`ui`、`automation`、`nsgotest`）。
- **交付方式**：标准 Go Module（`github.com/oneo-me/nsgo-ui`），通过 `go get` 引入；仓库内同时维护面向 AI Agent 的技能文档目录 `skills/nsgo-ui/`。
- **依赖约束**：零额外第三方运行时依赖；所有自动化验证基于 `go tool nsgo check` 与 `go tool nsgo test ./...` 无头执行。

## 分层架构

```mermaid
flowchart TD
    App["NSGo 应用与自定义组件"]
    Skill["skills/nsgo-ui (Agent 技能与文档)"]
    Play["examples/playground (演示与 Agent Console)"]

    subgraph NSGoUI["nsgo-ui 模块"]
        Controls["根包 nsgoui (nsgo/ui 语义包装)"]
        Components["无头复合组件 (Tabs / Dialog / Menu / ...)"]
        Primitive["primitive (统一状态、部件与语义组装内核)"]
        Behavior["behavior (作用域交互行为原语)"]
        Agent["agent (进程内语义 Bridge、安全边界、MCP)"]
        Contract["contract (WAI-ARIA / RTL / Agent 契约测试)"]
    end

    subgraph NSGo["NSGo 公开 API"]
        Core["nsgo/core (Scope / Signal / Focus / RTL)"]
        UI["nsgo/ui"]
        Auto["nsgo/automation"]
        Test["nsgo/nsgotest"]
    end

    App --> Controls
    App --> Components
    App --> Primitive
    App --> Behavior
    App --> Agent
    Play --> NSGoUI
    Skill -.指导使用.-> NSGoUI

    Controls --> Agent
    Controls --> UI
    Components --> Primitive
    Components --> Behavior
    Components --> Agent
    Primitive --> Behavior
    Primitive --> Agent
    Primitive --> Core
    Behavior --> Core
    Agent --> Core
    Agent --> Auto
    Contract --> Agent
    Contract --> Test
```

## 模块职责

| 模块 | 路径 | 职责与依赖边界 |
| --- | --- | --- |
| 交互行为原语 | `behavior/` | 单一职责的交互控制器（焦点漫游、焦点恢复、前缀输入定位、弹层状态与关闭、二维网格、输入历史、单/多选、折叠披露、快捷键等）。全部绑定 `*core.Scope` 生命周期，**仅依赖 `nsgo/core`**。 |
| 组件组装内核 | `primitive/` | 提供受控/非受控状态管理、变更详情（原因/来源/取消）、部件（Parts）绑定及 `agent` 自动注册与变更派发，统一内置组件与自定义组件的编写形状。 |
| 语义运行时 | `agent/` | 基于 `core.NewKey` 在 Scope 树上挂载每图独立的 `Bridge`，提供 `Snapshot`、`Query`、`Act`、`Observe`、`Tools`、`CallTool` 与 `RegisterMCP`；提供 `Section`、`Confirm`、`Secret`、`Hidden` 声明式包装和 `Source` 变更来源追踪。 |
| 基础控件包装 | 根包 `nsgoui`（`controls.go` 等） | 为 `nsgo/ui` 常用视觉控件（`Button`、`Input`、`Switch`、`Checkbox`、`Select[T]`、`Slider`）提供零入侵的 Agent 语义包装。 |
| 无头复合组件 | 独立组件包（待组装内核落地时定型） | 无样式、分部件的复合控件（如 `Tabs`、`Dialog`、`Popover`、`Menu`、`Listbox`、`Combobox` 等），全部由 `behavior` + `primitive` 组合实现。 |
| 契约测试 | `contract/` | 封装在 `nsgo/nsgotest` 之上的无头测试辅助：`CheckPattern`（WAI-ARIA 角色与键盘）、`CheckRTL`（RTL 方向镜像）、`CheckAgentReady`（命名完整性、隐私脱敏、隐藏屏蔽与确认拦截）。 |
| Agent 技能与演示 | `skills/nsgo-ui/`、`examples/playground/` | `skills/nsgo-ui/` 存放面向 AI Agent 的任务路由与按需参考文档；`examples/playground/` 提供可运行的交互演示与 Agent Console。 |

## 核心数据与状态流

1. **作用域所有权**：每个行为实例、部件绑定与 `agent` 注册记录均依附于传入的 `*core.Scope`，在节点卸载时通过 `cx.Cleanup` 自动清理，避免跨树污染与泄漏。
2. **受控与非受控统一**：组件状态支持传入默认值（内部 `core.Signal` 持有）或外部 getter + 回调；所有状态变化携带触发原因与来源（`SourceUser` / `SourceAgent` / `SourceProgrammatic`）。
3. **语义与安全闭环**：
   - 组件通过 `agent.Register` 暴露只读状态、选项列表、可执行动作与 `Reveals` 展开能力。
   - `agent.Section` 沿 Scope 向下累加分区路径，支持 `"Section > Label"` 消歧定位。
   - `agent.Secret` 自动从 `Snapshot` 与 `Observe` 中移除值（只写不可读）；`agent.Hidden` 彻底屏蔽子树；`agent.Confirm` 在无 `Options.Allow` 放行时拒绝执行并返回 `needs_confirmation`。
4. **文档序与可见性**：焦点组与语义快照均通过 `core.Ref.Before` 按实际渲染树顺序排序，通过 `Ref.Bounds()` 或显式 `Visible` 判定可见性。

## 开发与验证

```sh
go tool nsgo check
go tool nsgo test ./...
go tool nsgo dev examples/playground
```
