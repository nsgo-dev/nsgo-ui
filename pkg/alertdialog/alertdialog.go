// Package alertdialog is a headless modal dialog that asks for an explicit
// decision: its Backdrop never closes it, only Escape, the Cancel part and
// Close parts cancel, and the Action part confirms. As it opens the first
// Cancel or Close part takes the focus, the least destructive choice.
// Confirmer queues confirmations an app asks for from anywhere and shows
// them one at a time.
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
// part of the open dialog and "cancel" its Cancel part, waiting with agent.Bridge.ActAsync for an
// OnAction that finishes later, whose "pending" and "error" states the component reports. Set Root.Confirm, or wrap the Root in agent.Confirm, so a person
// approves the agent's decision.
package alertdialog

import (
	"errors"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

type root struct {
	*overlay.Root
	panel *core.Ref
	// closers are the mounted Cancel and Close parts' Refs, in the order
	// they rendered, the first taking the focus as the dialog opens.
	closers []*core.Ref
	// press and dismiss are the agent presses of the mounted Action and
	// Cancel parts.
	press, dismiss func() (any, error)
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
	// Modal is behavior.ModalityModal by default: the page is inert and
	// the focus stays in the dialog. ModalityTrapFocus keeps only the focus
	// in it, leaving the page under it usable, which an alert dialog rarely
	// should.
	Modal behavior.Modality
	// NoCloseOnEscape keeps the dialog open on Escape, so only its Cancel
	// and Action parts close it.
	NoCloseOnEscape bool
	// Dismissible, when it returns false, keeps the dialog open on Escape
	// and back too, reporting each to OnDismissAttempt; its Cancel and
	// Action parts, triggers, the Controller and agents still close it.
	Dismissible      func() bool
	OnDismissAttempt func(reason behavior.Reason)
	// InitialFocus returns the Ref focused as the dialog opens; the first
	// Cancel or Close part by default, else the panel, and nothing when it
	// returns nil.
	// Opened by touch, the dialog focuses its panel instead.
	InitialFocus func() *core.Ref
	// FinalFocus returns the Ref focused as the dialog closes in place of
	// the trigger; a nil Ref leaves the focus where it is.
	FinalFocus func() *core.Ref
	// OnOpenChangeComplete runs once the dialog has opened or closed and
	// its Content's transition has ended.
	OnOpenChangeComplete func(open bool)
	// OnPayloadChange runs before a Trigger or the Controller changes the
	// payload; Details.Cancel keeps the current one.
	OnPayloadChange func(payload any, details *primitive.Details)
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

// StateOf returns the state of the alert dialog cx renders in, which its
// parts' views read to style themselves. Call it inside the Root.
func StateOf(cx *core.Scope) primitive.PopupState { return use(cx).Root }

// Render implements core.Node.
func (d Root) Render(cx *core.Scope) core.Node {
	r := &root{panel: new(core.Ref)}
	initial := d.InitialFocus
	if initial == nil {
		initial = func() *core.Ref {
			if len(r.closers) > 0 {
				return r.closers[0]
			}
			return r.panel
		}
	}
	r.Root = overlay.New(cx, overlay.Options{
		Kind:                   "alertdialog",
		Label:                  d.Label,
		LabelFunc:              d.LabelFunc,
		Open:                   d.Open,
		DefaultOpen:            d.DefaultOpen,
		OnOpenChange:           d.OnOpenChange,
		Modality:               d.Modal.Or(behavior.ModalityModal),
		NoCloseOnEscape:        d.NoCloseOnEscape,
		NoCloseOnOutsidePress:  true,
		NoCloseOnBackdropPress: true,
		Dismissible:            d.Dismissible,
		OnDismissAttempt:       d.OnDismissAttempt,
		InitialFocus:           initial,
		FinalFocus:             d.FinalFocus,
		OnOpenChangeComplete:   d.OnOpenChangeComplete,
		OnPayloadChange:        d.OnPayloadChange,
		Confirm:                d.Confirm,
		Controller:             d.Controller,
		FocusableWhenDisabled:  d.FocusableWhenDisabled,
	})
	comp := r.Component()
	comp.Action("cancel", func([]any) (any, error) {
		if r.dismiss != nil && r.Peek() {
			return r.dismiss()
		}
		return nil, r.CloseWith(r.cancelValue, behavior.ReasonClosePress)
	})
	comp.Action("confirm", func([]any) (any, error) {
		switch {
		case !r.Peek():
			return nil, errors.New("alertdialog is not open")
		case r.press == nil:
			return nil, errors.New("alertdialog has no Action part")
		}
		return r.press()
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
	// Shortcut is a key chord that opens the dialog as pressing the
	// trigger does.
	Shortcut string
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	return use(cx).TriggerPart(cx, t.View, overlay.TriggerOptions{Payload: t.Payload, Shortcut: t.Shortcut})
}

// Backdrop covers the app behind the open dialog and takes presses without
// closing it. Place it before Content.
type Backdrop struct{ View core.View }

// Render implements core.Node.
func (b Backdrop) Render(cx *core.Scope) core.Node { return use(cx).Backdrop(cx, b.View) }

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
	// OnAction, when set, runs before the dialog closes, which it does only
	// once the action succeeds: until then the part is pending (busy,
	// ignoring presses, still focusable) and the dialog stays open, and a
	// failure leaves the part in the error state (data-error:) until its
	// next press.
	OnAction primitive.AsyncAction
	// PendingAnnouncement is said once OnAction has run for about a second;
	// "Loading" when empty, and nothing with NoPendingAnnouncement.
	PendingAnnouncement   string
	NoPendingAnnouncement bool
}

// Render implements core.Node.
func (c Cancel) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := r.closer(cx, c.View)
	r.cancelValue = c.ReturnValue
	v, press := r.ClosePart(cx, v, behavior.ReasonClosePress, c.ReturnValue, overlay.Action(cx, primitive.ActionOptions{Run: c.OnAction, PendingAnnouncement: c.PendingAnnouncement, NoPendingAnnouncement: c.NoPendingAnnouncement}))
	r.dismiss = press
	cx.Cleanup(func() { r.dismiss = nil })
	return v
}

// Action is the button that confirms: its own OnPress, or an OnAction that
// finishes later, runs the decision, then the dialog closes with
// ReasonSelect. The agent "confirm" action presses it.
type Action struct {
	View core.View
	// ReturnValue is passed to Controller.Open's callback as it closes.
	ReturnValue any
	// OnAction, when set, runs before the dialog closes, which it does only
	// once the action succeeds: until then the part is pending (busy,
	// ignoring presses, still focusable) and the dialog stays open, and a
	// failure leaves the part in the error state (data-error:) until its
	// next press.
	OnAction primitive.AsyncAction
	// PendingAnnouncement is said once OnAction has run for about a second;
	// "Loading" when empty, and nothing with NoPendingAnnouncement.
	PendingAnnouncement   string
	NoPendingAnnouncement bool
}

// Render implements core.Node.
func (a Action) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v, press := r.ClosePart(cx, a.View, behavior.ReasonSelect, a.ReturnValue, overlay.Action(cx, primitive.ActionOptions{Run: a.OnAction, PendingAnnouncement: a.PendingAnnouncement, NoPendingAnnouncement: a.NoPendingAnnouncement}))
	r.press = press
	cx.Cleanup(func() { r.press = nil })
	return v
}

// closer counts v among the parts that take the focus as the dialog opens,
// until cx is cleaned up.
func (r *root) closer(cx *core.Scope, v core.View) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	r.closers = append(r.closers, ref)
	cx.Cleanup(func() { r.closers = slices.DeleteFunc(r.closers, func(x *core.Ref) bool { return x == ref }) })
	return v
}

// Close is a button that closes the dialog without acting, as Cancel does,
// after its own OnPress, with ReasonClosePress; an alert dialog may have
// several, such as a "Don't save" beside its Cancel. The first Cancel or
// Close part takes the focus as the dialog opens.
type Close struct {
	View core.View
	// ReturnValue is passed to Controller.Open's callback as it closes.
	ReturnValue any
	// OnAction, when set, runs before the dialog closes, which it does only
	// once the action succeeds: until then the part is pending (busy,
	// ignoring presses, still focusable) and the dialog stays open, and a
	// failure leaves the part in the error state (data-error:) until its
	// next press.
	OnAction primitive.AsyncAction
	// PendingAnnouncement is said once OnAction has run for about a second;
	// "Loading" when empty, and nothing with NoPendingAnnouncement.
	PendingAnnouncement   string
	NoPendingAnnouncement bool
}

// Render implements core.Node.
func (c Close) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v, _ := r.ClosePart(cx, r.closer(cx, c.View), behavior.ReasonClosePress, c.ReturnValue, overlay.Action(cx, primitive.ActionOptions{Run: c.OnAction, PendingAnnouncement: c.PendingAnnouncement, NoPendingAnnouncement: c.NoPendingAnnouncement}))
	return v
}
