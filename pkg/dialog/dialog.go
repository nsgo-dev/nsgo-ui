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
// Trigger and Close are pressable buttons on core. Every part shows its slot
// ("dialog-trigger", "dialog-backdrop", "dialog-content", "dialog-title",
// "dialog-description", "dialog-close"); the Trigger shows "popup-open"
// while the dialog is open, and the Backdrop and Content "open" or
// "closed", "starting-style" and "ending-style", the Content "nested" and
// "nested-open" too. Inside the Root, primitive.Var reads the
// "nested-dialogs" variable, how many dialogs are open inside this one.
//
// Agents see a "dialog" component with an "open" state and the "setOpen",
// "open", "close" and "toggle" actions; acting on a component inside the closed dialog opens it first
// (Reveals).
package dialog

import (
	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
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
	// Modal is behavior.ModalityModal by default: the page is inert and
	// the focus stays in the dialog. ModalityTrapFocus keeps only the
	// focus in it and ModalityNone neither, leaving the page usable.
	Modal behavior.Modality
	// NoCloseOnEscape and NoCloseOnBackdropPress keep the dialog open on
	// those.
	NoCloseOnEscape        bool
	NoCloseOnBackdropPress bool
	// CloseOnOutsidePress closes a dialog that is not modal on a press on
	// the page around it.
	CloseOnOutsidePress bool
	// Dismissible, when it returns false, keeps the dialog open on Escape,
	// back and presses outside or on the Backdrop, reporting each to
	// OnDismissAttempt; Close parts, triggers, the Controller and agents
	// still close it.
	Dismissible      func() bool
	OnDismissAttempt func(reason behavior.Reason)
	// InitialFocus returns the Ref focused as the dialog opens; the panel
	// itself by default, and nothing when it returns nil. Opened by touch,
	// the dialog focuses its panel instead, so no software keyboard comes
	// up.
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

// StateOf returns the state of the dialog cx renders in, which its parts'
// views read to style themselves: its motion phase, its place in the layer
// stack and the dialogs open inside it. Call it inside the Root.
func StateOf(cx *core.Scope) primitive.PopupState { return use(cx).Root }

// Render implements core.Node.
func (d Root) Render(cx *core.Scope) core.Node {
	r := &root{panel: new(core.Ref)}
	initial := d.InitialFocus
	if initial == nil {
		initial = func() *core.Ref { return r.panel }
	}
	r.Root = overlay.New(cx, overlay.Options{
		Kind:                   "dialog",
		Label:                  d.Label,
		LabelFunc:              d.LabelFunc,
		Open:                   d.Open,
		DefaultOpen:            d.DefaultOpen,
		OnOpenChange:           d.OnOpenChange,
		Modality:               d.Modal.Or(behavior.ModalityModal),
		NoCloseOnEscape:        d.NoCloseOnEscape,
		NoCloseOnOutsidePress:  !d.CloseOnOutsidePress,
		NoCloseOnBackdropPress: d.NoCloseOnBackdropPress,
		Dismissible:            d.Dismissible,
		OnDismissAttempt:       d.OnDismissAttempt,
		InitialFocus:           initial,
		FinalFocus:             d.FinalFocus,
		OnOpenChangeComplete:   d.OnOpenChangeComplete,
		OnPayloadChange:        d.OnPayloadChange,
		Controller:             d.Controller,
		FocusableWhenDisabled:  d.FocusableWhenDisabled,
	})
	rootKey.Provide(cx, r)
	primitive.ProvideVars(cx, primitive.Vars{"nested-dialogs": func() float64 { return float64(r.NestedOpen()) }})
	return core.Group(d.Children)
}

// Trigger is the button that opens and closes the dialog. Several triggers
// can share one dialog, each opening it with its own Payload, which the
// content reads from Controller.Payload.
type Trigger struct {
	View core.View
	// Payload is what the dialog opens with; comparable values only.
	Payload any
	// Shortcut is a key chord, such as "mod+k", that toggles the dialog as
	// pressing the trigger does.
	Shortcut string
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	v := primitive.Pressable(slot(t.View, "trigger"))
	return use(cx).TriggerPart(cx, v, overlay.TriggerOptions{Payload: t.Payload, Shortcut: t.Shortcut})
}

// slot returns v showing the slot of the dialog's part.
func slot(v core.View, part string) core.View {
	v.PartStates = primitive.MergeStates(primitive.SlotStates(primitive.Slot("dialog", part)), v.PartStates)
	return v
}

// Backdrop covers the app behind the open dialog; pressing it closes the
// dialog unless Root.NoCloseOnBackdropPress. Place it before Content.
type Backdrop struct{ View core.View }

// Render implements core.Node.
func (b Backdrop) Render(cx *core.Scope) core.Node {
	return use(cx).Backdrop(cx, slot(b.View, "backdrop"))
}

// Content is the dialog panel, centered in a layer over the app that lets
// presses around it through to the Backdrop. It stays mounted, hidden,
// while the dialog is closed, and shown while it closes until its
// transition ends. It shows the "starting-style" and "ending-style" data states in
// those motion phases, "nested" inside another open dialog and
// "nested-open" with one open inside it.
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
		Children:      []core.Node{panel(cx, r, slot(c.View, "content"), core.RoleDialog)},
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
func (t Title) Render(cx *core.Scope) core.Node { return use(cx).Title(slot(t.View, "title")) }

// Description is the dialog's supporting text.
type Description struct{ View core.View }

// Render implements core.Node.
func (d Description) Render(cx *core.Scope) core.Node {
	return use(cx).Description(slot(d.View, "description"))
}

// Close is a button that closes the dialog after its own OnPress, for
// ReasonClosePress.
type Close struct {
	View core.View
	// ReturnValue is passed to Controller.Open's callback as the dialog
	// closes, as a confirm button's choice.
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
	v, _ := use(cx).ClosePart(cx, primitive.Pressable(slot(c.View, "close")), behavior.ReasonClosePress, c.ReturnValue, overlay.Action(cx, primitive.ActionOptions{Run: c.OnAction, PendingAnnouncement: c.PendingAnnouncement, NoPendingAnnouncement: c.NoPendingAnnouncement}))
	return v
}
