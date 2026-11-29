// Package alertdialog is a headless modal dialog that asks for an explicit
// decision: its Backdrop never closes it, only Escape and the Cancel part
// cancel, and the Action part confirms. As it opens Cancel takes the focus,
// the least destructive choice.
//
//	alertdialog.Root{Label: "Delete project", Children: []core.Node{
//		alertdialog.Trigger{View: core.View{Children: []core.Node{core.Text{Content: "Delete"}}}},
//		alertdialog.Backdrop{},
//		alertdialog.Content{View: core.View{Children: []core.Node{
//			alertdialog.Title{View: core.View{Children: []core.Node{core.Text{Content: "Delete project?"}}}},
//			alertdialog.Cancel{View: core.View{Children: []core.Node{core.Text{Content: "Keep"}}}},
//			alertdialog.Action{View: core.View{OnPress: deleteProject, Children: []core.Node{core.Text{Content: "Delete"}}}},
//		}}},
//	}}
//
// Agents see an "alertdialog" component with an "open" state and the
// "setOpen", "open", "close", "toggle", "cancel" and "confirm" actions; "confirm" presses the Action
// part of the open dialog. Set Root.Confirm, or wrap the Root in agent.Confirm, so a person
// approves the agent's decision.
package alertdialog

import (
	"errors"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/overlay"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type root struct {
	*overlay.Root
	panel  *core.Ref
	cancel *core.Ref
	action func(core.PressEvent)
	// cancelValue is the Cancel part's ReturnValue, which the agent
	// "cancel" action returns too.
	cancelValue any
}

var rootKey = core.NewKey[*root]("nsgo-ui/alertdialog.root", nil)

func use(cx *core.Scope) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("alertdialog: part rendered outside alertdialog.Root")
	}
	return r
}

// Root owns the alert dialog's open state and agent registration. It
// renders its Children without an element of its own.
type Root struct {
	// Open makes the dialog controlled; OnOpenChange then stores changes.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Label names the dialog for agents.
	Label     string
	LabelFunc func() string
	// NoCloseOnEscape keeps the dialog open on Escape, so only its Cancel
	// and Action parts close it.
	NoCloseOnEscape bool
	// InitialFocus returns the Ref focused as the dialog opens; the Cancel
	// part by default, else the panel.
	InitialFocus func() *core.Ref
	// Confirm requires a person to approve every agent action on the
	// dialog, with this message, when non-empty.
	Confirm string
	// Controller, when set, opens and closes the alert dialog from outside.
	Controller *Controller
	// FocusableWhenDisabled keeps a disabled Trigger a Tab stop.
	FocusableWhenDisabled bool
	Children              []core.Node
}

// Controller opens the alert dialog from outside with a payload and hears how it
// closed: pass one from NewController in Root.Controller.
type Controller = primitive.OpenController

// Result is how a alert dialog opened with Controller.Open closed.
type Result = primitive.OpenResult

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return primitive.NewOpenController() }

// Render implements core.Node.
func (d Root) Render(cx *core.Scope) core.Node {
	r := &root{panel: new(core.Ref)}
	initial := d.InitialFocus
	if initial == nil {
		initial = func() *core.Ref {
			if r.cancel != nil {
				return r.cancel
			}
			return r.panel
		}
	}
	r.Root = overlay.New(cx, overlay.Options{
		Kind:                  "alertdialog",
		Label:                 d.Label,
		LabelFunc:             d.LabelFunc,
		Open:                  d.Open,
		DefaultOpen:           d.DefaultOpen,
		OnOpenChange:          d.OnOpenChange,
		Modal:                 true,
		NoCloseOnEscape:       d.NoCloseOnEscape,
		NoCloseOnOutsidePress: true,
		InitialFocus:          initial,
		Confirm:               d.Confirm,
		Controller:            d.Controller,
		FocusableWhenDisabled: d.FocusableWhenDisabled,
	})
	comp := r.Component()
	comp.Action("cancel", func([]any) (any, error) {
		return nil, r.CloseWith(r.cancelValue, behavior.ReasonClosePress)
	})
	comp.Action("confirm", func([]any) (any, error) {
		switch {
		case !r.Peek():
			return nil, errors.New("alertdialog is not open")
		case r.action == nil:
			return nil, errors.New("alertdialog has no Action part")
		}
		r.action(core.PressEvent{})
		return nil, nil
	})
	rootKey.Provide(cx, r)
	return core.Group(d.Children)
}

// Trigger is the button that opens and closes the alert dialog. Several
// triggers can share one alert dialog, each opening it with its own Payload, which
// the content reads from Controller.Payload.
type Trigger struct {
	View core.View
	// Payload is what the alert dialog opens with; comparable values only.
	Payload any
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	return use(cx).TriggerWith(cx, t.View, t.Payload)
}

// Backdrop covers the app behind the open dialog and takes presses without
// closing it. Place it before Content.
type Backdrop struct{ View core.View }

// Render implements core.Node.
func (b Backdrop) Render(cx *core.Scope) core.Node { return use(cx).Backdrop(b.View) }

// Content is the alert dialog panel, centered in a layer over the app. It
// stays mounted, hidden, while the dialog is closed.
type Content struct {
	View core.View
	// LayerStyle styles the layer holding the panel over its default, which
	// covers the app and centers the panel.
	LayerStyle core.Style
}

var layer = overlay.Cover.Merge(core.Style{JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter})

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := c.View
	if v.Ref == nil {
		v.Ref = r.panel
	} else {
		r.panel = v.Ref
	}
	if v.Focusable == nil {
		v.Focusable = r.Open
	}
	return r.Layer(core.Overlay{
		Style:         layer.Merge(c.LayerStyle),
		PointerEvents: core.PointerEventsBoxNone,
		Children:      []core.Node{r.Panel(cx, v, core.RoleAlertDialog)},
	})
}

// Title is the heading that names the dialog's panel.
type Title struct{ View core.View }

// Render implements core.Node.
func (t Title) Render(cx *core.Scope) core.Node { return use(cx).Title(t.View) }

// Description is the dialog's message.
type Description struct{ View core.View }

// Render implements core.Node.
func (d Description) Render(cx *core.Scope) core.Node { return use(cx).Description(d.View) }

// Cancel is the button that dismisses the dialog without acting, after its
// own OnPress, with ReasonClosePress.
type Cancel struct {
	View core.View
	// ReturnValue is passed to Controller.Open's callback as it closes.
	ReturnValue any
}

// Render implements core.Node.
func (c Cancel) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := c.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	r.cancel = v.Ref
	cx.Cleanup(func() {
		if r.cancel == v.Ref {
			r.cancel = nil
		}
	})
	r.cancelValue = c.ReturnValue
	return r.ClosePart(cx, v, behavior.ReasonClosePress, c.ReturnValue)
}

// Action is the button that confirms: its own OnPress runs the decision,
// then the dialog closes with ReasonSelect. The agent "confirm" action
// presses it.
type Action struct {
	View core.View
	// ReturnValue is passed to Controller.Open's callback as it closes.
	ReturnValue any
}

// Render implements core.Node.
func (a Action) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := r.ClosePart(cx, a.View, behavior.ReasonSelect, a.ReturnValue)
	r.action = v.OnPress
	cx.Cleanup(func() { r.action = nil })
	return v
}
