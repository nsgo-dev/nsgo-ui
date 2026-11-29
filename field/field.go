// Package field is a headless form field: a Root that gives the controls
// inside it a visible Label, a Description and an Error message, and the
// field's invalid, required and disabled states.
//
//	field.Root{
//		Label:       "Email",
//		Description: "We never share it.",
//		Error:       "Enter a valid address.",
//		Invalid:     invalid.Get,
//		Required:    func() bool { return true },
//		View: core.View{Children: []core.Node{
//			field.Label{},
//			nsgoui.Input{Value: email.Get, OnChange: email.Set},
//			field.Description{},
//			field.Error{},
//		}},
//	}
//
// The label string is written once on Root: Label, Description and Error
// render Root's text when they have no Children, and every nested control
// without a label of its own, whether an nsgoui wrapper, a headless
// component or a control assembled on primitive, is named by the Label for
// assistive technology and by Root's label for agents. Nested controls also
// become disabled and invalid with the field and report "required" and
// "invalid" in their agent state. Root itself registers no agent component:
// the control it labels is what agents address. For the same reason Root's
// name and states are its own fields rather than View.Label and
// View.Disabled: its element is not the control they name.
package field

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Root provides a primitive.FieldContext to the controls in View. A Root
// nested in another field inherits its disabled state.
type Root struct {
	// Label and LabelFunc are the field's name.
	Label     string
	LabelFunc func() string
	// Description and DescriptionFunc are the field's help text.
	Description     string
	DescriptionFunc func() string
	// Error and ErrorFunc are the message shown while Invalid is true.
	Error     string
	ErrorFunc func() string
	// Invalid, Required and Disabled report the field's states.
	Invalid  func() bool
	Required func() bool
	Disabled func() bool
	// ReadOnly makes the field's controls read-only: focusable and
	// submitted but not changeable. A nested field inherits it.
	ReadOnly func() bool
	// ControlRef is the Ref the Label activates. The first nested control
	// without its own Ref adopts it; pass the control's Ref here when it
	// has one. A new Ref is created when nil.
	ControlRef *core.Ref
	// View is the field's element; its Children hold the parts and controls.
	View core.View
}

func textOf(s string, fn func() string) func() string {
	return func() string {
		if fn != nil {
			if v := fn(); v != "" {
				return v
			}
		}
		return s
	}
}

// Render implements core.Node.
func (r Root) Render(cx *core.Scope) core.Node {
	f := &primitive.FieldContext{
		LabelRef:    new(core.Ref),
		ControlRef:  primitive.RefOr(r.ControlRef),
		Label:       textOf(r.Label, r.LabelFunc),
		Description: textOf(r.Description, r.DescriptionFunc),
		Error:       textOf(r.Error, r.ErrorFunc),
		Invalid:     r.Invalid,
		Required:    r.Required,
		Disabled:    primitive.FieldOf(cx).AnyDisabled(r.Disabled),
		ReadOnly:    primitive.Any(r.ReadOnly, parentReadOnly(cx)),
	}
	primitive.ProvideField(cx, f)
	return r.View
}

func use(cx *core.Scope, part string) *primitive.FieldContext {
	f := primitive.FieldOf(cx)
	if f == nil {
		panic("field." + part + " must be rendered inside field.Root")
	}
	return f
}

func withText(v core.View, fn func() string) core.View {
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{ContentFunc: fn}}
	}
	return v
}

// Label is the field's visible label. It names the field's controls and,
// pressed, focuses and activates the control holding Root.ControlRef. It
// renders Root's label when its View has no Children. Render it before the
// controls when it has its own Ref.
type Label struct {
	View core.View
}

// Render implements core.Node.
func (l Label) Render(cx *core.Scope) core.Node {
	f := use(cx, "Label")
	v := l.View
	if v.Ref == nil {
		v.Ref = f.LabelRef
	} else {
		f.LabelRef = v.Ref
	}
	if v.LabelFor == nil {
		v.LabelFor = f.ControlRef
	}
	return withText(v, f.LabelText)
}

// Description is the field's help text, read after nested controls' names.
// It renders Root's description when its View has no Children.
type Description struct {
	View core.View
}

// Render implements core.Node.
func (d Description) Render(cx *core.Scope) core.Node {
	f := use(cx, "Description")
	return withText(d.View, f.Description)
}

// Error is the field's error message, mounted only while the field is
// invalid and read after nested controls' names then. It renders Root's
// error when its View has no Children.
type Error struct {
	View core.View
}

// Render implements core.Node.
func (e Error) Render(cx *core.Scope) core.Node {
	f := use(cx, "Error")
	return core.Show{When: f.IsInvalid, Then: func(*core.Scope) core.Node {
		return withText(e.View, f.ErrorText)
	}}
}

func parentReadOnly(cx *core.Scope) func() bool {
	if f := primitive.FieldOf(cx); f != nil {
		return f.ReadOnly
	}
	return nil
}
