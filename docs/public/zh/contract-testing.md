---
title: 契约测试
description: 使用 pkg/contract 在无头测试中验证 WAI-ARIA 键盘模式、RTL 镜像、数据状态、无障碍播报与 Agent 就绪度。
group: 指南
order: 24
---

`pkg/contract` 会像键盘用户、屏幕阅读器与 AI Agent 一样驱动已挂载的无头 `nsgotest.App`，并通过 `testing.TB` 报告契约违规。运行测试：

```sh
go tool nsgo test ./...
```

## 编写契约测试

在传给 `nsgotest.Start`（搭配 `contract.Desktop`）的根函数中创建 `agent.Bridge`，并用 `"id:<TestID>"` 选择部件：

```go
func TestCustomComponents(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Custom(cx)
	}, contract.Desktop)

	stars := contract.PatternOptions{
		Items: []string{"id:star-1", "id:star-2", "id:star-3", "id:star-4", "id:star-5"},
	}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, stars)
	contract.CheckRTL(t, app, stars)
	contract.CheckPattern(t, app, contract.PatternDisclosure, contract.PatternOptions{
		Trigger: "id:network",
		Content: "id:network-body",
	})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Rating", "Network"},
		HiddenLabels:   []string{"Proxy"},
		Components: []contract.ComponentCheck{
			{Ref: "Rating", Kind: "rating", Actions: []string{"setValue"}, Items: []string{"1", "2", "3", "4", "5"}},
			{Ref: "Network", Kind: "expander", State: map[string]any{"open": false}, Actions: []string{"setOpen", "toggle"}},
		},
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Proxy", Action: "setValue", Args: []any{"10.0.0.1"}},
			Shown: []string{"id:network-body"},
		}},
	})
}
```

## 校验 WAI-ARIA 模式

`contract.CheckPattern` 执行严格的 WAI-ARIA 键盘与角色校验，包括列表框、标签页与工具栏的 `Home`/`End` 键、具名标签列表，以及模态对话框、抽屉与表单的模态角色。

| 类别 | 模式 |
| --- | --- |
| 选择与导航 | `PatternTabs`、`PatternRadioGroup`、`PatternToolbar`、`PatternSwitch`、`PatternCheckbox`、`PatternToggleButton`、`PatternToggleGroup`、`PatternSegmented`、`PatternPagination`、`PatternNavigationDisclosure`、`PatternCarousel`、`PatternFeed` |
| 折叠与弹层 | `PatternDisclosure`、`PatternAccordion`、`PatternDialog`、`PatternAlertDialog`、`PatternPopover`、`PatternDrawer`、`PatternTooltip`、`PatternHoverCard`、`PatternToastRegion` |
| 菜单与列表 | `PatternMenu`、`PatternNestedMenu`、`PatternSubmenu`、`PatternMenuCheckItems`、`PatternSheetMenu`、`PatternMenubar`、`PatternListbox`、`PatternCombobox`、`PatternSelect`、`PatternCommand`、`PatternTriggerMenu`、`PatternTree`、`PatternTreeGrid` |
| 输入、范围与日期 | `PatternFormControl`、`PatternSlider`、`PatternMultiThumbSlider`、`PatternSpinButton`、`PatternSpinButtonSegments`、`PatternDateGrid`、`PatternDatePickerDialog`、`PatternOTP`、`PatternTokenInput` |
| 反馈与布局 | `PatternProgress`、`PatternMeter`、`PatternWindowSplitter` |

## 校验 RTL 与 Agent 就绪度

- **`contract.CheckRTL(t, app, opts)`：** 验证水平复合控件在 RTL 下镜像布局与方向键，随后恢复 LTR（独立 Tab 停靠点可设 `LayoutOnly: true`）。
- **`contract.CheckAgentReady(t, app, bridge, opts)`：** 验证 `RequiredLabels`、`SecretLabels`、`HiddenLabels`、`ConfirmSteps`、`Components` 与 `Reveals`。
- **`contract.CheckFocus(t, app, selector)`：** 断言目标视图持有焦点（例如 `FocusRecovery` 删除项之后）。

## 检查状态、变更与播报

| 工具 | 用途 |
| --- | --- |
| `contract.NewDataProbe(cx)` | 在渲染阶段记录 `data-*` 状态，用 `probe.CheckData(t, app, sel, want, absent...)` 断言 |
| `contract.Changes(app, bridge)` | 记录已提交变更，用 `Expect` 按顺序校验 `Label`、`Key`、`After`、`Reason` 与 `Source` |
| `contract.Announced(t, app, want...)` | 校验自上次调用以来的屏幕阅读器播报内容 |
| `contract.Drag(app, sel, target)` | 按距离（`contract.By(point)`）或目标视图（`contract.To(selector)`）执行拖拽 |
| `contract.SetPlatform(app, p)` | 在 `PlatformApple` 与 `PlatformOther` 之间切换，验证平台快捷键文案（`⌘K` 与 `Ctrl+K`） |

```go
changes := contract.Changes(app, bridge)
app.Focus("id:list")
app.Key("right")
changes.Expect(t, contract.ChangeCheck{
	Label:  "Layout",
	Key:    "value",
	After:  "grid",
	Reason: "listNavigation",
	Source: "keyboard",
})
```

## 遵循测试约定

- 在 `app.Post` 内调用 `bridge.Act`，随后调用 `app.Settle()`，在 `Post` 外部断言结果（不要在 `app.Post` 内调用 `t.Fatal`）。
- 查找可见视图使用 `app.Find`；检查保持挂载的隐藏内容（`Props.ElementsHidden`）使用 `app.FindMounted`。
- 同一个 `nsgotest.App` 仅在当前测试协程中使用；多个用例顺序执行，不要在并行子测试中共享同一个 `app`。
