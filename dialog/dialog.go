// Package dialog is a headless modal dialog: a Trigger opens a Content
// panel over the app, laid in a layer above a Backdrop, which Escape, a
// Backdrop press or a Close part closes. While it is open focus stays inside
// the panel and returns to the trigger as it closes.
//
//	dialog.Root{Label: "Rename", Children: []core.Node{
//		dialog.Trigger{View: core.View{Children: []core.Node{core.Text{Content: "Rename"}}}},
//		dialog.Backdrop{View: core.View{Class: "bg-black/40"}},
//		dialog.Content{View: core.View{Children: []core.Node{
//			dialog.Title{View: core.View{Children: []core.Node{core.Text{Content: "Rename file"}}}},
//			dialog.Close{View: core.View{Children: []core.Node{core.Text{Content: "Done"}}}},
//		}}},
//	}}
//
// Agents see a "dialog" component with an "open" state and the "setOpen",
// "open", "close" and "toggle" actions; acting on a component inside the closed dialog opens it first
// (Reveals).
package dialog

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/overlay"
	"github.com/oneo-me/nsgo-ui/primitive"
)

type root struct {
	*overlay.Root
	panel *core.Ref
}

var rootKey = core.NewKey[*root]("nsgo-ui/dialog.root", nil)

func use(cx *core.Scope) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("dialog: part rendered outside dialog.Root")
	}
	return r
}

// Root owns the dialog's open state and agent registration. It renders its
// Children without an element of its own.
type Root struct {
	// Open makes the dialog controlled; OnOpenChange then stores changes.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Label names the dialog for agents.
	Label     string
	LabelFunc func() string
	// NoCloseOnEscape and NoCloseOnBackdropPress keep the dialog open on
	// those.
	NoCloseOnEscape        bool
	NoCloseOnBackdropPress bool
	// InitialFocus returns the Ref focused as the dialog opens; the panel
	// itself by default.
	InitialFocus func() *core.Ref
	// Controller, when set, opens and closes the dialog from outside.
	Controller *Controller
	// FocusableWhenDisabled keeps a disabled Trigger a Tab stop.
	FocusableWhenDisabled bool
	Children              []core.Node
}

// Controller opens the dialog from outside with a payload and hears how it
// closed: pass one from NewController in Root.Controller.
type Controller = primitive.OpenController

// Result is how a dialog opened with Controller.Open closed.
type Result = primitive.OpenResult

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return primitive.NewOpenController() }

// Render implements core.Node.
func (d Root) Render(cx *core.Scope) core.Node {
	r := &root{panel: new(core.Ref)}
	initial := d.InitialFocus
	if initial == nil {
		initial = func() *core.Ref { return r.panel }
	}
	r.Root = overlay.New(cx, overlay.Options{
		Kind:                  "dialog",
		Label:                 d.Label,
		LabelFunc:             d.LabelFunc,
		Open:                  d.Open,
		DefaultOpen:           d.DefaultOpen,
		OnOpenChange:          d.OnOpenChange,
		Modal:                 true,
		NoCloseOnEscape:       d.NoCloseOnEscape,
		NoCloseOnOutsidePress: d.NoCloseOnBackdropPress,
		InitialFocus:          initial,
		Controller:            d.Controller,
		FocusableWhenDisabled: d.FocusableWhenDisabled,
	})
	rootKey.Provide(cx, r)
	return core.Group(d.Children)
}

// Trigger is the button that opens and closes the dialog. Several triggers
// can share one dialog, each opening it with its own Payload, which the
// content reads from Controller.Payload.
type Trigger struct {
	View core.View
	// Payload is what the dialog opens with; comparable values only.
	Payload any
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	return use(cx).TriggerWith(cx, t.View, t.Payload)
}

// Backdrop covers the app behind the open dialog; pressing it closes the
// dialog unless Root.NoCloseOnBackdropPress. Place it before Content.
type Backdrop struct{ View core.View }

// Render implements core.Node.
func (b Backdrop) Render(cx *core.Scope) core.Node { return use(cx).Backdrop(b.View) }

// Content is the dialog panel, centered in a layer over the app that lets
// presses around it through to the Backdrop. It stays mounted, hidden,
// while the dialog is closed.
type Content struct {
	View core.View
	// LayerStyle styles the layer holding the panel over its default, which
	// covers the app and centers the panel.
	LayerStyle core.Style
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx)
	return r.Layer(core.Overlay{
		Style:         layer.Merge(c.LayerStyle),
		PointerEvents: core.PointerEventsBoxNone,
		Children:      []core.Node{panel(cx, r, c.View, core.RoleDialog)},
	})
}

var layer = overlay.Cover.Merge(core.Style{JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter})

func panel(cx *core.Scope, r *root, v core.View, role core.Role) core.View {
	if v.Ref == nil {
		v.Ref = r.panel
	} else {
		r.panel = v.Ref
	}
	if v.Focusable == nil {
		v.Focusable = r.Open
	}
	return r.Panel(cx, v, role)
}

// Title is the heading that names the dialog's panel.
type Title struct{ View core.View }

// Render implements core.Node.
func (t Title) Render(cx *core.Scope) core.Node { return use(cx).Title(t.View) }

// Description is the dialog's supporting text.
type Description struct{ View core.View }

// Render implements core.Node.
func (d Description) Render(cx *core.Scope) core.Node { return use(cx).Description(d.View) }

// Close is a button that closes the dialog after its own OnPress, for
// ReasonClosePress.
type Close struct {
	View core.View
	// ReturnValue is passed to Controller.Open's callback as the dialog
	// closes, as a confirm button's choice.
	ReturnValue any // OnAction, when set, runs before the dialog closes, which it does only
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
	v, _ := use(cx).ClosePart(cx, c.View, behavior.ReasonClosePress, c.ReturnValue, overlay.Action(cx, primitive.ActionOptions{Run: c.OnAction, PendingAnnouncement: c.PendingAnnouncement, NoPendingAnnouncement: c.NoPendingAnnouncement}))
	return v
}
