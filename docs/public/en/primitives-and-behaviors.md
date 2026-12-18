---
title: Primitives and behaviors
description: Assemble custom accessible, agent-ready components from pkg/primitive, pkg/behavior, and pkg/value/*.
group: Guides
order: 22
---

Assemble custom controls from `pkg/primitive`, `pkg/behavior`, and `pkg/value/*` when no shipped component fits. Every shipped component uses these same packages, so custom controls share the same keyboard, styling, agent, and test contracts.

```go
type Rating struct {
	View          core.View
	Max           int
	Value         func() string
	DefaultValue  string
	OnValueChange func(value string, details *primitive.Details)
	OnValueCommit func(value string, details *primitive.Details)
	Controller    *primitive.StateController[string]
	ReadOnly      func() bool
}

func (r Rating) Render(cx *core.Scope) core.Node {
	n := cmp.Or(r.Max, 5)
	var stars []agent.Item
	for i := 1; i <= n; i++ {
		stars = append(stars, agent.Item{Value: strconv.Itoa(i), Label: fmt.Sprintf("%d of %d stars", i, n)})
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:     "rating",
		Label:    r.View.Label,
		Role:     core.RoleRadioGroup,
		Disabled: r.View.Disabled,
		ReadOnly: r.ReadOnly,
		Closed:   true,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    r.Value,
		Default:  r.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: r.OnValueChange,
		OnCommit: r.OnValueCommit,
	})
	if r.Controller != nil {
		r.Controller.Attach(cx, state)
	}
	primitive.NewChoice(comp, state, func() []agent.Item { return stars })
	// Pair with behavior.NewRovingFocus for one Tab stop, arrow keys, and RTL mirroring.
	return comp.Root(r.View)
}
```

## Assemble a custom control

1. Define a struct with a named `View core.View` field and standard state fields (`Value`/`DefaultValue`/`OnValueChange` or `Open`/`DefaultOpen`/`OnOpenChange`).
2. In `Render(cx *core.Scope)`, register the control with `primitive.New` first, then create state via `primitive.NewState` with `Disabled: comp.Disabled`.
3. Expose state (`primitive.Expose`, `primitive.NewChoice`) and register actions (`comp.Action`) with shared `behavior.Reason*` values.
4. Bind each part onto a copy of the caller's view with `primitive.Part{Scope: cx, ...}.Bind(view)`, then return `comp.Root(view)`.
5. Verify the component with [Contract testing](contract-testing.md).

## Component kernel (`pkg/primitive`)

| Capability | Key APIs |
| --- | --- |
| Registration & root | `primitive.New(cx, Spec)`, `comp.Root(view)`, `comp.Region(cx, key, shown)`, `comp.OnReveal` |
| State & commits | `primitive.NewState`, `NewStateFunc`, `State.Begin`/`Commit`, `primitive.Dispatch` |
| Slow actions | `primitive.NewAction(cx, ActionOptions)` (`Bind`, `Start`, `Agent`, `State`, `Pending`, `Error`) |
| Controllers | `primitive.NewStateController[T]`, `primitive.Controller[API]`, `primitive.OpenController` |
| Parts & styling | `primitive.Part.Bind` / `BindInput`, `Pressable`, `CheckStates`, `Slot`, `Data*`, `ProvideVars`/`Var`, `Mirror` |
| Choices & indicators | `primitive.NewChoice`, `ItemSet`, `NewIndicator` (`IndicatorOf`) |
| Forms & fields | `ProvideField`/`FieldOf`, `NewForm`/`ProvideForm`/`FormOf`, `RegisterState`, `RegisterValue`, `BindEnterSubmit` |
| Preferences | `primitive.NewPreference[T]` (persisted in NSGo storage, synced across windows), `NewColorScheme` |

## Interaction primitives (`pkg/behavior`)

Every behavior controller attaches to `*core.Scope` and cleans up automatically on unmount.

| Family | Key constructors and helpers |
| --- | --- |
| Focus & keyboard | `NewRovingFocus` (`SpatialMove`), `NewGridFocus`, `KeepFocus`, `NewFocusRecovery`, `NewTypeahead`, `NewShortcut` / `FormatShortcut`, `Announce` |
| Selection | `NewSelectionWith[K]`, `NewLasso[K]`, `NewCellRange`, `CellsToText` / `TextToCells` |
| Popups & motion | `NewDisclosure`, `NewPopup`, `NewDismiss`, `LayerStack`, `NewHoverIntent`, `NewHoverGroup`, `NewSafeArea`, `NewPanel`, `NewPresence`, `Animates` |
| Drag, drop & gestures | `NewDrag`, `DragPreview`, `NewAutoScroll`, `NewReorder[K]`, `NewTreeReorder[K]`, `NewTransfer[K, L]`, `NewDragDrop[K]`, `NewMove`, `NewSwipe`, `NewRepeat`, `NewHold` |
| Direct manipulation | `NewMoveItems[K]`, `NewResize[K]`, `NewSwipeActions[K]`, `NewArea`, `NewSpans[K]` (`StackSpans`, `IsSpanFree`), `NewPreview[K]` |
| Lists & trees | `NewListbox[K]`, `NewVirtualizer`, `NewAsyncOptions`, `NewStickToBottom`, `NewScrollPicker`, `NewInlineEdit`, `NewTreeCollection`, `TreeFromPaths`, `TreeCheckedStates` |
| Canvas & undo | `NewViewport`, `NewConnect[K]`, `NewUndoStack[T]`, `NewInputHistory`, `NewSettleDraft` |
| Platform & physics | `PointerKindOf`, `KeyboardInset`, `KeyboardOpen`, `NewAvoidKeyboard`, `NewVelocityTracker`, `ProjectDistance`, `SolveSpring`, `RubberBand`, `SectorOf` |

## Pure value helpers (`pkg/value/*`)

| Package | Capabilities |
| --- | --- |
| `pkg/value/number` | Stepping, snapping, log/custom scales, scrubbing math, locale formatting and parsing |
| `pkg/value/text` | Folding, fuzzy/substring matching, match ranking, and highlight ranges |
| `pkg/value/color` | Parsing, color-space conversion, formatting, gamut mapping, mixing, and contrast comparison |
| `pkg/value/image` | Oriented crop regions, rotation, mirroring, and PNG/JPEG encoding (`Crop`, `CropImage`, `Fit`) |
| `pkg/value/date` | `ISODate`, `TimeOfDay`, calendar `MonthGrid`, date math, and CLDR locale formatting/parsing via NSGo `i18n` |
