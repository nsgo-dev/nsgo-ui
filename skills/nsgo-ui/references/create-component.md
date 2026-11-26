# Create a component

When no shipped component fits, assemble one the way nsgo-ui's own are built. Use `behavior` for focus and keyboard, and `primitive` for state, part binding and agent registration. The result then behaves, tests and talks to agents like the built-in ones.

## Building blocks

| Need | API |
| --- | --- |
| Register with the bridge (no-op without one), name, root part | `primitive.New(cx, primitive.Spec{Kind, Label, LabelFunc, Ref, Role, Disabled, Closed, Secret, Confirm})`, then `comp.Root(view)` |
| Controlled or uncontrolled value with cancelable changes | `primitive.NewState(cx, primitive.StateOptions[T]{Value, Default, Disabled, OnChange})`, or `NewStateFunc` for slices; `Get`, `Peek`, `Set(v, reason)`, `Update` |
| Show state to agents, emit changes to `Observe` | `primitive.Expose(comp, "open", state)`, `ExposeAs` to convert, `comp.SetState` for extra keys |
| Agent actions | `comp.Action("name", func(args []any) (any, error))`, with `primitive.ArgBool`/`ArgString`/`ArgFloat`/`ArgStrings`; return `primitive.ErrCanceled` when a callback vetoed |
| One value from a closed set (`setValue`) | `primitive.NewChoice(comp, state, items)` with `Spec.Closed: true`; `ItemSet` collects item parts mounted by children |
| Role, label, states and handlers on a caller's view | `primitive.Part{...}.Bind(view)` / `.BindInput(input)`; it merges with, and never replaces, the caller's handlers |
| Pane whose controls agents must reveal | `comp.Region(cx, key, shown)` in the pane's scope, then `comp.OnReveal` with `comp.Contains(key, target)` |
| One Tab stop and arrow keys / 2D arrows | `behavior.NewRovingFocus` (`Bind` each item, add `rf.Keys()`) / `behavior.NewGridFocus` |
| Trigger and panel | `behavior.NewDisclosure` (`BindTrigger`, `BindPanel`) |
| Popup, Escape and outside press, focus trap | `behavior.NewPopup`, `behavior.NewDismiss`, `LayerStack` |
| Type-to-jump, focus after delete, selection, shortcuts, input history | `Typeahead`, `FocusRecovery`, `Selection[K]`, `Shortcuts`, `InputHistory` |
| Numeric value: clamp, step, keys, fraction, format and parse | `behavior.NumberRange` (`Snap`, `StepBy`, `Key`, `Fraction`, `FromFraction`), `behavior.NumberFormat` |
| Stepper button that repeats while held | `behavior.NewRepeat` (`Bind` the button) |
| Tooltip or hover card timing, one open at a time | `behavior.NewHoverIntent` (`BindTrigger`, `BindContent`, `Keys`), `behavior.NewHoverGroup` |
| Filter items by a query, pagination pages | `behavior.NewFilter` / `FilterItems`, `behavior.PageRange` |
| Reorder or nest items by pointer and keyboard | `behavior.NewDragDrop[K]` (`Bind` each item last, add `dd.Keys()`, commit in `OnDrop`) |
| Drag a handle, swipe to dismiss | `behavior.NewMove` (`Bind`, `Keys`), `behavior.NewSwipe` (`Bind`) |
| Inherit a `field`'s label and states | automatic in `primitive.New`; `primitive.FieldOf(cx)` for hand-registered controls |

Read `go doc -all github.com/oneo-me/nsgo-ui/behavior` (or `/primitive`) for a block's options before using it.

## Recipe

1. Mirror the conventions: a struct with `View core.View` (never embedded) and `Value`/`DefaultValue`/`OnValueChange` or `Open`/`DefaultOpen`/`OnOpenChange` with `(value, *primitive.Details)` callbacks.
2. In `Render`: `primitive.New` first, then `primitive.NewState` with `Disabled: comp.Disabled`, so a disabled component (or field) blocks user and agent changes.
3. Expose state and add actions. Use `behavior.ReasonSelect`, `ReasonTriggerPress` and the like for user or agent requests, and `ReasonFocus` for reveals. `ReasonProgrammatic` bypasses `Disabled`.
4. Bind each part with `primitive.Part{...}.Bind`, or with a behavior's `Bind`, onto a view copied from the caller. Return `comp.Root(v)`.
5. Write its contract test ([testing.md](testing.md)).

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
		Closed:    true,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    r.Value,
		Default:  r.DefaultValue,
		Disabled: comp.Disabled,
		OnChange: r.OnValueChange,
	})
	choice := primitive.NewChoice(comp, state, func() []agent.Item { return stars })
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisHorizontal, HomeKeys: true})
	score := func() int { s, _ := strconv.Atoi(state.Get()); return s }

	v := r.View
	v.Style = core.Style{Direction: core.Row, Gap: 4}.Merge(v.Style)
	v.Children = slices.Clone(v.Children)
	for i, star := range stars {
		selected := func() bool { return choice.Is(star.Value) }
		pick := func() { choice.Select(star.Value, behavior.ReasonSelect) }
		v.Children = append(v.Children, rf.Bind(cx, primitive.Part{
			Role:     core.RoleRadio,
			Label:    star.Label,
			Disabled: comp.Disabled,
			Selected: selected,
			Checked:  selected,
			OnPress:  func(core.PressEvent) { pick() },
		}.Bind(core.View{
			TestID: "star-" + star.Value,
			Children: []core.Node{core.Text{ContentFunc: func() string {
				if i < score() {
					return "★"
				}
				return "☆"
			}}},
		}), behavior.RovingItem{Current: selected, Activate: pick}))
	}
	v.Children = append(v.Children, rf.Keys())
	return comp.Root(v)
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
		return set(v, behavior.ReasonTriggerPress)
	})
	comp.Action("toggle", func([]any) (any, error) { return set(!open.Peek(), behavior.ReasonTriggerPress) })
	comp.OnReveal(func(target string) bool {
		if !comp.Contains("body", target) {
			return false
		}
		_, err := set(true, behavior.ReasonFocus)
		return err == nil
	})

	v := e.View
	v.Children = []core.Node{
		d.BindTrigger(e.Trigger),
		core.Func(func(cx *core.Scope) core.Node {
			comp.Region(cx, "body", d.Open)
			return d.BindPanel(e.Body)
		}),
	}
	return comp.Root(v)
}
```

## Multi-part components

For a family callers compose (`Root` > `Trigger` > ...), copy the shape of `collapsible/collapsible.go`, about 150 lines:

- `Root.Render` builds a context struct (the `Component`, `State`, behaviors) and provides it with `key.Provide(cx, ctx)`, where `key = core.NewKey[*rootCtx]("yourpkg.Root", nil)`.
- Each part is its own exported type with `View core.View`. Its `Render` reads `key.Use(cx)`, panics with a clear message when the result is nil, and binds its view.
- A part that holds a pane calls `comp.Region(cx, key, shown)` in its own `Render`.
- Overlays have no root element. Their Root takes `Children`, renders them with `core.Group`, and gives `Spec.Ref` the trigger's Ref. See `dialog` and `internal/overlay` in the module.
