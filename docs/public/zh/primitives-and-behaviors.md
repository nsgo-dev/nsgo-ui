---
title: 原语与行为
description: 使用 pkg/primitive、pkg/behavior 与 pkg/value/* 组装自定义的无障碍、Agent 就绪组件。
group: 指南
order: 22
---

当内置组件无法满足界面需求时，使用 `pkg/primitive`、`pkg/behavior` 与 `pkg/value/*` 组装自定义控件。所有内置组件都基于这套基础构建，自定义控件同样满足键盘、样式、Agent 与测试契约。

```go
type Rating struct {
	View          core.View
	Max           int
	Value         func() string
	DefaultValue  string
	OnValueChange func(value string, details *primitive.Details)
	OnValueCommit func(value string, details *primitive.Details)
	Controller    *primitive.StateController[string]
	ReadOnly      func() bool
}

func (r Rating) Render(cx *core.Scope) core.Node {
	n := cmp.Or(r.Max, 5)
	var stars []agent.Item
	for i := 1; i <= n; i++ {
		stars = append(stars, agent.Item{Value: strconv.Itoa(i), Label: fmt.Sprintf("%d of %d stars", i, n)})
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:     "rating",
		Label:    r.View.Label,
		Role:     core.RoleRadioGroup,
		Disabled: r.View.Disabled,
		ReadOnly: r.ReadOnly,
		Closed:   true,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    r.Value,
		Default:  r.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: r.OnValueChange,
		OnCommit: r.OnValueCommit,
	})
	if r.Controller != nil {
		r.Controller.Attach(cx, state)
	}
	primitive.NewChoice(comp, state, func() []agent.Item { return stars })
	// 配合 behavior.NewRovingFocus 实现单 Tab 停靠点、方向键导航与 RTL 镜像。
	return comp.Root(r.View)
}
```

## 组装自定义控件

1. 定义结构体，提供具名 `View core.View` 字段及标准状态字段（`Value`/`DefaultValue`/`OnValueChange` 或 `Open`/`DefaultOpen`/`OnOpenChange`）。
2. 在 `Render(cx *core.Scope)` 中先调用 `primitive.New` 注册控件，再用 `primitive.NewState` 创建状态并传入 `Disabled: comp.Disabled`。
3. 暴露状态（`primitive.Expose`、`primitive.NewChoice`）并注册操作（`comp.Action`），使用共享 `behavior.Reason*` 标识原因。
4. 用 `primitive.Part{Scope: cx, ...}.Bind(view)` 绑定调用方视图的副本，最后返回 `comp.Root(view)`。
5. 使用[契约测试](contract-testing.md)验证组件行为。

## 组件装配内核（`pkg/primitive`）

| 能力 | 核心 API |
| --- | --- |
| 注册与根视图 | `primitive.New(cx, Spec)`、`comp.Root(view)`、`comp.Region(cx, key, shown)`、`comp.OnReveal` |
| 状态与提交 | `primitive.NewState`、`NewStateFunc`、`State.Begin`/`Commit`、`primitive.Dispatch` |
| 异步操作 | `primitive.NewAction(cx, ActionOptions)`（`Bind`、`Start`、`Agent`、`State`、`Pending`、`Error`） |
| 外部控制器 | `primitive.NewStateController[T]`、`primitive.Controller[API]`、`primitive.OpenController` |
| 部件与样式 | `primitive.Part.Bind` / `BindInput`、`Pressable`、`CheckStates`、`Slot`、`Data*`、`ProvideVars`/`Var`、`Mirror` |
| 选项与指示器 | `primitive.NewChoice`、`ItemSet`、`NewIndicator`（`IndicatorOf`） |
| 表单与字段 | `ProvideField`/`FieldOf`、`NewForm`/`ProvideForm`/`FormOf`、`RegisterState`、`RegisterValue`、`BindEnterSubmit` |
| 偏好设置 | `primitive.NewPreference[T]`（写入 NSGo 应用存储并跨窗口同步）、`NewColorScheme` |

## 交互原语（`pkg/behavior`）

所有行为控制器都绑定到 `*core.Scope`，在卸载时自动清理。

| 分组 | 核心构造函数与辅助方法 |
| --- | --- |
| 焦点与键盘 | `NewRovingFocus`（`SpatialMove`）、`NewGridFocus`、`KeepFocus`、`NewFocusRecovery`、`NewTypeahead`、`NewShortcut` / `FormatShortcut`、`Announce` |
| 选择 | `NewSelectionWith[K]`、`NewLasso[K]`、`NewCellRange`、`CellsToText` / `TextToCells` |
| 弹层与动效 | `NewDisclosure`、`NewPopup`、`NewDismiss`、`LayerStack`、`NewHoverIntent`、`NewHoverGroup`、`NewSafeArea`、`NewPanel`、`NewPresence`、`Animates` |
| 拖放与手势 | `NewDrag`、`DragPreview`、`NewAutoScroll`、`NewReorder[K]`、`NewTreeReorder[K]`、`NewTransfer[K, L]`、`NewDragDrop[K]`、`NewMove`、`NewSwipe`、`NewRepeat`、`NewHold` |
| 直接操控 | `NewMoveItems[K]`、`NewResize[K]`、`NewSwipeActions[K]`、`NewArea`、`NewSpans[K]`（`StackSpans`、`IsSpanFree`）、`NewPreview[K]` |
| 列表与树 | `NewListbox[K]`、`NewVirtualizer`、`NewAsyncOptions`、`NewStickToBottom`、`NewScrollPicker`、`NewInlineEdit`、`NewTreeCollection`、`TreeFromPaths`、`TreeCheckedStates` |
| 画布与撤销 | `NewViewport`、`NewConnect[K]`、`NewUndoStack[T]`、`NewInputHistory`、`NewSettleDraft` |
| 平台与物理 | `PointerKindOf`、`KeyboardInset`、`KeyboardOpen`、`NewAvoidKeyboard`、`NewVelocityTracker`、`ProjectDistance`、`SolveSpring`、`RubberBand`、`SectorOf` |

## 纯值工具包（`pkg/value/*`）

| 包 | 能力 |
| --- | --- |
| `pkg/value/number` | 步进、吸附、对数/自定义刻度、拖拽调节计算，以及按地区格式化与解析 |
| `pkg/value/text` | 文本折叠、模糊/子串匹配、匹配排序与高亮区间 |
| `pkg/value/color` | 颜色解析、色彩空间转换、格式化、色域映射、混色与对比度计算 |
| `pkg/value/image` | 朝向感知的裁剪区域计算、旋转、镜像与 PNG/JPEG 编码（`Crop`、`CropImage`、`Fit`） |
| `pkg/value/date` | `ISODate`、`TimeOfDay`、月历 `MonthGrid`、日期运算，以及基于 NSGo `i18n` 的 CLDR 本地化格式化与解析 |
