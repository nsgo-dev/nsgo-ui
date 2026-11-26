package behavior

import "github.com/nsgo-dev/nsgo/core"

// Reason describes why a Popup asked to open or close, or why a component's
// value changed.
type Reason uint8

const (
	ReasonTriggerPress Reason = iota + 1
	ReasonPressOutside
	ReasonBackdropPress
	ReasonCancel
	ReasonSelect
	ReasonHover
	ReasonLongPress
	ReasonContextMenu
	ReasonSwipe
	ReasonFocus
	ReasonInputChange
	ReasonProgrammatic
	// ReasonDrag is a pointer dragging an item or a handle.
	ReasonDrag
	// ReasonKeyboard is a key the component handles itself: moving an item
	// or a handle as a pointer drag would, stepping a number, committing a
	// token.
	ReasonKeyboard
	// ReasonWheel is a mouse wheel turn or touchpad scroll.
	ReasonWheel
	// ReasonPaste is text pasted into an input.
	ReasonPaste
	// ReasonBlur is an input committing its text as it loses focus.
	ReasonBlur
	// ReasonIncrementPress and ReasonDecrementPress are a stepper button's
	// presses and repeats.
	ReasonIncrementPress
	ReasonDecrementPress
	// ReasonTimeout is a close a timer asked for, as a toast's.
	ReasonTimeout
)

func (r Reason) String() string {
	names := [...]string{
		"", "triggerPress", "pressOutside", "backdropPress", "cancel",
		"select", "hover", "longPress", "contextMenu", "swipe",
		"focus", "inputChange", "programmatic", "drag", "keyboard", "wheel",
		"paste", "blur", "incrementPress", "decrementPress", "timeout",
	}
	if int(r) < len(names) {
		return names[r]
	}
	return ""
}

// PopupOptions configures a Popup state controller.
type PopupOptions struct {
	// Open makes the popup controlled when non-nil.
	Open func() bool
	// DefaultOpen sets the initial state when Open is nil.
	DefaultOpen bool
	// OnOpenChange reports each request to open or close with its Reason.
	OnOpenChange func(open bool, reason Reason)
	// OnOpen runs after the commit that mounts the popup content.
	OnOpen func()
	// OnClose runs once the popup content is unmounted.
	OnClose func()
	// OnCancel runs on every dismiss attempt (Escape, outside press, backdrop, swipe).
	OnCancel func()
}

// Popup owns controlled/uncontrolled open state, dismiss cancellation, focus
// return and post-commit open/close lifecycle for custom popups and overlays.
type Popup struct {
	open     func() bool
	own      *core.Signal[bool]
	onChange func(bool, Reason)
	onOpen   func()
	onClose  func()
	onCancel func()
	asked    Reason
}

// NewPopup creates a Popup state controller owned by cx.
func NewPopup(cx *core.Scope, opts PopupOptions) *Popup {
	p := &Popup{
		open:     opts.Open,
		onChange: opts.OnOpenChange,
		onOpen:   opts.OnOpen,
		onClose:  opts.OnClose,
		onCancel: opts.OnCancel,
	}
	if p.open == nil {
		p.own = core.NewSignal(cx, opts.DefaultOpen)
		p.open = p.own.Get
	}
	return p
}

// Open reports whether the popup is currently open. Tracked inside computations.
func (p *Popup) Open() bool { return p.open() }

// Set requests the popup to open or close for reason.
func (p *Popup) Set(open bool, reason Reason) {
	if p.open() == open {
		return
	}
	p.asked = reason
	if p.own != nil {
		p.own.Set(open)
	}
	if p.onChange != nil {
		p.onChange(open, reason)
	}
}

// Toggle asks to flip the popup's open state for reason.
func (p *Popup) Toggle(reason Reason) {
	p.Set(!p.open(), reason)
}

// Cancel reports a dismiss attempt and closes the popup unless keepOpen is true.
func (p *Popup) Cancel(reason Reason, keepOpen bool) {
	if p.onCancel != nil {
		p.onCancel()
	}
	if !keepOpen {
		p.Set(false, reason)
	}
}

// FocusBack returns keyboard focus from panel to trigger as the popup closes,
// unless the close came from ReasonPressOutside.
func (p *Popup) FocusBack(cx *core.Scope, trigger, panel *core.Ref) {
	var was bool
	cx.Effect(func() {
		isOpen := p.open()
		if was && !isOpen {
			if p.asked != ReasonPressOutside && panel != nil && panel.HoldsFocus() && trigger != nil {
				trigger.Focus()
			}
		}
		was, p.asked = isOpen, 0
	})
}

// Lifecycle wires OnOpen (posted after commit) and OnClose to the mounted
// presence signal.
func (p *Popup) Lifecycle(cx *core.Scope, mounted func() bool) {
	if p.onOpen == nil && p.onClose == nil {
		return
	}
	var was, opened bool
	turn := 0
	cx.Effect(func() {
		now := mounted()
		if now == was {
			return
		}
		was = now
		turn++
		if now {
			at := turn
			cx.Post(func() {
				if turn != at {
					return
				}
				opened = true
				if p.onOpen != nil {
					p.onOpen()
				}
			})
			return
		}
		if opened {
			opened = false
			if p.onClose != nil {
				cx.Untrack(p.onClose)
			}
		}
	})
}
