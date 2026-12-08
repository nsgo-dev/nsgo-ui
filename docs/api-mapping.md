# API 对照表

本文档列出 `nsgo-ui` 已交付的全部公开包（66 个）、交互行为原语、纯函数值工具、组装内核、Agent 语义运行时与契约测试辅助，以及因平台模型不同而明确不做或由 NSGo 原生能力替代的 Web 专属特性。

## 核心设计映射

| 通用概念 | nsgo-ui API | 说明 |
| --- | --- | --- |
| 受控/非受控变更与取消 | `OnXChange(v, *primitive.Details)`、`details.Cancel()` | 变更携带 `behavior.Reason` 与 `agent.ChangeSource`，`Cancel()` 可阻止本次变更 |
| 交互结束提交 | `OnValueCommit` / `primitive.State.Commit` | 拖动、按住连发等持续交互结束后报告一次最终值，不可取消 |
| 部件标识与样式状态 | `primitive.Slot`、`primitive.Data*`、`primitive.DataValue` | 经 `core.PartStates.Data` 输出 `data-slot` 与 `data-*` 状态（见 `docs/architecture.md`） |
| 数值样式变量 | `primitive.Vars`、`ProvideVars`、`Var` | 部件以具名信号提供面板尺寸、指示器矩形、滑块位置等数值，替代 CSS 变量 |
| 外部控制器 | `primitive.Controller[API]`、`StateController[T]`、`OpenController`、各包 `Controller` | 经组件 `Controller` 字段暴露外部读写与方法调用，挂载前读为零值、写返回 `ErrNotMounted` |
| 异步动作 | `primitive.Action`、`primitive.AsyncAction` | 回调接收 `done(err)`；等待期间部件处于 `pending` / `busy` 且仍可聚焦，约 1 秒后播报，失败进入 `error` |
| 弹层带载荷打开与返回结果 | `OpenController.Open(payload, func(OpenResult))`、`Trigger.Payload` | 多个触发器可共享一个弹层，关闭时以 `OpenResult{Reason, ReturnValue}` 回调 |
| 表单参与与校验 | `form`、`field`、`primitive.FormContext`、`primitive.FieldContext` | 覆盖 `Name`、约束校验（10 个有效性键）、提交聚焦首个无效项与 `ReasonReset` 重置 |
| 变更观测、历史与试写 | `agent.Bridge.Observe`、`agent.NewHistory`、`agent.Options.Allow`、`agent.StageChanges` | 观测默认只报提交值（`ObserveWith{Live: true}` 可报中间值）；`History` 支持 `Seek` 与 `UndoSource` |

## 组件（56 个组件包 + 根包视觉控件）

全部无头组件建在 `nsgo/core`、`behavior` 与 `primitive` 上；根包 `nsgoui` 提供与 `nsgo/ui` 外观一致的 Agent 就绪包装控件。

### 基础控件与表单

| 组件 | 包路径 | 说明 |
| --- | --- | --- |
| 视觉控件封装 | `github.com/oneo-me/nsgo-ui/pkg/nsgoui`（`nsgoui`） | `Button`、`Input`、`Switch`、`Checkbox`、`Select[T]`、`Slider`：建在对应无头包之上，按 `nsgo/ui` 外观绘制并接入 `field`、`form` 与 `agent` |
| Button | `github.com/oneo-me/nsgo-ui/pkg/button` | 异步 `OnAction`（pending/error）、`FocusableWhenDisabled`、表单 `submit` / `reset` |
| Checkbox / CheckboxGroup | `github.com/oneo-me/nsgo-ui/pkg/checkbox` | `Indicator`、半选（`indeterminate`）、`Group` 与父级全选、Space 切换、表单参与 |
| Field / FieldSet | `github.com/oneo-me/nsgo-ui/pkg/field` | `Root`、`Label`、`Description`、`Error{Match}`、`Group`、`Control`、`FieldSet`、`Legend`；约束校验与三态 `Invalid` |
| File Input | `github.com/oneo-me/nsgo-ui/pkg/fileinput` | `Trigger`（含 `Capture`）、`Dropzone`（整窗口 `Target` 与 `Paste`）、`List` / `Item` / `ItemRemove`、`Directory`、类型/大小/数量校验与 `OnReject`、`FormatFileSize`、`RelativePath` |
| Form | `github.com/oneo-me/nsgo-ui/pkg/form` | `Root`、`Submit`、`ResetButton`、`Controller`；NSGo 无原生 HTML `<form>`，由本包统一提交、校验、聚焦首个无效项与重置 |
| Input | `github.com/oneo-me/nsgo-ui/pkg/input` | `Root`、`Group`、`Clear`（聚焦回输入框、Escape 先于弹层清空并支持取消恢复） |
| Label | `github.com/oneo-me/nsgo-ui/pkg/label` | 命名关联控件，按下时聚焦、勾选或激活目标控件 |
| Number Input | `github.com/oneo-me/nsgo-ui/pkg/numberinput` | `Input`、`Increment` / `Decrement`（按住连发、`at-bound`）、`ScrubArea` / `ScrubAreaCursor`、`Group`、locale 格式化与解析、Alt 小步 |
| OTP Input | `github.com/oneo-me/nsgo-ui/pkg/otpinput` | `Slot`、`Group`、`Separator`、`Caret`、`Pattern` 预设、整段粘贴、跨格 Backspace、撤销重做、`OnComplete`、默认 `Secret` |
| Password Input | `github.com/oneo-me/nsgo-ui/pkg/passwordinput` | `Input`、`Toggle`、`CapsLock` 状态、提交/重置/窗口隐藏时重新隐藏、默认 `Secret` |
| Radio Group | `github.com/oneo-me/nsgo-ui/pkg/radiogroup` | `Root`、`Item`、`Indicator`（带动画阶段）、单 Tab 停靠点、RTL 镜像、`ReadOnly`、`NoLoop`、表单参与 |
| Rating | `github.com/oneo-me/nsgo-ui/pkg/rating` | 半星、悬停预览、`Deselectable`、只读与 `GetValueLabel`、`rating-fill` 数值变量 |
| Slider | `github.com/oneo-me/nsgo-ui/pkg/slider` | `Value`、`Control`、`Track`、`Indicator`、`Thumb`；多滑块与 `MinStepsBetweenThumbs`、`LargeStep`、纵向、RTL、locale `Format`、`OnValueCommit` |
| Switch | `github.com/oneo-me/nsgo-ui/pkg/switch`（包名 `switchctl`） | `Root`、`Thumb`、`ReadOnly`、表单参与 |
| Textarea | `github.com/oneo-me/nsgo-ui/pkg/textarea` | `AutoResize`、输入法组字期间不误触发的 `SubmitShortcut`、表单参与 |
| Token Input | `github.com/oneo-me/nsgo-ui/pkg/tokeninput` | `Input`、`List`、`Token`、`Remove`、`Codec`、`TokenDeletion`、`Resolve` 待解析令牌、撤销重做、`HostOf`（对接 `triggermenu`） |

### 选择与集合

| 组件 | 包路径 | 说明 |
| --- | --- | --- |
| Autocomplete | `github.com/oneo-me/nsgo-ui/pkg/autocomplete` | 自由文本与建议列表、`InlineComplete`、`SubmitOnSelect`、`OpenOnFocus`、多档过滤、`EmptyItems`、异步选项与虚拟化 |
| Combobox | `github.com/oneo-me/nsgo-ui/pkg/combobox` | 单选/多选、`Chips`、`SelectAll`、`Create`（支持异步 `OnCreate`）、`AllowCustomValue`、模糊过滤与高亮、异步选项、`VirtualList`、sheet 呈现 |
| Command | `github.com/oneo-me/nsgo-ui/pkg/command` | `Dialog`（Mod+K）、`Input`、`List`、`Page` 嵌套页栈、数据驱动 `Items`、挂载即生效的 `Shortcut`、异步 `OnAction` 与 `OnLoadMore`、`VirtualList` |
| Listbox | `github.com/oneo-me/nsgo-ui/pkg/listbox` | 单选/多选、横向/纵向、真焦点或虚焦点、翻页、范围选择与全选、`Deselectable`、`ReadOnly`、`VirtualList` |
| Select | `github.com/oneo-me/nsgo-ui/pkg/select`（包名 `selectctl`） | 单选/多选、关闭时 typeahead、选中项对齐触发器、按下拖动松开即选、搜索 `Input`、异步选项、`VirtualList`、sheet 呈现 |
| Tree | `github.com/oneo-me/nsgo-ui/pkg/tree` | 键泛型、`ItemCheckbox` 与四种 `CheckStrategy`、`HasChildren` / `LoadChildren` 懒加载、`Current`、异步 `OnAction`、拖拽排序与嵌套、`Reveals` |

### 导航与切换

| 组件 | 包路径 | 说明 |
| --- | --- | --- |
| Menubar | `github.com/oneo-me/nsgo-ui/pkg/menubar` | 应用菜单栏单 Tab 停靠点与记忆、方向键与悬停切换菜单、纵向与 RTL |
| Navigation Menu | `github.com/oneo-me/nsgo-ui/pkg/navigationmenu` | `List`、`Item`、`Trigger`、`Content`、`Link`（`OnNavigate`）、共享 `Viewport`、`Indicator`（`FollowHover`）、悬停延迟与 `ClickOnly` |
| Pagination | `github.com/oneo-me/nsgo-ui/pkg/pagination` | `Total` + `PageSize`、`Boundaries`、`KeepFocus` 保持焦点、`OnNavigate`、`Controller` |
| Segmented Control | `github.com/oneo-me/nsgo-ui/pkg/segmented` | 必选单选、`Indicator`（矩形与切换方向）、`ReadOnly`、RTL 镜像、表单参与 |
| Tabs | `github.com/oneo-me/nsgo-ui/pkg/tabs` | `List`、`Tab`、`TabIcon`、`Indicator`（`FollowHover`）、`Panel`、`ReasonItemRemoved`、`Lazy` 面板与 Agent `Reveals` |
| Toggle / ToggleGroup | `github.com/oneo-me/nsgo-ui/pkg/toggle` | 单按与单选/多选 `Group`、`Icon`、`Deselectable`、`FocusableWhenDisabled`、表单参与 |
| Toolbar | `github.com/oneo-me/nsgo-ui/pkg/toolbar` | 单 Tab 停靠点、`Item`（`Item.As` 承载菜单触发器）、`Link`、`Input`、`Group`、`Separator`、根标签作为 Agent 分区 |

### 弹层与反馈

| 组件 | 包路径 | 说明 |
| --- | --- | --- |
| Alert Dialog | `github.com/oneo-me/nsgo-ui/pkg/alertdialog` | 模态确认框、打开时聚焦首个 `Cancel` / `Close`、异步 `Action`、`Confirmer` 排队确认 |
| Dialog | `github.com/oneo-me/nsgo-ui/pkg/dialog` | `Trigger`、`Backdrop`、`Content`、`Title`、`Description`、`Close`（异步 `OnAction`）、模态三档、嵌套层叠与多触发器共享载荷 |
| Drawer | `github.com/oneo-me/nsgo-ui/pkg/drawer` | 四边贴边（`start` / `end` 随 RTL 镜像）、`SnapPoints`、`Handle`、`ModalAbove`、`SwipeArea`、`Provider` / `Indent` 进度、滑动关闭与先滚动后拖动 |
| Hover Card | `github.com/oneo-me/nsgo-ui/pkg/hovercard` | 悬停或焦点预览卡片、多触发器共享载荷、打开后 Tab 进入卡片 |
| Menu | `github.com/oneo-me/nsgo-ui/pkg/menu` | 下拉与右键/长按 `ContextTrigger`、`Sub` 子菜单与斜向安全区、`CheckboxItem` / `RadioGroup` / `RadioItem`、数据驱动 `Items`、异步 `OnAction`、sheet 子菜单 |
| Popover | `github.com/oneo-me/nsgo-ui/pkg/popover` | 锚定定位与翻转、`Arrow`、`Title` / `Description`、异步 `Close`、`OpenOnHover`、sheet 呈现与共享载荷 |
| Toast | `github.com/oneo-me/nsgo-ui/pkg/toast` | `Toaster` 与 `Manager`（`Add` / `Update` / `Promise` / `Dismiss` / `Clear`）、五种 `Type`、`Priority` 紧急播报、暂停计时、堆叠展开、滑动关闭与 F6 聚焦 |
| Tooltip | `github.com/oneo-me/nsgo-ui/pkg/tooltip` | `Group` 互斥、`Type`（名称/描述）、`Shortcut` 提示、`Toggleable`、`NoCloseOnPress`、共享载荷、`agent.ProvideDescription` / `ProvideLabel` |

### 日期与时间

| 组件 | 包路径 | 说明 |
| --- | --- | --- |
| Calendar | `github.com/oneo-me/nsgo-ui/pkg/calendar` | 单选/多选/区间、多月 `Grid`、`MonthSelect` / `YearSelect`、`Min` / `Max` / `Unavailable`、区间预览与 Escape 取消、locale 与 `behavior.GridFocus` |
| Date Input | `github.com/oneo-me/nsgo-ui/pkg/dateinput` | 按 locale 排序的 `Segment` 微调框、数字自动跳段、整段粘贴、天至秒粒度、`Min` / `Max` / `Unavailable` 与 `badInput` 校验 |
| Date Picker | `github.com/oneo-me/nsgo-ui/pkg/datepicker` | `Input`（区间两个）、`Trigger`、`Hint`、`Clear`、`Content`（内嵌 `calendar.Root`）、`Preset`、多格式解析、Alt+Down、popover/sheet 呈现 |
| Time Input | `github.com/oneo-me/nsgo-ui/pkg/timeinput` | 12/24 小时制分段微调框、A/P 切换上下午、整段粘贴与范围校验 |

### 展示与布局

| 组件 | 包路径 | 说明 |
| --- | --- | --- |
| Accordion | `github.com/oneo-me/nsgo-ui/pkg/accordion` | 单开/多开、`Header`、逐项可取消 `OnOpenChange`、`behavior.Panel` 尺寸过渡、`Controller`（`OpenAll` / `CloseAll`）、Agent `Reveals` |
| Avatar | `github.com/oneo-me/nsgo-ui/pkg/avatar` | `Image` 与延迟 `Fallback`、四种加载状态、换图时保留旧图 |
| Carousel | `github.com/oneo-me/nsgo-ui/pkg/carousel` | `Viewport`、`Content`（原生 `core.Scroll` 吸附）、`Item`、`Previous` / `Next`、`IndicatorGroup` / `Indicator`、`PlayToggle`、自动播放与减弱动效适配 |
| Collapsible | `github.com/oneo-me/nsgo-ui/pkg/collapsible` | `Trigger`、`Content`（`behavior.Panel` 尺寸过渡）、`OnOpenChangeComplete`、Agent `Reveals` |
| Meter | `github.com/oneo-me/nsgo-ui/pkg/meter` | `Label`、`Track`、`Indicator`、`Value`、`Low` / `High` / `Optimum` 区域与 locale 格式化 |
| Preferences | `github.com/oneo-me/nsgo-ui/pkg/preferences` | `Preference[T]`、`ColorScheme`、`ColorSchemeToggle`、`Reset`；跨窗口同步并支持整应用或子树外观 |
| Progress | `github.com/oneo-me/nsgo-ui/pkg/progress` | `Label`、`Track`、`Indicator`、`Value`、确定/不确定进度、`Progressing` / `Complete` 状态 |
| Resizable | `github.com/oneo-me/nsgo-ui/pkg/resizable` | `Panel`、`Handle`（window-splitter 模式）、百分比/点数限制、折叠、方向键步进、Escape 恢复、`OnLayoutCommit`、`AutoSaveID` 持久化 |
| Scroll Area | `github.com/oneo-me/nsgo-ui/pkg/scrollarea` | `Viewport`、`Content`、`Scrollbar`、`Thumb`、`Corner`、`ScrollToEnd`；hover/scroll/auto/always、边缘状态、进度信号、`StickToEnd`、`Controller` |
| Separator | `github.com/oneo-me/nsgo-ui/pkg/separator` | 横向/纵向分隔线，语义或装饰模式 |
| Timeline | `github.com/oneo-me/nsgo-ui/pkg/timeline` | `Item`、`Marker`、`Connector`、`Title`、`Time`、`Description`；状态标记、漫游焦点与 `Feed` 模式（Page 翻页、`Busy`） |

### 专业控件

| 组件 | 包路径 | 说明 |
| --- | --- | --- |
| Color Picker | `github.com/oneo-me/nsgo-ui/pkg/colorpicker` | `Area`、`Slider`、`Swatch`、`Input`、`ChannelInput`、`EyeDropper`、`Swatches`；`hsv`/`hsl`/`srgb`/`oklch` 空间、色域检查、`OnValueCommit`、Escape 还原 |
| Image Cropper | `github.com/oneo-me/nsgo-ui/pkg/imagecropper` | `Viewport`、`Image`、`Selection`、`Grid`、八向 `Handle`、`Zoom`、`Rotate`、`Flip`；框选与取景框模式、矩形/圆形、经 `value/image` 输出 |
| Trigger Menu | `github.com/oneo-me/nsgo-ui/pkg/triggermenu` | 光标处 `@` / `/` / `#` 触发建议、命令参数与 `Hint`、异步加载、Escape 忽略与 Ctrl+Space 重开、输入法组字保护、嵌入 `tokeninput` 插入待解析令牌 |
| Waterfall | `github.com/oneo-me/nsgo-ui/pkg/waterfall` | 共享时间轴瀑布图（`RoleTreeGrid`）、`HeaderRow`、`ColumnHeader`、`Axis` / `Tick`、`Mark`、虚拟化 `Row` / `Cell` / `Bar`、缩放平移与树网格键盘导航 |

## 行为原语（`github.com/oneo-me/nsgo-ui/pkg/behavior`）

| 分类 | 能力 | nsgo-ui API |
| --- | --- | --- |
| 焦点与按键 | 单停靠点漫游焦点 | `RovingFocus`、`NewRovingFocus` |
| | 二维网格焦点 | `GridFocus`、`NewGridFocus`（含 `PageSize`、`Rows`/`Cols`、`Reveal`、`OnMove`） |
| | 空间方向导航 | `SpatialMove`、`NearestInDirection` |
| | 前缀输入定位 | `Typeahead`、`NewTypeahead`、`IsTypeaheadKey` |
| | 焦点恢复与重建保焦 | `FocusRecovery`、`NewFocusRecovery`、`KeepFocus` |
| | 作用域快捷键 | `Shortcut`、`Shortcuts`、`ShortcutsOf`、`FormatShortcut`、`NormalizeShortcut` |
| 文本与过滤 | 终端式输入历史 | `InputHistory`、`NewInputHistory` |
| | 查询过滤与高亮 | `Filter`、`FilterItems`、`FoldText`、`MatchText`、`MatchRanges`（底层为 `value/text`） |
| 选择 | 单选/多选与范围锚点 | `Selection[K]`、`NewSelection`（`AddRange`、`ToggleAll`、`Selectable`） |
| | 框选 | `Lasso[K]`、`NewLasso`、`LassoMessage` |
| | 网格单元格范围与剪贴板 | `CellRange`、`NewCellRange`、`CellRangeMessage`、`CellsToText`、`TextToCells` |
| 拖放 | 指针拖拽、预览与自动滚动 | `Drag`、`DragPreview`、`AutoScroll`、`SettleDraft` |
| | 列表/网格排序 | `Reorder[K]`、`ReorderMessage` |
| | 树节点排序与嵌套 | `TreeReorder[K]`、`TreeReorderMessage` |
| | 跨列表移动与放置目标 | `Transfer[K, L]`、`TransferMessage`、`DragDrop[K]`、`DefaultDragMessage` |
| 直接操作与手势 | 手柄/自由对象移动 | `Move`、`MoveItems[K]`、`MoveMessage` |
| | 八向与整体缩放 | `Resize[K]`、`ResizeMessage` |
| | 滑动与行后滑动操作 | `Swipe`、`SwipeActions[K]` |
| | 长按与按住连发 | `Hold`、`Repeat` |
| | 二维取值与轨道区间 | `Area`、`Spans[K]`、`StackSpans`、`IsSpanFree`、`SpansMessage` |
| | 选定前试用预览 | `Preview[K]` |
| 列表与树 | 列表高亮与过滤 | `Listbox[K]`、`AsyncOptions[T]` |
| | 虚拟化、贴底、滚轮与行内编辑 | `Virtualizer`、`StickToBottom`、`ScrollPicker`、`InlineEdit` |
| | 树数据与勾选策略 | `TreeCollection[K]`、`TreeFromPaths`、`VisibleTreeRows`、`TreeCheckedStates`、`ToggleTreeChecked` |
| 动效与手势数学 | 折叠面板与出现/消失阶段 | `Panel`、`Presence`、`Animates` |
| | 速度、滑行、弹簧、橡皮筋、扇区 | `VelocityTracker`、`ProjectDistance`、`SolveSpring`、`RubberBand`、`SectorOf` |
| 弹层与层叠 | 弹层状态、关闭、披露与悬停 | `Popup`、`Dismiss`、`Disclosure`、`HoverIntent`、`HoverGroup`、`SafeArea`、`InSafeArea` |
| | 层叠栈与关闭原因 | `LayerStack`、`Layer`、`IsDismissal`、`Reason`（共享弹层内核见 `internal/overlay`） |
| 平台与工具 | 屏幕阅读器播报 | `Announce`（`Polite` / `Assertive`） |
| | 指针类型与软键盘避让 | `PointerKindOf`、`KeyboardInset`、`KeyboardOpen`、`AvoidKeyboard` |
| | 数值与分页辅助 | `NumberRange`、`NumberFormat`、`PageRange`、`PageCount` |
| 画布与撤销 | 画布缩放平移、端口连接与撤销栈 | `Viewport`、`ZoomMessage`、`Connect[K]`、`DefaultConnectMessage`、`UndoStack[T]`、`UndoMessage` |

## 纯函数值工具（`value/*`）

| 包路径 | 主要 API | 用途 |
| --- | --- | --- |
| `github.com/oneo-me/nsgo-ui/pkg/value/number` | `Range`、`StepFromKey`、`StepBy`、`StepValue`、`ScrubTo`、`Clamp`、`RoundTo`、`Wrap`、`DecimalsOf`、`FractionOf`、`ValueAt`、`FormatNumber`、`FormatRange`、`FormatParts`、`ParseNumber`、`IsPartialNumber` | 步进网格、拖动吸附与缓动、线性/对数刻度、按 locale 格式化与解析 |
| `github.com/oneo-me/nsgo-ui/pkg/value/text` | `Fold`、`Match`、`FuzzyScore`、`MatchRanges`、`MatchSegments` | 忽略大小写与变音符号匹配、模糊打分、高亮分段 |
| `github.com/oneo-me/nsgo-ui/pkg/value/color` | `Color`、`ParseColor`、`ConvertColor`、`FormatColor`、`IsInGamut`、`ToGamut`、`MixColor`、`ContrastRatio`、`ColorDistance`、`None`、`IsNone` | CSS 颜色解析与输出、12 种色彩空间互转、Oklch 色域映射、混色、WCAG 对比度与 Oklab 距离 |
| `github.com/oneo-me/nsgo-ui/pkg/value/image` | `Region`、`Crop`、`CropImage`、`WriteCrop`、`OrientedSize` | 旋转/翻转坐标换算、矩形与圆形抗锯齿裁剪、PNG/JPEG 编码 |
| `github.com/oneo-me/nsgo-ui/pkg/value/date` | `ISODate`、`MonthGrid`、`FirstDayOfWeek`、`MonthNames`、`WeekdayNames`、`FormatDate`、`FormatDateToParts`、`FormatDateRange`、`ParseDate`、`DatePattern`、`LocalizeDigits`、`Today`、`TimeOfDay`、`HourCycleOf`、`DisplayHour`、`HourFrom`、`FormatTime`、`ParseTime` | 日期运算、CLDR 月历与本地化名称、多格式解析、12/24 小时制时间 |

## 组件组装内核、Agent 运行时与契约测试

| 包路径 | 主要 API | 说明 |
| --- | --- | --- |
| `github.com/oneo-me/nsgo-ui/pkg/primitive` | `State[T]`、`Details`、`Dispatch`、`Action` / `AsyncAction`、`Controller[API]`、`StateController[T]`、`OpenController`、`Part`、`Pressable`、`CheckStates`、`Component`、`Choice`、`ItemSet`、`Indicator`、`Mirror`、`Slot` / `Vars` / `ProvideVars` / `Var`、`SourceOf`、`IsFocusFromKeyboard`、`FieldContext`、`FormContext`、`Preference[T]`、`ColorScheme` | 统一受控/非受控状态、变更来源、异步动作、样式约定、偏好与配色方案及 Agent 自动注册 |
| `github.com/oneo-me/nsgo-ui/pkg/agent` | `Bridge`（`Snapshot`、`Query`、`Act`、`ActAsync`、`Observe`、`ObserveWith`、`Tools`、`CallTool`、`RegisterMCP`）、`History`（`NewHistory`、`Seek`、`UndoSource`、`DescribeEntry`）、`StageChanges`、`WithSource`、`KeepSource`、`ProvideDescription`、`ProvideLabel`、`ProvideSection`、`ProvideRegion`；以及 `nsgo-ui` 独有的声明式边界 `Section`、`Confirm`、`Secret`、`Hidden` 与自动展开 `Reveals` | 进程内每图独立的语义运行时、权限审批、变更历史与试写、MCP 与 LLM 工具导出 |
| `github.com/oneo-me/nsgo-ui/pkg/contract` | `CheckPattern`、`CheckRTL`、`CheckAgentReady`、`CheckFocus`、`Announced`、`Changes`、`Drag`、`SetPlatform`、`DataProbe`、`Desktop` / `OtherDesktop` | 表驱动 WAI-ARIA 模式校验（含比规范更严的 Home/End、命名与模态要求）、RTL 镜像校验与 Agent 就绪校验 |

## 明确不做或由 NSGo 原生替代的能力

以下 Web / 浏览器专属能力不在 `nsgo-ui` 范围内，或已按 NSGo 的原生模型替代：

| 能力 | 处理方式与理由 |
| --- | --- |
| 服务端渲染与水合检查（`checkServer`、`preferencesScript`、首屏防闪烁脚本、CSS 级联层 `layer.css`） | 不做。NSGo 是原生桌面与移动应用框架，不存在服务端 HTML 输出、水合或 CSS 级联层。 |
| 浏览器存储与请求头（`localStorage` / `sessionStorage` / Cookie 存储、`Sec-CH-*` 客户端提示推断配色与指针类型） | 由 NSGo 替代。偏好与配色通过 `primitive.Preference` / `primitive.ColorScheme` 存于应用存储并跨窗口同步；指针类型与系统配色直接读自 `core.Env`（`behavior.PointerKindOf`）。 |
| 浏览器 Top Layer、DOM 容器传送（`container` / Portal）、`aria-keyshortcuts` 与 `hidden="until-found"` / `bindFindable` | 由 NSGo 替代。弹层由 `core.Overlay` 与 `behavior.LayerStack` 统一管理；快捷键通过 `behavior.FormatShortcut` 显示；折叠内容的按需展开由 `agent` 的 `Reveals` 承担。 |
| 软键盘/自动填充提示（`inputHints`） | 交由 `core.Input` 自身的键盘属性处理，不在组件库另设抽象。 |
| 浏览器内 WebMCP 工具注册 | 不做。`agent.Bridge.RegisterMCP` 已提供进程内 MCP 服务注册。 |
| Web 前端框架适配层与 Hook（如 `useAsyncOptions`、`useShortcut`、`useShortcutHint` 等） | 不做。NSGo 直接在 Go 中组合视图，对应能力以 `behavior.AsyncOptions`、`behavior.ShortcutsOf`、`behavior.FormatShortcut` 等 Scope 原语提供。 |
| 路由器链接生成（`getHref`） | 由 `OnNavigate` 回调代替（如 `pagination`、`navigationmenu`）。 |
| Web 下拉列表悬停滚动箭头（`SelectScrollUpArrow` / `SelectScrollDownArrow`） | 不做。`select` 列表建在原生 `core.Scroll` / `core.List` 上，由平台原生滚动承载。 |
| 仅限 DOM 的底层属性与语言辅助（`idPart`、`elements`、`css`、`live`、`selects`、`direct`、`byCell`、`byCellRange`、`prepareAnnouncements`、`pageLocale` / `userLocale` / `toLocale`、`matchesSheet`） | 不做。Go 与 NSGo 的响应式 `core.Signal`、`core.Ref`、`core.PartStates`、`nsgo/i18n` 与 `internal/overlay` 原生承担对应职责，无需 DOM 补丁或字符串拼装。 |
