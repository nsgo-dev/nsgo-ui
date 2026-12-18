---
title: Agent 桥接
description: 通过进程内 API、MCP 或 LLM 工具调用将已挂载的 NSGo UI 控件安全暴露给 AI Agent。
group: 指南
order: 23
---

`pkg/agent` 为已挂载的 NSGo UI 控件提供进程内语义运行时桥接（`agent.Bridge`）。每个 `pkg/nsgoui` 包装控件、无头组件和 `primitive.Component` 都会按视图树顺序自动注册。

## 安装桥接器

在根组件返回子节点之前调用 `agent.New`：

```go
func NewBridge(cx *core.Scope, approve func(agent.Action) bool) *agent.Bridge {
	bridge := agent.New(cx, agent.Options{
		Allow: func(ctx context.Context, a agent.Action) (bool, error) {
			return a.Confirm == "" || approve(a), nil
		},
	})
	if err := bridge.RegisterMCP(cx); err != nil {
		log.Print(err)
	}
	bridge.Observe(func(c agent.Change) {
		log.Printf("[%s] %s %q.%s", c.Source, c.Component, c.Label, c.Key)
	})
	return bridge
}
```

- `Options.Allow(ctx, action)` 在修改步骤与容器 `reveal` 前运行；返回 `false` 会以 `refused` 中止。
- 当 `Allow` 为 nil 时，`agent.Confirm` 内的操作会以 `needs_confirmation` 失败。
- 在已有注册表的 Scope 上再次调用 `agent.New` 会复用该注册表，方便测试或多个桥接器共享同一棵组件树。

## 保护敏感控件

| 包装器 | 作用 |
| --- | --- |
| `agent.Section{Label}` | 将控件归入命名路径（如 `"Profile > Email"`），区分重名标签；`agent.ProvideSection` 不增加视图节点。 |
| `agent.Secret` | 允许写入但禁止读取：对 `Snapshot`、`Observe` 与 `ActResult.Changes` 脱敏，并拒绝 `expect`。 |
| `agent.Hidden` | 将整棵子树从 `Snapshot`、`Query`、`Act` 与 `Observe` 中完全排除。 |
| `agent.Confirm{Message}` | 子树内所有操作均需 `Options.Allow` 批准，并将 `Message` 传入 `action.Confirm`。 |

```go
agent.Section{Label: "Profile", Children: []core.Node{
	nsgoui.Input{Label: "Email", Value: email.Get, OnChange: email.Set},
}},
agent.Secret{Children: []core.Node{
	nsgoui.Input{Label: "API token", Value: token.Get, OnChange: token.Set},
}},
agent.Hidden{Children: []core.Node{
	nsgoui.Button{Label: "Copy recovery code", Text: "Copy", OnPress: copyCode},
}},
agent.Confirm{Message: "Deletes the account", Children: []core.Node{
	deleteAccountDialog,
}},
```

## 快照、查询与执行

在应用的视图树协程中（事件回调、`cx.Post`，或测试中的 `app.Post`）调用 `Snapshot`、`Query`、`Act` 与 `ActAsync`：

```go
res := bridge.Act(context.Background(), []agent.Step{
	{Ref: "Profile > Email", Action: "setValue", Args: []any{"grace@example.com"}},
	{Ref: "Profile > Email", Action: "expect", Args: []any{"grace@example.com"}},
	{Ref: "API token", Action: "setValue", Args: []any{"tok-123"}},
})
```

- **引用解析：** 按快照 ID（`"c3"`）、标签、路径（`"Settings > Billing > Auto renew"`）或类型定位控件；重名冲突返回 `ambiguous`。
- **自动展开：** 操作关闭的标签页、折叠区或弹层内的控件时，桥接器会按从外到内顺序自动展开容器。
- **异步步骤与审批：** 使用 `bridge.ActAsync(ctx, steps, done)` 等待慢 `OnAction`，并在独立协程中执行 `Options.Allow`。
- **分页查询：** `Snapshot` 默认内联上限为 `Options.MaxSnapshot`（100）；使用 `Query(agent.QueryParams{Text, Kind, Within, From, Limit})` 搜索或分页。

## 撤销与暂存变更

- **历史记录：** `agent.NewHistory(bridge, agent.HistoryOptions{})` 记录用户、Agent 与程序提交的变更；用 `Seek(n)` 步进，或 `UndoSource(agent.SourceAgent)` 仅撤销 Agent 修改。
- **暂存预览：** `agent.StageChanges(ctx, bridge, changes)` 将预览值应用到真实控件，调用 `Revert(ctx)` 按逆序还原此前的值。

## 连接外部 Agent

- **MCP：** `bridge.RegisterMCP(cx)` 为 `nsgo mcp` 注册 `ui_snapshot`、`ui_query` 与 `ui_act`，可在 `nsgo dev` 下直接操作界面。
- **LLM 工具：** `bridge.Tools()` 返回上述三个工具的 JSON Schema `ToolDef`，通过 `bridge.CallTool(ctx, name, rawArgs)` 分发调用：

```go
tools := bridge.Tools()
res, err := bridge.CallTool(
	context.Background(),
	"ui_act",
	json.RawMessage(`{"steps":[{"ref":"Delete account","action":"open"}]}`),
)
```
