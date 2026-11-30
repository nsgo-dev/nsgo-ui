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
        Value["value/number、value/text (纯函数值工具)"]
        Agent["agent (进程内语义 Bridge、安全边界、MCP)"]
        Contract["contract (WAI-ARIA / RTL / Agent 契约测试)"]
    end

    subgraph NSGo["NSGo 公开 API"]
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
| 交互行为原语 | `behavior/` | 单一职责的交互控制器（焦点漫游（四向或单轴、记住上次聚焦项、`Preferred` / `Claims` 决定初始停靠点、禁用项可聚焦而启用项优先、可替换的 `Move` 与 `Check`）、按屏幕位置移动 `SpatialMove` 与 `NearestInDirection`、重建视图时保持焦点 `KeepFocus`、分礼貌与紧急两档的播报 `Announce`、焦点恢复、前缀输入定位、弹层状态与关闭、二维网格（`PageSize` 翻页、Mod+Home/End 到角落、`Rows` / `Cols` 与 `Reveal` 支持虚拟化、`OnMove` 带 Shift 供范围选择）、输入历史、单/多选、折叠披露、快捷键，以及数值范围与格式化、按住连发、悬停意图与互斥分组、查询过滤和分页页码、拖拽排序 `DragDrop`、直接操作 `Move` 与滑动 `Swipe`（平台不给速度时用 `VelocityTracker` 估算、手指停住超过 40 ms 松开视为静止，事件带 `ProjectDistance` 算出的落点 `Projected`），动效 `Presence`（进入与退出阶段 `MotionPhase`、完成回调、减弱动效时跳过阶段；`internal/overlay` 的弹层动画阶段也建在它上面）与 `Panel`（高宽尺寸信号：关闭为 0、展开中为实测值、展开后为 auto，`Settled` / `Exited`，带着内部焦点关闭时把焦点还给触发器；`collapsible` 与 `accordion` 的内容用它），纯函数的手势数学 `ProjectDistance`、`SolveSpring`、`RubberBand` 与 `SectorOf`，以及列表与树的构件：`Listbox[K]`（分组与分隔线、按包含 / 词首 / 模糊或自定义打分过滤且忽略大小写与重音、真焦点或把焦点留在输入框的虚焦点、`Loop`、前缀输入、翻页、`OnHighlight(key, index)` 与加载更多的 `OnEnd`；`ListRows` 是其纯函数过滤）、`Virtualizer`（建在 `core.List` 上：先估算再按实测修正行高、稳定 key、`Keep` 让滚走的行仍挂载（停靠项、高亮项）、带对齐的 `ScrollToIndex`、`OnEnd`；`Listbox.Visible` 接上后停靠项滚出视口时由视口内首个启用项接管 Tab）、`StickToBottom`（跟随新内容，上滚时暂停并计数 `Unseen`，上方插入时保持位置）、滚轮选择器 `ScrollPicker`（停下时选中居中的启用项，每项有 `Offset`）、行内编辑 `InlineEdit`（Enter / F2 / 双击开始，Enter、Tab、失焦保存，Escape 取消，`OnCommit` 可拒绝）与树数据（`TreeCollection`、`TreeFromPaths`、`VisibleTreeRows`、`TreeCheckedStates` / `ToggleTreeChecked` 的 leaf / trunk / branch / independent 策略）等）。另定义各组件共用的变更原因词表 `behavior.Reason`（`ReasonTriggerPress`、`ReasonItemPress`、`ReasonClosePress`、`ReasonOutsidePress`、`ReasonEscapeKey`、`ReasonFocusOut`、`ReasonListNavigation`、`ReasonStepKey`、`ReasonDrag`、`ReasonSwipe`、`ReasonBack`、`ReasonReset`、`ReasonRestore`、`ReasonImperative` 等，`NewReason` 注册组件自己的原因，`IsDismissal` 判断关闭类原因）。全部绑定 `*core.Scope` 生命周期，只依赖 `nsgo/core` 与下面的值工具；`NumberRange` / `NumberFormat` 与 `FoldText` / `MatchText` 建在值工具之上。 |
| 值工具 | `value/number`、`value/text` | 不绑定 Scope 的纯函数，只依赖 `nsgo/core` 与 `nsgo/i18n`。`number`：区间形状 `Range`（`Step`、`LargeStep`、`SmallStep`、吸附点 `Snap`，网格从有限的 `Min` 开始，按步长与 `Min` 的小数位舍入以免浮点漂移，`MaxOnGrid`），`StepFromKey` 把按键映射为 `Move`（方向键、Shift 大步、Alt 小步、Page、Home / End，`Arrows` 限定方向，RTL 镜像左右，输入法组字时不接管），`StepBy` / `StepValue`（离网格的值先落到前方网格点，步进停在途经的第一个吸附点），`ScrubTo`（吸附阈值含边界，`Ease` 让值在阈值内逐渐靠近吸附点，`Committed` 给出松手时提交的值），`Clamp`、`RoundTo`、`Wrap`、`DecimalsOf`，`FractionOf` / `ValueAt` 支持线性、`Log` 与自定义 `Scale`；`FormatNumber`、`FormatRange`、`FormatParts`、`ParseNumber`、`IsPartialNumber` 按语言书写与读取数字（数字字符、分组与小数分隔符、负号和百分号位置都从 `i18n.FormatNumber` / `FormatInteger` / `FormatPercent` 的输出推导并缓存，语言为空时是 ASCII、无分组的中性格式）。`text`：`Fold`（小写并去除变音符号），`Match`（逐词包含、逐词词首或模糊），`FuzzyScore`（0 到 1：完全相同、前缀、词首、包含、按序子序列依次递减，同档内短文本靠前），`MatchRanges`（返回原文的字节区间，折叠前后的偏移已换算）与 `MatchSegments`（按区间切成交替的匹配与未匹配分段用于高亮）。 |
| 组件组装内核 | `primitive/` | `State[T]`（受控/非受控，`OnChange(value, *Details)` 可 `Cancel`，`Details` 带 `behavior.Reason` 与 `agent.ChangeSource`；`OnCommit` 在交互结束时报告一次最终值且不可取消，`Begin` / `Commit` 把按住连发、拖动等期间的变更标为中间值；`Disabled` 与 `ReadOnly` 拦截人与 Agent 的变更，应用代码的调用照常通过）、`NewDetails` 的来源推导（`Part.Scope` / `TrackInput` 让部件的按压与按键在其输入设备下运行：按键为键盘，按住鼠标键按下为鼠标，未按鼠标键的指针视为触摸，既无指针按下也无按键的激活视为辅助技术；`KeyHandler` 包装 `cx.OnKeyWith`；`SourceOf`、`IsFocusFromKeyboard` 读取窗口最近的输入；未记录设备时按原因推断）、`Dispatch`（非状态的动作回调同样带可取消的 `Details`）、`Action`（运行稍后完成的 `AsyncAction`：处理函数拿到 `done(err)`，可在任意 goroutine 调用一次，`Go` 把函数放到独立 goroutine；完成前部件处于 pending，`Bind` 让它对辅助技术报 busy、忽略按压但仍可聚焦，约 1 秒后播报 `PendingAnnouncement`，默认 "Loading"，`NoPendingAnnouncement` 静音；失败进入 error 状态，带 `data-pending` / `data-error` 样式状态，下次按压清除；`State` 向 Agent 暴露 `pending` 与 `error`，`Agent` 返回 `agent.Pending`）、`Controller[API]` 与 `StateController[T]` / `OpenController`（组件经 `Controller` 字段把 API 交给外部代码，挂载前读为零值、写返回 `ErrNotMounted`，调用走变更回调与受控规则；弹层控制器支持 `Open(payload, func(OpenResult))`）、`Part.Bind` / `Part.BindInput`（把部件的 Ref、角色、标签、状态与事件合并进 `core.View` 或 `core.Input`，不覆盖调用方回调）、`Component`（`agent.Register` 自动注册，`Expose` / `ExposeAs` 暴露状态并经 `agent.EmitChange` 派发变更，无 Bridge 时为空操作）、`Choice`（字符串值 + 封闭选项 + `setValue` 动作）与 `ItemSet`（按树序收集条目部件作为选项）、`Component.Region` / `Contains`（标记面板区域：区域未显示时其中控件对 Agent 不可见，`OnReveal` 据此找到目标所在面板）`Orientation`（横向/纵向到 `behavior.Axis` 的映射）`FieldContext`（`ProvideField` / `FieldOf`，沿 Scope 向下传递表单字段的标签、描述、错误、名称、约束（`Constraints`）及无效/必填/禁用/只读状态，`New` 与根包包装控件自动应用；`Set` 标记字段组的上下文，只向下传递禁用与只读）以及 `FormContext`（`NewForm` / `ProvideForm` / `FormOf`：控件经 `RegisterState` 或 `RegisterValue` 以名称登记值，表单按树序收集 `FormValues`（多值控件每个值一项，禁用控件不提交），以 `State.Reset` 和 `ReasonReset` 重置（只读与禁用不拦截，值未变不上报），并按控件自身检查与字段约束给出 `Validity`（`valueMissing`、`typeMismatch`、`patternMismatch`、`tooShort`、`tooLong`、`rangeUnderflow`、`rangeOverflow`、`stepMismatch`、`customError`）；提交尝试之后字段才显示无效，提交失败时聚焦首个无效控件；`ImplicitSubmit` 供单行输入的 Enter 提交，`BindEnterSubmit` 在 Enter 提交后失焦的平台上把焦点交还给被拦下的首个无效控件），统一内置组件与自定义组件的编写形状。 |
| 语义运行时 | `agent/` | 基于 `core.NewKey` 在 Scope 树上挂载每图独立的 `Bridge`，提供 `Snapshot`、`Query`、`Act`、`ActAsync`、`Observe`、`Tools`、`CallTool` 与 `RegisterMCP`；提供 `Section`、`Confirm`、`Secret`、`Hidden` 声明式包装，自绘根视图的容器用 `ProvideSection` / `ProvideRegion` 推入分区与区域（`InRegion` 查询），`ProvideDescription` 为子树组件提供 Agent 可读的 `description`（如工具提示文本），以及变更来源：`ChangeSource` 分为 `SourceKeyboard`、`SourceMouse`、`SourceTouch`、`SourcePen`、`SourceVirtual`、`SourceAgent`、`SourceProgrammatic`（设备未知时为 `SourceUser`），`WithSource` 按窗口保存当前来源（无 Bridge 也生效），`KeepSource` 把来源带进定时器与 `cx.Post` 等延后工作；`Observe` 默认只报告提交后的值，`ObserveWith(ObserveOptions{Live: true})` 另报告交互中的中间值（`Change.Live`）；动作返回 `Pending` 表示稍后完成：`ActAsync` 等它完成再执行下一步并把失败报告为 `failed`，`Act` 在图 goroutine 上无法等待，遇到仍在运行的步骤以 `pending` 停止；`Act` 遇到不可见目标时由外向内打开目标所在的关闭位置（区域令牌是容器 ref、NUL 字节与面板键），一步最多 24 个，找不到位置时再让所有容器依次尝试 `Reveals`。权限：`Options.Allow` 在步骤改动任何东西前被询问（`expect` 除外），途中打开的每个位置作为 `reveal` 动作单独询问，`Action.Confirm` 带确认文字；拒绝以 `refused` 结束批次，没有 `Allow` 时确认内的步骤报 `needs_confirmation`（"needs a person"）；`Act` 与 MCP 在图 goroutine 上询问，`ActAsync` 在自己的 goroutine 上询问，因而可以等待人在应用里审批，多个批次按调用顺序排队；`AllowTimeout`（默认 5 分钟）到期报 `timeout`。`Act` 先整体校验批次，写入后再校验：设置未生效报 `not_applied`，越过 `min` / `max` 报 `out_of_range`，`increment` / `next` / `toggle` 等没能移动报 `no_change`；`expect` 只读，可指定键并按条目标签匹配；引用支持 `A > B > C` 路径（位置是分区，或持有目标的容器的标签与种类），歧义时 `Matches` 给出候选 ref；卸载的组件按种类、分区与标签记住 ref（最多 500 个），回来时复用，`Query` 以 `offPage` 列出，对它的步骤报 `gone`。快照最多 100 项并以 ref 为 `more` 的条目收尾，条目带 `pending`、`error`、`disabled` 与 `confirm`；`Query` 每页 50 项，用 `From` 翻页。组件没声明动作时按 `Entry.API`（`primitive.Spec.API`）中 `Set*` 与默认动词命名的方法推断动作，参数按方法签名转换；`open`、`close`、`toggle`、`select`、`clear`、`next`、`increment`、`reset` 等动词经对应的 `set*` 动作执行，不列在动作里。`Observe` 不报告关闭位置内组件的变更，弹层开关总是报告，`Change.Secret` 标记脱敏的变更。`History`（`NewHistory`）记录 `value`、`checked`、`pressed`（或 `Keys`）的提交变更，合并同一组件、键、来源与原因的连续变更（`itemPress` 与 `imperative` 除外），保密值脱敏且不还原；提供 `Entries`、`Position`、`Seek`（经 `set<Key>` 动作以 `SourceProgrammatic` 还原，还原本身不被记录）、`UndoSource`（每个键回到其他来源最后留下的值或初始值，条目标记 `Reverted`）、`Subscribe`、`Clear` 与 `DescribeEntry`；`StageChanges` 以 `Act` 步骤在真实控件上试写，`Staged.Revert` 只执行一次、由新到旧还原。 |
| 基础控件包装 | 根包 `nsgoui`（`controls.go` 等） | 为 `nsgo/ui` 常用视觉控件（`Button`、`Input`、`Switch`、`Checkbox`、`Select[T]`、`Slider`）提供零入侵的 Agent 语义包装，并继承所在 `field` 的标签与状态，以字段名称参与所在 `form`（单行 `Input` 的 Enter 提交表单）。 |
| 无头复合组件 | 每个组件族一个根目录小写包（`tabs/`、`radiogroup/`、`segmented/`、`toggle/`、`toolbar/`、`collapsible/`、`accordion/`、`form/`、`field/`、`dialog/`、`drawer/`、`popover/`、`menu/`、`tooltip/`、`hovercard/`、`toast/`、`listbox/`、`combobox/`、`tree/`、`command/`、`progress/`、`meter/`、`pagination/`、`separator/`、`numberinput/`、`passwordinput/`、`otpinput/`、`tokeninput/` 等） | 无样式、分部件的复合控件，全部由 `behavior` + `primitive` 组合实现。约定：`Root` 类型持有用 `primitive.NewState` 创建的状态（字段为 `Value` / `DefaultValue` / `OnValueChange`，披露类为 `Open` / `DefaultOpen` / `OnOpenChange`），并注册一个 `Kind` 为包名的 `primitive.Component`；各部件（`Trigger`、`Panel`、`Item` 等）是独立导出类型，经 `core.NewKey` 上下文读取 `Root`，用 `primitive.Part` 绑定到调用方经具名字段 `View core.View` 传入的视图（不可嵌入 `core.View`，否则 NSGo 会把它当普通视图挂载而跳过 `Render`）；变更回调签名统一为 `(value, *primitive.Details)`；稍后完成的动作统一为 `OnAction primitive.AsyncAction`（`dialog` / `drawer` 的 `Close`、`alertdialog` 的 `Cancel` / `Action`、`toast.MessageAction` 与根包 `nsgoui.Button`），动作成功后弹层才关闭、通知才消失，失败时保持打开，弹层与通知组件向 Agent 暴露 `pending` / `error`。已实现：`tabs`（`Root` / `List` / `Tab` / `Panel`，非活动面板默认保持挂载并经 `Reveals` 自动切换）、`radiogroup`（`Root` / `Item`）、`segmented`（`Root` / `Item`，必选单选，横向默认并在 RTL 下镜像，Agent 不能清空）、`toggle`（`Root` 按下状态 `Pressed` / `DefaultPressed` / `OnPressedChange`，Agent 动作 `toggle` / `setPressed`；`Group` / `Item` 单按或多按，种类为 `togglegroup`，Agent 动作 `setValue`）、`toolbar`（`Root` / `Item`，根标签同时作为 Agent 分区）、`collapsible`（`Root` / `Trigger` / `Content`）、`accordion`（`Root` / `Item` / `Trigger` / `Content`，单开或多开，触发器间上下键导航；两者的折叠内容默认保持挂载并经 `Reveals` 自动展开）、`form`（`Root` / `Submit` / `ResetButton`，`OnSubmit(values, details)`、可取消的 `OnReset`、按名称的服务端 `Errors`（值变更后清除）与 `Controller`；注册种类为 `form` 的组件，Agent 动作 `submit`、`reset`、`validate`）、`field`（`Root` / `Label` / `Description` / `Error{Match}` / `Group` / `Control`，`FieldSet` / `Legend`；`Root` 持有名称与约束，`Invalid` 三态：nil 跟随校验，函数强制有效或无效；部件带 `valid`、`filled`、`required`、`readonly` 等样式状态；只向内部控件提供上下文，不注册自己的 `Component`）、`dialog`（`Root` / `Trigger` / `Backdrop` / `Content` / `Title` / `Description` / `Close`）、`alertdialog`（另有 `Cancel` / `Action`，背景不关闭，Agent 动作 `cancel` / `confirm`）、`popover`（`Root` / `Trigger` / `Content` / `Close`）、`menu`（`Root` / `Trigger` / `Content` / `Item` / `Separator` / `Group`，漫游焦点、前缀输入，Agent 动作 `activate`；`Item` 与 `Group` 的标签和禁用状态取自 `View`）、`drawer`（部件同 `dialog`，`Content.Side` 取 `start` / `end` / `top` / `bottom`，用横向或纵向弹性布局贴边，start/end 随 RTL 镜像；面板经 `behavior.Swipe` 朝所贴的边滑动时以 `ReasonSwipe` 关闭，`NoCloseOnSwipe` 关闭此行为）、`tooltip`（`Root` / `Trigger` / `Content` / `Group`，`Root.Label` 即提示文本，作为触发器的无障碍描述并经 `agent.ProvideDescription` 成为其内组件的 `description`，关闭时不出现在快照中，内容不可聚焦）、`hovercard`（`Root` / `Trigger` / `Content`，非模态，指针停在内容上时保持打开）、`command`（`Root` / `Input` / `List` / `Group` / `Item` / `Empty`，`Value` 为高亮项、`Query` 为搜索文本，经 `behavior.Filter` 按标签和关键词过滤，不匹配的条目与空分组保持挂载但隐藏；焦点留在输入框，上下键与 Home / End 移动高亮；`Dialog` 由 `dialog` 组合、经 `behavior.Shortcut` 打开，运行命令后关闭，其中的 `command` 组件注册在对话框区域之外，对话框关闭时 Agent 仍可 `run`；Agent 动作 `run` 接受值、标签或 `Group > Label`）、`tree`（`Root` / `Item` / `Group` / `Toggle`，按键泛型；选择沿用 `listbox` 的 `internal/pick`，展开集合是另一个 `primitive.State`；`Group` 常驻挂载、折叠时隐藏并标为 `Region`，`Reveals` 一次展开目标的全部祖先；设了 `OnMove` 时经 `behavior.DragDrop` 支持指针与键盘拖拽排序和嵌套（禁用的条目不接受放入其内），Agent 另有 `expand`、`collapse` 与 `move`）、`progress` 与 `meter`（`Root` / `Indicator` / `Value`，共用内部包 `internal/gauge`：值来自 `Value func() float64`，`Indicator` 宽度设为填充百分比，值文本默认经 `behavior.NumberFormat` 格式化为百分比；只向 Agent 暴露值、范围与值文本，不注册动作；`meter` 另按 `Low` / `High` / `Optimum` 给出 `level`）、`pagination`（`Root` / `First` / `Previous` / `Pages` / `Page` / `Ellipsis` / `Next` / `Last`，页码列表来自 `behavior.PageRange`，两端按钮在边界处禁用，Agent 动作 `setPage` / `next` / `previous`）、`separator`（`Root`，装饰性分隔线对辅助技术隐藏，不注册 `Component`）、`numberinput`（`Root` / `Input` / `Increment` / `Decrement`，值为 `float64`、空为 NaN，输入只存草稿，Enter 或失焦时经 `behavior.NumberFormat` 解析并按 `behavior.NumberRange` 夹取、对齐步长后提交；按钮用 `behavior.Repeat` 按住连发）、`passwordinput`（`Root` / `Input` / `Toggle`，显示与隐藏经 `core.Dynamic` 重建输入并归还焦点）、`otpinput`（`Root` / `Slot{Index}`，每格一个 `core.Input`，代码无空位：聚焦代码之后的格会转到首个空格，而焦点从前一格移来时——如 Tab——继续向后移出代码，避免困住焦点）和 `tokeninput`（`Root` / `Input` / `List{Row}` / `Token` / `Remove`，焦点始终留在输入框，令牌选中态由 `Root` 持有）；四者的 `Input`（或首个 `Slot`）认领所在 `field` 的 `ControlRef`，`passwordinput` 与默认的 `otpinput` 是 `Secret`。弹层类组件没有自身元素，`Root` 用 `core.Group` 渲染 `Children`，组件 `Ref` 取触发器的；它们共用模块内部包 `internal/overlay`：`primitive.State` 驱动 `behavior.Popup` 与 `behavior.Dismiss`，内容放在常驻挂载、关闭时隐藏的 `core.Overlay` 里并标为 `Region`，经 `Reveals` 自动打开；与 `collapsible` 一样注册 `setOpen`、`open`、`close`、`toggle` 动作；由触发器打开时焦点关闭后回到触发器，由快捷键或 Agent 打开时回到打开前的焦点；`Trigger.Payload` 让多个触发器共享一个弹层（内容经 `Controller.Payload` 读取，锚点与焦点归还跟随打开它的触发器），`Controller.Open(payload, done)` 从外部打开，关闭时以 `OpenResult{Reason, ReturnValue}` 回调（`Close` 等关闭部件的 `ReturnValue`、菜单项的值）。弹层内核还统一了：模态三档 `behavior.Modality`（`Modal` 在没有 `Backdrop` 时用一层不可见的惰性层接住页面的按压、滚轮与触摸，并容纳焦点；`TrapFocus` 只把 Tab 困在面板内；`None` 非模态），`Dismissible` 与 `OnDismissAttempt` 拒绝 Escape、返回、外部与背景按压和滑动（关闭部件、触发器、控制器与 Agent 仍可关闭；`behavior.Dismiss` 为此新增按原因判断的 `Allow` 与运行时切换模态的 `SetModal`），`InitialFocus` / `FinalFocus`（返回 nil 表示不移动焦点，由触摸打开时聚焦面板本身以免弹出软键盘），锚定内容的 `Side`（含随 RTL 镜像的 start / end）、`Align`、`SideOffset`、`AlignOffset`、`CollisionPadding` 与空间不够时的翻转（借助 `core.Overlay` 的放置与 `OnPosition`，锚点可以是 Ref、点或矩形 `behavior.Anchor`），`Arrow` 部件（`ArrowPadding`，被夹住时显示 `clamped`），`Presentation` 的 `Sheet` / `Auto`（底部 sheet 视为模态，经 `behavior.Swipe` 下滑关闭），嵌套（在另一弹层内容中渲染的弹层是其子层：随父层关闭，Escape 只关最上层，父层计数打开的子层），动作阶段 `behavior.MotionPhase`（面板打开的第一帧显示 `starting`，关闭时显示 `ending`；面板样式或类名带过渡或动画时内容保持显示到过渡结束，再回调 `OnOpenChangeComplete`），触发器 `Shortcut`、锚点卸载或移出窗口时以 `ReasonAnchorHidden` 关闭，以及切换载荷前可取消的 `OnPayloadChange`。部件经各包的 `StateOf(cx)` 读取 `primitive.PopupState`（阶段、位置 `behavior.Position`、层叠序号、嵌套与 sheet），面板另显示 `side-*`、`align-*`、`nested`、`nested-open`、`sheet` 等 data 状态。值组件的 `Root` 统一提供 `OnValueCommit`、`Controller`、`ReadOnly` 与表单用的 `Name`，带可聚焦条目的组件提供 `FocusableWhenDisabled`（禁用条目仍可经 Tab 或方向键到达，但按压无效）。`tooltip` 与 `hovercard` 另由 `behavior.HoverIntent` 控制同一状态（`overlay.Anchor` 绑定无按钮语义的锚点，`overlay.Hover` 接入指针、焦点进出与按下），`tooltip.Group` 提供 `behavior.HoverGroup` 让组内一次只开一个并跳过后续延迟；它们的层与外层对话框同在一个 `LayerStack`，Escape 先关闭它们；模态层只要仍是最上层的阻塞层就继续容纳焦点，焦点越界触发的外部工具提示不会夺走焦点陷阱。`toast` 不走 `internal/overlay`：`Manager`（`Add` / `Update` / `Dismiss` / `Clear`）持有消息，`Toaster` 在置顶 `core.Overlay` 里渲染最新的 `Limit` 条（其余排队且保留剩余时间），每条消息一个倒计时，区域内悬停、聚焦或滑动时按原因暂停、卸载时停止，每条经 `behavior.Swipe` 朝区域末端（RTL 下为左）滑动时以 `ReasonSwipe` 关闭（`SwipeDirections` 改方向，`NoSwipe` 关闭），`Shortcut`（默认 F6）聚焦最新一条；区域注册为常驻层（模态对话框的焦点容纳不会把焦点从中拉回），Agent 看到 `toaster`（条目为各消息，动作 `act`、`dismiss`、`clear`）与每条 `toast`（状态 `description`、`action`，动作 `act`、`dismiss`），关闭原因含新增的 `behavior.ReasonTimeout`。 |
| 契约测试 | `contract/` | 封装在 `nsgo/nsgotest` 之上的无头测试辅助，各组件包的测试都经它校验：`CheckPattern` 覆盖全部已交付的 WAI-ARIA 模式（首版的 `Tabs`、`RadioGroup`、`Toolbar`、`Switch`、`Checkbox`、`Disclosure`、`Accordion`、`Dialog`、`AlertDialog`、`Popover`、`Menu`、`Listbox`、`Combobox`，以及 `ToggleButton`、`ToggleGroup`、`Segmented`、`Progress`、`Meter`、`Pagination`、`SpinButton`、`OTP`、`TokenInput`、`Tooltip`、`HoverCard`、`Drawer`（含滑动关闭）、`ToastRegion`、`Command` 与 `Tree`（`Reorder` 时含键盘拖拽排序），以及嵌套在其他弹层里的菜单 `NestedMenu`、sheet 呈现的菜单 `SheetMenu` 和表单内的控件 `FormControl`）的角色、键盘、焦点移入与归还和禁用项跳过，并比规范的最低要求更严：listbox、tabs 与 toolbar 必须支持 Home / End，每个 tablist 都要有名字，模态对话框、抽屉与 sheet 必须标为模态（NSGo 以对话框角色向读屏器标记模态，面板自身或外层须为 `RoleDialog` / `RoleAlertDialog`）。每个模式在 `patterns.go` 的表里登记名字和检查函数，新模式随组件落地时加一行；检查按主题分在 `controls.go`、`overlays.go`、`collections.go` 与 `variants.go`；`helpers.go` 提供 `Announced`（断言播报内容）、`Changes`（经 `agent.Bridge.Observe` 断言变更的 Reason 与 Source）、`Drag`（`To` 另一个视图或 `By` 一段距离）与 `SetPlatform`（Apple / 其他平台，用来测快捷键的显示）；`CheckRTL` 校验 RTL 下方向键与横向布局镜像，`LayoutOnly` 只校验布局，只给 `Content` 时校验贴边面板相对窗口镜像；`CheckAgentReady` 校验命名完整性、组件形状（`ComponentCheck`：种类、动作、状态、选项）、隐私脱敏、隐藏屏蔽、确认拦截与容器 `Reveals`（`RevealCheck`）；另有 `CheckFocus` 与测试环境选项 `Desktop`、`OtherDesktop`。 |
| Agent 技能与演示 | `skills/nsgo-ui/`、`internal/skilldocs/`、`examples/playground/` | `skills/nsgo-ui/` 存放面向 AI Agent 的技能：`SKILL.md` 负责任务路由、核心约定与验证清单，`references/` 下按需查阅界面搭建、多部件组件示例（输入、反馈、命令面板与树）、组件组装、Agent 接入与契约测试五篇参考；其中的 Go 代码片段都摘自 `internal/skilldocs` 的测试，随 `go tool nsgo test ./...` 编译运行，`TestSnippetsMatchSkill` 校验文档片段与测试代码一致；`examples/playground/` 提供可运行的交互演示：分区展示全部无头组件和直接用 `behavior` + `primitive` 组装的自定义 `Rating` 评分组件，Release 分区逐条记录变更的原因与来源（锁定时只读的发布通道、按住连发只提交一次的工作进程数、禁用但仍可聚焦的工具栏项，多个服务经控制器共享的重启对话框，其 Restart 与 Publish 按钮是可能失败的慢动作），Agent Console 演示 `Snapshot`、`Query`（`Within`）、`Act`、`Reveals`、`Confirm`、`Secret` 与 `Hidden`，按标签运行命令、写入保密验证码、移动树节点与操作通知，以及等待人审批的提示（`ActAsync` 与等待中的 `Allow`）、按来源撤销 Agent 的变更（`History.UndoSource`）和暂存后还原（`StageChanges`），`app_test.go` 经 `contract` 与 `agent.Bridge` 校验每个分区。 |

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
