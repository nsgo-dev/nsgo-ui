# Create a component

When no shipped component fits, assemble one the way nsgo-ui's own are built. Use `behavior` for focus and keyboard, and `primitive` for state, part binding and agent registration. The result then behaves, tests and talks to agents like the built-in ones.

## Building blocks

| Need | API |
| --- | --- |
| Styling contract: `data-slot`, state names, numeric variables | `primitive.Spec.Slot` (the root's, the component's name) and `primitive.Part{Slot: primitive.Slot(component, part)}` on every other part; states as `primitive.Data*` names (`primitive.DataValue(name, value)` for `orientation=vertical`), `primitive.OpenData(open)`; `primitive.ProvideVars(cx, primitive.Vars{"name": fn})` inside a part, `primitive.Var(cx, name)` to read one |
| A button-like part on core; a checkbox's or switch's states | bind the part, then `primitive.Pressable(v)` (`RoleButton` unless set, a press target and Tab stop without an `OnPress`); `primitive.CheckStates{Checked, Indeterminate, Disabled, ReadOnly, Required, Invalid}.States(slot)` for `checked` / `unchecked` / `indeterminate` with the flags and the field's states |
| Register with the bridge (no-op without one), name, root part | `primitive.New(cx, primitive.Spec{Kind, Label, LabelFunc, Ref, Role, Disabled, ReadOnly, FocusableWhenDisabled, Closed, Secret, Confirm})`, then `comp.Root(view)` |
| Controlled or uncontrolled value with cancelable changes | `primitive.NewState(cx, primitive.StateOptions[T]{Value, Default, Disabled, ReadOnly, OnChange, OnCommit})`, or `NewStateFunc` for slices; `Get`, `Peek`, `Set(v, reason)`, `Update` |
| Report a value once an interaction ends | `OnCommit` runs after each change outside an interaction; `state.Begin()` and `state.Commit(reason)` around a drag or a held press make its changes live and commit once |
| Action that is not state (delete, run, move), cancelable | `primitive.Dispatch(cx, reason, callback)` reports false when the callback canceled |
| Action that finishes later, with pending and error states | `primitive.NewAction(cx, primitive.ActionOptions{Run, PendingAnnouncement, NoPendingAnnouncement})`; `act.Bind(view)`, `act.Start(reason, then)`, `act.Agent(reason, then)` for agent actions, `act.State(st)`, `act.Pending()`, `act.Error()` |
| Handle for outside code | `primitive.StateController[T]` in a `Controller` field, `ctl.Attach(cx, state)`; `primitive.Controller[API]` for an API of your own, `primitive.OpenController` for overlays |
| Where a change came from | `Part{Scope: cx}` or `primitive.TrackInput(cx, view)` runs a part's presses and keys under their device; `primitive.KeyHandler(cx, fn)` for `cx.OnKeyWith`; `primitive.SourceOf(cx, event)`, `primitive.IsFocusFromKeyboard(cx)`; `agent.KeepSource(cx, fn)` keeps the source across a timer or `cx.Post` |
| A reason of your own | `var ReasonMute = behavior.NewReason("mute")` beside the shared `behavior.Reason*`; `behavior.IsDismissal(reason)` |
| Show state to agents, emit changes to `Observe` | `primitive.Expose(comp, "open", state)`, `ExposeAs` to convert, `comp.SetState` for extra keys |
| Agent actions | `comp.Action("name", func(args []any) (any, error))`, with `primitive.ArgBool`/`ArgString`/`ArgFloat`/`ArgStrings`; return `primitive.ErrCanceled` when a callback vetoed |
| One value from a closed set (`setValue`) | `primitive.NewChoice(comp, state, items)` with `Spec.Closed: true`; `ItemSet` collects item parts mounted by children |
| Role, label, states and handlers on a caller's view | `primitive.Part{...}.Bind(view)` / `.BindInput(input)`; it merges with, and never replaces, the caller's handlers |
| Pane whose controls agents must reveal | `comp.Region(cx, key, shown)` in the pane's scope, then `comp.OnReveal` with `comp.Contains(key, target)` |
| One Tab stop and arrow keys | `behavior.NewRovingFocus` (`Bind` each item, add `rf.Keys()`): `Axis` (zero is all four arrows), `Remember` (the item focused last keeps the stop, as in a toolbar), `Preferred` / `Claims` or an item's `Current` for the first stop, `FocusableWhenDisabled` (disabled items reachable, enabled ones take the stop), `RovingItem.Skip`, a replaceable `Move`; `rf.Check()` after outside state those read changes, `rf.Remember(ref)`, `rf.Focus(ref)` |
| 2D arrows, Page Up/Down, Mod+Home/End to corners, ranges | `behavior.NewGridFocus`: `PageSize`, `Rows`/`Cols` with `Reveal(cell)` for a virtualized grid, `OnMove(cell, GridMove{From, Reason, Shift})` for range selection, `grid.FocusCell(cell, shift)` |
| Arrows by on-screen position (cards, free layouts) | `RovingOptions{Move: behavior.SpatialMove(behavior.SpatialOptions{})}`, Home/End by order; `behavior.NearestInDirection(from, rects, dir)` for your own |
| Keep the focus through a change that rebuilds the focused view | `behavior.KeepFocus(cx, func() *core.Ref { return newRef })` as the change is made; it does nothing once the user moved the focus (on macOS, mouse clicks on native buttons do not move keyboard focus by default, so it applies to keyboard activation there and to both mouse and keyboard on Linux and Windows) |
| Tell screen-reader users what changed | `behavior.Announce(cx, text, behavior.Polite)` (after the event, the last of a burst) or `behavior.Assertive` (at once) |
| Trigger and panel | `behavior.NewDisclosure` (`BindTrigger`, `BindPanel`, `Panel(render)` mounts it while open or hides it with `KeepMounted`) |
| Popup, Escape and outside press, focus trap | `behavior.NewPopup`, `behavior.NewDismiss`, `LayerStack` (see "Keys, popups and layers" below) |
| Type-to-jump, focus after delete, selection, shortcuts, input history | `NewTypeahead`, `NewFocusRecovery`, `NewSelection[K]`, `NewShortcut` / `ShortcutsOf`, `NewInputHistory` (see "Keys, popups and layers" below) |
| Select items: one, toggled, ranges, all | `behavior.NewSelectionWith(cx, SelectionOptions[K]{Multiple, Selectable})`: `Set` for a press, `Toggle` for Mod+press, `SelectRange` for Shift, `AddRange` for Mod+Shift (adds to what was selected as the anchor was set), `ToggleAll` for Mod+A, `Anchor` / `SetAnchor` / `ClearAnchor`, `AllSelected` |
| Select what a rectangle drawn on a surface touches | `behavior.NewLasso[K]`: `Surface(view)`, `Bind` each item, `Keys`, `LassoRect`; `Hit(key)` and the `lassoed` data state while drawn, one `OnChange(LassoChange{Keys, Added, Reason: ReasonLasso})` as it is let go (below) |
| Select rectangles of cells; copy and paste them | `behavior.NewCellRange` over its own `GridFocus` (`Bind` each cell, `Keys`): `Area()`, `Bounds()`, `Selected(p)`, `Edges(p)` and the `range-top` / `range-bottom` / `range-start` / `range-end` data states, `Select`, `SelectRows`, `SelectColumns`, `SelectAll`, `Clear`, `Text(read)`; `behavior.CellsToText` / `TextToCells` (below) |
| Numeric value: clamp, step, keys, fraction, format and parse | `behavior.NumberRange` (`Snap`, `StepBy`, `Key`, `Fraction`, `FromFraction`), `behavior.NumberFormat`; for small steps, snap points, scrubbing, log scales and a language's digits, `value/number` (see below) |
| Stepper button that repeats while held | `behavior.NewRepeat` (`Bind` the button): a mouse steps as it goes down, a finger as it lifts or once held, a scroll never; Space and Enter repeat while held; a held mouse off the button pauses |
| Hold to confirm, long press | `behavior.NewHold` (`Bind`): `Delay` (500 ms), `Repeat`, `Tolerance` (10 points), `OnPress` / `OnHold(HoldEvent{Input, Count})` / `OnEnd(HoldEnd{Held, Canceled, Reason})`; Space or Enter on the focused view, Escape, a scroll or the focus leaving cancel; `holding` / `held` data states |
| Tooltip or hover card timing, one open at a time | `behavior.NewHoverIntent` (`BindTrigger`, `BindContent` — the popup stays open while the pointer or the focus is inside it — `Keys`), `behavior.NewHoverGroup` (provided to the subtree, `HoverGroupOf(cx)`; while one member is open or just closed the next opens at once) |
| Submenu kept open while the pointer travels to it | `behavior.NewSafeArea` (`Start(exit, submenuBounds)`, `Contains(p)`, `Stop`, `OnExpire` after `Timeout`, 300 ms), `behavior.InSafeArea` |
| Filter items by a query, pagination pages | `behavior.NewFilter` (`Matches`, `Has`, `Empty`) / `FilterItems`, `MatchText`, `MatchRanges` and `FoldText` (`value/text`'s `Match`, `MatchRanges` and `Fold`); `behavior.PageRange(page, count, siblings, boundaries)` and `PageCount(total, size)`; rank and highlight matches with `value/text` (see below) |
| Color math for a picker or swatch, cropping an image | `value/color`, `value/image` (see "Colors and cropped images") |
| Calendar grids, date math, dates and times in a locale's way | `value/date` (see "Dates and times") |
| Options with groups, filtering and a highlight; real or virtual focus | `behavior.NewListbox[K]` (`Item`, `Host` / `HostInput`, `Keys`), `behavior.ListRows` (see "Lists, virtualized rows and tree data" below) |
| Long lists, logs that follow new lines, wheel pickers, text edited in place | `behavior.NewVirtualizer`, `NewStickToBottom`, `NewScrollPicker`, `NewInlineEdit` (below) |
| Tree rows, levels and positions; checkboxes that cascade | `behavior.NewTreeCollection`, `TreeFromPaths`, `VisibleTreeRows`, `TreeCheckedStates` / `ToggleTreeChecked` (below) |
| Reorder a list, a row or a grid by pointer, touch and keyboard | `behavior.NewReorder[K]`: render from `r.Order()` keyed (`core.Each`), `Bind` each item last, add `r.Keys()`; `Layout` (`ReorderVertical`, `ReorderHorizontal`, `ReorderGrid`), `Value`/`Default` + `OnChange(ReorderChange{Order, Keys, From, To, Reason})`, `Selected` to move a group, `ReorderItem.Disabled` keeps an item in place, `r.Move(keys, to)` for agents; see "Drag and drop" below |
| Move tree rows up, down and between levels | `behavior.NewTreeReorder[K]`: render the flattened `t.Rows()` (`TreeReorderRow{Key, Depth}`) indented by depth; `Indent`, `MaxDepth`, `CanDrop`; a row moves with the rows under it; `OnChange` reports `Parent` and `Index` |
| Move items between lists (a board's columns) | `behavior.NewTransfer[K, L]`: `BindList` each list, `Bind` each item, render `tr.Items(list)`; `Accepts(item, list)`; Left/Right change the list; `tr.Target()` and the list's `drop-target` state during a pointer drag |
| Mark a drop target and leave items in place until the drop (before / after / inside) | `behavior.NewDragDrop[K]` (`Bind` each item last, add `dd.Keys()`, commit in `OnDrop`), as `tree` does |
| Follow a pointer drag yourself; a copy under the pointer; scroll near the edges | `behavior.NewDrag` (`Bind(v, tag)`, `Keys`; 3-point threshold, `OnMove` once a frame, Escape cancels), `behavior.DragPreview{Drag, Content}` (hidden from screen readers), `behavior.NewAutoScroll` (`Follow(at)`, `Stop`) |
| What screen readers hear for each drag step | the defaults `DefaultDragMessage`, `ReorderMessage`, `TreeReorderMessage`, `TransferMessage`, `MoveMessage`, `ResizeMessage`, `SpansMessage` and `UndoMessage`; pass a `Message` of your own that falls back on them |
| Show a value the app has not stored yet | `behavior.NewSettleDraft(cx, SettleDraftOptions{Value, Equal, Timeout})`: `Set(draft)`, `Get()` shows it until `Value` catches up |
| Drag a handle, swipe to dismiss | `behavior.NewMove` (`Bind`, `Keys`; `Scale` for a zoom, `AltArrows` to leave the plain arrows to the focus), `behavior.NewSwipe` (`Bind`; `SwipeEvent.Projected` is where a release would coast) |
| Move notes or nodes on a board or canvas | `behavior.NewMoveItems[K]`: render each at `m.Position(key)`, `Bind` it, add `m.Keys()`; `Value`/`Default` positions + `OnChange(MoveChange{Positions, Keys, Delta, Reason})`, `Group` (the selection moves together), `Step` grid, `Scale` (zoom), `Bounds`, `Disabled`; Alt+arrows nudge, Escape puts a drag back, `MoveTo` / `MoveBy` for agents, `MoveMessage` announces |
| Resize boxes by their edges and corners | `behavior.NewResize[K]`: render each at `r.Box(key)`, `Bind` each handle with `ResizeN` ... `ResizeSW` or `ResizeMove` for the body; `Min`, `Max`, `Aspect` (Shift keeps the shape without one), `Bounds`, `Step`, `Scale`; arrows move an edge, `ResizeTo` / `ResizeBy` for agents, `ResizeMessage`; keys report `ReasonResizeKey` |
| Actions behind list rows (archive, delete) | `behavior.NewSwipeActions[K]`: `BindRow`, `BindContent` (moved by `Offset`), `BindActions(side)` (hidden while closed), `BindAction`; `SwipeStart` / `SwipeEnd` mirror in RTL, `OnFullSwipe` past `FullSwipe` (60%), one row open, `Show` / `Close`; see "Direct manipulation" below |
| A value on two axes (a color's saturation and brightness) | `behavior.NewArea`: `BindSurface`, `BindThumb` placed at `a.ThumbAt()`; `X` / `Y` as `number.Range`, `OnChange` live and `OnCommit` at the end, `ValueText`; x follows the text direction, y grows upward; press reports `ReasonTrackPress` |
| Ranges on tracks (bookings, a timeline) | `behavior.NewSpans[K]`: `BindTrack`, `BindSpan` (render `s.On(track)` at `s.Extent(span)`, moved by `s.Offset(key)`), `BindEdge`; `Min`, `Max`, `Step`, `MinSize`, `MaxSize`, `Overlap`, `Create`, `Size`; keys move, Shift resizes, Delete removes; `Update` / `Remove`; `behavior.StackSpans` lays overlapping spans side by side, `behavior.IsSpanFree` checks a booking |
| Try an option before choosing it (themes, fonts) | `behavior.NewPreview[K]`: `Bind` each option, `BindSurface` for press and slide, show `p.Current()`; hover, arrows and a slide preview, a press or Enter chooses (`OnChoose`), Escape and the focus leaving clear |
| A choice kept between runs and followed by every window (density, a sidebar) | `primitive.NewPreference[T]`: `Values`, `Default`, `Key` (an entry of `cx.Storage()`, as JSON), `OnValueChange(next, *Details)` cancelable; `Get`, `Set(v, reason)` (`ReasonImperative` by default), `Change` as a control's `OnValueChange`, `Reset`, `Stored`, `SaveErr`; restores with `ReasonRestore`, follows other windows with `primitive.ReasonStorageSync` |
| Light, dark or the system's | `primitive.NewColorScheme`: a `Preference` of `ColorSchemeSystem` / `Light` / `Dark` with `System()`, `Resolved()`, `Dark()`, `OnSystemChange`; `Apply` shows the whole app in the choice (`Scope.SetAppearance`) |
| Finger or mouse, the software keyboard | `behavior.PointerKindOf(cx)` (`Pointer`, `Hover`, `Fine`, `Touch`), `behavior.KeyboardInset(cx)` / `KeyboardOpen`, all tracked; `behavior.NewAvoidKeyboard` (`Bind`, `Lift`, `Gap`) lifts a bar the keyboard would cover |
| A canvas that pans and zooms | `behavior.NewViewport`: `Bind` the frame, `vp.Place(rect)` each node, `BindNode` to reveal it on focus; wheel pans, Control or Command with it and a pinch zoom (pinch requires touch hardware or a precision touchpad; mouse-only desktops use Control/Command + wheel or `+` `−` `0`), a drag on empty space pans and coasts, `+` `−` `0` and the arrows on the focused frame; `Fit`, `Reveal`, `ZoomBy`, `ZoomTo`, `ZoomAt`, `PanBy`, `Set`, `ToCanvas`, `ToScreen`, `Visible`, `Rect`; `MinZoom` / `MaxZoom` (0.1 and 4), `Message` (`ZoomMessage`); reasons `ReasonWheel`, `ReasonDrag`, `ReasonPinch`, `ReasonZoomKey`, `ReasonKeyboard`, `ReasonFocus` |
| Connect ports by pointer or keyboard | `behavior.NewConnect[K]`: `BindPort`, `Keys()`, `Draft()` for the line, `Role(port)`; `Connect(from, to, reason)`, `CanConnect`, `Radius` (28 screen points), `Point` (to canvas units), `Label`, `Message` (`DefaultConnectMessage`); `Start` / `Target` / `Commit` / `Cancel` from a key or an agent |
| Undo and redo inside one component | `behavior.NewUndoStack[T]`: `Record(state, label)` after each committed change, `RecordGroup` merges within `MergeWithin`; `Undo`, `Redo`, `OnRestore(state, ReasonUndo or ReasonRedo)`, `CanUndo`, `UndoLabel`, `Keys()` for Mod+Z and Mod+Shift+Z (Control+Y off Apple platforms) |
| Whether a view's style or classes animate it | `behavior.Animates(cx, view)`: a `Transition` with a duration, or a transition, duration or animate class |
| Panel that grows open and shrinks closed | `behavior.NewPanel` (`Bind` the panel view with a layout transition; `Height`/`Width` are 0 closed, measured while growing, auto open; `Settled(open)`, `Exited()`, `OnOpenChangeComplete`; `Trigger` gets the focus back); pair it with `DisclosureOptions.Shown: panel.Mounted` |
| View that enters and exits with transitions | `behavior.NewPresence` (mount while `Mounted()`, `Bind` the view; `data-starting-style` / `data-ending-style` classes, `OnComplete`, `Done()` for spring-driven motion); no phases under reduced motion |
| An indicator sliding under the selected item (tabs, a segmented thumb) | `primitive.NewIndicator(cx, IndicatorOptions{Container, Selected})`: `BindItem` each item (layout and hover), `BindContainer` the list, `Bind(view, followHover)` the indicator; `Rect`, `HoverRect`, `Shown`, `Direction` (`ActivationLeft` ... `ActivationDown`, `Data()` for `data-activation-direction`; `Vars(prefix)` for its rectangle as styling variables); `Provide(cx)` and `primitive.IndicatorOf(cx)` for the views inside |
| An icon that points along the text | `primitive.Mirror(cx, view)` flips it in RTL with `data-mirror` |
| Fling, spring and edge math | `behavior.NewVelocityTracker` (`Add(at, p)`, `Velocity(now)`: 70 ms horizon, 0 after 40 ms still), `ProjectDistance(v, DecelerationNormal)`, `SolveSpring(response, damping, x, v).At(t)`, `RubberBand(past, size)`, `SectorOf(dx, dy, count, deadZone, start)` for radial picks |
| Inherit a `field`'s label and states | automatic in `primitive.New`; `primitive.FieldOf(cx)` for hand-registered controls |
| Take part in a `form` (submit, reset, validity, focus) | `primitive.RegisterState(comp, state, primitive.FormValue{Name: r.Name, Focus: ...})` after `NewState`; `Check` adds the control's own `ValidityKey`s; `primitive.RegisterValue` for a value without a `State` |
| Submit the form on Enter in a text input | `in, enter := primitive.BindEnterSubmit(cx, in)`, then call `enter.Submit()` from `in.OnSubmit`: where Enter also blurs the input, a blocked submit gives the focus back to it |

Read `go doc -all github.com/nsgo-dev/nsgo-ui/pkg/behavior` (or `/primitive`) for a block's options before using it.

## Recipe

1. Mirror the conventions: a struct with `View core.View` (never embedded) and `Value`/`DefaultValue`/`OnValueChange` or `Open`/`DefaultOpen`/`OnOpenChange` with `(value, *primitive.Details)` callbacks.
2. In `Render`: `primitive.New` first, then `primitive.NewState` with `Disabled: comp.Disabled`, so a disabled component (or field) blocks user and agent changes.
3. Expose state and add actions. Name each change by what made it: `ReasonItemPress` for a press on an item, `ReasonTriggerPress` for a toggle or a trigger, `ReasonListNavigation` for arrows selecting, `ReasonStepKey` for keys stepping a value, `ReasonClosePress` for a close button, `ReasonItemRemoved` for a selection moving off an item that was removed, and `ReasonImperative` for agent actions, reveals and controller calls. `ReasonProgrammatic`, and any call the app makes (`SourceProgrammatic`), bypasses `Disabled` and `ReadOnly`.
4. Bind each part with `primitive.Part{Scope: cx, ...}.Bind`, or with a behavior's `Bind` and then `primitive.TrackInput(cx, v)`, onto a view copied from the caller, so every change reports its device. Return `comp.Root(v)`.
5. Give the Root the common fields its kind needs: `OnValueCommit`, `Controller`, `ReadOnly`, `FocusableWhenDisabled`, and `Name` with `primitive.RegisterState` for a value a form submits.
6. Write its contract test ([testing.md](testing.md)).

## A single-choice control

A rating nsgo-ui does not ship. `Choice` adds `value`, the items and `setValue`. `RovingFocus` gives one Tab stop, arrow keys mirrored in RTL, and Home/End; each arrow picks the star it moves to:

```go
// Rating scores from 1 to Max stars: a closed Choice behind one Tab stop.
type Rating struct {
	// View is the root element; View.Label names the control.
	View core.View
	// Max is the number of stars; 5 when 0.
	Max int
	// Value makes the control controlled; OnValueChange must store it. The
	// score is the number of stars as text.
	Value         func() string
	DefaultValue  string
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports each applied score; it cannot cancel it.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and sets the score from outside.
	Controller *primitive.StateController[string]
	// ReadOnly shows the score without letting it change.
	ReadOnly func() bool
}

// Render implements core.Node.
func (r Rating) Render(cx *core.Scope) core.Node {
	n := cmp.Or(r.Max, 5)
	var stars []agent.Item
	for i := 1; i <= n; i++ {
		stars = append(stars, agent.Item{Value: strconv.Itoa(i), Label: fmt.Sprintf("%d of %d stars", i, n)})
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "rating",
		Label:     r.View.Label,
		LabelFunc: r.View.LabelFunc,
		Ref:       r.View.Ref,
		Role:      core.RoleRadioGroup,
		Disabled:  r.View.Disabled,
		ReadOnly:  r.ReadOnly,
		Closed:    true,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    r.Value,
		Default:  r.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: r.OnValueChange,
		OnCommit: r.OnValueCommit,
	})
	r.Controller.Attach(cx, state)
	choice := primitive.NewChoice(comp, state, func() []agent.Item { return stars })
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisHorizontal, HomeKeys: true})
	score := func() int { s, _ := strconv.Atoi(state.Get()); return s }

	v := r.View
	v.Style = core.Style{Direction: core.Row, Gap: 4}.Merge(v.Style)
	v.Children = slices.Clone(v.Children)
	for i, star := range stars {
		selected := func() bool { return choice.Is(star.Value) }
		pick := func(reason behavior.Reason) { choice.Select(star.Value, reason) }
		v.Children = append(v.Children, rf.Bind(cx, primitive.Part{
			Scope:    cx, // presses and keys report their device in Details.Source
			Role:     core.RoleRadio,
			Label:    star.Label,
			Disabled: comp.Disabled,
			Selected: selected,
			Checked:  selected,
			OnPress:  func(core.PressEvent) { pick(behavior.ReasonItemPress) },
		}.Bind(core.View{
			TestID: "star-" + star.Value,
			Children: []core.Node{core.Text{ContentFunc: func() string {
				if i < score() {
					return "★"
				}
				return "☆"
			}}},
		}), behavior.RovingItem{Current: selected, Activate: func() { pick(behavior.ReasonListNavigation) }}))
	}
	v.Children = append(v.Children, rf.Keys())
	return comp.Root(v)
}
```

## A virtualized grid with ranges

`GridFocus` with `Rows` and `Cols` moves through cells that are not rendered: `Reveal` scrolls a row in, and the focus lands as its cell binds. `OnMove` reports Shift, so a range grows from the cell the last plain move left:

```go
grid := behavior.NewGridFocus(cx, behavior.GridOptions{
	Rows:     func() int { return rows },
	Cols:     func() int { return cols },
	PageSize: func() int { return visible },
	// Scroll a row in before it takes the focus.
	Reveal: func(p behavior.GridPosition) {
		if f := first.GetUntracked(); p.Row < f {
			first.Set(p.Row)
		} else if p.Row >= f+visible {
			first.Set(p.Row - visible + 1)
		}
	},
	OnMove: func(cell behavior.GridPosition, d behavior.GridMove) {
		if !d.Shift {
			anchor.Set(cell)
		}
		active.Set(cell)
	},
})
```

Render only the rows in view with `core.Each`, `grid.Bind` each cell with its `GridCell{Row, Col}`, and add `grid.Keys()`.

## Lassos, cell ranges and copying cells

`Lasso` draws from a surface's empty space, not from an item: the items it touches are its `Preview` (`Hit`) while it is drawn, and the selection changes once, as it is let go, for `ReasonLasso`. Shift held as it starts adds to `Selected`; Escape lets it go with no change; `LassoMessage` announces the count. `Selectable` keeps items out, and `Scroll` scrolls near the edges:

```go
// Canvas holds items placed at points; a rectangle drawn from its empty
// space selects what it touches, once, as it is let go.
func Canvas(cx *core.Scope, at map[string]core.Point, selected *core.Signal[[]string]) core.Node {
	lasso := behavior.NewLasso(cx, behavior.LassoOptions[string]{
		Selected: selected.Get, // Shift adds to it
		OnChange: func(c behavior.LassoChange[string]) {
			selected.Set(c.Keys) // c.Reason is ReasonLasso; the count is announced
		},
	})
	var items []core.Node
	for key, p := range at {
		items = append(items, lasso.Bind(cx, core.View{
			TestID: key, Label: key, OnPress: func(core.PressEvent) {},
			Selected: func() bool { return slices.Contains(selected.Get(), key) },
			StyleFunc: func() core.Style {
				s := core.Style{Position: core.Absolute, Left: core.Pt(p.X), Top: core.Pt(p.Y), Width: core.Pt(40), Height: core.Pt(40)}
				if lasso.Hit(key) { // in the rectangle now: preview it
					s.Opacity = core.Alpha(0.6)
				}
				return s
			},
		}, key))
	}
	items = append(items, lasso.Keys(), // Escape lets it go without a change
		behavior.LassoRect[string]{Lasso: lasso, Style: core.Style{BorderWidth: 1}})
	return lasso.Surface(core.View{TestID: "board", Style: core.Style{Width: core.Pt(240), Height: core.Pt(160)}, Children: items})
}```

`CellRange` makes its own `GridFocus` (pass its options in `Grid`); bind every cell with the range's `Bind`, which reports `Selected`. Shift with a key or a press extends from the anchor and the focus follows, a plain move drops the range, a drag selects from where it started; Shift+Space takes whole rows, Control+Space whole columns, Mod+A every cell and Escape drops the range. Key changes are announced (`CellRangeMessage`), and each change reports `ReasonListNavigation`, `ReasonKeyboard`, `ReasonItemPress`, `ReasonDrag`, `ReasonEscapeKey` or `ReasonImperative`. `Value` / `Default` make it controlled or not; `nil` is the active cell alone:

```go
// Cells selects ranges of cells: Shift with the arrows or a press, a drag
// across cells, Shift+Space, Control+Space, Mod+A and Escape. Mod+C copies
// the range as tab-separated text.
func Cells(cx *core.Scope, cells [][]string) core.Node {
	r := behavior.NewCellRange(cx, behavior.CellRangeOptions{
		OnChange: func(c behavior.CellRangeChange) {}, // c.Area is nil when only the active cell is
	})
	read := func(p behavior.GridPosition) string { return cells[p.Row][p.Col] }
	var rows []core.Node
	for i, line := range cells {
		var row []core.Node
		for j, text := range line {
			p := behavior.GridPosition{Row: i, Col: j}
			row = append(row, r.Bind(cx, core.View{
				Role: core.RoleCell, Label: text, TestID: text, OnPress: func(core.PressEvent) {},
				StyleFunc: func() core.Style {
					s := core.Style{Width: core.Pt(60), Height: core.Pt(24), BorderWidth: 1}
					if r.Edges(p).Has(behavior.CellEdgeTop) { // or the "range-top" data state
						s.BorderColors.Top = core.RGB(0x0078ff)
					}
					return s
				},
				Children: []core.Node{core.Text{Content: text}},
			}, behavior.GridCell{Row: i, Col: j})) // Selected follows the range
		}
		rows = append(rows, core.View{Role: core.RoleRow, Style: core.Style{Direction: core.Row}, Children: row})
	}
	rows = append(rows, r.Keys(), core.Show{
		When: func() bool { return r.Grid().Focused() != nil },
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("mod+c", core.KeyOptions{When: core.KeyNotEditing}, func() { cx.SetClipboard(r.Text(read)) })
			return nil
		},
	})
	return core.View{Role: core.RoleGrid, Label: "Sheet", MultiSelectable: true, Children: rows}
}```

`r.Text(read)` writes the selected cells with `behavior.CellsToText` (tabs between cells, a line a row, quotes around a cell holding a tab, a line break or a quote); paste reads `behavior.TextToCells(text)` into rows and writes them from the range's top-left cell (`Bounds()`), leaving out what falls outside. Read the clipboard with `cx.ReadClipboard`, and emit the change with `ReasonPaste`.

## Drag and drop

`Reorder`, `TreeReorder` and `Transfer` move the items as they are dragged, so render them from the draft they hold (`Order`, `Rows`, `Items`), keyed by their keys. A pointer drags past three points; on a focused item Space picks it up, the arrows move it, Space or Enter drops it, and Escape or Tab puts it back, each step announced. Drops report `ReasonDrag` or `ReasonMoveKey`, `Move` reports `ReasonImperative`. With a controlled `Value` the dropped order shows until the app stores it, at most `Settle` (a second). Wrap the item with `primitive.TrackInput` after `Bind` when a component emits the change, so it reports the device. When items sit in a `RovingFocus`, make the dragged one `Current`, so the Tab stop follows it into another list:

```go
// Tasks is a list whose order the app stores: a drag moves the rows as it
// goes, and the dropped order shows until save stores it.
func Tasks(cx *core.Scope, order func() []string, save func([]string)) core.Node {
	r := behavior.NewReorder(cx, behavior.ReorderOptions[string]{
		Value: order, // controlled; Default for uncontrolled
		OnChange: func(c behavior.ReorderChange[string]) {
			save(c.Order) // c.Reason: ReasonDrag, ReasonMoveKey or ReasonImperative
		},
	})
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisVertical})
	return core.View{Label: "Tasks", Children: []core.Node{
		// Render from Order, keyed, so a row keeps its view as it moves.
		core.Each(r.Order, func(k string) string { return k }, func(cx *core.Scope, k func() string, _ func() int) core.Node {
			key := k()
			v := rf.Bind(cx, core.View{
				Label: key, TestID: key, OnPress: func(core.PressEvent) {},
				Style:    core.Style{Height: core.Pt(32)},
				Children: []core.Node{core.Text{Content: key}},
			}, behavior.RovingItem{Current: func() bool { return r.IsDragging(key) }})
			// Bind last, so Space and the arrows reach the drag first.
			return r.Bind(cx, v, key, behavior.ReorderItem{})
		}),
		rf.Keys(),
		r.Keys(), // Escape cancels a pointer drag
		behavior.DragPreview{Drag: r.Drag(), Content: func(cx *core.Scope) core.Node {
			keys, _ := r.Dragging()
			return core.Text{Content: keys[0]}
		}},
	}}
}
```

## Direct manipulation

`MoveItems`, `Resize` and `Spans` hold their values like `Reorder`: render from what they return (`Position`, `Box`, `On`), which shows the drag, and store `OnChange`; a drop lands on the `Step` grid, within its limits, and Escape puts a drag back. On the keyboard Alt and the arrows nudge a moved item, the arrows move a resize handle's edge, and a focused span moves with the arrows along its track, resizes with Shift and changes track across. Each step is announced (`MoveMessage`, `ResizeMessage`, `SpansMessage`, or a `Message` of your own). `Scale` divides a pointer's distance on a zoomed canvas.

`SwipeActions` reveals actions behind a row, the row's content moving by `Offset`; give the row `Overflow: core.Hidden` and lay its actions under the content:

```go
// Mail is a list whose rows swipe open: Archive behind each row's end,
// and a long swipe toward the start archives it at once.
func Mail(cx *core.Scope, rows []string, archive func(string)) core.Node {
	s := behavior.NewSwipeActions(cx, behavior.SwipeActionsOptions[string]{
		OnFullSwipe: func(k string, side behavior.SwipeSide) bool {
			archive(k) // the first action of side
			return true
		},
	})
	var list []core.Node
	for _, k := range rows {
		list = append(list, s.BindRow(cx, core.View{
			Label: k, TestID: k,
			Style: core.Style{Width: core.Pt(300), Height: core.Pt(44), Overflow: core.Hidden},
			Children: []core.Node{
				// The actions sit behind the content, hidden until shown.
				s.BindActions(cx, core.View{
					Style: core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), Direction: core.Row},
					Children: []core.Node{s.BindAction(cx, core.View{
						Label: "Archive", TestID: k + "-archive", Style: core.Style{Width: core.Pt(80)},
						OnPress: func(core.PressEvent) { archive(k) },
					}, k, behavior.SwipeEnd)},
				}, k, behavior.SwipeEnd),
				// The content moves by Offset as the row swipes.
				s.BindContent(core.View{
					Style:    core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0)},
					Children: []core.Node{core.Text{Content: k}},
				}, k),
			},
		}, k))
	}
	return core.View{Children: list}
}
```

A `Hold` waits for the press to rest before it acts; its view's own `OnPress` runs only for a press released early:

```go
// Confirm runs remove once its button is held for half a second; a
// finger moving away, Escape or the focus leaving cancels it.
func Confirm(cx *core.Scope, remove func()) core.Node {
	h := behavior.NewHold(cx, behavior.HoldOptions{
		OnHold: func(behavior.HoldEvent) bool { remove(); return false },
	})
	return h.Bind(core.View{
		Label: "Hold to delete", TestID: "delete",
		OnPress:  func(core.PressEvent) {}, // a short press: say to hold it
		Children: []core.Node{core.Text{Content: "Delete"}},
	})
}
```

Register a component for agents next to these behaviors, as `Reorder` does: expose the value with `comp.SetState`, emit each `OnChange` with `primitive.NewDetails(cx, change.Reason)`, and act through the imperative calls (`MoveTo`, `ResizeBy`, `Show`, `Area.Set`, `Spans.Update`, `Preview.Choose`). Wrap bound views with `primitive.TrackInput` so the changes report their device.

## Preferences, the platform and canvases

A `primitive.Preference` is a choice the app keeps in its storage under `Key`: it starts from the stored choice (`ReasonRestore`), keeps a new one as it changes, and follows another window, or another graph sharing the store, that changes the entry (`primitive.ReasonStorageSync`). A stored value outside `Values` reads as `Default`; a full storage keeps the choice for the run and reports `SaveErr`. Bind a control to it with `Get` and `Change`:

```go
// Density is a radio group bound to a preference the app keeps: every
// window's picker shows the same choice, and the next run starts with it.
func Density(cx *core.Scope) core.Node {
	p := primitive.NewPreference(cx, primitive.PreferenceOptions[string]{
		Values:  []string{"comfortable", "compact"},
		Default: "comfortable",
		Key:     "density", // the entry of cx.Storage() that keeps it
	})
	return radiogroup.Root{
		Value:         p.Get,
		OnValueChange: p.Change, // a canceled change keeps the radio
		View: core.View{Label: "Density", Children: []core.Node{
			radiogroup.Item{Value: "comfortable", View: core.View{Label: "Comfortable", TestID: "comfortable",
				Children: []core.Node{core.Text{Content: "Comfortable"}}}},
			radiogroup.Item{Value: "compact", View: core.View{Label: "Compact", TestID: "compact",
				Children: []core.Node{core.Text{Content: "Compact"}}}},
		}},
	}
}
```

`primitive.ColorScheme` is the same for System, Light and Dark: `Resolved` is the scheme to show, and `Apply` makes the whole app, the platform's title bars and menus too, show it. While a choice forces the appearance the platform hides its own, so `System` keeps the last one seen.

`behavior.PointerKindOf` says whether people point with a mouse (`Hover`) or a finger, for behavior such as opening on a tap where nothing hovers; `KeyboardInset` is how much of the window the software keyboard covers. `AvoidKeyboard` keeps a view above it:

```go
// StatusBar stays above the software keyboard: it rises by as much of it
// as the keyboard covers.
func StatusBar(cx *core.Scope) core.Node {
	lift := behavior.NewAvoidKeyboard(cx, behavior.AvoidKeyboardOptions{Gap: 8})
	return lift.Bind(core.View{TestID: "status", Children: []core.Node{
		core.Text{ContentFunc: func() string {
			if behavior.PointerKindOf(cx).Hover {
				return "Hover a row to preview it"
			}
			return "Tap a row to preview it"
		}},
	}})
}
```

A canvas puts a `Viewport` on its frame and lays its nodes out in frame points with `Place`, so presses, focus and the agent bridge see them where they show; `ToCanvas` turns a press back into canvas units. Give `MoveItems` the viewport's `Zoom` as its `Scale`. `Connect` draws connections between ports and `UndoStack` keeps snapshots to undo them:

```go
// Flow is a canvas that pans and zooms, whose nodes' outputs connect to
// other nodes' inputs and whose connections undo.
func Flow(cx *core.Scope, nodes []node) core.Node {
	edges := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	vp := behavior.NewViewport(cx, behavior.ViewportOptions{})
	undo := behavior.NewUndoStack(cx, behavior.UndoOptions[[]string]{
		Initial:   []string{},
		OnRestore: func(s []string, _ behavior.Reason) { edges.Set(s) },
	})
	conn := behavior.NewConnect(cx, behavior.ConnectOptions[string]{
		CanConnect: func(from, to string) bool {
			return strings.HasSuffix(from, ":out") && strings.HasSuffix(to, ":in") &&
				strings.Split(from, ":")[0] != strings.Split(to, ":")[0]
		},
		Connect: func(from, to string, _ behavior.Reason) bool {
			next := append(slices.Clone(edges.GetUntracked()), from+">"+to)
			edges.Set(next)
			undo.Record(next, "Connect "+from+" to "+to)
			return true
		},
	})
	children := []core.Node{conn.Keys(), undo.Keys()}
	for _, n := range nodes {
		// The node: placed by the viewport, brought into view as it takes
		// the focus, and C starts a connection from its output. Key is the
		// layout's own letter: compare Code ("KeyC") for the position.
		children = append(children, vp.BindNode(core.View{
			Label: n.key, TestID: n.key, Role: core.RoleButton, Focusable: func() bool { return true },
			StyleFunc: func() core.Style { return vp.Place(n.rect) },
			OnKeyDown: func(ev core.KeyEvent) bool { return ev.Key == "c" && conn.Start(n.key+":out") },
		}, func() core.Bounds { return n.rect }))
		// Its ports, at the middle of its left and right edges.
		for _, side := range []string{"in", "out"} {
			children = append(children, conn.BindPort(core.View{
				TestID: n.key + ":" + side, NoFocus: true,
				StyleFunc: func() core.Style {
					r := vp.Rect(n.rect)
					x := r.Origin.X
					if side == "out" {
						x += r.Size.Width
					}
					return core.Style{Position: core.Absolute, Left: core.Pt(x - 6), Top: core.Pt(r.Origin.Y + r.Size.Height/2 - 6),
						Width: core.Pt(12), Height: core.Pt(12)}
				},
			}, n.key+":"+side))
		}
	}
	return vp.Bind(core.View{
		Label: "Flow", TestID: "flow",
		Style:    core.Style{Width: core.Pt(360), Height: core.Pt(240), Overflow: core.Hidden},
		Children: children,
	})
}
```

The arrows pick a port by where it shows, Enter or Space connects, Escape or Tab drops the connection, and each step is announced; give `Label` readable port names, and describe a node's connections in its label, as lines say nothing to a screen reader. Register a component for agents as for direct manipulation: expose the zoom and the edges, emit `OnCommit` and each connection, and act through `Fit`, `ZoomTo`, `Start` + `Target` + `Commit`, `Undo` and `Redo`.

## Keys, popups and layers

The shipped overlays, menus and lists are built on these blocks; use them for a popup or a list of your own.

- **Popup and dismiss.** `behavior.NewPopup(cx, PopupOptions{Open, DefaultOpen, OnOpenChange, OnOpen, OnClose, OnCancel})` owns the open state: `Set(open, reason)`, `Toggle`, `Cancel(reason, keepOpen)`, `Lifecycle(cx, mounted)` for `OnOpen` after the commit and `OnClose` once unmounted. `behavior.NewDismiss(cx, DismissOptions{Popup, Trigger, Panel, InitialFocus, ReturnFocus, Modal, Shield, Dismissible, Allow, NoCloseOnEscape, NoCloseOnOutsidePress, OnDismiss, OnDismissAttempt})` adds the layer: `BindTrigger`, `BindPanel(cx, v)` (focus kept inside a modal layer), `BindOverlay(o)` on a `core.Overlay` so its presses outside and Escape reach the stack, and `BindBackdrop`. Escape and outside presses dismiss the top layer only, and the focus goes back to the trigger.
- **Layers.** Each `Dismiss` is a `Layer` in the scope tree's `LayerStack` (`behavior.LayersOf(cx)`: `Len`, `Top`, `Active`, `HasBlocking`; `NewLayerStack` for a separate tree). A layer opened inside another nests under it, so a press in the child does not close the parent; `NewLayer(cx, LayerOptions{Active, Modal, Blocking, Shield, Parent})` registers one by hand and `NewPersistentLayer(cx, refs...)` marks views (a toaster) that outside presses pass through.
- **Shortcuts.** `behavior.NewShortcut(cx, ShortcutOptions{Key, OnTrigger, Scope, Layer, Enabled, AllowInInput, Repeat, OverModals, Description})` registers a chord until the scope ends; `Key` is normalized (`NormalizeShortcut`: `"Ctrl+Shift+P"`, `"mod+k"`), and `sc.Label(cx)` / `FormatShortcut(cx, key)` write it the platform's way ("⌘K", "Ctrl+K"). Shortcuts skip text fields unless `AllowInInput`, pause under a modal layer unless `OverModals`, and with `Scope` run only while `ShortcutsOf(cx).SetScope(name, true)`; `List(cx)` feeds a help screen; `NewShortcuts(cx)` gives a subtree a registry of its own.
- **Typeahead.** `behavior.NewTypeahead(cx, TypeaheadOptions{Timeout})`: in a list's `OnKeyDown`, `ch, ok := behavior.IsTypeaheadKey(ev)`, then `ta.Match(ch, count, label, disabled, current)` gives the item whose label starts with what was typed within the timeout (1 s); the same letter again cycles.
- **Focus after a delete.** `behavior.NewFocusRecovery(cx, RecoveryOptions{Fallback})`: `Bind(cx, item)` each item, and when the focused one leaves or is disabled the focus moves to the next, the previous, then `Fallback`.
- **Selection.** `behavior.NewSelection[K](cx, multiple)` is `NewSelectionWith` without `Selectable` (see the Building blocks table).
- **Input history.** `behavior.NewInputHistory(behavior.HistoryOptions{Initial, Max})`: `Push(line)` on submit, `Prev(draft)` and `Next()` on Up and Down, keeping the unsent draft.
- **Placement.** `behavior.SideOf(placement)` turns a `core.Placement` into a `Side`; `AnchorRef(ref)` anchors a popup at a view.

```go
// QuickNote opens a note under its trigger: Escape or a press outside
// closes it and gives the focus back to the trigger.
func QuickNote(cx *core.Scope) core.Node {
	trigger, panel, done := new(core.Ref), new(core.Ref), new(core.Ref)
	pop := behavior.NewPopup(cx, behavior.PopupOptions{})
	dismiss := behavior.NewDismiss(cx, behavior.DismissOptions{
		Popup: pop, Trigger: trigger, Panel: panel,
		InitialFocus: func() *core.Ref { return done },
	})
	return core.View{Children: []core.Node{
		dismiss.BindTrigger(core.View{Ref: trigger, Role: core.RoleButton, Label: "Quick note",
			Expanded: pop.Open, ShowsExpanded: true, Children: text("Note"),
			OnPress: func(core.PressEvent) { pop.Toggle(behavior.ReasonTriggerPress) }}),
		core.Show{When: pop.Open, Then: func(cx *core.Scope) core.Node {
			return dismiss.BindOverlay(core.Overlay{Ref: new(core.Ref), Placement: core.PlaceBottom, Children: []core.Node{
				dismiss.BindPanel(cx, core.View{Ref: panel, Role: core.RoleDialog, Label: "Quick note", Children: []core.Node{
					core.View{Ref: done, Role: core.RoleButton, Label: "Done", Children: text("Done"),
						OnPress: func(core.PressEvent) { pop.Set(false, behavior.ReasonClosePress) }},
				}}),
			}})
		}},
	}}
}
```

## A container agents can reveal

The panel's own scope calls `comp.Region`, so while it is hidden, agents treat the controls inside as not visible. `OnReveal` opens the panel when an agent acts on one of them:

```go
// Expander is a container whose Body shows while it is open. Agents see an
// "expander" with "open", "setOpen" and "toggle", and acting on a control in
// the closed Body opens it first.
type Expander struct {
	// View is the root element; View.Label names the expander.
	View core.View
	// Trigger is the button toggling Body; Body stays mounted, hidden, while
	// closed.
	Trigger, Body core.View
	// Open makes the state controlled; OnOpenChange must store it.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
}

// Render implements core.Node.
func (e Expander) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:     "expander",
		Label:    e.View.Label,
		Ref:      e.View.Ref,
		Disabled: e.View.Disabled,
	})
	open := primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    e.Open,
		Default:  e.DefaultOpen,
		Disabled: comp.Disabled,
		OnChange: e.OnOpenChange,
	})
	d := behavior.NewDisclosure(cx, behavior.DisclosureOptions{
		Open:         open.Get,
		Disabled:     comp.Disabled,
		OnOpenChange: func(v bool, reason behavior.Reason) { open.Set(v, reason) },
	})
	primitive.Expose(comp, "open", open)
	set := func(v bool, reason behavior.Reason) (any, error) {
		if d.Set(v, reason); open.Peek() != v {
			return nil, primitive.ErrCanceled
		}
		return v, nil
	}
	comp.Action("setOpen", func(args []any) (any, error) {
		v, err := primitive.ArgBool(args, "setOpen")
		if err != nil {
			return nil, err
		}
		return set(v, behavior.ReasonImperative)
	})
	comp.Action("toggle", func([]any) (any, error) { return set(!open.Peek(), behavior.ReasonImperative) })
	comp.OnReveal(func(target string) bool {
		if !comp.Contains("body", target) {
			return false
		}
		_, err := set(true, behavior.ReasonImperative)
		return err == nil
	})

	v := e.View
	v.Children = []core.Node{
		primitive.TrackInput(cx, d.BindTrigger(e.Trigger)),
		core.Func(func(cx *core.Scope) core.Node {
			comp.Region(cx, "body", d.Open)
			return d.BindPanel(e.Body)
		}),
	}
	return comp.Root(v)
}
```

## Commits, actions and controllers

A level with a button that repeats while held: the held press is one interaction, so `OnValueCommit` runs once as it ends while agents in live mode (`ObserveWith(agent.ObserveOptions{Live: true}, ...)`) see each step. Mute is an action, not a state, so it goes through `Dispatch` and can be canceled, with a reason of the component's own. The `Controller` lets the app read and set the level:

```go
// ReasonMute is Volume's own reason, beside the shared ones.
var ReasonMute = behavior.NewReason("mute")

// Volume is a level from 0 to 10 with a Louder button that repeats while
// held, and a Mute action the app can veto.
type Volume struct {
	View          core.View
	Value         func() int
	DefaultValue  int
	OnValueChange func(value int, details *primitive.Details)
	// OnValueCommit runs once a held press ends, not for every repeat.
	OnValueCommit func(value int, details *primitive.Details)
	// OnMute runs before muting; Details.Cancel keeps the level.
	OnMute     func(details *primitive.Details)
	Controller *primitive.StateController[int]
}

// Render implements core.Node.
func (vol Volume) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{Kind: "volume", Label: vol.View.Label, Ref: vol.View.Ref})
	level := primitive.NewState(cx, primitive.StateOptions[int]{
		Value:    vol.Value,
		Default:  vol.DefaultValue,
		Disabled: comp.Disabled,
		OnChange: vol.OnValueChange,
		OnCommit: vol.OnValueCommit,
	})
	vol.Controller.Attach(cx, level)
	primitive.Expose(comp, "value", level)
	louder := func() bool { return level.Get() < 10 }
	step := func() bool { return level.Set(level.Peek()+1, behavior.ReasonIncrementPress) }
	mute := func(reason behavior.Reason) {
		// An action, not a state: OnMute may cancel it.
		if primitive.Dispatch(cx, reason, vol.OnMute) {
			level.Set(0, reason)
		}
	}
	comp.Action("mute", func([]any) (any, error) { mute(behavior.ReasonImperative); return nil, nil })

	repeat := behavior.NewRepeat(cx, behavior.RepeatOptions{
		OnStep:   step,
		Disabled: func() bool { return !louder() },
		OnStart:  level.Begin,                                            // the held press is one interaction
		OnStop:   func() { level.Commit(behavior.ReasonIncrementPress) }, // committed once as it ends
	})
	v := vol.View
	v.Children = []core.Node{
		// TrackInput after Repeat binds its handlers, so each step reports its device.
		primitive.TrackInput(cx, repeat.Bind(primitive.Part{Role: core.RoleButton, Label: "Louder"}.Bind(
			core.View{TestID: "louder", Children: text("+")}))),
		primitive.Part{Scope: cx, Role: core.RoleButton, Label: "Mute", OnPress: func(core.PressEvent) { mute(ReasonMute) }}.Bind(
			core.View{TestID: "mute", Children: text("Mute")}),
	}
	return comp.Root(v)
}
```

## Actions that finish later

A part whose action finishes later holds a `primitive.Action`. `Bind` makes the part busy while it runs, ignores its presses and keeps it focusable; `Start` runs it unless it is running and calls `then(details, err)` as it finishes, so a part goes on with its default effect only when `err` is nil and the details were not canceled. An agent action returns `act.Agent(...)`, an `agent.Pending` that `Bridge.ActAsync` waits for:

```go
// Upload is a custom control whose action finishes later: it is pending
// while the upload runs and in the error state after a failure.
type Upload struct {
	View     core.View
	OnUpload primitive.AsyncAction
}

// Render implements core.Node.
func (u Upload) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{Kind: "upload", Label: u.View.Label, Ref: u.View.Ref, Role: core.RoleButton})
	act := primitive.NewAction(cx, primitive.ActionOptions{Run: u.OnUpload, PendingAnnouncement: "Uploading"})
	// Agents read "pending" and "error"; ActAsync waits for "upload".
	comp.SetState(func() map[string]any { return act.State(map[string]any{}) })
	comp.Action("upload", func([]any) (any, error) { return act.Agent(behavior.ReasonTriggerPress, nil) })
	// Bind: busy while pending, presses ignored, data-pending: and data-error: styles.
	return act.Bind(primitive.Part{Scope: cx, OnPress: func(core.PressEvent) {
		act.Start(behavior.ReasonTriggerPress, nil)
	}}.Bind(comp.Root(u.View)))
}
```

## Numbers and matched text

`value/number` and `value/text` are plain functions, with no scope, for the value math and matching of numeric and filtering controls; `behavior.NumberRange` and `Filter` are built on them.

- `number.Range{Min, Max, Step, LargeStep, SmallStep, Snap}` is a control's value shape. Step 0 is no grid; LargeStep defaults to 10 steps and SmallStep to 1; `Snap{Points, Threshold}` pulls values near a mark onto it.
- `number.StepFromKey(ev, KeyOptions{Arrows, RTL, Composing})` maps a key to a `Move`: arrows, Shift for the large step, Alt for the small one, PageUp/PageDown, Home/End as a `Bound`. It takes no key with Control or the platform key held, or while an input method composes. `number.StepBy(v, move, shape, StepOptions{})` applies it: an off-grid value lands on the grid ahead, and a step stops at the first snap point on its way. Use `StepValue` for whole steps.
- `number.ScrubTo(v, shape, ScrubOptions{NoSnap, Ease})` places a dragged or typed value on the grid or onto a snap point. With `Ease: number.EaseLinear` (or a curve of your own) the value moves toward the point instead of jumping. Show `Value` while dragging, and commit `Committed()` on release.
- `number.FractionOf` / `ValueAt` map a value to a track position and back, with `number.Scale{}` (linear), `number.Log` or a `Scale{To, From}` of your own. `Clamp`, `RoundTo`, `Wrap` (hues, angles) and `DecimalsOf` round out the math; `shape.MaxOnGrid()` is the highest value a step reaches (9 for 1 to 10 by 2).
- `number.FormatNumber(v, i18n.Language(cx), FormatOptions{Decimals, Percent, NoGrouping, Func})` writes a value the way the app's language does. `FormatRange` writes a range, and `FormatParts` splits a value into typed parts you can style. `ParseNumber` reads typed text back and `IsPartialNumber` accepts text still being typed, such as a lone "-". Language "" means ASCII digits with no grouping.
- `text.Match(query, label, mode)` filters in `text.Contains`, `StartsWith` or `Fuzzy` mode. Rank fuzzy matches by `text.FuzzyScore`. `text.MatchRanges` returns byte ranges of the original label, accents included, and `text.MatchSegments` splits the label at them for highlighting. `text.Fold` is the lowercased, accent-free form matching compares ("Crème" is "creme").

```go
// Volume is a slider the keys step, snapping to its middle mark and saying
// its value in the app's language.
func Volume(cx *core.Scope) core.Node {
	shape := number.Range{Min: 0, Max: 100, Step: 1, SmallStep: 0.1,
		Snap: number.Snap{Points: []float64{50}, Threshold: 2}}
	value := core.NewSignal(cx, 40.0)
	env := cx.Env()
	say := func() string {
		return number.FormatNumber(value.Get()/100, i18n.Language(cx), number.FormatOptions{Percent: true, Decimals: -1})
	}
	return core.View{
		TestID:    "volume",
		Role:      core.RoleAdjustable,
		Label:     "Volume",
		Focusable: func() bool { return true },
		AccessibilityValue: func() core.AccessibilityValue {
			return core.AccessibilityValue{Max: 100, Now: float32(value.Get()), Text: say()}
		},
		OnKeyDown: func(ev core.KeyEvent) bool {
			move, ok := number.StepFromKey(ev, number.KeyOptions{Arrows: number.ArrowsHorizontal, RTL: env.RTL()})
			if ok {
				value.Set(number.StepBy(value.Get(), move, shape, number.StepOptions{}))
			}
			return ok
		},
		Children: []core.Node{core.Text{ContentFunc: say}},
	}
}
```

```go
// Highlight shows label with the parts query matches in bold.
func Highlight(query, label string) core.Node {
	var spans []core.Span
	for _, seg := range text.MatchSegments(label, text.MatchRanges(query, label, text.Contains)) {
		span := core.Span{Content: seg.Text}
		if seg.Match {
			span.Style.FontWeight = core.FontWeightBold
		}
		spans = append(spans, span)
	}
	return core.Text{Spans: spans}
}
```

## Colors and cropped images

`value/color` and `value/image` are plain functions, with no scope and only the standard library, for color pickers, swatches and image croppers. Import `value/image` under another name, such as `crop`, since it shares the standard library's `image`.

- `color.ParseColor(text)` reads CSS colors: hex, names, `transparent`, `rgb()` / `hsl()` (also the legacy comma syntax), `hwb()`, `lab()`, `lch()`, `oklab()`, `oklch()` and `color()` in `srgb`, `srgb-linear`, `display-p3` and `xyz`. A `Color` is a `Space` and three channels in that space's units (`color.Channels(space)` gives names and picker ranges; sRGB runs 0 to 1, hues are degrees); a NaN channel is `none` (`color.IsNone(v)`). Build one with `color.New(space, c0, c1, c2)`, which is opaque, and `c.WithAlpha(a)` for another alpha.
- `color.ConvertColor(c, space)` converts between `SRGB`, `SRGBLinear`, `DisplayP3`, `HSL`, `HWB`, `HSV`, `Lab`, `LCH`, `OKLab`, `OKLCH`, `XYZD65` and `XYZD50`. A gray converted to a space with a hue gets a missing hue: keep the hue a picker showed yourself.
- `color.FormatColor(c, FormatOptions{Precision, Hex, Legacy})` writes CSS text in the color's space that `ParseColor` reads back; `Precision` is significant digits (default 5), and HSV is written as `color(--hsv h s v)`.
- `color.IsInGamut(c, color.SRGB)` checks a display gamut, and `color.ToGamut(c, space)` maps a color into it by lowering its Oklch chroma, keeping lightness and hue. `Color` is an `image/color.Color` (mapped into sRGB), and `color.FromImageColor` reads one.
- `color.MixColor(a, b, amount, MixOptions{Space, Hue})` mixes with premultiplied alpha in Oklab by default; `Hue` is `Shorter`, `Longer`, `Increasing` or `Decreasing`, and a missing channel takes the other color's. `color.ContrastRatio` is the WCAG 2 ratio (1 to 21) and `color.ColorDistance` the Oklab distance (about 0.02 is just noticeable).
- A `crop.Region{X, Y, Width, Height, Rotation, FlipX, FlipY}` is a rectangle in pixels of the image as the cropper shows it: the source turned clockwise by `Rotation` (0, 90, 180 or 270), then mirrored. `crop.Fit(size, aspect, orient)` gives the largest centered region, and `Clamp`, `WithAspect`, `Rotate(quarterTurns, size)` and `Flip(horizontal, size)` keep the rectangle on the same pixels as the person moves, turns or mirrors the image. `ToSource` / `FromSource` map points and `SourceRect` the rectangle to source pixels; `crop.OrientedSize` is the shown image's size, and `opts.OutputSize(region)` the size a crop comes out at.
- `crop.CropImage(source, region, CropOptions{Width, Height, Shape, Format, Quality, Background})` returns PNG or JPEG bytes (`WriteCrop` writes to an `io.Writer`, `Crop` returns the `*image.RGBA`). One of `Width` / `Height` follows the region's aspect; `crop.Circle` makes the corners transparent. JPEG has no transparency, so those corners, and any transparent source pixels, take `Background` (white by default): write round crops as PNG.

```go
// Shades returns n steps from a brand color toward white, mixed in Oklch
// and mapped into sRGB, as hex for the app's palette.
func Shades(brand string, n int) ([]string, error) {
	c, err := color.ParseColor(brand)
	if err != nil {
		return nil, err
	}
	white := color.New(color.SRGB, 1, 1, 1)
	var out []string
	for i := range n {
		mix := color.MixColor(c, white, float64(i)/float64(n), color.MixOptions{Space: color.OKLCH})
		out = append(out, color.FormatColor(color.ToGamut(mix, color.SRGB), color.FormatOptions{Hex: true}))
	}
	return out, nil
}
```

```go
// Avatar crops the largest square from the middle of a photo the person
// turned a quarter turn clockwise, and encodes it as a round 256-pixel PNG.
func Avatar(photo image.Image) ([]byte, error) {
	region := crop.Fit(photo.Bounds().Size(), 1, crop.Region{Rotation: 90})
	return crop.CropImage(photo, region, crop.CropOptions{Width: 256, Shape: crop.Circle})
}
```

## Dates and times

`value/date` is plain functions, with no scope, for calendars and date and time inputs. A locale is a BCP 47 tag, usually `i18n.Language(cx)`; `""` writes and reads `YYYY-MM-DD` and `HH:mm`, with weeks starting on Monday.

- `date.ISODate{Year, Month, Day}` is a date with no time or zone, written `YYYY-MM-DD` (`String`, `ParseISO`, `IsValidISO`, `MustParseISO`, `New`, `FromTime`, `Time(loc)`, `Compare` / `Before` / `After`, `IsSameDay`); the zero value is no date (`IsZero`), and `IsValid` checks a date `YYYY-MM-DD` can write. `date.Today(timeZone)` reads the clock (`""` local, an IANA name otherwise).
- `AddDays`, `AddMonths` (the day clamped to the month's last: January 31 + 1 month is February's last day), `AddYears` (February 29 becomes 28), `DaysBetween`, `Weekday`, `StartOfWeek` / `EndOfWeek(d, weekStartsOn)`, `StartOfMonth` / `EndOfMonth`, `DaysInMonth`, `ClampDate(d, lo, hi)` (a zero bound is open), `IsSameMonth`.
- `date.MonthGrid(d, weekStartsOn, fixedWeeks)` returns the weeks a calendar shows, the days of the months around it filling the first and last weeks; pass `true` for a steady 6 weeks. `date.FirstDayOfWeek(locale)` is CLDR's first day for the locale's region (`-u-fw-` overrides it); prefer `time.Weekday(i18n.Regional(cx).FirstDayOfWeek % 7)`, the user's own setting, in an app. `MonthNames` / `WeekdayNames(locale, Wide | Abbreviated | ShortWidth | Narrow)` are the stand-alone names, weekdays indexed by `time.Weekday`.
- `date.FormatDate(d, locale, FormatOptions{Style, Skeleton})` writes `Short`, `Medium` (default), `Long` or `Full`, or the fields of a CLDR skeleton (`"MMMMy"` for a calendar's title, `"yMMMd"`). `FormatDateToParts` splits it into `PartYear` / `PartMonth` / `PartDay` / `PartWeekday` / `PartLiteral`; `FormatDateRange` writes shared fields once where the month is a word ("Nov 25 – 28, 2026").
- `date.ParseDate(text, locale, reference)` reads `YYYY-MM-DD`, the locale's numeric order with any separators, digits alone in its order ("11252026", "112526"), or month names (the locale's or English); a missing year is the reference's, a two-digit year falls from 80 years before it to 19 after (`TwoDigitYearPast`), and impossible dates such as "2/30" fail. `date.DatePattern(locale)` gives a date input's `Fields` order, `Separator`, `Parts` / `Placeholder` ("MM/DD/YYYY") and `Example`.
- `date.LocalizeDigits(s, locale)` writes ASCII digits in the locale's own ("٢٠٢٦" in `ar-EG`).
- `date.TimeOfDay{Hour, Minute, Second}` is `HH:mm[:ss]` (`ParseTimeOfDay`, `TimeOf(t)`, `String`, `ISO(seconds)`, `On(d, loc)`). `HourCycleOf(locale)` is `H11`, `H12`, `H23` or `H24`; `DisplayHour` / `HourFrom` convert between 0–23 and what a 12- or 24-hour field shows. `FormatTime(t, locale, TimeOptions{Seconds, HourCycle})` and `ParseTime(text, locale)` ("1:04 pm", "下午1:04", "13.04").

```go
// MonthHeadings returns a calendar's title and weekday columns for the
// month of day, in the week the locale starts on, and its weeks of dates.
func MonthHeadings(day date.ISODate, locale string) (string, []string, [][7]date.ISODate) {
	start := date.FirstDayOfWeek(locale)
	names := date.WeekdayNames(locale, date.Narrow)
	var columns []string
	for i := range 7 {
		columns = append(columns, names[(int(start)+i)%7])
	}
	title := date.FormatDate(day, locale, date.FormatOptions{Skeleton: "MMMMy"})
	return title, columns, date.MonthGrid(day, start, true)
}
```

```go
// Typed reads what someone typed into a date field, keeping it in the
// range the field allows, and writes it back the locale's way.
func Typed(text, locale string, lo, hi date.ISODate) (string, bool) {
	today, _ := date.Today("")
	d, ok := date.ParseDate(text, locale, today)
	if !ok {
		return date.DatePattern(locale).Placeholder, false
	}
	return date.FormatDate(date.ClampDate(d, lo, hi), locale, date.FormatOptions{Style: date.Long}), true
}
```

## Lists, virtualized rows and tree data

Listboxes, comboboxes, pickers, logs and trees share these `behavior` blocks. Each renders nothing: you bind your own views.

- `behavior.NewListbox[K](cx, ListboxOptions[K]{Items, Query, Mode, Score, Focus, Loop, Horizontal, AutoHighlight, OnHighlight, OnSelect, OnEnd, Reveal, Visible, KeyHandler})` filters `[]ListItem[K]{Key, Label, Keywords, Disabled, Group, Separator}` case- and accent-insensitively (`FilterContains`, `FilterStartsWith`, `FilterFuzzy` or a `Score` of your own, best first). `lb.Rows()` returns the `ListRow`s to render: options, group headings and separators, each with its `Matches` for highlighting and an `ID()` to key it by. Bind each option with `lb.Item(cx, view, key)` and place `lb.Keys()`. `ListFocusReal` moves the focus to options (one Tab stop, typeahead); `ListFocusVirtual` keeps it on `lb.Host` / `lb.HostInput` and marks the highlighted option instead, as a combobox does; `lb.Host` takes typeahead too (`lb.Typeahead(ev)` for a host of your own). `Horizontal` moves with Left and Right, mirrored in RTL. `OnHighlight(key, index)` gets the row index; `lb.Reason()` says why it moved, and `KeyHandler: primitive.KeyHandler` makes its keys report the keyboard as their source.
- `behavior.NewVirtualizer(cx, VirtualizerOptions{Count, Key, Row, EstimatedSize, Keep, Overscan, OnEnd})` renders rows near the viewport through `v.List(core.List{...})`, measuring each after an estimate (`v.Size(i)`, `Measured`, `TotalSize`). `Keep` keeps rows rendered while scrolled away, such as the highlighted option (`lb.HighlightedIndex()`) or the real-focus stop (`lb.StopIndex()`). `v.ScrollToIndex(i, core.ScrollAlignNearest, animated)` brings a row into view. Pass it as the listbox's `Reveal`, and `v.Visible` as its `Visible`, so Tab enters a scrolled list where it shows.
- `behavior.NewAsyncOptions[T](cx, AsyncOptionsConfig[T]{Query, Load, Debounce, MinLength, ClearOnLoad})` loads a list's options as the query changes: `Load(ctx, query, page)` runs on a goroutine after the query rests for `Debounce` (250 ms), a newer query cancels its `ctx` and drops its result, and queries shorter than `MinLength` load nothing. Read `Items()`, `Status()` (`AsyncIdle`, `AsyncLoading`, `AsyncLoaded`, `AsyncFailed`), `Loading()`, `Err()` and `More()`; call `LoadMore()` as the list nears its end and `Reload()` to retry. A combobox takes them as `ItemsFunc`, `Loading`, `Error` and `OnLoadMore`.
- `behavior.NewStickToBottom(cx, StickToBottomOptions{Threshold, Animated})` wraps a `core.List` (`stick.List`) or `core.Scroll` (`stick.Scroll`) that follows new content. `Following()`, `AtBottom()` and `Unseen()` drive a "new messages" button that calls `ScrollToBottom()`.
- `behavior.NewScrollPicker(cx, ScrollPickerOptions{Count, Label, Disabled, Value, OnValueChange, ItemSize, Rows})` is a wheel column: bind `p.Root(view)`, `p.Scroll(scroll)` and `p.Option(view, i)`, and style options by `p.Offset(i)`, their distance from the middle.
- `behavior.NewInlineEdit(cx, InlineEditOptions{Value, OnCommit, OnCancel, StartOnPress})` turns a preview into an input. `OnCommit` returning false keeps it open.
- Tree data is plain: `behavior.NewTreeCollection(items)` answers `Parent`, `Level`, `Position`, `Children`, `Descendants`, `Ancestors` and `VisibleRows(expanded)`. `TreeFromPaths` builds items from paths, and `TreeCheckedStates` / `ToggleTreeChecked` check them with `TreeCheckLeaf`, `TreeCheckTrunk`, `TreeCheckBranch` or `TreeCheckIndependent`.

```go
// Picker filters thousands of options as you type: only the rows near the
// viewport render, the keys keep the focus in the input and move a
// highlight through every row, and Enter or a press picks one.
func Picker(cx *core.Scope, items []behavior.ListItem[string], pick func(string)) core.Node {
	query := core.NewSignal(cx, "")
	var v *behavior.Virtualizer
	lb := behavior.NewListbox(cx, behavior.ListboxOptions[string]{
		Items:         func() []behavior.ListItem[string] { return items },
		Query:         query.Get,
		Mode:          behavior.FilterFuzzy,
		Focus:         behavior.ListFocusVirtual,
		AutoHighlight: true,
		Reveal:        func(i int) { v.ScrollToIndex(i, core.ScrollAlignNearest, false) },
		OnSelect:      func(key string, _ behavior.Reason) { pick(key) },
	})
	v = behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
		Count:         func() int { return len(lb.Rows()) },
		Key:           func(i int) any { return lb.Rows()[i].ID() },
		EstimatedSize: 28,
		Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
			r := lb.Rows()[row.Index()]
			if r.Kind != behavior.ListRowOption {
				return core.Text{Content: r.Label}
			}
			return lb.Item(cx, core.View{
				TestID: r.Key, Label: r.Label,
				Children: []core.Node{core.Text{Content: r.Label}},
			}, r.Key)
		},
	})
	return core.View{Children: []core.Node{
		lb.HostInput(cx, core.Input{TestID: "search", Label: "Search", Value: query.Get, OnChange: query.Set}),
		v.List(core.List{Style: core.Style{Height: core.Pt(280)}}),
		lb.Keys(),
	}}
}
```

```go
// Chat follows new messages while at the bottom; scrolled up, it counts
// them on a button that scrolls back down.
func Chat(cx *core.Scope, messages *core.Signal[[]string]) core.Node {
	stick := behavior.NewStickToBottom(cx, behavior.StickToBottomOptions{})
	return core.View{Children: []core.Node{
		stick.List(core.List{
			TestID: "chat",
			Style:  core.Style{Height: core.Pt(300)},
			Count:  func() int { return len(messages.Get()) },
			Key:    func(i int) any { return messages.Get()[i] },
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				return core.Text{ContentFunc: func() string { return messages.Get()[row.Index()] }}
			},
		}),
		core.Show{
			When: func() bool { return stick.Unseen() > 0 },
			Then: func(*core.Scope) core.Node {
				return core.View{
					Role: core.RoleButton, TestID: "jump", OnPress: func(core.PressEvent) { stick.ScrollToBottom() },
					Children: []core.Node{core.Text{ContentFunc: func() string { return fmt.Sprint(stick.Unseen(), " new") }}},
				}
			},
		},
	}}
}
```

```go
// EditableName shows a name that Enter, F2 or a double press turn into an input;
// a blank name is refused and the input stays open.
func EditableName(cx *core.Scope, name *core.Signal[string]) core.Node {
	edit := behavior.NewInlineEdit(cx, behavior.InlineEditOptions{
		Value: name.Get,
		OnCommit: func(text string, _ behavior.Reason) bool {
			if text == "" {
				return false
			}
			name.Set(text)
			return true
		},
	})
	return edit.Node(
		core.View{TestID: "name", Label: "Rename", Children: []core.Node{core.Text{ContentFunc: name.Get}}},
		core.Input{TestID: "name-input", Label: "Name"},
	)
}
```

```go
tree := behavior.NewTreeCollection(behavior.TreeFromPaths([]string{"src/a.go", "src/b.go", "go.mod"}, "/"))
checked := behavior.ToggleTreeChecked(tree, nil, "src", behavior.TreeCheckLeaf) // [src/a.go src/b.go]
checked = behavior.ToggleTreeChecked(tree, checked, "src/b.go", behavior.TreeCheckLeaf)
states := behavior.TreeCheckedStates(tree, checked, behavior.TreeCheckLeaf) // src: indeterminate
rows := tree.VisibleRows(func(key string) bool { return key == "src" })     // src, src/a.go, src/b.go, go.mod
```

## Multi-part components

For a family callers compose (`Root` > `Trigger` > ...), copy the shape of `collapsible/collapsible.go`, about 150 lines:

- `Root.Render` builds a context struct (the `Component`, `State`, behaviors) and provides it with `key.Provide(cx, ctx)`, where `key = core.NewKey[*rootCtx]("yourpkg.Root", nil)`.
- Each part is its own exported type with `View core.View`. Its `Render` reads `key.Use(cx)`, panics with a clear message when the result is nil, and binds its view.
- A part that holds a pane calls `comp.Region(cx, key, shown)` in its own `Render`.
- Overlays have no root element. Their Root takes `Children`, renders them with `core.Group`, and gives `Spec.Ref` the trigger's Ref. See `dialog` and `internal/overlay` in the module.
