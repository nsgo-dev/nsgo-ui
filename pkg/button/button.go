// Package button is a headless, unstyled button built on core, whose action
// can finish later and which can submit or reset its form.
//
//	button.Root{
//		View:     core.View{Label: "Save", Children: ...},
//		OnAction: func(d *primitive.Details, done func(error)) { go func() { done(save()) }() },
//	}
//
//	form.Root{..., Children: []core.Node{
//		...,
//		button.Root{Type: button.Submit, View: core.View{Label: "Create account"}},
//	}}
//
// Pressing a Root, with a pointer, Return or Space, runs View.OnPress and
// then OnAction. While OnAction has not called done the button is pending:
// it ignores presses, reports busy to assistive technology, stays
// focusable, shows the "pending" data state and, after about a second, has
// screen readers say PendingAnnouncement ("Loading"). A failure leaves the
// "error" data state and agent state until the next press. View.Busy makes
// it pending too.
//
// Type Submit submits, and Reset resets, the enclosing form.Root once the
// press, and OnAction when set, succeeded without Details.Cancel; outside a
// form they do nothing more than a plain button.
//
// FocusableWhenDisabled keeps a disabled button a Tab stop, so the keyboard
// can still reach it and assistive technology reads it as disabled; it
// ignores presses. Inside a field.Root the button takes the field's label
// and disabled state.
//
// The root shows data-slot "button" and the "disabled", "pending" and
// "error" data states. It registers a "button" component with the active
// agent.Bridge with the "press" action, which waits for OnAction, and the
// "pending", "error" and "busy" states.
package button

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Type is what a button does in its form after its own press.
type Type uint8

const (
	// Button does nothing in its form; the default.
	Button Type = iota
	// Submit submits the enclosing form.Root for behavior.ReasonSubmit.
	Submit
	// Reset resets the enclosing form.Root for behavior.ReasonReset.
	Reset
)

// String returns "button", "submit" or "reset".
func (t Type) String() string {
	switch t {
	case Submit:
		return "submit"
	case Reset:
		return "reset"
	}
	return "button"
}

// Root is a button. Its View defaults to RoleButton; View.Label names it
// for agents (the enclosing field's label, a label.Root's text, else the
// text of its children, when empty), View.Disabled disables it and View.OnPress runs on each
// press it takes, before OnAction.
type Root struct {
	View core.View
	// Type is what the button does in its form after its press.
	Type Type
	// OnAction is the button's action when it finishes later, for
	// behavior.ReasonTriggerPress.
	OnAction primitive.AsyncAction
	// PendingAnnouncement is said once OnAction has run for about a second;
	// "Loading" when empty, and nothing with NoPendingAnnouncement.
	PendingAnnouncement   string
	NoPendingAnnouncement bool
	// FocusableWhenDisabled keeps the disabled button a Tab stop; pressing
	// it still does nothing.
	FocusableWhenDisabled bool
	// As, when set, renders the bound view instead of the button's own,
	// such as a styled button made from it.
	As func(v core.View) core.Node
}

// Render implements core.Node.
func (b Root) Render(cx *core.Scope) core.Node {
	v := b.View
	field := primitive.FieldOf(cx)
	ref := field.ClaimRef(cx, v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:  "button",
		Slot:  primitive.Slot("button", ""),
		Label: v.Label,
		LabelFunc: func() string {
			own := b.View
			if own.LabelFunc != nil {
				if s := own.LabelFunc(); s != "" {
					return s
				}
			}
			if own.Label != "" || len(own.LabelledBy) > 0 {
				return own.Label
			}
			if field.LabelText() != "" || primitive.LabelOfRef(cx, ref) != "" {
				return ""
			}
			return textOf(own.Children)
		},
		Ref:      v.Ref,
		Role:     core.RoleButton,
		Disabled: v.Disabled,

		FocusableWhenDisabled: b.FocusableWhenDisabled,
	})
	var act *primitive.Action
	if b.OnAction != nil {
		act = primitive.NewAction(cx, primitive.ActionOptions{Run: b.OnAction,
			PendingAnnouncement: b.PendingAnnouncement, NoPendingAnnouncement: b.NoPendingAnnouncement})
	}
	busy := primitive.Any(act.Pending, v.Busy)
	if act == nil {
		busy = v.Busy
	}
	pending := func() bool { return busy != nil && busy() }

	// formEffect submits or resets the form after a press that was not
	// canceled.
	formEffect := func() {
		f := primitive.FormOf(cx)
		if f == nil {
			return
		}
		switch b.Type {
		case Submit:
			f.Submit()
		case Reset:
			f.Reset()
		}
	}
	then := func(d *primitive.Details, err error) {
		if err == nil && !d.Canceled() {
			agent.WithSource(cx, d.Source, formEffect)
		}
	}
	userPress := v.OnPress
	press := func(ev core.PressEvent) {
		if core.Untracked(cx, pending) || core.Untracked(cx, comp.Disabled) {
			return
		}
		if userPress != nil {
			userPress(ev)
		}
		if act != nil {
			act.Start(behavior.ReasonTriggerPress, then)
			return
		}
		formEffect()
	}
	comp.Action("press", func([]any) (any, error) {
		if core.Untracked(cx, pending) {
			return nil, fmt.Errorf("button %q: %w", comp.Label(), primitive.ErrPending)
		}
		if userPress != nil {
			userPress(core.PressEvent{})
		}
		if act != nil {
			return act.Agent(behavior.ReasonTriggerPress, then)
		}
		formEffect()
		return true, nil
	})
	comp.SetState(func() map[string]any {
		st := map[string]any{}
		if busy != nil {
			st["busy"] = core.Untracked(cx, pending)
		}
		if b.Type != Button {
			st["type"] = b.Type.String()
		}
		return act.State(st)
	})

	v.OnPress = nil
	v.Busy = busy
	v = primitive.Part{
		Scope:   cx,
		OnPress: press,
		PartStates: func() core.PartStates {
			var st core.PartStates
			if comp.Disabled() {
				st.Data = append(st.Data, primitive.DataDisabled)
			}
			if pending() {
				st.Data = append(st.Data, primitive.DataPending)
			}
			if act.Error() != nil {
				st.Data = append(st.Data, "error")
			}
			return st
		},
	}.Bind(v)
	v = comp.Root(v)
	if b.As != nil {
		return b.As(v)
	}
	return primitive.Pressable(v)
}

// textOf returns the text of the core.Text nodes in nodes and in the
// views among them, joined by spaces: a button's name when it has no
// label.
func textOf(nodes []core.Node) string {
	var parts []string
	for _, n := range nodes {
		var s string
		switch n := n.(type) {
		case core.Text:
			s = n.Content
			if n.ContentFunc != nil {
				s = n.ContentFunc()
			}
		case core.View:
			s = textOf(n.Children)
		}
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " ")
}
