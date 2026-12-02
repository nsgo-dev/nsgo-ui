// Package textfield is the text value shared by the input and textarea
// packages: a base.Input (core.Input) bound to a primitive.State[string],
// its agent component, form value, slot and data states, change reasons,
// caret restore after a refused change, input-method composition, its keys
// and Escape clearing, and the link to an enclosing input.Group.
package textfield

import (
	"time"
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Options configures a Field.
type Options struct {
	// Kind is the agent component kind, Slot the input's data-slot.
	Kind, Slot string
	// Input is the caller's element; its Label, LabelFunc, Placeholder,
	// Disabled, ReadonlyFunc, Invalid and Masked are read.
	Input         core.Input
	Value         func() string
	DefaultValue  string
	OnValueChange func(value string, details *primitive.Details)
	OnValueCommit func(value string, details *primitive.Details)
	Controller    *primitive.StateController[string]
	Name          string
	ReadOnly      func() bool
	ClearOnEscape bool
}

// Field is one text control's value and parts.
type Field struct {
	cx    *core.Scope
	Comp  *primitive.Component
	State *primitive.State[string]
	Ref   *core.Ref

	focused   *core.Signal[bool]
	composing *core.Signal[bool]
	sel       core.TextRange
	// restore is the caret put back after a refused edit.
	restore     *core.TextRange
	stopRestore func() bool
	invalid     func() bool
	escape      bool
	slot        string
	keys        []func(core.KeyEvent) bool
}

// New creates the Field owned by cx and links it to the input.Group
// around cx.
func New(cx *core.Scope, o Options) *Field {
	in := o.Input
	field := primitive.FieldOf(cx)
	readOnly := o.ReadOnly
	if in.Readonly {
		readOnly = func() bool { return true }
	} else if in.ReadonlyFunc != nil {
		readOnly = primitive.Any(readOnly, in.ReadonlyFunc)
	}
	placeholder := func() string {
		if in.PlaceholderFunc != nil {
			return in.PlaceholderFunc()
		}
		return in.Placeholder
	}
	f := &Field{
		cx:        cx,
		focused:   core.NewSignal(cx, false),
		composing: core.NewSignal(cx, false),
		escape:    o.ClearOnEscape,
		slot:      o.Slot,
	}
	f.Comp = primitive.New(cx, primitive.Spec{
		Kind: o.Kind,
		LabelFunc: func() string {
			if in.LabelFunc != nil {
				if s := in.LabelFunc(); s != "" {
					return s
				}
			}
			if in.Label != "" {
				return in.Label
			}
			if field.LabelText() == "" && primitive.LabelOfRef(cx, f.Ref) == "" {
				return placeholder()
			}
			return ""
		},
		Ref:      in.Ref,
		Disabled: in.Disabled,
		ReadOnly: readOnly,
		Secret:   in.Masked,
	})
	f.Ref = f.Comp.Ref()
	f.invalid = primitive.Any(f.Comp.Invalid, in.Invalid)
	f.State = primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    o.Value,
		Default:  o.DefaultValue,
		Disabled: f.Comp.Disabled,
		ReadOnly: f.Comp.ReadOnly,
		OnChange: o.OnValueChange,
		OnCommit: o.OnValueCommit,
	})
	o.Controller.Attach(cx, f.State)
	primitive.RegisterState(f.Comp, f.State, primitive.FormValue{Name: o.Name, Focus: f.Ref.Focus})
	primitive.Expose(f.Comp, "value", f.State)
	f.Comp.SetState(f.AgentState)
	f.Comp.Action("setValue", func(args []any) (any, error) {
		v, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		return v, f.Request(v, behavior.ReasonImperative)
	})
	f.Comp.Action("clear", func([]any) (any, error) {
		return "", f.Request("", behavior.ReasonImperative)
	})
	if g := groupKey.Use(cx); g != nil {
		cx.Untrack(func() { g.field.Set(f) })
		cx.Cleanup(func() {
			if g.field.GetUntracked() == f {
				g.field.Set(nil)
			}
		})
	}
	return f
}

// Request sets the value for reason and reports why it did not take, never
// naming the value.
func (f *Field) Request(v string, reason behavior.Reason) error {
	if f.State.Set(v, reason) || f.State.Peek() == v {
		return nil
	}
	if err := primitive.Blocked(f.Comp, f.State, reason); err != nil {
		return err
	}
	return primitive.ErrCanceled
}

// Filled reports whether the value is not empty, tracked.
func (f *Field) Filled() bool { return f.State.Get() != "" }

// Focused reports whether the input has the keyboard focus, tracked.
func (f *Field) Focused() bool { return f.focused.Get() }

// Composing reports whether an input method is composing text in the
// input, tracked.
func (f *Field) Composing() bool { return f.composing.Get() }

// Selection returns the selection, or the caret, as the input last
// reported it, in UTF-16 units.
func (f *Field) Selection() core.TextRange { return f.sel }

// Editable reports whether a person may change the value, tracked.
func (f *Field) Editable() bool { return !f.Comp.Disabled() && !f.Comp.ReadOnly() }

// Invalid reports whether the input shows itself invalid, tracked.
func (f *Field) Invalid() bool { return f.invalid != nil && f.invalid() }

// Clear empties the value for reason and gives the input the focus, as the
// Clear part and Escape do; it reports whether the value is empty now.
func (f *Field) Clear(reason behavior.Reason) bool {
	if f.State.Peek() == "" || !core.Untracked(f.cx, f.Editable) {
		return false
	}
	if !f.State.Set("", reason) || f.State.Peek() != "" {
		return false
	}
	f.cx.Post(func() {
		f.Ref.Focus()
		f.Ref.SetSelection(0, 0)
	})
	return true
}

// States returns the data states of the text control: filled, focused,
// disabled, readonly, required, invalid or valid, with the Disabled,
// Invalid and Focused flags.
func (f *Field) States() core.PartStates {
	field := f.Comp.Field()
	st := core.PartStates{Disabled: f.Comp.Disabled(), Invalid: f.Invalid(), Focused: f.Focused()}
	add := func(on bool, name string) {
		if on {
			st.Data = append(st.Data, name)
		}
	}
	add(f.Filled(), primitive.DataFilled)
	add(st.Focused, primitive.DataFocused)
	add(st.Disabled, primitive.DataDisabled)
	add(f.Comp.ReadOnly(), primitive.DataReadOnly)
	add(field.IsRequired(), primitive.DataRequired)
	add(st.Invalid, primitive.DataInvalid)
	add(!st.Invalid && field.IsValid(), primitive.DataValid)
	return st
}

// AgentState returns the extra agent states: "filled" while it holds.
func (f *Field) AgentState() map[string]any {
	if core.Untracked(f.cx, f.Filled) {
		return map[string]any{"filled": true}
	}
	return nil
}

// Bind wires in, the caller's element, to the field: its Ref, labels and
// states, its value, and its change, paste, selection, composition and
// focus handlers, which run before the caller's.
func (f *Field) Bind(in core.Input) core.Input {
	p := primitive.Part{
		Ref:      f.Ref,
		Disabled: f.Comp.Disabled,
		Invalid:  f.invalid,
		ReadOnly: f.Comp.ReadOnly,
		OnFocus:  func() { f.focused.Set(true) },
		OnBlur: func() {
			f.focused.Set(false)
			f.composing.Set(false)
		},
	}
	in.Ref = nil
	in = f.Comp.Field().Control(p).BindInput(in)
	in.PartStates = primitive.MergeStates(primitive.MergeStates(primitive.SlotStates(f.slot), f.States), in.PartStates)
	in.OnKeyDown = primitive.FirstKey(in.OnKeyDown, f.keyDown)
	in.Value = f.State.Get
	in.DefaultValue = ""
	pasting := false
	in.OnPaste = primitive.Chain(func(core.PasteEvent) { pasting = true }, in.OnPaste)
	in.OnSelectionChange = primitive.Chain(f.selected, in.OnSelectionChange)
	in.OnCompositionChange = primitive.Chain(func(c core.Composition) { f.composing.Set(c.Composing) }, in.OnCompositionChange)
	var before core.TextRange
	in.OnChange = primitive.Chain(func(text string) {
		reason := behavior.ReasonInputChange
		if pasting {
			reason, pasting = behavior.ReasonPaste, false
		}
		before = f.sel
		f.State.Set(text, reason)
	}, in.OnChange, func(text string) {
		// After the caller's OnChange, which may store a controlled value.
		if f.State.Peek() != text {
			f.restoreCaret(before)
		}
	})
	return in
}

// restoreCaret puts the caret back at r after a refused edit or a
// controlled value that did not follow it, as the platform field goes back
// to the value: now, and again as the platform reports the caret the edit
// moved, for a short while.
func (f *Field) restoreCaret(r core.TextRange) {
	n := len(utf16.Encode([]rune(f.State.Peek())))
	r = core.TextRange{Start: min(r.Start, n), End: min(r.End, n)}
	f.restore = &r
	if f.stopRestore != nil {
		f.stopRestore()
	}
	f.stopRestore = f.cx.AfterFunc(restoreWindow, func() { f.restore = nil })
	f.cx.Post(func() {
		if f.restore != nil {
			f.Ref.SetSelection(r.Start, r.End)
			f.sel = r
		}
	})
}

// restoreWindow is how long after a refused edit the caret the platform
// reports is put back.
const restoreWindow = 150 * time.Millisecond

// selected records the selection the input reports, or puts it back after
// a refused edit.
func (f *Field) selected(r core.TextRange) {
	if want := f.restore; want != nil {
		if r != *want {
			f.Ref.SetSelection(want.Start, want.End)
		}
		f.sel = *want
		return
	}
	f.sel = r
}

// OnKey adds fn to the keys the input hears while it has the focus
// (core.Input.OnKeyDown), after the caller's and Escape's; fn runs under
// the keyboard as its source and returns true to consume the key. An input
// method composing text takes its keys before any of them.
func (f *Field) OnKey(fn func(core.KeyEvent) bool) { f.keys = append(f.keys, fn) }

// IsMod reports whether ev holds the platform's command modifier alone
// among Control and Command: Command on Apple platforms, Control elsewhere.
func (f *Field) IsMod(ev core.KeyEvent) bool {
	if f.cx.Env().AppleKeys() {
		return ev.Modifiers.Platform && !ev.Modifiers.Control
	}
	return ev.Modifiers.Control && !ev.Modifiers.Platform
}

// keyDown is the input's OnKeyDown: with ClearOnEscape Escape empties a
// filled field ahead of an enclosing dialog's Escape, then the keys added
// with OnKey.
func (f *Field) keyDown(ev core.KeyEvent) (used bool) {
	primitive.KeyHandler(f.cx, func() {
		if ev.Shortcut() == "escape" && f.escape && core.Untracked(f.cx, f.Filled) && core.Untracked(f.cx, f.Editable) {
			used = f.Clear(behavior.ReasonEscapeKey)
			return
		}
		for _, fn := range f.keys {
			if used = fn(ev); used {
				return
			}
		}
	})()
	return used
}

// Group is the link between an input.Group and the text control inside it.
type Group struct {
	field *core.Signal[*Field]
}

var groupKey = core.NewKey[*Group]("nsgo-ui/textfield.group", nil)

// ProvideGroup makes a Group for the text control rendered below cx.
func ProvideGroup(cx *core.Scope) *Group {
	g := &Group{field: core.NewSignal[*Field](cx, nil)}
	groupKey.Provide(cx, g)
	return g
}

// GroupOf returns the Group around cx, or nil.
func GroupOf(cx *core.Scope) *Group { return groupKey.Use(cx) }

// Field returns the text control inside g, tracked; nil before it mounts.
func (g *Group) Field() *Field { return g.field.Get() }
