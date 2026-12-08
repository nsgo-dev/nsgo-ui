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

## 第三版至第七版范围（v0.3–v0.7，已交付）

全部无头组件均建在 `nsgo/core`、`behavior` 与 `primitive` 之上；完整包清单与能力对照见 [API 对照表](api-mapping.md)，后续规划与进度在 GitHub Issues 中跟踪（本阶段对应 [#31](https://github.com/oneo-me/nsgo-ui/issues/31)）。

1. **v0.3 — 组件内核、表单、Agent 权限与契约测试**
   - **组件内核**：`Details` 的完整来源（键盘、鼠标、触摸、触控笔、辅助技术、应用代码、Agent）与共享原因词表；交互结束时报告一次的提交（`OnValueCommit`），`agent.Observe` 默认只报告提交；动作型回调的 `Dispatch`；经 `Controller` 字段从组件外调用组件 API，弹层控制器支持带载荷打开与多个触发器共享一个弹层；组件的 `ReadOnly` 与 `FocusableWhenDisabled`。
   - **异步动作**：统一的稍后完成动作 `primitive.AsyncAction`（处理函数拿到 `done(err)`）；完成前部件处于 pending：忽略按压、对辅助技术报 busy、仍可聚焦，约 1 秒后播报 `PendingAnnouncement`（默认 "Loading"）；失败进入 error 状态并由下次按压清除，关闭动作失败时弹层保持打开；接入 `button` / `nsgoui.Button`、`dialog` / `alertdialog` / `drawer` 的关闭部件、`alertdialog` 动作、`menu` / `command` / `tree` 的 `OnAction` 与通知动作；Agent 快照暴露 `pending` 与 `error`，`ActAsync` 等待完成并报告失败。
   - **弹层内核**：`internal/overlay` 统一全部弹层组件的模态三档（模态、只困焦点、非模态）、`Dismissible` 与 `OnDismissAttempt`（显式关闭与控制器仍可关闭）、`InitialFocus` / `FinalFocus`（可不移动焦点，触摸打开时聚焦面板）、锚定定位（`Side` 含逻辑 start / end、`Align`、偏移、`CollisionPadding`、翻转，锚点可为 Ref、点或矩形）与 `Arrow`、`Presentation`（popover / sheet / auto，sheet 下滑关闭）、嵌套（父层知道子层打开、暴露层叠序号、连带关闭、Escape 只关最上层）、动作阶段与 `OnOpenChangeComplete`、触发器 `Shortcut`、`ReasonAnchorHidden` 与 `OnPayloadChange`。
   - **表单**：`form.Root` 的提交、重置与校验（`valueMissing`、`typeMismatch`、`patternMismatch`、`tooShort`、`tooLong`、`rangeUnderflow`、`rangeOverflow`、`stepMismatch`、`customError` 与 `badInput`；提交尝试后才显示错误，失败时聚焦首个无效控件，重置以 `ReasonReset` 回到默认值）；`field` 补齐 `FieldSet`、`Legend`、`Group`、`Control`、`Error.Match`、三态 `Invalid` 与部件状态，全部值控件接入。
   - **Agent 权限与历史**：`Options.Allow` 可等待人工审批（`ActAsync` 在独立 goroutine 上询问，默认 5 分钟超时），拒绝时 `Act` 以 `refused` 结束，`Confirm` 的文字经 `Action.Confirm` 传给 `Allow`，没有 `Allow` 时报 `needs_confirmation`；`History` 记录提交变更并合并连续编辑，提供 `Entries`、`Position`、`Seek`、`UndoSource`、`Subscribe`、`Clear` 与 `DescribeEntry`；`StageChanges` 在真实控件上试写并返回只能执行一次的还原；`Act` 支持 `expect`、写入后校验、歧义候选 ref 与 `A > B` 路径（最多穿透 24 个位置）；快照最多 100 项、`Query` 每页 50 项并记住离开的组件 ref；未声明动作时按默认动词推断；弹层开关总是上报给 `Observe`，隐藏组件不上报。
   - **契约测试**：`CheckPattern` 表驱动并比规范最低要求更严（listbox、tabs、toolbar 必须支持 Home / End，每个 tablist 都要有名字，模态对话框、抽屉与 sheet 必须标为模态）；新增 `Announced`、`Changes`、`Drag`（`To` / `By`）与 `SetPlatform`（Apple / 其他）。
2. **v0.4 — 行为原语与纯函数值工具**
   - **行为原语扩展**：`RovingFocus` / `GridFocus` 升级、`SpatialMove` / `NearestInDirection`、`KeepFocus`、`Announce`、`Lasso[K]`、`CellRange` / `CellsToText` / `TextToCells`、拖放拆分（`Drag`、`DragPreview`、`AutoScroll`、`Reorder[K]`、`TreeReorder[K]`、`Transfer[K, L]`、`DragDrop[K]`、`SettleDraft`）、直接操作（`Move` 升级、`MoveItems[K]`、`Resize[K]`、`SwipeActions[K]`、`Hold`、`Repeat` 触控规则、`Area`、`Spans[K]` / `StackSpans` / `IsSpanFree`、`Preview[K]`）、列表与树构件（`Listbox[K]`、`AsyncOptions[T]`、`Virtualizer`、`StickToBottom`、`ScrollPicker`、`InlineEdit`、`TreeCollection[K]`、`TreeCheckedStates` / `ToggleTreeChecked`）、动效与手势数学（`Panel`、`Presence`、`VelocityTracker`、`ProjectDistance`、`SolveSpring`、`RubberBand`、`SectorOf`）、平台与画布（`PointerKindOf`、`KeyboardInset` / `AvoidKeyboard`、`Viewport`、`Connect[K]`、`UndoStack[T]`）以及 `primitive.Preference[T]` / `ColorScheme`。
   - **纯函数值工具**：`value/number`、`value/text`、`value/color`、`value/image`、`value/date`。
3. **v0.5 — 既有组件补齐**
   - 补齐 `menu`（子菜单与斜向安全区、勾选/单选项、右键触发、数据驱动 `Items`、sheet 子菜单）、`dialog` / `alertdialog`（`Confirmer` 排队确认） / `drawer`（`SnapPoints`、`Handle`、`ModalAbove`、`SwipeArea`、`Provider` / `Indent`）、`popover` / `tooltip` / `hovercard`（悬停打开、多触发器共享载荷、`Toggleable`、`Shortcut`）、`tabs` / `segmented` / `radiogroup` / `toggle` / `toolbar`（指示器、只读、表单参与）、`listbox` / `combobox` / `command` / `tree`（虚焦点、虚拟化、异步加载、嵌套页、勾选策略与懒加载子项）、`numberinput` / `passwordinput` / `otpinput` / `tokeninput`（拖动调值、`CapsLock`、`Caret`、`Codec` 与 `HostOf`）、`accordion` / `collapsible` / `toast` / `pagination` / `progress` / `meter`（面板尺寸过渡、Promise 通知与优先级、分页焦点保持与标签部件）。
4. **v0.6 — 新组件（表单、导航与日期）**
   - 基础与表单控件：`button`、`input`、`textarea`、`label`、`checkbox`（含 `Group`）、`switch`、`slider`（多滑块）、`rating`（根包 `nsgoui.Button`、`Input`、`Checkbox`、`Switch`、`Slider` 建在其上）；`select`（`nsgoui.Select[T]` 建在其上）、`autocomplete`、`fileinput`。
   - 导航组件：`menubar`、`navigationmenu`。
   - 日期与时间组件：`calendar`、`dateinput`、`timeinput`、`datepicker`。
5. **v0.7 — 新组件（展示、布局与专业控件）与收尾**
   - 展示与布局：`avatar`、`scrollarea`、`resizable`、`carousel`、`timeline`、`preferences`。
   - 专业控件：`colorpicker`、`imagecropper`、`triggermenu`、`waterfall`。
   - 技能文档与演示场：`skills/nsgo-ui/` 与 `examples/playground` 覆盖全部 66 个公开包、行为原语与值工具；无头契约测试覆盖全部交互模式；完成多平台实机验证。

## 实机平台验证结论与平台差异

在 macOS、Linux（Ubuntu 26.04 GNOME Wayland）、Windows 11 与 Android（模拟器 `nsgo-api35`）上，通过操作系统真实输入（拖拽会话、剪贴板快捷键、系统文件/文件夹选择器、硬件/远程键鼠、触控手势与双指多点触控）及各平台原生无障碍通知接口（macOS `AXObserver`、Linux AT-SPI、Windows `IUIAutomation5`、Android `uiautomator events`）完成了端到端验证（对应 #106 / PR #156 与 #155 / PR #158）：

- **文件输入（`fileinput`，macOS / Linux Wayland / Windows 11）**：窗口与区域拖拽、类型/大小/数量校验与拒绝状态、递归导入目录并跳过系统文件、拒绝向未启用 `Directory` 的输入拖入文件夹、点击粘贴区获取焦点后粘贴文件与图片（转换为 `image.png`）、系统文件夹选择、Agent 快照与动作以及三平台无障碍播报均通过验证（Windows 播报在升级至包含 `nsgo-dev/nsgo#3485` 的 `nsgo` 后正常送达 UIA 客户端）。
  - **平台差异**：桌面平台仅在真正松手放下时才向应用交付文件列表，因此拖拽悬停期间的 `accept` / `reject` 状态仅反映输入是否还能继续接收文件，类型、大小与数量校验在放下后执行。
- **焦点、快捷键、触控与播报（macOS / Linux Wayland / Windows 11 / Android）**：快捷键平台格式（Apple `⌘` vs 其他平台 `Ctrl+`）、全局与作用域快捷键、`Dismiss` / `dialog` / `alertdialog` / `drawer` 的 Escape 关闭与焦点归还、`drawer` 滑动关闭、`RovingFocus` / `GridFocus` / `KeepFocus`、`toast` 紧急播报、`carousel` 翻页与播报、`Swipe` / `SwipeActions` / `Move` / `Hold` / `Repeat`、`imagecropper` 手柄拖动与缩放播报、`Viewport` 滚轮缩放与双指捏合缩放，以及 Android 真机/模拟器测试 `TestCarouselDragAndFlingOnDevice` 均通过验证。
  - **平台差异**：
    1. **macOS 按钮点击焦点**：macOS 上点击原生按钮（`NSButton`）默认不将键盘焦点移至按钮，因此 `behavior.KeepFocus` 在 macOS 上适用于键盘激活，在 Linux 与 Windows 上同时适用于鼠标与键盘。
    2. **桌面与触屏的 `carousel` 拖动**：`carousel.Content` 建在原生 `core.Scroll` 上，触屏设备（Android）支持手指拖动与甩动翻页；桌面端通过滚轮/触控板、`Previous` / `Next`、`Indicator` 或方向键翻页，不支持鼠标按住拖动内容翻页。
    3. **`behavior.Viewport` 双指捏合**：双指捏合缩放需要触控屏或精密触控板；仅使用鼠标的桌面环境通过 `Ctrl`/`Cmd + 滚轮` 或 `+` / `−` / `0` 键缩放。

## 明确不做的事

- **不修改 `nsgo` 核心**：所有能力必须仅通过 `nsgo` 公开包实现。
- **不引入额外运行时依赖**：除 `github.com/nsgo-dev/nsgo` 及其既有依赖树外，不新增第三方运行时库。
- **不做强绑定设计系统的视觉主题库**：不替代 `nsgo/ui` 的默认视觉外观。
- **不引入 Web/DOM 抽象**：所有接口均采用 Go 与 NSGo 原生 `core.Scope`、`core.Node`、`core.Ref` 语义。
- **Android 端不做底层架构绕过**：仅使用 NSGo 现有 Android 原生能力。
