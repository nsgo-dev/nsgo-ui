// Package primitive is the assembly kernel shared by nsgo-ui's headless
// components and application-defined custom controls. It gives every
// component the same shape:
//
//   - State holds a controlled or uncontrolled value on a core.Signal and
//     routes each change request through a cancelable Details carrying its
//     behavior.Reason and agent.ChangeSource. OnCommit reports the value
//     once an interaction ends (Begin and Commit bracket a drag or a held
//     press), Disabled and ReadOnly refuse a person's and an agent's
//     changes, and Dispatch gives action callbacks the same Details.
//   - Details.Source is the device a person used (keyboard, mouse, touch,
//     pen or assistive technology), an agent or application code. Parts
//     bound with Part.Scope or TrackInput run their press and key handlers
//     under the device that made the event, KeyHandler does so for key
//     bindings, and SourceOf and IsFocusFromKeyboard read what the window
//     saw last.
//   - Action runs an AsyncAction, an action that finishes later by calling
//     done(err) once: until then its part is pending (Bind makes it busy,
//     ignoring presses and still focusable), PendingAnnouncement is said
//     after PendingAnnouncementDelay, and a failure leaves an error state the
//     next press clears. State shows agents "pending" and "error", and Agent
//     returns the agent.Pending that agent.Bridge.ActAsync waits for.
//   - Controller hands a component's API to code outside it through a
//     Controller field: StateController for a value, OpenController for an
//     overlay opened with a payload and a result callback.
//   - Part binds a component part's Ref, role, label, state and handlers onto
//     a user-supplied core.View (Bind) or core.Input (BindInput) without
//     clobbering the user's own callbacks.
//   - Pressable makes a bound view a button-like part on core, a press
//     target and Tab stop, and CheckStates gives a checkbox's or switch's
//     parts their checked, unchecked or indeterminate and field states.
//   - Component registers the control with the agent.Bridge active on its
//     scope (a no-op when none is mounted), exposes State values (as they
//     are with Expose, or converted for agents with ExposeAs), Items,
//     actions and Reveals, and publishes every applied change through
//     agent.EmitChange.
//   - Choice wires a string State to a closed set of agent.Items with a
//     "setValue" action, the core of radio groups, tabs and listboxes;
//     ItemSet collects the item parts a component's children mount, in tree
//     order, as those Items.
//   - Component.Region marks a pane's subtree (a tab panel, an accordion
//     item, ...) so agents treat its controls as hidden while the pane is,
//     and an OnReveal handler finds the pane holding a target with Contains.
//   - Preference is a choice among Values kept in the app's storage under
//     Key: restored as it is made (ReasonRestore), followed as another
//     window changes the entry (ReasonStorageSync), changed through a
//     cancelable OnValueChange and bound to a control with Change.
//     ColorScheme is the system, light or dark one, with the platform's
//     appearance and the scheme to show (Resolved), and Apply to show the
//     whole app in it.
//   - Orientation maps a component's horizontal or vertical layout to the
//     behavior.Axis its RovingFocus group moves along.
//   - FieldContext carries a form field's label, description, error and
//     invalid, required and disabled states down the scope (ProvideField,
//     FieldOf). New and the nsgoui wrappers apply it, so nested controls are
//     named by the field's label and inherit its states.
//   - FormContext is a form (NewForm, ProvideForm, FormOf): RegisterState
//     and RegisterValue enroll a control's value under a name, so the form
//     submits it as FormValues, resets it (State.Reset, for ReasonReset)
//     and validates it against the control's own checks and its field's
//     Constraints, reporting ValidityKeys. A field shows its control
//     invalid once the form had a submit attempt (FormControl.ShowsInvalid).
//
// Everything is owned by the *core.Scope passed to its constructor and is
// cleaned up with it.
//
// # Component package layout
//
// Headless components built on primitive and behavior live one package per
// component family under the module root, named after the family in lower
// case (tabs, radiogroup, toolbar, collapsible, accordion, field, dialog,
// popover, menu, listbox, combobox, ...). Each package follows the same
// conventions:
//
//   - A Root type (a core.Node) owns the component's State values, created
//     with NewState from Value/DefaultValue/OnValueChange fields (or
//     Open/DefaultOpen/OnOpenChange for disclosures), and registers one
//     Component with Kind set to the package name.
//   - Parts are separate exported types (Trigger, Panel, Item, ...) that read
//     the Root through a core.NewKey context and bind themselves with Part, so
//     callers pass ordinary core.View fields for styling and handlers.
//   - Root and every part take the caller's element as a named field
//     View core.View (holding its Label, Disabled, Children, ...). Do not
//     embed core.View: its promoted unexported methods make NSGo mount the
//     struct as a plain view and skip its Render.
//   - A Root with no element of its own, as an overlay's, takes Children
//     instead, renders them in a core.Group and gives its Component the
//     trigger's Ref.
//   - Change callbacks take (value, *Details) so callers can Cancel a change
//     and read its Reason and Source. A value Root also takes OnValueCommit,
//     Controller, ReadOnly and a Name it registers with RegisterState, and
//     one with focusable items FocusableWhenDisabled.
//   - A package that only provides context to the controls inside it, such
//     as field, registers no Component of its own.
//   - A family generic over its key type (listbox, combobox) provides a
//     non-generic context value, so parts that do not name the key type
//     still find the Root, and keyed parts assert it to the Root's type.
//
// Controls that register agent entries themselves apply FieldOf, so they
// also work inside fields.
package primitive
