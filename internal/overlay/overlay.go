// Package overlay is the open state, dismissal and agent wiring shared by
// nsgo-ui's overlay components (dialog, alertdialog, drawer, popover, menu,
// tooltip and hovercard, and through internal/popuplist select and
// autocomplete). It
// composes behavior.Popup and behavior.Dismiss with a primitive.State and a
// primitive.Component and binds the parts those components have in common.
//
// An overlay's content stays mounted while it is closed, hidden with
// DisplayNone, so the components inside it stay registered with agents:
// Reveals can open the overlay for them and a menu's items are listed while
// it is closed. A closing overlay stays shown in its "ending-style" motion phase
// until its panel's exit transition ends.
//
// Overlays nest: one rendered inside another's content is its child, which
// closes as its parent does, counts in the parent's NestedOpen and lies
// above it in the layer stack, so Escape closes the topmost only.
package overlay

import (
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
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
	// Modality is the layer's: ModalityModal shields lower layers from
	// outside presses, pauses their shortcuts, keeps focus inside the panel
	// and covers the page with an inert layer unless a Backdrop is mounted;
	// ModalityTrapFocus only keeps the focus inside. ModalityDefault is
	// ModalityNone.
	Modality behavior.Modality
	// ModalWhen, when set, makes a ModalityModal overlay modal only while it
	// returns true, as a drawer resting below its ModalAbove snap point
	// leaves the page usable: then no inert layer covers the page, the
	// Backdrop hides and the focus is free.
	ModalWhen func() bool
	// NoCloseOnEscape, NoCloseOnOutsidePress and NoCloseOnBackdropPress
	// refuse those dismissals; a press on the inert layer is a backdrop
	// press.
	NoCloseOnEscape        bool
	NoCloseOnOutsidePress  bool
	NoCloseOnBackdropPress bool
	// Dismissible, when it returns false, refuses every dismissal: Escape,
	// back, outside and backdrop presses and swipes. Close parts, triggers,
	// controllers and agents still close the overlay.
	Dismissible func() bool
	// OnDismissAttempt runs for each dismissal refused.
	OnDismissAttempt func(reason behavior.Reason)
	// InitialFocus returns the Ref focused as the overlay opens; nil
	// focuses nothing, and so does a nil Ref it returns. Opened by touch,
	// the overlay focuses its panel instead, so no software keyboard comes
	// up, unless NoTouchPanelFocus.
	InitialFocus      func() *core.Ref
	NoTouchPanelFocus bool
	// FinalFocus, when set, returns the Ref focused as the overlay closes
	// in place of the trigger; a nil Ref leaves the focus where it is.
	FinalFocus func() *core.Ref
	// OnOpenChangeComplete runs once the overlay has opened or closed and
	// its panel's transition has ended.
	OnOpenChangeComplete func(open bool)
	// OnPayloadChange runs before a trigger or the controller changes the
	// payload; Details.Cancel keeps the current one.
	OnPayloadChange func(payload any, details *primitive.Details)
	// Transient leaves the overlay out of its parent's NestedOpen, as a
	// tooltip; it still closes with its parent.
	Transient bool
	// Confirm requires human approval for agent actions when non-empty.
	Confirm string
	// OnDismiss runs after Escape or a press outside closed the overlay.
	OnDismiss func(reason behavior.Reason)
	// Visible overrides the agent visibility of the component, which is by
	// default open or with its trigger mounted.
	Visible func() bool
	// Controller, when set, opens and closes the overlay from outside.
	Controller *primitive.OpenController
	// FocusableWhenDisabled keeps a disabled trigger a Tab stop.
	FocusableWhenDisabled bool
	// Component, when set, is the agent component the overlay is part of,
	// such as a select's whose list it shows: the overlay registers no
	// component of its own and adds no state, actions or reveals to it,
	// which the owner exposes as it sees fit. Kind, Label, Visible and
	// Confirm are then unused.
	Component *primitive.Component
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
	// payload is what the overlay was opened with; triggers is how many
	// Trigger parts are mounted, the first taking the trigger Ref.
	payload  *core.Signal[any]
	anchor   *core.Signal[*core.Ref]
	triggers int
	// waiting are the Open callbacks run as the overlay next closes, with
	// the value a Close part or call returns.
	waiting  []func(primitive.OpenResult)
	returned any
	fwd      bool
	// session counts the times the overlay opened, so a Close action that
	// finishes after the overlay closed and opened again leaves it open;
	// actions are the mounted Close parts' actions.
	session int
	actions []*primitive.Action

	o        Options
	modality behavior.Modality
	// parent is the overlay this one is nested in; children the ones
	// nested in it, nested how many of them are open and counted whether
	// this one counts in its parent's.
	parent   *Root
	children []*Root
	nested   *core.Signal[int]
	counted  bool
	// presence follows the open state with the motion phases.
	presence *behavior.Presence
	// reason is the one the overlay last asked to open or close for.
	reason behavior.Reason
	// touch is set while the overlay was opened by touch.
	touch bool
	// panelRef is the mounted panel's, arrow the Arrow part's.
	panelRef *core.Ref
	arrow    *core.Ref
	pos      *core.Signal[behavior.Position]
	sheet    *core.Signal[bool]
	// anchored is set once anchored content mounts, which closes for
	// ReasonAnchorHidden as its anchor goes away.
	anchored  bool
	backdrops *core.Signal[int]
	// preview shows the closed content, as a drawer dragged in from the
	// edge of the window before it opens.
	preview *core.Signal[bool]
	// next is the hover trigger the pointer or focus came to last, which
	// the overlay opens from as its hover delay ends.
	next *hoverTrigger
	// hovers are the mounted hover triggers.
	hovers []*hoverTrigger
	// hoverBy is the hover intent of the trigger whose hover opened the
	// overlay, nil while something else opened it.
	hoverBy *behavior.HoverIntent
	// noReturn suppresses returnFocus for the next close, used when a
	// menubar switches directly to another menu.
	noReturn bool
}

var parentKey = core.NewKey[*Root]("nsgo-ui/overlay.parent", nil)

// stay is the focus target that leaves the focus where it is: it is never
// mounted, so focusing it does nothing.
var stay = new(core.Ref)

// New creates a Root owned by cx and registers its agent component.
func New(cx *core.Scope, o Options) *Root {
	r := &Root{cx: cx, trigger: new(core.Ref), title: new(core.Ref), desc: new(core.Ref),
		payload: core.NewSignalFunc[any](cx, nil, func(a, b any) bool { return false }), fwd: o.FocusableWhenDisabled,
		o: o, modality: o.Modality.Or(behavior.ModalityNone), parent: parentKey.Use(cx),
		nested: core.NewSignal(cx, 0),
		pos:    core.NewSignal(cx, behavior.Position{}), sheet: core.NewSignal(cx, false), backdrops: core.NewSignal(cx, 0),
		preview: core.NewSignal(cx, false)}
	parentKey.Provide(cx, r)
	if p := r.parent; p != nil {
		p.children = append(p.children, r)
		cx.Cleanup(func() { p.children = slices.DeleteFunc(p.children, func(c *Root) bool { return c == r }) })
	}
	r.mounted = r.trigger
	r.anchor = core.NewSignal(cx, r.trigger)
	r.state = primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    o.Open,
		Default:  o.DefaultOpen,
		OnChange: o.OnOpenChange,
		OnCommit: func(open bool, d *primitive.Details) {
			if !open || d.Reason != behavior.ReasonHover {
				r.hoverBy = nil
			}
			if !open {
				r.finish(d.Reason)
				return
			}
			r.touch = d.Source == agent.SourceTouch && pressed(d.Reason)
			r.session++
			for _, a := range r.actions {
				a.Clear()
			}
		},
	})
	o.Controller.Attach(cx, primitive.OpenAPI(api{r}))
	r.popup = behavior.NewPopup(cx, behavior.PopupOptions{
		Open: r.state.Get,
		OnOpenChange: func(open bool, reason behavior.Reason) {
			if open {
				r.fromTrigger = reason == behavior.ReasonTriggerPress
			}
			r.reason = reason
			r.state.Set(open, reason)
		},
	})
	r.dismiss = behavior.NewDismiss(cx, behavior.DismissOptions{
		Popup:           r.popup,
		Modal:           r.modality == behavior.ModalityModal,
		ContainFocus:    r.modality == behavior.ModalityTrapFocus,
		NoCloseOnEscape: o.NoCloseOnEscape,
		Allow: func(reason behavior.Reason) bool {
			switch reason {
			case behavior.ReasonOutsidePress:
				return !o.NoCloseOnOutsidePress
			case behavior.ReasonBackdropPress:
				return !o.NoCloseOnBackdropPress
			}
			return true
		},
		Dismissible:      o.Dismissible,
		OnDismissAttempt: o.OnDismissAttempt,
		InitialFocus:     r.initialFocus,
		ReturnFocus:      r.returnFocus,
		OnDismiss:        o.OnDismiss,
	})
	// A sheet is modal whatever the overlay's modality.
	cx.Effect(func() {
		modal := r.modal()
		r.dismiss.SetModal(modal, modal || r.modality == behavior.ModalityTrapFocus)
	})
	r.motion(cx)
	cx.Effect(func() {
		if r.state.Get() {
			cx.Untrack(func() {
				if !r.fromTrigger {
					r.prev = core.FocusedRef(cx)
				}
			})
		}
	})
	if o.Component != nil {
		r.comp = o.Component
		return r
	}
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
	r.comp.SetState(func() map[string]any {
		st := map[string]any{}
		for _, a := range r.actions {
			if a.Pending() {
				st["pending"] = true
			}
			if err := a.Error(); err != nil {
				st["error"] = err.Error()
			}
		}
		return st
	})
	setOpen := func(open bool) (any, error) { return nil, r.SetOpen(open, behavior.ReasonImperative) }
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
			r.popup.Set(true, behavior.ReasonImperative)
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

// State returns the overlay's open state, which an owning Component may
// expose to agents.
func (r *Root) State() *primitive.State[bool] { return r.state }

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

// api is the primitive.OpenAPI a Root attaches to its controller.
type api struct{ r *Root }

func (a api) IsOpen() bool { return a.r.state.Get() }
func (a api) Payload() any { return a.r.Payload() }
func (a api) Open(payload any, done func(primitive.OpenResult)) error {
	return a.r.OpenWith(payload, done)
}
func (a api) Close(value any) error { return a.r.CloseWith(value, behavior.ReasonImperative) }

// Payload returns the payload the overlay was last opened with, tracked
// inside reactive computations.
func (r *Root) Payload() any { return r.payload.Get() }

// OpenWith opens the overlay with payload for ReasonImperative, calling done
// once as it next closes.
func (r *Root) OpenWith(payload any, done func(primitive.OpenResult)) error {
	if !r.setPayload(payload, behavior.ReasonImperative) {
		return primitive.ErrCanceled
	}
	if !r.state.Peek() {
		if err := r.SetOpen(true, behavior.ReasonImperative); err != nil {
			return err
		}
	}
	if done != nil {
		r.waiting = append(r.waiting, done)
	}
	return nil
}

// CloseWith closes the overlay for reason, returning value to the Open
// callbacks. Closing a closed overlay does nothing.
func (r *Root) CloseWith(value any, reason behavior.Reason) error {
	if !r.state.Peek() {
		return nil
	}
	r.returned = value
	err := r.SetOpen(false, reason)
	if err != nil {
		r.returned = nil
	}
	return err
}

// CloseNoFocus closes the overlay for reason without returning focus to its
// trigger, as a menubar does when switching directly to another menu.
func (r *Root) CloseNoFocus(reason behavior.Reason) error {
	if !r.state.Peek() {
		return nil
	}
	r.noReturn = true
	err := r.SetOpen(false, reason)
	if err != nil {
		r.noReturn = false
	}
	return err
}

// ReturnToTrigger ensures closing the open overlay returns focus to its
// trigger rather than whatever held focus before it opened.
func (r *Root) ReturnToTrigger() {
	r.fromTrigger = true
	r.prev = nil
}

// finish runs the Open callbacks as the overlay closes for reason.
func (r *Root) finish(reason behavior.Reason) {
	waiting, value := r.waiting, r.returned
	r.waiting, r.returned = nil, nil
	for _, done := range waiting {
		done(primitive.OpenResult{Reason: reason, ReturnValue: value})
	}
}

// TriggerRef returns the Ref of the mounted trigger, the one that last
// opened the overlay when several share it.
func (r *Root) TriggerRef() *core.Ref { return r.mounted }

// AnchorRef returns TriggerRef, tracked inside reactive computations, for
// content placed against the trigger that opened it.
func (r *Root) AnchorRef() *core.Ref { return r.anchor.Get() }

func (r *Root) setMounted(ref *core.Ref) {
	r.mounted = ref
	r.anchor.Set(ref)
}

// TitleRef returns the Ref the Title part binds by default.
func (r *Root) TitleRef() *core.Ref { return r.title }

// DescriptionRef returns the Ref the Description part binds by default.
func (r *Root) DescriptionRef() *core.Ref { return r.desc }

// returnFocus is where focus returns as the overlay closes: the trigger, or
// the element focused before when something else, such as a shortcut or an
// agent, opened it.
func (r *Root) returnFocus() *core.Ref {
	if r.noReturn {
		r.noReturn = false
		return stay
	}
	target := r.mounted
	if !r.fromTrigger && r.prev != nil {
		target = r.prev
	}
	r.fromTrigger, r.prev = false, nil
	if r.o.FinalFocus != nil {
		if ref := r.o.FinalFocus(); ref != nil {
			return ref
		}
		return stay
	}
	return target
}

// initialFocus is what the overlay focuses as it opens: InitialFocus's
// target, or the panel when a touch opened it so no software keyboard
// comes up for an input; nothing when a hover opened it.
func (r *Root) initialFocus() *core.Ref {
	if r.o.InitialFocus == nil || r.hoverBy != nil {
		return nil
	}
	target := r.o.InitialFocus()
	if target != nil && r.touch && !r.o.NoTouchPanelFocus && r.panelRef != nil {
		return r.panelRef
	}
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
func (r *Root) Trigger(cx *core.Scope, v core.View) core.View {
	return r.TriggerWith(cx, v, nil)
}

// TriggerWith binds v as a button that opens the overlay with payload.
// Several triggers can share one overlay: pressing one while the overlay is
// open with another's payload switches to its payload and keeps it open,
// pressing it again closes it, and focus returns to the trigger that opened
// it. A nil payload of a single trigger leaves the payload as it is.
func (r *Root) TriggerWith(cx *core.Scope, v core.View, payload any) core.View {
	return r.TriggerPart(cx, v, TriggerOptions{Payload: payload})
}

// TriggerOptions configures a trigger part.
type TriggerOptions struct {
	// Payload is what the trigger opens the overlay with.
	Payload any
	// Shortcut is a key chord, such as "mod+k", that toggles the overlay
	// as pressing the trigger does, for ReasonKeyboard.
	Shortcut string
	// OpenOnHover opens the overlay for ReasonHover after the pointer
	// rests Delay on the trigger, without moving the focus, and closes it
	// CloseDelay after the pointer leaves both the trigger and the
	// content. Pressing the trigger then keeps it open until it closes
	// otherwise. Delay and CloseDelay are behavior.HoverIntentOptions'
	// OpenDelay and CloseDelay.
	OpenOnHover       bool
	Delay, CloseDelay time.Duration
}

// TriggerPart binds v as a button that opens the overlay with
// opts.Payload, as TriggerWith does, and toggles it on opts.Shortcut. It
// shows the "popup-open" data state while the overlay is open with its
// payload.
func (r *Root) TriggerPart(cx *core.Scope, v core.View, opts TriggerOptions) core.View {
	payload := opts.Payload
	ref := new(core.Ref)
	if r.triggers == 0 {
		ref = r.trigger
	}
	r.triggers++
	opened := func() bool { return r.state.Get() && (payload == nil || same(r.payload.Get(), payload)) }
	var mine *core.Ref
	var hover *behavior.HoverIntent
	activate := func(reason behavior.Reason) {
		if hover != nil && r.hoverBy == hover && r.state.Peek() {
			// A press keeps the overlay its hover opened.
			r.hoverBy = nil
			hover.Set(false, reason)
			return
		}
		if payload != nil && r.state.Peek() && !same(core.Untracked(cx, r.payload.Get), payload) {
			if r.setPayload(payload, reason) {
				r.setMounted(mine)
			}
			return
		}
		if payload != nil && !r.setPayload(payload, reason) {
			return
		}
		r.setMounted(mine)
		r.popup.Toggle(reason)
	}
	v = primitive.Part{
		Ref:                   ref,
		Role:                  core.RoleButton,
		Expanded:              opened,
		ShowsExpanded:         true,
		OnPress:               func(core.PressEvent) { activate(behavior.ReasonTriggerPress) },
		FocusableWhenDisabled: r.fwd,
		PartStates: func() core.PartStates {
			if opened() {
				return core.PartStates{Data: []string{primitive.DataPopupOpen}}
			}
			return core.PartStates{}
		},
	}.Bind(v)
	mine = v.Ref
	if r.triggers == 1 {
		cx.Untrack(func() { r.setMounted(v.Ref) })
	}
	if opts.OpenOnHover {
		hover = r.hoverOpen(cx, mine, payload, opts)
		v.OnMouseEnter = primitive.Chain(v.OnMouseEnter, func(core.MouseEvent) { hover.Enter() })
		v.OnMouseLeave = primitive.Chain(v.OnMouseLeave, func(core.MouseEvent) { hover.Leave() })
	}
	if opts.Shortcut != "" {
		disabled := v.Disabled
		behavior.NewShortcut(cx, behavior.ShortcutOptions{
			Key:       opts.Shortcut,
			Enabled:   func() bool { return disabled == nil || !disabled() },
			OnTrigger: primitive.KeyHandler(cx, func() { activate(behavior.ReasonKeyboard) }),
		})
	}
	cx.Cleanup(func() {
		r.triggers--
		if r.anchored && r.mounted == mine {
			r.anchorGone(func() bool { return r.mounted == mine })
		}
	})
	return primitive.TrackInput(cx, r.dismiss.BindTrigger(v))
}

// hoverOpen returns the hover intent of a trigger that opens the overlay
// on hover, from ref with payload. It sees the overlay open only while its
// hover opened it, so a press or a key keeps the overlay open as the
// pointer leaves.
func (r *Root) hoverOpen(cx *core.Scope, ref *core.Ref, payload any, opts TriggerOptions) *behavior.HoverIntent {
	var h *behavior.HoverIntent
	h = behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{
		Open:       func() bool { return r.state.Get() && r.hoverBy == h },
		OpenDelay:  opts.Delay,
		CloseDelay: opts.CloseDelay,
		NoFocus:    true,
		OnOpenChange: func(open bool, reason behavior.Reason) {
			if !open {
				if r.hoverBy == h {
					_ = r.SetOpen(false, reason)
				}
				return
			}
			if r.state.Peek() && r.hoverBy == nil {
				// Opened otherwise: it stays as it is.
				return
			}
			if payload != nil && !r.setPayload(payload, reason) {
				return
			}
			r.setMounted(ref)
			r.hoverBy = h
			if !r.state.Peek() && r.SetOpen(true, reason) != nil {
				r.hoverBy = nil
			}
		},
	})
	cx.Cleanup(func() {
		if r.hoverBy == h {
			r.hoverBy = nil
		}
	})
	return h
}

// HoverContent binds v, the panel of an overlay its triggers may open on
// hover, so the pointer resting on it keeps the overlay open.
func (r *Root) HoverContent(v core.View) core.View {
	v.OnMouseEnter = primitive.Chain(v.OnMouseEnter, func(core.MouseEvent) {
		if r.hoverBy != nil {
			r.hoverBy.EnterContent()
		}
	})
	v.OnMouseLeave = primitive.Chain(v.OnMouseLeave, func(core.MouseEvent) {
		if r.hoverBy != nil {
			r.hoverBy.LeaveContent()
		}
	})
	return v
}

// setPayload sets the payload for reason, first asking OnPayloadChange
// when it changes; it reports false when that canceled it.
func (r *Root) setPayload(payload any, reason behavior.Reason) bool {
	if r.o.OnPayloadChange != nil && !same(core.Untracked(r.cx, r.payload.Get), payload) {
		if !primitive.Dispatch(r.cx, reason, func(d *primitive.Details) { r.o.OnPayloadChange(payload, d) }) {
			return false
		}
	}
	r.payload.Set(payload)
	return true
}

// anchorGone closes the overlay for ReasonAnchorHidden after the current
// change, if it is still open and gone still holds.
func (r *Root) anchorGone(gone func() bool) {
	if r.cx.Disposed() || !r.state.Peek() {
		return
	}
	r.cx.Post(func() {
		if !r.cx.Disposed() && r.state.Peek() && gone() {
			_ = r.SetOpen(false, behavior.ReasonAnchorHidden)
		}
	})
}

// Anchor binds v as the element the overlay is placed against and focus
// returns to, without the trigger's button semantics: a hover popup's
// trigger.
func (r *Root) Anchor(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = r.trigger
	}
	r.mounted = v.Ref
	r.anchor.Set(v.Ref)
	return r.dismiss.BindTrigger(v)
}

// hoverTrigger is a hover trigger part and its payload.
type hoverTrigger struct {
	ref     *core.Ref
	payload any
}

// HoverOptions configures a hover trigger part.
type HoverOptions struct {
	// Payload is what the trigger opens the overlay with; nil leaves the
	// payload as it is.
	Payload any
	// NoCloseOnPress leaves the overlay open as the trigger is pressed.
	NoCloseOnPress bool
	// Toggleable makes a press of the trigger open and close the overlay,
	// for ReasonTriggerPress, so a tap opens it where nothing hovers.
	Toggleable bool
}

// HoverTrigger binds v as one of the overlay's hover triggers wired to h,
// the element the overlay is placed against and the focus returns to.
// Several triggers can share one overlay, each with its own payload: the
// overlay opens from the one the pointer or focus came to, and moves to
// another at once while it is open. Pass SetHoverOpen as h's OnOpenChange.
func (r *Root) HoverTrigger(cx *core.Scope, h *behavior.HoverIntent, v core.View, o HoverOptions) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
		if r.triggers == 0 {
			v.Ref = r.trigger
		}
	}
	r.triggers++
	t := &hoverTrigger{ref: v.Ref, payload: o.Payload}
	r.hovers = append(r.hovers, t)
	if r.triggers == 1 {
		cx.Untrack(func() { r.setMounted(t.ref) })
	}
	cx.Cleanup(func() {
		r.hovers = slices.DeleteFunc(r.hovers, func(h *hoverTrigger) bool { return h == t })
		r.triggers--
		if r.next == t {
			r.next = nil
		}
		if r.anchored && r.mounted == t.ref {
			r.anchorGone(func() bool { return r.mounted == t.ref })
		}
	})
	// here makes t the trigger the overlay opens from, moving an open
	// overlay to it; false when OnPayloadChange refused its payload.
	here := func(reason behavior.Reason) bool {
		r.next = t
		if !r.state.Peek() || r.mounted == t.ref && (t.payload == nil || same(core.Untracked(cx, r.payload.Get), t.payload)) {
			return true
		}
		return r.moveTo(t, reason)
	}
	v.OnMouseEnter = primitive.Chain(v.OnMouseEnter, func(core.MouseEvent) {
		if here(behavior.ReasonHover) {
			h.Enter()
		}
	})
	v.OnMouseLeave = primitive.Chain(v.OnMouseLeave, func(core.MouseEvent) { h.Leave() })
	v.OnFocusIn = primitive.Chain0(v.OnFocusIn, func() {
		if here(behavior.ReasonFocus) {
			h.Focus()
		}
	})
	v.OnFocusOut = primitive.Chain0(v.OnFocusOut, func() {
		// The focus moving on to another trigger keeps the overlay open.
		if !slices.ContainsFunc(r.hovers, func(o *hoverTrigger) bool { return o != t && o.ref.HoldsFocus() }) {
			h.Blur()
		}
	})
	switch {
	case o.Toggleable:
		v.OnPress = primitive.Chain(v.OnPress, func(core.PressEvent) {
			if r.state.Peek() && r.mounted == t.ref {
				h.Set(false, behavior.ReasonTriggerPress)
				return
			}
			if here(behavior.ReasonTriggerPress) {
				h.Set(true, behavior.ReasonTriggerPress)
			}
		})
	case !o.NoCloseOnPress:
		v.OnMouseDown = primitive.Chain(v.OnMouseDown, func(core.MouseButtonEvent) { h.Press() })
		v.OnPressDown = primitive.Chain(v.OnPressDown, func(core.PressEvent) { h.Press() })
	}
	return primitive.TrackInput(cx, r.dismiss.BindTrigger(v))
}

// moveTo makes t's payload the overlay's and places it against t,
// reporting false when OnPayloadChange refused the payload.
func (r *Root) moveTo(t *hoverTrigger, reason behavior.Reason) bool {
	if t.payload != nil && !r.setPayload(t.payload, reason) {
		return false
	}
	r.setMounted(t.ref)
	return true
}

// SetHoverOpen opens or closes the overlay for reason as a HoverIntent
// asks, opening it from the hover trigger the pointer or focus came to
// last.
func (r *Root) SetHoverOpen(open bool, reason behavior.Reason) {
	if open && r.next != nil && !r.moveTo(r.next, reason) {
		return
	}
	_ = r.SetOpen(open, reason)
}

// Panel binds v as the overlay's content panel with role: it is labelled by
// the Title part, hidden while closed and, for modal overlays, keeps focus.
// The agent components inside cx's subtree become the overlay's content.
//
// The panel shows the overlay's states as data states: "open" or
// "closed", "starting-style" and "ending-style" in those motion phases,
// "side" and "align" (side=top, align=start) once anchored content is
// placed, "nested" inside another open overlay, "nested-open" with one
// open inside it and "presentation=sheet" when presented as a sheet; the
// views inside it read primitive.Var's "anchor-width", "anchor-height",
// "available-width", "available-height", "transform-origin-x",
// "transform-origin-y" and "nested-open". Its
// OnTransitionEnd ends the motion phases.
func (r *Root) Panel(cx *core.Scope, v core.View, role core.Role) core.View {
	r.comp.Region(cx, content, r.state.Get)
	primitive.ProvideVars(cx, r.vars())
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	r.panelRef = ref
	cx.Cleanup(func() {
		if r.panelRef == ref {
			r.panelRef = nil
		}
	})
	v = r.presence.Bind(cx, v)
	v = primitive.Part{
		Role:       role,
		LabelledBy: []*core.Ref{r.title},
		Hidden:     func() bool { return !r.state.Get() },
		PartStates: r.panelStates,
	}.Bind(v)
	return r.dismiss.BindPanel(cx, v)
}

// vars are the panel's styling variables: where anchored content went
// (anchor-width, anchor-height, available-width, available-height,
// transform-origin-x and transform-origin-y, in points) and how many
// overlays are open inside it (nested-open).
func (r *Root) vars() primitive.Vars {
	pos := func(fn func(behavior.Position) core.Points) func() float64 {
		return func() float64 { return float64(fn(r.pos.Get())) }
	}
	return primitive.Vars{
		"anchor-width":       pos(func(p behavior.Position) core.Points { return p.AnchorWidth }),
		"anchor-height":      pos(func(p behavior.Position) core.Points { return p.AnchorHeight }),
		"available-width":    pos(func(p behavior.Position) core.Points { return p.AvailableWidth }),
		"available-height":   pos(func(p behavior.Position) core.Points { return p.AvailableHeight }),
		"transform-origin-x": pos(func(p behavior.Position) core.Points { return p.TransformOrigin.X }),
		"transform-origin-y": pos(func(p behavior.Position) core.Points { return p.TransformOrigin.Y }),
		"nested-open":        func() float64 { return float64(r.nested.Get()) },
	}
}

func (r *Root) panelStates() core.PartStates {
	data := []string{primitive.OpenData(r.state.Get())}
	if pos := r.pos.Get(); pos.Placed && !r.sheet.Get() {
		data = append(data, primitive.DataValue(primitive.DataSide, pos.Side.String()), primitive.DataValue(primitive.DataAlign, alignName(pos.Align)))
	}
	if r.Nested() {
		data = append(data, "nested")
	}
	if r.nested.Get() > 0 {
		data = append(data, "nested-open")
	}
	if r.sheet.Get() {
		data = append(data, primitive.DataValue(primitive.DataPresentation, "sheet"))
	}
	return core.PartStates{Data: data}
}

// Layer returns o, the core.Overlay holding the panel, bound to the
// dismissal layer and hidden while closed, after the inert layer that
// covers the page beneath a modal overlay without a Backdrop.
func (r *Root) Layer(o core.Overlay) core.Node {
	if o.Ref == nil {
		o.Ref = new(core.Ref)
	}
	o.StyleFunc = r.hide(o.StyleFunc)
	// The panel, not the overlay around it, which may cover the window,
	// is what counts as inside the layer.
	stack := r.dismiss.Layer().Stack()
	cancel, outside := o.OnCancel, o.OnPressOutside
	o.OnCancel = func() {
		stack.DismissEscape()
		if cancel != nil {
			cancel()
		}
	}
	o.OnPressOutside = func(at core.Point) {
		stack.DismissOutside(at)
		if outside != nil {
			outside(at)
		}
	}
	if r.modality != behavior.ModalityModal && !r.sheet.GetUntracked() {
		return o
	}
	return core.Group{r.inert(), o}
}

// inert is the layer covering the page beneath a modal overlay that has no
// Backdrop part: it takes the presses, wheel turns and touches meant for
// the page, a press asking to close with ReasonBackdropPress.
func (r *Root) inert() core.Node {
	v := r.dismiss.BindBackdrop(core.View{Ref: new(core.Ref), Style: Fill, OnPress: func(core.PressEvent) {}})
	r.dismiss.Layer().AddRef(v.Ref)
	return core.Overlay{
		Style: Cover,
		StyleFunc: func() core.Style {
			var s core.Style
			if !r.modal() || !r.presence.Mounted() || r.backdrops.Get() > 0 {
				s.Display = core.DisplayNone
			}
			return s
		},
		Children: []core.Node{primitive.TrackInput(r.cx, v)},
	}
}

// modal reports whether the overlay is modal now: ModalityModal while
// ModalWhen holds, or presented as a sheet. Tracked.
func (r *Root) modal() bool {
	return r.modality == behavior.ModalityModal && r.modalNow() || r.sheet.Get()
}

// modalNow reports whether ModalWhen, when set, holds. Tracked.
func (r *Root) modalNow() bool { return r.o.ModalWhen == nil || r.o.ModalWhen() }

// Modal reports whether the overlay is modal now, tracked.
func (r *Root) Modal() bool { return r.modal() }

// SetPreview shows the closed content while on is true, as a drawer being
// dragged in from the window's edge shows before it opens; the content
// stays hidden from assistive technology and agents until it opens.
func (r *Root) SetPreview(on bool) { r.preview.Set(on) }

// Previewing reports whether SetPreview shows the closed content, tracked.
func (r *Root) Previewing() bool { return r.preview.Get() }

// Backdrop binds v as a modal backdrop covering the host behind the panel:
// it takes presses, which ask to close with ReasonBackdropPress, and is
// hidden while closed. It shows "open" or "closed" and the motion phase's
// data state. Render it before the content so it lies beneath.
func (r *Root) Backdrop(cx *core.Scope, v core.View) core.Node {
	v.Style = Fill.Merge(v.Style)
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	// Presses on it are the backdrop's, not outside the layer.
	r.dismiss.Layer().AddRef(v.Ref)
	cx.Untrack(func() { r.backdrops.Update(func(n int) int { return n + 1 }) })
	cx.Cleanup(func() {
		if !r.cx.Disposed() {
			r.backdrops.Update(func(n int) int { return n - 1 })
		}
	})
	v = primitive.Part{Hidden: func() bool { return !r.state.Get() }, PartStates: func() core.PartStates {
		return core.PartStates{Data: append([]string{primitive.OpenData(r.state.Get())}, r.presence.Data()...)}
	}}.Bind(v)
	return core.Overlay{
		Style: Cover,
		StyleFunc: r.hide(func() core.Style {
			var s core.Style
			if !r.modalNow() {
				s.Display = core.DisplayNone
			}
			return s
		}),
		Children: []core.Node{primitive.TrackInput(r.cx, r.dismiss.BindBackdrop(v))},
	}
}

// ClosePart binds v as a button that closes the overlay for reason, after
// the caller's own OnPress, returning value to the Open callbacks. With act
// the part runs act first and closes only once it succeeds without its
// Details canceled: until then the part is pending and the overlay stays
// open, and a failure leaves both in the error state, which the overlay's
// agent component reports. It also returns the agent action pressing the
// part, which returns act's agent.Pending.
func (r *Root) ClosePart(cx *core.Scope, v core.View, reason behavior.Reason, value any, act *primitive.Action) (core.View, func() (any, error)) {
	press := v.OnPress
	v.OnPress = nil
	if act != nil {
		r.actions = append(r.actions, act)
		cx.Cleanup(func() { r.actions = slices.DeleteFunc(r.actions, func(a *primitive.Action) bool { return a == act }) })
	}
	closeNow := func(session int) func(*primitive.Details, error) {
		return func(d *primitive.Details, err error) {
			if err == nil && !d.Canceled() && r.session == session {
				_ = r.CloseWith(value, reason)
			}
		}
	}
	run := func(ev core.PressEvent) (any, error) {
		if act.Pending() {
			return nil, fmt.Errorf("%s close: %w", r.comp.Kind(), primitive.ErrPending)
		}
		if press != nil {
			press(ev)
		}
		if act == nil {
			return nil, r.CloseWith(value, reason)
		}
		return act.Agent(reason, closeNow(r.session))
	}
	v = act.Bind(primitive.Part{
		Scope: cx,
		Role:  core.RoleButton,
		OnPress: func(ev core.PressEvent) {
			_, _ = run(ev)
		},
	}.Bind(v))
	return v, func() (any, error) { return run(core.PressEvent{}) }
}

// Session counts the times the overlay opened, so work that finishes
// later can tell whether it is still the same opening.
func (r *Root) Session() int { return r.session }

// Track adds act to the actions whose pending and error states the
// overlay's agent component reports, until cx is cleaned up; their errors
// clear as the overlay opens again.
func (r *Root) Track(cx *core.Scope, act *primitive.Action) {
	if act == nil {
		return
	}
	r.actions = append(r.actions, act)
	cx.Cleanup(func() { r.actions = slices.DeleteFunc(r.actions, func(a *primitive.Action) bool { return a == act }) })
}

// Mount makes ref the element the overlay is placed against and the focus
// returns to, as a context menu's area, while no trigger part is mounted;
// it reports whether it did.
func (r *Root) Mount(ref *core.Ref) bool {
	if r.triggers > 0 {
		return false
	}
	r.cx.Untrack(func() { r.setMounted(ref) })
	return true
}

// OpenFrom opens the overlay for reason from ref, which its content is
// then placed against and the focus returns to, with payload unless it is
// nil; an open overlay moves to ref. It returns primitive.ErrCanceled
// when OnPayloadChange or OnOpenChange canceled it.
func (r *Root) OpenFrom(ref *core.Ref, payload any, reason behavior.Reason) error {
	if payload != nil && !r.setPayload(payload, reason) {
		return primitive.ErrCanceled
	}
	r.setMounted(ref)
	if r.state.Peek() {
		return nil
	}
	return r.SetOpen(true, reason)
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
		if !r.presence.Mounted() && !r.preview.Get() {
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

// pressed reports whether reason is a press, which a finger may make.
func pressed(reason behavior.Reason) bool {
	switch reason {
	case behavior.ReasonTriggerPress, behavior.ReasonItemPress, behavior.ReasonLongPress, behavior.ReasonContextMenu:
		return true
	}
	return false
}

// same reports whether two trigger payloads are equal, false for values Go
// cannot compare.
func same(a, b any) bool {
	if a == nil || b == nil {
		return a == b
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	return ta == tb && ta.Comparable() && a == b
}

// Action returns the Action of a part whose action is opts.Run, nil when
// Run is nil.
func Action(cx *core.Scope, opts primitive.ActionOptions) *primitive.Action {
	if opts.Run == nil {
		return nil
	}
	return primitive.NewAction(cx, opts)
}
