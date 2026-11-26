// Package overlay is the open state, dismissal and agent wiring shared by
// nsgo-ui's overlay components (dialog, alertdialog, drawer, popover, menu,
// tooltip and hovercard). It
// composes behavior.Popup and behavior.Dismiss with a primitive.State and a
// primitive.Component and binds the parts those components have in common.
//
// An overlay's content stays mounted while it is closed, hidden with
// DisplayNone, so the components inside it stay registered with agents:
// Reveals can open the overlay for them and a menu's items are listed while
// it is closed.
package overlay

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Options configures a Root.
type Options struct {
	// Kind is the agent component kind, the component package's name.
	Kind      string
	Label     string
	LabelFunc func() string
	// Open, DefaultOpen and OnOpenChange are the Root's open state fields.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Modal makes the layer modal: it shields lower layers from outside
	// presses, pauses their shortcuts and keeps focus inside the panel.
	Modal                 bool
	NoCloseOnEscape       bool
	NoCloseOnOutsidePress bool
	// InitialFocus returns the Ref focused as the overlay opens; nil
	// focuses nothing.
	InitialFocus func() *core.Ref
	// Confirm requires human approval for agent actions when non-empty.
	Confirm string
	// OnDismiss runs after Escape or a press outside closed the overlay.
	OnDismiss func(reason behavior.Reason)
	// Visible overrides the agent visibility of the component, which is by
	// default open or with its trigger mounted.
	Visible func() bool
}

// content is the Region key of an overlay's content.
const content = "content"

// Root is one overlay's state, dismissal layer and agent component.
type Root struct {
	cx      *core.Scope
	comp    *primitive.Component
	state   *primitive.State[bool]
	popup   *behavior.Popup
	dismiss *behavior.Dismiss
	trigger *core.Ref
	panel   *core.Ref
	title   *core.Ref
	desc    *core.Ref
	mounted *core.Ref
	// fromTrigger is set while the overlay was opened by its trigger; prev
	// is the element focused when something else opened it.
	fromTrigger bool
	prev        *core.Ref
}

// New creates a Root owned by cx and registers its agent component.
func New(cx *core.Scope, o Options) *Root {
	r := &Root{cx: cx, trigger: new(core.Ref), title: new(core.Ref), desc: new(core.Ref)}
	r.mounted = r.trigger
	r.state = primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    o.Open,
		Default:  o.DefaultOpen,
		OnChange: o.OnOpenChange,
	})
	r.popup = behavior.NewPopup(cx, behavior.PopupOptions{
		Open: r.state.Get,
		OnOpenChange: func(open bool, reason behavior.Reason) {
			if open {
				r.fromTrigger = reason == behavior.ReasonTriggerPress
			}
			r.state.Set(open, reason)
		},
	})
	r.dismiss = behavior.NewDismiss(cx, behavior.DismissOptions{
		Popup:                 r.popup,
		Modal:                 o.Modal,
		NoCloseOnEscape:       o.NoCloseOnEscape,
		NoCloseOnOutsidePress: o.NoCloseOnOutsidePress,
		InitialFocus:          o.InitialFocus,
		ReturnFocus:           r.returnFocus,
		OnDismiss:             o.OnDismiss,
	})
	cx.Effect(func() {
		if r.state.Get() {
			cx.Untrack(func() {
				if !r.fromTrigger {
					r.prev = core.FocusedRef(cx)
				}
			})
		}
	})
	visible := o.Visible
	if visible == nil {
		visible = r.visible
	}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      o.Kind,
		Label:     o.Label,
		LabelFunc: o.LabelFunc,
		Ref:       r.trigger,
		Visible:   visible,
		Confirm:   o.Confirm,
	})
	primitive.Expose(r.comp, "open", r.state)
	setOpen := func(open bool) (any, error) { return nil, r.SetOpen(open, behavior.ReasonProgrammatic) }
	r.comp.Action("setOpen", func(args []any) (any, error) {
		open, err := primitive.ArgBool(args, "setOpen")
		if err != nil {
			return nil, err
		}
		return setOpen(open)
	})
	r.comp.Action("open", func([]any) (any, error) { return setOpen(true) })
	r.comp.Action("close", func([]any) (any, error) { return setOpen(false) })
	r.comp.Action("toggle", func([]any) (any, error) { return setOpen(!r.state.Peek()) })
	r.comp.OnReveal(func(target string) bool {
		if !r.state.Peek() && r.comp.Contains(content, target) {
			r.popup.Set(true, behavior.ReasonProgrammatic)
		}
		// Containers nested inside this one reveal the target too.
		return false
	})
	return r
}

// Scope returns the scope owning r.
func (r *Root) Scope() *core.Scope { return r.cx }

// Component returns r's agent component.
func (r *Root) Component() *primitive.Component { return r.comp }

// Dismiss returns r's dismissal controller.
func (r *Root) Dismiss() *behavior.Dismiss { return r.dismiss }

// Open reports whether the overlay is open, tracked inside reactive
// computations.
func (r *Root) Open() bool { return r.state.Get() }

// Peek reports whether the overlay is open without tracking it.
func (r *Root) Peek() bool { return r.state.Peek() }

// SetOpen requests open for reason, returning primitive.ErrCanceled when an
// OnOpenChange callback canceled it.
func (r *Root) SetOpen(open bool, reason behavior.Reason) error {
	r.popup.Set(open, reason)
	if r.state.Peek() != open {
		return primitive.ErrCanceled
	}
	return nil
}

// TriggerRef returns the Ref of the mounted trigger.
func (r *Root) TriggerRef() *core.Ref { return r.mounted }

// TitleRef returns the Ref the Title part binds by default.
func (r *Root) TitleRef() *core.Ref { return r.title }

// DescriptionRef returns the Ref the Description part binds by default.
func (r *Root) DescriptionRef() *core.Ref { return r.desc }

// returnFocus is where focus returns as the overlay closes: the trigger, or
// the element focused before when something else, such as a shortcut or an
// agent, opened it.
func (r *Root) returnFocus() *core.Ref {
	target := r.mounted
	if !r.fromTrigger && r.prev != nil {
		target = r.prev
	}
	r.fromTrigger, r.prev = false, nil
	return target
}

func (r *Root) visible() bool {
	if r.state.Peek() {
		return true
	}
	_, ok := r.mounted.Bounds()
	return ok
}

// Trigger binds v as the button that toggles the overlay.
func (r *Root) Trigger(v core.View) core.View {
	v = primitive.Part{
		Ref:           r.trigger,
		Role:          core.RoleButton,
		Expanded:      r.state.Get,
		ShowsExpanded: true,
		OnPress:       func(core.PressEvent) { r.popup.Toggle(behavior.ReasonTriggerPress) },
	}.Bind(v)
	r.mounted = v.Ref
	return r.dismiss.BindTrigger(v)
}

// Anchor binds v as the element the overlay is placed against and focus
// returns to, without the trigger's button semantics: a hover popup's
// trigger.
func (r *Root) Anchor(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = r.trigger
	}
	r.mounted = v.Ref
	return r.dismiss.BindTrigger(v)
}

// Hover wires v to h as a hover trigger: the pointer entering and leaving,
// keyboard focus coming to v or a view inside it and leaving them, and a
// mouse button or a press going down on it report to h, after v's own handlers.
func Hover(h *behavior.HoverIntent, v core.View) core.View {
	v.OnMouseEnter = primitive.Chain(v.OnMouseEnter, func(core.MouseEvent) { h.Enter() })
	v.OnMouseLeave = primitive.Chain(v.OnMouseLeave, func(core.MouseEvent) { h.Leave() })
	v.OnFocusIn = primitive.Chain0(v.OnFocusIn, h.Focus)
	v.OnFocusOut = primitive.Chain0(v.OnFocusOut, h.Blur)
	v.OnMouseDown = primitive.Chain(v.OnMouseDown, func(core.MouseButtonEvent) { h.Press() })
	v.OnPressDown = primitive.Chain(v.OnPressDown, func(core.PressEvent) { h.Press() })
	return v
}

// Panel binds v as the overlay's content panel with role: it is labelled by
// the Title part, hidden while closed and, for modal overlays, keeps focus.
// The agent components inside cx's subtree become the overlay's content.
func (r *Root) Panel(cx *core.Scope, v core.View, role core.Role) core.View {
	r.comp.Region(cx, content, r.state.Get)
	v = primitive.Part{
		Role:       role,
		LabelledBy: []*core.Ref{r.title},
		Hidden:     func() bool { return !r.state.Get() },
	}.Bind(v)
	return r.dismiss.BindPanel(cx, v)
}

// Layer returns o, the core.Overlay holding the panel, bound to the
// dismissal layer and hidden while closed.
func (r *Root) Layer(o core.Overlay) core.Overlay {
	if o.Ref == nil {
		o.Ref = new(core.Ref)
	}
	o.StyleFunc = r.hide(o.StyleFunc)
	return r.dismiss.BindOverlay(o)
}

// Backdrop binds v as a modal backdrop covering the host behind the panel:
// it takes presses, which ask to close with ReasonBackdropPress, and is
// hidden while closed. Render it before the content so it lies beneath.
func (r *Root) Backdrop(v core.View) core.Node {
	v.Style = Fill.Merge(v.Style)
	v = primitive.Part{Hidden: func() bool { return !r.state.Get() }}.Bind(v)
	return core.Overlay{
		Style:     Cover,
		StyleFunc: r.hide(nil),
		Children:  []core.Node{r.dismiss.BindBackdrop(v)},
	}
}

// Close binds v as a button that closes the overlay for reason, after the
// caller's own OnPress.
func (r *Root) Close(v core.View, reason behavior.Reason) core.View {
	press := v.OnPress
	v.OnPress = nil
	return primitive.Part{
		Role: core.RoleButton,
		OnPress: func(ev core.PressEvent) {
			if press != nil {
				press(ev)
			}
			r.popup.Set(false, reason)
		},
	}.Bind(v)
}

// Title binds v as the heading that labels the panel.
func (r *Root) Title(v core.View) core.View {
	return primitive.Part{Ref: r.title, Role: core.RoleHeader}.Bind(v)
}

// Description binds v as the panel's supporting text.
func (r *Root) Description(v core.View) core.View {
	return primitive.Part{Ref: r.desc}.Bind(v)
}

func (r *Root) hide(style func() core.Style) func() core.Style {
	return func() core.Style {
		var s core.Style
		if style != nil {
			s = style()
		}
		if !r.state.Get() {
			s.Display = core.DisplayNone
		}
		return s
	}
}

var (
	// Cover is the style of an overlay covering its host.
	Cover = core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Width: core.Pct(100), Height: core.Pct(100)}
	// Fill is the style of a view filling its parent.
	Fill = core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0)}
)
