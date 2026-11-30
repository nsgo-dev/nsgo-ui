# Inputs, forms, feedback, command and tree

Snippets for the components with more parts than a field or a tab list. [build-interface.md](build-interface.md) lists every field and what agents see; this page shows them wired together.

## Inputs

`numberinput` keeps a draft while typing and commits on Enter or blur, clamped and snapped. `otpinput` is a secret unless `Public`; give each `Slot` its `Index`. `tokeninput.List` builds a row per token through `Row`:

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

A tooltip's `Label` describes the control inside its `Trigger`. A drawer closes on Escape, a backdrop press, `Close` or a swipe toward its `Side`. Toasts come from a `toast.Manager`; render one `Toaster` for them, which agents see as `"Notifications"` unless you give a `Label`. A `MessageAction.OnAction` that finishes later holds its toast, and the timers, until it succeeds ([build-interface.md](build-interface.md#slow-actions)):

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

## Traps

- Swipe-to-dismiss comes with `drawer` and `toast`; `drawer.Root.NoCloseOnSwipe`, `toast.Toaster.NoSwipe` and `SwipeDirections` change it. Use `behavior.NewSwipe` for your own swipeable views.
- Render the `Toaster` once, near the app root: it lays its region over the app and its modals, and its toasts stay reachable (F6) while a modal is open.
- `tooltip.Content` never takes focus: put actions in a `hovercard` instead. Both stay closed under the pointer after Escape until it leaves.
- `tree.Move.Index` counts the new parent's other children; insert at it after removing the item. Disabled items take no drops inside them.
- A field's parts style on `PartStates`: `Disabled`, `Invalid`, `Focused` and the data states `valid`, `filled`, `required`, `readonly` (`data-invalid:`, `data-filled:` classes).
- Check these with the matching patterns in [testing.md](testing.md): the palette must be open for `PatternCommand`, and `PatternOTP` needs empty slots.
