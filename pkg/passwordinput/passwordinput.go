// Package passwordinput is a headless password field with a show/hide
// toggle and Caps Lock indicator.
//
// A Root holds the password and whether it is shown, and registers a
// "passwordinput" component with the active agent.Bridge. Its parts are the
// Input, an optional Toggle, and an optional CapsLock indicator:
//
//	passwordinput.Root{
//		View: core.View{Label: "Password", Children: []core.Node{
//			passwordinput.Input{},
//			passwordinput.Toggle{View: core.View{Label: "Show password", ...}},
//			passwordinput.CapsLock{View: core.View{Children: []core.Node{core.Text{Content: "Caps Lock is on"}}}},
//		}},
//	}
//
// The Input masks its text while the password is hidden. Pressing the
// Toggle shows or hides it; OnVisibleChange can cancel the change with
// Details.Cancel. The Toggle takes no keyboard focus, so a user typing
// keeps the focus in the Input, which takes it back if the toggle rebuilt
// it. The password re-hides automatically on form submit, form reset, and
// when the window hides or enters the background. While the Input has the
// focus, Root tracks Caps Lock state (from the CapsLock key or letter case
// while typing) and exposes it through CapsLock, CapsLockOf, and the
// "caps-lock" data state. Inside a field.Root the parts take the field's
// label, description, error and invalid, required and disabled states.
//
// The password is an agent.Secret whether or not it is shown: agents never
// read it in Bridge.Snapshot or Bridge.Observe, only "visible", and act with
// "setValue", "clear" and "setVisible".
package passwordinput

import (
	"unicode/utf16"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// ReasonWindowHide is the reason a shown password re-hides because the
// window hid, minimized, or moved to the background.
var ReasonWindowHide = behavior.NewReason("windowHide")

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
	// OnVisibleChange runs before the password is shown or hidden;
	// Details.Cancel keeps the current visibility.
	OnVisibleChange func(visible bool, details *primitive.Details)
	// OnCapsLockChange runs when the focused Caps Lock state changes.
	OnCapsLockChange func(active bool)
}

type root struct {
	cx       *core.Scope
	comp     *primitive.Component
	value    *primitive.State[string]
	visible  *primitive.State[bool]
	labelled bool
	inputRef *core.Ref
	focused  *core.Signal[bool]
	capsLock *core.Signal[bool]
}

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("passwordinput." + part + " must be rendered inside passwordinput.Root")
	}
	return r
}

// CapsLockOf returns a reactive reader reporting whether Caps Lock is active
// while the Input inside Root has the keyboard focus.
func CapsLockOf(cx *core.Scope) func() bool {
	r := use(cx, "CapsLockOf")
	return r.capsLockActive
}

func (r *root) capsLockActive() bool {
	return r.focused.Get() && r.capsLock.Get()
}

func (r *root) hide(reason behavior.Reason) {
	if r.visible.Peek() {
		r.visible.Set(false, reason)
	}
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
		focused:  core.NewSignal(cx, false),
		capsLock: core.NewSignal(cx, false),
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
	if p.OnCapsLockChange != nil {
		first := true
		prev := false
		cx.Effect(func() {
			on := r.capsLockActive()
			if first {
				first, prev = false, on
				return
			}
			if on != prev {
				prev = on
				cx.Untrack(func() { p.OnCapsLockChange(on) })
			}
		})
	}
	// Re-hide the password when the window hides, minimizes or goes to the
	// background.
	env := cx.Env()
	cx.Effect(func() {
		hidden := env.Lifecycle() == core.LifecycleBackground || env.Minimized()
		if w := cx.CurrentWindow(); w != nil && !w.Visible() {
			hidden = true
		}
		if hidden {
			cx.Untrack(func() { r.hide(ReasonWindowHide) })
		}
	})

	p.Controller.Attach(cx, r.value)
	primitive.RegisterState(comp, r.value, primitive.FormValue{
		Name: p.Name,
		Flush: func() {
			r.hide(behavior.ReasonSubmit)
		},
		Reset: func() bool {
			changed := r.value.Reset()
			r.hide(behavior.ReasonReset)
			return changed
		},
		Focus: func() { r.inputRef.Focus() },
	})
	rootKey.Provide(cx, r)
	primitive.Expose(comp, "value", r.value)
	primitive.Expose(comp, "visible", r.visible)
	comp.SetState(func() map[string]any {
		if core.Untracked(cx, r.capsLockActive) {
			return map[string]any{"capsLock": true}
		}
		return nil
	})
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

	v := primitive.Part{
		PartStates: func() core.PartStates {
			var st core.PartStates
			st.Focused = r.focused.Get()
			if r.visible.Get() {
				st.Data = append(st.Data, "visible")
			}
			if r.capsLockActive() {
				st.Data = append(st.Data, "caps-lock")
			}
			return st
		},
	}.Bind(p.View)
	v.Ref = comp.Ref()
	v.Children = append(v.Children[:len(v.Children):len(v.Children)], r.keys())
	return comp.Root(v)
}

func (r *root) keys() core.Node {
	return core.Show{
		When: r.focused.Get,
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("capslock", core.KeyOptions{When: core.KeyAlways}, func() {
				r.capsLock.Set(!r.capsLock.GetUntracked())
			})
			return nil
		},
	}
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

// detectCapsLock infers Caps Lock from a single newly typed ASCII letter and
// whether Shift is held.
func detectCapsLock(prev, next string, shift bool) (on, known bool) {
	if len(next) <= len(prev) {
		return false, false
	}
	// Find the single inserted rune.
	p, n := prev, next
	for len(p) > 0 && len(n) > 0 {
		pr, ps := utf8.DecodeRuneInString(p)
		nr, ns := utf8.DecodeRuneInString(n)
		if pr != nr {
			break
		}
		p, n = p[ps:], n[ns:]
	}
	for len(p) > 0 && len(n) > 0 {
		pr, ps := utf8.DecodeLastRuneInString(p)
		nr, ns := utf8.DecodeLastRuneInString(n)
		if pr != nr {
			break
		}
		p, n = p[:len(p)-ps], n[:len(n)-ns]
	}
	if p != "" || utf8.RuneCountInString(n) != 1 {
		return false, false
	}
	ch, _ := utf8.DecodeRuneInString(n)
	switch {
	case ch >= 'A' && ch <= 'Z':
		return !shift, true
	case ch >= 'a' && ch <= 'z':
		return shift, true
	}
	return false, false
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
		OnFocus:  func() { r.focused.Set(true) },
		OnBlur:   func() { r.focused.Set(false) },
	}
	if r.labelled || r.comp.Field() == nil {
		p.LabelFunc = r.comp.Label
	}
	in = r.comp.Field().Control(p).BindInput(in)
	in.Value = r.value.Get
	pasting := false
	in.OnPaste = primitive.Chain(func(core.PasteEvent) { pasting = true }, in.OnPaste)
	in.OnChange = primitive.Chain(func(text string) {
		prev := r.value.Peek()
		wasPaste := pasting
		pasting = false
		if !wasPaste && r.focused.GetUntracked() {
			shift := core.Untracked(cx, func() bool { return core.KeyHeld(cx, "shift") })
			if on, known := detectCapsLock(prev, text, shift); known {
				r.capsLock.Set(on)
			}
		}
		r.value.Set(text, behavior.ReasonInputChange)
	}, in.OnChange)
	in.OnKeyPress = primitive.Chain(func(key string) {
		if key == "CapsLock" || key == "capslock" {
			r.capsLock.Set(!r.capsLock.GetUntracked())
		}
	}, in.OnKeyPress)
	if !in.Multiline {
		var enter *primitive.EnterSubmit
		in, enter = primitive.BindEnterSubmit(cx, in)
		in.OnSubmit = primitive.Chain(func(string) {
			r.hide(behavior.ReasonSubmit)
			enter.Submit()
		}, in.OnSubmit)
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
			if r.focused.GetUntracked() {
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

// CapsLock renders its View only while the Input has the focus and Caps Lock
// is active, with core.RoleStatus and the "caps-lock" data state.
type CapsLock struct {
	View core.View
}

// Render implements core.Node.
func (c CapsLock) Render(cx *core.Scope) core.Node {
	r := use(cx, "CapsLock")
	return core.Show{
		When: r.capsLockActive,
		Then: func(cx *core.Scope) core.Node {
			return primitive.Part{
				Role: core.RoleStatus,
				PartStates: func() core.PartStates {
					return core.PartStates{Data: []string{"caps-lock"}}
				},
			}.Bind(c.View)
		},
	}
}
