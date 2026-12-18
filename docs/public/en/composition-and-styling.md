---
title: Composition and styling
description: Pass your own views to headless parts, manage state and actions, style with data states, and handle closed content.
group: Guides
order: 20
---

Headless components own state, focus, keyboard handling, ARIA semantics, and agent registration while your views own layout and styling. Pass your element as a named `View` field and style it with NSGo classes and `data-*` states:

```go
tabs.Root{
	Value:         tab.Get,
	OnValueChange: func(v string, _ *primitive.Details) { tab.Set(v) },
	View: core.View{Label: "Settings", Children: []core.Node{
		tabs.List{View: core.View{Class: "flex-row gap-2", Children: []core.Node{
			tabs.Tab{
				Value: "general",
				View:  core.View{Class: "px-3 py-1.5 data-selected:font-semibold", Children: []core.Node{core.Text{Content: "General"}}},
			},
			tabs.Tab{
				Value: "alerts",
				View:  core.View{Class: "px-3 py-1.5 data-selected:font-semibold", Children: []core.Node{core.Text{Content: "Alerts"}}},
			},
		}}},
		tabs.Panel{Value: "general", View: core.View{Children: []core.Node{core.Text{Content: "General settings"}}}},
		tabs.Panel{Value: "alerts", View: core.View{Children: []core.Node{core.Text{Content: "Alert settings"}}}},
	}},
}
```

## Pass your own views

Component parts accept caller elements as a named field—usually `View core.View` (`combobox.Input` takes `core.Input`, `combobox.Content` takes `core.Overlay`, `progress.Value` and `meter.Value` take `core.Text`).

- Never embed `core.View` in a custom component struct, or NSGo mounts it as a plain view and skips `Render`.
- Overlay roots (`dialog.Root`, `alertdialog.Root`, `popover.Root`, `menu.Root`, `drawer.Root`) have no element; put `Label` and `Children` on the root and place `Trigger` before `Content`.

## Manage state and actions

Value controls use `Value`, `DefaultValue`, and `OnValueChange` (or `Checked`/`Pressed` variants); disclosures and overlays use `Open`, `DefaultOpen`, and `OnOpenChange`. Passing `Value` or `Open` makes the control controlled, so the callback must store the new value.

Every change callback receives `(value, *primitive.Details)`:

- `details.Cancel()` vetoes the change.
- `details.Reason` names why it changed (`behavior.ReasonItemPress`, `ReasonEscapeKey`, `ReasonImperative`); `details.IsDismissal()` matches dismissals.
- `details.Source` identifies who changed it (`SourceKeyboard`, `SourceMouse`, `SourceTouch`, `SourcePen`, `SourceVirtual`, `SourceAgent`, or `SourceProgrammatic`).

| Mechanism | Purpose |
| --- | --- |
| `OnValueCommit` | Fires once when a drag or held press ends; cannot cancel. Persist or validate here. |
| `Controller` | `primitive.NewStateController[T]()` reads or sets state externally; overlay controllers (`dialog.NewController()`) support `Open(payload, done)`. |
| `OnAction` | Async work on buttons, menu items, overlay closes, and toasts; call `done(err)` once. Stays busy until done and integrates with `bridge.ActAsync`. |

## Style parts with data states

Every part emits `data-slot` (`<component>-<part>`, or `<component>` on the root) and `data-*` states (`primitive.Data*`). Leaf primitives (`core.Input`, `core.Scroll`, `core.Text`, `core.Image`) do not carry part states, so their wrapper part emits them.

| Category | Examples |
| --- | --- |
| Boolean states | `open`, `closed`, `checked`, `unchecked`, `indeterminate`, `selected`, `highlighted`, `pressed`, `disabled`, `readonly`, `required`, `invalid`, `valid`, `filled`, `focused`, `dragging`, `pending`, `expanded`, `loading`, `empty`, `nested`, `popup-open` |
| Motion phases | `starting-style` (enter frame), `ending-style` (exit transition) |
| Valued states | `orientation=horizontal`, `side=top`, `align=start`, `activation-direction=left`, `presentation=sheet`, `level=2` |

- Style boolean states with `data-open:opacity-100` or `data-selected:font-semibold`.
- Style valued states and slots with attribute selectors: `[&[data-side=top]]:mb-2` on the part, or `[&_[data-slot=tabs-tab]]:px-3` from an ancestor (`data-[side=top]:` is not supported).
- Read numeric layout signals inside a part with `primitive.Var(cx, name)`, such as `active-tab-left` / `active-tab-width` (`tabs.Indicator`), `anchor-width` / `available-height` (anchored overlays), `nested-open` / `nested-dialogs`, and `accordion-panel-height` / `collapsible-panel-height`.

## Control closed content, focus, and RTL

- **Mounted closed content:** Inactive panels and closed overlays stay mounted so `agent.Bridge` can reveal and operate them; set `Lazy: true` to opt out.
- **Read-only and disabled:** `ReadOnly` keeps values visible and submittable while blocking edits. `FocusableWhenDisabled` keeps disabled items reachable by arrow keys.
- **Focus and announcements:** Preserve focus across rebuilds with `behavior.KeepFocus`, and announce changes with `behavior.Announce(cx, text, behavior.Polite)` (`Assertive` for errors).
- **RTL mirroring:** Horizontal controls mirror arrow keys and layout automatically in RTL locales. Flip directional icons with `primitive.Mirror(cx, view)`.
