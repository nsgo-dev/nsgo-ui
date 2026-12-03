# 架构设计

## 技术栈与交付形态

- **语言与平台**：Go（1.27+），基于 `github.com/nsgo-dev/nsgo` 公开 API（v0.4.0 之后的 main，含 base 的部件钩子、CLDR 数字格式、日历部件、accordion / collapsible 的部件和按键，日期与时间字段、日期选择器的部件，交互式表格（grid / treegrid）与 `Scope.Spare`，以及 Select 与 Combobox 的部件和内联补全）（`base`、`core`、`ui`、`automation`、`nsgotest`）；组件以 `base` 为底，见“基于 base 构建”。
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
        Value["value/number、value/text、value/color、value/image、value/date (纯函数值工具)"]
        Agent["agent (进程内语义 Bridge、安全边界、MCP)"]
        Contract["contract (WAI-ARIA / RTL / Agent 契约测试)"]
    end

    subgraph NSGo["NSGo 公开 API"]
        Base["nsgo/base (无样式组件)"]
        Core["nsgo/core (Scope / Signal / Focus / RTL)"]
        I18n["nsgo/i18n"]
        UI["nsgo/ui"]
        Auto["nsgo/automation"]
        Test["nsgo/nsgotest"]
    end

    App --> Controls
    App --> Components
    App --> Primitive
    App --> Behavior
    App --> Value
    App --> Agent
    Play --> NSGoUI
    Skill -.指导使用.-> NSGoUI

    Controls --> Primitive
    Controls --> Agent
    Controls --> UI
    Components --> Base
    Primitive --> Base
    Components --> Primitive
    Components --> Behavior
    Components --> Agent
    Primitive --> Behavior
    Primitive --> Agent
    Primitive --> Core
    Behavior --> Core
    Behavior --> Value
    Value --> Core
    Value --> I18n
    Agent --> Core
    Agent --> Auto
    Contract --> Agent
    Contract --> Test
```

## 模块职责

| 模块 | 路径 | 职责与依赖边界 |
| --- | --- | --- |
| 交互行为原语 | `behavior/` | 单一职责的交互控制器（焦点漫游（四向或单轴、记住上次聚焦项、`Preferred` / `Claims` 决定初始停靠点、禁用项可聚焦而启用项优先、可替换的 `Move` 与 `Check`）、按屏幕位置移动 `SpatialMove` 与 `NearestInDirection`、重建视图时保持焦点 `KeepFocus`、分礼貌与紧急两档的播报 `Announce`、焦点恢复、前缀输入定位、弹层状态与关闭、二维网格（`PageSize` 翻页、Mod+Home/End 到角落、`Rows` / `Cols` 与 `Reveal` 支持虚拟化、`OnMove` 带 Shift 供范围选择）、输入历史、单/多选（`AddRange` 把 Mod+Shift 范围追加到设锚点时的选择、锚点 `Anchor` / `SetAnchor` / `ClearAnchor`、`ToggleAll`、`Selectable`）、框选 `Lasso`（从表面空白处拖出矩形，绘制时逐项预览命中 `Hit` 与 `lassoed` 状态，松开时以 `lasso` 原因只上报一次，Shift 追加、Escape 取消，播报选中数量）、单元格范围 `CellRange`（建在 `GridFocus` 上：Shift 加方向键或按下、拖过单元格、Shift+Space 整行、Ctrl+Space 整列、Mod+A 全选、Escape 清除，每个单元格的选中与 `range-top` / `range-bottom` / `range-start` / `range-end` 边缘状态，`Text(read)`）与制表符分隔的 `CellsToText` / `TextToCells`、折叠披露、快捷键，以及数值范围与格式化、按住连发、悬停意图与互斥分组、查询过滤和分页页码、拖放（`Drag` 跟随指针：默认 3 点阈值、移动按帧合并、Escape 取消；`DragPreview` 跟随指针且对辅助技术隐藏的副本；`AutoScroll` 靠近滚动视图边缘时按帧滚动；建在其上的 `Reorder` 纵向、横向与网格排序，`TreeReorder` 扁平化的树行连同子树移动并按横向拖动或 Left / Right 改层级，`Transfer` 列表之间移动，`DragDrop` 标出前、后、内部的放置目标（`tree` 使用）；`SettleDraft` 在受控值追上之前保留草稿；键盘移动的原因为 `ReasonMoveKey`）、直接操作 `Move`（`Scale` 除以缩放、`AltArrows` 把方向键留给焦点）与滑动 `Swipe`，以及直接操作构件：`MoveItems[K]`（建在 `Drag` 上的键控位置：`Group` 一起移动、落在 `Step` 网格上、`Bounds` 只限制提交位置、Alt+方向键与 Alt+Shift、Escape 退回、`MoveTo` / `MoveBy` 以 `ReasonImperative` 只应用边界、`MoveMessage` 播报）、`Resize[K]`（n / e / s / w / ne / nw / se / sw 与 `ResizeMove` 手柄，最小与最大尺寸、`Aspect` 宽高比：角跟随移动更多的边、边手柄绕中心调整另一维，无宽高比时按住 Shift 保持起始形状，`Bounds`、`Step`、`Scale`；方向键移动边（边手柄只认自身方向），原因 `ReasonResizeKey`，`ResizeMessage` 播报）、`SwipeActions[K]`（行内容按 `Offset` 平移，`BindActions` 未露出时对指针与读屏隐藏但保留布局以读取宽度，松手越过一半宽度或甩动则保持打开，越过 `FullSwipe`（60%）执行 `OnFullSwipe`，同时只开一行，start / end 在 RTL 下镜像；聚焦行按 Left / Right 打开并聚焦首个操作，Escape 关闭并把焦点还给行，焦点离开即关闭，读屏另有「显示操作」动作）、`Hold`（`Delay` 500 ms、`Repeat`、10 点 `Tolerance`，Space / Enter 按住，移动超出容差、滚动接管手指、Escape（不再上传）或失焦取消，按住或取消后不再触发按压，`holding` / `held` 状态）、`Repeat` 的触控规则（鼠标按下即步进，手指在抬起或按住到位后才步进，滚动从不步进；Space / Enter 按住以指针节奏重复，鼠标移出时暂停、回来继续）、`Area`（二维取值，x 随文字方向、y 自下而上，方向键、Shift、Alt、Page 与 Home / End 经 `value/number` 的 `StepFromKey`，拖动结束才 `OnCommit`，按压原因 `ReasonTrackPress`）、`Spans[K]`（在轨道上画、移动与调整区间，网格、`MinSize` / `MaxSize`、`Overlap` 关闭时停在会重叠处，拖到其他轨道时仍留在原轨道列表并以 `Offset` 平移以免视图卸载打断手势，键盘沿轨道移动、Shift 调整终点、跨轨道换轨、Delete 删除，`SpansMessage` 播报；纯函数 `StackSpans` 把重叠区间分道并给出所在组的道数，`IsSpanFree` 判断是否空闲）与 `Preview[K]`（悬停、方向键或按住滑过时试用，按压或 Enter 选定，Escape、失焦与松手在选项外时清除，只有键盘试用会播报）（平台不给速度时用 `VelocityTracker` 估算、手指停住超过 40 ms 松开视为静止，事件带 `ProjectDistance` 算出的落点 `Projected`），动效 `Presence`（进入与退出阶段 `MotionPhase`、完成回调、减弱动效时跳过阶段；`internal/overlay` 的弹层动画阶段也建在它上面）与 `Panel`（高宽尺寸信号：关闭为 0、展开中为实测值、展开后为 auto，`Settled` / `Exited`，带着内部焦点关闭时把焦点还给触发器；`collapsible` 与 `accordion` 的内容用它），纯函数的手势数学 `ProjectDistance`、`SolveSpring`、`RubberBand` 与 `SectorOf`，以及列表与树的构件：`Listbox[K]`（分组与分隔线、按包含 / 词首 / 模糊或自定义打分过滤且忽略大小写与重音、真焦点或把焦点留在输入框的虚焦点、`Loop`、`Horizontal`（Left / Right，RTL 下镜像）、前缀输入（`Host` 视图上也可用）、翻页、`OnHighlight(key, index)` 与加载更多的 `OnEnd`；`ListRows` 是其纯函数过滤）、`AsyncOptions[T]`（按查询加载选项：防抖、最短长度、新查询取消旧加载并丢弃其结果、`LoadMore` 分页、`Status` / `Err`；combobox、command 与 select 共用）、`Virtualizer`（建在 `core.List` 上：先估算再按实测修正行高、稳定 key、`Keep` 让滚走的行仍挂载（停靠项、高亮项）、带对齐的 `ScrollToIndex`、`OnEnd`；`Listbox.Visible` 接上后停靠项滚出视口时由视口内首个启用项接管 Tab）、`StickToBottom`（跟随新内容，上滚时暂停并计数 `Unseen`，上方插入时保持位置）、滚轮选择器 `ScrollPicker`（停下时选中居中的启用项，每项有 `Offset`）、行内编辑 `InlineEdit`（Enter / F2 / 双击开始，Enter、Tab、失焦保存，Escape 取消，`OnCommit` 可拒绝）与树数据（`TreeCollection`、`TreeFromPaths`、`VisibleTreeRows`、`TreeCheckedStates` / `ToggleTreeChecked` 的 leaf / trunk / branch / independent 策略）等）。另定义各组件共用的变更原因词表 `behavior.Reason`（`ReasonTriggerPress`、`ReasonItemPress`、`ReasonClosePress`、`ReasonOutsidePress`、`ReasonEscapeKey`、`ReasonFocusOut`、`ReasonListNavigation`、`ReasonStepKey`、`ReasonDrag`、`ReasonMoveKey`、`ReasonSwipe`、`ReasonBack`、`ReasonReset`、`ReasonRestore`、`ReasonImperative` 等，`NewReason` 注册组件自己的原因，`IsDismissal` 判断关闭类原因）；平台与画布：`PointerKindOf`（主指针与能否悬停，读自 `Env`）、`KeyboardInset` / `KeyboardOpen` 与 `AvoidKeyboard`（按软键盘遮住的部分抬起视图）、画布视口 `Viewport`（滚轮平移，Ctrl/Cmd+滚轮与双指捏合围绕指针缩放，拖动空白处平移并借手势数学惯性滑行，聚焦画框时 + / − / 0 缩放、方向键平移，`Fit`、`Reveal`、`ZoomBy`、`ZoomTo`、`ZoomAt`、`PanBy`，屏幕与画布坐标互换 `ToCanvas` / `ToScreen`，`Place` 布局节点，聚焦的屏外节点自动平移进来，播报缩放比例）、端口连接 `Connect[K]`（指针在屏幕点半径内吸附，或 `Start` 后用方向键按屏幕位置选择、Enter 连接、Escape / Tab 取消，`CanConnect`、`Draft`、`Role`，每步播报）与组件内撤销栈 `UndoStack[T]`（变更后记录快照，同组在时间窗内合并，`Undo` / `Redo` 经 `OnRestore` 以 `ReasonUndo` / `ReasonRedo` 恢复并播报，Mod+Z 与 Mod+Shift+Z）。全部绑定 `*core.Scope` 生命周期，只依赖 `nsgo/core` 与下面的值工具；`NumberRange` / `NumberFormat` 与 `FoldText` / `MatchText` 建在值工具之上。 |
| 值工具 | `value/number`、`value/text` | 不绑定 Scope 的纯函数，只依赖 `nsgo/core` 与 `nsgo/i18n`。`number`：区间形状 `Range`（`Step`、`LargeStep`、`SmallStep`、吸附点 `Snap`，网格从有限的 `Min` 开始，按步长与 `Min` 的小数位舍入以免浮点漂移，`MaxOnGrid`），`StepFromKey` 把按键映射为 `Move`（方向键、Shift 大步、Alt 小步、Page、Home / End，`Arrows` 限定方向，RTL 镜像左右，输入法组字时不接管），`StepBy` / `StepValue`（离网格的值先落到前方网格点，步进停在途经的第一个吸附点），`ScrubTo`（吸附阈值含边界，`Ease` 让值在阈值内逐渐靠近吸附点，`Committed` 给出松手时提交的值），`Clamp`、`RoundTo`、`Wrap`、`DecimalsOf`，`FractionOf` / `ValueAt` 支持线性、`Log` 与自定义 `Scale`；`FormatNumber`、`FormatRange`、`FormatParts`、`ParseNumber`、`IsPartialNumber` 按语言书写与读取数字（数字字符、分组与小数分隔符、负号和百分号位置都从 `i18n.FormatNumber` / `FormatInteger` / `FormatPercent` 的输出推导并缓存，语言为空时是 ASCII、无分组的中性格式）。`text`：`Fold`（小写并去除变音符号），`Match`（逐词包含、逐词词首或模糊），`FuzzyScore`（0 到 1：完全相同、前缀、词首、包含、按序子序列依次递减，同档内短文本靠前），`MatchRanges`（返回原文的字节区间，折叠前后的偏移已换算）与 `MatchSegments`（按区间切成交替的匹配与未匹配分段用于高亮）。 |
| 颜色与图像值工具 | `value/color`、`value/image` | 同样是纯函数，只依赖标准库，供颜色选择器与图片裁剪器使用。`color`：`Color` 是色彩空间加三个通道（单位见 `Channels`：sRGB、线性 sRGB、Display P3 与 XYZ 为 0 到 1，HSL / HWB / HSV 的饱和度等为 0 到 100，Lab / LCH 亮度 0 到 100，Oklab / Oklch 亮度 0 到 1，色相为 [0, 360) 度），NaN 通道即 `none`；`ParseColor` 读 hex、颜色名、`transparent`、`rgb()` / `hsl()`（含旧的逗号语法）、`hwb()`、`lab()`、`lch()`、`oklab()`、`oklch()` 与 `color()`（`srgb`、`srgb-linear`、`display-p3`、`xyz`、`xyz-d50`、`xyz-d65`，另有 `FormatColor` 写 HSV 用的 `--hsv`），按 CSS 规则钳制通道并归一化色相；`ConvertColor` 以 XYZ D65 为根、沿各空间的父空间（如 HWB→HSV→sRGB→线性 sRGB→XYZ）走最短路径换算，矩阵由原色色度与白点推导，Lab 经 Bradford 适配到 D50，无色相的颜色进入带色相的空间时色相为 `none`；`FormatColor` 的 `Precision` 是整数部分之后的有效位数，另有 `Hex` 与 `Legacy`；`IsInGamut` / `ToGamut` 按 CSS Color 4 的做法保持 Oklch 亮度与色相、二分降低色度，直到裁切误差小于 0.02；`MixColor` 默认在 Oklab 中用预乘 alpha 混合，缺失通道取另一方的值并沿同类通道传递，色相支持 `Shorter`、`Longer`、`Increasing`、`Decreasing`；`ContrastRatio` 为 WCAG 2 对比度，`ColorDistance` 为 Oklab 距离；`Color` 实现 `image/color.Color`。`image`：`Region` 是「显示图」（源图顺时针转 `Rotation` 后再按 `FlipX` / `FlipY` 镜像）上的像素矩形，`ToSource` / `FromSource` / `SourceRect` 换算回源图，`Fit`、`Clamp`、`WithAspect`、`Rotate`、`Flip` 让矩形随操作覆盖同一批像素；`Crop` 在预乘 alpha 下缩小时按覆盖面积平均、放大时双线性插值，区域超出图片的部分透明，`Circle` 带抗锯齿边缘；`CropImage` / `WriteCrop` 输出 PNG 或 JPEG，JPEG 没有透明度，透明处用 `Background`（默认白色）填充。 |
| 日期值工具 | `value/date` | 同样是纯函数，只依赖 `nsgo/i18n`，供日历与日期、时间输入使用。`ISODate` 是不带时间与时区的公历日期（`YYYY-MM-DD`，零值表示没有日期，年份 0 到 9999），日期运算按自 1970-01-01 起的天数计算：`AddDays`、`AddMonths`（夹取到月末）、`AddYears`（2 月 29 日变成 28 日）、`DaysBetween`、`Weekday`、`StartOfWeek` / `EndOfWeek`、`StartOfMonth` / `EndOfMonth`、`DaysInMonth`、`ClampDate`、`IsSameMonth`；`MonthGrid` 按一周起始日排出月历（固定 6 周或按实际周数）；`Today(timeZone)` 是唯一读时钟的函数。本地化数据全部来自 `i18n`（CLDR 48.2.0），不内置表：一周第一天与时制取自 `i18n.RegionalOf`，月份名与星期名取自 `i18n.MonthNames` / `WeekdayNames`（独立与格式两种上下文），`FormatDate` / `FormatDateToParts` 包装 `i18n` 的同名函数（只保留年、月、日、星期，其余并入字面量），`DatePattern` 由 `yMd` 骨架的分段得出字段顺序、分隔符与占位，上下午与灵活时段取自 `i18n.DayPeriods`，本地数字从 `i18n.FormatInteger` 的输出推导；`FormatDateRange` 在月份写成文字或由文字标记（如「11月」）时只写一次共有的部分；`ParseDate` 认 ISO、本地数字顺序（任意分隔符、本地数字）和本地或英文月份名（含格式上下文的变格形式与希伯来语的前缀），缺年份用参考年，两位年份落在参考年前 80 年到后 19 年；`TimeOfDay`（`HH:mm[:ss]`）、`HourCycleOf`、`DisplayHour` / `HourFrom`、`FormatTime` 与 `ParseTime`（按时段的起止判断灵活时段属于上午还是下午）处理 12 / 24 小时制。语言为空时是 ISO 的中性格式、周一开始。 |
| 组件组装内核 | `primitive/` | 样式约定（`styling.go`：`Slot` 与 `Part.Slot` 输出 `data-slot`，`Data*` 状态名，`Vars` / `ProvideVars` / `Var` 数值变量，`Adopt`、`AdoptList` 与 `Button` 渲染 `base` 的部件，见“基于 base 构建”）；`State[T]`（受控/非受控，`OnChange(value, *Details)` 可 `Cancel`，`Details` 带 `behavior.Reason` 与 `agent.ChangeSource`；`OnCommit` 在交互结束时报告一次最终值且不可取消，`Begin` / `Commit` 把按住连发、拖动等期间的变更标为中间值；`Disabled` 与 `ReadOnly` 拦截人与 Agent 的变更，应用代码的调用照常通过）、`NewDetails` 的来源推导（`Part.Scope` / `TrackInput` 让部件的按压与按键在其输入设备下运行：按键为键盘，按住鼠标键按下为鼠标，未按鼠标键的指针视为触摸，既无指针按下也无按键的激活视为辅助技术；`KeyHandler` 包装 `cx.OnKeyWith`；`SourceOf`、`IsFocusFromKeyboard` 读取窗口最近的输入；未记录设备时按原因推断）、`Dispatch`（非状态的动作回调同样带可取消的 `Details`）、`Action`（运行稍后完成的 `AsyncAction`：处理函数拿到 `done(err)`，可在任意 goroutine 调用一次，`Go` 把函数放到独立 goroutine；完成前部件处于 pending，`Bind` 让它对辅助技术报 busy、忽略按压但仍可聚焦，约 1 秒后播报 `PendingAnnouncement`，默认 "Loading"，`NoPendingAnnouncement` 静音；失败进入 error 状态，带 `data-pending` / `data-error` 样式状态，下次按压清除；`State` 向 Agent 暴露 `pending` 与 `error`，`Agent` 返回 `agent.Pending`）、`Controller[API]` 与 `StateController[T]` / `OpenController`（组件经 `Controller` 字段把 API 交给外部代码，挂载前读为零值、写返回 `ErrNotMounted`，调用走变更回调与受控规则；弹层控制器支持 `Open(payload, func(OpenResult))`）、`Part.Bind` / `Part.BindInput`（把部件的 Ref、角色、标签、状态与事件合并进 `core.View` 或 `core.Input`，不覆盖调用方回调）、`Component`（`agent.Register` 自动注册，`Expose` / `ExposeAs` 暴露状态并经 `agent.EmitChange` 派发变更，无 Bridge 时为空操作）、`Choice`（字符串值 + 封闭选项 + `setValue` 动作）与 `ItemSet`（按树序收集条目部件作为选项）、`Component.Region` / `Contains`（标记面板区域：区域未显示时其中控件对 Agent 不可见，`OnReveal` 据此找到目标所在面板）`Orientation`（横向/纵向到 `behavior.Axis` 的映射）`FieldContext`（`ProvideField` / `FieldOf`，沿 Scope 向下传递表单字段的标签、描述、错误、名称、约束（`Constraints`）及无效/必填/禁用/只读状态，`New` 与根包包装控件自动应用；`Set` 标记字段组的上下文，只向下传递禁用与只读）以及 `FormContext`（`NewForm` / `ProvideForm` / `FormOf`：控件经 `RegisterState` 或 `RegisterValue` 以名称登记值，表单按树序收集 `FormValues`（多值控件每个值一项，禁用控件不提交），以 `State.Reset` 和 `ReasonReset` 重置（只读与禁用不拦截，值未变不上报），并按控件自身检查与字段约束给出 `Validity`（`valueMissing`、`typeMismatch`、`patternMismatch`、`tooShort`、`tooLong`、`rangeUnderflow`、`rangeOverflow`、`stepMismatch`、`customError`，以及控件读不出或不能取的值 `badInput`）；提交尝试之后字段才显示无效，提交失败时聚焦首个无效控件；`ImplicitSubmit` 供单行输入的 Enter 提交，`BindEnterSubmit` 在 Enter 提交后失焦的平台上把焦点交还给被拦下的首个无效控件）；偏好 `Preference[T]`（在 `Values` 中取值，存于应用存储的 `Key`，创建时以 `ReasonRestore` 恢复，其他窗口改动时以 `ReasonStorageSync` 跟随，经可取消的 `OnValueChange`，用 `Change` 绑定到控件）与配色方案 `ColorScheme`（system / light / dark，`System` 与 `Resolved`，`Apply` 让整个应用跟随）；指示器 `Indicator`（`NewIndicator` 跟随选中项与悬停项在容器内的矩形，`Direction` 给出选中项相对上一项的方向并以 `data-activation-direction` 显示，`Vars` 把矩形作为样式变量提供，tabs 与 segmented 的 `Indicator` 由它实现）与 RTL 下镜像图标的 `Mirror`，统一内置组件与自定义组件的编写形状。 |
| 语义运行时 | `agent/` | 基于 `core.NewKey` 在 Scope 树上挂载每图独立的 `Bridge`，提供 `Snapshot`、`Query`、`Act`、`ActAsync`、`Observe`、`Tools`、`CallTool` 与 `RegisterMCP`；提供 `Section`、`Confirm`、`Secret`、`Hidden` 声明式包装，自绘根视图的容器用 `ProvideSection` / `ProvideRegion` 推入分区与区域（`InRegion` 查询），`ProvideDescription` 为子树组件提供 Agent 可读的 `description`（如工具提示文本），以及变更来源：`ChangeSource` 分为 `SourceKeyboard`、`SourceMouse`、`SourceTouch`、`SourcePen`、`SourceVirtual`、`SourceAgent`、`SourceProgrammatic`（设备未知时为 `SourceUser`），`WithSource` 按窗口保存当前来源（无 Bridge 也生效），`KeepSource` 把来源带进定时器与 `cx.Post` 等延后工作；`Observe` 默认只报告提交后的值，`ObserveWith(ObserveOptions{Live: true})` 另报告交互中的中间值（`Change.Live`）；动作返回 `Pending` 表示稍后完成：`ActAsync` 等它完成再执行下一步并把失败报告为 `failed`，`Act` 在图 goroutine 上无法等待，遇到仍在运行的步骤以 `pending` 停止；`Act` 遇到不可见目标时由外向内打开目标所在的关闭位置（区域令牌是容器 ref、NUL 字节与面板键），一步最多 24 个，找不到位置时再让所有容器依次尝试 `Reveals`。权限：`Options.Allow` 在步骤改动任何东西前被询问（`expect` 除外），途中打开的每个位置作为 `reveal` 动作单独询问，`Action.Confirm` 带确认文字；拒绝以 `refused` 结束批次，没有 `Allow` 时确认内的步骤报 `needs_confirmation`（"needs a person"）；`Act` 与 MCP 在图 goroutine 上询问，`ActAsync` 在自己的 goroutine 上询问，因而可以等待人在应用里审批，多个批次按调用顺序排队；`AllowTimeout`（默认 5 分钟）到期报 `timeout`。`Act` 先整体校验批次，写入后再校验：设置未生效报 `not_applied`，越过 `min` / `max` 报 `out_of_range`，`increment` / `next` / `toggle` 等没能移动报 `no_change`；`expect` 只读，可指定键并按条目标签匹配；引用支持 `A > B > C` 路径（位置是分区，或持有目标的容器的标签与种类），歧义时 `Matches` 给出候选 ref；卸载的组件按种类、分区与标签记住 ref（最多 500 个），回来时复用，`Query` 以 `offPage` 列出，对它的步骤报 `gone`。快照最多 100 项并以 ref 为 `more` 的条目收尾，条目带 `pending`、`error`、`disabled` 与 `confirm`；`Query` 每页 50 项，用 `From` 翻页。组件没声明动作时按 `Entry.API`（`primitive.Spec.API`）中 `Set*` 与默认动词命名的方法推断动作，参数按方法签名转换；`open`、`close`、`toggle`、`select`、`clear`、`next`、`increment`、`reset` 等动词经对应的 `set*` 动作执行，不列在动作里。`Observe` 不报告关闭位置内组件的变更，弹层开关总是报告，`Change.Secret` 标记脱敏的变更。`History`（`NewHistory`）记录 `value`、`checked`、`pressed`（或 `Keys`）的提交变更，合并同一组件、键、来源与原因的连续变更（`itemPress` 与 `imperative` 除外），保密值脱敏且不还原；提供 `Entries`、`Position`、`Seek`（经 `set<Key>` 动作以 `SourceProgrammatic` 还原，还原本身不被记录）、`UndoSource`（每个键回到其他来源最后留下的值或初始值，条目标记 `Reverted`）、`Subscribe`、`Clear` 与 `DescribeEntry`；`StageChanges` 以 `Act` 步骤在真实控件上试写，`Staged.Revert` 只执行一次、由新到旧还原。 |
| 基础控件包装 | 根包 `nsgoui`（`controls.go` 等） | 为 `nsgo/ui` 常用视觉控件（`Button`、`Input`、`Switch`、`Checkbox`、`Select[T]`、`Slider`）提供零入侵的 Agent 语义包装，并继承所在 `field` 的标签与状态，以字段名称参与所在 `form`（单行 `Input` 的 Enter 提交表单）。 |
| 无头复合组件 | 每个组件族一个根目录小写包（`checkbox/`、`switch/`（包名 `switchctl`）、`slider/`、`rating/`、`tabs/`、`radiogroup/`、`segmented/`、`toggle/`、`toolbar/`、`collapsible/`、`accordion/`、`form/`、`field/`、`dialog/`、`drawer/`、`popover/`、`menu/`、`tooltip/`、`hovercard/`、`toast/`、`listbox/`、`combobox/`、`tree/`、`command/`、`progress/`、`meter/`、`pagination/`、`separator/`、`avatar/`、`scrollarea/`、`resizable/`、`numberinput/`、`passwordinput/`、`otpinput/`、`tokeninput/`、`fileinput/`、`triggermenu/`、`imagecropper/`、`calendar/`、`dateinput/`、`timeinput/`、`datepicker/`、`waterfall/`、`select/`（包名 `selectctl`）、`autocomplete/` 等） | 无样式、分部件的复合控件，全部由 `behavior` + `primitive` 组合实现。约定：`Root` 类型持有用 `primitive.NewState` 创建的状态（字段为 `Value` / `DefaultValue` / `OnValueChange`，披露类为 `Open` / `DefaultOpen` / `OnOpenChange`），并注册一个 `Kind` 为包名的 `primitive.Component`；各部件（`Trigger`、`Panel`、`Item` 等）是独立导出类型，经 `core.NewKey` 上下文读取 `Root`，用 `primitive.Part` 绑定到调用方经具名字段 `View core.View` 传入的视图（不可嵌入 `core.View`，否则 NSGo 会把它当普通视图挂载而跳过 `Render`）；变更回调签名统一为 `(value, *primitive.Details)`；稍后完成的动作统一为 `OnAction primitive.AsyncAction`（`dialog` / `drawer` 的 `Close`、`alertdialog` 的 `Cancel` / `Action`、`toast.MessageAction` 与根包 `nsgoui.Button`），动作成功后弹层才关闭、通知才消失，失败时保持打开，弹层与通知组件向 Agent 暴露 `pending` / `error`。已实现：`tabs`（`Root` / `List` / `Tab` / `Panel`，非活动面板默认保持挂载并经 `Reveals` 自动切换；`Indicator` 跟随选中或悬停的 tab，`TabIcon` 可在 RTL 下镜像；删除选中的 tab 时以 `ReasonItemRemoved` 选中相邻项；Agent 或应用切走的 `Lazy` 面板隐藏保留到再次显示）、`radiogroup`（`Root` / `Item` / `Indicator`，指示器带 `starting` / `ending` 动画阶段，`ReadOnly` 时方向键只移动焦点，`NoLoop`）、`segmented`（`Root` / `Item` / `Indicator`，必选单选，横向默认并在 RTL 下镜像，Agent 不能清空）、`toggle`（`Root` 按下状态 `Pressed` / `DefaultPressed` / `OnPressedChange`，Agent 动作 `toggle` / `setPressed`；`Icon` 显示按下状态；`Group` / `Item` 单按或多按，单按时 `Deselectable` 才能取消按下，`Item.OnPressedChange` 先于 `Group.OnValueChange`，按 `Name` 参与表单，种类为 `togglegroup`，Agent 动作 `setValue`）、`toolbar`（`Root` / `Item` / `Link` / `Input` / `Group` / `Separator`，根标签同时作为 Agent 分区；`Item.As` 把绑定好的视图交给菜单触发器等部件，`Input` 光标到边缘才离开）、`collapsible`（`Root` / `Trigger` / `Content`）、`accordion`（`Root` / `Item` / `Header` / `Trigger` / `Content`，单开或多开，触发器间上下键导航；`Header` 是默认 3 级的标题；每项先经 `Item.OnOpenChange` 可取消地得知自己的变化（先关后开：单开时拒绝关闭的项保留，替换它的项不再打开），再到 `Root.OnValueChange`；`accordion.Controller` 嵌入 `StateController` 并加上 `Open` / `Close` / `Toggle` / `IsOpen` / `OpenAll`（需 `Multiple`）/ `CloseAll`；两者的折叠内容默认保持挂载并经 `Reveals` 自动展开，内容是 `behavior.Panel`，`Size` 选高或宽，`PanelOf(cx)` 把尺寸信号交给内部部件，`OnOpenChangeComplete` 在过渡结束后回调）、`form`（`Root` / `Submit` / `ResetButton`，`OnSubmit(values, details)`、可取消的 `OnReset`、按名称的服务端 `Errors`（值变更后清除）与 `Controller`；注册种类为 `form` 的组件，Agent 动作 `submit`、`reset`、`validate`）、`field`（`Root` / `Label` / `Description` / `Error{Match}` / `Group` / `Control`，`FieldSet` / `Legend`；`Root` 持有名称与约束，`Invalid` 三态：nil 跟随校验，函数强制有效或无效；部件带 `valid`、`filled`、`required`、`readonly` 等样式状态；只向内部控件提供上下文，不注册自己的 `Component`）、`dialog`（`Root` / `Trigger` / `Backdrop` / `Content` / `Title` / `Description` / `Close`）、`alertdialog`（另有 `Cancel` / `Action` 与可多个的 `Close`，背景不关闭，打开时首个 `Cancel` 或 `Close` 获得焦点，Agent 动作 `cancel` / `confirm`；`Confirmer` 让应用从任意处 `Confirm(Request, done)` 排队确认，`Confirmations` 一次只显示一个，前一个关闭后才打开下一个，`Request.OnConfirm` 即 `Action` 的异步动作，`done` 以关闭原因是否为 `ReasonSelect` 判断是否确认）、`popover`（`Root` / `Trigger` / `Content` / `Close`）、`menu`（`Root` / `Trigger` / `ContextTrigger` / `Content` / `Item` / `CheckboxItem` / `RadioGroup` / `RadioItem` / `ItemIndicator` / `ItemIcon` / `Shortcut` / `Separator` / `Group` / `GroupLabel` / `Sub` / `SubTrigger` / `SubContent` / `Entries`，漫游焦点、前缀输入、指针停留即聚焦，Agent 动作 `activate`；`Item` 与 `Group` 的标签和禁用状态取自 `View`。每一层菜单是一个 `level`：根菜单与每个 `Sub` 各有自己的 `overlay.Root`、漫游焦点与条目，子菜单嵌套在父层的弹层里，随父层关闭，Escape 只关最上层；`SubTrigger` 是父层的条目，指针停留 100 ms 后打开，Right / Left（RTL 下镜像）打开和关闭，指针斜向移往子菜单时由 `behavior.SafeArea` 的三角区保持打开（三角区的顶点取指针最后一次在触发器上移动的位置，因为并非所有平台的进入与离开事件都带坐标）；sheet 呈现时子菜单也是 sheet，父层的条目随之隐藏，由子菜单替换该层级。勾选项与单选项选中后默认不关闭（`CloseOnSelect`），分别注册为 `checkbox`（`setChecked`、`toggle`）与 `radiogroup`（`setValue`）组件，经 `Reveals` 打开菜单与子菜单后操作；`Item.OnAction` 经 `primitive.Action` 运行，等待期间菜单保持打开，成功后才关闭，失败时菜单的 Agent 组件报告 `error`。`ContextTrigger` 在右键、长按（`ReasonContextMenu` / `ReasonLongPress`，锚定在指针处）或区域内焦点时的 Shift+F10 打开菜单，经 `overlay.Root.OpenFrom` 记录锚点；`Root.Items` 以数据声明条目，其快捷键随 `Root` 挂载、菜单关闭时也生效，`Entries` 部件把它们渲染出来，未渲染时 Agent 仍可列出与 `activate`）、`drawer`（部件同 `dialog`，另有 `Handle`、`SwipeArea`，以及 `Provider` / `Indent` / `OutletOf` 把抽屉的打开进度告诉周围的页面；`Content.Side` 取 `start` / `end` / `top` / `bottom`，用横向或纵向弹性布局贴边，start/end 随 RTL 镜像；`SnapPoints` 以窗口比例 `Fraction`、点数 `Pt` 或内容 `SnapContent` 描述面板露出多少，`SnapPoint` / `DefaultSnapPoint` / `OnSnapPointChange` 为受控与非受控状态，非受控时关闭后回到默认吸附点；面板在 `OnLayout` 中测量自身、窗口与内容沿轴的长度，静止时以 `Transform` 朝所贴的边移动，拖动期间显示 `data-dragging`；手指拖动面板时跟随，超过最大吸附点用 `behavior.RubberBand` 收敛，松手时用 `behavior.ProjectDistance` 推算滑行终点，停到最近的吸附点（`ReasonDrag`），终点低于最小吸附点四分之一以上、或在最小吸附点以下朝边快速甩动时以 `ReasonSwipe` 关闭，`NoCloseOnSwipe` 只保留吸附；面板内的滚动视图先滚动，滚到顶后拖动才移动抽屉（iOS 由 `PanScrollHandoff` 交接）；`Handle` 为可调节控件，按一下到下一个吸附点（`ReasonTriggerPress`），朝边与背离边的方向键逐级、Home / End 到两端（`ReasonStepKey`）；`ModalAbove` 经 `overlay.Options.ModalWhen` 让抽屉只在停于该吸附点及以上时模态，以下时不盖惰性层、隐藏 `Backdrop`、焦点自由；`SwipeArea` 在关闭时沿边拖入，经 `overlay.Root.SetPreview` 先显示面板，松手按同样的规则决定是否打开；Agent 状态 `snapPoint`、动作 `setSnapPoint`）、`tooltip`（`Root` / `Trigger` / `Content` / `Group`，`Root.Label` 即提示文本，作为触发器的无障碍描述并经 `agent.ProvideDescription` 成为其内组件的 `description`，关闭时不出现在快照中，内容不可聚焦）、`hovercard`（`Root` / `Trigger` / `Content`，非模态，指针停在内容上时保持打开）、`command`（`Root` / `Input` / `List` / `Page` / `Group` / `Item` / `Separator` / `Empty` / `Status` / `ItemIcon` / `ItemText` / `Shortcut` / `Entries` / `VirtualList`，`Value` 为高亮项、`Query` 为搜索文本、`Pages` 为页面栈，三者都是 `primitive.State`；标记条目在渲染时登记，`Root.Items` 声明的数据条目（分组、分隔线、带 `Children` 的嵌套页）在 `Root` 里展平，二者共用一个条目模型：默认模糊过滤，标记条目按树序、数据条目按 `behavior.ListRows` 打分排序，不匹配或不在当前页的标记条目保持挂载但隐藏，因此快捷键在条目被过滤或位于其他页时照样生效；打开页面时保存当前查询并清空，Escape 先清空查询再返回，空查询中的 Backspace 返回并恢复查询，返回后高亮打开该页的条目；运行条目时先 `OnSelect`（可取消），再打开页面或经按值保存的 `primitive.Action` 运行 `OnAction`（条目自身的，否则 `Root.OnAction`），等待中条目为 pending、失败为 error，成功后 `Dialog` 才关闭；`Loading` / `Error` / `OnLoadMore` 接 `behavior.AsyncOptions`，`VirtualList` 建在 `behavior.Virtualizer` 上，查询停顿后播报结果数量（挂载了 `Status` 时不播报）；焦点留在输入框，上下键（默认循环，`NoLoop` 关闭）与 Home / End 移动高亮，指针移过时高亮；`Dialog` 由 `dialog` 组合、经 `behavior.Shortcut` 打开，关闭时清空查询与页面，其中的 `command` 组件注册在对话框区域之外，对话框关闭时 Agent 仍可 `run`；Agent 动作 `run` 接受值、标签或 `Page > Group > Label` 并等待慢动作，`back` 返回上一页）、`listbox`（`Root` / `Option` / `ItemIndicator` / `ItemIcon` / `Group` / `GroupLabel` / `VirtualList`，建在 `behavior.Listbox` 上：`Orientation`、真焦点或 `VirtualFocus`、`PageSize` 翻页、多选的 Shift 与 Mod+Shift+Home / End 范围和 Mod+A 全选再按清空、`Deselectable`、`ReadOnly`；选项来自子节点或 `Items`，`VirtualList` 虚拟化时每个选项以描述报告序号与总数）、`combobox`（同样建在 `behavior.Listbox` 的虚焦点上：`Label`、`Input`、`Trigger`、`Clear`、`Value`、`Chips` / `Chip` / `ChipRemove` / `ChipsOverflow`、`Content`（`Presentation` 可呈现为底部 sheet）、`Status`、`Empty`、`SelectAll`（可按组）、`Create`（`MinLength`、可稍后完成的 `OnCreate`）、`List` / `VirtualList`、`Option`、`ItemText`（匹配高亮）、`ItemIndicator`、`GroupLabel`；`FilterMode` / `Score` / `Filter` / `NoFilter` 过滤、`Highlight` 三档、`EmptyItems`、`AllowCustomValue`、`MaxSelected`、`KeepQuery`，`Loading` / `Error` / `OnLoadMore` 接 `behavior.AsyncOptions`，结果数量变化后播报；自有原因 `chipRemove`、`clearPress`、`create`、`selectAll`，Agent 另有 `selectAll` 与 `create`）、`tree`（`Root` / `Item` / `Group` / `Toggle` / `ItemCheckbox`，按键泛型；选择沿用 `listbox` 的 `internal/pick`（`Mode` 为 `SelectNone` 时不注册选择动作），展开集合与勾选集合各是一个 `primitive.State`；勾选状态由已挂载条目建成的 `behavior.TreeCollection` 经 `TreeCheckedStates` / `ToggleTreeChecked` 按 `CheckStrategy` 计算并按条目版本与勾选值缓存，部分勾选的分支报告 `Indeterminate`，可勾选时 Space 勾选且先于拖拽拾取；`Items` 以 `RenderItem` 渲染数据（`ItemData.Group` 放子项），`HasChildren` / `LoadChildren` 在条目首次展开时于独立 goroutine 加载子项（树卸载时取消），加载中报告 `Busy` 与 `loading`，失败报告 `failed`，再次展开或 Right 重试，加载的子项同样经 `RenderItem` 渲染；`OnAction` 每个条目一个 `primitive.Action`，指针按下或 Enter 触发并先聚焦条目；`Current` 给出 `current` 数据状态并在无选择时取得 Tab 停靠点；Alt+Right / Left 展开或折叠整棵子树；`tree.Controller` 嵌入选择的 `StateController` 并加上 `ExpandAll`（跳过待加载的条目）、`CollapseAll`、`Reveal` 与 `SetChecked`；`Group` 常驻挂载、折叠时隐藏并标为 `Region`，`Reveals` 一次展开目标的全部祖先；设了 `OnMove` 时经 `behavior.DragDrop` 支持指针与键盘拖拽排序和嵌套（禁用的条目不接受放入其内），Agent 另有 `expand`、`collapse`、`expandAll`、`collapseAll`、`check`、`setChecked`、`activate` 与 `move`）、`progress` 与 `meter`（`Root` / `Indicator` / `Value`，共用内部包 `internal/gauge`：值来自 `Value func() float64`，`Indicator` 宽度设为填充百分比，值文本默认经 `behavior.NumberFormat` 格式化为百分比；只向 Agent 暴露值、范围与值文本，不注册动作；`meter` 另按 `Low` / `High` / `Optimum` 给出 `level`）、`pagination`（`Root` / `First` / `Previous` / `Pages` / `Page` / `Ellipsis` / `Next` / `Last`，页码列表来自 `behavior.PageRange`，两端按钮在边界处禁用，Agent 动作 `setPage` / `next` / `previous`）、`separator`（`Root`，装饰性分隔线对辅助技术隐藏，不注册 `Component`）、`numberinput`（`Root` / `Input` / `Increment` / `Decrement`，值为 `float64`、空为 NaN，输入只存草稿，Enter 或失焦时经 `behavior.NumberFormat` 解析并按 `behavior.NumberRange` 夹取、对齐步长后提交；按钮用 `behavior.Repeat` 按住连发）、`passwordinput`（`Root` / `Input` / `Toggle`，显示与隐藏经 `core.Dynamic` 重建输入并归还焦点）、`otpinput`（`Root` / `Slot{Index}`，每格一个 `core.Input`，代码无空位：聚焦代码之后的格会转到首个空格，而焦点从前一格移来时——如 Tab——继续向后移出代码，避免困住焦点）和 `tokeninput`（`Root` / `Input` / `List{Row}` / `Token` / `Remove`，焦点始终留在输入框，令牌选中态由 `Root` 持有；`HostOf` 交给内部的 `triggermenu` 读写草稿、插入令牌（`InsertPending` 插入待解析的令牌）、撤销与提交）；`triggermenu`（`Root` / `Input` / `Content` / `List` / `Item` / `ItemText` / `ItemIcon` / `Group` / `GroupLabel` / `Separator` / `Empty` / `Status` / `Hint`，建在 `behavior.Listbox` 的虚焦点上：触发器是数据，`Root` 按文本与光标（UTF-16 偏移）找光标前最近的有效匹配，只有输入才打开匹配，光标移动只会关闭，Escape 记下被忽略的匹配起点并随编辑平移，Control+Space 重新打开；`Content` 以 `AnchorBounds` 定位到光标；命令的参数在插入命令后按空格切分，`Hint` 在光标处显示未填参数的提示；`Load` 与参数的加载器共用一个 `behavior.AsyncOptions`，查询带上来源以丢弃别的来源的结果；输入法组字期间不绑定按键，组字中提交的编辑在组字结束时才算输入；嵌在 `tokeninput.Root` 里时改用令牌输入的 `Input`，选中项成为令牌，`Resolve` 期间是待解析令牌）；四者的 `Input`（或首个 `Slot`）认领所在 `field` 的 `ControlRef`，`passwordinput` 与默认的 `otpinput` 是 `Secret`。弹层类组件没有自身元素，`Root` 用 `core.Group` 渲染 `Children`，组件 `Ref` 取触发器的；它们共用模块内部包 `internal/overlay`：`primitive.State` 驱动 `behavior.Popup` 与 `behavior.Dismiss`，内容放在常驻挂载、关闭时隐藏的 `core.Overlay` 里并标为 `Region`，经 `Reveals` 自动打开；与 `collapsible` 一样注册 `setOpen`、`open`、`close`、`toggle` 动作；由触发器打开时焦点关闭后回到触发器，由快捷键或 Agent 打开时回到打开前的焦点；`Trigger.Payload` 让多个触发器共享一个弹层（内容经 `Controller.Payload` 读取，锚点与焦点归还跟随打开它的触发器），`Controller.Open(payload, done)` 从外部打开，关闭时以 `OpenResult{Reason, ReturnValue}` 回调（`Close` 等关闭部件的 `ReturnValue`、菜单项的值）。弹层内核还统一了：模态三档 `behavior.Modality`（`Modal` 在没有 `Backdrop` 时用一层不可见的惰性层接住页面的按压、滚轮与触摸，并容纳焦点；`TrapFocus` 只把 Tab 困在面板内；`None` 非模态），`Dismissible` 与 `OnDismissAttempt` 拒绝 Escape、返回、外部与背景按压和滑动（关闭部件、触发器、控制器与 Agent 仍可关闭；`behavior.Dismiss` 为此新增按原因判断的 `Allow` 与运行时切换模态的 `SetModal`），`InitialFocus` / `FinalFocus`（返回 nil 表示不移动焦点，由触摸打开时聚焦面板本身以免弹出软键盘），锚定内容的 `Side`（含随 RTL 镜像的 start / end）、`Align`、`SideOffset`、`AlignOffset`、`CollisionPadding` 与空间不够时的翻转（借助 `core.Overlay` 的放置与 `OnPosition`，锚点可以是 Ref、点或矩形 `behavior.Anchor`），`Arrow` 部件（`ArrowPadding`，被夹住时显示 `clamped`），`Presentation` 的 `Sheet` / `Auto`（底部 sheet 视为模态，经 `behavior.Swipe` 下滑关闭），嵌套（在另一弹层内容中渲染的弹层是其子层：随父层关闭，Escape 只关最上层，父层计数打开的子层），动作阶段 `behavior.MotionPhase`（面板打开的第一帧显示 `starting`，关闭时显示 `ending`；面板样式或类名带过渡或动画时内容保持显示到过渡结束，再回调 `OnOpenChangeComplete`），触发器 `Shortcut`、锚点卸载或移出窗口时以 `ReasonAnchorHidden` 关闭，以及切换载荷前可取消的 `OnPayloadChange`。部件经各包的 `StateOf(cx)` 读取 `primitive.PopupState`（阶段、位置 `behavior.Position`、层叠序号、嵌套与 sheet），面板另显示 `side-*`、`align-*`、`nested`、`nested-open`、`sheet` 等 data 状态。值组件的 `Root` 统一提供 `OnValueCommit`、`Controller`、`ReadOnly` 与表单用的 `Name`，带可聚焦条目的组件提供 `FocusableWhenDisabled`（禁用条目仍可经 Tab 或方向键到达，但按压无效）。`tooltip` 与 `hovercard` 另由 `behavior.HoverIntent` 控制同一状态（`overlay.Anchor` 绑定无按钮语义的锚点，`overlay.Hover` 接入指针、焦点进出与按下），`tooltip.Group` 提供 `behavior.HoverGroup` 让组内一次只开一个并跳过后续延迟；它们的层与外层对话框同在一个 `LayerStack`，Escape 先关闭它们；模态层只要仍是最上层的阻塞层就继续容纳焦点，焦点越界触发的外部工具提示不会夺走焦点陷阱。`toast` 不走 `internal/overlay`：`Manager`（`Add` / `Update` / `Promise` / `Dismiss` / `Clear`）持有消息，`Promise` 先显示 `TypeLoading` 的消息，工作在任意 goroutine 调用 `done` 后经 `Post` 换成成功或失败的消息（期间被关闭则不再出现）；`Toaster` 在置顶 `core.Overlay` 里渲染 `Limit` 条（先按优先级再按新旧挑选：高优先级——默认即 `TypeError`——即使较旧也立即占位，其余排队且保留剩余时间），每条消息一个倒计时（`TypeLoading` 不计时），区域内悬停、聚焦、滑动、动作或 `Close.OnAction` 运行时以及窗口 `Lifecycle` 不为活跃时按原因暂停、卸载时停止；`Toast` 部件挂载时按优先级定为礼貌或紧急的实时区域，之后升为高优先级的更新另经 `behavior.Announce` 紧急播报；`Side` / `Align` 决定层内位置（顶部时区域用 `ColumnReverse`，最新一条在上），每条经 `behavior.Swipe` 朝 `Side` 或对齐的边滑动时以 `ReasonSwipe` 关闭（`SwipeDirections` 改方向，`NoSwipe` 关闭），`Dismissible` 为假时不响应滑动、Escape 与 `Close`；`Toast` 在 `OnLayout` 中记录高度，`StateOf(cx)` / `StackOf(cx)` 由此给出序号、偏移、最前一条与整个堆叠的高度和展开状态（悬停或焦点在区域内，或 `Expanded`）；`Shortcut`（默认 F6）聚焦最新一条；区域注册为常驻层（模态对话框的焦点容纳不会把焦点从中拉回），Agent 看到 `toaster`（条目为各消息，动作 `act`、`dismiss`、`clear`）与每条 `toast`（状态 `description`、`type`、`action`、`cancel`，动作 `act`、`cancel`、`dismiss`），关闭原因含新增的 `behavior.ReasonTimeout` 与 `toast.ReasonCancel`。 |
| 契约测试 | `contract/` | 封装在 `nsgo/nsgotest` 之上的无头测试辅助（`DataProbe` 读出部件的 `data-*` 状态），各组件包的测试都经它校验：`CheckPattern` 覆盖全部已交付的 WAI-ARIA 模式（首版的 `Tabs`、`RadioGroup`、`Toolbar`、`Switch`、`Checkbox`、`Disclosure`、`Accordion`、`Dialog`、`AlertDialog`、`Popover`、`Menu`、`Listbox`、`Combobox`，以及 `ToggleButton`、`ToggleGroup`、`Segmented`、`Progress`、`Meter`、`Pagination`、`SpinButton`、`OTP`、`TokenInput`、`Tooltip`、`HoverCard`、`Drawer`（含滑动关闭）、`ToastRegion`、`Command` 与 `Tree`（`Reorder` 时含键盘拖拽排序，`Checkboxes` 时含 Space 勾选），以及嵌套在其他弹层里的菜单 `NestedMenu`、sheet 呈现的菜单 `SheetMenu`、表单内的控件 `FormControl`、菜单的子菜单 `Submenu` 与勾选和单选项 `MenuCheckItems`，以及 `resizable` 把手遵循的窗口分割器 `WindowSplitter`、`imagecropper` 选框与手柄遵循的滑块 `Slider`、`slider` 多个滑块遵循的 `MultiThumbSlider`（每个滑块的范围止于相邻滑块、Tab 依次经过、Home / End 不越过相邻滑块）、`calendar` 月份网格遵循的日期网格 `DateGrid`（单一停靠点，方向键按天按周、Home / End 到周首周末、Page 键翻月，按压选中），`dateinput` / `timeinput` 遵循的分段微调框 `SpinButtonSegments`（命名的组内每段是有范围的 `RoleSpinButton` 停靠点，左右键在段间移动，上键步进、下键退回，Backspace 先清空再退回上一段，输入数字逐段填满）、`datepicker` 遵循的日期选择对话框 `DatePickerDialog`（触发按钮打开带焦点的命名对话框，Escape 关闭并把焦点还给触发按钮，输入框内 Alt+Down 打开，选中一天关闭并写入输入框）、`select` 与 `nsgoui.Select` 遵循的仅选择型 combobox `Select`（有名字的 `RoleCombobox` 触发器是 Tab 停靠点，Down、Up、Return 与 Space 都打开，Escape 关闭并把焦点留在触发器，按下一项选中、关闭并成为触发器的值），`CheckRTL` 另校验其在 RTL 下左键增大主面板）的角色、键盘、焦点移入与归还和禁用项跳过，并比规范的最低要求更严：listbox、tabs 与 toolbar 必须支持 Home / End，每个 tablist 都要有名字，模态对话框、抽屉与 sheet 必须标为模态（NSGo 以对话框角色向读屏器标记模态，面板自身或外层须为 `RoleDialog` / `RoleAlertDialog`）。每个模式在 `patterns.go` 的表里登记名字和检查函数，新模式随组件落地时加一行；检查按主题分在 `controls.go`、`overlays.go`、`collections.go`、`variants.go`、`menus.go` 与 `splitter.go`；`helpers.go` 提供 `Announced`（断言播报内容）、`Changes`（经 `agent.Bridge.Observe` 断言变更的 Reason 与 Source）、`Drag`（`To` 另一个视图或 `By` 一段距离）与 `SetPlatform`（Apple / 其他平台，用来测快捷键的显示）；`CheckRTL` 校验 RTL 下方向键与横向布局镜像，`LayoutOnly` 只校验布局，只给 `Content` 时校验贴边面板相对窗口镜像；`CheckAgentReady` 校验命名完整性、组件形状（`ComponentCheck`：种类、动作、状态、选项）、隐私脱敏、隐藏屏蔽、确认拦截与容器 `Reveals`（`RevealCheck`）；另有 `CheckFocus` 与测试环境选项 `Desktop`、`OtherDesktop`。 |
| Agent 技能与演示 | `skills/nsgo-ui/`、`internal/skilldocs/`、`examples/playground/` | `skills/nsgo-ui/` 存放面向 AI Agent 的技能：`SKILL.md` 负责任务路由、核心约定与验证清单，`references/` 下按需查阅界面搭建、多部件组件示例（输入、反馈、命令面板与树）、组件组装、Agent 接入与契约测试五篇参考；其中的 Go 代码片段都摘自 `internal/skilldocs` 的测试，随 `go tool nsgo test ./...` 编译运行，`TestSnippetsMatchSkill` 校验文档片段与测试代码一致；`examples/playground/` 提供可运行的交互演示：分区展示全部无头组件和直接用 `behavior` + `primitive` 组装的自定义 `Rating` 评分组件，Lasso and Ranges 分区展示可框选的画板（Shift 与 Mod 范围、Mod+A、锁定不可选的形状）和可区域选择、按制表符复制粘贴的表格，Release 分区逐条记录变更的原因与来源（锁定时只读的发布通道、按住连发只提交一次的工作进程数、禁用但仍可聚焦的工具栏项，多个服务经控制器共享的重启对话框，其 Restart 与 Publish 按钮是可能失败的慢动作），Agent Console 演示 `Snapshot`、`Query`（`Within`）、`Act`、`Reveals`、`Confirm`、`Secret` 与 `Hidden`，按标签运行命令、写入保密验证码、移动树节点与操作通知，以及等待人审批的提示（`ActAsync` 与等待中的 `Allow`）、按来源撤销 Agent 的变更（`History.UndoSource`）和暂存后还原（`StageChanges`），`app_test.go` 经 `contract` 与 `agent.Bridge` 校验每个分区。 |

## 基于 base 构建

NSGo 的 `base` 是它自带的无样式组件，负责行为、状态和无障碍。nsgo-ui 的组件以 `base` 为底：渲染 `base` 的组件，只在它之上加 `base` 没有的部分——按部件拆分的组件结构、Agent 注册、`form` 参与、来源与 `Reason` 变更模型、Controller、异步动作和 `contract` 契约测试。`base` 已经做了的行为不在 `core` 上再实现一遍；`base` 缺的能力优先提给 NSGo 上游，上游合入之前 nsgo-ui 才保留自己的实现。

### 样式约定

每个组件都按同一套约定输出样式钩子，由 `primitive` 统一实现（`primitive/styling.go`）：

- **类与样式**：每个部件都接受 `Class` / `ClassFunc` 和 `Style` / `StyleFunc`，通过部件的 `core.View` 传入，和 `base` 的部件一样。
- **`data-slot`**：每个部件都通过 `core.PartStates.Data` 输出 `slot=<组件>-<部件>`，根部件就是组件名（`primitive.Slot("tabs", "list")` 是 `tabs-list`，`primitive.Slot("tabs", "")` 是 `tabs`）。`primitive.Part.Slot`、`primitive.Spec.Slot` 和 `primitive.SlotStates` 负责输出。
- **状态名**：状态是 `data-*` 状态，名字用 `primitive.Data*` 常量：`open` / `closed`、`checked` / `unchecked` / `indeterminate`、`selected`、`highlighted`、`pressed`、`disabled`、`readonly`、`required`、`invalid` / `valid`、`filled`、`focused`、`starting-style` / `ending-style`、`dragging`、`pending`、`placeholder`、`current`、`expanded`、`loading`、`empty`、`has-icon`、`mirror`、`nested`、`nested-open`、`swiping`、`popup-open`。带值的状态用 `primitive.DataValue` 写成 `name=value`：`orientation`、`side`、`align`、`level`、`activation-direction`、`presentation`。
- **类名写法**：布尔状态用 `data-open:`；带值状态和 `data-slot` 用属性选择器，本身用 `[&[data-side=top]]:`，子孙用 `[&_[data-slot=tabs-tab]]:`。NSGo 目前不支持 `data-[side=top]:` 这种变体写法。
- **数值变量**：部件的数值样式变量是具名信号（`primitive.Vars`），部件通过 `primitive.ProvideVars` 提供，部件内的视图用 `primitive.Var(cx, name)` 读取，名字与下表一致。
- **测试**：`contract.DataProbe` 读出部件实际输出的 `data-*` 状态，组件测试用它断言 slot 和状态名。

已改名的状态：

| 旧名 | 新名 | 涉及 |
| --- | --- | --- |
| `starting` / `ending` | `starting-style` / `ending-style` | `behavior.Presence` 及所有弹层、折叠面板、指示器 |
| `activation-left` … `activation-down` | `activation-direction=left` … `=down`，以及 `=none` | `primitive.Indicator`（tabs、segmented、navigationmenu） |
| `side-top`、`align-start` 等 | `side=top`、`align=start` | 锚定弹层的面板与箭头 |
| `sheet` | `presentation=sheet` | 以 sheet 呈现的弹层、combobox |
| 无 | `open` / `closed` | 弹层面板与 Backdrop |
| 无 | `popup-open` | 弹层的 Trigger |
| 无 | `selected` / `disabled` | 选项及其内部部件（listbox、combobox 等共用的 `internal/pick`） |
| `horizontal` / `vertical` | `orientation=horizontal` / `=vertical` | scrollarea 的 `Scrollbar` 与 `Thumb`，resizable、carousel 的全部部件 |
| 无 | `selected`、`disabled`、`current`、`swiping` | carousel 的 `Item` 与 `Indicator`，pagination、carousel、resizable 的按钮与手柄，pagination 的 `Page`，toast 的 `Toast` |
| `horizontal` / `vertical` | `orientation=horizontal` / `=vertical` | separator（含 toolbar 的 `Separator`），timeline 的 `Root` 与 `Connector`；fileinput 的 `List` 新增 |
| `busy` | `loading` | timeline 的 `Root` |
| `time`、`description` | 无（由 `data-slot` 的 `timeline-time`、`timeline-description` 代替） | timeline 的 `Time`、`Description` |
| `light` / `dark`、`scheme-system` 等 | `appearance=light` / `=dark`、`scheme=system` / `=light` / `=dark` | preferences 的 `ColorScheme` 与 `ColorSchemeToggle` |
| `box` / `frame`、`rectangle` / `circle`、`n` … `sw` | `mode=box` / `=frame`、`shape=rectangle` / `=circle`、`position=n` … `=sw` | imagecropper 的 `Root`、`Viewport`、`Selection`、`Grid` 与 `Handle` |
| 无 | `disabled`、`invalid`、`focused` | field 的全部部件（与 `PartStates` 的同名标志并存），`FieldSet` 与 `Legend` 的 `disabled` |
| 无 | `level=N`、`branch`、`expanded`、`selected`、`disabled`、`outside` | waterfall 的 `Row`、`RowHeader`、`Indicator`、`Cell`、`Bar`（`outside` 只在 `Row`、`Cell`、`Bar` 与 `Mark` 上） |
| 无 | `selected`、`disabled`、`pressed`、`focused`、`invalid` | timeline 的 `Item`、`Marker`、`Connector`，fileinput 的 `Item` 与粘贴 `Dropzone`，tokeninput 的 `Token`，imagecropper 的 `Selection`、`Handle` 与按钮，preferences 的 `ColorSchemeToggle` |

数值变量表（✓ 为已提供，其余在全量迁移时按此命名补齐）：

| 变量 | 含义 | 提供者 |
| --- | --- | --- |
| `active-tab-left` / `-top` / `-width` / `-height` / `-right` / `-bottom` | 选中标签在列表内的矩形 | ✓ `tabs.Indicator`（`Indicator.Vars`） |
| `anchor-width` / `anchor-height` | 锚点尺寸 | ✓ 所有锚定弹层的 Content |
| `available-width` / `available-height` | 弹层在所在一侧可用的空间 | ✓ 所有锚定弹层的 Content |
| `transform-origin-x` / `transform-origin-y` | 弹层朝向锚点、缩放动画的原点 | ✓ 所有锚定弹层的 Content |
| `nested-open` | 弹层内打开的嵌套弹层数 | ✓ 所有弹层的 Content |
| `nested-dialogs` | 对话框内打开的嵌套对话框数 | ✓ `dialog.Root` |
| `accordion-panel-height` / `-width`、`collapsible-panel-height` / `-width` | 面板内容测得的高度与宽度，供展开动画使用 | ✓ `accordion.Item`、`collapsible.Root`（取自 `behavior.Panel` 的 `Measured`） |
| `slider-thumb-position` | 第一个滑块拇指在轨道上的位置，百分数 | ✓ `slider.Root` |
| `slider-indicator-start` / `-size` | 填充部分在轨道上的起点与长度，百分数 | ✓ `slider.Root` |
| `rating-fill` | 一颗星被显示的分数（预览或值）填满的比例：0、0.5 或 1 | ✓ `rating.Item` |
| `progress-value` / `meter-value` | 进度与度量占比，百分数（不确定时为 0） | ✓ `progress.Root`、`meter.Root` |
| `toast-index` / `toast-offset-y` / `toast-height` / `toast-swipe-movement-x` / `-y` | 通知在堆叠中的序号、偏移、高度与滑动距离 | ✓ `toast.Toast` |
| `drawer-swipe-movement-x` / `-y`、`drawer-height` | 抽屉滑动距离与高度 | drawer |
| `scroll-area-corner-width` / `-height`、`scroll-area-thumb-width` / `-height` | 滚动条角落与拇指尺寸 | ✓ `scrollarea.Root`（角落）、`scrollarea.Scrollbar`（拇指） |
| `resizable-panel-size` | 面板尺寸，百分数 | ✓ `resizable.Panel` |
| `timeline-index` / `timeline-count` | 条目的序号（从 0 起）与条目总数 | ✓ `timeline.Item` |
| `waterfall-level` | 行的层级（顶层为 1） | ✓ `waterfall.Row` 所在的行 |
| `waterfall-start` / `waterfall-size` | 条形在 Range 内的起点与长度，百分数 | ✓ `waterfall.Bar` |
| `waterfall-tick` / `waterfall-mark` | 刻度与标记在 Range 内的位置，百分数 | ✓ `waterfall.Tick`、`waterfall.Mark` |
| `image-cropper-aspect-ratio` / `image-cropper-zoom` | 裁剪的宽高比（自由裁剪为 0）与相对适配尺寸的缩放 | ✓ `imagecropper.Root` |
| `navigation-menu-viewport-width` / `-height` | 共享视口尺寸 | navigationmenu（现由 `ViewportOf` 给出） |

### 渲染 base 的部件

`base` 的每个组件都接受根视图的 `Ref` 和嵌入的 `base.Hooks`（`ClassFunc`、`PartStates`、`OnFocus`、`OnBlur`、`OnKeyDown`），nsgo-ui 用 `primitive.Hooks(v)` 把部件视图里的这些字段原样交给它：面板由标签页的 `Ref` 标注，`data-slot` 与状态走 `PartStates`。`base` 部件仍不接受的 `core.View` 字段（`Focusable`、鼠标事件、`AccessibilityDescription` 等），由 `primitive.Adopt(cx, part, v)` 在渲染后合并到它的 `core.View` 上：`base` 部件类型里同名的字段（含 `Hooks` 的）归它，其余字段为零时取调用方的，两边都设的事件处理函数先跑 `base` 的。`primitive.Button` 把任何按钮型部件渲染成 `base.Button`，`primitive.AdoptList` 对 `base.List` 渲染出的 `core.List` 补上它不转发的字段。roving focus 等导出后，nsgo-ui 不再改写 `Focusable`，`Adopt` 随之删除。

原型与已迁移组件的现状：

| 组件 | 渲染的 base 组件 | 仍由 nsgo-ui 实现 | 原因 |
| --- | --- | --- | --- |
| `tabs` | `List` 是 `base.Tabs`，`Tab` 是 `base.Tab` | 方向键（`behavior.RovingFocus.KeyDown` 在标签的 `OnKeyDown` 里接管，并吞掉 `base.Tabs` 会响应的方向键）、`Indicator`、`Panel` | `base.Tabs` 不接受方向、手动激活、禁用项可聚焦，激活只报告一次按压（分不出键盘导航的 Reason）；指示器不跟随悬停、不给方向；没有 Panel |
| `dialog` | `Trigger`、`Close` 是 `base.Button` | `Backdrop`、`Content`（`internal/overlay`） | `base.Dialog` 关闭时卸载内容（Agent 的 `Reveals` 需要内容保持挂载），只能是 `core.Modal` 模态（没有仅困住焦点和非模态），弹出层不接受 `Ref`、可聚焦、`LabelledBy`，`OnCancel` 不带原因，没有可动态判断的 `Dismissible`，没有嵌套状态 |
| `accordion` | `Root`、`Item`、`Header`、`Trigger`、`Content` 依次是 `base.Accordion`、`AccordionItem`、`AccordionHeader`、`AccordionTrigger`、`AccordionPanel`；触发器之间的方向键、按压与“单开不可收起”（`NoCollapse`）用 `base` 的 | 打开状态与 Reason、逐项可取消的 `OnOpenChange`、面板尺寸动画与动作阶段（`behavior.Panel`，以 `Panel.EndingStyle` 作为 `base` 面板的 ending 部分，两边在同一次过渡结束时收起）、关闭时焦点回到触发器 | `base` 的方向键跳过禁用的触发器：`FocusableWhenDisabled` 时 nsgo-ui 不把禁用交给 `base`，由触发器的 `Part` 禁用它；`base` 面板的 `OnContentSize` 会给内容多包一层视图，所以面板尺寸仍由 `behavior.Panel` 测量 |
| `collapsible` | `Root` 是 `base.Collapsible`，`Trigger` 是 `base.CollapsibleTrigger`，`Content` 是 `base.CollapsiblePanel` | 同 accordion：打开状态与 Reason、面板尺寸动画与动作阶段、关闭时焦点回到触发器 | 同 accordion 的 `FocusableWhenDisabled` 与面板尺寸 |
| `listbox` | `VirtualList` 是 `base.List`（不带 `Selection`） | 选择、按键、焦点、`Option` | `base.List` 的行不能逐个禁用、分组或作为真实焦点，选择模型只有光标式（焦点停在列表上），没有方向、循环、取消选择、`PageSize`；它也不转发 `OnViewableItemsChange`、`ViewabilityConfig`、`LoadMoreThreshold`、`Horizontal`，由 `AdoptList` 补上 |

公开 API 变化：三个原型的 Go API 没有破坏。行为上的变化是样式约定本身：上表的状态改名会影响按旧名写的类名（`data-starting:` 要改成 `data-starting-style:`，`data-activation-left:` 要改成 `[&[data-activation-direction=left]]:`），`ActivationDirection.Data()` 对 `ActivationNone` 也返回 `activation-direction=none`；`listbox.VirtualList` 在列表外多了一层 `base.List` 的视图。accordion 与 collapsible 的 Go API 也没有破坏：`accordion.Root` 的视图现在带 `RoleGroup`，各部件新增 `data-slot` 与 `open` / `closed`、`disabled` 状态；accordion 的每个触发器都是 Tab 停靠点（`base` 的做法，也是 WAI-ARIA accordion 模式的做法），方向键只在它们之间移动焦点。

展示类组件（progress、meter、avatar、pagination、carousel、scrollarea、resizable、toast）的现状，它们都渲染 `base` 的组件及其部件：

| 组件 | 渲染的 base 组件 | 仍由 nsgo-ui 实现 | 原因 |
| --- | --- | --- | --- |
| `progress`、`meter` | `Root` 是 `base.Progress`（`Parts`、`Min` / `Max`），`Track` 是 `base.ProgressTrack`，`Indicator` 是 `base.ProgressIndicator`（`FillWins`） | `Label`、`Value`、meter 的分档 | `base` 没有标签、数值文本与分档 |
| `avatar` | `Root` 是 `base.Avatar`（`Parts`、`KeepPrevious`、`LabelFunc`），`Image` 是 `base.AvatarImage`，`Fallback` 是 `base.AvatarFallback` | `Fallback` 的 `Delay`、`StateOf` 与 Agent 状态 | — |
| `pagination` | `Root` 是 `base.Pagination`（`Parts`），按钮与 `Ellipsis` 是 `base.PaginationControl` | `Pages` 的页码区间（`behavior.PageRange`） | `base.PaginationRange` 的算法相同，但页数或边界页数极大（如 `math.MaxInt`）时会溢出、不返回 |
| `carousel` | `Root` 是 `base.Carousel`（`Index`、`OnChanging`、`State`、`Disabled`、`Autoplay`、`Playing`），`Content` 是 `base.CarouselContent`（`ClassFunc`、`PartStates`），`Item` 是 `base.CarouselItem`，按钮与 `Indicator` 是 `base.Button` | 页码状态与 Reason（`OnChanging` 交给页码状态，取消时拖动回到原页；页由 `CarouselState.Pages` / `PageOf` 给出）、屏幕外惰性与“N of M”、自动播放的暂停规则与不循环时停在末页、可选的 `Viewport`、`IndicatorGroup` 的 tablist | `base` 的自动播放不因窗口隐藏、减弱动效或焦点在 `base` 控件以外的部件上暂停，nsgo-ui 让 `Autoplay` 的间隔在这些时候为 0；`base` 没有只读，只读时 `OnChanging` 拒绝变更 |
| `scrollarea` | `Scrollbar` 是 `base.Scrollbar`（`ForceMount`、`Parts`、`PageOnTrackPress`），`Thumb` 是 `base.ScrollbarThumb`，`ScrollToEnd` 是 `base.Button` | `Root`、`Viewport`、`Corner`，按 `Type` 挂载滚动条 | `base` 没有滚动区域本身 |
| `resizable` | `Root` 是 `base.ResizablePanelGroup`（`OnResizing`、`OnResize`、`Keyboard`、`Step` / `LargeStep`），`Panel` 是 `base.ResizablePanel`（`SizePercent`、`Collapsed`、`MinSize` / `MinPercent`、`MaxSize` / `MaxPercent`、`CollapsedSize` / `CollapsedPercent`），`Handle` 是 `base.ResizableHandle`（`TakesRoom`、`Thickness`、`Disabled`、`OnDoublePress`，应用的类与样式落在中线上） | 百分比布局与 Reason、可取消的变更与一次拖动一次的提交、`AutoSaveID`、手柄取值的范围与文本、在最小尺寸处再按方向键折叠、拖动中的 `dragging` 状态、代理动作与 Controller | 面板受控（`SizePercent` 与 `Collapsed` 跟随 nsgo-ui 的布局），`base` 的 `AutoSave` 用不上，nsgo-ui 以它的格式与键自己读写，并把旧格式读一次后改写；`base` 的组内手柄不报告拖动的开始与结束，方向键停在最小尺寸，`HandleValuePercent` 的范围只看前一个面板自己的限制，nsgo-ui 在 `ResizableHandle` 渲染出的条带视图上补上这些；`base` 的百分比按内容区减去手柄计算，没有扣掉子项之间的间距，nsgo-ui 按面板尺寸之和换算 |
| `toast` | `Toast` 是 `base/toast` 的 `Toast`（`SwipeOnRoot`、`NoAnnounce`），按钮是 `base.Button` | `Toaster`、`Manager`、滑动（`behavior.Swipe`） | `base` 的滑动位移只在原生动画值里，读不成 `toast-swipe-movement-*` 变量；`Manager` 的计时器按原因暂停 |

这一组的 Go API 没有破坏；行为上的变化是：上表 `orientation` 的改名，progress 与 meter 的根视图成为 `base.Progress`（`Accessible`，子孙合并为一个无障碍元素），pagination 的根视图默认横向排列（`base.Pagination` 的 `Direction: Row`，应用的 `Style` 仍可覆盖），avatar 的 `Image` 叠在头像上（绝对定位铺满），`Fallback` 默认与头像同大，换图时保留的旧图不再有 `-previous` 结尾的 `TestID`，scrollarea 按压轨道总带动画（除非系统减少动态效果），拇指的位置在 `base` 外层视图的平移上。

暂留在 `core` 上的组件（field、form、preferences、separator、timeline、fileinput、imagecropper、tokeninput）不渲染 `base` 的组件，只补齐样式约定：每个部件输出 `data-slot`（field 的 `FieldSet` 是 `fieldset`，preferences 的 `Reset` 按所在组件是 `preference-reset` 或 `color-scheme-reset`），状态名改用上表，数值变量见变量表；本来就是按钮的部件（form 的 `Submit` / `ResetButton`，preferences 的 `ColorSchemeToggle` / `Reset`，fileinput 的 `Trigger` / `ItemRemove`，imagecropper 的 `Zoom` / `Rotate` / `Flip`，tokeninput 的 `Remove`）由 `primitive.Button` 渲染成 `base.Button`。`tokeninput.Input` 与其他组件的输入框一样是 `core.Input`，没有部件状态，不输出 `data-slot`。tokeninput 等 `base` 有了 `TagInput` 之后再迁移。

这一组的 Go API 没有破坏；行为上的变化是上表的状态改名与新增状态，以及按钮部件的视图成为 `base.Button`。

文本与动作控件（button、input、textarea、label）是新做的无头包，根包的 `nsgoui.Button`、`nsgoui.Input` 改为建在前两个之上：

| 组件 | 渲染的 base 组件 | 仍由 nsgo-ui 实现 | 原因 |
| --- | --- | --- | --- |
| `button` | `Root` 是 `base.Button`（`primitive.Button`） | 异步 `OnAction` 的 pending 与 error、`Type` 的表单提交与重置、`FocusableWhenDisabled`、按子孙文本取名 | `base.Button` 只有 `Busy`，没有表单与动作 |
| `input`、`textarea` | `Root` 是 `base.Input`（即 `core.Input`，textarea 为 `Multiline`；随内容增高由 `MinHeight` / `MaxHeight` 原生完成） | 值的状态与来源（`internal/textfield`）、取消后恢复文本与光标、`OnKeyDown` 里的 Escape 清空与 textarea 提交快捷键、`Group` 与 `Clear` | `base.Input` 没有值模型与这些部件；`data-slot` 与状态经 `core.Input` 的 `PartStates` 输出在输入框自身（nsgo-dev/nsgo#2992），`input.Group` 另以 `input-group` 输出同样的状态 |
| `label` | 无（`core.View.LabelFor`） | `data-slot`、字段状态、为 Agent 提供控件名（`primitive.ProvideLabel`） | `core` 的 `LabelFor` 已负责按下时聚焦、勾选或按下控件，并随控件禁用；没有从 `Ref` 读出无障碍名的接口 |

`nsgoui.Button` 把 `button.Root` 的视图交给 `ui.Button` 渲染出的 `base.Button`（`As`），`nsgoui.Input` 把 `input.Root` 的 `core.Input` 交给 `ui.Input` 渲染。Go API 没有破坏；行为上的变化是：按钮按下的 `Source` 是实际设备（原为 `user`），Agent 按下忙碌中的按钮会返回 pending 错误，只读输入框的 Agent 状态是 `readOnly`（原为 `readonly`），对它写值返回只读错误（原把它当作禁用）。

选择与范围控件（checkbox、switch、slider、rating）是新做的无头包，根包的 `nsgoui.Checkbox`、`nsgoui.Switch`、`nsgoui.Slider` 改为建在前三个之上：

| 组件 | 渲染的 base 组件 | 仍由 nsgo-ui 实现 | 原因 |
| --- | --- | --- | --- |
| `checkbox` | `Root` 是 `base.Checkbox`（按压、角色、勾选与半选的无障碍状态；`OnChangeEvent` 带来按压设备；`NoIndicator`） | `Indicator`、`Group` 与父级全选、Enter 不切换、`form` | `base` 的指示框固定是根部件的第一个子视图且一直挂载；nsgo-ui 的 `Indicator` 可以放在 Root 里任意位置，勾选时才挂载并带动作阶段，所以用 `NoIndicator` 留给应用自己画；`base` 没有复选框组 |
| `switch`（包名 `switchctl`） | `Root` 是 `base.Switch`（`OnChangeEvent` 带来按压设备；`NoTrack`） | `Thumb`、`form` | `base` 的拇指固定在轨道里；nsgo-ui 的 `Thumb` 可以放在 Root 里任意位置，所以用 `NoTrack` 留给应用自己画 |
| `slider` | `Root` 是 `base.Slider`：`Control` 是它的 track，`Track` 是 indicator，`Indicator` 是 range，每个 `Thumb` 是 `Thumbs` 里的一项，部件经各自的 `Ref` 与 `Hooks` 输出样式约定；多个滑块、`MinStepsBetweenThumbs`、`LargeStep`、按键、按下轨道、拖动、纵向与 RTL 都用 `base` 的 | 值的状态与 `Reason`（拇指的 `OnKeyDown` 记下按键，变更报告 `stepKey`，其余报告 `drag`）、`OnValueCommit`（`OnChangeEnd` 时提交一次）、`dragging` 状态、松手后焦点移到被拖动的滑块、`Value` 部件、`Format`、位置变量、`form` 与 Agent | `base.Slider` 不报告变更的原因（按下轨道与拖动分不出来，原 `trackPress` 并入 `drag`），部件不接受 `TestID`，拇指共用一套 `Style`（各自的 `Class` 经 `Hooks.ClassFunc` 传入），部件的结构固定，所以 `Control`、`Track`、`Indicator`、`Thumb` 必须依次直接嵌套，Root 的其余子视图排在 `Control` 之后 |
| `rating` | 无 | 全部：星级 radio 组（`behavior.RovingFocus` 的 `Move`）、半星、悬停预览（`behavior.Preview`）、只读图片角色、`rating-fill` | `base.Rating`（nsgo-dev/nsgo#3015）有半星、悬停预览、可取消与只读图片，但它是一个可调节元素，星星由 `base` 生成，没有各自的 `Ref`、`Hooks` 与 `TestID`；nsgo-ui 的 rating 是由应用放置的 `Item` 组成的 radio 组，每颗星输出 `data-slot` 与状态，换用会改变角色与部件，暂不迁移 |

`nsgoui.Checkbox` 与 `nsgoui.Switch` 把各自 `Root` 的视图交给 `ui.Checkbox` / `ui.Switch` 渲染出的 `base.Checkbox` / `base.Switch`（`As`，按压经 `OnChangeEvent`；`ui.SwitchSystem` 在有系统开关的平台渲染 `core.SystemSwitch`），`nsgoui.Slider` 把 `slider.Root` 的 `Bound` 状态交给 `ui.Slider` 渲染出的 `base.Slider`，拖动的 `OnChangeEnd` 提交一次。Go API 没有破坏；行为上的变化是：按下的 `Source` 是实际设备（原为 `user`）；应用不保存的受控变更不再发出 Agent 变更事件；复选框按 Enter 不再切换；范围滑块（`High`）的 Agent 状态 `value` 是两个值的列表，`setValue` 需要两个值，单值滑块的 `increment` / `decrement` 不变；滑块不再只认 `ReasonDrag`，键盘与拖动之外的变更带各自的原因（拖动仍是 `drag`），拖动结束才提交一次。

### 组件调研

路径：**wrap** 渲染 `base` 组件再加 nsgo-ui 的层；**compose** 由几个 `base` 组件组合；**upstream** 能力或组件应当进入 `base`，向 NSGo 提出，合入前保留 nsgo-ui 的实现；**core（暂留）** 继续直接建在 `core` 上，并写明理由。下表“nsgo-ui 增加”一栏不重复每个组件都有的部分（部件拆分、Agent 注册、来源与 `Reason`、受控与非受控、样式约定）。

| 包 | 对应 base | base 已覆盖 | nsgo-ui 增加 | base 缺少 | 路径 |
| --- | --- | --- | --- | --- | --- |
| 根包 `nsgoui` | `Button`、`Input`、`Switch`、`Checkbox`、`Select`、`Slider`（经 `nsgo/ui`） | 控件本身的行为与外观 | `field` 的标签与状态、`form` 参与、Agent 语义 | 无 | wrap（已是） |
| `button` | `Button` | 按下、焦点、`Busy` 与无障碍角色 | 异步动作、表单提交与重置、禁用时可聚焦 | 无 | wrap（已迁移；`nsgoui.Button` 建在其上） |
| `input`、`textarea` | `Input`（`core.Input`） | 原生输入、多行随内容增高、输入法 | 值的模型、`Group` 与 `Clear`、Escape 清空、取消后恢复光标、提交快捷键 | 无（`ClassFunc`、`PartStates`、`OnKeyDown` 已由 nsgo-dev/nsgo#2992 补上） | wrap（已迁移；`nsgoui.Input` 建在 input 上） |
| `label` | 无（`core.View.LabelFor`） | 按下转交控件、随控件禁用 | 样式约定、字段状态、Agent 名 | 无 | core（`LabelFor` 已足够） |
| `tabs` | `Tabs`、`Tab` | 标签列表角色、单一 Tab 停靠点、方向键、指示器跟随 | Panel、Reveals、Lazy 面板保留草稿、移除选中项时选邻项、指示器悬停与方向 | 方向、手动激活、禁用项可聚焦、激活 Reason | wrap（原型）+ upstream |
| `dialog` | `Dialog` | 模态层、Backdrop、Escape 与 Backdrop 关闭、动效阶段 | 多 Trigger 与 payload、Controller 返回值、异步 Close、`InitialFocus` / `FinalFocus`、嵌套 | 见上表 | wrap（原型：按钮）+ upstream |
| `alertdialog` | `Dialog`（`Role: core.RoleAlertDialog`）；`AlertDialog` 是系统原生弹窗 | 同 dialog | `Action` / `Cancel`、`Confirmer` 队列、默认聚焦最不危险的选项 | 同 dialog | wrap（随 dialog）+ upstream |
| `drawer` | `Sheet` | 边缘面板、Backdrop、滑入滑出、下滑关闭 | 拖动跟手与 `swiping` / `dragging`、嵌套、拖入预览、Handle | 同 dialog 的保持挂载与 `Ref`；拖动进度变量、从窗口边缘拖入 | wrap + upstream |
| `popover` | `Popover` | 触发、定位（`Placement` / `Align` / `Offset`）、外部按压与 Escape 关闭、动效阶段 | `OpenOnHover`、Arrow、payload、模态选项、锚点隐藏时关闭、`side` / `align` 状态与定位变量 | 保持挂载、面板 `Ref`、箭头与定位结果的状态、悬停打开 | wrap + upstream |
| `menu` | `Menu`、`MenuItem`、`Submenu`、`ContextMenu`、`MenuSeparator` | 触发、项的选中与 `Checked`、子菜单、上下文菜单、sheet 呈现、菜单按键 | 单选组、按数据声明的项、typeahead、悬停聚焦、Agent 的菜单动作 | 单选组、关闭原因 | wrap + upstream |
| `menubar` | `Toolbar` 中的 `Menu`（工具栏内菜单互相切换） | 单一停靠点、打开时悬停切换菜单 | 记住上次的触发器、菜单栏角色 | 菜单栏角色与左右键在菜单间切换 | compose（`Toolbar` + `Menu`）+ upstream |
| `tooltip` | `Tooltip` | 悬停延迟、键盘焦点立即显示、Escape | 共享延迟组、点按打开、多 Trigger 共用、指针可移入 | 共享延迟组、指针移入内容 | wrap + upstream |
| `hovercard` | `HoverCard` | 打开与关闭延迟、键盘焦点、触屏按压 | 多 Trigger 与 payload、Agent 描述 | 多 Trigger | wrap |
| `toast` | `base/toast`（`Toast`、`Manager`） | 队列、优先级、按 id 合并、超时与按条暂停、多方向滑动 | 区域角色、异步动作、堆叠变量、可读的滑动位移 | 见上文 | wrap（已迁移：`Toast` 与按钮）+ upstream |
| `listbox` | `List` / `Selection` | 虚拟化、光标式选择与按键、typeahead | 真实焦点、禁用与分组、方向、循环、取消选择、`form` | 见上表 | compose（原型：`List`）+ upstream |
| `combobox` | `Combobox` | 输入过滤、弹出列表、单选与多选 | 异步选项、自定义过滤、芯片、`form` | 项的部件化、异步加载状态 | wrap + upstream |
| `select` | `Select`（`Parts`）及 `SelectTrigger`、`SelectValue`、`SelectClear`、`SelectContent`、`SelectSearch`、`SelectList`、`SelectOption`、`SelectGroupLabel`、`SelectSeparator`、`SelectEmpty`、`SelectStatus`、`SelectAll` | 弹层与 sheet、选中项对齐触发器、关闭时 typeahead、按下拖动松开选择、单选与多选、全选、搜索过滤与匹配范围、虚拟化的行、异步项的状态与 `OnLoadMore`、`ValueTitle`、定位结果 | 按 K 的项模型、`ReadOnly`、`MaxLabels`、`Label`、`ValueIcon`、`Arrow`、`Group` 与 `GroupLabel` 部件、`form`、Controller、Agent | 无 | wrap（已迁移；`nsgoui.Select` 建在其上） |
| `autocomplete` | `Combobox`（`Autocomplete`、`Parts`）及 `ComboboxInput`、`ComboboxTrigger`、`ComboboxClear` 与上一行的弹层部件 | 自由文本、过滤方式与 `Match`、`InlineComplete`、`SubmitOnSelect`、`OpenOnFocus`、异步项、结果数量播报 | `EmptyItems`、`ReadOnly`、`Label`、`Arrow`、`form`、Controller、Agent | 无（打字打开列表与受控 `Query` 下的内联补全已由 nsgo-dev/nsgo#3066 修好） | wrap（已迁移） |
| `command` | `Command` | 搜索、过滤、虚拟化、高亮、分组 | 页面（Pages）、快捷键、异步动作 | 页面栈 | wrap + upstream |
| `tree` | `Tree` | 虚拟化、展开与选择、按键 | 复选、延迟加载子项、拖动重排与嵌套 | 复选、延迟加载、重排 | wrap + upstream |
| `triggermenu` | `SuggestList`（随 `core.Suggest`） | 光标处的建议列表与按键 | 触发字符、多种触发、异步建议 | 触发字符的配置 | wrap + upstream |
| `accordion` | `Accordion`、`AccordionItem`、`AccordionHeader`、`AccordionTrigger`、`AccordionPanel` | 单开或多开、单开不可收起、触发器间的方向键、按压来源、退出阶段与内容尺寸 | `OnOpenChange` 逐项可取消、`OnOpenChangeComplete`、面板尺寸变量、Controller | 禁用的触发器保持可聚焦 | wrap（已迁移）+ upstream |
| `collapsible` | `Collapsible`、`CollapsibleTrigger`、`CollapsiblePanel` | 展开收起、Trigger 与 Panel 部件、保持挂载、退出阶段与内容尺寸 | 动画完成回调、面板尺寸变量 | 禁用的触发器保持可聚焦 | wrap（已迁移） |
| `radiogroup` | `RadioGroup`、`Radio` | 单一停靠点、方向键选中 | `form`、只读、Indicator 动效 | 只读、方向 | wrap + upstream |
| `checkbox` | `Checkbox` | 按压、勾选与半选、角色与无障碍状态、指示框的 `Hooks` 与 `Ref`、`NoIndicator` | `Indicator` 部件、`CheckboxGroup` 与父级全选、Enter 不切换、`form` | 复选框组 | wrap（已迁移；`nsgoui.Checkbox` 建在其上） |
| `switch` | `Switch` | 按压与 `OnChangeEvent`、开关状态、角色、部件的 `Hooks` 与 `Ref`、`NoTrack` | `Thumb` 部件、`form` | 无 | wrap（已迁移；`nsgoui.Switch` 建在其上） |
| `slider` | `Slider` | 任意个滑块与最小间距、`LargeStep`、拖动中跟随受控值、按键、对数刻度、部件的 `Hooks` 与 `Ref` | `Value` 部件、`Format`、位置变量、`Reason` 与提交、`form` | 变更原因、部件的 `TestID`、各拇指自己的样式 | wrap（已迁移；`nsgoui.Slider` 渲染 `base.Slider`）+ upstream |
| `rating` | `Rating`（一个可调节元素） | 半星、悬停预览、可取消、只读图片、每颗星的填充 | 由应用放置的星级 radio 组（`Item`）、各星的样式约定、`OnHoverChange`、`form` | radio 组的形态、每颗星的 `Ref` 与 `Hooks` | core（暂留，见上表） |
| `toggle` | `Toggle`、`ToggleGroup` | 按下状态、组内单一停靠点 | 组的值（单选或多选）、`form` | 组的值 | wrap |
| `segmented` | `ToggleGroup`（单选） | 单一停靠点 | 必选、指示器与方向 | 必选单选与指示器 | compose（`ToggleGroup` + 指示器）+ upstream |
| `toolbar` | `Toolbar`、`ToolbarGroup`、`ToolbarSeparator` | 单一停靠点、记住上次项、轴向 | 项的 Agent 动作 | 无 | wrap |
| `progress` | `Progress`、`ProgressTrack`、`ProgressIndicator` | 轨道、指示器、不确定状态、无障碍范围 | Label、Value 文本、`progress-value` | — | wrap（已迁移） |
| `meter` | 无（`Progress` 的外形可复用） | — | 度量范围与分档 | 度量角色 | compose（已迁移：`Progress` 及其部件） |
| `pagination` | `Pagination`、`PaginationControl` | 页码区间、省略号、上一页与下一页、首页与末页 | 当前页两侧页数、Controller | 当前页两侧的页数 | wrap（已迁移：根部件与按钮）+ upstream |
| `avatar` | `Avatar`、`AvatarImage`、`AvatarFallback`、`AvatarGroup` | 图片加载、回退、延迟显示、保留旧图 | 加载状态回调与 Agent 描述 | — | wrap（已迁移） |
| `carousel` | `Carousel` 及其部件、`CarouselState` | 吸附滚动、循环、每页张数、对齐、自由拖动、自动播放 | 带原因且可取消的翻页、偏移与进度、按尺寸分页、可控的播放状态 | 见上表 | wrap（已迁移）+ upstream |
| `numberinput` | `NumberInput` | 解析、步进、范围、拖动调值（`Scrub`）、按住连发 | `form`、本地化格式（`value/number`） | 递增与递减按钮的部件化 | wrap |
| `otpinput` | `OtpInput` | 单个原生输入、自动填充、分组 | `form`、遮罩切换 | 无 | wrap |
| `passwordinput` | `Input` | 原生安全输入 | 显示切换、大写锁定提示、强度 | 显示切换与大写锁定 | compose（`Input` + `Toggle`）+ upstream |
| `tokeninput` | 无（`ui.TagInput` 只在 `ui`） | — | 令牌编辑、粘贴拆分、建议 | 整个组件 | upstream（提议把 `TagInput` 下沉到 `base`；`base` 有了 `TagInput` 之后再迁移，此前只补样式约定） |
| `fileinput` | 无 | — | 系统选择器、拖放、粘贴、校验、列表 | 整个组件 | core（暂留）：依赖平台文件 API，先在 nsgo-ui 稳定形态 |
| `colorpicker` | `ColorPicker` 及 `ColorArea`、`ColorSlider`、`ColorField`、`ColorSwatch`、`ColorEyeDropper` 等 | 颜色模型、各部件、吸管 | `value/color` 的色域与格式、Agent | 色域映射等由 `value/color` 提供的能力 | wrap + upstream |
| `calendar` | `Calendar`（`Parts` 下由应用放置 `CalendarControl`、`CalendarHeading`、`CalendarGrid`、`CalendarHeaderCell`、`CalendarCell`） | 单日、多选与区间、可取消选择、只读、受控月份与 `PageBy`、`Min` / `Max`、不可选与禁用之分、区间天数与跨越不可选日、`FitWeeks` / `HideOutsideDays`、`Today` / `TimeZone`、键盘按天按周按月按年、单一停靠点、区间预览与 Escape 取消、翻月播报、变更原因 | 值为 ISO 日期并可取消的变更（`Reason` 与来源）、`Locale` 指定的月份、星期与日期标签、`WeekdayFormat`、各部件的 slot 与 `selected` / `disabled` 状态、`MonthSelect` / `YearSelect`（`base.Select`）、`form`、Controller、Agent | 区间第一次选择不对外报告（Agent 与 Controller 一次给出起止）；`Today` 在挂载时读取；行没有单独的部件 | wrap（已迁移） |
| `dateinput`、`timeinput` | `DateField`、`TimeField`、`TimeFieldSegments`、`TimeFieldSegment`（`Parts`） | 按 locale 排列的年月日与时分秒、上下午段，每段一个 spinbutton 与 Tab 停靠点，数字输入跳段、方向键步进回绕、Page 大步、Home / End、Backspace 退回、A / P、整段粘贴、`Min` / `Max` / `Unavailable` 的 invalid、只有时的粒度，触屏上的原生输入框 | 值的状态与可取消的变更（`Reason` 与来源）、未填完与越界的 `badInput` / `rangeUnderflow` / `rangeOverflow` 校验、`form`、Controller、Agent、各部件的 slot 与状态 | 段序与字样只随应用的 locale（不能按组件指定 `Locale`），12 / 24 小时制只分两种；变更不带原因，由 nsgo-ui 包装段的按键与无障碍动作推出 | wrap（已迁移） |
| `datepicker` | `DatePicker`（`Parts`）与 `DatePickerInput`、`DatePickerTrigger`、`DatePickerClear`、`DatePickerContent`、`DatePickerPreset`，内容里的 `Calendar` | 文本输入（Enter 或失焦时解析 ISO、本地数字、月份名与两位年份，无效时保留原值并标为 invalid）、区间两个输入框、Alt+Down 打开、`KeepOpen`、弹层或 sheet、预设与清除、`OnRangeStart`、日历选择选择器的值 | 值与打开状态的可取消变更（`Reason` 与来源）、键入日期的 `Min` / `Max` / `Unavailable`、`Dismissible` 与区间未完成时不可关闭、`Hint`、内容的对话框角色与打开时聚焦、`form`、Controller、Agent、各部件的 slot 与状态 | 输入框不读无分隔符的纯数字（nsgo-ui 先用 `value/date.ParseDate` 改写）；Escape 放弃区间开始时不报告（nsgo-ui 从日格状态推出）；弹层没有角色、名称与部件钩子（nsgo-ui 在 `Content` 里放一个对话框视图）；变更不带原因 | wrap（已迁移） |
| `imagecropper` | 无 | — | 裁剪、缩放、旋转、翻转与输出 | 整个组件 | core（暂留）：依赖 `value/image` 的裁剪数学，`base` 没有对应组件 |
| `resizable` | `ResizablePanelGroup`、`ResizablePanel`、`ResizableHandle` | 面板尺寸、百分比、折叠、持久化、占空间的手柄 | 带原因且可取消的布局变更、键盘调整、Escape 退回 | 见上表 | wrap（已迁移）+ upstream |
| `scrollarea` | `Scrollbar`、`ScrollbarThumb` | 拇指、拖动、按页滚动的轨道、Escape 取消、显隐、强制挂载 | 视口与角落部件、滚动到底、溢出状态 | 滚动区域本身 | compose（已迁移：`Scrollbar`、`Thumb`、`ScrollToEnd`） |
| `separator` | 无 | — | 分隔角色与方向 | 无（太小，不值得进 `base`） | core（暂留）：只是一个带角色的视图 |
| `navigationmenu` | 无 | — | 披露式导航、共享视口与动效 | 整个组件 | upstream |
| `timeline` | 无 | — | 有序条目与标记 | 整个组件 | core（暂留）：纯布局与语义，没有行为可复用 |
| `waterfall` | `Table`（`Mode: TableTreeGrid`）、`TableHeader`、`TableBody`、`TableRow`、`TableHead`、`TableRowHeader`、`TableCell` | treegrid 与 rowheader 角色、单一停靠点、方向键、Home / End、Mod+Home / End、展开折叠与回到父行、行的层级、选中、行序号与行数、虚拟化行的 reveal、备用单元 | 树形数据（`behavior.TreeCollection`）、带 `Reason` 的选中与展开、Page Up / Down 与 typeahead、行虚拟化（`behavior.Virtualizer`）、`Range` 缩放平移（`behavior.Viewport`）、时间轴与刻度、条形位置变量、`Format` / `GetBarLabel` | Page Up / Down、typeahead、按序号聚焦行或单元格的 API；部件不接收 `Label` | wrap（已迁移）+ upstream |
| `field` | 无（`ui.FormRow` / `FormField` 只在 `ui`） | — | 标签、描述、错误、必填与无效状态 | 字段语义 | core（暂留）：是 nsgo-ui 的表单层 |
| `form` | 无 | — | 提交、重置、校验 | — | core（暂留）：是 nsgo-ui 的表单层 |
| `preferences` | 无 | — | 持久化偏好与配色方案 | — | core（暂留）：是 nsgo-ui 的状态层 |
| `primitive`、`agent`、`contract` | — | — | nsgo-ui 自己的内核、Agent 运行时与契约测试 | — | 不迁移 |
| `value/*` | — | — | 纯函数值工具 | — | 不迁移 |

`calendar` 的现状：`Root` 渲染 `base.Calendar`（`Parts: true`），`Previous` / `Next` 是 `base.CalendarControl`，`Heading` 是 `base.CalendarHeading`，`Grid` 是 `base.CalendarGrid`，`Weekday` 与 `Day` 是它的 `CalendarHeaderCell` 与 `CalendarCell`；选择、按键、焦点、预览、翻月与播报都由 `base` 完成。nsgo-ui 保存值与月份（`primitive.State`），把它们作为受控的 `Value` / `Dates` / `Month` 交给 `base`，`base` 报告的变更经 `OnValueChange` 与 `OnMonthChange` 映射成 `Reason`（键盘变更带上键盘来源）；被取消的变更会让 `base` 重新显示当前值。`base.CalendarGrid` 自己排出星期行与 6 周的行，格子只创建一次、翻月时换显示的日期，所以 `Grid` 以 `Weekday` / `Day` 工厂与 `Row` 的类名样式取代原来的 `Weekdays` / `Weeks` 部件，`Day` 通过 `StateOf(cx)` 读出它当前显示的日期与状态。`base` 的标签用应用语言，nsgo-ui 用 `Locale`（默认 `i18n.Language(cx)`）经 `value/date` 覆盖月份、星期与日期的名字，翻月播报仍是 `base` 的。区间的第一次选择保存在 `base` 内部，Agent 的 `select` 与 `Controller.Select` 因此一次给出区间的起止。

`dateinput`、`timeinput` 与 `datepicker` 的现状：nsgo-dev/nsgo#3018 给 `base` 补上了 Issue 要的能力，三个包都渲染 `base` 的组件及其部件。`dateinput.Root` / `timeinput.Root` 是 `base.DateField` / `base.TimeField`（`Parts: true`），`Segments` 是 `base.TimeFieldSegments`，`Segment` 是 `base.TimeFieldSegment`；分段、按键、spinbutton 与触屏输入都是 `base` 的。`base` 的 `OnChange` 不带原因，`internal/segment` 包装每段的 `OnKeyDown` 与无障碍动作，在 `base` 处理之前记下原因（数字、Backspace、A / P 为 `inputChange`，方向键、Page、Home / End 为 `stepKey`，Mod+V 为稍后到达的 `paste`，无障碍为 `incrementPress` / `decrementPress`），只读时丢掉会编辑的按键；被取消的变更让 `base` 重新显示当前值。段序与字样随应用的 locale，所以两个包没有 `Locale` 字段。`datepicker.Root` 是 `base.DatePicker`（`Parts: true`，值与打开状态受控），`Input`、`Trigger`、`Clear`、`Content`、`Preset` 依次是 `base` 的 `DatePickerInput`、`DatePickerTrigger`、`DatePickerClear`、`DatePickerContent`、`DatePickerPreset`；放进 `Content` 的 `calendar.Root` 渲染的 `base.Calendar` 不带 `Value`，由 `base` 让它选择选择器的值，区间开始经 `OnRangeStart` 报告；`internal/datelink` 只把选择器的值、边界与 Agent 的选择交给 calendar，并把 Escape 放弃区间开始（`base` 不报告）告诉选择器。`base` 的弹层是没有角色和名称的 `core.Overlay`，所以 `Content` 在其中放一个带 `RoleDialog`、slot 与状态的视图，打开时聚焦它；`Presentation`、`Placement`、`Align`、`Offset` 因此在 `Root` 上。`base` 的输入框不读无分隔符的纯数字，nsgo-ui 在交给它之前用 `value/date.ParseDate` 改写成 `DateFormat` 的文本。

`waterfall` 的现状：nsgo-dev/nsgo#3059 给 `base.Table` 加上了交互模式，`Root` 渲染 `base.Table{Mode: TableTreeGrid}`（`RowCount`、`RowLevel`、`RevealRow` 来自虚拟化的行），`HeaderRow` 是 `base.TableHeader` 里的 `base.TableRow`，`ColumnHeader` 是 `base.TableHead`，行放在 `base.TableBody` 里的虚拟化列表中，`Row` 是带 `Index`、`Level`、`SetPosition`、`Expanded`、`Selected`、`Disabled`、`OnPress` 的 `base.TableRow`，`RowHeader` 是 `base.TableRowHeader`，`Cell` 是 `base.TableCell`；单一停靠点、方向键、Home / End、Mod+Home / End、展开折叠与回到父行、treegrid 与 rowheader 角色、行序号与行数、移出列表的备用行都是 `base` 的。`base` 的按键展开折叠经 `OnExpandedChange` 以 `ReasonKeyboard` 报告，按压选中以 `ReasonItemPress` 报告（`primitive.TrackInput` 记下设备），Enter 与 Space 由部件的 `OnKeyDown` 先接住以 `ReasonKeyboard` 选中。`base.Table` 没有 Page Up / Down、typeahead，也不能按序号把焦点移到某行或某格，nsgo-ui 在部件的 `OnKeyDown` 里处理这些键，聚焦时让目标视图在焦点落下前暂时可聚焦，未渲染的行先滚到再聚焦；`base` 的表格部件不接收 `Label`，行名由 `primitive.Adopt` 加上。`base.Tree` 是 tree 角色、光标式的列表，不能放单元格，所以树形数据用 `behavior.TreeCollection`。`behavior.GridFocus` 同样借 `Scope.Spare` 忽略 `core.List` 备用单元里的格子。

`select` 与 `autocomplete` 的现状：nsgo-dev/nsgo#3043 给 `base.Select` 与 `base.Combobox` 加上了由应用放置的部件、多选、按下拖动松开、变更原因与设备、异步项和自动补全，两个包都渲染 `base` 的组件及其部件；弹层内的部件（`Content`、`List`、`Item`、`ItemText`、`ItemIcon`、`ItemIndicator`、`Group`、`GroupLabel`、`Separator`、`Empty`、`Status`、`Arrow`）由 `internal/popuplist` 共用，slot 按组件名输出。`selectctl.Root` 是 `base.Select`（`Parts: true`，值与打开状态受控），`Trigger`、`Value`、`Clear`、`Content`、`Input`、`List`、`Item`、`Group`、`Separator`、`Empty`、`Status`、`SelectAll` 依次是 `base` 的 `SelectTrigger`、`SelectValue`（`MaxLabels` 时为 nsgo-ui 自己的文本）、`SelectClear`、`SelectContent`、`SelectSearch`、`SelectList`、`SelectOption`、`SelectGroupLabel`、`SelectSeparator`、`SelectEmpty`、`SelectStatus`、`SelectAll`；`base` 的项以字符串为值，nsgo-ui 用 `Format` 给每个 K 取名再映射回来。`base` 报告的 `SelectChange` 映射成 `Reason`（行按压 `itemPress`、Return `keyboard`、关闭时的字母 `typeahead`、`clearPress`、`selectAll`），来源取自按压事件，按下触发器拖到行上松开记为鼠标。`autocomplete.Root` 是 `base.Combobox{Autocomplete: true, Parts: true}`，文本作为受控的 `Query` 交给 `base`；`base` 的 `OnQueryChange` 不带原因，`Input` 与 `Item` 包装各自的处理函数记下原因（输入与 End / Right 接受补全为 `inputChange`，按下一项为 `itemPress`），其余的非空文本是 Return 选中（`select`），空文本是 `Clear`。`Content` 的 slot 与状态在放进 `base.SelectContent` 的视图上，`side`、`align` 与 `anchor-*`、`available-*`、`transform-origin-*` 来自 `OnPosition`，`Arrow` 按定位结果对准触发器中心。

`nsgoui.Select[T]` 是 `selectctl.Root`，经 `As` 把配置好状态的 `base.Select` 交给 `ui.Select` 渲染出的 `base.Select`（保留 `ui` 的外观、行与 `Presentation`）。Go API 没有破坏；行为上的变化是：关闭的选择框上输入字母按 typeahead 选中，桌面上按下触发器拖到某项再松开即选中；变更的 `Reason` 是 `itemPress`、`keyboard`、`typeahead` 或 `clearPress`（原来都是 `itemPress`），`Source` 是实际设备；Agent 多了 `toggle`、`open`、`close`、`setOpen` 动作与 `open`、`multiple` 状态，`clear` 总是存在，没有 `OnClear` 时报告已取消；Agent 的 `value` 只在值是某个选项时给出名字（原为任意值的 `fmt.Sprint`），应用不保存的受控变更不再发出 Agent 变更事件；在 `form` 里提交的是 `fmt.Sprint` 写出的值（原为 T 本身）。

### behavior 对照

`base` 内部已实现但没有导出的交互原语，应当提给上游导出，nsgo-ui 改用导出的版本，而不是两边各维护一份：

| behavior | base 中的实现 | 路径 |
| --- | --- | --- |
| `roving.go`（`RovingFocus`） | `base/roving.go` 的 `rovingGroup`（Tabs、RadioGroup、Toolbar、ToggleGroup 共用） | upstream：导出，并支持轴向、手动激活、禁用项可聚焦与激活原因 |
| `number.go`、`repeat.go` | `base/numeric.go`（Slider、NumberInput 共用的步进、解析与按住连发） | upstream：导出 |
| `popup.go`、`dismiss.go`、`presence.go` | `base/popup.go` 的 `popup`、`popupMotion`、`focusBack` | upstream：导出开关状态、关闭原因与嵌套关闭栈 |
| `listbox.go`、`typeahead.go` | `base/list.go` 的 `listKeys`、`typedPrefix`；`base/menukeys.go` | upstream：导出列表与菜单按键、typeahead |
| `selection.go` | `base.Selection`（已导出） | wrap：nsgo-ui 的选择存进 `base.Selection`，保留受控、Reason 与 `form` |
| `dragdrop.go`、`drag.go`、`dragpreview.go`、`transfer.go` | `base/dragdrop`（已导出） | wrap |
| `hoverintent.go` | `Tooltip`、`HoverCard` 的延迟（未导出） | upstream：导出 |
| `resize.go` | `base.ResizeHandle`（已导出） | wrap |
| `virtualizer.go` | `base.List`、`core.List` | compose（listbox 原型已用 `base.List`）+ upstream：保持焦点行挂载、转发可见行 |
| `treedata.go`、`treereorder.go` | `base.Tree` 内部的扁平化 | upstream |
| `pagerange.go` | `base.Pagination` 内部 | upstream |
| `panel.go`、`disclosure.go` | `Collapsible`、`Accordion` 的 `Reveal` 动画 | upstream：导出面板尺寸 |
| `filter.go` | `base.FilterCommands`（已导出） | wrap |
| `swipe.go` | `Sheet`、`base/toast` 的滑动关闭 | upstream |
| `placement.go` | `core.Overlay` 的定位与 `Popover.OnPosition` | wrap：改读 `OnPosition` |
| `grid.go`、`cellrange.go` | `base/datatable` | upstream |
| `announce.go`、`area.go`、`asyncoptions.go`、`autoscroll.go`、`connect.go`、`gesture.go`、`history.go`、`hold.go`、`inlineedit.go`、`keepfocus.go`、`lasso.go`、`manipulate.go`、`move.go`、`moveitems.go`、`platform.go`、`preview.go`、`reason.go`、`recovery.go`、`reorder.go`、`safearea.go`、`scrollpicker.go`、`settle.go`、`shortcut.go`、`sortable.go`、`spans.go`、`spatial.go`、`sticktobottom.go`、`swipeactions.go`、`undo.go`、`viewport.go` | 无对应 | core（暂留）：`base` 没有这些原语；其中 `reason.go` 是 nsgo-ui 的变更模型，`base.Reason` 只覆盖弹层，两者在包 base 的组件时互相映射 |

## 核心数据与状态流

1. **作用域所有权**：每个行为实例、部件绑定与 `agent` 注册记录均依附于传入的 `*core.Scope`，在节点卸载时通过 `cx.Cleanup` 自动清理，避免跨树污染与泄漏。
2. **受控与非受控统一**：组件状态支持传入默认值（内部 `core.Signal` 持有）或外部 getter + 回调；所有状态变化携带共享词表中的原因与来源（键盘、鼠标、触摸、触控笔、辅助技术、Agent 或应用代码），交互结束时再报告一次提交值。
3. **语义与安全闭环**：
   - 组件通过 `agent.Register` 暴露只读状态、选项列表、可执行动作与 `Reveals` 展开能力。
   - `agent.Section` 沿 Scope 向下累加分区路径，支持 `"Section > Label"` 消歧定位。
   - `agent.Secret` 自动从 `Snapshot` 与 `Observe` 中移除值（只写不可读）；`agent.Hidden` 彻底屏蔽子树；`agent.Confirm` 内的每个动作都要 `Options.Allow` 放行，没有 `Allow` 时返回 `needs_confirmation`。
4. **文档序与可见性**：焦点组与语义快照均通过 `core.Ref.Before` 按实际渲染树顺序排序，通过 `Ref.Bounds()` 或显式 `Visible` 判定可见性。

## 开发与验证

```sh
go tool nsgo check
go tool nsgo test ./...
go tool nsgo dev examples/playground
```
