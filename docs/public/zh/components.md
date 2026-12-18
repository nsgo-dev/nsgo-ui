---
title: 组件
description: pkg/nsgoui 中的 Agent 就绪视觉包装控件，以及 pkg/ 下的全部 56 个无头组件包。
group: 指南
order: 21
---

NSGo UI 提供两层开箱即用的组件：`pkg/nsgoui` 中带默认样式且支持 Agent 的包装控件，以及 `pkg/` 下 56 个无样式无头组件包。

使用以下命令查看任意包的完整字段与选项：

```sh
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/<name>
```

## 使用 Agent 就绪包装控件（`pkg/nsgoui`）

`pkg/nsgoui` 包装了 NSGo 的 `ui` 控件，外观保持一致，同时自动注册到 `agent.Bridge`、`field.Root` 与 `form.Root`。凡是需要 Agent 操作的控件，请使用 `nsgoui.*` 而非裸 `ui.*`。

| 包装控件 | Agent 类型 | 状态 | 操作 |
| --- | --- | --- | --- |
| `nsgoui.Button` | `button` | `busy`；带 `OnAction` 时含 `pending`、`error` | `press` |
| `nsgoui.Input` | `input`（`Masked` 时为私密字段） | `value` | `setValue`、`clear`、`submit` |
| `nsgoui.Switch` | `switch` | `checked` | `setChecked`、`toggle` |
| `nsgoui.Checkbox` | `checkbox` | `checked` | `setChecked`、`toggle` |
| `nsgoui.Select[T]` | `select` | `value`、`open`、选项作为 items | `setValue`、`toggle`、`clear`、`open`、`close`、`setOpen` |
| `nsgoui.Slider` | `slider` | `value`、`min`、`max`、`step` | `setValue`、`increment`、`decrement` |

## 表单与输入

将控件放进 `form.Root`，并在 `field.Root` 上声明约束（`Name`、`Required`、`Pattern`、`Min`/`Max`、`Validate`）。错误在尝试提交后显示，提交失败时焦点会自动移到第一个无效控件。

| 包 | 用途 | 核心部件 |
| --- | --- | --- |
| `pkg/form` | 表单提交、校验与重置 | `Root`、`Submit`、`ResetButton` |
| `pkg/field` | 字段标签、描述、错误提示与校验约束 | `Root`、`Label`、`Description`、`Error`、`Group`、`Control`、`FieldSet`、`Legend` |
| `pkg/button` | 支持表单提交/重置与 `OnAction` 的无头按钮 | `Root` |
| `pkg/input` | 支持 `ClearOnEscape` 与装饰组的单行输入框 | `Group`、`Root`、`Clear` |
| `pkg/textarea` | 支持 `AutoResize` 与提交快捷键的多行文本框 | `Root` |
| `pkg/label` | 关联到指定控件或 `field.Root` 的无障碍标签 | `Root` |
| `pkg/checkbox` | 支持半选态与全选分组的复选框 | `Group`、`Root`、`Indicator` |
| `pkg/switch` | 开关控件（常以 `switchctl` 别名导入） | `Root`、`Thumb` |
| `pkg/slider` | 单滑块或多滑块范围调节器 | `Root`、`Control`、`Track`、`Indicator`、`Thumb`、`Value` |
| `pkg/rating` | 支持半星与取消选择的星级评分 | `Root`、`Item` |
| `pkg/numberinput` | 带步进按钮、拖拽调节与滚轮支持的数字输入 | `Root`、`ScrubArea`、`ScrubAreaCursor`、`Group`、`Input`、`Increment`、`Decrement` |
| `pkg/passwordinput` | 带显隐切换与大写锁定提示的密码输入 | `Root`、`Input`、`Toggle`、`CapsLock` |
| `pkg/otpinput` | 支持粘贴与撤销/重做的多格验证码输入 | `Root`、`Group`、`Separator`、`Slot`、`Caret` |
| `pkg/tokeninput` | 支持校验、编解码与异步解析的标签/令牌输入 | `Root`、`List`、`Token`、`Remove`、`Input` |
| `pkg/fileinput` | 文件选择器、拖放区、粘贴与目录读取 | `Root`、`Trigger`、`Dropzone`、`List`、`Item`、`ItemRemove` |

## 选择与集合

| 包 | 用途 | 核心部件 |
| --- | --- | --- |
| `pkg/select` | 支持单选/多选、搜索、分组、键入跳转与抽屉展示的选择器（常以 `selectctl` 别名导入） | `Root`、`Trigger`、`Value`、`Content`、`List`、`Option`、`Group`、`GroupLabel` |
| `pkg/autocomplete` | 支持行内补全与建议列表的自由文本输入 | `Root`、`Input`、`Content`、`List`、`Option` |
| `pkg/listbox` | 常显列表，支持真实/虚拟焦点与虚拟滚动 | `Root`、`Option`、`ItemIndicator`、`ItemIcon`、`Group`、`GroupLabel`、`VirtualList` |
| `pkg/combobox` | 可筛选选择器，支持标签块、全选、新建项与异步选项 | `Root`、`Label`、`Input`、`Trigger`、`Clear`、`Value`、`Chips`、`Chip`、`Content`、`List`、`VirtualList`、`Option` |
| `pkg/tree` | 层级树，支持懒加载、级联勾选与拖拽重排 | `Root`、`Item`、`Toggle`、`ItemCheckbox`、`Group` |
| `pkg/command` | 支持模糊匹配、多级页面与 `Mod+K` 对话框的命令面板 | `Dialog`、`Root`、`Input`、`Status`、`List`、`Empty`、`Page`、`Group`、`Item`、`Entries`、`VirtualList` |
| `pkg/triggermenu` | 光标处触发 `@`/`/`/`#` 提及、标签与带参数斜杠命令 | `Root`、`Input`、`Hint`、`Content`、`Status`、`Empty`、`List`、`Item`、`Group`、`GroupLabel` |

## 导航与布局

| 包 | 用途 | 核心部件 |
| --- | --- | --- |
| `pkg/tabs` | 水平或垂直标签页，内置跟随指示条 | `Root`、`List`、`Tab`、`TabIcon`、`Indicator`、`Panel` |
| `pkg/radiogroup` | 互斥单选组 | `Root`、`Item`、`Indicator` |
| `pkg/segmented` | 带滑动指示条的分段单选控件 | `Root`、`Indicator`、`Item` |
| `pkg/toggle` | 切换按钮与单选/多选切换按钮组 | `Root`、`Group`、`Item`、`Icon` |
| `pkg/toolbar` | 单 Tab 停靠点工具栏，可组合按钮、链接与输入框 | `Root`、`Item`、`Link`、`Input`、`Group`、`Separator` |
| `pkg/collapsible` | 带尺寸过渡变量的可折叠面板 | `Root`、`Trigger`、`Content` |
| `pkg/accordion` | 单项或多项展开的手风琴折叠组 | `Root`、`Item`、`Header`、`Trigger`、`Content` |
| `pkg/menubar` | 协调多个 `menu.Root` 的应用菜单栏 | `Root` |
| `pkg/navigationmenu` | 带共享视口与指示条的站点导航菜单 | `Root`、`List`、`Item`、`Trigger`、`Content`、`Link`、`LinkIcon`、`Indicator`、`Viewport` |
| `pkg/pagination` | 支持配置邻近页与边界页数的分页导航 | `Root`、`First`、`Previous`、`Pages`、`Page`、`Ellipsis`、`Next`、`Last` |
| `pkg/scrollarea` | 支持悬停/滚动显隐与贴底跟随的自定义滚动区域 | `Root`、`Viewport`、`Content`、`Scrollbar`、`Thumb`、`Corner`、`ScrollToEnd` |
| `pkg/resizable` | 可拖拽调整与折叠的分栏布局，支持 `AutoSaveID` 持久化 | `Root`、`Panel`、`Handle` |
| `pkg/carousel` | 基于原生吸附滚动的分页轮播，支持自动播放与标签指示器 | `Root`、`Viewport`、`Item`、`Previous`、`Next`、`IndicatorGroup`、`Indicator`、`PlayToggle` |
| `pkg/timeline` | 有序事件时间线与方向键漫游信息流 | `Root`、`Item` |
| `pkg/separator` | 水平或垂直分隔线 | `Root` |

## 弹层与反馈

弹层共享 `core.Overlay` 与 `behavior.LayerStack`，统一支持模态策略、锚定碰撞翻转、抽屉展示、嵌套 Escape 逐层关闭与入离场动效阶段。

| 包 | 用途 | 核心部件 |
| --- | --- | --- |
| `pkg/dialog` | 模态或非模态对话框，支持载荷控制器 | `Root`、`Trigger`、`Backdrop`、`Content`、`Title`、`Description`、`Close` |
| `pkg/alertdialog` | 确认对话框，支持排队确认的 `alertdialog.Confirmer` | `Root`、`Trigger`、`Backdrop`、`Content`、`Title`、`Description`、`Cancel`、`Action`、`Confirmations` |
| `pkg/drawer` | 支持吸附停靠点与下滑关闭的侧边抽屉或底部表单 | `Provider`、`Indent`、`Root`、`Trigger`、`Backdrop`、`Content`、`Handle`、`SwipeArea` |
| `pkg/popover` | 带箭头与可选悬停触发的锚定浮层 | `Root`、`Trigger`、`Content`、`Arrow`、`Title`、`Description`、`Close` |
| `pkg/menu` | 操作菜单、右键菜单、子菜单及复选/单选菜单项 | `Root`、`Trigger`、`ContextTrigger`、`Content`、`Item`、`CheckboxItem`、`RadioGroup`、`RadioItem`、`Sub`、`SubTrigger`、`SubContent`、`Entries` |
| `pkg/tooltip` | 支持延迟与共享 `Group` 的悬停/聚焦提示或图标命名 | `Group`、`Root`、`Trigger`、`Content`、`Arrow`、`Shortcut` |
| `pkg/hovercard` | 可聚焦的悬停预览卡片 | `Root`、`Trigger`、`Content`、`Arrow` |
| `pkg/toast` | 不抢占模态框焦点的通知区域，支持滑动关闭与 Promise 状态 | `Toaster`、`Toast`、`Title`、`Description`、`Action`、`Cancel`、`Close` |
| `pkg/progress` | 确定或不确定进度的进度条 | `Root`、`Label`、`Track`、`Indicator`、`Value` |
| `pkg/meter` | 支持 `Low`/`High`/`Optimum` 分级的度量表 | `Root`、`Label`、`Track`、`Indicator`、`Value` |
| `pkg/avatar` | 带延迟回退显示的头像组件 | `Root`、`Image`、`Fallback` |

## 日期、颜色、媒体与偏好设置

| 包 | 用途 | 核心部件 |
| --- | --- | --- |
| `pkg/calendar` | 支持单选、多选与范围选择的月历网格，含边界与不可选日期匹配 | `Root`、`Previous`、`Heading`、`Next`、`MonthSelect`、`YearSelect`、`Grid`、`Weekday`、`Day` |
| `pkg/dateinput` | 按地区顺序分段输入的日期微调控件 | `Root`、`Segment` |
| `pkg/timeinput` | 支持 12/24 小时制的分段时间微调控件 | `Root`、`Segment` |
| `pkg/datepicker` | 结合分段日期输入、日历弹层/抽屉与预设选项的日期选择器 | `Root`、`Input`、`Trigger`、`Content`、`Calendar`、`Preset` |
| `pkg/colorpicker` | 2D 色域区域、通道滑块、数值输入、吸管与预设色板 | `Root`、`Area`、`AreaThumb`、`Slider`、`SliderThumb`、`Input`、`Swatch`、`EyeDropper` |
| `pkg/imagecropper` | 自由或固定比例裁剪、缩放、旋转与镜像 | `Root`、`Viewport`、`Image`、`Selection`、`Grid`、`Handle`、`Zoom`、`Rotate`、`Flip` |
| `pkg/waterfall` | 支持缩放、平移与展开子行的虚拟化时间轴树表 | `Root`、`Row`、`Bar` |
| `pkg/preferences` | 声明式持久化偏好设置与配色方案控件 | `Root`、`ColorScheme` |
