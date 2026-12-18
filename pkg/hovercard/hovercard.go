// Package hovercard is a headless non-modal card of rich content previewing
// what its Trigger points at, such as a profile behind a user name. It opens
// after the pointer rests on the trigger or at once on keyboard focus, stays
// open while the pointer is on the card, and closes after the pointer leaves
// both, on a press of the trigger, on Escape and on a press outside. Opening
// never moves focus into the card, but the card follows its trigger in the
// Tab order: Tab from the trigger moves into the open card, which stays
// open while the focus is inside it and closes as the focus leaves both.
//
//	hovercard.Root{Label: "Ada Lovelace", Children: []core.Node{
//		hovercard.Trigger{View: core.View{Children: []core.Node{
//			nsgoui.Button{Label: "@ada", Text: "@ada", OnPress: openProfile},
//		}}},
//		hovercard.Content{View: core.View{Children: []core.Node{
//			core.Text{Content: "Ada Lovelace"},
//			nsgoui.Button{Label: "Follow", Text: "Follow", OnPress: follow},
//		}}},
//	}}
//
// Agents see a "hovercard" component with an "open" state and the "setOpen",
// "open", "close" and "toggle" actions; acting on a component inside the
// closed card opens it first (Reveals). Hover cards inside a tooltip.Group
// show one at a time with the tooltips there.
package hovercard

import (
	"time"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

type root struct {
	*overlay.Root
	hover *behavior.HoverIntent
}

var rootKey = core.NewKey[*root]("nsgo-ui/hovercard.root", nil)

func use(cx *core.Scope) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("hovercard: part rendered outside hovercard.Root")
	}
	return r
}

// Root owns the card's open state, hover timing and agent registration. It
// renders its Children without an element of its own.
type Root struct {
	// Open makes the card controlled; OnOpenChange then stores changes,
	// whose Reason is ReasonHover, ReasonFocus, ReasonFocusOut,
	// ReasonTriggerPress, ReasonEscapeKey, ReasonOutsidePress or ReasonImperative.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Label names the card for agents.
	Label     string
	LabelFunc func() string
	// OpenDelay is the hover before the card opens and CloseDelay the time
	// after leaving before it closes, as behavior.HoverIntentOptions'.
	OpenDelay  time.Duration
	CloseDelay time.Duration
	// OnOpenChangeComplete runs once the card has opened or closed and
	// its Content's transition has ended.
	OnOpenChangeComplete func(open bool)
	// Disabled keeps the card closed while it returns true.
	Disabled              func() bool
	NoCloseOnEscape       bool
	NoCloseOnOutsidePress bool
	// OnPayloadChange runs before a Trigger or the Controller changes the
	// payload; Details.Cancel keeps the current one.
	OnPayloadChange func(payload any, details *primitive.Details)
	// Controller, when set, opens and closes the card from outside and
	// gives its Payload, which the Content reads to show what the Trigger
	// it opened from points at.
	Controller *Controller
	Children   []core.Node
}

// Controller opens the card from outside with a payload and hears how it
// closed: pass one from NewController in Root.Controller.
type Controller = primitive.OpenController

// Result is how a card opened with Controller.Open closed.
type Result = primitive.OpenResult

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return primitive.NewOpenController() }

// Render implements core.Node.
func (p Root) Render(cx *core.Scope) core.Node {
	r := &root{}
	r.Root = overlay.New(cx, overlay.Options{
		Kind:                  "hovercard",
		Label:                 p.Label,
		LabelFunc:             p.LabelFunc,
		Open:                  p.Open,
		DefaultOpen:           p.DefaultOpen,
		OnOpenChange:          p.OnOpenChange,
		NoCloseOnEscape:       p.NoCloseOnEscape,
		NoCloseOnOutsidePress: p.NoCloseOnOutsidePress,
		OnDismiss:             func(behavior.Reason) { r.hover.Cancel() },
		Transient:             true,
		OnOpenChangeComplete:  p.OnOpenChangeComplete,
		OnPayloadChange:       p.OnPayloadChange,
		Controller:            p.Controller,
	})
	r.hover = behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{
		Open:         r.Open,
		OnOpenChange: r.SetHoverOpen,
		OpenDelay:    p.OpenDelay,
		CloseDelay:   p.CloseDelay,
		Disabled:     p.Disabled,
	})
	rootKey.Provide(cx, r)
	return core.Group(p.Children)
}

// Trigger is the view the card previews and opens from, usually around a
// link or button. Place it before Content.
//
// Several triggers can share one card, each with its own Payload, as the
// user names of a list do: the card opens beside the one the pointer or
// focus came to and moves to the next at once while it is open, and the
// Content reads the payload from Controller.Payload. Root renders no
// element, so it can hold the triggers wherever they lie. The card follows
// the view rendered right before the Content in the Tab order, so Tab
// moves the card along the triggers and into it after the last.
type Trigger struct {
	View core.View
	// Payload is what the card opens with from this trigger; comparable
	// values only.
	Payload any
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx)
	return r.HoverTrigger(cx, r.hover, t.View, overlay.HoverOptions{Payload: t.Payload})
}

// Content is the card, laid in an overlay beside the trigger; below it
// unless Side says otherwise, flipped when there is no room. It stays
// mounted, hidden, while the card is closed, and shown while it closes
// until its transition ends; it is named by Root's Label unless its View
// has a label. It shows the data states popover.Content does.
type Content struct {
	View core.View
	// Side, Align, SideOffset, AlignOffset, CollisionPadding and
	// ArrowPadding are popover.Content's.
	Side                                      behavior.Side
	Align                                     core.Align
	SideOffset, AlignOffset, CollisionPadding core.Points
	ArrowPadding                              core.Points
	// Placement, Offset and Margin are the former Side, SideOffset and
	// CollisionPadding, used while those are zero.
	Placement      core.Placement
	Offset, Margin core.Points
}

func (c Content) placement() overlay.Placement {
	return overlay.Placement{
		Side: c.Side, Align: c.Align, SideOffset: c.SideOffset, AlignOffset: c.AlignOffset,
		CollisionPadding: c.CollisionPadding, ArrowPadding: c.ArrowPadding,
	}.Or(c.Placement, c.Offset, c.Margin)
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := c.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelFunc = r.Component().Label
	}
	p := c.placement()
	p.Wrap = r.hover.BindContent
	p.FollowsTrigger = true
	return r.Anchored(cx, p, v, core.RoleGroup)
}

// Arrow points from the Content at the trigger, as popover.Arrow does.
type Arrow struct{ View core.View }

// Render implements core.Node.
func (a Arrow) Render(cx *core.Scope) core.Node { return use(cx).Arrow(cx, a.View) }

// StateOf returns the state of the card cx renders in, which its parts'
// views read to style themselves. Call it inside the Root.
func StateOf(cx *core.Scope) primitive.PopupState { return use(cx).Root }
