# Inputs, text controls, choice controls, files, forms, feedback, pickers, command and tree

Snippets for the components with more parts than a field or a tab list. [build-interface.md](build-interface.md) lists every field and what agents see; this page shows them wired together.

## Inputs

`numberinput` keeps a draft while typing and commits on Enter or blur, clamped and snapped. Alt with arrows or wheel uses `SmallStep`; holding an arrow commits once on release; `Group` wraps the input and steppers (which stay out of the Tab order and carry `data-at-bound:` at their bounds); `ScrubArea` and `ScrubAreaCursor` let the pointer drag to adjust the value live (`PixelsPerStep`, `Orientation`) and commit once on release (or restore on Escape).

`otpinput` is a secret unless `Public`; give each `Slot` its `Index`, group slots with `Group` and `Separator`, show a fake caret on the focused empty slot with `Caret` or `SlotStateOf`, pick `Pattern` (`PatternDigits`, `PatternLetters`, `PatternAlphanumeric`) or custom `Accept`, and undo/redo edits with Mod+Z / Mod+Shift+Z. `OnValueCommit` and `OnComplete` run when every slot is filled.

`passwordinput` tracks Caps Lock while focused (`CapsLock` part, `CapsLockOf`, `OnCapsLockChange`, `data-caps-lock:`), re-hides the password on form submit, form reset and window hide (`ReasonWindowHide`), and lets `OnVisibleChange` cancel visibility changes with `Details.Cancel()`.

`tokeninput.List` builds a row per token through `Row`. `Codec` (`DelimitedCodec` for escaped delimiters) formats and parses for clipboard copy/cut/paste and form submission; `Deletion` chooses `DeleteSelect`, `DeleteWhole`, or `DeleteRevert`; `SubmitShortcut` chooses `SubmitEnter` or `SubmitModEnter`; `Resolve` runs async token resolution through `primitive.Action` with `TokenPending` (`data-pending:`, busy) and `TokenUnresolved` (`data-unresolved:`, invalid, read via `TokenInfoOf`); Mod+Z / Mod+Shift+Z undo and redo history; additions and removals announce through `behavior.Announce`; and `HostOf` exposes a `Host` handle for a trigger menu rendered inside `Root` (draft, `Insert`, `InsertPending`, `Undo`, `Submit`, `SetMenuOpen`):

```go
// Inputs shows the number, one-time code and token inputs.
func Inputs(cx *core.Scope) core.Node {
	replicas := core.NewSignal(cx, 2.0)
	verified := core.NewSignal(cx, false)
	var slots []core.Node
	for i := range 6 {
		slots = append(slots, otpinput.Slot{Index: i, View: core.Input{TestID: fmt.Sprint("code-", i), Style: core.Style{Width: core.Pt(32)}}})
	}
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		numberinput.Root{
			Min: 1, Max: 10, Step: 1,
			Value:         replicas.Get,
			OnValueChange: func(v float64, _ *primitive.Details) { replicas.Set(v) },
			View: core.View{Label: "Replicas", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
				numberinput.Decrement{View: core.View{TestID: "fewer", Label: "Fewer replicas", Children: text("−")}},
				numberinput.Input{View: core.Input{TestID: "replicas"}},
				numberinput.Increment{View: core.View{TestID: "more", Label: "More replicas", Children: text("+")}},
			}},
		},
		otpinput.Root{
			Length:     6,
			OnComplete: func(string) { verified.Set(true) },
			View:       core.View{Label: "Verification code", Style: core.Style{Direction: core.Row, Gap: 4}, Children: slots},
		},
		tokeninput.Root{
			DefaultValue: []string{"example.com"},
			View: core.View{Label: "Domains", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 4}, Children: []core.Node{
				tokeninput.List{View: core.View{TestID: "domains"}, Row: func(cx *core.Scope, token func() string) core.Node {
					return tokeninput.Token{View: core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
						core.Text{ContentFunc: token},
						tokeninput.Remove{View: core.View{LabelFunc: func() string { return "Remove " + token() }, Children: text("×")}},
					}}}
				}},
				tokeninput.Input{View: core.Input{TestID: "domain", Placeholder: "Add a domain"}},
			}},
		},
	}}
}
```

## Text controls

`button`, `input`, `textarea` and `label` are the headless forms of `nsgoui.Button` and `nsgoui.Input`, built on `core.View` and `core.Input`, for controls in your own look:

- `button.Root` runs `View.OnPress`, then `OnAction`, staying pending (busy, `data-pending:`, presses ignored, still focusable) until `done`; a failure leaves `data-error:`. `Type: button.Submit` or `button.Reset` submits or resets the enclosing `form.Root` once the press and its action succeeded. `FocusableWhenDisabled` keeps a disabled button a Tab stop. Its text names it for agents when `View.Label` is empty; `As` renders the bound view as another element.
- `input.Root` owns its text (`Value` / `DefaultValue` / `OnValueChange`): a canceled change, or a controlled `Value` that does not follow, puts the text and the caret back. Typing reports `inputChange`, pasting `paste`, `input.Clear` `clearPress` (it shows only while the input is filled and editable, and gives the focus back), and with `ClearOnEscape` Escape empties a filled input (`escapeKey`) before an enclosing dialog's Escape closes it. Enter runs `View.OnSubmit` and submits the form.
- `textarea.Root` is the same for several lines: `AutoResize` grows it from `MinHeight` to `MaxHeight`, `OnSubmit` with `SubmitShortcut` sends on Mod+Enter (`SubmitModEnter`, the default) or Enter (`SubmitEnter`, Shift+Enter for a new line), never while an input method composes; without `OnSubmit` the shortcut submits the form.
- `label.Root{For: ref, Text: "To"}` focuses an input or textarea, checks a checkbox or presses a button, not while it is disabled; `Text` names the control for agents. In a `field.Root` it labels the field's control without `For`.
- A `core.Input` takes no data states, so put the field in an `input.Group`: it shows `data-slot=input-group` and the field's `filled`, `focused`, `disabled`, `readonly`, `required` and `invalid` / `valid`, so style the box around the field and its adornments with `Class: "data-invalid:border-red-500"`. With `ClearOnEscape` Escape is a key binding the field holds while it has the focus, ahead of an enclosing dialog's.

```go
// Compose is a message form of headless text controls: a search with a
// Clear button, a growing message that sends on Mod+Enter, and buttons
// that send after a slow action or reset the form.
func Compose(cx *core.Scope) core.Node {
	toRef := new(core.Ref)
	return form.Root{
		OnSubmit: func(v form.Values, _ *primitive.Details) {
			posted = append(posted, v.String("to")+": "+v.String("body"))
		},
		View: core.View{Label: "New message", Style: core.Style{Gap: 8}, Children: []core.Node{
			label.Root{For: toRef, Text: "To"},
			input.Group{View: core.View{Class: "data-focused:ring-2 data-invalid:ring-red-500", Style: core.Style{Direction: core.Row}, Children: []core.Node{
				input.Root{Name: "to", ClearOnEscape: true, View: core.Input{Ref: toRef, TestID: "to", Style: core.Style{FlexGrow: 1}}},
				input.Clear{View: core.View{TestID: "clear-to", Label: "Clear recipient", Children: text("×")}},
			}}},
			field.Root{Label: "Message", Name: "body", Required: func() bool { return true }, View: core.View{Children: []core.Node{
				field.Label{},
				textarea.Root{AutoResize: true, MinHeight: 48, MaxHeight: 160,
					View: core.Input{TestID: "body", Placeholder: "Mod+Enter sends"}},
			}}},
			button.Root{Type: button.Submit, View: core.View{TestID: "send", Class: "data-pending:opacity-50", Children: text("Send")},
				OnAction: primitive.Go(func() error { return nil })},
			button.Root{Type: button.Reset, View: core.View{TestID: "discard", Children: text("Discard")}},
		}},
	}
}
```

## Choice controls

`checkbox`, `switch` (import it as `switchctl`), `slider` and `rating` are the headless forms of `nsgoui.Checkbox`, `nsgoui.Switch` and `nsgoui.Slider`, plus a star rating:

- `checkbox.Root` checks on a press or Space, never Enter; `Indeterminate` shows it mixed until you clear it. `checkbox.Indicator` mounts while checked or indeterminate (`KeepMounted` keeps it). In a `checkbox.Group` a Root with a `Value` is checked while the group's value holds it, and a Root with `Parent` checks every enabled one (or unchecks them all) and is indeterminate while only some are; the Group submits the checked values under `Name`. A lone checkbox or switch submits `true` / `false`, or its `Value` while checked.
- `switchctl.Root` flips on a press, Space or Enter; `switchctl.Thumb` is the knob, styled by `data-checked:`.
- `slider.Root` holds `[]float64`, one value per `slider.Thumb{Index: i}`; thumbs stop at their neighbors, `MinStepsBetweenThumbs` apart. Arrows step, Shift+arrows and Page keys take `LargeStep`, Home/End go as far as the neighbors allow. Pressing `slider.Control` moves the nearest thumb there (`trackPress`); a drag reports `drag` changes and one `OnValueCommit`; a key reports `stepKey`. Put the `Indicator` and the `Thumb`s in a positioned `Track`, which they place themselves on in percent, and the `Track` in the `Control`; other parts, such as `slider.Value`, go anywhere in the Root. Read `slider-indicator-start`, `slider-indicator-size` and the first thumb's `slider-thumb-position` with `primitive.Var` (inside a `Thumb`, its own position). `Format`/`Locale` or `GetValueLabel` write the values for `slider.Value`, screen readers and agents. `Orientation: primitive.Vertical` puts Min at the bottom; `Inverted` puts it at the other end.
- `rating.Root` is a radio group of `rating.Item{Index: i}` stars sharing one Tab stop; arrows move the score and the focus. `AllowHalf` takes the half under the pointer, the pointer previews the score (`OnHoverChange`, `data-highlighted:`), `Deselectable` clears it on a second press. Draw each star from its `rating-fill` (0, 0.5 or 1) or `data-filled:` / `data-half:`. A `ReadOnly` rating is one image named by `GetValueLabel`.

```go
// Order is a form of headless choice controls: toppings with a select-all
// checkbox, a switch, a price range whose thumbs stay 10 apart and a
// half-star score whose stars fill by rating-fill.
func Order(cx *core.Scope) core.Node {
	star := func(i int) core.Node {
		return rating.Item{Index: i, View: core.View{TestID: "star", Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
			fill := primitive.Var(cx, "rating-fill")
			return core.Text{ContentFunc: func() string { return []string{"☆", "⯪", "★"}[int(fill()*2)] }}
		})}}}
	}
	return form.Root{
		Controller: orderForm,
		OnSubmit:   func(v form.Values, _ *primitive.Details) { ordered = v },
		View: core.View{Label: "Order", Children: []core.Node{
			checkbox.Group{Name: "toppings", View: core.View{Label: "Toppings", Children: []core.Node{
				checkbox.Root{Parent: true, View: core.View{TestID: "all", Label: "All toppings", Children: text("All")}},
				checkbox.Root{Value: "cheese", View: core.View{Label: "Cheese", Children: []core.Node{
					checkbox.Indicator{View: core.View{Class: "data-indeterminate:opacity-50", Children: text("✓")}},
				}}},
				checkbox.Root{Value: "olives", View: core.View{Label: "Olives"}},
			}}},
			switchctl.Root{Name: "gift", View: core.View{Label: "Gift wrap", Class: "data-checked:opacity-100 opacity-50",
				Children: []core.Node{switchctl.Thumb{}}}},
			slider.Root{Name: "price", DefaultValue: []float64{20, 80}, MinStepsBetweenThumbs: 10, LargeStep: 10,
				View: core.View{Label: "Price", Children: []core.Node{
					slider.Value{},
					slider.Control{View: core.View{Style: core.Style{Width: core.Pt(200), Height: core.Pt(20)}, Children: []core.Node{
						slider.Track{View: core.View{Style: core.Style{Position: core.Relative, FlexGrow: 1}, Children: []core.Node{
							slider.Indicator{},
							slider.Thumb{Index: 0, View: core.View{TestID: "min", Class: "size-3 data-dragging:scale-125"}},
							slider.Thumb{Index: 1, View: core.View{TestID: "max", Class: "size-3"}},
						}}},
					}}},
				}}},
			rating.Root{Name: "score", AllowHalf: true, Deselectable: true, View: core.View{Label: "Score",
				Style: core.Style{Direction: core.Row}, Children: []core.Node{star(1), star(2), star(3), star(4), star(5)}}},
		}},
	}
}
```

## Select and autocomplete

`select` (import it as `selectctl`; `select` is a Go keyword) and `autocomplete` are built on `core` with the app placing their parts; their popup is an overlay against the trigger, or a sheet, and the keyboard stays on the trigger or the input while it is open. `nsgoui.Select[T]` is a `selectctl.Root` in `ui.Select`'s look.

- `selectctl.Root[K]` holds `[]K` (one key, or several with `Multiple`) chosen from `Items` (`selectctl.Option{Value, Label, Disabled, Group}`, or `ItemsFunc`). `Trigger` is the combobox button: Up, Down, Return and Space open the list, letters on the closed trigger choose by typeahead, and on desktops a press dragged onto an item and released there chooses it. The open list puts the chosen item over the trigger unless `NoItemAlign` (or `Multiple`, which keeps the list open and toggles). `Value` shows the chosen labels (`MaxLabels` then `+N`), `ValueIcon` is a decorative chevron, `Clear` empties it, `Label` names and focuses the trigger.
- `Content` holds the popup's parts: `Input` (search), `List`, `Empty`, `Status`, `SelectAll`, `Separator`, `Arrow`. `List` is virtualized: its `Item` makes each row's `selectctl.Item` (read the row with `selectctl.ItemOf[K](cx)`; `ItemText` marks the search's matches, `ItemIcon`, `ItemIndicator` mounts while chosen) and its `Group` each header's `Group` with a `GroupLabel` (`selectctl.GroupOf(cx)`). Rows are made as they scroll in, so give each its `TestID` from the item.
- Items may load later: `Loading` / `Error` drive `Status`, `OnLoadMore` runs near the end, and `ValueLabel` names a chosen key no item has yet. `Presentation: behavior.PresentAuto` shows a sheet on phones.
- Changes say `itemPress`, `keyboard` (Return), `typeahead`, `clearPress`, `selectAll` or `imperative`. Agents read `value` (the key's name, or a list) and the items, and call `setValue`, `toggle`, `clear`, `selectAll`, `open`, `close` and `setOpen`.
- `autocomplete.Root` holds the free text as its value; its `Items` (`autocomplete.Option{Value, Disabled, Group}`) are suggestions, filtered as `Filter` says (`FilterContains`, `FilterWordStart`, `FilterPrefix`, `FilterFuzzy`, `FilterNone` for a server's results) or by `Match`. A choice puts its text in the input. `InlineComplete` writes the rest of the first match after the typed text, selected: End or Right takes it, Backspace drops it. `SubmitOnSelect` submits a choice, Return with nothing highlighted submits the text (`OnSubmit` and the enclosing form), `OpenOnFocus` opens on focus, `EmptyItems` list while the input is empty. Its parts are `Label`, `Input`, `Trigger`, `Clear`, `Content` and the same popup parts as a select's.
- Slots are `select-*` and `autocomplete-*` (`select-trigger`, `select-item`, `autocomplete-trigger`, ...; the `Value`, `Input`, `ItemText` and `GroupLabel` parts are a `core.Text` or a `core.Input`, which show none); rows show `highlighted`, `selected`, `disabled`, the trigger `popup-open` and `placeholder`, the content `open`, `side`, `align`, `presentation=sheet` and the `anchor-*`, `available-*` and `transform-origin-*` variables.

```go
// Trip is a form with a select of one fruit, a select of several
// toppings and an autocomplete of a city typed freely.
func Trip(cx *core.Scope) core.Node {
	row := func(cx *core.Scope) core.Node {
		it := core.Untracked(cx, selectctl.ItemOf[string](cx))
		return selectctl.Item{View: core.View{TestID: it.Value, Class: "data-highlighted:bg-blue-500", Children: []core.Node{
			selectctl.ItemText{},
			selectctl.ItemIndicator{View: core.View{Children: text("✓")}},
		}}}
	}
	return form.Root{
		Controller: tripForm,
		OnSubmit:   func(v form.Values, _ *primitive.Details) { picked = v },
		View: core.View{Label: "Trip", Children: []core.Node{
			selectctl.Root[string]{Name: "fruit", Items: []selectctl.Option[string]{
				{Value: "apple", Label: "Apple", Group: "Pome"}, {Value: "plum", Label: "Plum", Group: "Stone"},
			}, View: core.View{Label: "Fruit", Children: []core.Node{
				selectctl.Trigger{View: core.View{TestID: "fruit", Class: "data-placeholder:opacity-50", Children: []core.Node{
					selectctl.Value{Placeholder: "Pick a fruit"},
					selectctl.ValueIcon{View: core.View{Class: "data-popup-open:rotate-180", Children: text("▾")}},
				}}},
				selectctl.Content{View: core.View{TestID: "fruits", Children: []core.Node{
					selectctl.Input{View: core.Input{Placeholder: "Search"}},
					selectctl.List{Item: row},
					selectctl.Empty{View: core.View{Children: text("No fruit")}},
				}}},
			}}},
			selectctl.Root[string]{Name: "toppings", Multiple: true, Items: []selectctl.Option[string]{
				{Value: "cheese", Label: "Cheese"}, {Value: "olives", Label: "Olives"}, {Value: "basil", Label: "Basil"},
			}, View: core.View{Label: "Toppings", Children: []core.Node{
				selectctl.Trigger{View: core.View{TestID: "toppings", Children: []core.Node{
					selectctl.Value{Placeholder: "None", MaxLabels: 2},
				}}},
				selectctl.Content{View: core.View{Children: []core.Node{
					selectctl.SelectAll{View: core.View{TestID: "all", Children: text("All")}},
					selectctl.List{Item: row},
				}}},
			}}},
			autocomplete.Root{Name: "city", InlineComplete: true, Items: []autocomplete.Option{
				{Value: "Berlin"}, {Value: "Boston"}, {Value: "Lisbon"},
			}, View: core.View{Label: "City", Children: []core.Node{
				autocomplete.Input{View: core.Input{TestID: "city", Placeholder: "Type a city"}},
				autocomplete.Content{View: core.View{Children: []core.Node{
					autocomplete.List{},
					autocomplete.Empty{View: core.View{Children: text("Any city")}},
				}}},
			}}},
		}},
	}
}
```

## Files

`fileinput.Root` holds `[]fileinput.File` (a `core.File` with `RelativePath` for files read from a folder). A `Trigger` opens `Scope.PickFiles` (with `Directory`, `PickDirectories`; with `Capture`, the camera where `Env.CanTakePhoto`), a `Dropzone` takes files and folders dropped from another app and, with `Paste`, Mod+V, and the `List` is one Tab stop whose Delete and Backspace remove the focused file. Every file is checked against `Accept` (`"image/*"`, `"image/png"`, `".pdf"`), `MinSize`, `MaxSize`, `Validate` and `MaxFiles` (one without `Multiple`, where a new file replaces the old); `OnReject` gets the refused ones with `RejectFileType`, `RejectTooLarge`, `RejectTooSmall`, `RejectTooMany` or `Validate`'s own reason. Changes carry `ReasonPicker`, `ReasonDrop`, `behavior.ReasonPaste`, `behavior.ReasonKeyboard`, `ReasonRemovePress`, `behavior.ReasonReset` or `behavior.ReasonImperative`, and are announced politely:

```go
// Attachments takes images and PDFs chosen, dropped or pasted, up to five
// of 10 MB each.
func Attachments(cx *core.Scope) core.Node {
	return fileinput.Root{
		Multiple: true,
		Accept:   []string{"image/*", ".pdf"},
		MaxFiles: 5,
		MaxSize:  10 << 20,
		OnReject: func(rs []fileinput.Rejection, _ *primitive.Details) { rejected = rs },
		View: core.View{Label: "Attachments", Style: core.Style{Gap: 8}, Children: []core.Node{
			fileinput.Dropzone{Paste: true, View: core.View{TestID: "drop", Class: "data-dragging:opacity-50", Children: []core.Node{
				fileinput.Trigger{View: core.View{TestID: "choose", Children: text("Choose files")}},
			}}},
			fileinput.List{View: core.View{TestID: "files"}, Row: func(cx *core.Scope, file func() fileinput.File) core.Node {
				name := fileinput.RelativePath(file())
				return fileinput.Item{View: core.View{TestID: name, Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					core.Text{ContentFunc: func() string { return name + " · " + fileinput.FormatFileSize(file().Size) }},
					fileinput.ItemRemove{View: core.View{Label: "Remove " + name, Children: text("×")}},
				}}}
			}},
		}},
	}
}
```

Folders are read off the UI goroutine, skipping `IsSystemFile` names (`.DS_Store`, `._*`, `Thumbs.db`, `desktop.ini`, `__MACOSX`, ...); the Root is busy and shows `data-loading:` meanwhile. A Dropzone shows `data-dragging:` while files are over it with `data-accept:` or `data-reject:` (full or read-only: desktops hand over the files only at the drop, so their types, sizes and count are checked then), and `data-rejected:` after a refusal; a folder dropped or pasted without `Directory` is refused as `RejectFileType`, a click focuses a `Paste` Dropzone, and a pasted image arrives as `image.png`. On Windows nsgo's announcements do not reach screen readers yet, so show the List and refusals on screen; `StatusOf(cx)` reads the same inside the Root and `Controller.Dragging` / `Rejections` outside it. For a window-wide target, give the window's outermost view a `Dropzone{Target: ctl}` with the Root's `Controller`; Dropzones inside it take what is dropped over them first. `FormatFileSize` ("1.5 MB") and `FormatFileSizeBinary` ("1.5 MiB") format sizes.

## Trigger menu

`triggermenu.Root` lists suggestions at the caret of its `Input` after a trigger. Each `Trigger` is data: `Char`, `Boundary` (`BoundaryWord` by default, so `mail@` does not open; `BoundaryStart` for commands; `BoundaryLine`, `BoundaryAny`), `Spaces` (how many the query may hold, `SpacesAny`), `Pattern` (each character), `MaxLength`, `Items` / `ItemsFunc` filtered by `Filter` or `FilterFunc`, or `Load` (an async loader whose results show as they are), `Insert` (the replacement, `Char` + label + space by default) and `After` (`AfterCompose`, `AfterContinue` for the next part of a path, `AfterSubmit`, which Tab never does). A `Suggestion` with `Args` is a command: its arguments are typed after it, `Hint` shows the ones left at the caret, an argument's `Items` or `Load` are listed while it is typed, Tab takes one and moves on, and Enter finishes once only optional ones remain, when `OnSelect` gets `Selection.Args`.

Typing opens a match, moving the caret into one does not, and moving it out closes it (`ReasonCaretMove`). Escape dismisses the match: typing in it keeps it closed and `Shortcut` (Control+Space) reopens it (`ReasonShortcut`). Mod+Z right after a choice puts the query back. While an input method composes, nothing opens and the keys are the input method's. `Item.OnSelect` and `Root.OnSelect` can cancel the insertion with `Details.Cancel()`; `Resolve` finishes it later. Render an `Empty` in `Content` to keep the menu open while nothing matches. Inside a `tokeninput.Root` the `Input` is the token input's: a choice becomes a token, pending while `Resolve` runs and removed if it fails. `NewController` opens a trigger at the caret, closes, inserts and reads the query:

```go
// Composer is a message field with @ mentions and / commands.
func Composer(cx *core.Scope, sent *[]triggermenu.Selection) core.Node {
	people := []triggermenu.Suggestion{
		{Value: "ada", Label: "Ada Lovelace", Group: "Team"},
		{Value: "alan", Label: "Alan Turing", Group: "Team"},
	}
	commands := []triggermenu.Suggestion{
		{Value: "status", Label: "status", Args: []triggermenu.Arg{
			{Name: "status", Hint: "<status>", Required: true, Items: []string{"available", "busy", "away"}},
			{Name: "until", Hint: "[until]", Items: []string{"30m", "1h", "today"}},
		}},
	}
	return triggermenu.Root{
		Triggers: []triggermenu.Trigger{
			{Char: "@", Items: people, Spaces: 1},
			{Char: "/", Boundary: triggermenu.BoundaryStart, Items: commands},
		},
		OnSelect: func(sel triggermenu.Selection, _ *primitive.Details) { *sent = append(*sent, sel) },
		View: core.View{Label: "Message", Children: []core.Node{
			triggermenu.Input{View: core.Input{TestID: "message", Placeholder: "Type @ or /"}},
			triggermenu.Hint{View: core.View{Style: core.Style{Opacity: core.Alpha(0.5)}}},
			triggermenu.Content{View: core.Overlay{TestID: "suggestions", Children: []core.Node{
				triggermenu.Status{},
				triggermenu.Empty{View: core.View{Children: text("No match")}},
				triggermenu.List{
					Row: func(cx *core.Scope, s func() triggermenu.Suggestion) core.Node {
						return triggermenu.Item{Value: s().Value, View: core.View{TestID: "s-" + s().Value, Children: []core.Node{
							triggermenu.ItemText{},
						}}}
					},
					Separator: func(cx *core.Scope) core.Node {
						return triggermenu.Separator{View: core.View{Style: core.Style{Height: core.Pt(1)}}}
					},
				},
			}}},
		}},
	}
}
```

## Color picker

`colorpicker` builds on `value/color`, `behavior.Area` and `behavior.Listbox`. `Root` holds a `value/color.Color` in a working `Space` (`HSV` by default, or `HSL`, `SRGB`, `OKLCH`; `SpaceFunc` switches reactively), formats it with `Format` (`FormatAuto`, `FormatHex`, `FormatRGB`, `FormatHSL`, `FormatHSV`, `FormatOKLCH`, `FormatDisplayP3`), checks it against `Gamut` (`SRGB` by default, or `DisplayP3`) with `data-out-of-gamut` states, participates in `form.Root` and `field.Root`, and exposes `StateOf` / `AreaStateOf` / `SliderStateOf` for styling.

Parts: `Area` / `AreaThumb` (2D surface; defaults to S/V, S/L, R/G or C/L for the active space), `Slider` / `SliderThumb` (`Channel` and `Horizontal`/`Vertical` orientation), `Swatch`, `Input`, `ChannelInput`, `EyeDropper` (enabled only where `Env.CanPickScreenColor` is true, otherwise disabled with `data-unsupported`), and `Swatches` / `SwatchItem` (a preset listbox). Dragging reports live values to `OnValueChange` and commits once via `OnValueCommit` when the drag ends; arrow keys step by one unit, Shift multiplies by 10, PageUp/PageDown move a tenth of the channel range, Home/End jump to bounds, and Escape in `Input` or `ChannelInput` reverts draft text. Agents read `"value"`, `"space"`, `"gamut"`, `"outOfGamut"` and `"channels"`, and act with `"setValue"`, `"setChannel"` and `"fitGamut"`:

```go
// BrandColorPicker is a color picker with 2D area, hue slider, swatch, inputs,
// eye dropper and preset swatches.
func BrandColorPicker(cx *core.Scope) core.Node {
	ctl := colorpicker.NewController()
	return colorpicker.Root{
		Space:        color.HSV,
		Format:       colorpicker.FormatHex,
		Gamut:        color.SRGB,
		DefaultValue: color.New(color.HSV, 217, 76, 96),
		Controller:   ctl,
		Name:         "brand",
		View: core.View{Label: "Brand color", Children: []core.Node{
			colorpicker.Area{View: core.View{TestID: "area", Style: core.Style{Width: core.Pt(220), Height: core.Pt(140)}, Children: []core.Node{
				colorpicker.AreaThumb{View: core.View{TestID: "area-thumb", Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}}},
			}}},
			colorpicker.Slider{Channel: colorpicker.ChannelHue, View: core.View{TestID: "hue", Style: core.Style{Width: core.Pt(220), Height: core.Pt(16)}, Children: []core.Node{
				colorpicker.SliderThumb{View: core.View{TestID: "hue-thumb", Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}}},
			}}},
			colorpicker.Swatch{View: core.View{TestID: "swatch", Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}}},
			colorpicker.Input{View: core.Input{TestID: "input"}},
			colorpicker.ChannelInput{Channel: colorpicker.ChannelAlpha, View: core.Input{TestID: "alpha"}},
			colorpicker.EyeDropper{View: core.View{TestID: "dropper", Children: text("Pick")}},
			colorpicker.Swatches{View: core.View{TestID: "swatches", Children: []core.Node{
				colorpicker.SwatchItem{Value: color.New(color.SRGB, 1, 0, 0), View: core.View{TestID: "sw-red", Label: "Red", Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}}},
			}}},
		}},
	}
}
```

## Image cropper

`imagecropper.Root` crops, zooms, turns and mirrors a picture. The crop is a `value/image.Region` in pixels of the oriented image (`Crop` / `DefaultCrop`, cancelable `OnCropChange`, `OnCropCommit` once a drag, pinch, key or press ends; Escape during a drag puts it back), fitted to `AspectRatio`, `MinWidth` / `MinHeight` and the image. `ModeBox` (default) moves the `Selection` and resizes it by eight `Handle` positions (`behavior.ResizeN` … `ResizeNW`) over the fitted image, the wheel, a pinch and +/− zooming the view up to `MaxZoom`; `ModeFrame` keeps the `Selection` still in the middle of the `Viewport` (`Padding` around it) and pans and zooms the image under it, as for a profile picture. On the focused `Selection` the arrows move the crop `Step` pixels (Shift and Page Up / Page Down ×10), Home/End to the edges; on a `Handle` the arrows move its edges, Page Up / Page Down grow and shrink it ten Steps, Home/End make the crop smallest or largest; + / − zoom by `ZoomStep`, R and Shift+R turn (`ReasonRotateKey`). `Selection` and `Handle` are sliders (`contract.PatternSlider`) whose value text is `Text` (`CropText`: "Crop 120 by 80 at 10, 20"), announced after key changes. `Zoom{Out}`, `Rotate{CounterClockwise}` and `Flip{Vertical}` (pressed while mirrored) are buttons; `Grid{Lines, Line}` draws thirds. `Shape` (`image.Circle`) shows as `[&[data-shape=circle]]:` and shapes `Controller.CropImage`; the mode shows as `[&[data-mode=box]]:` / `[&[data-mode=frame]]:`, a Handle's position as `[&[data-position=ne]]:`, and a pointer moving the crop as `data-dragging:`. Views inside the Root read `primitive.Var(cx, "image-cropper-aspect-ratio")` and `"image-cropper-zoom"`. Without `ImageSize` the size the `Image` loads is used; the picture sits in a view as large as the `Viewport` that shows `image-cropper-image`. The `Controller` reads and sets `Crop`, `Zoom`, `Rotate`, `Flip`, `Reset` and writes the image:

```go
// PhotoCropper crops a photo to a square, round for a profile picture,
// and saves it as a 256-pixel PNG each time a change ends.
func PhotoCropper(cx *core.Scope, photo image.Image, saved *[]byte) core.Node {
	ctl := imagecropper.NewController()
	var handles []core.Node
	for _, h := range []behavior.ResizeHandle{behavior.ResizeNW, behavior.ResizeNE, behavior.ResizeSE, behavior.ResizeSW} {
		handles = append(handles, imagecropper.Handle{Position: h, View: core.View{TestID: "h-" + h.String(),
			Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), Background: core.RGB(0xffffff)}}})
	}
	return imagecropper.Root{
		ImageSize: photo.Bounds().Size(), AspectRatio: 1, Shape: crop.Circle, MinWidth: 64, MinHeight: 64,
		Controller: ctl,
		OnCropCommit: func(_ crop.Region, _ *primitive.Details) {
			*saved, _ = ctl.CropImage(photo, crop.CropOptions{Width: 256})
		},
		View: core.View{Label: "Profile photo", Children: []core.Node{
			imagecropper.Viewport{View: core.View{Style: core.Style{Width: core.Pt(320), Height: core.Pt(240)}, Children: []core.Node{
				imagecropper.Image{View: core.Image{Source: core.ImageSource{Pixels: rgba(photo)}}},
				imagecropper.Selection{View: core.View{TestID: "crop", Class: "[&[data-shape=circle]]:rounded-full",
					Style: core.Style{BorderWidth: 1, BorderColor: core.RGB(0xffffff)},
					Children: append([]core.Node{
						imagecropper.Grid{Line: core.View{Style: core.Style{Background: core.RGBA(0xffffff, 0.5)}}},
					}, handles...)}},
			}}},
			imagecropper.Zoom{View: core.View{Children: text("+")}},
			imagecropper.Zoom{Out: true, View: core.View{Children: text("−")}},
			imagecropper.Rotate{View: core.View{TestID: "rotate", Children: text("Rotate")}},
			imagecropper.Flip{View: core.View{Children: text("Flip")}},
		}},
	}
}
```

## Waterfall

`waterfall.Root[K]` draws requests or a trace's spans on a shared time axis as a tree grid. `Items` (tracked) are `waterfall.Item{Key, Label, Start, Duration, Disabled, Children}` in the axis's unit (milliseconds for the default `Format`); `Row` builds each visible row from `RowData` (`Item`, `Index`, `Count()`, `Level`, `Position` / `Size`, `Branch`, `Expanded()`, `Selected()`) as a `Row` holding a `RowHeader` (with an `Indicator` that a press expands) and `Cell`s — without `Row` it shows the label and a `Bar`. It is a tree grid (`RoleTreeGrid`, `RoleRowHeader`, row level, index and count for screen readers). The rows are virtualized in `List` (size it). Put a `HeaderRow` of `ColumnHeader`s in `View.Children`; the timeline's header holds the `Axis`, which renders a `Tick` per round time (`Count`, `Tick` factory with `TickData{Value, Label}`; `waterfall.Ticks(range, count)` gives the same times for an axis of your own) and pans and zooms the `Range` with the wheel (Control/Command to zoom), a pinch and a drag. `Mark{At}` is a line at a time of yours. State: the selection (`Value` / `DefaultValue` / `OnValueChange` / `OnValueCommit`, `Multiple`, `ReadOnly`), the expanded rows (`Expanded` / `DefaultExpanded` / `OnExpandedChange`) and the `Range` (`Range` / `DefaultRange` / `OnRangeChange` / `OnRangeCommit`; the zero Range shows the items' extent, `MinSpan` limits zooming in). Keys: one Tab stop; Up/Down, Page Up/Down, Mod+Home/End between rows; on a row Right expands or enters its first cell and Left collapses or goes to the parent, Home/End go to the first and last row; on a cell Right/Left move between cells and Home/End to the row's edges; typing jumps by label; Enter, Space or a press selects. `Format(v, locale)` (default `waterfall.FormatMilliseconds`) and `Locale` write times; `GetBarLabel(item, start, duration)` is what screen readers hear on a `Bar` ("Start 120 ms, duration 30 ms"). States: `[&[data-level=2]]:`, `[&[data-branch]]:`, `data-expanded:`, `data-selected:`, `data-disabled:`, `[&[data-outside]]:` (a bar or mark outside the Range); variables `waterfall-level` (in a row), `waterfall-start` / `waterfall-size` (in a `Bar`), `waterfall-tick`, `waterfall-mark`, all percentages of the Range but the level. The `Controller` expands and collapses (`Expand`, `Collapse`, `ExpandAll`, `CollapseAll`, `Reveal`), reads `RowCount` / `RowIndex`, and moves the Range (`SetRange`, `Zoom`, `ZoomBy(factor, at)`, `PanBy`, `Fit`); agents have the same as actions. Check it with `contract.PatternTreeGrid`:

```go
// Requests shows a trace's spans on a shared time axis: a name column and
// a timeline whose bars sit where their start and duration put them.
func Requests(spans []waterfall.Item[string], ctl *waterfall.Controller[string]) core.Node {
	bar := core.Func(func(cx *core.Scope) core.Node {
		start, size := primitive.Var(cx, "waterfall-start"), primitive.Var(cx, "waterfall-size")
		return core.View{Class: "absolute inset-y-1 rounded bg-blue-500", StyleFunc: func() core.Style {
			return core.Style{Left: core.Pct(float32(start())), Width: core.Pct(float32(size()))}
		}}
	})
	return waterfall.Root[string]{
		Controller: ctl,
		Items:      func() []waterfall.Item[string] { return spans },
		List:       core.List{Style: core.Style{Height: core.Pt(240)}},
		View: core.View{Label: "Trace", Children: []core.Node{
			waterfall.HeaderRow{View: core.View{Children: []core.Node{
				waterfall.ColumnHeader{View: core.View{Class: "w-40", Children: text("Span")}},
				waterfall.ColumnHeader{View: core.View{Class: "w-96", Children: []core.Node{
					waterfall.Axis{View: core.View{Class: "relative h-5 overflow-hidden"}},
				}}},
			}}},
		}},
		Row: func(row waterfall.RowData[string]) core.Node {
			return waterfall.Row{View: core.View{TestID: row.Item.Key, Class: "data-selected:bg-blue-50", Children: []core.Node{
				waterfall.RowHeader{View: core.View{Class: "w-40 flex-row gap-1", Children: []core.Node{
					waterfall.Indicator{View: core.View{Class: "w-3 [&[data-branch]]:after:content-['▸'] data-expanded:rotate-90"}},
					core.Text{Content: row.Item.Label},
				}}},
				waterfall.Cell{View: core.View{Class: "relative w-96 h-6 overflow-hidden", Children: []core.Node{
					waterfall.Bar{View: core.View{Class: "absolute inset-0 data-outside:hidden", Children: []core.Node{bar}}},
				}}},
			}}}
		},
	}
}
```

## Forms

`form.Root` submits the controls inside it: `form.Submit`, Enter in a single-line input, `Controller.Submit()` or the agent action `submit` validates every control first. Constraints live on the `field.Root`; `Validate` sees every value, and `Errors` adds a server's messages by name. `Values` hold the controls' own Go types, one entry per value, without disabled controls. `field.FieldSet` disables or names a group of fields:

```go
// SignUp is a form that validates, submits and resets its fields.
func SignUp(cx *core.Scope) core.Node {
	required := func() bool { return true }
	return form.Root{
		OnSubmit: func(values form.Values, _ *primitive.Details) { created = values },
		View: core.View{Label: "Sign up", Style: core.Style{Gap: 8}, Children: []core.Node{
			field.Root{Name: "email", Label: "Email", Type: "email", Required: required,
				View: core.View{Children: []core.Node{
					field.Label{},
					nsgoui.Input{TestID: "email"},
					field.Error{Match: form.ValueMissing, View: core.View{Children: text("Enter your email.")}},
					field.Error{Match: form.TypeMismatch, View: core.View{Children: text("That is not an email.")}},
				}}},
			field.Root{Label: "Seats", Validate: func(v any, all form.Values) string {
				if all.String("plan") == "free" && v.(float64) > 1 {
					return "The free plan has one seat."
				}
				return ""
			}, View: core.View{Children: []core.Node{
				numberinput.Root{Name: "seats", Min: 1, Max: 50, DefaultValue: 1,
					View: core.View{Children: []core.Node{numberinput.Input{View: core.Input{TestID: "seats"}}}}},
				field.Error{},
			}}},
			field.FieldSet{Label: "Plan", View: core.View{Children: []core.Node{
				field.Legend{},
				radiogroup.Root{Name: "plan", DefaultValue: "free", View: core.View{Label: "Plan", Children: []core.Node{
					radiogroup.Item{Value: "free", View: core.View{TestID: "free", Label: "Free", Children: text("Free")}},
					radiogroup.Item{Value: "team", View: core.View{TestID: "team", Label: "Team", Children: text("Team")}},
				}}},
			}}},
			form.Submit{View: core.View{TestID: "create", Children: text("Create account")}},
			form.ResetButton{View: core.View{TestID: "reset", Children: text("Reset")}},
		}},
	}
}
```

## Feedback

A tooltip's `Label` describes the control inside its `Trigger`, or names it with `Type: tooltip.TypeLabel`; shortcut hints, tap-to-open on touch screens and shared triggers are in [build-interface.md](build-interface.md#tooltips-and-cards). A drawer closes on Escape, a backdrop press, `Close` or a drag toward its `Side`; snap points, a handle and an edge to pull it in from are in [build-interface.md](build-interface.md#sheets-and-confirmations). Toasts come from a `toast.Manager`; render one `Toaster` for them, which agents see as `"Notifications"` unless you give a `Label`. A `MessageAction.OnAction` that finishes later holds its toast, and the timers, until it succeeds ([build-interface.md](build-interface.md#slow-actions)):

```go
// Feedback shows a tooltip, a drawer and a toast with an action.
func Feedback(cx *core.Scope) core.Node {
	toasts := toast.NewManager(cx)
	undone := core.NewSignal(cx, false)
	return core.View{Style: core.Style{Gap: 12, Width: core.Pt(390), Height: core.Pt(600)}, Children: []core.Node{
		tooltip.Root{Label: "Copies the deploy URL", Children: []core.Node{
			tooltip.Trigger{View: core.View{Children: []core.Node{
				nsgoui.Button{TestID: "copy", Label: "Copy URL", Text: "Copy URL", OnPress: func() {}},
			}}},
			tooltip.Content{Side: behavior.SideTop, SideOffset: 4, View: core.View{TestID: "copy-tip", Children: text("Copies the deploy URL")}},
		}},
		drawer.Root{Label: "Environment", Children: []core.Node{
			drawer.Trigger{View: core.View{TestID: "environment", Children: text("Environment")}},
			drawer.Backdrop{View: core.View{Style: core.Style{Background: core.RGBA(0x000000, 0.4)}}},
			drawer.Content{Side: drawer.SideEnd, View: core.View{TestID: "environment-panel", Style: core.Style{Width: core.Pt(280)}, Children: []core.Node{
				drawer.Title{View: core.View{Children: text("Environment")}},
				drawer.Close{View: core.View{Children: text("Done")}},
			}}},
		}},
		nsgoui.Button{TestID: "deploy", Label: "Deploy", Text: "Deploy", OnPress: func() {
			toasts.Add(toast.Message{Title: "Deployed", Action: &toast.MessageAction{Label: "Undo", OnPress: func() { undone.Set(true) }}})
		}},
		toast.Toaster{Manager: toasts, View: core.View{TestID: "toasts"}},
	}}
}
```

## Accordion headings and toast kinds

Wrap an accordion `Trigger` in a `Header` (a heading of `Level` 3 by default, `data-open:` while its item is open). Each `Item` hears its own change first through `OnOpenChange`, which can cancel it, and `OnOpenChangeComplete` once its panel settles. `accordion.NewController()` reads and sets the open items and adds `Open`, `Close`, `Toggle`, `IsOpen`, `OpenAll` (with `Multiple`, else `ErrNotMultiple`) and `CloseAll`, all through those callbacks:

```go
// ReleaseNotes is an accordion of headed notes that a button opens all at
// once; the draft refuses to close.
func ReleaseNotes(cx *core.Scope) core.Node {
	ctl := accordion.NewController()
	note := func(value, label string, keepOpen bool) core.Node {
		return accordion.Item{
			Value: value,
			OnOpenChange: func(open bool, d *primitive.Details) {
				if !open && keepOpen {
					d.Cancel() // before Root.OnValueChange
				}
			},
			View: core.View{Children: []core.Node{
				accordion.Header{View: core.View{Children: []core.Node{ // a level 3 heading
					accordion.Trigger{View: core.View{TestID: value, Label: label, Children: text(label)}},
				}}},
				accordion.Content{View: core.View{TestID: value + "-body", Children: text(label + " notes")}},
			}},
		}
	}
	return core.View{Children: []core.Node{
		nsgoui.Button{TestID: "open-all", Text: "Expand all", OnPress: func() { _ = ctl.OpenAll() }},
		accordion.Root{Multiple: true, Controller: ctl, View: core.View{Label: "Release notes", Children: []core.Node{
			note("v1", "Version 1", false),
			note("draft", "Draft", true),
		}}},
	}}
}
```

A toast's `Type` (`TypeSuccess`, `TypeInfo`, `TypeWarning`, `TypeError`, `TypeLoading`) shows as `data-type-*:`; a loading toast is busy and stays until it is updated. `Manager.Promise` shows `Loading`, then `Success` or `Error` once the work calls `done`, from any goroutine; a toast dismissed meanwhile stays dismissed:

```go
// Save shows a toast that loads while the save runs, then says it is saved
// or why it failed.
func Save(toasts *toast.Manager, save func() error) {
	toasts.Promise(toast.PromiseMessages{
		Loading: toast.Message{Title: "Saving"},
		Success: toast.Message{Title: "Saved"},
		Error: func(err error) toast.Message {
			return toast.Message{Title: "Not saved", Description: err.Error()} // read out at once
		},
	}, func(done func(error)) {
		go func() { done(save()) }()
	})
}
```

`PriorityHigh` toasts, errors unless their `Priority` says, are read out at once and take a place ahead of low ones past `Limit`. `Message.Cancel` adds a button that closes the toast with `toast.ReasonCancel`; `Dismissible` returning false keeps swipes, Escape and `Close` from closing it. A `Close{OnAction}` holds the toast until its action succeeds, and the timers also hold while the window is inactive. `Side` (bottom, or `behavior.SideTop`, newest on top) and `Align` place the region, and swipes go toward the side or the aligned edge. `toast.StateOf(cx)` gives a toast's `Index`, `Front`, `Height` and `Offset` and the stack's `FrontHeight`, `StackHeight` and `Expanded` (under the pointer or the focus, or always with `Expanded`); `toast.StackOf(cx)` gives the stack to the region's own children:

```go
// Notices lays toasts at the top center, each showing its type, with a
// Cancel part, and fading behind the newest until the stack expands.
func Notices(toasts *toast.Manager) core.Node {
	return toast.Toaster{
		Manager: toasts,
		Side:    behavior.SideTop,
		Align:   core.AlignCenter,
		View:    core.View{TestID: "notices", Style: core.Style{Gap: 8}},
		Toast: func(cx *core.Scope, msg func() toast.Message) core.Node {
			st := toast.StateOf(cx)
			return toast.Toast{View: core.View{
				TestID: msg().ID,
				Class:  "data-type-error:border-red-600 data-type-success:border-green-600",
				StyleFunc: func() core.Style {
					if st.Expanded() || st.Front() {
						return core.Style{}
					}
					return core.Style{Opacity: core.Alpha(1 - 0.2*float32(st.Index()))}
				},
				Children: []core.Node{
					toast.Title{}, toast.Description{}, toast.Action{}, toast.Cancel{},
					toast.Close{View: core.View{Children: text("×")}}, // not for a toast that is not Dismissible
				},
			}}
		},
	}
}
```

## Listbox and combobox

`listbox.Root` lays its options along `Orientation` (`listbox.Horizontal` takes Left and Right, mirrored in RTL). `VirtualFocus` keeps the focus on the Root and marks the highlighted option; `Deselectable` lets a press clear a single selection. `ItemIndicator` renders inside an `Option` while it is selected (`KeepMounted` to style it instead), and `ItemIcon` is a decorative picture. Page Up and Page Down move `PageSize` options (10); a multiple listbox takes Shift ranges, mod+Shift+Home and End, and mod+A, which clears once everything is selected:

```go
// Sizes is a row of sizes keeping the focus on the row: Left and Right
// move the selection, and a press on the selected size clears it.
func Sizes(cx *core.Scope) core.Node {
	var options []core.Node
	for _, s := range []string{"S", "M", "L"} {
		options = append(options, listbox.Option[string]{Value: s, View: core.View{TestID: "size-" + s, Label: s, Children: []core.Node{
			listbox.ItemIndicator{View: core.View{Children: text("•")}},
			core.Text{Content: s},
		}}})
	}
	return listbox.Root[string]{
		Orientation:  listbox.Horizontal,
		VirtualFocus: true,
		Deselectable: true,
		DefaultValue: []string{"M"},
		View:         core.View{TestID: "sizes", Label: "Size", Style: core.Style{Direction: core.Row}, Children: options},
	}
}
```

A long list gives its options as `Items` and renders them with a `VirtualList`: the keys still reach every option, the Tab stop stays rendered, and each option tells screen readers its place in the set. `Row` gets the row so a kept copy can take its own `TestID`, and `Heading` renders a group:

```go
// People renders a long multiple list near its viewport: each option says
// its place ("12 of 400") and the keys reach every one.
func People(cx *core.Scope, people []listbox.Item[string]) core.Node {
	return listbox.Root[string]{
		Multiple: true,
		Items:    people,
		View: core.View{Label: "People", Children: []core.Node{
			listbox.VirtualList[string]{
				View:          core.List{Style: core.Style{Height: core.Pt(240)}},
				EstimatedSize: 28,
				Heading: func(cx *core.Scope, team string) core.Node {
					return listbox.GroupLabel{View: core.View{Children: text(team)}}
				},
				Row: func(cx *core.Scope, it listbox.Item[string], row behavior.VirtualRow) core.Node {
					id := it.Value
					if row.Kept {
						id += "-kept"
					}
					return listbox.Option[string]{Value: it.Value, View: core.View{TestID: id, Children: text(it.Label)}}
				},
			},
		}},
	}
}
```

A multiple `combobox` shows its selection as `Chips` (`Limit` with a `ChipsOverflow` while the focus is elsewhere): Backspace in the empty input removes the last chip, Left moves to the chips and Backspace or Delete removes the focused one. `SelectAll` selects what shows, or a `Group` of it inside a `List.Heading`; `MaxSelected` disables the rest once reached. `Create` shows for text that names no item (`MinLength`) and runs `OnCreate`, which may finish later. Picks clear the text unless `KeepQuery`. `ItemText` bolds what the text matched:

```go
// Labels picks labels as chips and creates the ones it does not have.
func Labels(cx *core.Scope, items *core.Signal[[]combobox.Item[string]]) core.Node {
	return combobox.Root[string]{
		ItemsFunc:   items.Get,
		Multiple:    true,
		MaxSelected: 5,
		OnCreate: func(text string, done func(string, error)) {
			key := strings.ToLower(text)
			items.Set(append(items.Get(), combobox.Item[string]{Value: key, Label: text}))
			done(key, nil)
		},
		View: core.View{Label: "Labels", Style: core.Style{Direction: core.Row, Wrap: core.Wrap}, Children: []core.Node{
			combobox.Chips[string]{Limit: 3, Chip: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
				it := item()
				return combobox.Chip[string]{Value: it.Value, View: core.View{TestID: "chip-" + it.Value, Children: []core.Node{
					core.Text{Content: it.Label},
					combobox.ChipRemove{View: core.View{Children: text("×")}},
				}}}
			}},
			combobox.ChipsOverflow{},
			combobox.Input{View: core.Input{TestID: "labels", Placeholder: "Add labels"}},
			combobox.Content{View: core.Overlay{Placement: core.PlaceBottom, Children: []core.Node{
				combobox.SelectAll{View: core.View{Children: text("Select all")}},
				combobox.List[string]{
					Heading: func(cx *core.Scope, group string) core.Node {
						return combobox.SelectAll{Group: group, View: core.View{Children: []core.Node{
							combobox.GroupLabel{View: core.View{Children: text(group)}},
						}}}
					},
					Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
						return combobox.Option[string]{Value: item().Value, View: core.View{TestID: "label-" + item().Value, Children: []core.Node{
							combobox.ItemIndicator{View: core.View{Children: text("✓")}},
							combobox.ItemText{},
						}}}
					},
				},
				combobox.Create{View: core.View{TestID: "create"}},
			}}},
		}},
	}
}
```

Options from a server come from `behavior.NewAsyncOptions` (debounced, `MinLength`, the load a newer query replaces canceled, `LoadMore` for pages): pass its `Items`, `Loading`, `Err` and `LoadMore`, and `NoFilter` since the server filtered. `Status` says loading or the error, the number of results is announced as it settles (`CountMessage`), and `Presentation: behavior.PresentAuto` lays the popup in a sheet on phones:

```go
// Cities loads its options from a server as the text changes.
func Cities(cx *core.Scope, search behavior.AsyncLoad[combobox.Item[string]]) core.Node {
	query := core.NewSignal(cx, "")
	cities := behavior.NewAsyncOptions(cx, behavior.AsyncOptionsConfig[combobox.Item[string]]{
		Query: query.Get, Load: search, MinLength: 2,
	})
	return combobox.Root[string]{
		ItemsFunc:          cities.Items,
		NoFilter:           true,
		Highlight:          combobox.HighlightOnInput,
		Loading:            cities.Loading,
		Error:              cities.Err,
		OnLoadMore:         cities.LoadMore,
		InputValue:         query.Get,
		OnInputValueChange: func(v string, _ *primitive.Details) { query.Set(v) },
		View: core.View{Label: "City", Children: []core.Node{
			combobox.Input{View: core.Input{TestID: "city"}},
			combobox.Clear{View: core.View{Children: text("×")}},
			combobox.Content{Presentation: behavior.PresentAuto, View: core.Overlay{Children: []core.Node{
				combobox.Status{},
				combobox.VirtualList[string]{
					View:          core.List{Style: core.Style{MaxHeight: core.Pt(240)}},
					EstimatedSize: 28,
					Row: func(cx *core.Scope, it combobox.Item[string], _ behavior.VirtualRow) core.Node {
						return combobox.Option[string]{Value: it.Value, View: core.View{Children: []core.Node{combobox.ItemText{}}}}
					},
				},
				combobox.Empty{View: core.View{Children: text("No city")}},
			}}},
		}},
	}
}
```

## Command palette and tree

`command.Dialog` opens on Mod+K and agents `run` commands by label while it is closed. A tree with `OnMove` is reordered by pointer, keyboard (Space, arrows, Enter) and the agent `move` action; the app moves its data and renders again:

```go
// Workspace shows a Mod+K command palette and a file tree users and agents
// reorder.
func Workspace(cx *core.Scope) core.Node {
	ran := core.NewSignal(cx, "")
	kids := core.NewSignalFunc(cx, map[string][]string{"": {"docs", "src", "README.md"}, "docs": {"guide.md"}},
		func(a, b map[string][]string) bool { return false })
	move := func(m tree.Move[string], _ *primitive.Details) {
		next := map[string][]string{}
		for parent, keys := range kids.GetUntracked() {
			next[parent] = slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return k == m.Key })
		}
		next[m.Parent] = slices.Insert(next[m.Parent], m.Index, m.Key)
		kids.Set(next)
	}
	var item func(key string) core.Node
	item = func(key string) core.Node {
		children := []core.Node{tree.Toggle{View: core.View{Children: text("▸")}}, core.Text{Content: key}}
		if keys := kids.Get()[key]; len(keys) > 0 {
			var nodes []core.Node
			for _, k := range keys {
				nodes = append(nodes, item(k))
			}
			children = append(children, tree.Group{View: core.View{Children: nodes}})
		}
		return tree.Item[string]{Value: key, View: core.View{TestID: "file-" + key, Label: key, Children: children}}
	}
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		command.Dialog{Label: "Command palette", Children: []core.Node{
			dialog.Trigger{View: core.View{TestID: "palette", Children: text("Commands ⌘K")}},
			dialog.Content{View: core.View{TestID: "palette-dialog", Children: []core.Node{
				command.Root{View: core.View{Label: "Commands", Children: []core.Node{
					command.Input{View: core.Input{TestID: "query", Placeholder: "Type a command"}},
					command.List{View: core.View{TestID: "commands", Children: []core.Node{
						command.Empty{View: core.View{Children: text("No results")}},
						command.Group{View: core.View{Label: "Project", Children: []core.Node{
							command.Item{OnSelect: func(v string, _ *primitive.Details) { ran.Set(v) }, View: core.View{TestID: "duplicate", Label: "Duplicate", Children: text("Duplicate")}},
							command.Item{OnSelect: func(v string, _ *primitive.Details) { ran.Set(v) }, View: core.View{TestID: "archive", Label: "Archive", Children: text("Archive")}},
						}}},
					}}},
				}}},
			}}},
		}},
		tree.Root[string]{OnMove: move, View: core.View{TestID: "files", Label: "Files", Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				var nodes []core.Node
				for _, k := range kids.Get()[""] {
					nodes = append(nodes, item(k))
				}
				return core.Group(nodes)
			}),
		}}},
	}}
}
```

## Command pages, data and loading results

A palette may declare its commands as data in `Root.Items`, rendered by `command.Entries`: groups, separators, and commands whose `Children` form a page. Opening a page empties the query; Escape clears the query and then goes back, and Backspace in the empty query goes back with the page's query put back (`Root.Pages` holds the stack). `Shortcut` runs a command whatever the query or page, `OnSelect` runs before `OnAction` and may cancel it, and an action that finishes later leaves the command pending (`data-pending:`, busy) or in the error state:

```go
// Palette lists commands declared as data: a group, a nested Theme page,
// a shortcut that runs whatever the query, and a sync that finishes later.
func Palette(cx *core.Scope, ran *core.Signal[string], sync primitive.AsyncAction) core.Node {
	pick := func(v string, _ *primitive.Details) { ran.Set(v) }
	return command.Root{
		Items: []command.Entry{
			{Group: true, Label: "File", Children: []command.Entry{
				{Value: "new", Label: "New file", Shortcut: "mod+alt+n", OnSelect: pick},
				// Opens a page; Escape, or Backspace in the empty query, goes back.
				{Value: "theme", Label: "Theme", Children: []command.Entry{
					{Value: "light", Label: "Light", OnSelect: pick},
					{Value: "dark", Label: "Dark", OnSelect: pick},
				}},
			}},
			{Separator: true},
			// Pending until sync calls done; OnSelect may cancel it first.
			{Value: "sync", Label: "Sync settings", OnAction: sync},
		},
		View: core.View{Label: "Commands", Children: []core.Node{
			command.Input{View: core.Input{TestID: "query", Placeholder: "Type a command"}},
			command.List{View: core.View{Children: []core.Node{
				command.Empty{View: core.View{Children: text("No results")}},
				command.Entries{
					Item: func(e command.Entry) core.View {
						return core.View{TestID: e.Value, Class: "flex-row gap-2 data-pending:opacity-50", Children: []core.Node{
							command.ItemText{}, // the label, the letters typed in bold
							command.Shortcut{},
						}}
					},
					Heading:   func(label string) core.View { return core.View{Children: text(label)} },
					Separator: func() core.View { return core.View{Style: core.Style{Height: core.Pt(1)}} },
				},
			}}},
		}},
	}
}
```

Results that load as the query changes come from `behavior.AsyncOptions`: pass `FilterMode: command.FilterNone`, its `Loading`, `Err` and `LoadMore`, and render them near the viewport with `command.VirtualList`:

```go
// IssueSearch loads issues as the query changes, a page at a time, into a
// virtual list with a status line.
func IssueSearch(cx *core.Scope, load behavior.AsyncLoad[command.Entry]) core.Node {
	query := core.NewSignal(cx, "")
	issues := behavior.NewAsyncOptions(cx, behavior.AsyncOptionsConfig[command.Entry]{Query: query.Get, Load: load})
	return command.Root{
		ItemsFunc:     issues.Items,
		FilterMode:    command.FilterNone, // the server filtered them
		Loading:       issues.Loading,
		Error:         issues.Err,
		OnLoadMore:    issues.LoadMore,
		Query:         query.Get,
		OnQueryChange: func(q string, _ *primitive.Details) { query.Set(q) },
		View: core.View{Label: "Issues", Children: []core.Node{
			command.Input{View: core.Input{TestID: "search"}},
			command.Status{View: core.View{TestID: "status"}}, // "Loading", then the error
			command.List{View: core.View{Children: []core.Node{
				command.Empty{View: core.View{Children: text("No issues")}},
				command.VirtualList{
					View: core.List{Style: core.Style{Height: core.Pt(200)}},
					Row: func(cx *core.Scope, e command.Entry, row behavior.VirtualRow) core.View {
						return core.View{TestID: e.Value, Style: core.Style{Height: core.Pt(30)}, Children: []core.Node{command.ItemText{}}}
					},
				},
			}}},
		}},
	}
}
```

## Checked, data and lazy trees

`Checkable` gives every item a checked state that Space, an `ItemCheckbox` part and the agent `check` / `setChecked` actions change; `CheckStrategy` (`behavior.TreeCheckLeaf` by default, `TreeCheckTrunk`, `TreeCheckBranch`, `TreeCheckIndependent`) says how a check spreads, and a partly checked branch reports `Indeterminate`. `Items` renders data such as `behavior.TreeFromPaths` builds, each item's View from `RenderItem`, which places `ItemData.Group`. `HasChildren` and `LoadChildren` load children the first time an item expands, on a goroutine of their own:

```go
// Uploads shows files from paths to check for upload, which a button
// expands, and a server tree loading its folders as they expand.
func Uploads(cx *core.Scope) core.Node {
	checked := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	ctl := tree.NewController[string]()
	row := func(d tree.ItemData[string]) core.View {
		children := []core.Node{core.View{TestID: d.Item.Key + "-row", Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
			tree.Toggle{View: core.View{TestID: d.Item.Key + "-toggle", Children: text("▸")}},
			tree.ItemCheckbox{View: core.View{TestID: d.Item.Key + "-check", Style: core.Style{Width: core.Pt(14), Height: core.Pt(14)},
				Class: "data-checked:bg-blue-600 data-indeterminate:bg-blue-300"}},
			core.Text{Content: d.Item.Label},
		}}}
		if d.Group != nil {
			children = append(children, core.View{Style: core.Style{Padding: core.Edges{Left: 16}}, Children: []core.Node{d.Group}})
		}
		return core.View{TestID: d.Item.Key, Class: "data-loading:opacity-60 data-failed:text-red-600", Children: children}
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		tree.Root[string]{
			View:            core.View{TestID: "upload", Label: "Upload"},
			Controller:      ctl,
			Checkable:       true, // leaves only: behavior.TreeCheckLeaf
			Checked:         checked.Get,
			OnCheckedChange: func(v []string, _ *primitive.Details) { checked.Set(v) },
			Items:           behavior.TreeFromPaths([]string{"src/main.go", "src/ui/view.go", "go.mod"}, "/"),
			RenderItem:      row,
		},
		nsgoui.Button{TestID: "expand-all", Text: "Expand all", OnPress: func() { _ = ctl.ExpandAll() }},
		tree.Root[string]{
			View:        core.View{TestID: "server", Label: "Server"},
			Mode:        tree.SelectNone,
			Items:       []behavior.TreeItem[string]{{Key: "/srv", Label: "srv"}},
			HasChildren: func(key string) bool { return !strings.HasSuffix(key, ".txt") },
			LoadChildren: func(key string, ctx context.Context) ([]behavior.TreeItem[string], error) {
				return listFolder(ctx, key) // on a goroutine of its own
			},
			RenderItem: row,
		},
	}}
}
```

`Current` marks the item of the page on show (`data-current:`), `OnAction` runs on a press or Enter and may finish later (`data-pending:`, `data-error:`; agents `activate` and `ActAsync` waits), `ExpandOnPress` expands branches on a press, and `Mode` chooses `tree.SelectSingle` (the default, following the focus), `SelectMultiple` or `SelectNone`, which selects nothing. Alt+Right / Alt+Left expand and collapse a whole subtree; `tree.NewController[K]()` adds `ExpandAll`, `CollapseAll`, `Reveal(key)` and `SetChecked(keys)` to `Value` / `SetValue`.

## Traps

- Swipe-to-dismiss comes with `drawer` (dragged, snapping between `SnapPoints`) and `toast`; `drawer.Root.NoCloseOnSwipe`, `toast.Toaster.NoSwipe` and `SwipeDirections` change it. Use `behavior.NewSwipe` for your own swipeable views.
- Render the `Toaster` once, near the app root: it lays its region over the app and its modals, and its toasts stay reachable (F6) while a modal is open.
- `tooltip.Content` never takes focus: put actions in a `hovercard` instead, which Tab moves into. Both stay closed under the pointer after Escape until it leaves.
- A trigger View wrapping a button is a Tab stop of its own for the press handlers the tooltip binds; give the button itself as the trigger (`Role`, `Label`, `OnPress` on the `Trigger`'s View) to keep one stop.
- `tree.Move.Index` counts the new parent's other children; insert at it after removing the item. Disabled items take no drops inside them.
- A `Checkable` tree checks with Space, so its keyboard no longer picks items up to drag; pointers and the agent `move` still do. `SetChecked` stores the keys as given, without spreading them through `CheckStrategy`.
- A failed `LoadChildren` leaves the item expanded with `data-failed:`; Right, or collapsing and expanding it, tries again. `ExpandAll` skips items whose children are still to load, and loaded children render through `RenderItem` even in a tree of `Item` nodes.
- A field's parts style on `PartStates`: `Disabled`, `Invalid`, `Focused` and the data states `disabled`, `invalid`, `valid`, `focused`, `filled`, `required`, `readonly` (`data-invalid:`, `data-filled:` classes); their slots are `field`, `field-label`, `field-description`, `field-error`, `field-group`, `field-control`, `fieldset` and `fieldset-legend`.
- A combobox puts the selection's label back in the input as the popup closes without a pick; `AllowCustomValue` keeps the text and clears a single selection it no longer names. A multiple combobox clears the text after a pick unless `KeepQuery`.
- An `Input` inside `combobox.Content` is the sheet's field, not a second combobox: the focus moves to it as the sheet opens and back as it closes. Give the outer `Input` a `Ref` of its own only before a `Label`.
- `listbox.Root.Items` and `combobox` items are what agents list, whatever renders; a `VirtualList` needs `Items` (a listbox without them collects the `Option`s it renders).
- A command palette filters fuzzily by default (`FilterMode`); markup `Item`s keep their order, data commands rank best first. Item views stay mounted while filtered out or on another `Page`, hidden, so their shortcuts run; inside a `command.Dialog` they run while it is open, and closing it empties the query and the pages.
- A palette's `Status` part silences its count announcements ("3 results"); `Empty` waits while `Loading` reports true.
- Files only drop on desktops and the web, and agents cannot add files: give touch screens a `Trigger`, and test drops with `nsgotest.App.DropFiles`, picks with `PickFiles` / `PickDirectories` and pastes with `ClipboardFiles`.
- Check these with the matching patterns in [testing.md](testing.md): the palette must be open for `PatternCommand`, and `PatternOTP` needs empty slots.
