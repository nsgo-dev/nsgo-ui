// Package hovercard is a headless non-modal card of rich content previewing
// what its Trigger points at, such as a profile behind a user name. It opens
// after the pointer rests on the trigger or at once on keyboard focus, stays
// open while the pointer is on the card, and closes after the pointer leaves
// both, on a press of the trigger, on Escape and on a press outside. Opening
// never moves focus into the card.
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

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/overlay"
	"github.com/oneo-me/nsgo-ui/primitive"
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
	// Disabled keeps the card closed while it returns true.
	Disabled              func() bool
	NoCloseOnEscape       bool
	NoCloseOnOutsidePress bool
	Children              []core.Node
}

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
	})
	r.hover = behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{
		Open:         r.Open,
		OnOpenChange: func(open bool, reason behavior.Reason) { _ = r.SetOpen(open, reason) },
		OpenDelay:    p.OpenDelay,
		CloseDelay:   p.CloseDelay,
		Disabled:     p.Disabled,
	})
	rootKey.Provide(cx, r)
	return core.Group(p.Children)
}

// Trigger is the view the card previews and opens from, usually around a
// link or button. Place it before Content.
type Trigger struct{ View core.View }

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx)
	return overlay.Hover(r.hover, r.Anchor(t.View))
}

// Content is the card, laid in an overlay beside the trigger; below it when
// Placement is 0. It stays mounted, hidden, while the card is closed, and is
// named by Root's Label unless its View has a label.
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
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelFunc = r.Component().Label
	}
	return r.Layer(core.Overlay{
		Anchor:        r.TriggerRef(),
		AnchorContent: true,
		Placement:     c.Placement,
		Align:         c.Align,
		Offset:        c.Offset,
		Margin:        c.Margin,
		Children:      []core.Node{r.hover.BindContent(r.Panel(cx, v, core.RoleGroup))},
	})
}
