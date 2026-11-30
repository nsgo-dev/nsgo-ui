// Package passwordinput is a headless password field with a show/hide
// toggle.
//
// A Root holds the password and whether it is shown, and registers a
// "passwordinput" component with the active agent.Bridge. Its parts are the
// Input and an optional Toggle:
//
//	passwordinput.Root{
//		View: core.View{Label: "Password", Children: []core.Node{
//			passwordinput.Input{},
//			passwordinput.Toggle{View: core.View{Label: "Show password", ...}},
//		}},
//	}
//
// The Input masks its text while the password is hidden. Pressing the
// Toggle shows or hides it; the Toggle takes no keyboard focus, so a user
// typing keeps the focus in the Input, which takes it back if the toggle
// rebuilt it. Inside a field.Root the parts take the field's label,
// description, error and invalid, required and disabled states.
//
// The password is an agent.Secret whether or not it is shown: agents never
// read it in Bridge.Snapshot or Bridge.Observe, only "visible", and act with
// "setValue", "clear" and "setVisible".
package passwordinput

import (
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

var rootKey = core.NewKey[*root]("nsgo-ui/passwordinput.root", nil)

// Root is a password input. Its View is the element holding the parts;
// View.Label names the input for agents and assistive technology (the
// enclosing field's label when empty) and View.Disabled disables every
// part.
type Root struct {
	View core.View
	// Value makes the password controlled; OnValueChange must store
	// accepted values.
	Value func() string
	// DefaultValue is the initial password when Value is nil.
	DefaultValue string
	// OnValueChange runs before each change; Details.Cancel keeps the value.
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and sets the password from outside.
	Controller *primitive.StateController[string]
	// Name is what an enclosing form.Root submits the value under; empty
	// takes the enclosing field.Root's Name.
	Name string
	// ReadOnly makes the field read-only and stops a person or an agent from
	// changing the password; showing it still works.
	ReadOnly func() bool
	// Visible makes the shown state controlled; OnVisibleChange must store
	// accepted states.
	Visible func() bool
	// DefaultVisible is the initial shown state when Visible is nil.
	DefaultVisible bool
	// OnVisibleChange runs before the password is shown or hidden.
	OnVisibleChange func(visible bool, details *primitive.Details)
}

type root struct {
	cx       *core.Scope
	comp     *primitive.Component
	value    *primitive.State[string]
	visible  *primitive.State[bool]
	labelled bool
	inputRef *core.Ref
	focused  bool
}

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("passwordinput." + part + " must be rendered inside passwordinput.Root")
	}
	return r
}

// Render implements core.Node.
func (p Root) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "passwordinput",
		Label:     p.View.Label,
		LabelFunc: p.View.LabelFunc,
		Ref:       primitive.RefOr(p.View.Ref),
		Disabled:  p.View.Disabled,
		ReadOnly:  p.ReadOnly,
		Secret:    true,
	})
	r := &root{
		cx:       cx,
		comp:     comp,
		labelled: p.View.Label != "" || p.View.LabelFunc != nil,
		inputRef: new(core.Ref),
		value: primitive.NewState(cx, primitive.StateOptions[string]{
			Value:    p.Value,
			Default:  p.DefaultValue,
			Disabled: comp.Disabled,
			ReadOnly: comp.ReadOnly,
			OnChange: p.OnValueChange,
			OnCommit: p.OnValueCommit,
		}),
		visible: primitive.NewState(cx, primitive.StateOptions[bool]{
			Value:    p.Visible,
			Default:  p.DefaultVisible,
			Disabled: comp.Disabled,
			OnChange: p.OnVisibleChange,
		}),
	}
	p.Controller.Attach(cx, r.value)
	primitive.RegisterState(comp, r.value, primitive.FormValue{Name: p.Name, Focus: func() { r.inputRef.Focus() }})
	rootKey.Provide(cx, r)
	primitive.Expose(comp, "value", r.value)
	primitive.Expose(comp, "visible", r.visible)
	comp.Action("setValue", func(args []any) (any, error) {
		v, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		return nil, request(r, r.value, v, behavior.ReasonImperative)
	})
	comp.Action("clear", func([]any) (any, error) {
		return nil, request(r, r.value, "", behavior.ReasonImperative)
	})
	comp.Action("setVisible", func(args []any) (any, error) {
		v, err := primitive.ArgBool(args, "setVisible")
		if err != nil {
			return nil, err
		}
		return v, request(r, r.visible, v, behavior.ReasonImperative)
	})

	v := p.View
	v.Ref = comp.Ref()
	return comp.Root(v)
}

// request sets s to v for reason and reports why it did not take, never
// naming the password.
func request[T comparable](r *root, s *primitive.State[T], v T, reason behavior.Reason) error {
	if s.Set(v, reason) || s.Peek() == v {
		return nil
	}
	if err := primitive.Blocked(r.comp, s, reason); err != nil {
		return err
	}
	return primitive.ErrCanceled
}

// Input is the password field, masked while the password is hidden. The
// Root owns its Value and Masked; OnChange runs after the Root has taken the
// text. AutoComplete defaults to core.AutoCompletePassword.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	in := i.View
	r.inputRef = r.comp.Field().ClaimRef(cx, in.Ref)
	p := primitive.Part{
		Ref:      r.inputRef,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnFocus:  func() { r.focused = true },
		OnBlur:   func() { r.focused = false },
	}
	if r.labelled || r.comp.Field() == nil {
		p.LabelFunc = r.comp.Label
	}
	in = r.comp.Field().Control(p).BindInput(in)
	in.Value = r.value.Get
	in.OnChange = primitive.Chain(func(text string) { r.value.Set(text, behavior.ReasonInputChange) }, in.OnChange)
	if !in.Multiline {
		var enter *primitive.EnterSubmit
		in, enter = primitive.BindEnterSubmit(cx, in)
		in.OnSubmit = primitive.Chain(func(string) { enter.Submit() }, in.OnSubmit)
	}
	if in.AutoComplete == core.AutoCompleteDefault {
		in.AutoComplete = core.AutoCompletePassword
	}
	in.AutoCapitalize = core.AutoCapitalizeNone
	in.NoAutoCorrect = true
	// The platform field masks as it is made, so showing or hiding the
	// password makes it again and gives it back the focus it had.
	return core.Dynamic(func(cx *core.Scope) core.Node {
		shown := r.visible.Get()
		cx.Untrack(func() {
			if r.focused {
				cx.Post(func() {
					r.inputRef.Focus()
					n := len(utf16.Encode([]rune(r.value.Peek())))
					r.inputRef.SetSelection(n, n)
				})
			}
		})
		out := in
		out.Masked = !shown
		return out
	})
}

// Toggle is a button showing or hiding the password. It takes no keyboard
// focus and reports Pressed while the password is shown; name it with
// View.Label.
type Toggle struct {
	View core.View
}

// Render implements core.Node.
func (t Toggle) Render(cx *core.Scope) core.Node {
	r := use(cx, "Toggle")
	v := primitive.Part{
		Scope:    cx,
		Role:     core.RoleButton,
		Disabled: r.comp.Disabled,
		NoFocus:  true,
		OnPress: func(core.PressEvent) {
			r.visible.Set(!r.visible.Peek(), behavior.ReasonTriggerPress)
		},
	}.Bind(t.View)
	v.Pressed = r.visible.Get
	return v
}
