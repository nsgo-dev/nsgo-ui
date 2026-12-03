# 路线图

遵循「先打牢底层原语与组装形状，再扩展组件矩阵」的节奏，每个阶段均以测试全绿和 Playground 实测为交付标准。

## Phase 1 — v0.1：核心底座与首版闭环（已完成）

目标：打通「原语组装 + 首批高频无头组件 + Agent 运行时与技能文档 + 契约测试」完整闭环。

1. **行为原语补全**
   - 完善现有 7 个行为原语的边界情况与文档。
   - 新增 `Dismiss` / 层叠管理（Escape、外部点击、焦点陷阱与返回）、`Disclosure`（折叠触发与面板关联）、`Shortcut`（作用域快捷键）。
2. **统一组件组装内核（`primitive`）**
   - 确立受控/非受控状态、变更原因与来源、部件绑定及 `agent` 自动注册约定。
   - 用组装内核重构示例中的自定义组件（如 `priorityPicker`），验证样板代码缩减效果。
3. **首批无头复合组件**
   - 导航与切换：`Tabs`、`RadioGroup`、`Toolbar`。
   - 折叠与表单：`Collapsible`、`Accordion`、`Field`。
   - 弹层与列表：`Dialog`、`AlertDialog`、`Popover`、`Menu`、`Listbox`、`Combobox`。
4. **Agent 运行时与契约测试闭环**
   - 补齐容器 `Reveals`、多组件联动与错误反馈细节。
   - 扩展 `contract` 覆盖首版所有 WAI-ARIA 模式、RTL 与 Agent 就绪验证。
5. **Agent 技能包与 Playground**
   - 编写 `skills/nsgo-ui/`（`SKILL.md` 及分主题参考文档）。
   - 更新 `examples/playground`，覆盖首批无头组件与自定义组装范例。

## Phase 2 — v0.2：扩展行为与常用组件矩阵（已完成）

目标：覆盖绝大多数桌面与移动应用的日常交互组件。

- **行为原语扩展**：拖拽排序（`DragDrop`）、数值步进与格式化（`Number` / `Range`）、直接操作与手势控制、列表过滤与分页辅助。
- **无头组件扩展**：`Command`（命令面板）、`Tooltip`、`HoverCard`、`Toggle`、`SegmentedControl`、`Drawer`、`Toast`、`Tree`、`Progress`、`Meter`、`NumberInput`、`PasswordInput`、`OTPInput`、`TokenInput`、`Pagination`、`Separator`。
- **测试与技能同步**：为每个新增组件补充 `contract` 校验与 `skills/nsgo-ui/` 按需文档页。
- **收尾**：`drawer` 与 `toast` 经 `Swipe` 滑动关闭；Playground 展示全部新增组件与对应的 Agent Console 场景。

## Phase 3 — v0.3：组件内核（进行中）

- **变更模型**：完整的变更来源、共享原因词表、交互提交（`OnValueCommit`）、动作派发（`Dispatch`）与组件控制器（`Controller`），全部组件迁移到新的来源与原因，并支持 `ReadOnly` 与 `FocusableWhenDisabled`。
- **异步动作**：`primitive.Action` 统一稍后完成的动作（pending、busy、播报与 error 状态），接入 `nsgoui.Button`、弹层关闭部件、警示对话框动作与通知动作，`agent.Bridge.ActAsync` 等待完成；菜单项、命令项与树的 `OnAction` 随后复用。
- **弹层内核**：全部弹层组件共用模态三档、可拒绝的关闭（`Dismissible` 与 `OnDismissAttempt`）、初始与最终焦点、锚定定位与翻转、`Arrow`、sheet 呈现、嵌套与层叠序号、进入与退出的动作阶段、触发器快捷键与载荷变更。
- **表单**：`form.Root` 的提交、重置与校验（`valueMissing` 等九个有效性键，提交尝试后才显示错误，失败时聚焦首个无效控件，重置以 `ReasonReset` 回到默认值）；`field` 补齐 `FieldSet`、`Legend`、`Group`、`Control`、`Error.Match`、三态 `Invalid` 与部件状态，全部值控件接入。
- **Agent 权限与历史**：`Options.Allow` 可等待人工审批并带超时，`History` 记录变更、按位置回退与按来源撤销，`StageChanges` 试写后还原；`Act` 校验写入是否生效、支持 `A > B` 路径与多层展开，快照与查询分页并记住离开的组件，组件未声明动作时推断默认动词。
- **契约测试**：更严格的 `CheckPattern`（listbox、tabs、toolbar 必须支持 Home / End，每个 tablist 都要有名字，模态对话框与 sheet 必须标为模态），模式改为表驱动，新增嵌套菜单、sheet 菜单与表单内控件三个模式；测试辅助 `Announced`、`Changes`、`Drag` 与平台切换 `SetPlatform`。

## Phase 4 — v0.4：行为原语与数值工具

目标：把后续组件反复需要的交互与数据处理沉到 `behavior` 和值工具里，只写一次。

- **焦点与按键**（已完成）：漫游焦点与网格焦点升级、空间方向移动、保持焦点与统一播报。
- **选择与直接操作**：选择升级、框选与单元格范围（已完成）；拖放拆分为拖拽、拖拽预览与自动滚动，并补齐排序、树排序与跨列表移动（已完成）；移动、缩放、滑动操作、长按与区域等直接操作（已完成：`Move` 升级与 `MoveItems`、`Resize`、`SwipeActions`、`Hold`、`Repeat` 的触控规则、`Area`、`Spans` 与 `Preview`）。
- **列表与动效**：列表、虚拟化、贴底滚动、滚轮选择器、行内编辑与树数据（已完成：`Listbox`、`Virtualizer`、`StickToBottom`、`ScrollPicker`、`InlineEdit`、`TreeCollection` 与勾选策略）；面板、出现与消失、速度追踪、弹簧与橡皮筋等动效与手势工具（已完成：`Panel`、`Presence`、`VelocityTracker`、`ProjectDistance`、`SolveSpring`、`RubberBand`、`SectorOf`）。
- **平台与偏好**：偏好与配色方案、指针类型、键盘遮挡、视口、画布连接与撤销栈（已完成：`Preference`、`ColorScheme`、`PointerKindOf`、`KeyboardInset`、`AvoidKeyboard`、`Viewport`、`Connect` 与 `UndoStack`）。
- **值工具**：数字与文本（已完成：`value/number` 的区间形状、按键步进、拖动吸附与缓动、对数刻度和按语言格式化与解析，`value/text` 的模糊打分、匹配区间与高亮分段）；颜色与图像（已完成：`value/color` 的 CSS 颜色解析与格式化、十二种色彩空间互转、按 Oklch 色度映射色域、混色与色相插值、WCAG 对比度与 Oklab 距离，`value/image` 的旋转翻转裁剪区域与 PNG / JPEG 输出）；日期（已完成：`value/date` 的 `ISODate` 与日期运算（月末夹取、闰日）、默认固定 6 周的月历网格、按 locale 的一周第一天、月份与星期名、`FormatDate` / `FormatDateToParts` / `FormatDateRange`、`ParseDate`（参考年与两位年份窗口）与 `DatePattern`、`Today(timeZone)`，以及 12 / 24 小时制的 `TimeOfDay` 格式化与解析）。

## Phase 5 — v0.5：补齐既有组件

目标：让已交付的组件在部件、选项、受控与非受控状态、键盘与触控、播报、原因、控制器和样式状态上逐项完整。

- **弹层类**：菜单的子菜单、勾选与单选项、右键触发与 sheet（已完成：`Sub` 与斜向安全区、`CheckboxItem` / `RadioGroup` / `RadioItem` 与指示器、`ContextTrigger`、异步 `OnAction`、数据驱动的 `Items` 与 sheet 中替换层级的子菜单）；对话框、警示对话框与抽屉的内核选项、确认助手与吸附点（已完成：警示对话框的模态档位、`Close` 部件与首个关闭部件聚焦、排队的 `Confirmer`，抽屉的 `SnapPoints` 与受控吸附点、`Handle`、`ModalAbove`、边缘拖入的 `SwipeArea`、给页面的进度 `Provider` / `Indent`、拖过最小吸附点或甩动关闭与先滚动后拖动）；popover、tooltip 与 hovercard 的箭头、悬停打开、共享载荷与提示模式（已完成：popover 的 `Title` / `Description`、带异步 `OnAction` 的多个 `Close`、触发器的 `OpenOnHover` 与 `Delay` / `CloseDelay`，tooltip 的 `Type` 名称与描述两档、`Shortcut` 提示部件、触屏点按打开的 `Toggleable`、`NoCloseOnPress`，tooltip 与 hovercard 的多触发器共享载荷与 `Controller`、`OnPayloadChange`，hovercard 打开后 Tab 进入卡片，以及 `agent.ProvideLabel`）。
- **导航与切换**：tabs、segmented、toggle、toolbar 与 radiogroup 的指示器、只读与可取消选中（已完成：tabs 与 segmented 的 `Indicator`（位置与尺寸信号、`FollowHover`、切换方向）、`TabIcon`、删除选中 tab 时的 `ReasonItemRemoved` 与 Agent 切换时保留的懒加载面板，segmented 与 radiogroup 的 `ReadOnly` 和表单，radiogroup 带动画阶段的 `Indicator` 与 `NoLoop`，toggle 的 `Deselectable`、`Icon`、`FocusableWhenDisabled`、先于组运行的条目回调与组的表单参与，toolbar 的 `Link`、`Input`、`Group`、`Separator`、`Item.As` 承载菜单触发器与 Up / Down 调整数字输入）。
- **列表与输入**：listbox 与 combobox 的方向、虚拟焦点、全选、标签与自定义值（已完成：listbox 的方向、虚焦点、翻页、全选与范围、可取消选中、条目部件与虚拟化序号，combobox 的标签块、全选、新建、自定义值、高亮与过滤档位、异步选项、虚拟化、sheet 与结果播报，共用的 `behavior.AsyncOptions`）；command 的嵌套页与异步结果（已完成：`Page` 与页面栈的 Escape / Backspace 返回并恢复查询，数据驱动的 `Items` 与分组、分隔线、嵌套页和 `EmptyItems`，`Status`、异步结果与 `OnLoadMore`，`ItemIcon`、匹配高亮的 `ItemText` 与挂载即生效的 `Shortcut`，`OnSelect` 可取消的异步 `OnAction` 与 pending、error 状态，默认模糊过滤、`NoAutoHighlight`、`NoLoop`、`VirtualList` 与结果数量播报）；tree 的勾选策略与懒加载子项（已完成：`Checkable` 与 `ItemCheckbox`、四种 `CheckStrategy` 与半选、`HasChildren` / `LoadChildren` 的加载中、失败与重试、`Current`、异步 `OnAction`、`ExpandOnPress`、`SelectNone`、Alt+Right / Left 展开整棵子树、数据驱动的 `Items` 与 `tree.Controller` 的 `ExpandAll` / `CollapseAll` / `Reveal` / `SetChecked`）；数字、验证码、密码与令牌输入的拖动调值、分组与编解码（已完成：`numberinput` 的 `ScrubArea` / `ScrubAreaCursor`、`Group`、Alt `SmallStep`、步进按钮 `at-bound` 状态与按住方向键松开提交一次，`otpinput` 的 `Group` / `Separator`、填满触发 `OnValueCommit`、撤销重做、假光标 `Caret` / `SlotStateOf` 与三档 `Pattern` 预设，`passwordinput` 的聚焦大写锁定状态 `CapsLock`、提交/重置/窗口隐藏时重新隐藏与可取消 `OnVisibleChange`，`tokeninput` 的 `Codec` 编解码、`TokenDeletion` 三档、撤销重做、`Resolve` 待定与未解析令牌、`SubmitShortcut`、增删播报与面向触发菜单的 `HostOf` 接口）。
- **展示类**：accordion、collapsible 与 toast 的面板尺寸和通知类型优先级（已完成：`Panel` 的高宽尺寸与 `PanelOf`、accordion 的 `Header`、逐项可取消的 `OnOpenChange` 与 `OnOpenChangeComplete`、`Controller` 的 `OpenAll` / `CloseAll`，toast 的 `Promise`、五种 `Type`、`Priority` 与紧急播报、`Cancel`、`Dismissible`、`Close.OnAction`、`Side` / `Align`、`Expanded` 与堆叠状态、窗口不活跃时暂停）；pagination、progress 与 meter 的总数、边界与标签部件（已完成：pagination 的 `Total` + `PageSize`、`Boundaries`、页码范围移动时用 `KeepFocus` 保持焦点、链接化的 `OnNavigate` 与 `Controller` 的 `First` / `Last`；progress 与 meter 的 `Label` / `Track` 部件、`GetValueLabel`、`Locale`、`Progressing` / `Complete` 状态、`StateOf` 比例信号及保留原始值同时夹紧填充）。

## Phase 6 — v0.6：新组件（表单、导航与日期）

- 无头 `Button`、`Input`、`Textarea`、`Label`（已完成：`button` 的异步 pending、`FocusableWhenDisabled` 与 submit / reset 类型，`input` 的 `Group`、只在有内容时显示并把焦点还给输入框的 `Clear`、先于对话框清空的 Escape 与取消后恢复文本和光标，`textarea` 的 `AutoResize` 与不在输入法组字期间提交的 `SubmitShortcut`，`label` 按下时聚焦、勾选或按下关联控件；根包 `nsgoui.Button`、`nsgoui.Input` 改建在它们之上），`Checkbox` 与 `CheckboxGroup`、`Switch`、`Slider`、`Rating`（已完成：`checkbox` 的 `Indicator`、半选、`Group` 与父级全选、Space 切换而 Enter 不切换，`switch` 的 `Thumb` 与表单参与，`slider` 渲染 `base.Slider`，`Value`/`Control`/`Track`/`Indicator`/`Thumb`、多个滑块与 `MinStepsBetweenThumbs`、`LargeStep`、纵向、RTL、`Format`、按下轨道移动最近的滑块、`OnValueCommit` 与位置变量，`rating` 的半星、悬停预览、`Deselectable`、只读图片与 `GetValueLabel`、`rating-fill`；`contract` 新增多滑块模式；根包 `nsgoui.Checkbox`、`nsgoui.Switch`、`nsgoui.Slider` 改建在前三个之上）。
- `Select` 与 `Autocomplete`、`FileInput`（`Select` 与 `Autocomplete` 已完成：`select`（包名 `selectctl`）的 `Label`/`Trigger`/`Value`（`MaxLabels`）/`ValueIcon`/`Clear`/`Content`/`Input`（搜索）/`List`/`Item`/`ItemText`/`ItemIcon`/`ItemIndicator`/`Group`/`GroupLabel`/`Separator`/`Empty`/`Status`/`SelectAll`/`Arrow`，单选与多选、关闭时 typeahead、选中项对齐触发器、按下拖动松开选择、异步项与虚拟化、sheet 呈现与表单参与，`nsgoui.Select[T]` 改为建在其上；`autocomplete` 的自由文本与建议、`InlineComplete`（End / Right 接受，Backspace 删掉）、`SubmitOnSelect`、`OpenOnFocus`、过滤方式与 `Match`、分组、`EmptyItems` 与异步选项；`contract` 的 `Select` 模式。`FileInput` 已完成：`Root`/`Trigger`（`Capture` 相机拍摄）/`Dropzone`（整窗口 `Target` 与 `Paste` 粘贴目标）/`List`/`Item`/`ItemRemove`，`Accept`、`MaxFiles`、`MaxSize`、`MinSize`、`Validate` 与带原因的 `OnReject`，`Multiple`、递归读取并跳过系统文件的 `Directory`，`picker`/`drop`/`paste`/`removePress`/`reset`/`imperative` 变更原因，文件列表单 Tab 停靠点、方向键移动与 Delete/Backspace 删除，礼貌播报、拖拽中/可接受/拒绝状态、表单参与与 Agent 接入，辅助函数 `FormatFileSize`、`RelativePath`）。
- `Menubar` 与 `NavigationMenu`（已完成：`menubar.Root` 单 Tab 停靠点与记忆、Left/Right 切换菜单、Down/Up 聚焦首尾项、悬停切换、纵向与 RTL，`navigationmenu` 的 `List`/`Item`/`Trigger`/`Content`/`Link`（`Current`/`CloseOnSelect`）/`LinkIcon`/`Viewport`（共享视口、方向动画与尺寸信号）/`Indicator`（`FollowHover` 与矩形信号）、悬停延迟、`ClickOnly` 与纵向侧栏，遵循 disclosure-navigation 模式并接入 Agent `Reveals`）。
- `Calendar`、`DateInput`、`TimeInput` 与 `DatePicker`（已完成。`DateInput` / `TimeInput`：按 locale 排列的 `Segment` 部件（`Segments` 与 `StateOf`），天、时、分、秒粒度与 12 / 24 小时制，输入数字自动跳段、方向键步进回绕、Page 大步、Home / End，Backspace 先清空再退回上一段，A / P 切换上午下午，整段粘贴，`Min` / `Max` / `Unavailable` 与未填完的 `badInput` 校验，`form`、Controller 与 Agent，`contract` 的 `SpinButtonSegments` 模式；`DatePicker`：`Input`（区间两个）、`Trigger`、`Hint`、`Clear`、`Content`、`Preset`，Enter 或失焦时解析 ISO、纯数字、两位年份与月份名，无效时保留原值并标为 invalid，Alt+Down 打开，`NoCloseOnSelect`，区间选好开始后保持打开，sheet 呈现与区间未完成时不可关闭，放进 `Content` 的 `calendar.Root` 选择它的值，`contract` 的 `DatePickerDialog` 模式；三者渲染 `base.DateField` / `base.TimeField` / `base.DatePicker` 及其部件；`Calendar` 已完成：`Root`/`Previous`/`Heading`/`Next`/`MonthSelect`/`YearSelect`/`Grid`（`Offset` 显示多月，`Weekday`/`Day` 工厂与 `StateOf`）/`Weekday`/`Day`，单选、多选与区间（`Deselectable`），`Min`/`Max`、按日期、区间、星期、之前之后与函数匹配的 `Unavailable`，`MinDays`/`MaxDays`/`AllowUnavailable`、`ReadOnly`，受控月份、`Months`、`PageBy`、`FixedWeeks`、`ShowOutsideDays`，`Locale`、`WeekStartsOn`、`WeekdayFormat`、`Today`、`TimeZone`，单一停靠点与按天、周、月、年移动，区间预览与 Escape 取消、翻月播报，`form` 提交、Controller 与 Agent 动作，`contract` 的 `DateGrid` 模式；渲染 `base.Calendar` 及其部件，`MonthSelect`/`YearSelect` 渲染 `base.Select`）。

## Phase 7 — v0.7：新组件（展示、布局与专业控件）与收尾

- `Avatar`、`ScrollArea`、`Resizable`（已完成：`avatar` 的 `Image`、带延迟的 `Fallback`、idle / loading / loaded / error 四种加载状态与换图时保留旧图；`scrollarea` 的 `Viewport`（单轴或 `Both`）、`Content`、`Scrollbar`、`Thumb`、`Corner`、`ScrollToEnd`，hover / scroll / auto / always 四种 `Type` 与隐藏延迟、溢出与边缘数据状态、滚动进度信号、`StickToEnd`、拖动滑块与点击轨道翻页、`Controller` 的 `ScrollToStart` / `ScrollToEnd`；`resizable` 的 `Panel`、`Handle`（基于 `base.ResizablePanelGroup`，手柄是 `base` 的条带与中线），百分比布局与 `OnLayoutCommit`、百分比或点数的最小与最大尺寸、可折叠面板（Enter 或双击切换、Home 折叠）、方向键按点数步长与 Shift 大步、拖动中 Escape 恢复、`AutoSaveID` 持久化（`base` 的格式，旧格式读一次后改写），遵循新增的 window-splitter 模式）、`Carousel`、`Timeline`、`Preferences`（已完成：`carousel` 的 `Viewport`、`Content`、`Item`、`Previous`、`Next`、`IndicatorGroup` / `Indicator`（tablist）、`PlayToggle`，页码状态、`Align`、`SlidesPerPage`（固定或自动）、`Loop`、`SkipSnaps`、`DragFree`，基于 `base.Carousel` 原生吸附滚动视图的拖动与甩动，悬停/聚焦/拖动/窗口隐藏暂停、减弱动效下不启动且不循环时停在末页的自动播放，"N of M" 无障碍标签与屏幕外惰性、`StateOf` 进度信号；`timeline` 的 `Item`、`Marker`、`Connector`、`Title`、`Time`、`Description`，完成/当前/未开始状态、漫游焦点与 `Feed` 模式的 Page 键翻页和 `Busy` 状态；`preferences` 的 `Preference[T]`、`ColorScheme`、`ColorSchemeToggle` 与 `Reset` 组件形态，支持整应用或子树外观应用；`contract` 新增 `carousel` 与 `feed` 模式）。
- `ColorPicker`（已完成：`Area` / `AreaThumb`、`Slider` / `SliderThumb`（通道与方向）、`Swatch`、`Input`、`ChannelInput`、`EyeDropper`（仅 `Env.CanPickScreenColor` 可用）、`Swatches` / `SwatchItem`（预设色板 listbox），`hsv`/`hsl`/`srgb`/`oklch` 空间与输出格式、`srgb`/`display-p3` 色域及超色域状态、交互结束 `OnValueCommit`、方向键/Shift ×10/Page 十分之一/Home & End、Escape 还原草稿、表单与 Agent 接入，`contract.PatternSlider`）、`ImageCropper`、`TriggerMenu`、`Waterfall`（`TriggerMenu` 已完成：数据化的触发器（字符、词首边界、空格数、字符模式、最长查询、静态或异步建议、过滤、插入与 compose / continue / submit），带参数与灰色提示的命令，Tab 接受不提交，Escape 忽略匹配、Control+Space 重开，撤销还原查询，光标离开即关闭，输入法组字期间不触发，在 `tokeninput` 内插入令牌并以待解析令牌承接异步选择，`contract.PatternTriggerMenu`；`ImageCropper` 已完成：`Viewport`、`Image`、`Selection`、`Grid`、八向 `Handle`、`Zoom`、`Rotate`、`Flip`，框选与取景框两种模式，宽高比、矩形或圆形、最小尺寸与最大缩放，拖动、捏合与滚轮，方向键移动（Shift ×10）、+ / − 缩放、R 旋转、拖动中 Escape 恢复，`OnCropCommit`，选框与手柄为播报裁剪范围的滑块（`contract.PatternSlider`），经 `value/image.CropImage` 输出；`Waterfall` 已完成：`HeaderRow`、`ColumnHeader`、`Axis` / `Tick`、`Mark`、`Row`、`RowHeader`、`Indicator`、`Cell`、`Bar`，带开始、时长与子项的数据，选中与展开状态，`Range` 缩放与平移（轴上的滚轮、捏合与拖动，`Controller` 与 Agent），treegrid 按键（行与单元格之间移动，Right 展开或进入单元格、Left 折叠或回到父行，Mod+Home / End、Page、typeahead），`Format` / `Locale` / `GetBarLabel`，行虚拟化与行数、行序号，`contract.PatternTreeGrid`）。
- **收尾**：技能文档与 Playground 覆盖全部新增项，在 macOS、Linux 与 Windows 上验证焦点、快捷键与触控，整理对照表。

各里程碑的拆分、依赖与进度见 [#31](https://github.com/oneo-me/nsgo-ui/issues/31)。
