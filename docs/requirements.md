# 需求文档

## 项目定位

`nsgo-ui` 是面向 [NSGo](https://github.com/nsgo-dev/nsgo) 的底层 UI 行为原语与无头组件库。它不提供强绑定视觉风格的业务组件套件，而是沉淀界面底层最易出错的交互能力（键盘导航、焦点管理、选择、弹层关闭、RTL 与无障碍语义）以及面向 AI Agent 的语义运行时，让开发者和 Agent 既能开箱组合常用无头组件，也能用同一套基本元素自由创作任意自定义组件。

## 目标用户

1. **NSGo 应用开发者**：需要为桌面与跨端应用构建键盘完善、无障碍规范、支持自由定制视觉的交互组件。
2. **AI Coding Agent 与自动化代理**：
   - **构建期**：借助统一简洁的组合 API、随库技能文档与无头契约测试，用更少上下文稳定生成自定义组件并自我验证。
   - **运行期**：通过进程内语义桥接与安全护栏，安全地感知、查询并操作运行中的界面。

## 核心原则

- **行为与视觉解耦**：交互规则、焦点流转、快捷键、RTL 镜像与无障碍角色全部收敛在无样式原语与无头组件层；外观和主题由应用层或 `nsgo/ui` 决定。
- **基本元素可组合**：内置无头组件与开发者自定义组件共用同一套行为原语和组装约定，自定义控件（如看板、时间线、自定义选择器等）无需从零手写焦点和键盘逻辑。
- **构建期与运行期双层 Agent 友好**：
  - 统一、可预测的 API 形状，配套随库分发的精简文档与技能说明。
  - 组件默认接入语义注册表，支持标签检索、分区消歧、状态断言、人工确认与隐私脱敏。
- **纯 NSGo 公开 API**：不修改 `nsgo` 核心，不引入额外第三方运行时依赖。

## 首版范围（v0.1）

1. **核心交互行为原语（`behavior`）**
   - 保留并完善现有 7 个原语：`RovingFocus`、`FocusRecovery`、`Typeahead`、`Popup`、`GridFocus`、`InputHistory`、`Selection[K]`。
   - 补齐构建复合组件所需的基础原语：弹层关闭与层叠管理（Escape/外部点击/焦点返回）、折叠披露（`Disclosure`）、作用域快捷键管理（`Shortcut`），以及统一的变更原因与来源约定。
2. **统一组件组装内核（`primitive`）**
   - 提供轻量的原语定义与部件绑定约定，统一受控/非受控状态、无障碍 Role/Label 与 `agent` 语义注册及变更上报，显著减少自定义组件的样板代码。
3. **无头复合组件与基础控件包装**
   - 保持并完善根包对 `nsgo/ui` 基础控件的 Agent 友好包装：`Button`、`Input`、`Switch`、`Checkbox`、`Select[T]`、`Slider`。
   - 基于 `behavior` 与 `primitive` 组合出首批高频无头复合组件：`Tabs`、`RadioGroup`、`Collapsible`、`Accordion`、`Dialog`、`AlertDialog`、`Popover`、`Menu`、`Listbox`、`Combobox`、`Toolbar`、`Field`。
4. **Agent 语义运行时（`agent`）**
   - 维护并增强进程内 `Bridge`（`Snapshot`、`Query`、`Act`、`Observe`、`Tools`、`CallTool`、`RegisterMCP`）及声明式边界（`Section`、`Confirm`、`Secret`、`Hidden`）。
   - 确保所有内置无头组件与包装控件开箱支持语义状态读取、动作执行与折叠容器自动展开（`Reveals`）。
5. **无头契约测试（`contract`）**
   - 扩展 `CheckPattern`、`CheckRTL` 与 `CheckAgentReady`，覆盖首版全部 WAI-ARIA 复合与切换模式、RTL 方向镜像及 Agent 就绪与安全校验。
6. **随库 Agent Skill 与文档索引**
   - 在仓库内维护 `skills/nsgo-ui/`（含 `SKILL.md` 与按需参考文档），供 AI Agent 快速查阅组件选型、原语组装规范、Agent 桥接接入与测试方式。
7. **交互式演示场（`examples/playground`）**
   - 作为全部行为原语、首批无头组件、自定义组装范例及内置 Agent Console 的集成验证应用。

## 第二版范围（v0.2，已交付）

1. **行为原语扩展（`behavior`）**：数值范围与格式化（`NumberRange`、`NumberFormat`）、按住连发（`Repeat`）、悬停意图与互斥分组（`HoverIntent`、`HoverGroup`）、子菜单的斜向安全区（`SafeArea`、`InSafeArea`）、查询过滤（`Filter`）、分页页码（`PageRange`）、拖放（`Drag`、`DragPreview`、`AutoScroll`，排序 `Reorder[K]`、树排序 `TreeReorder[K]`、跨列表移动 `Transfer[K, L]`、放置目标 `DragDrop[K]` 与 `SettleDraft`）、选择（`Selection[K]` 的追加范围、锚点、`ToggleAll` 与 `Selectable`，框选 `Lasso[K]`，单元格范围 `CellRange`，剪贴板文本 `CellsToText` / `TextToCells`）、直接操作（`Move` 及其缩放 `Scale` 与 Alt 方向键，键控位置的 `MoveItems[K]`：分组、网格、边界、Escape 退回与 `MoveMessage`；八个手柄加整体移动的 `Resize[K]`：最小与最大尺寸、宽高比、边界、步长与 `ResizeMessage`；行后操作 `SwipeActions[K]`：start / end 随 RTL 镜像、滑过 60% 执行 `OnFullSwipe`、同时只开一行、键盘路径；长按 `Hold`：默认 500 ms、可重复、10 点容差、Space / Enter、滚动、Escape 或失焦取消；二维取值 `Area`；轨道区间 `Spans[K]` 与 `StackSpans`、`IsSpanFree`；选定前的试用值 `Preview[K]`）与滑动（`Swipe`），`Repeat` 的手指在抬起或长按到位后才步进、滚动永不步进；平台与画布（`PointerKindOf`、`KeyboardInset` 与 `AvoidKeyboard`，画布视口 `Viewport`、端口连接 `Connect[K]` 与撤销栈 `UndoStack[T]`），以及 `primitive` 中存于应用存储并跨窗口同步的偏好 `Preference[T]` 与配色方案 `ColorScheme`。
2. **无头组件扩展**：`Separator`、`Toggle` / `ToggleGroup`、`SegmentedControl`、`Progress`、`Meter`、`Pagination`、`NumberInput`、`PasswordInput`、`OTPInput`、`TokenInput`、`Tooltip`、`HoverCard`、`Drawer`、`Toast`、`Command`、`Tree`；`Drawer` 与 `Toast` 支持滑动关闭。
3. **契约测试**：`CheckPattern` 覆盖全部新增 WAI-ARIA 模式（含树的键盘拖拽排序），`CheckRTL` 覆盖横向与贴边组件，`CheckAgentReady` 覆盖新增组件的形状、隐私与 `Reveals`。
4. **技能文档与演示场**：`skills/nsgo-ui/` 覆盖全部新增组件与原语；Playground 展示全部新增组件，Agent Console 增加按标签运行命令、写入保密验证码、移动树节点与操作通知的场景。

## 第三版范围（v0.3，进行中）

1. **组件内核**：`Details` 的完整来源（键盘、鼠标、触摸、触控笔、辅助技术、应用代码、Agent）与共享原因词表；交互结束时报告一次的提交（`OnValueCommit`），`agent.Observe` 默认只报告提交；动作型回调的 `Dispatch`；经 `Controller` 字段从组件外调用组件 API，弹层控制器支持带载荷打开与多个触发器共享一个弹层；组件的 `ReadOnly` 与 `FocusableWhenDisabled`。
2. **异步动作**：统一的稍后完成动作 `primitive.AsyncAction`（处理函数拿到 `done(err)`）；完成前部件处于 pending：忽略按压、对辅助技术报 busy、仍可聚焦，约 1 秒后播报 `PendingAnnouncement`（默认 "Loading"）；失败进入 error 状态并由下次按压清除，关闭动作失败时弹层保持打开；先接入 `nsgoui.Button`、`dialog` / `alertdialog` / `drawer` 的关闭部件、`alertdialog` 的动作与通知动作；Agent 快照暴露 `pending` 与 `error`，`ActAsync` 等待完成并报告失败。
3. **弹层内核**：`internal/overlay` 统一全部弹层组件的模态三档（模态、只困焦点、非模态）、`Dismissible` 与 `OnDismissAttempt`（显式关闭与控制器仍可关闭）、`InitialFocus` / `FinalFocus`（可不移动焦点，触摸打开时聚焦面板）、锚定定位（`Side` 含逻辑 start / end、`Align`、偏移、`CollisionPadding`、翻转，锚点可为 Ref、点或矩形）与 `Arrow`、`Presentation`（popover / sheet / auto，sheet 下滑关闭）、嵌套（父层知道子层打开、暴露层叠序号、连带关闭、Escape 只关最上层）、动作阶段与 `OnOpenChangeComplete`、触发器 `Shortcut`、`ReasonAnchorHidden` 与 `OnPayloadChange`。
4. **Agent 权限与历史**：`Options.Allow` 可等待人工审批（`ActAsync` 在自己的 goroutine 上询问），带超时（默认 5 分钟），拒绝时 `Act` 以 ok: false 结束，`Confirm` 的文字经 `Action.Confirm` 传给 `Allow`，没有 `Allow` 时报"需要人工确认"；`History` 记录每次变更（ref、标签、键、值、旧值、来源、原因，保密值脱敏），合并同一组件、键、来源与原因的连续变更，提供 `Entries`、`Position`、`Seek`、`UndoSource`、`Subscribe`、`Clear` 与 `DescribeEntry`；`StageChanges` 在真实控件上试写并返回只能执行一次的还原；`Act` 支持 `expect` 步骤，写入未生效与越界时报错，名称有歧义时返回候选 ref，支持 `A > B` 路径并最多穿透 24 个位置；快照最多 100 项、`Query` 每页 50 项，记住离开的组件 ref，条目带 pending / error / disabled / confirm；组件没声明动作时按默认动词推断；弹层开关总是上报给 `Observe`，隐藏组件不上报。
5. **契约测试**：`CheckPattern` 比规范的最低要求更严（listbox、tabs、toolbar 必须支持 Home / End，每个 tablist 都要有名字，模态对话框、抽屉与 sheet 必须标为模态），模式表驱动以便随组件新增；新增嵌套在弹层里的菜单、sheet 呈现的菜单与表单内的控件三个模式；`Announced` 断言播报、`Changes` 断言变更的原因与来源、`Drag`（`To` / `By`）与 `SetPlatform`（Apple / 其他）切换快捷键的显示格式。
6. 在内核之上补齐表单等能力。

## 明确不做的事

- **不修改 `nsgo` 核心**：所有能力必须仅通过 `nsgo` 公开包实现。
- **不引入额外运行时依赖**：除 `github.com/nsgo-dev/nsgo` 及其既有依赖树外，不新增第三方运行时库。
- **不做强绑定设计系统的视觉主题库**：不替代 `nsgo/ui` 的默认视觉外观。
- **不引入 Web/DOM 抽象**：所有接口均采用 Go 与 NSGo 原生 `core.Scope`、`core.Node`、`core.Ref` 语义。
- **Android 端不做底层架构绕过**：仅使用 NSGo 现有 Android 原生能力。
