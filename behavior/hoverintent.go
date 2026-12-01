package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultHoverOpenDelay  = 600 * time.Millisecond
	defaultHoverCloseDelay = 300 * time.Millisecond
	defaultHoverWarmFor    = 400 * time.Millisecond
)

var hoverGroupKey = core.NewKey[*HoverGroup]("nsgo-ui/behavior.hoverGroup", nil)

// HoverGroupOptions configures a HoverGroup.
type HoverGroupOptions struct {
	// WarmFor is how long after a member closes another opens without its
	// open delay; 0 or less is 400ms.
	WarmFor time.Duration
}

// HoverGroup lets one hover popup of a set (a toolbar's tooltips) be open at
// a time: opening a member closes the open one, and while a member is open or
// closed less than WarmFor ago the next opens at once, skipping its delay.
type HoverGroup struct {
	cx       *core.Scope
	warmFor  time.Duration
	current  *HoverIntent
	closedAt time.Time
}

// NewHoverGroup creates a HoverGroup owned by cx and provides it to cx's
// subtree, where HoverIntents without a Group join it.
func NewHoverGroup(cx *core.Scope, opts HoverGroupOptions) *HoverGroup {
	g := &HoverGroup{cx: cx, warmFor: opts.WarmFor}
	if g.warmFor <= 0 {
		g.warmFor = defaultHoverWarmFor
	}
	hoverGroupKey.Provide(cx, g)
	cx.Cleanup(func() { g.current = nil })
	return g
}

// HoverGroupOf returns the HoverGroup provided to cx's subtree, or nil.
func HoverGroupOf(cx *core.Scope) *HoverGroup { return hoverGroupKey.Use(cx) }

// Open returns the member that is open, or nil.
func (g *HoverGroup) Open() *HoverIntent { return g.current }

// Warm reports whether a member opening now skips its open delay.
func (g *HoverGroup) Warm() bool {
	if g.current != nil {
		return true
	}
	return !g.closedAt.IsZero() && g.cx.Now().Sub(g.closedAt) < g.warmFor
}

func (g *HoverGroup) opened(h *HoverIntent) {
	if g.current != nil && g.current != h {
		g.current.Set(false, ReasonHover)
	}
	g.current = h
}

func (g *HoverGroup) closed(h *HoverIntent) {
	if g.current == h {
		g.current = nil
		g.closedAt = g.cx.Now()
	}
}

// HoverIntentOptions configures a HoverIntent.
type HoverIntentOptions struct {
	// Open makes the open state controlled when non-nil.
	Open func() bool
	// DefaultOpen sets the initial state when Open is nil.
	DefaultOpen bool
	// OnOpenChange reports each request to open or close with its Reason:
	// ReasonHover, ReasonFocus, ReasonTriggerPress, ReasonEscapeKey or
	// ReasonProgrammatic.
	OnOpenChange func(open bool, reason Reason)
	// OpenDelay is the hover before opening; 0 is 600ms and a negative
	// delay opens at once.
	OpenDelay time.Duration
	// CloseDelay is the time after leaving before closing, which lets the
	// pointer cross to the popup; 0 is 300ms and a negative delay closes at
	// once.
	CloseDelay time.Duration
	// NoFocus keeps keyboard focus from opening the popup, which by
	// default opens at once on focus and closes on blur.
	NoFocus bool
	// Disabled keeps the popup from opening while it returns true.
	Disabled func() bool
	// Group joins a HoverGroup; nil joins the group provided by
	// NewHoverGroup, if any.
	Group *HoverGroup
}

// HoverIntent opens a hover popup (tooltip, hover card, submenu preview) after
// the pointer rests on its trigger and closes it after the pointer leaves
// both trigger and popup. Focus opens it at once; pressing the trigger or
// Escape closes it and keeps it closed until the pointer leaves. Pending
// timers stop when the owning scope is cleaned up.
type HoverIntent struct {
	cx         *core.Scope
	open       func() bool
	own        *core.Signal[bool]
	onChange   func(bool, Reason)
	openDelay  time.Duration
	closeDelay time.Duration
	focus      bool
	disabled   func() bool
	group      *HoverGroup

	stop       func() bool
	pending    bool // the pending timer opens rather than closes
	onTrigger  bool
	onContent  bool
	focused    bool
	content    *core.Ref
	suppressed bool
	disposed   bool
}

// NewHoverIntent creates a HoverIntent owned by cx.
func NewHoverIntent(cx *core.Scope, opts HoverIntentOptions) *HoverIntent {
	h := &HoverIntent{
		cx:         cx,
		open:       opts.Open,
		onChange:   opts.OnOpenChange,
		openDelay:  hoverDelay(opts.OpenDelay, defaultHoverOpenDelay),
		closeDelay: hoverDelay(opts.CloseDelay, defaultHoverCloseDelay),
		focus:      !opts.NoFocus,
		disabled:   opts.Disabled,
		group:      opts.Group,
	}
	if h.group == nil {
		h.group = HoverGroupOf(cx)
	}
	if h.disabled == nil {
		h.disabled = func() bool { return false }
	}
	if h.open == nil {
		h.own = core.NewSignal(cx, opts.DefaultOpen)
		h.open = h.own.Get
	}
	if opts.DefaultOpen && opts.Open == nil && h.group != nil {
		h.group.opened(h)
	}
	cx.Effect(func() {
		if h.disabled() && h.open() {
			cx.Untrack(func() { h.Set(false, ReasonProgrammatic) })
		}
	})
	cx.Cleanup(func() {
		h.disposed = true
		h.cancelTimer()
		if h.group != nil && h.group.current == h {
			h.group.current = nil
		}
	})
	return h
}

func hoverDelay(d, def time.Duration) time.Duration {
	switch {
	case d < 0:
		return 0
	case d == 0:
		return def
	}
	return d
}

// Open reports whether the popup is open. Tracked inside reactive computations.
func (h *HoverIntent) Open() bool { return h.open() }

// Pending reports whether an open or close is waiting on its delay.
func (h *HoverIntent) Pending() bool { return h.stop != nil }

func (h *HoverIntent) isOpen() bool { return core.Untracked(h.cx, h.open) }

// Set opens or closes the popup at once for reason, cancelling any pending
// delay, and reports whether the state changed. Opening is refused while
// Disabled (ReasonProgrammatic aside).
func (h *HoverIntent) Set(open bool, reason Reason) bool {
	if reason == 0 {
		reason = ReasonProgrammatic
	}
	h.cancelTimer()
	if h.disposed {
		return false
	}
	if open && reason != ReasonProgrammatic && core.Untracked(h.cx, h.disabled) {
		return false
	}
	if h.isOpen() == open {
		return false
	}
	if h.group != nil {
		if open {
			h.group.opened(h)
		} else {
			h.group.closed(h)
		}
	}
	if h.own != nil {
		h.own.Set(open)
	}
	if h.onChange != nil {
		h.onChange(open, reason)
	}
	return true
}

// Enter reports the pointer entering the trigger: the popup opens after
// OpenDelay, or at once while its group is warm.
func (h *HoverIntent) Enter() {
	h.onTrigger = true
	if h.suppressed {
		return
	}
	h.requestOpen(ReasonHover)
}

// Leave reports the pointer leaving the trigger: the popup closes after
// CloseDelay unless the pointer reaches the popup first.
func (h *HoverIntent) Leave() {
	h.onTrigger = false
	h.suppressed = false
	h.requestClose(ReasonHover)
}

// EnterContent reports the pointer entering the popup, which keeps it open.
func (h *HoverIntent) EnterContent() {
	h.onContent = true
	if h.stop != nil && !h.pending {
		h.cancelTimer()
	}
}

// LeaveContent reports the pointer leaving the popup: it closes after
// CloseDelay unless the pointer goes back to the trigger.
func (h *HoverIntent) LeaveContent() {
	h.onContent = false
	h.requestClose(ReasonHover)
}

// Focus reports keyboard focus reaching the trigger, which opens the popup
// at once unless NoFocus is set.
func (h *HoverIntent) Focus() {
	h.focused = true
	if h.focus && !h.suppressed {
		h.Set(true, ReasonFocus)
	}
}

// Blur reports keyboard focus leaving the trigger, which closes a popup the
// pointer is not on and, the pointer elsewhere, lets hover open it again
// after Escape.
func (h *HoverIntent) Blur() {
	h.focused = false
	if !h.onTrigger {
		h.suppressed = false
	}
	if h.content.HoldsFocus() {
		// Tab moved the focus into the popup, which stays open.
		return
	}
	if h.focus && !h.onTrigger && !h.onContent {
		h.Set(false, ReasonFocusOut)
	}
}

// BlurContent reports keyboard focus leaving the popup: once the focus
// settles, the popup closes unless the focus went back to its trigger or
// the pointer is on either.
func (h *HoverIntent) BlurContent() {
	h.cx.Post(func() {
		if h.disposed || h.focused || h.onTrigger || h.onContent || h.content.HoldsFocus() {
			return
		}
		h.Set(false, ReasonFocusOut)
	})
}

// Press reports the trigger being pressed: the popup closes, a pending open
// is cancelled, and neither hover nor focus reopens it until the pointer
// leaves the trigger.
func (h *HoverIntent) Press() {
	h.suppressed = true
	h.cancelTimer()
	h.Set(false, ReasonTriggerPress)
}

// Cancel closes the popup for Escape, cancelling any pending delay, and keeps
// it closed until the pointer leaves the trigger.
func (h *HoverIntent) Cancel() {
	h.suppressed = h.onTrigger || h.focused || h.content.HoldsFocus()
	h.cancelTimer()
	h.Set(false, ReasonEscapeKey)
}

func (h *HoverIntent) requestOpen(reason Reason) {
	if h.disposed || core.Untracked(h.cx, h.disabled) {
		return
	}
	if h.isOpen() {
		h.cancelTimer()
		return
	}
	if h.stop != nil && h.pending {
		return
	}
	delay := h.openDelay
	if h.group != nil && h.group.Warm() {
		delay = 0
	}
	if delay <= 0 {
		h.Set(true, reason)
		return
	}
	h.schedule(true, delay, reason)
}

func (h *HoverIntent) requestClose(reason Reason) {
	if h.disposed || h.onTrigger || h.onContent {
		return
	}
	if !h.isOpen() {
		h.cancelTimer()
		return
	}
	if h.focus && h.focused {
		return
	}
	if h.closeDelay <= 0 {
		h.Set(false, reason)
		return
	}
	h.schedule(false, h.closeDelay, reason)
}

func (h *HoverIntent) schedule(open bool, d time.Duration, reason Reason) {
	h.cancelTimer()
	h.pending = open
	h.cx.Run(func() {
		h.stop = h.cx.AfterFunc(d, func() {
			if h.disposed || h.stop == nil {
				return
			}
			h.stop = nil
			h.Set(open, reason)
		})
	})
}

func (h *HoverIntent) cancelTimer() {
	if h.stop != nil {
		stop := h.stop
		h.stop = nil
		stop()
	}
}

// BindTrigger wires v as the hover trigger: mouse enter and leave, focus and
// blur, and press down report to the HoverIntent, keeping v's own handlers.
func (h *HoverIntent) BindTrigger(v core.View) core.View {
	prevEnter, prevLeave := v.OnMouseEnter, v.OnMouseLeave
	v.OnMouseEnter = func(ev core.MouseEvent) {
		h.Enter()
		if prevEnter != nil {
			prevEnter(ev)
		}
	}
	v.OnMouseLeave = func(ev core.MouseEvent) {
		h.Leave()
		if prevLeave != nil {
			prevLeave(ev)
		}
	}
	prevFocus, prevBlur := v.OnFocus, v.OnBlur
	v.OnFocus = func() {
		h.Focus()
		if prevFocus != nil {
			prevFocus()
		}
	}
	v.OnBlur = func() {
		h.Blur()
		if prevBlur != nil {
			prevBlur()
		}
	}
	prevDown := v.OnPressDown
	v.OnPressDown = func(ev core.PressEvent) {
		h.Press()
		if prevDown != nil {
			prevDown(ev)
		}
	}
	return v
}

// BindContent wires v as the hover popup, which stays open while the pointer
// is on it or the keyboard focus is inside it, keeping v's own handlers.
func (h *HoverIntent) BindContent(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	h.content = v.Ref
	prevOut := v.OnFocusOut
	v.OnFocusOut = func() {
		// The view's own handlers first, so what they post settles before
		// the popup closes.
		if prevOut != nil {
			prevOut()
		}
		h.BlurContent()
	}
	prevEnter, prevLeave := v.OnMouseEnter, v.OnMouseLeave
	v.OnMouseEnter = func(ev core.MouseEvent) {
		h.EnterContent()
		if prevEnter != nil {
			prevEnter(ev)
		}
	}
	v.OnMouseLeave = func(ev core.MouseEvent) {
		h.LeaveContent()
		if prevLeave != nil {
			prevLeave(ev)
		}
	}
	return v
}

// Keys returns a node that closes the popup on Escape while it is open.
func (h *HoverIntent) Keys() core.Node {
	return core.Show{
		When: h.Open,
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, h.Cancel)
			return nil
		},
	}
}
