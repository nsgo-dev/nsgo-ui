// Package label is a headless, unstyled visible label for a control.
//
//	nameRef := new(core.Ref)
//	label.Root{For: nameRef, Text: "Name"}
//	input.Root{View: core.Input{Ref: nameRef}}
//
// Pressing a Root does what pressing its control does: it focuses an
// input or a textarea, checks or unchecks a checkbox or a switch, and
// presses a button. The control is named by the label for assistive
// technology, and for agents by its Text, when it has no name of its own.
// While the control is disabled the label is disabled too and ignores
// presses.
//
// For is the control's Ref, which every headless component and nsgoui
// wrapper takes on its View (or the wrapper's Ref). Inside a field.Root a
// Root without For labels the field's control, as field.Label does, and
// shows the field's states.
//
// The Root shows data-slot "label". Labels register no agent component:
// agents address the control by its name.
package label

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Root is a label for the control For refers to.
type Root struct {
	// View is the label's element; without Children it shows Text.
	View core.View
	// Text and TextFunc are the label's text, which names the control for
	// agents too; TextFunc wins while it returns a non-empty string. Empty
	// takes View.LabelFunc or View.Label as that name.
	Text     string
	TextFunc func() string
	// For is the control the label names and presses; nil inside a
	// field.Root takes the field's control.
	For *core.Ref
}

// Render implements core.Node.
func (l Root) Render(cx *core.Scope) core.Node {
	v := l.View
	field := primitive.FieldOf(cx)
	target := l.For
	if target == nil && field != nil {
		target = field.ControlRef
		if v.Ref == nil {
			v.Ref = field.LabelRef
		} else {
			field.LabelRef = v.Ref
		}
	}
	if v.LabelFor == nil {
		v.LabelFor = target
	}
	name := func() string {
		for _, fn := range []func() string{l.TextFunc, v.LabelFunc} {
			if fn != nil {
				if s := fn(); s != "" {
					return s
				}
			}
		}
		if l.Text != "" {
			return l.Text
		}
		return v.Label
	}
	primitive.ProvideLabel(cx, v.LabelFor, name)
	if len(v.Children) == 0 && (l.Text != "" || l.TextFunc != nil) {
		v.Children = []core.Node{core.Text{ContentFunc: func() string {
			if l.TextFunc != nil {
				if s := l.TextFunc(); s != "" {
					return s
				}
			}
			return l.Text
		}}}
	}
	p := primitive.Part{Slot: primitive.Slot("label", "")}
	if field != nil {
		p.PartStates = func() core.PartStates {
			st := field.PartStates()
			if st.Disabled {
				st.Data = append(st.Data, primitive.DataDisabled)
			}
			if st.Invalid {
				st.Data = append(st.Data, primitive.DataInvalid)
			}
			return st
		}
	}
	return p.Bind(v)
}
