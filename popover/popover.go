// Package popover is a headless non-modal popup beside its trigger: the
// Trigger toggles the Content, and Escape, a press outside or a Close part
// closes it. Focus returns to the trigger as it closes, except after a press
// outside, which leaves the focus where the press put it.
//
//	popover.Root{Label: "Filters", Children: []core.Node{
//		popover.Trigger{View: core.View{Children: []core.Node{core.Text{Content: "Filters"}}}},
//		popover.Content{Placement: core.PlaceBottom, View: core.View{Children: []core.Node{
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
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/overlay"
	"github.com/oneo-me/nsgo-ui/primitive"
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
	Label                 string
	LabelFunc             func() string
	NoCloseOnEscape       bool
	NoCloseOnOutsidePress bool
	// InitialFocus returns the Ref focused as the popover opens; the panel
	// itself by default.
	InitialFocus func() *core.Ref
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

// Render implements core.Node.
func (p Root) Render(cx *core.Scope) core.Node {
	r := &root{panel: new(core.Ref)}
	initial := p.InitialFocus
	if initial == nil {
		initial = func() *core.Ref { return r.panel }
	}
	r.Root = overlay.New(cx, overlay.Options{
		Kind:                  "popover",
		Label:                 p.Label,
		LabelFunc:             p.LabelFunc,
		Open:                  p.Open,
		DefaultOpen:           p.DefaultOpen,
		OnOpenChange:          p.OnOpenChange,
		NoCloseOnEscape:       p.NoCloseOnEscape,
		NoCloseOnOutsidePress: p.NoCloseOnOutsidePress,
		InitialFocus:          initial,
		Controller:            p.Controller,
		FocusableWhenDisabled: p.FocusableWhenDisabled,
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
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	return use(cx).TriggerWith(cx, t.View, t.Payload)
}

// Content is the popover panel, laid in an overlay beside the trigger. It
// stays mounted, hidden, while the popover is closed.
type Content struct {
	View core.View
	// Placement, Align, Offset and Margin place the overlay against the
	// trigger, as core.Overlay's do.
	Placement      core.Placement
	Align          core.Align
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
	// The content follows the trigger that opened it.
	return core.Dynamic(func(cx *core.Scope) core.Node {
		return r.Layer(core.Overlay{
			Anchor:        r.AnchorRef(),
			AnchorContent: true,
			Placement:     c.Placement,
			Align:         c.Align,
			Offset:        c.Offset,
			Margin:        c.Margin,
			Children:      []core.Node{r.Panel(cx, v, core.RoleDialog)},
		})
	})
}

// Close is a button that closes the popover after its own OnPress, for
// ReasonClosePress.
type Close struct {
	View core.View
	// ReturnValue is passed to Controller.Open's callback as the popover
	// closes.
	ReturnValue any
}

// Render implements core.Node.
func (c Close) Render(cx *core.Scope) core.Node {
	v, _ := use(cx).ClosePart(cx, c.View, behavior.ReasonClosePress, c.ReturnValue, nil)
	return v
}
