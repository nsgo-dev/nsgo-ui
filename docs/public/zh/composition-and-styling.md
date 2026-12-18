---
title: 组合与样式
description: 为无头部件传入自定义视图、管理状态与操作、使用数据状态设置样式，以及控制折叠内容。
group: 指南
order: 20
---

无头组件负责状态、焦点、键盘导航、无障碍语义与 Agent 注册，而你的视图负责布局与样式。通过具名 `View` 字段传入元素，并用 NSGo 样式类与 `data-*` 状态着色：

```go
tabs.Root{
	Value:         tab.Get,
	OnValueChange: func(v string, _ *primitive.Details) { tab.Set(v) },
	View: core.View{Label: "Settings", Children: []core.Node{
		tabs.List{View: core.View{Class: "flex-row gap-2", Children: []core.Node{
			tabs.Tab{
				Value: "general",
				View:  core.View{Class: "px-3 py-1.5 data-selected:font-semibold", Children: []core.Node{core.Text{Content: "General"}}},
			},
			tabs.Tab{
				Value: "alerts",
				View:  core.View{Class: "px-3 py-1.5 data-selected:font-semibold", Children: []core.Node{core.Text{Content: "Alerts"}}},
			},
		}}},
		tabs.Panel{Value: "general", View: core.View{Children: []core.Node{core.Text{Content: "General settings"}}}},
		tabs.Panel{Value: "alerts", View: core.View{Children: []core.Node{core.Text{Content: "Alert settings"}}}},
	}},
}
```

## 传入自定义视图

组件部件通过具名字段接收调用方元素——通常为 `View core.View`（`combobox.Input` 接收 `core.Input`，`combobox.Content` 接收 `core.Overlay`，`progress.Value` 与 `meter.Value` 接收 `core.Text`）。

- 切勿在自定义组件结构体中匿名嵌入 `core.View`，否则 NSGo 会将其当作普通视图挂载并跳过 `Render`。
- 弹层根组件（`dialog.Root`、`alertdialog.Root`、`popover.Root`、`menu.Root`、`drawer.Root`）自身不渲染元素；将 `Label` 与 `Children` 写在 Root 上，并把 `Trigger` 放在 `Content` 之前。

## 管理状态与操作

值控件使用 `Value`、`DefaultValue` 与 `OnValueChange`（或 `Checked`/`Pressed` 变体）；折叠与弹层控件使用 `Open`、`DefaultOpen` 与 `OnOpenChange`。传入 `Value` 或 `Open` 即为受控模式，回调必须写回新值。

每个变更回调都会收到 `(value, *primitive.Details)`：

- `details.Cancel()` 可否决本次变更。
- `details.Reason` 说明触发原因（`behavior.ReasonItemPress`、`ReasonEscapeKey`、`ReasonImperative`）；`details.IsDismissal()` 匹配关闭类操作。
- `details.Source` 标识输入来源（`SourceKeyboard`、`SourceMouse`、`SourceTouch`、`SourcePen`、`SourceVirtual`、`SourceAgent` 或 `SourceProgrammatic`）。

| 机制 | 用途 |
| --- | --- |
| `OnValueCommit` | 在拖动或长按结束时触发一次，不可取消，适合持久化或校验。 |
| `Controller` | `primitive.NewStateController[T]()` 用于外部读写状态；弹层控制器（`dialog.NewController()`）支持 `Open(payload, done)`。 |
| `OnAction` | 按钮、菜单项、弹层关闭与 toast 的异步操作；完成后调用一次 `done(err)`，期间保持忙碌态并与 `bridge.ActAsync` 协同。 |

## 使用数据状态设置样式

每个部件都会输出 `data-slot`（`<component>-<part>`，根部件为 `<component>`）与 `data-*` 状态（`primitive.Data*`）。叶级原生视图（`core.Input`、`core.Scroll`、`core.Text`、`core.Image`）不承载部件状态，由外层包装部件代为输出。

| 类别 | 示例 |
| --- | --- |
| 布尔状态 | `open`、`closed`、`checked`、`unchecked`、`indeterminate`、`selected`、`highlighted`、`pressed`、`disabled`、`readonly`、`required`、`invalid`、`valid`、`filled`、`focused`、`dragging`、`pending`、`expanded`、`loading`、`empty`、`nested`、`popup-open` |
| 动效阶段 | `starting-style`（入场首帧）、`ending-style`（离场过渡） |
| 带值状态 | `orientation=horizontal`、`side=top`、`align=start`、`activation-direction=left`、`presentation=sheet`、`level=2` |

- 布尔状态写作 `data-open:opacity-100` 或 `data-selected:font-semibold`。
- 带值状态与插槽使用属性选择器：作用于自身写 `[&[data-side=top]]:mb-2`，从祖先向下选择写 `[&_[data-slot=tabs-tab]]:px-3`（不支持 `data-[side=top]:` 语法）。
- 在部件内部用 `primitive.Var(cx, name)` 读取动态布局信号，如 `active-tab-left`/`active-tab-width`（`tabs.Indicator`）、`anchor-width`/`available-height`（锚定弹层）、`nested-open`/`nested-dialogs` 以及 `accordion-panel-height`/`collapsible-panel-height`。

## 控制折叠内容、焦点与 RTL

- **默认保持挂载：** 未激活的面板与关闭的弹层默认保持挂载，以便 `agent.Bridge` 展开并操作；设 `Lazy: true` 可关闭。
- **只读与禁用：** `ReadOnly` 保持值可见且可提交，但禁止编辑；`FocusableWhenDisabled` 让禁用项仍可通过方向键到达。
- **焦点与播报：** 视图重建时用 `behavior.KeepFocus` 保留焦点；用 `behavior.Announce(cx, text, behavior.Polite)`（错误用 `Assertive`）播报变化。
- **RTL 镜像：** 水平控件在 RTL 语言环境下自动镜像方向键与布局；方向性图标用 `primitive.Mirror(cx, view)` 翻转。
