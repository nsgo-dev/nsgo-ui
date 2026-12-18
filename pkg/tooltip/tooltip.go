// Package tooltip is a headless tooltip: a short text shown beside its
// Trigger after the pointer rests on it, at once while keyboard focus is on
// it, and closed as the pointer or focus leaves, on a press of the trigger
// and on Escape. The pointer may cross to the Content, which keeps it open;
// the Content never takes focus.
//
//	tooltip.Group{Children: []core.Node{
//		tooltip.Root{Label: "Bold (⌘B)", Children: []core.Node{
//			tooltip.Trigger{View: core.View{Children: []core.Node{
//				nsgoui.Button{Label: "Bold", Text: "B", OnPress: bold},
//			}}},
//			tooltip.Content{Placement: core.PlaceTop, View: core.View{Children: []core.Node{
//				core.Text{Content: "Bold (⌘B)"},
//			}}},
//		}},
//	}}
//
// Root's Label is the tooltip text: it describes the trigger, which reads it
// as its accessibility description, and agents read it as the "description"
// of the components inside the Trigger. Agents see a "tooltip" component only
// while it is open, with an "open" state and the "setOpen", "open", "close"
// and "toggle" actions.
//
// Tooltips inside a Group show one at a time, and once one has shown the
// next opens without its delay. Inside a dialog or popover, Escape closes the
// tooltip before the layer holding it.
package tooltip

import (
	"time"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

type root struct {
	*overlay.Root
	hover    *behavior.HoverIntent
	label    func() string
	typ      Type
	shortcut string
	hint     func() string
	press    overlay.HoverOptions
}

// Type is what a tooltip's text is to its trigger.
type Type uint8

const (
	// TypeDescription makes the text describe the trigger, which has a
	// name of its own: screen readers read it after the name, and agents
	// as the "description" of the components inside the Trigger.
	TypeDescription Type = iota
	// TypeLabel makes the text the trigger's name, as an icon button's:
	// screen readers read it as the Trigger's label, and agents as the
	// label of the components inside the Trigger that have none.
	TypeLabel
)

var rootKey = core.NewKey[*root]("nsgo-ui/tooltip.root", nil)

func use(cx *core.Scope) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("tooltip: part rendered outside tooltip.Root")
	}
	return r
}

// Root owns the tooltip's open state, hover timing and agent registration.
// It renders its Children without an element of its own.
type Root struct {
	// Open makes the tooltip controlled; OnOpenChange then stores changes,
	// whose Reason is ReasonHover, ReasonFocus, ReasonFocusOut,
	// ReasonTriggerPress, ReasonEscapeKey, ReasonOutsidePress or ReasonImperative.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Label and LabelFunc are the tooltip text; LabelFunc wins when it
	// returns a non-empty string.
	Label     string
	LabelFunc func() string
	// OpenDelay is the hover before the tooltip opens and CloseDelay the
	// time after leaving before it closes, as behavior.HoverIntentOptions'.
	OpenDelay  time.Duration
	CloseDelay time.Duration
	// OnOpenChangeComplete runs once the tooltip has opened or closed and
	// its Content's transition has ended.
	OnOpenChangeComplete func(open bool)
	// Disabled keeps the tooltip closed while it returns true.
	Disabled func() bool
	// Type is TypeDescription by default; TypeLabel makes the text the
	// trigger's name.
	Type Type
	// Shortcut is the trigger's key chord, such as "mod+b", which the
	// Shortcut part shows as the platform writes it and screen readers and
	// agents read with the text. The tooltip does not bind it.
	Shortcut string
	// Toggleable makes a press of the Trigger open and close the tooltip,
	// for ReasonTriggerPress, so a tap opens it on touch screens, where
	// nothing hovers; a press outside or Escape closes it.
	Toggleable bool
	// NoCloseOnPress leaves the tooltip open as its Trigger is pressed.
	NoCloseOnPress bool
	// OnPayloadChange runs before a Trigger or the Controller changes the
	// payload; Details.Cancel keeps the current one.
	OnPayloadChange func(payload any, details *primitive.Details)
	// Controller, when set, opens and closes the tooltip from outside and
	// gives its Payload, which the Content reads to show the text of the
	// Trigger it opened from.
	Controller *Controller
	Children   []core.Node
}

// Controller opens the tooltip from outside with a payload: pass one from
// NewController in Root.Controller.
type Controller = primitive.OpenController

// Result is how a tooltip opened with Controller.Open closed.
type Result = primitive.OpenResult

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return primitive.NewOpenController() }

// Render implements core.Node.
func (p Root) Render(cx *core.Scope) core.Node {
	r := &root{typ: p.Type, shortcut: p.Shortcut,
		press: overlay.HoverOptions{Toggleable: p.Toggleable, NoCloseOnPress: p.NoCloseOnPress}}
	r.label = func() string {
		if p.LabelFunc != nil {
			if l := p.LabelFunc(); l != "" {
				return l
			}
		}
		return p.Label
	}
	r.hint = func() string { return behavior.FormatShortcut(cx, r.shortcut) }
	r.Root = overlay.New(cx, overlay.Options{
		Kind:                 "tooltip",
		LabelFunc:            r.label,
		Open:                 p.Open,
		DefaultOpen:          p.DefaultOpen,
		OnOpenChange:         p.OnOpenChange,
		OnDismiss:            func(behavior.Reason) { r.hover.Cancel() },
		Transient:            true,
		OnOpenChangeComplete: p.OnOpenChangeComplete,
		Visible:              func() bool { return r.Peek() },
		OnPayloadChange:      p.OnPayloadChange,
		Controller:           p.Controller,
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

// Trigger is the view the tooltip describes, or names with TypeLabel, and
// opens from, usually around a button. Place it before Content.
//
// Several triggers can share one tooltip, each with its own Payload, as a
// row of icon buttons does: the tooltip opens beside the one the pointer or
// focus came to and moves to the next at once while it is open, and the
// Content reads the payload from Controller.Payload. Root renders no
// element, so it can hold the triggers wherever they lie.
type Trigger struct {
	View core.View
	// Payload is what the tooltip opens with from this trigger;
	// comparable values only.
	Payload any
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := t.View
	with := func(text func() string, hint string) string {
		switch s := text(); {
		case hint == "":
			return s
		case s == "":
			return hint
		default:
			return s + " (" + hint + ")"
		}
	}
	if r.typ == TypeLabel {
		agent.ProvideLabel(cx, r.label)
		v = primitive.Part{LabelFunc: r.label}.Bind(v)
		if r.shortcut != "" {
			agent.ProvideDescription(cx, r.hint)
			v = primitive.Part{Description: r.hint}.Bind(v)
		}
	} else {
		desc := func() string { return with(r.label, r.hint()) }
		agent.ProvideDescription(cx, desc)
		v = primitive.Part{Description: desc}.Bind(v)
	}
	o := r.press
	o.Payload = t.Payload
	return r.HoverTrigger(cx, r.hover, v, o)
}

// Shortcut shows Root's Shortcut as the platform writes it, "⌘B" on Apple
// platforms and "Ctrl+B" elsewhere, unless its View has children of its
// own; screen readers skip it, as they read the shortcut with the text.
// Render it inside the Content's View.
type Shortcut struct{ View core.View }

// Render implements core.Node.
func (s Shortcut) Render(cx *core.Scope) core.Node {
	r := use(cx)
	v := s.View
	v.NoFocus = true
	if len(v.Children) == 0 && r.shortcut != "" {
		v.Children = []core.Node{core.Text{ContentFunc: r.hint}}
	}
	return primitive.Part{Hidden: func() bool { return true }}.Bind(v)
}

// Content is the tooltip, laid in an overlay beside the trigger; above it
// unless Side says otherwise, flipped when there is no room. It stays
// mounted, hidden, while the tooltip is closed, and shown while it closes
// until its transition ends; it is named by the tooltip text unless its
// View has a label. It shows the data states popover.Content does.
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
		v.LabelFunc = r.label
	}
	v.NoFocus = true
	p := c.placement()
	p.Wrap = r.hover.BindContent
	p.Side = p.Side.Or(behavior.SideTop)
	return r.Anchored(cx, p, v, core.RoleNone)
}

// Arrow points from the Content at the trigger, as popover.Arrow does.
type Arrow struct{ View core.View }

// Render implements core.Node.
func (a Arrow) Render(cx *core.Scope) core.Node { return use(cx).Arrow(cx, a.View) }

// StateOf returns the state of the tooltip cx renders in, which its parts'
// views read to style themselves. Call it inside the Root.
func StateOf(cx *core.Scope) primitive.PopupState { return use(cx).Root }

// Group shows the tooltips and hover cards inside it one at a time: opening
// one closes the other, and while one is open or closed less than WarmFor ago
// the next opens without its delay.
type Group struct {
	// WarmFor is 400ms when 0.
	WarmFor  time.Duration
	Children []core.Node
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	behavior.NewHoverGroup(cx, behavior.HoverGroupOptions{WarmFor: g.WarmFor})
	return core.Group(g.Children)
}
