// Package popover is a headless non-modal popup beside its trigger: the
// Trigger toggles the Content, or opens it as the pointer rests on it with
// OpenOnHover, and Escape, a press outside or a Close part closes it. Focus returns to the trigger as it closes, except after a press
// outside, which leaves the focus where the press put it.
//
//	popover.Root{Label: "Filters", Children: []core.Node{
//		popover.Trigger{View: core.View{Children: []core.Node{core.Text{Content: "Filters"}}}},
//		popover.Content{Placement: core.PlaceBottom, View: core.View{Children: []core.Node{
//			popover.Arrow{View: arrowView},
//			popover.Title{View: core.View{Children: []core.Node{core.Text{Content: "Filters"}}}},
//			...
//			popover.Close{View: core.View{Children: []core.Node{core.Text{Content: "Done"}}}},
//		}}},
//	}}
//
// Agents see a "popover" component with an "open" state and the "setOpen",
// "open", "close" and "toggle" actions; acting on a component inside the closed popover opens it first
// (Reveals).
package popover

import (
	"time"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

type root struct {
	*overlay.Root
	panel *core.Ref
}

var rootKey = core.NewKey[*root]("nsgo-ui/popover.root", nil)

func use(cx *core.Scope) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("popover: part rendered outside popover.Root")
	}
	return r
}

// Root owns the popover's open state and agent registration. It renders its
// Children without an element of its own.
type Root struct {
	// Open makes the popover controlled; OnOpenChange then stores changes.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Label names the popover for agents.
	Label     string
	LabelFunc func() string
	// Modal is behavior.ModalityNone by default: the page stays usable and
	// the focus may leave. ModalityTrapFocus keeps Tab inside the popover,
	// a press outside still closing it, and ModalityModal also makes the
	// page inert. A popover presented as a sheet is modal.
	Modal                 behavior.Modality
	NoCloseOnEscape       bool
	NoCloseOnOutsidePress bool
	// Dismissible, when it returns false, keeps the popover open on Escape,
	// back, presses outside and swipes, reporting each to
	// OnDismissAttempt; Close parts, triggers, the Controller and agents
	// still close it.
	Dismissible      func() bool
	OnDismissAttempt func(reason behavior.Reason)
	// InitialFocus returns the Ref focused as the popover opens; the panel
	// itself by default, and nothing when it returns nil. Opened by touch,
	// the popover focuses its panel instead, so no software keyboard comes
	// up.
	InitialFocus func() *core.Ref
	// FinalFocus returns the Ref focused as the popover closes in place of
	// the trigger; a nil Ref leaves the focus where it is.
	FinalFocus func() *core.Ref
	// OnOpenChangeComplete runs once the popover has opened or closed and
	// its Content's transition has ended.
	OnOpenChangeComplete func(open bool)
	// OnPayloadChange runs before a Trigger or the Controller changes the
	// payload; Details.Cancel keeps the current one.
	OnPayloadChange func(payload any, details *primitive.Details)
	// Controller, when set, opens and closes the popover from outside.
	Controller *Controller
	// FocusableWhenDisabled keeps a disabled Trigger a Tab stop.
	FocusableWhenDisabled bool
	Children              []core.Node
}

// Controller opens the popover from outside with a payload and hears how it
// closed: pass one from NewController in Root.Controller.
type Controller = primitive.OpenController

// Result is how a popover opened with Controller.Open closed.
type Result = primitive.OpenResult

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return primitive.NewOpenController() }

// StateOf returns the state of the popover cx renders in, which its parts'
// views read to style themselves: where the Content went, its motion phase
// and whether it is a sheet. Call it inside the Root.
func StateOf(cx *core.Scope) primitive.PopupState { return use(cx).Root }

// Render implements core.Node.
func (p Root) Render(cx *core.Scope) core.Node {
	r := &root{panel: new(core.Ref)}
	initial := p.InitialFocus
	if initial == nil {
		initial = func() *core.Ref { return r.panel }
	}
	r.Root = overlay.New(cx, overlay.Options{
		Kind:                   "popover",
		Label:                  p.Label,
		LabelFunc:              p.LabelFunc,
		Open:                   p.Open,
		DefaultOpen:            p.DefaultOpen,
		OnOpenChange:           p.OnOpenChange,
		Modality:               p.Modal,
		NoCloseOnEscape:        p.NoCloseOnEscape,
		NoCloseOnOutsidePress:  p.NoCloseOnOutsidePress,
		NoCloseOnBackdropPress: p.NoCloseOnOutsidePress,
		Dismissible:            p.Dismissible,
		OnDismissAttempt:       p.OnDismissAttempt,
		InitialFocus:           initial,
		FinalFocus:             p.FinalFocus,
		OnOpenChangeComplete:   p.OnOpenChangeComplete,
		OnPayloadChange:        p.OnPayloadChange,
		Controller:             p.Controller,
		FocusableWhenDisabled:  p.FocusableWhenDisabled,
	})
	rootKey.Provide(cx, r)
	return core.Group(p.Children)
}

// Trigger is the button that opens and closes the popover. It anchors
// the Content; place it before Content. Several
// triggers can share one popover, each opening it with its own Payload, which
// the content reads from Controller.Payload.
type Trigger struct {
	View core.View
	// Payload is what the popover opens with; comparable values only.
	Payload any
	// Shortcut is a key chord that toggles the popover as pressing the
	// trigger does.
	Shortcut string
	// OpenOnHover also opens the popover, for ReasonHover, once the
	// pointer has rested Delay on the trigger, 600ms when 0 and at once
	// when negative, without moving the focus; it closes CloseDelay after
	// the pointer leaves both the trigger and the Content, 300ms when 0.
	// Pressing the trigger while its hover opened the popover keeps it
	// open until it closes otherwise.
	OpenOnHover       bool
	Delay, CloseDelay time.Duration
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	return use(cx).TriggerPart(cx, t.View, overlay.TriggerOptions{Payload: t.Payload, Shortcut: t.Shortcut,
		OpenOnHover: t.OpenOnHover, Delay: t.Delay, CloseDelay: t.CloseDelay})
}

// Content is the popover panel, laid in an overlay beside its anchor, the
// trigger that opened it by default, or in a sheet along the window's
// bottom. It stays mounted, hidden, while the popover is closed, and shown
// while it closes until its transition ends. It closes for
// ReasonAnchorHidden once its anchor unmounts or leaves the window.
//
// It shows the "starting-style" and "ending-style" data states in those motion phases,
// "side" and "align" for where it went (side=top, align=start), and
// "presentation=sheet"; StateOf's Position
// gives the room it has, its anchor's size and its transform origin.
type Content struct {
	View core.View
	// Side is the side of the anchor the content goes on, below by default
	// and flipped when there is no room; Align its alignment along it.
	Side  behavior.Side
	Align core.Align
	// SideOffset is the gap to the anchor and AlignOffset a shift along
	// its side; CollisionPadding keeps the content off the window's edges.
	SideOffset, AlignOffset, CollisionPadding core.Points
	// Anchor places the content against another element, a point or a
	// rectangle instead of the trigger.
	Anchor behavior.Anchor
	// ArrowPadding keeps the Arrow part off the content's corners.
	ArrowPadding core.Points
	// Presentation is PresentPopover by default; PresentSheet lays the
	// content along the window's bottom over an inert page, which a swipe
	// down closes, and PresentAuto does so on small touch screens.
	Presentation behavior.Presentation
	// Placement, Offset and Margin are the former Side, SideOffset and
	// CollisionPadding, used while those are zero.
	Placement      core.Placement
	Offset, Margin core.Points
}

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
	return r.Anchored(cx, overlay.Placement{
		Side: c.Side, Align: c.Align, SideOffset: c.SideOffset, AlignOffset: c.AlignOffset,
		CollisionPadding: c.CollisionPadding, Anchor: c.Anchor, ArrowPadding: c.ArrowPadding,
		Presentation: c.Presentation, Wrap: r.HoverContent,
	}.Or(c.Placement, c.Offset, c.Margin), v, core.RoleDialog)
}

// Arrow points from the Content at its anchor. Render it inside the
// Content's View: it lies outside the edge facing the anchor, at
// StateOf's Position.ArrowOffset along it, and shows the "side-*" data
// states and "clamped" when it cannot point at the anchor's center. It is
// hidden in a sheet.
type Arrow struct{ View core.View }

// Render implements core.Node.
func (a Arrow) Render(cx *core.Scope) core.Node { return use(cx).Arrow(cx, a.View) }

// Title is the heading that names the popover's Content.
type Title struct{ View core.View }

// Render implements core.Node.
func (t Title) Render(cx *core.Scope) core.Node { return use(cx).Title(t.View) }

// Description is the popover's supporting text.
type Description struct{ View core.View }

// Render implements core.Node.
func (d Description) Render(cx *core.Scope) core.Node { return use(cx).Description(d.View) }

// Close is a button that closes the popover after its own OnPress, for
// ReasonClosePress. A popover may have several, each with its own
// ReturnValue, as "Apply" and "Cancel".
type Close struct {
	View core.View
	// ReturnValue is passed to Controller.Open's callback as the popover
	// closes.
	ReturnValue any
	// OnAction, when set, runs before the popover closes, which it does
	// only once the action succeeds: until then the part is pending (busy,
	// ignoring presses, still focusable) and the popover stays open, and a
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
