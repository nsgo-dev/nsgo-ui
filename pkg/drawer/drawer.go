// Package drawer is a headless modal panel that slides in from a side of the
// app: a Trigger opens the Content against the Side it names, over a
// Backdrop, and Escape, a Backdrop press or a Close part closes it. While it
// is open focus stays inside the panel and returns to the trigger as it
// closes. The start and end sides follow the layout direction, so they
// mirror in right-to-left layouts.
//
// A finger drags the panel along its axis. With SnapPoints it rests at
// several sizes, such as a sheet at a third of the window or whole: a drag
// lets go at the snap point nearest to where it would coast to, a Handle
// steps between them, and ModalAbove leaves the page usable below one. A
// drag past a quarter below the smallest snap point, or a flick toward the
// Side below it, closes the drawer; a scroll view inside scrolls first. A
// SwipeArea along the window's edge drags the closed drawer in, and a
// Provider tells the page around how far open its drawers are (OutletOf,
// Indent).
//
//	drawer.Root{Label: "Settings", Children: []core.Node{
//		drawer.Trigger{View: core.View{Children: []core.Node{core.Text{Content: "Settings"}}}},
//		drawer.Backdrop{View: core.View{Class: "bg-black/40"}},
//		drawer.Content{Side: drawer.SideEnd, View: core.View{Class: "w-80", Children: []core.Node{
//			drawer.Title{View: core.View{Children: []core.Node{core.Text{Content: "Settings"}}}},
//			drawer.Close{View: core.View{Children: []core.Node{core.Text{Content: "Done"}}}},
//		}}},
//	}}
//
// Agents see a "drawer" component with an "open" state and the "setOpen",
// "open", "close" and "toggle" actions, and with SnapPoints a "snapPoint"
// state and a "setSnapPoint" action taking a snap point's name ("50%",
// "200pt", "content"); acting on a component inside the closed drawer opens
// it first (Reveals).
package drawer

import (
	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Side is the edge of the app a drawer's panel lies against.
type Side uint8

const (
	// SideEnd is the trailing edge: the right in left-to-right layouts and
	// the left in right-to-left ones. It is the default.
	SideEnd Side = iota
	// SideStart is the leading edge: the left in left-to-right layouts and
	// the right in right-to-left ones.
	SideStart
	SideTop
	SideBottom
)

// String returns "end", "start", "top" or "bottom".
func (s Side) String() string {
	switch s {
	case SideStart:
		return "start"
	case SideTop:
		return "top"
	case SideBottom:
		return "bottom"
	}
	return "end"
}

type root struct {
	*overlay.Root
	cx      *core.Scope
	panel   *core.Ref
	layer   *core.Ref
	noSwipe bool
	// side is the Content's Side; points the Root's SnapPoints and snap
	// the snap point it rests at.
	side   *core.Signal[Side]
	points []SnapPoint
	snap   *primitive.State[SnapPoint]
	// geo is what the snap points resolve against, measured as the panel
	// lays out.
	geo *core.Signal[geometry]
	// dragging is set while a finger drags the panel, or drags it in from
	// the edge, and shown is how much of the panel shows meanwhile;
	// released is where a drag that opened the drawer let go.
	dragging *core.Signal[bool]
	shown    *core.Signal[core.Points]
	released core.Points
	swiped   bool
	// modalAbove is the Root's ModalAbove.
	modalAbove SnapPoint
}

var rootKey = core.NewKey[*root]("nsgo-ui/drawer.root", nil)

func use(cx *core.Scope) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("drawer: part rendered outside drawer.Root")
	}
	return r
}

// Root owns the drawer's open state and agent registration. It renders its
// Children without an element of its own.
type Root struct {
	// Open makes the drawer controlled; OnOpenChange then stores changes.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Label names the drawer for agents.
	Label     string
	LabelFunc func() string
	// Modal is behavior.ModalityModal by default: the page is inert and
	// the focus stays in the drawer. ModalityTrapFocus keeps only the
	// focus in it and ModalityNone neither, leaving the page usable.
	Modal behavior.Modality
	// NoCloseOnEscape and NoCloseOnBackdropPress keep the drawer open on
	// those.
	NoCloseOnEscape        bool
	NoCloseOnBackdropPress bool
	// CloseOnOutsidePress closes a drawer that is not modal on a press on
	// the page around it.
	CloseOnOutsidePress bool
	// NoCloseOnSwipe keeps the drawer open when its panel is dragged or
	// flicked toward its Side; it still moves between its snap points.
	NoCloseOnSwipe bool
	// SnapPoints are the places the panel rests at, in any order: how much
	// of it shows from its Side as a Fraction of the window, in points
	// (Pt) or as its content (SnapContent). Dragging the panel lets go at
	// the snap point nearest to where it would coast to; past a quarter
	// below the smallest, or flicked toward the Side below it, it closes.
	// Without SnapPoints the panel rests whole.
	SnapPoints []SnapPoint
	// SnapPoint makes the snap point controlled; OnSnapPointChange then
	// stores changes. DefaultSnapPoint is where an uncontrolled drawer
	// rests as it opens; the first of SnapPoints when zero. Changes report
	// ReasonDrag for a drag, ReasonTriggerPress for a Handle press,
	// ReasonStepKey for its keys and ReasonImperative for the
	// SnapController and agents.
	SnapPoint         func() SnapPoint
	DefaultSnapPoint  SnapPoint
	OnSnapPointChange func(point SnapPoint, details *primitive.Details)
	// SnapController, when set, reads and moves the snap point from
	// outside.
	SnapController *SnapController
	// ModalAbove, when set, makes a modal drawer modal only while it rests
	// at a snap point showing at least as much as ModalAbove: below it no
	// inert layer covers the page, the Backdrop hides and the focus is
	// free, so the page stays usable beside a small sheet.
	ModalAbove SnapPoint
	// Dismissible, when it returns false, keeps the drawer open on Escape,
	// back, swipes and presses outside or on the Backdrop, reporting each
	// to OnDismissAttempt; Close parts, triggers, the Controller and agents
	// still close it.
	Dismissible      func() bool
	OnDismissAttempt func(reason behavior.Reason)
	// InitialFocus returns the Ref focused as the drawer opens; the panel
	// itself by default, and nothing when it returns nil. Opened by touch,
	// the drawer focuses its panel instead.
	InitialFocus func() *core.Ref
	// FinalFocus returns the Ref focused as the drawer closes in place of
	// the trigger; a nil Ref leaves the focus where it is.
	FinalFocus func() *core.Ref
	// OnOpenChangeComplete runs once the drawer has opened or closed and
	// its Content's transition has ended.
	OnOpenChangeComplete func(open bool)
	// OnPayloadChange runs before a Trigger or the Controller changes the
	// payload; Details.Cancel keeps the current one.
	OnPayloadChange func(payload any, details *primitive.Details)
	// Controller, when set, opens and closes the drawer from outside.
	Controller *Controller
	// FocusableWhenDisabled keeps a disabled Trigger a Tab stop.
	FocusableWhenDisabled bool
	Children              []core.Node
}

// Controller opens the drawer from outside with a payload and hears how it
// closed: pass one from NewController in Root.Controller.
type Controller = primitive.OpenController

// Result is how a drawer opened with Controller.Open closed.
type Result = primitive.OpenResult

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return primitive.NewOpenController() }

// SnapController reads and moves a drawer's snap point from outside: pass
// one from NewSnapController in Root.SnapController.
type SnapController = primitive.StateController[SnapPoint]

// NewSnapController returns a SnapController to pass in
// Root.SnapController.
func NewSnapController() *SnapController { return primitive.NewStateController[SnapPoint]() }

// State is what a drawer's parts read of it to style themselves, each
// method tracked inside reactive computations.
type State interface {
	primitive.PopupState
	// SnapPoint is the snap point the drawer rests at; zero without
	// SnapPoints.
	SnapPoint() SnapPoint
	// Dragging reports whether a finger drags the panel, or drags it in
	// from the window's edge.
	Dragging() bool
	// Progress is how far open the drawer is, following a drag: 0 closed,
	// 1 resting at its largest snap point.
	Progress() float64
}

// StateOf returns the state of the drawer cx renders in, which its parts'
// views read to style themselves. Call it inside the Root.
func StateOf(cx *core.Scope) State { return use(cx) }

// Render implements core.Node.
func (d Root) Render(cx *core.Scope) core.Node {
	r := &root{cx: cx, panel: new(core.Ref), layer: new(core.Ref), noSwipe: d.NoCloseOnSwipe,
		side: core.NewSignal(cx, SideEnd), points: d.SnapPoints, modalAbove: d.ModalAbove,
		geo:      core.NewSignal(cx, geometry{}),
		dragging: core.NewSignal(cx, false), shown: core.NewSignal(cx, core.Points(0))}
	def := d.DefaultSnapPoint
	if def.IsZero() && len(d.SnapPoints) > 0 {
		def = d.SnapPoints[0]
	}
	r.snap = primitive.NewState(cx, primitive.StateOptions[SnapPoint]{
		Value:    d.SnapPoint,
		Default:  def,
		OnChange: d.OnSnapPointChange,
	})
	d.SnapController.Attach(cx, r.snap)
	initial := d.InitialFocus
	if initial == nil {
		initial = func() *core.Ref { return r.panel }
	}
	var modalWhen func() bool
	if !d.ModalAbove.IsZero() {
		modalWhen = r.modalNow
	}
	r.Root = overlay.New(cx, overlay.Options{
		Kind:                   "drawer",
		Label:                  d.Label,
		LabelFunc:              d.LabelFunc,
		Open:                   d.Open,
		DefaultOpen:            d.DefaultOpen,
		OnOpenChange:           d.OnOpenChange,
		Modality:               d.Modal.Or(behavior.ModalityModal),
		ModalWhen:              modalWhen,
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
	r.snaps(cx, d.SnapPoint == nil)
	outletKey.Use(cx).add(cx, r)
	rootKey.Provide(cx, r)
	return core.Group(d.Children)
}

// Trigger is the button that opens and closes the drawer. Several
// triggers can share one drawer, each opening it with its own Payload, which
// the content reads from Controller.Payload.
type Trigger struct {
	View core.View
	// Payload is what the drawer opens with; comparable values only.
	Payload any
	// Shortcut is a key chord that toggles the drawer as pressing the
	// trigger does.
	Shortcut string
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	return use(cx).TriggerPart(cx, t.View, overlay.TriggerOptions{Payload: t.Payload, Shortcut: t.Shortcut})
}

// Backdrop covers the app behind the open drawer; pressing it closes the
// drawer unless Root.NoCloseOnBackdropPress. Place it before Content.
type Backdrop struct{ View core.View }

// Render implements core.Node.
func (b Backdrop) Render(cx *core.Scope) core.Node { return use(cx).Backdrop(cx, b.View) }

// Content is the drawer panel, laid against Side in a layer over the app
// that lets presses around it through to the Backdrop. The panel spans the
// side's length; its View sets how far it reaches in. It stays mounted,
// hidden, while the drawer is closed, and shown while it closes until its
// transition ends; it shows the "starting-style" and "ending-style" data states in
// those motion phases.
//
// A finger dragging the panel moves it along its axis: it settles at a snap
// point or closes as Root.SnapPoints says, stretching past the largest. A
// scroll view inside scrolls first, and the panel moves once it is at its
// top. While a drag lasts the panel shows the "dragging" data state, so
// its transition can wait for the release; at rest at a snap point it is
// moved toward its Side by a Transform.
type Content struct {
	View core.View
	Side Side
	// LayerStyle styles the layer holding the panel over its default, which
	// covers the app and lays the panel against Side.
	LayerStyle core.Style
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx)
	cx.Untrack(func() { r.side.Set(c.Side) })
	v := c.View
	if v.Ref == nil {
		v.Ref = r.panel
	} else {
		r.panel = v.Ref
	}
	if v.Focusable == nil {
		v.Focusable = r.Open
	}
	v = r.bindPanel(cx, v, c.Side)
	return r.Layer(core.Overlay{
		Ref:           r.layer,
		Style:         layer(c.Side).Merge(c.LayerStyle),
		PointerEvents: core.PointerEventsBoxNone,
		Children:      []core.Node{r.Panel(cx, v, core.RoleDialog)},
	})
}

// closeDirection is the physical direction that closes a drawer on side,
// as a unit vector: toward the side, which for start and end follows the
// layout direction.
func closeDirection(side Side, rtl bool) core.Point {
	switch side {
	case SideTop:
		return core.Point{Y: -1}
	case SideBottom:
		return core.Point{Y: 1}
	case SideStart:
		if rtl {
			return core.Point{X: 1}
		}
		return core.Point{X: -1}
	}
	if rtl {
		return core.Point{X: -1}
	}
	return core.Point{X: 1}
}

// layer lays the panel against side: a row for start and end, which the
// layout mirrors in right-to-left, a column for top and bottom.
func layer(side Side) core.Style {
	s := core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, AlignItems: core.AlignStretch}
	switch side {
	case SideStart:
		s.JustifyContent = core.JustifyStart
	case SideTop:
		s.Direction, s.JustifyContent = core.Column, core.JustifyStart
	case SideBottom:
		s.Direction = core.Column
	}
	return overlay.Cover.Merge(s)
}

// Title is the heading that names the drawer's panel.
type Title struct{ View core.View }

// Render implements core.Node.
func (t Title) Render(cx *core.Scope) core.Node { return use(cx).Title(t.View) }

// Description is the drawer's supporting text.
type Description struct{ View core.View }

// Render implements core.Node.
func (d Description) Render(cx *core.Scope) core.Node { return use(cx).Description(d.View) }

// Close is a button that closes the drawer after its own OnPress, for
// ReasonClosePress.
type Close struct {
	View core.View
	// ReturnValue is passed to Controller.Open's callback as the drawer
	// closes.
	ReturnValue any
	// OnAction, when set, runs before the drawer closes, which it does only
	// once the action succeeds: until then the part is pending (busy,
	// ignoring presses, still focusable) and the drawer stays open, and a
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
