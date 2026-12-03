# Build an interface

Compose screens from the agent-ready wrappers and the headless components. Each package's `go doc` lists all its fields. This page gives the parts, what agents see, and the traps; [more-components.md](more-components.md) wires up the inputs, feedback, command palette and tree.

## Controls (root package `nsgoui`)

`nsgoui.Button`, `Input`, `Switch`, `Checkbox`, `Select[T]` and `Slider` are the `nsgo/ui` types of the same name (`type Input ui.Input`; `Button` is a struct of `ui.Button`'s fields plus `OnAction`). They take the same fields (`Label`, `Value`, `OnChange`, `TestID`, ...) and also register with the bridge. Always use these, never bare `ui.*`, for anything an agent should operate. `Button` and `Input` are the headless `button.Root` and `input.Root` drawn as `ui.Button` and `ui.Input`: they behave as those do, and agents read a read-only `Input` as `readOnly`. `Checkbox`, `Switch`, `Select[T]` and `Slider` are the headless `checkbox.Root`, `switchctl.Root`, `select.Root` and `slider.Root` drawn as their `ui` types: a press reports its real device, a checkbox ignores Enter, and a range `Slider` (`High`) reports `value` as two numbers that `setValue` takes together. A `Select[T]` chooses by typeahead on the closed field and by a press dragged onto an option, and agents may also `open` and `close` it. For your own look use the headless `button`, `input`, `textarea`, `label`, `checkbox`, `switch`, `select`, `autocomplete`, `slider` and `rating` packages.

| Wrapper | Agent kind | State | Actions |
| --- | --- | --- | --- |
| `Button` | `button` | `busy`; `pending`, `error` with `OnAction` | `press` |
| `Input` | `input` (Secret when `Masked`) | `value` | `setValue`, `clear`, `submit` |
| `Switch`, `Checkbox` | `switch`, `checkbox` | `checked` | `setChecked`, `toggle` |
| `Select[T]` | `select` | `value`, `open`, options as items | `setValue`, `toggle`, `clear` (with `OnClear`), `open`, `close`, `setOpen` |
| `Slider` | `slider` | `value`, `min`, `max`, `step` | `setValue`, `increment`, `decrement` |

## Styling

Components draw nothing; style each part's `View` (`Class`, `ClassFunc`, `Style`, `StyleFunc`), and style it by what it shows:

- **Slot:** every part shows `data-slot` = `<component>-<part>`, the component's name for its root: `tabs`, `tabs-list`, `tabs-tab`, `tabs-indicator`, `tabs-panel`; `dialog-trigger`, `dialog-backdrop`, `dialog-content`, `dialog-title`, `dialog-description`, `dialog-close`; `listbox`, `listbox-item`, `listbox-item-indicator`, `listbox-group`, `listbox-group-label`, `listbox-list`; `accordion`, `accordion-item`, `accordion-header`, `accordion-trigger`, `accordion-content`; `collapsible`, `collapsible-trigger`, `collapsible-content`. Style the parts of a component from an ancestor with `[&_[data-slot=tabs-tab]]:px-3`.
- **States:** parts show `data-*` states with these names (`primitive.Data*`): `open` / `closed`, `checked` / `unchecked` / `indeterminate`, `selected`, `highlighted` (the keyboard's place), `pressed`, `disabled`, `readonly`, `required`, `invalid` / `valid`, `filled`, `focused`, `starting-style` / `ending-style` (the frame a part enters and while it leaves), `dragging`, `pending`, `placeholder`, `current`, `expanded`, `loading`, `empty`, `has-icon`, `mirror`, `nested`, `nested-open`, `swiping`, `popup-open` (a trigger while its popup is open). States with a value are `name=value`: `orientation=horizontal`, `side=top`, `align=start`, `activation-direction=left`, `presentation=sheet`, `level=2`.
- **Classes:** a boolean state is `data-open:opacity-100`; a state with a value takes an attribute selector on the part, `[&[data-side=top]]:mb-2`, `[&[data-activation-direction=left]]:-translate-x-4`. `data-[side=top]:` is not supported.
- **Variables:** a part's numbers are signals named as the variables of other headless kits, read inside the part with `primitive.Var(cx, name)` (nil when the part provides none): `tabs.Indicator` gives `active-tab-left`, `-top`, `-width`, `-height`, `-right`, `-bottom`; anchored overlay content `anchor-width`, `anchor-height`, `available-width`, `available-height`, `transform-origin-x`, `transform-origin-y`; overlay content `nested-open`; `dialog.Root` `nested-dialogs`; `accordion.Item` `accordion-panel-height`, `accordion-panel-width` and `collapsible.Root` `collapsible-panel-height`, `collapsible-panel-width` (the content's measured size).
- **Built on base:** `tabs.List` and `tabs.Tab` render NSGo's `base.Tabs` and `base.Tab`, `dialog.Trigger`, `dialog.Close` and `button.Root` `base.Button`, `listbox.VirtualList` `base.List`, `input.Root` and `textarea.Root` `base.Input`, the `accordion` parts `base.Accordion`, `AccordionItem`, `AccordionHeader`, `AccordionTrigger` and `AccordionPanel`, `collapsible.Root`, `Trigger` and `Content` `base.Collapsible`, `CollapsibleTrigger` and `CollapsiblePanel`; your `View` reaches them whole, `Ref`, `ClassFunc`, `PartStates` and handlers included.
- **Text fields:** `input.Root` and `textarea.Root` show `input` / `textarea` and `filled`, `focused`, `disabled`, `readonly`, `required` and `invalid` / `valid` on the field itself (its `Class` / `ClassFunc`); an `input.Group` around one shows the same states as `input-group`, for the box around the field and its adornments. `button.Root` shows `button` with `disabled`, `pending` and `error`; `input.Clear` `input-clear`; `label.Root` `label` (with its field's states).

## Headless components

The agent kind is the package name. In the table, "overlay" means the `open` state with the `setOpen`, `open`, `close` and `toggle` actions.

| Package | Parts (nesting) | State fields | Agent state / actions |
| --- | --- | --- | --- |
| `button` | `Root{Type, As}` | `Type` (`button.Submit`, `button.Reset` in a `form`), `OnAction` (pending, busy and focusable until `done`), `PendingAnnouncement`, `FocusableWhenDisabled`; `View.Busy` is pending too | `pending`, `error`, `busy`, `type` / `press` (waits for `OnAction`) |
| `input` | `Root{As}`; `Group` > `Root`, `Clear` | `Value`/`DefaultValue string`, `Name`, `ReadOnly`, `ClearOnEscape` (Escape empties a filled input before a dialog closes), `Controller`; reasons `inputChange`, `paste`, `clearPress` (`input.ReasonClearPress`), `escapeKey`, `reset`, `imperative`; a canceled change keeps the text and caret | `value` (secret when `Masked`), `filled`, `readOnly` / `setValue`, `clear`, `submit` |
| `textarea` | `Root` (inside an `input.Group` too) | as `input`, plus `AutoResize` with `MinHeight`/`MaxHeight`, `OnSubmit(value, details)`, `SubmitShortcut` (`SubmitModEnter` default, `SubmitEnter` with Shift+Enter for new lines); never submits while an input method composes; without `OnSubmit` it submits its `form` | `value`, `filled`, `autoResize` / `setValue`, `clear`, `submit` |
| `label` | `Root{For, Text}` | `For` (the control's `Ref`; in a `field` its control), `Text`/`TextFunc` | not registered: pressing it focuses, checks or presses its control, not while that is disabled; `Text` names the control for agents |
| `checkbox` | `Root{Value, Parent, As}` > `Indicator{KeepMounted}`; `Group` > `Root`s | `Checked`/`DefaultChecked bool`, `Indeterminate`, `Name`, `Value`/`UncheckedValue`, `ReadOnly`, `FocusableWhenDisabled`; Group `Value`/`DefaultValue []string`, `AllValues`, `Name`, `ReadOnly` | `checkbox`: `checked`, `indeterminate` / `setChecked`, `toggle`; `checkboxgroup`: `value`, items / `setValue` (values) |
| `switch` (`switchctl`) | `Root{As}` > `Thumb` | `Checked`/`DefaultChecked bool`, `Name`, `Value`/`UncheckedValue`, `ReadOnly`, `FocusableWhenDisabled` | `checked` / `setChecked`, `toggle` |
| `slider` | `Root{As}` > `Control` > `Track` > `Indicator`, `Thumb{Index}` (direct children each, on `base.Slider`); `Value` after the `Control` | `Value`/`DefaultValue []float64`, `Min`, `Max`, `Step`, `LargeStep` (or `…Func`), `MinStepsBetweenThumbs`, `Orientation`, `Format`/`Locale`, `GetValueLabel`, `Name`, `ReadOnly`, `OnValueCommit`; reasons `stepKey`, `drag` (track presses and screen readers too), `imperative` | `value` (a number, or a list with several thumbs), `min`, `max`, `step` / `setValue`, `increment`, `decrement` (optional thumb index) |
| `rating` | `Root` > `Item{Index}` | `Value`/`DefaultValue float64`, `Max` (5), `AllowHalf`, `Deselectable`, `ReadOnly` (an image), `GetValueLabel(value, max)`, `OnHoverChange`, `Name`; reasons `itemPress`, `listNavigation`, `imperative` | `value`, scores as items / `setValue` (a score or its label, `"4 stars"`) |
| `form` | `Root` > fields and controls, `Submit`, `ResetButton` | `OnSubmit(values, details)`, `OnReset`, `Errors` (by name), `Controller` (`Submit`, `Reset`, `Values`, `Validate`) | `attempted` / `submit`, `reset`, `validate`; its controls add `invalid` and `validity` once shown |
| `field` | `Root` > `Label`, control, `Description`, `Error{Match}`, `Group`, `Control`; `FieldSet` > `Legend`, fields | `Label`, `Description`, `Error` (or `…Func`), `Invalid` (nil follows validation), `Required`, `Disabled`, `ReadOnly`, `Name` and the constraints `Type`, `Pattern`, `MinLength`, `MaxLength`, `Min`, `Max`, `Step`, `Validate` on Root | none of its own: the nested control is named by `Label` and gains `required`/`invalid` |
| `tabs` | `Root` > `List` > `Tab` (> `TabIcon{Mirror}`), `Indicator{FollowHover}`; `Root` > `Panel{Lazy}` | `Value`/`DefaultValue string`, `Orientation`, `Manual`, `ReadOnly` | `value`, tabs as items / `setValue` |
| `radiogroup` | `Root` > `Item` > `Indicator{KeepMounted}` | `Value`/`DefaultValue string`, `Name`, `ReadOnly`, `NoLoop` | `value`, items / `setValue` |
| `segmented` | `Root` > `Indicator{FollowHover}`, `Item` | `Value`/`DefaultValue string`, `Orientation`, `Name`, `ReadOnly` | `value`, `orientation`, items / `setValue` (cannot clear) |
| `toggle` | `Root`; `Group` > `Item{OnPressedChange}`; inside either `Icon` | `Pressed`/`DefaultPressed bool`; Group `Value`/`DefaultValue []string`, `Multiple`, `Deselectable`, `Name`, `Orientation`; both `FocusableWhenDisabled` | `toggle`: `pressed` / `toggle`, `setPressed`; `togglegroup`: `value`, items / `setValue` (values; none only with `Multiple` or `Deselectable`) |
| `toolbar` | `Root` > `Item{As}`, `Link{URL}`, `Input{As, Steps}`, `Group`, `Separator` | `Orientation`, `FocusableWhenDisabled` | its label becomes a section; an `Item` with `OnPress` is a `button`, a `Link` a `link` (`press`) |
| `collapsible` | `Root` > `Trigger`, `Content` | `Open`/`DefaultOpen bool`, `OnOpenChangeComplete`, `Size`, `PanelOf(cx)` | `open` / `setOpen`, `open`, `close`, `toggle` |
| `accordion` | `Root` > `Item{Value}` > `Header` > `Trigger`, `Content` | `Value`/`DefaultValue []string`, `Multiple`, `Collapsible`, `Size`, `Item.OnOpenChange` / `OnOpenChangeComplete`, `NewController()` (`OpenAll`, `CloseAll`, `Open`, `Close`, `Toggle`, `IsOpen`), `PanelOf(cx)` | `value`, items / `open`, `close`, `toggle`, `setValue` |
| `dialog` | `Root` > `Trigger{Payload, Shortcut}`, `Backdrop`, `Content` > `Title`, `Description`, `Close` | `Open`/`DefaultOpen`, `Modal` (modal by default, `ModalityTrapFocus`, `ModalityNone`), `Dismissible`/`OnDismissAttempt`, `NoCloseOnEscape`, `NoCloseOnBackdropPress`, `CloseOnOutsidePress`, `InitialFocus`, `FinalFocus`, `OnOpenChangeComplete`, `OnPayloadChange` | overlay; `pending`, `error` of a slow `Close` |
| `alertdialog` | as `dialog`, plus `Cancel` and `Action`; `Confirmations{Confirmer, Dialog}` | as `dialog` without the outside and backdrop options, plus `Confirm string`; `NewConfirmer(cx)` with `Confirm(Request, done)` | overlay plus `cancel`, `confirm` (press `Cancel`, `Action`); `pending`, `error` of a slow `Cancel`, `Close` or `Action` |
| `drawer` | as `dialog`, with `Content{Side}` (`SideEnd` default, `SideStart`, `SideTop`, `SideBottom`; start/end mirror in RTL) > `Handle`; `SwipeArea`; `Provider` > `Indent` | as `dialog`, plus `NoCloseOnSwipe`, `SnapPoints` (`Fraction`, `Pt`, `SnapContent`), `SnapPoint`/`DefaultSnapPoint`/`OnSnapPointChange`, `SnapController`, `ModalAbove`; `OutletOf(cx)` (`Open`, `Dragging`, `Progress`) | as `dialog`; with `SnapPoints` also `snapPoint` / `setSnapPoint` (`"35%"`, `"200pt"`, `"content"`) |
| `tooltip` | `Group` > `Root{Label}` > `Trigger{Payload}`, `Content{Side, Align, SideOffset, ...}` > `Arrow`, `Shortcut` | `Open`/`DefaultOpen`, `OpenDelay`, `CloseDelay`, `Disabled`, `Type` (`TypeDescription`, `TypeLabel`), `Shortcut`, `Toggleable`, `NoCloseOnPress`, `Controller`, `OnPayloadChange`, `OnOpenChangeComplete`; `Label` is the tooltip text | `Label` becomes the `description` (or with `TypeLabel` the missing label) of components inside `Trigger`; the `tooltip` itself shows only while open, overlay |
| `hovercard` | `Root` > `Trigger{Payload}`, `Content{Side, Align, SideOffset, ...}` > `Arrow` | as `tooltip`'s timing, plus `NoCloseOnEscape`, `NoCloseOnOutsidePress`, `Controller`, `OnPayloadChange`; Tab moves into the open card | overlay |
| `toast` | `Toaster{Manager, Toast}` > `Toast` > `Title`, `Description`, `Action`, `Cancel`, `Close` | `Manager` (`NewManager`, `Add`, `Update`, `Promise`, `Dismiss`, `Clear`), `Message` (`Type`, `Priority`, `Cancel`, `Dismissible`), `Limit`, `Duration`, `Side`, `Align`, `Expanded`, `Gap`, `Shortcut`, `SwipeDirections`, `NoSwipe`, `StateOf(cx)`, `StackOf(cx)` | `toaster`: `count`, toasts as items / `act`, `dismiss`, `clear`; each `toast`: `description`, `type`, `action`, `cancel`, `pending`, `error` / `act`, `cancel`, `dismiss` |
| `popover` | `Root` > `Trigger{Payload, Shortcut, OpenOnHover, Delay, CloseDelay}`, `Content{Side, Align, SideOffset, AlignOffset, CollisionPadding, Anchor, ArrowPadding, Presentation}` > `Arrow`, `Title`, `Description`, `Close{ReturnValue, OnAction}` | `Open`/`DefaultOpen`, `Modal` (none by default), `Dismissible`/`OnDismissAttempt`, `NoCloseOnEscape`, `NoCloseOnOutsidePress`, `InitialFocus`, `FinalFocus`, `OnOpenChangeComplete`, `OnPayloadChange` | overlay |
| `menu` | `Root` > `Trigger{Payload, Shortcut}` or `ContextTrigger{Payload}`, `Content{...as popover}` > `Arrow`, `Item{Value, OnSelect, OnAction, KeepOpen, Destructive, Shortcut}`, `CheckboxItem`, `RadioGroup` > `RadioItem`, `Separator`, `Group` > `GroupLabel`, `Sub` > `SubTrigger`, `SubContent`, `Entries`; inside items `ItemIndicator`, `ItemIcon`, `Shortcut` | `Open`/`DefaultOpen`, `OnSelect`, `Items []Entry`, `NoWrap`, `Modal`, `Dismissible`/`OnDismissAttempt`, `FinalFocus`, `OnOpenChangeComplete`, `OnPayloadChange`; `CheckboxItem` `Checked`/`DefaultChecked`, `CloseOnSelect`; `RadioGroup` `Value`/`DefaultValue`; `Sub` `Open`, `OpenDelay` | overlay, items plus `activate` (value or label, submenu items too); each `Sub` a `menu`; `CheckboxItem` a `checkbox` (`checked` / `setChecked`, `toggle`); `RadioGroup` a `radiogroup` (`value` / `setValue`) |
| `menubar` | `Root` > `menu.Root`s | `Orientation`, `NoLoop`, `FocusableWhenDisabled` | `orientation`, `open`, `active`, menus as items / `open`, `close`; pushes section so items inside menus work via `Reveals` |
| `navigationmenu` | `Root` > `List` > `Item{Value}` > `Trigger{ClickOnly}`, `Content`, `Link{URL, Current, CloseOnSelect}` (> `LinkIcon{Mirror}`), `Indicator{FollowHover}`; `Root` > `Viewport` | `Value`/`DefaultValue string`, `Orientation`, `Delay`, `CloseDelay`, `ClickOnly`, `NoCloseOnEscape`, `NoCloseOnOutsidePress`, `OnOpenChangeComplete`, `Controller`, `ViewportOf(cx)` | `value`, `open`, `orientation`, items / `setValue`, `open`, `close`; `Link` is a `link` (`current` / `press`) reached through `Reveals` |
| `listbox` | `Root[K]` > `Option[K]{Value}` (> `ItemIndicator`, `ItemIcon`), `Group` > `GroupLabel`, `VirtualList[K]{Row, Heading}` | `Value`/`DefaultValue []K`, `Multiple`, `Orientation`, `VirtualFocus`, `Deselectable`, `ReadOnly`, `PageSize`, `Items`, `OnLoadMore`, `Loop`, `Format` | `value`, `orientation`, items / `setValue`, `toggle`, `clear` |
| `combobox` | `Root[K]{Items}` > `Label`, `Input`, `Trigger`, `Clear`, `Value[K]`, `Chips[K]` > `Chip[K]` > `ChipRemove`, `ChipsOverflow`, `Content{Presentation}` > `Status`, `Empty`, `SelectAll`, `Create`, `List[K]{Row, Heading}` or `VirtualList[K]` > `Option[K]` (> `ItemText`, `ItemIndicator`), `GroupLabel` | `Value []K`, `InputValue`, `Open`, `Multiple`, `MaxSelected`, `KeepQuery`, `AllowCustomValue`, `FilterMode`, `Score`, `Filter`, `NoFilter`, `Highlight`, `EmptyItems`, `OnCreate`, `Loading`, `Error`, `OnLoadMore` | `value`, `inputValue`, `open`, `loading`, `error`, items / `setValue`, `toggle`, `clear`, `selectAll`, `create` |
| `tree` | `Root[K]` > `Item[K]{Value}` > `Toggle`, `ItemCheckbox`, `Group` > `Item[K]` ...; or `Root[K]{Items, RenderItem}` | `Value`/`DefaultValue []K`, `Multiple`/`Mode` (`SelectNone`), `Expanded`/`DefaultExpanded []K`, `Checkable`, `Checked`/`DefaultChecked []K`, `CheckStrategy`, `Current`, `OnAction`, `ExpandOnPress`, `Items`, `RenderItem`, `HasChildren`, `LoadChildren`, `Controller` (`tree.NewController`), `OnMove`, `Scroll`, `Format` | `value`, `expanded`, `checked`, `current`, `pending`, `loading`, `loadFailed`, items / `setValue`, `toggle`, `clear` (not with `SelectNone`), `expand`, `collapse`, `expandAll`, `collapseAll`, `check`, `setChecked` (with `Checkable`), `activate` (with `OnAction`), `move` (with `OnMove`) |
| `command` | `Root` > `Input`, `Status`, `List` > `Empty`, `Page{Value}` > `Group` > `Item{Value, Keywords, Shortcut, Page, OnSelect, OnAction}` > `ItemIcon`, `ItemText`, `Shortcut`, and `Separator`; `Entries` or `VirtualList` render `Root.Items`; `Dialog{Shortcut}` holds `dialog` parts with a `Root` in `dialog.Content` | `Value` (highlight), `Query`, `Pages`, `FilterMode` (fuzzy), `Score`, `NoAutoHighlight`, `NoLoop`, `OnSelect`, `OnAction`, `Items` / `EmptyItems`, `Loading`, `Error`, `OnLoadMore`; `Dialog`: `Open`, `Shortcut` (`mod+k`), `NoCloseOnSelect` | `query`, `value`, `pages`, `pending` / `error`, every command on every page as items / `run` (value, label or `Page > Group > Label`; works while the `Dialog` is closed and waits for a slow action), `back` |
| `progress` | `Root` > `Label`, `Track` > `Indicator`, `Value` | `Value func() float64` (nil or NaN: indeterminate; raw value kept while fill clamps), `Max`, `Locale`, `GetValueLabel`, `ValueText`, `StateOf(cx)` (`Value`, `Max`, `Fraction`, `Status`: `Indeterminate`/`Progressing`/`Complete`, `ValueText`) | `value`, `max`, `fraction`, `valueText`, `indeterminate`, `status` / none |
| `meter` | `Root` > `Label`, `Track` > `Indicator`, `Value` | `Value func() float64` (raw value kept while fill clamps), `Min`, `Max`, `Low`/`High`/`Optimum *float64`, `Locale`, `GetValueLabel`, `ValueText`, `StateOf(cx)` (`Value`, `Min`, `Max`, `Fraction`, `Level`, `ValueText`) | `value`, `min`, `max`, `fraction`, `low`, `high`, `optimum`, `valueText`, `level` / none |
| `pagination` | `Root` > `First`, `Previous`, `Pages{Item}` > `Page{Page}`, `Ellipsis`, `Next`, `Last` | `Page`/`DefaultPage int`, `Count func() int` or `Total func() int` + `PageSize`, `Siblings`, `Boundaries`, `OnNavigate` (link-like `RoleLink`), `Controller` (`pagination.NewController`: `First`, `Last`, `Next`, `Previous`, `Page`, `Count`) | `page`, `count` / `setPage` (number), `next`, `previous`, `first`, `last` |
| `calendar` | `Root` > `Previous`, `Heading{Offset}`, `Next`, `MonthSelect`, `YearSelect`, `Grid{Offset, Row, Weekday, Day}` > `Weekday`, `Day` (on `base.Calendar` and its parts) | `Mode` (`Single`, `Multiple`, `Range`), `Value`/`DefaultValue []date.ISODate`, `Deselectable`, `Month`/`DefaultMonth`/`OnMonthChange`, `Months`, `PageBy` (`PageVisible`, `PageSingle`), `Min`/`Max`, `Unavailable []Matcher` (`On`, `Between`, `DaysOfWeek`, `Before`, `After`, any `func(date.ISODate) bool`), `MinDays`/`MaxDays`, `AllowUnavailable`, `ReadOnly`, `Locale`, `WeekStartsOn` (1 Monday … 7 Sunday), `WeekdayFormat`, `FixedWeeks`, `ShowOutsideDays`, `Today`, `TimeZone`, `Name`, `Controller` (`calendar.NewController`: `Value`, `SetValue`, `Month`, `SetMonth`, `Next`, `Previous`, `Select`), `StateOf(cx)` inside `Grid.Day` | `value` (ISO dates), `month` (`YYYY-MM`), `mode` / `select` (a date, or a range's start and end), `setValue`, `clear`, `setMonth`, `next`, `previous` |
| `separator` | `Root` | `Orientation`, `Decorative` | not registered |
| `avatar` | `Root` > `Image{OnStatusChange}` (its `View` is a `core.Image`), `Fallback{Delay}` | `StateOf(cx)` (`Status`: `StatusIdle`/`StatusLoading`/`StatusLoaded`/`StatusError`, `Shown`) | `status`, `shown` / none |
| `scrollarea` | `Root` > `Viewport{Both}` (its `View` is a `core.Scroll`) > `Content`; `Scrollbar{Orientation, ForceMount}` > `Thumb`; `Corner`; `ScrollToEnd` | `Type` (`TypeHover` default, `TypeScroll`, `TypeAuto`, `TypeAlways`), `ScrollHideDelay`, `StickToEnd`, `Animated`, `NewController()` (`ScrollToStart`, `ScrollToEnd`, `ScrollTo`, `State`), `StateOf(cx)` (`Offset`, `Progress(o)`, `Overflow(o)`, `AtStart(o)`, `AtEnd(o)`, `Scrolling`, `Hovering`, `Following`) | `progress`, `overflow`, `atStart`, `atEnd`, `following` / `scrollToStart`, `scrollToEnd`, `scrollTo` (0 to 1) |
| `resizable` | `Root` > `Panel{ID, DefaultSize, MinSize, MaxSize, Collapsible, CollapsedSize, OnCollapsedChange}`, `Handle{TakesRoom, Thickness}` | `Layout`/`DefaultLayout []float64` (percent), `OnLayoutChange`, `OnLayoutCommit`, `Orientation`, `AutoSaveID`, `Step`, `LargeStep` (points), `NewController()` (`Layout`, `SetLayout`, `Resize`, `Collapse`, `Expand`, `Collapsed`), `PanelOf(cx)` (`Size`, `Collapsed`); sizes are `Percent(v)` or `Points(v)` | `layout`, `orientation`, `collapsed`, panels as items / `setLayout`, `resize` (panel, percent), `collapse`, `expand` |
| `numberinput` | `Root` > `ScrubArea` > `ScrubAreaCursor`; `Group` > `Input`, `Increment`, `Decrement` | `Value`/`DefaultValue float64` (NaN is empty), `Min`, `Max`, `Step`, `LargeStep`, `SmallStep` (Alt), `Format`, `Wheel`; `ScrubArea.PixelsPerStep`, `Orientation` | `value`, `min`, `max`, `step`, `scrubbing` / `setValue`, `increment`, `decrement`, `clear` |
| `passwordinput` | `Root` > `Input`, `Toggle`, `CapsLock` | `Value string`, `Visible`/`DefaultVisible bool`, cancelable `OnVisibleChange`, `OnCapsLockChange`, `CapsLockOf`; re-hides on submit, reset and window hide | secret; `visible`, `capsLock` / `setValue`, `clear`, `setVisible` |
| `otpinput` | `Root` > `Group`, `Separator`, `Slot{Index}`, `Caret{Index}` | `Length`, `Value string`, `Pattern` (`PatternDigits`/`PatternLetters`/`PatternAlphanumeric`), `Accept`, `OnValueCommit` (when complete), `OnComplete`, `SlotStateOf`, `Masked`, `Public`; Mod+Z undo/redo | secret unless `Public`; `length`, `complete` / `setValue`, `clear` |
| `tokeninput` | `Root` > `List{Row}` > `Token` > `Remove`; `Input` | `Value []string`, `Delimiters`, `Validate`, `AllowDuplicates`, `Max`, `Codec` (`DelimitedCodec`), `Deletion` (`DeleteSelect`/`DeleteWhole`/`DeleteRevert`), `SubmitShortcut` (`SubmitEnter`/`SubmitModEnter`), `Resolve` (pending/unresolved), `Announce`, `TokenInfoOf`, `HostOf`; Mod+Z undo/redo | `value`, `pending`, `unresolved` / `setValue`, `add`, `remove`, `clear` |
| `triggermenu` | `Root{Triggers}` > `Input`, `Hint{Text}`, `Content` > `Status{Text}`, `Empty`, `List{Row, Heading, Separator}` > `Item{Value, OnSelect}` (> `ItemIcon{Mirror}`, `ItemText`), `Group`, `GroupLabel`, `Separator` | `Trigger{Char, Boundary, Spaces, Pattern, MaxLength, Items, ItemsFunc, Load, Filter, FilterFunc, Insert, After}`, `Suggestion{Value, Label, Keywords, Disabled, Group, After, Args}`, `Arg{Name, Hint, Required, Items, Load, AllowCustomValue}`, `Value`/`DefaultValue string`, `OnOpenChange`, `OnQueryChange`, `OnSelect`, `Resolve`, `OnSubmit`, `NoAutoHighlight`, `Loop`, `Shortcut`, `Dismissible`, `Loading`, `Error`, `Debounce`, `Controller` (`NewController`) | `value` (not inside a `tokeninput`), `open`, `trigger`, `query`, `argument`, `loading`, `error`, `pending`, suggestions as items / `setValue`, `open`, `close`, `select` (value or label, then a command's arguments), `insert` |
| `imagecropper` | `Root` > `Viewport` > `Image`, `Selection` > `Grid{Lines, Line}`, `Handle{Position}`; `Zoom{Out}`, `Rotate{CounterClockwise}`, `Flip{Vertical}` | `Crop`/`DefaultCrop image.Region`, `OnCropChange`, `OnCropCommit`, `ImageSize`, `Mode` (`ModeBox`/`ModeFrame`), `AspectRatio`, `Shape`, `MinWidth`/`MinHeight`, `MaxZoom`, `ZoomStep`, `Step`, `Padding`, `Text` (`CropText`), `Controller` (`imagecropper.NewController`: `Crop`, `SetCrop`, `Zoom`, `SetZoom`, `Rotate`, `Flip`, `Reset`, `CropImage`) | `crop`, `zoom`, `mode`, `shape`, `aspectRatio` / `setCrop`, `setZoom`, `rotate`, `flip`, `reset` |
| `fileinput` | `Root` > `Trigger{Capture}`, `Dropzone{Target, Paste}`, `List{Row, Horizontal}` > `Item` > `ItemRemove` | `Value []File`, `Accept`, `Multiple`, `Directory`, `MaxFiles`, `MaxSize`, `MinSize`, `Validate`, `OnReject`, `Announce`, `Picker`, `Controller` (`fileinput.NewController`: `Add`, `Remove`, `Clear`, `Open`, `Dragging`, `Rejections`), `StatusOf`, `FormatFileSize`, `RelativePath` | `value` (relative paths), `rejected`, `loading`, files as items / `remove`, `clear` |

## A settings screen

Field, section, tabs with a radio group, and a switch in an inactive panel that agents can still reach:

```go
func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

// Settings is a screen built only from shipped components.
func Settings(cx *core.Scope) core.Node {
	name := core.NewSignal(cx, "")
	tab := core.NewSignal(cx, "general")
	plan := core.NewSignal(cx, "free")
	alerts := core.NewSignal(cx, false)
	return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
		agent.Section{Label: "Project", Children: []core.Node{
			field.Root{
				Label:    "Project name",
				Error:    "A project needs a name.",
				Required: func() bool { return true },
				Invalid:  func() bool { return name.Get() == "" },
				View: core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
					field.Label{},
					nsgoui.Input{TestID: "name", Value: name.Get, OnChange: name.Set},
					field.Error{},
				}},
			},
		}},
		tabs.Root{
			Value:         tab.Get,
			OnValueChange: func(v string, _ *primitive.Details) { tab.Set(v) },
			View: core.View{Label: "Settings", Children: []core.Node{
				tabs.List{View: core.View{Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
					tabs.Tab{Value: "general", View: core.View{TestID: "tab-general", Label: "General", Children: text("General")}},
					tabs.Tab{Value: "alerts", View: core.View{TestID: "tab-alerts", Label: "Alerts", Children: text("Alerts")}},
				}}},
				tabs.Panel{Value: "general", View: core.View{Children: []core.Node{
					radiogroup.Root{
						Value:         plan.Get,
						OnValueChange: func(v string, _ *primitive.Details) { plan.Set(v) },
						View: core.View{Label: "Plan", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
							radiogroup.Item{Value: "free", View: core.View{TestID: "plan-free", Label: "Free", Children: text("Free")}},
							radiogroup.Item{Value: "pro", View: core.View{TestID: "plan-pro", Label: "Pro", Children: text("Pro")}},
						}},
					},
				}}},
				tabs.Panel{Value: "alerts", View: core.View{TestID: "panel-alerts", Children: []core.Node{
					nsgoui.Switch{TestID: "email-alerts", Label: "Email alerts", Checked: alerts.Get, OnChange: alerts.Set},
				}}},
			}},
		},
	}}
}
```

## Overlays and pickers

Overlay Roots take `Label` and `Children`. `listbox` and `combobox` are generic over the key (`[string]` here). `combobox.Content` takes a `core.Overlay`, and `combobox.List` builds one row per matching item through `Row`:

```go
func Pickers(cx *core.Scope) core.Node {
	renameOpen := core.NewSignal(cx, false)
	newName := core.NewSignal(cx, "")
	lastAction := core.NewSignal(cx, "")
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		dialog.Root{
			Label:        "Rename project",
			Open:         renameOpen.Get,
			OnOpenChange: func(open bool, _ *primitive.Details) { renameOpen.Set(open) },
			Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "rename", Children: text("Rename…")}},
				dialog.Backdrop{View: core.View{Style: core.Style{Background: core.RGBA(0x000000, 0.4)}}},
				dialog.Content{View: core.View{TestID: "rename-dialog", Style: core.Style{Width: core.Pt(320), Gap: 8}, Children: []core.Node{
					dialog.Title{View: core.View{Children: text("Rename project")}},
					nsgoui.Input{Label: "New name", Value: newName.Get, OnChange: newName.Set},
					dialog.Close{View: core.View{TestID: "rename-done", Children: text("Done")}},
				}}},
			},
		},
		menu.Root{
			Label:    "Actions",
			OnSelect: func(v string, _ *primitive.Details) { lastAction.Set(v) },
			Children: []core.Node{
				menu.Trigger{View: core.View{TestID: "actions", Children: text("Actions ▾")}},
				menu.Content{Side: behavior.SideBottom, Align: core.AlignStart, View: core.View{TestID: "actions-menu", Children: []core.Node{
					menu.Item{Value: "duplicate", View: core.View{TestID: "duplicate", Label: "Duplicate", Children: text("Duplicate")}},
					menu.Separator{},
					menu.Item{Value: "archive", View: core.View{TestID: "archive", Label: "Archive", Children: text("Archive")}},
				}}},
			},
		},
		listbox.Root[string]{
			DefaultValue: []string{"us"},
			View: core.View{TestID: "region", Label: "Region", Children: []core.Node{
				listbox.Option[string]{Value: "us", View: core.View{TestID: "region-us", Label: "US East", Children: text("US East")}},
				listbox.Option[string]{Value: "eu", View: core.View{TestID: "region-eu", Label: "EU West", Children: text("EU West")}},
			}},
		},
		combobox.Root[string]{
			Items: []combobox.Item[string]{{Value: "go", Label: "Go"}, {Value: "rust", Label: "Rust"}, {Value: "zig", Label: "Zig"}},
			View: core.View{Label: "Language", Children: []core.Node{
				combobox.Input{View: core.Input{TestID: "language", Placeholder: "Search"}},
				combobox.Content{View: core.Overlay{TestID: "language-popup", Placement: core.PlaceBottom, Children: []core.Node{
					combobox.Empty{View: core.View{Children: text("No match")}},
					combobox.List[string]{Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
						it := item()
						return combobox.Option[string]{Value: it.Value, View: core.View{TestID: "language-" + it.Value, Children: text(it.Label)}}
					}},
				}}},
			}},
		},
	}}
}
```

## Controllers and shared overlays

Rows that each open the same overlay pass their row as `Trigger.Payload`, and the content reads it from the overlay's `Controller`. `Controller.Open(payload, done)` opens it from anywhere — a button, a shortcut, a server push — and `done` hears how it closed: `Result.Reason` (`ReasonClosePress`, `ReasonEscapeKey`, `ReasonSelect` for an alert dialog's Action, ...) and the `ReturnValue` of the part that closed it. Value components take a `primitive.NewStateController[T]()` the same way:

```go
// Files lists files whose Delete buttons share one confirm dialog: each
// Trigger passes its file as the payload, and the content reads it back.
func Files(cx *core.Scope, deleted *[]string) core.Node {
	confirm := alertdialog.NewController()
	var rows []core.Node
	for _, name := range []string{"notes.txt", "plan.md"} {
		rows = append(rows, alertdialog.Trigger{Payload: name, View: core.View{TestID: "delete-" + name, Children: text("Delete " + name)}})
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		alertdialog.Root{Label: "Delete file", Controller: confirm, Children: append(rows,
			alertdialog.Backdrop{},
			alertdialog.Content{View: core.View{TestID: "confirm-delete", Children: []core.Node{
				alertdialog.Title{View: core.View{Children: []core.Node{core.Text{ContentFunc: func() string {
					return fmt.Sprintf("Delete %v?", confirm.Payload())
				}}}}},
				alertdialog.Cancel{View: core.View{Children: text("Keep")}},
				alertdialog.Action{ReturnValue: true, View: core.View{TestID: "confirm", Children: text("Delete")}},
			}}},
		)},
		nsgoui.Button{Label: "Delete all", Text: "Delete all", OnPress: func() {
			// Open from anywhere and hear how it closed.
			_ = confirm.Open("every file", func(r alertdialog.Result) {
				if r.ReturnValue == true {
					*deleted = append(*deleted, "every file")
				}
			})
		}},
	}}
}
```

## Popup options

Every overlay shares one kernel, so the same options mean the same thing on each:

- **Modality** (`Modal`): `behavior.ModalityModal` makes the page inert — an invisible layer takes its presses, wheel and touches unless a `Backdrop` is mounted, and a press on it is a backdrop press — and keeps the focus inside; `ModalityTrapFocus` only keeps Tab inside, a press outside still closing; `ModalityNone` leaves the page usable. Dialogs, alert dialogs and drawers are modal by default, popovers and menus not.
- **Dismissal:** `Dismissible: func() bool` returning false refuses Escape, back, outside and backdrop presses and swipes, each reported to `OnDismissAttempt(reason)`; `Close` parts, triggers, the `Controller` and agents still close. A non-modal dialog closes on a press outside only with `CloseOnOutsidePress`.
- **Focus:** `InitialFocus` and `FinalFocus` return the Ref to focus as it opens and closes; a nil Ref leaves the focus where it is. Opened by a touch, a dialog or popover focuses its panel instead, so no software keyboard comes up.
- **Placement** (`popover`, `menu`, `tooltip`, `hovercard` `Content`): `Side` (`SideTop`, `SideRight`, `SideBottom`, `SideLeft`, logical `SideStart`/`SideEnd`), `Align`, `SideOffset`, `AlignOffset` and `CollisionPadding`; the content flips to the opposite side when there is no room. `Anchor` places it against another Ref, `behavior.AnchorPoint(p)` or `behavior.AnchorRect(b)` instead of the trigger. The content closes for `ReasonAnchorHidden` once its anchor unmounts or leaves the window.
- **Arrow:** an `Arrow` part inside the content lies outside its edge facing the anchor, kept `ArrowPadding` off the corners, and shows `data-clamped` when it cannot point at the anchor's center.
- **Presentation** (`popover`, `menu`): `PresentSheet` lays the content along the window's bottom over an inert page, closed by a swipe down; `PresentAuto` does so on small touch screens.
- **Nesting:** an overlay rendered inside another's content is its child: it closes with its parent, Escape closes the topmost only, and the parent shows `data-nested-open` while the child shows `data-nested`.
- **Growing panels** (`collapsible`, `accordion` `Content`): give the content `Style.Transition` with `core.TransitionLayout` (or a transition class) and it grows open from zero height and shrinks closed, shown until the transition ends, with `data-starting-style` / `data-ending-style` like overlay panels; closing it with the focus inside sends the focus to its trigger, and `collapsible.Root.OnOpenChangeComplete(open)` or `accordion.Item.OnOpenChangeComplete(open)` runs once it settles. `Size: behavior.PanelWidth` animates the width instead; `PanelOf(cx)` gives the parts inside its `Height()`, `Width()`, `Measured()` and `Phase()` to drive an animation of your own.
- **Motion:** the panel shows `data-starting-style` on the frame it opens and `data-ending-style` while it closes; with a `transition-*`, `duration-*` or `animate-*` class (or `Style.Transition`) it stays shown until that transition ends, then `OnOpenChangeComplete(open)` runs.
- **Triggers:** `Trigger.Shortcut` toggles the overlay on a key chord, focus returning where it was; `OnPayloadChange(payload, details)` runs before a trigger or the controller switches the payload and can cancel it.
- **Parts' state:** `popover.StateOf(cx)` (and `dialog.StateOf`, `menu.StateOf`, ...) inside the Root returns a `primitive.PopupState`: `Phase()`, `Position()` (resolved `Side` and `Align`, `AvailableWidth`/`AvailableHeight`, `AnchorWidth`/`AnchorHeight`, `TransformOrigin`, `ArrowOffset`), `StackIndex()`, `Nested()`, `NestedOpen()` and `Sheet()`, all tracked. The panel also shows `data-side-*` and `data-align-*`.

```go
// Editor holds a filter popover with an arrow, a share menu that becomes a
// sheet on phones, and a dialog that refuses to be dismissed while there
// are unsaved changes and opens a confirm dialog nested in it.
func Editor(cx *core.Scope, dirty func() bool, attempts *[]string) core.Node {
	return core.View{Style: core.Style{Gap: 8, Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
		popover.Root{Label: "Filters", Modal: behavior.ModalityTrapFocus, Children: []core.Node{
			popover.Trigger{Shortcut: "mod+f", View: core.View{TestID: "filters", Children: text("Filters")}},
			popover.Content{Side: behavior.SideEnd, Align: core.AlignStart, SideOffset: 8, CollisionPadding: 8, ArrowPadding: 6,
				View: core.View{TestID: "filters-panel", Class: "transition-opacity duration-150 data-starting-style:opacity-0 data-ending-style:opacity-0",
					Children: []core.Node{
						popover.Arrow{View: core.View{Class: "size-2 bg-white data-clamped:hidden"}},
						popover.Close{View: core.View{Children: text("Done")}},
					}}},
		}},
		menu.Root{Label: "Share", Children: []core.Node{
			menu.Trigger{View: core.View{TestID: "share", Children: text("Share")}},
			menu.Content{Presentation: behavior.PresentAuto, View: core.View{TestID: "share-menu", Children: []core.Node{
				menu.Item{Value: "link", View: core.View{Label: "Copy link", Children: text("Copy link")}},
			}}},
		}},
		dialog.Root{Label: "Edit", Dismissible: func() bool { return !dirty() },
			OnDismissAttempt: func(r behavior.Reason) { *attempts = append(*attempts, r.String()) },
			Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "edit", Children: text("Edit")}},
				dialog.Backdrop{},
				// data-nested-open: dims the dialog while the confirm is open.
				dialog.Content{View: core.View{TestID: "edit-panel", Class: "data-nested-open:opacity-50", Children: []core.Node{
					dialog.Root{Label: "Discard changes", Children: []core.Node{
						dialog.Trigger{View: core.View{TestID: "discard", Children: text("Discard…")}},
						dialog.Content{View: core.View{TestID: "discard-panel", Children: []core.Node{
							dialog.Close{View: core.View{TestID: "keep", Children: text("Keep editing")}},
						}}},
					}},
					dialog.Close{View: core.View{TestID: "save", Children: text("Save")}},
				}}},
			}},
	}}
}
```

## Tooltips and cards

- **Tooltip text:** `tooltip.Root.Label` describes the trigger by default (`TypeDescription`): screen readers read it after the trigger's name and agents as its `description`. `Type: tooltip.TypeLabel` makes it the name of an icon button instead, and of the agent components inside the `Trigger` that have no label.
- **Shortcut hint:** `Root.Shortcut` (`"mod+b"`) is shown by a `tooltip.Shortcut` part inside the `Content` as the platform writes it (⌘B, Ctrl+B) and read with the text — as the trigger's description with `TypeLabel`, else after the text in parentheses. It is a hint: bind the key yourself.
- **Pressing the trigger** closes a tooltip and keeps it closed while the pointer stays; `NoCloseOnPress` leaves it open. `Toggleable` makes a press open and close it (`ReasonTriggerPress`), so a tap opens it on touch screens, where nothing hovers; a tap outside or Escape closes it.
- **Shared triggers** (`tooltip`, `hovercard`): several `Trigger{Payload}` share one Root, which renders no element, so it can wrap a whole row or list. The overlay opens beside the trigger the pointer or focus came to, moves to the next at once while open (focus moving between them keeps it open), and the `Content` reads `Root.Controller.Payload()`; `OnPayloadChange` can refuse a payload. Inside a `tooltip.Group` the next tooltip or card opens without its delay.
- **Hover cards and the keyboard:** the card follows the view rendered right before its `Content` in the Tab order, so Tab from the trigger moves into the open card, which stays open while the focus is inside and closes as the focus leaves both; with shared triggers Tab moves the card along them and into it after the last. Escape inside the card closes it and gives the focus back.
- **Popover on hover:** `popover.Trigger{OpenOnHover: true, Delay, CloseDelay}` opens the popover after the pointer rests on the trigger (600 ms, at once when negative) without moving the focus, and closes it `CloseDelay` (300 ms) after the pointer leaves both trigger and content; a press on the trigger then keeps it open. `Title` names the content, `Description` adds supporting text, and any number of `Close` parts return their own `ReturnValue`, an `OnAction` closing only once it succeeds.

```go
// Formatting is an icon button its tooltip names, with its shortcut, a
// row of alignment buttons sharing one tooltip, a popover the pointer
// opens, and one hover card for a list of people.
func Formatting(cx *core.Scope, people []string) core.Node {
	align := tooltip.NewController()
	icon := func(id, glyph string) core.View {
		return core.View{TestID: id, Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text(glyph)}
	}
	card := hovercard.NewController()
	var handles []core.Node
	for _, p := range people {
		handles = append(handles, hovercard.Trigger{Payload: p, View: core.View{TestID: p, Role: core.RoleLink, Label: "@" + p, OnPress: func(core.PressEvent) {}, Children: text("@" + p)}})
	}
	return core.View{Style: core.Style{Gap: 8, Padding: core.All(40)}, Children: []core.Node{
		tooltip.Group{Children: []core.Node{
			core.View{Class: "flex-row gap-1", Children: []core.Node{
				// The text names the icon button; Shortcut shows ⌘B or Ctrl+B.
				tooltip.Root{Label: "Bold", Type: tooltip.TypeLabel, Shortcut: "mod+b", Children: []core.Node{
					tooltip.Trigger{View: icon("bold", "B")},
					tooltip.Content{View: core.View{TestID: "bold-tip", Children: []core.Node{
						tooltip.Arrow{View: core.View{Class: "size-2 bg-black"}},
						core.Text{Content: "Bold "},
						tooltip.Shortcut{},
					}}},
				}},
				// One tooltip moves along the buttons, reading their payload.
				tooltip.Root{Label: "Alignment", Type: tooltip.TypeLabel, Controller: align, Children: []core.Node{
					tooltip.Trigger{Payload: "Align left", View: icon("left", "⇤")},
					tooltip.Trigger{Payload: "Align right", View: icon("right", "⇥")},
					tooltip.Content{View: core.View{TestID: "align-tip", Children: []core.Node{
						core.Text{ContentFunc: func() string { s, _ := align.Payload().(string); return s }},
					}}},
				}},
			}},
		}},
		// A tap opens it on touch screens, where nothing hovers.
		tooltip.Root{Label: "Synced a minute ago", Toggleable: true, Children: []core.Node{
			tooltip.Trigger{View: icon("sync", "ⓘ")},
			tooltip.Content{View: core.View{TestID: "sync-tip", Children: text("Synced a minute ago")}},
		}},
		popover.Root{Label: "Release notes", Children: []core.Node{
			popover.Trigger{OpenOnHover: true, Delay: 300 * time.Millisecond, View: core.View{TestID: "notes", Children: text("Notes")}},
			popover.Content{View: core.View{TestID: "notes-panel", Children: []core.Node{
				popover.Title{View: core.View{Children: text("v0.5")}},
				popover.Description{View: core.View{Children: text("What changed")}},
				popover.Close{ReturnValue: "read", View: core.View{Children: text("Got it")}},
				popover.Close{View: core.View{Children: text("Later")}},
			}}},
		}},
		hovercard.Root{Label: "Profile", Controller: card, Children: []core.Node{
			core.View{Class: "flex-row gap-2", Children: handles},
			// Tab from the last person moves into the card.
			hovercard.Content{View: core.View{TestID: "card", Children: []core.Node{
				core.Text{ContentFunc: func() string { s, _ := card.Payload().(string); return "Profile of " + s }},
				core.View{TestID: "follow", Role: core.RoleButton, Label: "Follow", OnPress: func(core.PressEvent) {}, Children: text("Follow")},
			}}},
		}},
	}}
}
```

## Menus

- **Items:** `Item` runs `OnSelect` and closes the menu (`KeepOpen` keeps it); `CheckboxItem` and `RadioItem` (inside a `RadioGroup`) toggle and choose and keep it open unless `CloseOnSelect`. `ItemIndicator` shows inside them only while checked, `ItemIcon` is decorative, `Shortcut` shows the item's `Shortcut` as the platform writes it, and `Destructive` adds `data-destructive`. `GroupLabel` names its `Group` or `RadioGroup`.
- **Submenus:** a `Sub` holds a `SubTrigger` item and its `SubContent`. Resting the pointer on the trigger for 100 ms (`Sub.OpenDelay`), a press, Enter, Space or Right (Left in RTL) opens it, the keys focusing its first item; Left (Right in RTL) and Escape close it alone. The pointer may cross the trigger's siblings diagonally toward the submenu without closing it (`behavior.SafeArea`). In a sheet the submenu takes its parent's place.
- **Context menus:** a `ContextTrigger` area opens the menu at the pointer on a secondary click (`ReasonContextMenu`) or a long press (`ReasonLongPress`), and along the area on Shift+F10 while the focus is inside; presses inside the area stay its own.
- **Data:** `Root.Items []menu.Entry` declares items, separators and submenus; an `Entries{Item, Separator, Sub}` part inside `Content` renders them. Their `Shortcut`s work while the menu is closed, and agents activate them even when nothing renders them.
- **Slow items:** `Item.OnAction` keeps the menu open and the item pending until it succeeds; a failure leaves the menu open in the error state.

```go
// FileList is a row whose context menu has a submenu, a toggle, a choice
// of sort order and a delete that finishes later.
func FileList(cx *core.Scope, hidden *core.Signal[bool], sort *core.Signal[string], remove primitive.AsyncAction) core.Node {
	row := func(id, label string, more ...core.Node) core.View {
		return core.View{TestID: id, Label: label, Class: "flex-row gap-2 data-destructive:text-red-600",
			Children: append([]core.Node{core.Text{Content: label}}, more...)}
	}
	check := menu.ItemIndicator{View: core.View{Children: text("✓")}}
	return menu.Root{Label: "File actions", Children: []core.Node{
		// A secondary click, a long press or Shift+F10 opens the menu.
		menu.ContextTrigger{View: core.View{TestID: "file", Children: text("Report.pdf")}},
		menu.Content{View: core.View{TestID: "file-menu", Children: []core.Node{
			menu.Sub{Children: []core.Node{
				menu.SubTrigger{View: row("open-with", "Open with")},
				menu.SubContent{View: core.View{TestID: "apps", Children: []core.Node{
					menu.Item{Value: "preview", View: row("preview", "Preview")},
					menu.Item{Value: "browser", View: row("browser", "Browser")},
				}}},
			}},
			menu.Separator{},
			menu.CheckboxItem{Value: "hidden", Checked: hidden.Get, OnCheckedChange: func(v bool, _ *primitive.Details) { hidden.Set(v) },
				View: row("show-hidden", "Show hidden files", check)},
			menu.RadioGroup{Value: sort.Get, OnValueChange: func(v string, _ *primitive.Details) { sort.Set(v) }, View: core.View{Children: []core.Node{
				menu.GroupLabel{View: core.View{Children: text("Sort by")}},
				menu.RadioItem{Value: "name", View: row("by-name", "Name", check)},
				menu.RadioItem{Value: "date", View: row("by-date", "Date", check)},
			}}},
			menu.Separator{},
			// Pending until remove calls done; the menu then closes.
			menu.Item{Value: "delete", Destructive: true, OnAction: remove, Shortcut: "mod+backspace",
				View: row("delete", "Delete", menu.Shortcut{})},
		}}},
	}}
}
```

## Menubar and navigation menu

- **Menubar:** `menubar.Root` wraps `menu.Root` children behind a single Tab stop that remembers the last focused trigger. In horizontal orientation (default), Left/Right (mirrored in RTL) and Home/End move between triggers, Down/Up open a menu at its first/last item, Left/Right inside an open menu switch to the adjacent menu (respecting submenus), and hovering another trigger while a menu is open switches immediately. Set `Orientation: primitive.Vertical` for a vertical menubar (Up/Down between triggers, Right opens, Left closes) and `NoLoop` to stop at the ends. Its label becomes an agent section so items inside closed menus are reached through `Reveals`.
- **Navigation menu:** `navigationmenu.Root` (`RoleNavigation`) follows the disclosure-navigation pattern: every top-level `Trigger` and `Link` in `List` > `Item` is a Tab stop, Enter/Space/press toggles `Content`, and Escape closes it returning focus to `Trigger`. Hovering a `Trigger` opens after `Delay` (default 200ms), switches immediately between triggers while open, and closes after `CloseDelay` (default 300ms); set `ClickOnly` on `Root` or `Trigger` to require presses. Render `Viewport` in `Root` to share one animated container across all `Content` panels with `ViewportOf(cx)` (`Size`, `Width`, `Height`, `Direction`, `Phase`, `Active`, `Previous`) and `data-activation-direction` / `data-starting-style` / `data-ending-style` states; omit `Viewport` with `Orientation: primitive.Vertical` for an inline sidebar. `Indicator{FollowHover}` inside `List` follows the active trigger or `Current` top-level `Link` with `primitive.IndicatorOf(cx)`. `Link` takes `URL`, `Current`, `CloseOnSelect` and decorative `LinkIcon{Mirror}`.

## Avatars, scroll areas and resizable panes

- **Avatar:** `avatar.Root` is one `RoleImage` named by its `View.Label`. `Image` shows its `core.Image`, laid over the avatar, once the source loads (any source a `core.Image` takes); while a new source loads, the picture loaded before stays in place, and a failing source drops it for the `Fallback`, which fills the avatar unless its style says otherwise. `Fallback{Delay}` waits before showing, so a fast load never flashes the initials. Root and parts show `data-idle`, `data-loading`, `data-loaded` or `data-error`. In tests, `app.Load("photo", size)` loads it and `app.Report(nsgotest.Event{Kind: nsgotest.EventError, ID: ...})` fails it.
- **Scroll area:** `scrollarea.Viewport` hides the native indicator of its `core.Scroll`; the platform still scrolls it with the wheel, a finger, the keyboard and screen readers. Give each `Scrollbar` its `Orientation` (the zero value is `primitive.Horizontal`, so a vertical bar needs `primitive.Vertical`) and position it yourself (absolute against the Root's edge); its `Thumb` gets its length and place, dragging it scrolls, Escape mid drag puts it back, and a press on the track pages. Scroll bars mount while they show and carry Presence's `data-starting-style` / `data-ending-style`, so a fade is one `transition-opacity` class. Style fading edges with the Root's `data-overflow-y-start` / `-end`. `StickToEnd` follows new content until the user scrolls up; `ScrollToEnd` shows while away from the end and follows again when pressed. `Viewport{Both: true}` scrolls both ways (a horizontal scroll view inside the vertical one) and `Corner` fills the square between the two bars.
- **Resizable panes:** put `Handle`s between `Panel`s in `resizable.Root`, which renders `base.ResizablePanelGroup` and fills its container unless its style sizes it; it lays the panels out in a row (`Orientation: primitive.Vertical` for a column) and sizes each panel by its percent, so do not give panels a width. A `Handle` is base's band: a `RoleAdjustable` (NSGo has no separator role) lying over the boundary (`TakesRoom` with `Thickness` to lay it out between the panels) whose `View` class and style draw the 1-point line in its middle, and whose value is the size of the panel before it in percent. Arrows step by `Step` points (10), Shift and Page keys by `LargeStep` (4 steps), stopping at a minimum before the next step collapses; Home and End go to the ends, Enter or a double press collapses or restores a `Collapsible` neighbor, and Escape mid drag restores the layout. Limits in `Points` follow the group's measured size; `CollapsedSize` is in `Points`. `OnLayoutCommit` fires once per drag; `AutoSaveID` keeps the committed layout in `base.ResizablePanelGroup`'s `AutoSave` format (`nsgo.resizable.<ID>`), and reads a layout an earlier nsgo-ui kept once. Panels show `data-collapsed` / `data-expanded`; put padding on a child, not on the panel, so a collapsed panel is 0 wide.

## Calendars

- **Parts:** `calendar.Root` renders `base.Calendar` with its parts placed: a `Root` whose `View.Children` are `Previous`, `Heading`, `Next` and `Grid` is a whole calendar. A `Grid` lays out its row of `Weekday` headers and the weeks of `Day` buttons itself (style every row with `Grid.Row`), and makes its cells once: as the months turn they show other days, so a `Day` has no date of its own — inside `Grid.Day`, `calendar.StateOf(cx)` reads the day it shows (`Date`, `Selected`, `Today`, `Outside`, the range and preview flags). Find days in tests by their label, `"label:Wednesday, November 25, 2026"`, scoped with `>>` when two calendars show the same month. With `Months: 2` put a `Grid{Offset: 1}` (and a `Heading{Offset: 1}`) for the second month. `MonthSelect` and `YearSelect` render a `base.Select` whose trigger shows the month or year unless the `View` has children.
- **Value:** always `[]date.ISODate`: one date, the picked dates ascending, or a range's start and end. A range takes two picks in either order; after the first, shown `selected`, the days up to the hovered or focused day show `data-preview`, and only the second reports a value. A second pick that would break `MinDays`/`MaxDays`, or span an unavailable day without `AllowUnavailable`, starts a new range instead. Escape on a day drops the first pick. `Deselectable` clears the date, or the range when an end is pressed again. Agents and `Controller.Select` give a range's two ends at once. A form submits each date, or a range as `start/end`.
- **Days:** days outside `Min`/`Max` are `data-disabled` and the keyboard and the months stop at them; days `Unavailable` matches show `data-unavailable`, keep the focus and ignore presses. Other states: `data-selected`, `data-today`, `data-outside`, `data-range-start` / `-middle` / `-end`, `data-preview`. Outside days are empty, unnamed and hidden unless `ShowOutsideDays`; `FixedWeeks` keeps 6 rows.
- **Keys:** one Tab stop (the day the keyboard is on, else a selected day, today, the first day that can be picked). Arrows move a day or a week (Left/Right mirrored in RTL), Home/End to the week's edges, Page Up/Down a month and with Shift a year, turning the months; each turn is announced. Reasons: `itemPress` for days and Previous/Next, `listNavigation` for months turned by the keyboard (source `keyboard`), `select` for the selects, `imperative` for a controller or an agent, `programmatic` for months following the app's value. A change `OnValueChange` cancels leaves the days showing the value.
- **Locale:** `Locale` (default `i18n.Language(cx)`) names the months, weekdays (`WeekdayFormat`: short by default, `WeekdayNarrow`, `WeekdayAbbreviated`, `WeekdayWide`) and each day's label ("Wednesday, November 25, 2026"); weeks start on `WeekStartsOn`, else the locale's day (the user's own setting when `Locale` is empty). Today is `Today()` or the wall clock in `TimeZone`, read as the calendar mounts. The announcement of a turn is `base`'s, in the user's language.

## Date and time inputs

- **Segmented fields:** `dateinput.Root` (year, month, day and, with `Granularity: dateinput.Hour` / `Minute` / `Second`, the time) and `timeinput.Root` (`Granularity: timeinput.Minute` by default, `Hour`, `Second`) render `base.DateField` / `base.TimeField` and hold a `Segments` box (`base.TimeFieldSegments`) that lays out a `Segment` (`base.TimeFieldSegment`) for each segment and literal in the app's locale's order and words (set it with the window's locale; there is no per-field `Locale`; `HourCycle: date.H12` / `date.H23` overrides the user's clock). Inside `Segments.Segment`, `dateinput.StateOf(cx)` / `timeinput.StateOf(cx)` reads the segment (`Kind`, `Text`, `Placeholder`, `Focused`); a `Segment` with no children shows its text, `mm` / `dd` / `yyyy` / `––` while empty. Find segments in tests by their names: `"label:Month"`, `"label:Hour"`, `"label:AM/PM"`.
- **Keys:** each segment is a spin button and a Tab stop. Digits fill it and move on once no digit could follow (`1` waits in a month, `3` moves on; a year takes four digits or the focus leaving); Up/Down step and wrap, Page Up/Down take a larger step (5 years, 2 months, 7 days, 2 hours, 15 minutes or seconds), Home/End go to the bounds, Left/Right move between segments, Backspace/Delete empty a segment and Backspace on an empty one moves back, A/P set AM/PM, Mod+V pastes a whole value (ISO, the locale's digits, month names, two-digit years; `1:04 pm` for times). A day past its month's end follows the month down.
- **Value:** `dateinput.Value{Date, Time}` (zero is empty; `Format(g)` writes `YYYY-MM-DD[THH:mm[:ss]]`) and `timeinput.Value{Time, Set}` (`timeinput.Of(t)`); the value holds only once every segment is filled and turns empty as one is emptied. Reasons: `inputChange` for digits, Backspace, Delete, A/P and typing on a touch screen; `stepKey` for arrows, Page, Home/End; `paste`; `incrementPress` / `decrementPress` from a screen reader; `imperative`; `reset`. `Min`, `Max` and `Unavailable` show `data-invalid` at once and fail `rangeUnderflow` / `rangeOverflow` / `badInput` in a form; a partly filled value fails `badInput`. Slots: `dateinput`, `dateinput-segments`, `dateinput-segment` (`type=month`, `placeholder`, `focused`), and the same for `timeinput`.
- **Date picker:** `datepicker.Root` renders `base.DatePicker` with its parts and holds `Input` (a `core.Input`; two in `Mode: datepicker.Range`, `Index: 1` for the end), `Trigger`, `Hint` (the pattern, `MM/DD/YYYY`), `Clear` and a `Content` with a `calendar.Root` and `Preset{Value}` buttons. The calendar inside picks for the picker: it takes its mode and value, and `Min` / `Max` / `Unavailable` where it sets none. An Input shows `DateFormat` (the locale's numeric date, `11/25/2026`) and reads what is typed on Enter or blur: ISO, digits with or without separators, two-digit years, month names; text that does not read keeps the value and leaves the Input `data-invalid` (and `badInput` on submit), and a date out of bounds keeps the value, the Input showing it again, invalid. Alt+Down in an Input opens the calendar. A picked date closes it unless `NoCloseOnSelect`; a range stays open after its start and closes on its end, and `NoDismissWhileIncomplete` keeps Escape (after it drops the start), outside presses and swipes from closing it meanwhile. `Root{Presentation: behavior.PresentSheet}` (or `PresentAuto`) shows a sheet; `Placement`, `Align` and `Offset` on the Root place the popup. The `Content` is a `RoleDialog` that takes the focus as it opens, and its children mount while it is open. Reasons: `submit` and `blur` for typed text, `clearPress`, `select` for presets, the calendar's for picks.

## Carousels, timelines and preferences

- **Carousel:** `carousel.Root` (`RoleRegion`, named by `View.Label`, a `base.Carousel` and a Tab stop whose arrows, Home and End move it) owns 0-based page state (`Page` / `DefaultPage` / `OnPageChange` / `OnPageCommit`), `Align` (`AlignStart`, `AlignCenter`, `AlignEnd`), `SlidesPerPage` (slides a page moves: 1 when 0, or `SlidesPerPageAuto` for as many as fit), `Loop`, `SkipSnaps`, `DragFree`, and `Autoplay` (`AutoplayInterval`, `Playing` / `OnPlayingChange`). `Content` is `base.CarouselContent`, a native scroll view that snaps to the pages, so swipes, flings and the wheel follow the platform; size it with its style (a `Viewport` around it is optional and only sizes and clips it), and style its states with `Class`, as it takes no `ClassFunc`. Each `Item` (`RoleGroup`) labels itself `"N of M"` and is inert (`AccessibilityElementsHidden` + `PointerEventsNone`) while off-screen. `IndicatorGroup` is a named `RoleTabList` of `Indicator` (`RoleTab`) items sharing a single Tab stop; `Previous`, `Next` and `PlayToggle` are `RoleButton`s. Autoplay pauses on hover, focus inside the Root, a drag, hidden/inactive window, never runs under reduced motion and stops at the last page unless it loops. A move the app cancels in `OnPageChange` takes a drag back to the page shown. `carousel.StateOf(cx)` exposes `Page`, `PageCount`, `Progress` (0..1), `Offset`, `Playing`, `Paused`, `Autoplaying` and `Dragging`.
- **Timeline:** `timeline.Root` lays ordered `Item` entries along `Orientation` (`timeline.Vertical` by default; `timeline.Horizontal` mirrors Left/Right in RTL), sharing a single Tab stop via roving focus. Each `Item` holds decorative `Marker` and `Connector` parts plus `Title` (`RoleHeader`), `Time` and `Description`, and carries a `Status` (`StatusComplete`, `StatusCurrent`, `StatusUpcoming`, or `StatusAuto` derived from the Root's active `Value`). Set `Feed: true` for feed mode: `PageDown` and `PageUp` jump by `PageSize` items and `Busy` marks the region loading. Parts show `complete` / `current` / `upcoming`, the Item `first` / `last` / `selected`, the Root and `Connector` `[&[data-orientation=vertical]]:`, the Root `data-loading:` while `Busy`; views inside an Item read `primitive.Var(cx, "timeline-index")` and `"timeline-count"`.
- **Preferences:** `preferences.Preference[T]` and `preferences.ColorScheme` are the declarative component forms of `primitive.Preference` and `primitive.ColorScheme`. They accept controlled `Value` or uncontrolled `Default` + persistent `Key`, expose context via `preferences.Of[T](cx)` and `preferences.ColorSchemeOf(cx)` (directly bindable to a radio group or segmented control with `Get` / `Change`), provide `preferences.ColorSchemeToggle` and `preferences.Reset` buttons, and register `"preference"` / `"colorscheme"` components with `agent.Bridge`. `ColorScheme` supports whole-app `Apply` (`Scope.SetAppearance`) or subtree-only `ApplySubtree` (`Scope.SetSubtreeAppearance`). `ColorScheme` and its toggle show `[&[data-appearance=dark]]:` (the resolved appearance) and `[&[data-scheme=system]]:` (the choice).

## Tabs, toggles and toolbars

- **Indicators:** `tabs.Indicator` inside the `List` and `segmented.Indicator` inside the `Root` take the selected item's box in it (`Left`, `Top`, `Width`, `Height`); draw an underline as a child at its bottom edge, and give them a transition to slide. `FollowHover` follows the hovered item and shows `data-hovering`. They, and tab panels, show `data-activation-direction` (`left`, `right`, `up`, `down` or `none`, styled with `[&[data-activation-direction=left]]:`), where the new selection lies from the old; `tabs.Indicator` also gives the `active-tab-*` variables (see "Styling"); views inside read `primitive.IndicatorOf(cx)` (`Rect`, `HoverRect`, `Direction`). `radiogroup.Indicator` is a radio's dot: mounted while checked, with `data-starting-style` and `data-ending-style` for its transitions.
- **Tabs:** removing the selected tab selects the next enabled one, or the previous, for `ReasonItemRemoved`. A `Lazy` panel an agent or the app switches away from stays mounted, hidden, until shown again, so drafts survive. `TabIcon{Mirror}` flips in RTL.
- **Toggles:** a single-press `Group` keeps its pressed item unless `Deselectable`. `Item.OnPressedChange` runs before `Group.OnValueChange` with the same Details and can cancel. With `Name` a group submits one entry per pressed value. `toggle.Icon` shows `data-pressed` or `data-unpressed`.
- **Read-only:** `ReadOnly` on `segmented` and `radiogroup` lets the arrows move the focus without changing the value.
- **Toolbars:** `Item.As` hands the bound view to another part, such as `menu.Trigger` (Down opens it) or a popover trigger. `Input` keeps the caret keys and leaves at the caret's edge; `As` wraps a `numberinput.Input`, which keeps Up and Down (set `Steps` in a vertical toolbar). `Group.View.Disabled` disables the items inside; `Separator` runs across the toolbar; `FocusableWhenDisabled` keeps disabled items on the arrows.

```go
// EditorChrome is a tab strip with a sliding underline, a formatting
// toolbar and a view switch with a sliding thumb, all in one form.
func EditorChrome(cx *core.Scope, onSubmit func(form.Values, *primitive.Details)) core.Node {
	tab := func(value, label string) core.Node {
		return tabs.Tab{Value: value, View: core.View{TestID: "tab-" + value, Label: label, Class: "px-3 py-2",
			Children: []core.Node{core.Text{Content: label}, tabs.TabIcon{Mirror: true, View: core.View{Children: text("›")}}}}}
	}
	format := func(value, label string) core.Node {
		return toggle.Item{Value: value, View: core.View{TestID: value, Label: label, Children: []core.Node{
			// One glyph per state, picked by data-pressed and data-unpressed.
			toggle.Icon{View: core.View{Class: "opacity-40 data-pressed:opacity-100", Children: text(label[:1])}},
		}}}
	}
	return form.Root{OnSubmit: onSubmit, View: core.View{Label: "Editor", Children: []core.Node{
		tabs.Root{DefaultValue: "draft", View: core.View{Label: "Document", Children: []core.Node{
			tabs.List{View: core.View{Class: "flex-row", Children: []core.Node{
				tab("draft", "Draft"), tab("review", "Review"),
				// Takes the selected tab's box and slides; its child is the line.
				tabs.Indicator{View: core.View{TestID: "underline", Class: "justify-end transition-all duration-200",
					Children: []core.Node{core.View{Class: "h-[2px] bg-blue-600"}}}},
			}}},
			// Lazy, yet an agent switching tabs keeps what was typed here.
			tabs.Panel{Value: "draft", Lazy: true, View: core.View{Children: []core.Node{
				toolbar.Root{View: core.View{Label: "Formatting", Class: "flex-row gap-1", Children: []core.Node{
					toggle.Group{Name: "format", Multiple: true, View: core.View{Label: "Style", Class: "flex-row", Children: []core.Node{
						format("bold", "Bold"), format("italic", "Italic"),
					}}},
					toolbar.Separator{View: core.View{Class: "w-px bg-gray-300"}},
					toolbar.Input{View: core.Input{TestID: "find", Label: "Find"}},
					menu.Root{Label: "Insert", Children: []core.Node{
						// Down opens the menu from the toolbar.
						toolbar.Item{View: core.View{TestID: "insert", Children: text("Insert")},
							As: func(v core.View) core.Node { return menu.Trigger{View: v} }},
						menu.Content{View: core.View{Children: []core.Node{
							menu.Item{Value: "table", View: core.View{Label: "Table", Children: text("Table")}},
						}}},
					}},
					toolbar.Link{URL: "https://example.com/help", View: core.View{Label: "Help", Children: text("Help")}},
				}}},
			}}},
			tabs.Panel{Value: "review", View: core.View{Children: text("Comments")}},
		}}},
		segmented.Root{Name: "layout", DefaultValue: "page", View: core.View{Label: "Layout", Class: "flex-row", Children: []core.Node{
			segmented.Indicator{FollowHover: true, View: core.View{Class: "rounded bg-white shadow transition-all duration-200"}},
			segmented.Item{Value: "page", View: core.View{TestID: "page", Label: "Page", Children: text("Page")}},
			segmented.Item{Value: "web", View: core.View{TestID: "web", Label: "Web", Children: text("Web")}},
		}}},
	}}}
}
```

## Sheets and confirmations

- **Snap points:** `drawer.Root.SnapPoints` are how much of the panel shows from its `Side`: `Fraction(0.5)` of the window, `Pt(200)` or `SnapContent`, its content's size. An uncontrolled drawer opens at `DefaultSnapPoint` (the first) and goes back to it as it closes; at rest the panel is moved toward its side with a `Transform`, so give it the full size (`h-[90%]`) and transition `transform`.
- **Dragging:** a finger dragging the panel moves it along its axis and stretches past the largest snap point; let go, it settles at the snap point nearest to where it would coast (`ReasonDrag`) or closes when that is more than a quarter below the smallest, or when flicked toward its side below it (`ReasonSwipe`; `NoCloseOnSwipe` only snaps). The panel shows `data-dragging` meanwhile: drop its transition then. A scroll view inside scrolls first, and the drag moves the sheet once it is at its top.
- **Handle:** a press goes to the next larger snap point and from the largest to the smallest; the arrow keys toward and away from the side step one at a time, Home and End go to the ends (`ReasonStepKey`). It is an adjustable control named "Resize" with a "2 of 3" value.
- **ModalAbove:** a modal drawer is modal only while it rests at or above that snap point; below, no inert layer covers the page, the `Backdrop` hides and the focus is free.
- **Edge:** a `SwipeArea` (24 points along the side by default, its `View.Style` placing it otherwise) drags the closed drawer in; let go at less than three quarters of the smallest snap point, it slides back. Keep it off the system's gesture areas on phones.
- **Outlets:** inside a `drawer.Provider`, `OutletOf(cx).Progress()` is how far open its drawers are (0 closed, 1 at the largest snap point, following a drag), and `Indent` shows `data-active` and `data-dragging` for a page that shrinks back.
- **Alert dialogs** focus their first `Cancel` or `Close` part as they open, never the `Action`; several `Close` parts may sit beside the `Cancel`, each with its `ReturnValue`. A `Confirmer` queues `Confirm(Request{Title, Description, ConfirmLabel, CancelLabel, OnConfirm}, done)` calls from anywhere and its `Confirmations` shows them one at a time; `done(true)` only once the `Action` closed the dialog, after a slow `OnConfirm` succeeded.

```go
// Comments is a bottom sheet resting at a third of the window or almost
// whole: the page stays usable beside the small one, a pull from the
// bottom edge brings it in, and the page fades as it opens.
func Comments(cx *core.Scope, snap *core.Signal[drawer.SnapPoint], rows []core.Node) core.Node {
	return drawer.Provider{Children: []core.Node{
		core.Func(func(cx *core.Scope) core.Node {
			outlet := drawer.OutletOf(cx)
			return drawer.Indent{View: core.View{TestID: "page", Class: "data-active:rounded-xl", StyleFunc: func() core.Style {
				return core.Style{Opacity: core.Alpha(1 - 0.3*float32(outlet.Progress()))}
			}, Children: []core.Node{
				core.View{Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Page")},
			}}}
		}),
		drawer.Root{Label: "Comments",
			SnapPoints: []drawer.SnapPoint{drawer.Fraction(0.35), drawer.Fraction(0.9)},
			SnapPoint:  snap.Get, OnSnapPointChange: func(p drawer.SnapPoint, _ *primitive.Details) { snap.Set(p) },
			// Below 90% the page stays usable.
			ModalAbove: drawer.Fraction(0.9),
			Children: []core.Node{
				drawer.Trigger{View: core.View{TestID: "comments", Children: text("Comments")}},
				drawer.SwipeArea{View: core.View{TestID: "edge"}},
				drawer.Backdrop{},
				drawer.Content{Side: drawer.SideBottom, View: core.View{TestID: "sheet",
					// No transition while a finger drags it.
					Class: "h-[90%] transition-transform duration-300 data-dragging:duration-0 data-starting-style:translate-y-full data-ending-style:translate-y-full",
					Children: []core.Node{
						drawer.Handle{View: core.View{TestID: "handle", Class: "h-6 self-center w-12"}},
						drawer.Title{View: core.View{Children: text("Comments")}},
						// Scrolls first; at its top a drag moves the sheet.
						core.Scroll{TestID: "list", Style: core.Style{FlexGrow: 1}, Children: rows},
					}}},
			}},
	}}
}
```

```go
// Cleanup asks before deleting each file, one dialog at a time; a confirm
// that removes the file keeps its dialog pending until remove is done.
func Cleanup(cx *core.Scope, files []string, remove func(name string) primitive.AsyncAction, kept *[]string) core.Node {
	c := alertdialog.NewConfirmer(cx)
	return core.View{Children: []core.Node{
		core.View{TestID: "clean", Role: core.RoleButton, Label: "Clean up", OnPress: func(core.PressEvent) {
			for _, name := range files {
				c.Confirm(alertdialog.Request{
					Title: "Delete " + name + "?", ConfirmLabel: "Delete", CancelLabel: "Keep",
					OnConfirm: remove(name),
				}, func(ok bool) {
					if !ok {
						*kept = append(*kept, name)
					}
				})
			}
		}, Children: text("Clean up")},
		// The parts of the request showing; DefaultConfirmation when nil.
		alertdialog.Confirmations{Confirmer: c, Dialog: func(cx *core.Scope, req alertdialog.Request) core.Node {
			return core.Group{
				alertdialog.Backdrop{},
				alertdialog.Content{View: core.View{TestID: "confirm", Children: []core.Node{
					alertdialog.Title{View: core.View{Children: text(req.Title)}},
					alertdialog.Cancel{View: core.View{TestID: "keep", Children: text(req.CancelLabel)}},
					alertdialog.Action{View: core.View{TestID: "delete", Children: text(req.ConfirmLabel)}, OnAction: req.OnConfirm},
				}}},
			}
		}},
	}}
}
```

## Slow actions

Work that finishes later — saving, deleting, syncing — goes in an `OnAction primitive.AsyncAction` instead of `OnPress`: `nsgoui.Button`, `dialog.Close`, `drawer.Close`, `popover.Close`, `alertdialog.Cancel`, `Close` and `Action` (and `Request.OnConfirm`), `menu.Item`, `toast.MessageAction` and `toast.Close` take one. It gets the press's `*primitive.Details` and a `done(err)` to call once, at once or later from any goroutine; `primitive.Go(fn)` runs `fn` on a goroutine of its own. Until `done` the part is pending: it reports busy (`aria-busy:` styles), ignores presses and stays focusable, and after about a second screen readers hear `PendingAnnouncement` ("Loading" by default, nothing with `NoPendingAnnouncement`). A `Close` closes, and a toast goes, only once the action succeeds; a failure keeps them open and leaves the part in the error state (`data-error:` styles, the agent's `error` state) until its next press:

```go
// Rename is a dialog whose Save closes it only once save succeeds, and a
// Sync button whose work runs in the background.
func Rename(cx *core.Scope, save func(done func(error)), sync func() error) core.Node {
	return core.View{Style: core.Style{Gap: 8, Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
		nsgoui.Button{TestID: "sync", Text: "Sync", PendingAnnouncement: "Syncing",
			OnAction: primitive.Go(sync)}, // runs off the UI goroutine
		dialog.Root{Label: "Rename", Children: []core.Node{
			dialog.Trigger{View: core.View{TestID: "rename", Children: text("Rename")}},
			dialog.Content{View: core.View{TestID: "rename-panel", Children: []core.Node{
				dialog.Title{View: core.View{Children: text("Rename file")}},
				// Pending until save calls done; an error keeps the dialog open.
				dialog.Close{ReturnValue: "saved", View: core.View{TestID: "save", Class: "data-error:text-red-600", Children: text("Save")},
					OnAction: func(_ *primitive.Details, done func(error)) { save(done) }},
				dialog.Close{View: core.View{Children: text("Cancel")}},
			}}},
		}},
	}}
}
```

## Traps

- `field.Root` takes `Label`, `Disabled`, ... as its own fields, not on `View`: its element is not the control they name. Put `field.Label{}` before the control. Empty `Label`, `Description` and `Error` parts render Root's text, an empty `Error` the `Validate` or server message.
- `field.Root.Invalid` is tri-state: nil follows the form's validation, a func returning `false` forces the field valid. Inside a `form.Root` leave it nil.
- The headless value Roots take their own `Name`; the `nsgoui` wrappers and `field.Control` submit under the field's `Name`. A form reset puts back `DefaultValue`, or the value a controlled control had as it mounted.
- An `alertdialog` should be approved by a person when an agent drives it. Set `Root.Confirm`, or wrap it in `agent.Confirm`. `Action.View.OnPress` runs the decision, and the dialog then closes; give a decision that finishes later as `Action.OnAction`.
- `menu.Item.OnSelect` runs before `menu.Root.OnSelect`, and cancelling it keeps the menu open and skips `OnAction`. Item and Group labels come from their `View`; a `RadioGroup` without `View.Label` is named for agents by its `GroupLabel`'s text.
- `menu.Item.Shortcut` is a hint the `Shortcut` part shows; only `Root.Items` entries register their shortcuts. Place `Trigger` and `ContextTrigger` before `Content`, and items of a submenu inside its `SubContent`.
- `listbox` and `combobox` values are `[]K` even for a single selection. Give `Format` when `fmt.Sprint(key)` is not a good name for agents.
- `tree.OnMove` reports `Move{Key, Target, Parent, HasParent, Index}` and the app moves its data; the Index counts the new parent's other children. With `OnMove` set, Space on an item picks it up for a keyboard drag, so a multiple tree toggles with Enter; with `Checkable` Space checks instead. Give each `Item` a `View.Label`: its children are inside it.
- `combobox.Content` is mounted only while open. `combobox.Input`'s `Value` belongs to the Root: use `InputValue`/`OnInputValueChange`.
- `Panel.Lazy` and `Content.Lazy` unmount closed content, so agents can no longer reveal it. Use them only for expensive content agents never need.
- `progress`, `meter` and `separator` draw nothing themselves: style `Track` and `Indicator` (its width is set to the clamped filled percent; raw values stay on `StateOf(cx).Value()` and `GetValueLabel`) and the line. `Label` names the bar for assistive technology and agents when `Root.View.Label` is empty. Agents only read progress and meter.
- `pagination.Pages.Item` returns a `Page` or an `Ellipsis` per `behavior.PageItem`; `Siblings`/`Boundaries` of 0 mean 1, negative none. Focus stays on a pressed `Page` when the range shifts; set `OnNavigate` for link-like pages (`RoleLink`) and use `pagination.NewController` for `First`/`Last`.
- `toolbar.Root`'s label becomes a section, so its items are addressed as `"Formatting > Bold"`. A `toolbar.Input` stays a Tab stop of its own, as text fields are.
- Render `tabs.Indicator` directly inside the `tabs.List` and `segmented.Indicator` inside the `segmented.Root`: they are positioned absolutely in it.
- Use `TestID` on parts you will select in tests (`"id:<TestID>"`).
