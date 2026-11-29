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
- 之后依次是表单、弹层内核与 Agent 历史。

## Phase 4 — v0.4+：高级复合组件与生态完善

目标：支持复杂专业界面场景并完善外部开发者体验。

- **高级复合组件**：`Calendar`、`DateInput`、`DatePicker`、`ColorPicker`、`Carousel`、`Resizable`、`Timeline`、`ScrollArea` 等。
- **文档与示例生态**：按需建设独立文档站与交互式组合指南。
- **跨端一致性**：完善桌面（macOS / Linux / Windows）与移动端在焦点、快捷键和触控手势下的一致性验证。
