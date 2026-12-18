---
title: Components
description: Agent-ready visual wrappers in pkg/nsgoui and all 56 headless component packages under pkg/.
group: Guides
order: 21
---

NSGo UI ships two component layers: styled, agent-ready wrappers in `pkg/nsgoui` and 56 unstyled headless packages under `pkg/`.

Inspect any package's complete fields and options with:

```sh
go doc -all github.com/nsgo-dev/nsgo-ui/pkg/<name>
```

## Use agent-ready wrappers (`pkg/nsgoui`)

`pkg/nsgoui` wraps NSGo's `ui` controls with the same appearance while registering automatically with `agent.Bridge`, `field.Root`, and `form.Root`. Use `nsgoui.*` instead of bare `ui.*` for controls agents should operate.

| Wrapper | Agent kind | State | Actions |
| --- | --- | --- | --- |
| `nsgoui.Button` | `button` | `busy`; `pending`, `error` with `OnAction` | `press` |
| `nsgoui.Input` | `input` (secret when `Masked`) | `value` | `setValue`, `clear`, `submit` |
| `nsgoui.Switch` | `switch` | `checked` | `setChecked`, `toggle` |
| `nsgoui.Checkbox` | `checkbox` | `checked` | `setChecked`, `toggle` |
| `nsgoui.Select[T]` | `select` | `value`, `open`, options as items | `setValue`, `toggle`, `clear`, `open`, `close`, `setOpen` |
| `nsgoui.Slider` | `slider` | `value`, `min`, `max`, `step` | `setValue`, `increment`, `decrement` |

## Forms and inputs

Group controls inside `form.Root` and place constraints (`Name`, `Required`, `Pattern`, `Min`/`Max`, `Validate`) on `field.Root`. Errors appear after a submit attempt, and failed submits focus the first invalid control.

| Package | Purpose | Key parts |
| --- | --- | --- |
| `pkg/form` | Form submission, validation, and reset | `Root`, `Submit`, `ResetButton` |
| `pkg/field` | Field label, description, error, and constraints | `Root`, `Label`, `Description`, `Error`, `Group`, `Control`, `FieldSet`, `Legend` |
| `pkg/button` | Unstyled button with form submit/reset and `OnAction` | `Root` |
| `pkg/input` | Text input with `ClearOnEscape` and adornment group | `Group`, `Root`, `Clear` |
| `pkg/textarea` | Multi-line text input with `AutoResize` and submit shortcut | `Root` |
| `pkg/label` | Accessible label linked to a control or `field.Root` | `Root` |
| `pkg/checkbox` | Checkbox with indeterminate state and select-all groups | `Group`, `Root`, `Indicator` |
| `pkg/switch` | Binary on/off switch (commonly imported as `switchctl`) | `Root`, `Thumb` |
| `pkg/slider` | Single- or multi-thumb range slider | `Root`, `Control`, `Track`, `Indicator`, `Thumb`, `Value` |
| `pkg/rating` | Star rating with optional half-stars and deselection | `Root`, `Item` |
| `pkg/numberinput` | Numeric field with steppers, scrubbing, and wheel support | `Root`, `ScrubArea`, `ScrubAreaCursor`, `Group`, `Input`, `Increment`, `Decrement` |
| `pkg/passwordinput` | Masked input with visibility toggle and Caps Lock indicator | `Root`, `Input`, `Toggle`, `CapsLock` |
| `pkg/otpinput` | Multi-slot one-time code input with paste and undo/redo | `Root`, `Group`, `Separator`, `Slot`, `Caret` |
| `pkg/tokeninput` | Tag/chip text input with validation, codecs, and async resolution | `Root`, `List`, `Token`, `Remove`, `Input` |
| `pkg/fileinput` | File picker, drag-and-drop zone, paste, and directory reading | `Root`, `Trigger`, `Dropzone`, `List`, `Item`, `ItemRemove` |

## Selection and collections

| Package | Purpose | Key parts |
| --- | --- | --- |
| `pkg/select` | Unstyled single or multi-select with search, groups, typeahead, and sheet mode (import as `selectctl`) | `Root`, `Trigger`, `Value`, `Content`, `List`, `Option`, `Group`, `GroupLabel` |
| `pkg/autocomplete` | Free-text input with inline completion and suggestions | `Root`, `Input`, `Content`, `List`, `Option` |
| `pkg/listbox` | Always-visible list with real or virtual focus and virtualization | `Root`, `Option`, `ItemIndicator`, `ItemIcon`, `Group`, `GroupLabel`, `VirtualList` |
| `pkg/combobox` | Filterable select with chips, select-all, create, and async options | `Root`, `Label`, `Input`, `Trigger`, `Clear`, `Value`, `Chips`, `Chip`, `Content`, `List`, `VirtualList`, `Option` |
| `pkg/tree` | Hierarchical tree with lazy loading, cascading checkboxes, and drag reorder | `Root`, `Item`, `Toggle`, `ItemCheckbox`, `Group` |
| `pkg/command` | Fuzzy-filtered command palette with nested pages and `Mod+K` dialog | `Dialog`, `Root`, `Input`, `Status`, `List`, `Empty`, `Page`, `Group`, `Item`, `Entries`, `VirtualList` |
| `pkg/triggermenu` | Caret-anchored `@`/`/`/`#` mentions, tags, and slash commands with arguments | `Root`, `Input`, `Hint`, `Content`, `Status`, `Empty`, `List`, `Item`, `Group`, `GroupLabel` |

## Navigation and layout

| Package | Purpose | Key parts |
| --- | --- | --- |
| `pkg/tabs` | Horizontal or vertical tabs with animated active indicator | `Root`, `List`, `Tab`, `TabIcon`, `Indicator`, `Panel` |
| `pkg/radiogroup` | Mutually exclusive radio group | `Root`, `Item`, `Indicator` |
| `pkg/segmented` | Segmented single-choice control with sliding indicator | `Root`, `Indicator`, `Item` |
| `pkg/toggle` | Pressed toggle button and single/multi toggle group | `Root`, `Group`, `Item`, `Icon` |
| `pkg/toolbar` | Single-tab-stop toolbar for buttons, links, and inputs | `Root`, `Item`, `Link`, `Input`, `Group`, `Separator` |
| `pkg/collapsible` | Expandable disclosure panel with measured transition vars | `Root`, `Trigger`, `Content` |
| `pkg/accordion` | Single or multi-open stack of collapsible sections | `Root`, `Item`, `Header`, `Trigger`, `Content` |
| `pkg/menubar` | Application menu bar coordinating nested `menu.Root`s | `Root` |
| `pkg/navigationmenu` | Site navigation menu with shared viewport and indicator | `Root`, `List`, `Item`, `Trigger`, `Content`, `Link`, `LinkIcon`, `Indicator`, `Viewport` |
| `pkg/pagination` | Page navigation with configurable siblings and boundaries | `Root`, `First`, `Previous`, `Pages`, `Page`, `Ellipsis`, `Next`, `Last` |
| `pkg/scrollarea` | Custom scrollbars with hover/scroll visibility and stick-to-end | `Root`, `Viewport`, `Content`, `Scrollbar`, `Thumb`, `Corner`, `ScrollToEnd` |
| `pkg/resizable` | Resizable, collapsible split panes with optional `AutoSaveID` persistence | `Root`, `Panel`, `Handle` |
| `pkg/carousel` | Snapping paged carousel with autoplay and tablist indicators | `Root`, `Viewport`, `Item`, `Previous`, `Next`, `IndicatorGroup`, `Indicator`, `PlayToggle` |
| `pkg/timeline` | Ordered event timeline and roving-focus feed | `Root`, `Item` |
| `pkg/separator` | Horizontal or vertical visual/semantic divider | `Root` |

## Overlays and feedback

Overlays share `core.Overlay` and `behavior.LayerStack` for modality, anchored collision flipping, sheet presentation, nested Escape dismissal, and enter/exit motion phases.

| Package | Purpose | Key parts |
| --- | --- | --- |
| `pkg/dialog` | Modal or non-modal dialog with payload controller | `Root`, `Trigger`, `Backdrop`, `Content`, `Title`, `Description`, `Close` |
| `pkg/alertdialog` | Confirmation dialog with queued `alertdialog.Confirmer` | `Root`, `Trigger`, `Backdrop`, `Content`, `Title`, `Description`, `Cancel`, `Action`, `Confirmations` |
| `pkg/drawer` | Side panel or bottom sheet with snap points and swipe-to-dismiss | `Provider`, `Indent`, `Root`, `Trigger`, `Backdrop`, `Content`, `Handle`, `SwipeArea` |
| `pkg/popover` | Anchored panel with optional hover trigger and arrow | `Root`, `Trigger`, `Content`, `Arrow`, `Title`, `Description`, `Close` |
| `pkg/menu` | Action menu, context menu, submenus, checkbox/radio items | `Root`, `Trigger`, `ContextTrigger`, `Content`, `Item`, `CheckboxItem`, `RadioGroup`, `RadioItem`, `Sub`, `SubTrigger`, `SubContent`, `Entries` |
| `pkg/tooltip` | Delayed hover/focus hint or icon label with shared `Group` | `Group`, `Root`, `Trigger`, `Content`, `Arrow`, `Shortcut` |
| `pkg/hovercard` | Focusable hover preview card | `Root`, `Trigger`, `Content`, `Arrow` |
| `pkg/toast` | Non-focus-stealing notification region with swipe and promise helpers | `Toaster`, `Toast`, `Title`, `Description`, `Action`, `Cancel`, `Close` |
| `pkg/progress` | Determinate or indeterminate progress indicator | `Root`, `Label`, `Track`, `Indicator`, `Value` |
| `pkg/meter` | Measurement gauge with `Low`/`High`/`Optimum` levels | `Root`, `Label`, `Track`, `Indicator`, `Value` |
| `pkg/avatar` | Image avatar with delayed fallback | `Root`, `Image`, `Fallback` |

## Dates, color, media, and preferences

| Package | Purpose | Key parts |
| --- | --- | --- |
| `pkg/calendar` | Single, multiple, or range month grid with bounds and unavailable matchers | `Root`, `Previous`, `Heading`, `Next`, `MonthSelect`, `YearSelect`, `Grid`, `Weekday`, `Day` |
| `pkg/dateinput` | Locale-ordered segmented date spinbutton input | `Root`, `Segment` |
| `pkg/timeinput` | 12- or 24-hour segmented time spinbutton input | `Root`, `Segment` |
| `pkg/datepicker` | Combined segmented date input and calendar popup/sheet with presets | `Root`, `Input`, `Trigger`, `Content`, `Calendar`, `Preset` |
| `pkg/colorpicker` | 2D gamut area, channel sliders, inputs, eye dropper, and swatches | `Root`, `Area`, `AreaThumb`, `Slider`, `SliderThumb`, `Input`, `Swatch`, `EyeDropper` |
| `pkg/imagecropper` | Free or fixed-ratio image crop, zoom, rotation, and mirror | `Root`, `Viewport`, `Image`, `Selection`, `Grid`, `Handle`, `Zoom`, `Rotate`, `Flip` |
| `pkg/waterfall` | Virtualized tree-grid timeline for spans with zoom and pan | `Root`, `Row`, `Bar` |
| `pkg/preferences` | Declarative persisted preferences and color-scheme controls | `Root`, `ColorScheme` |
