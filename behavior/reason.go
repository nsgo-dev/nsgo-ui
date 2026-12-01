package behavior

import "sync"

// Reason describes why a Popup asked to open or close, why a component's
// value changed or why an action ran: the shared vocabulary every component
// reports, plus constants a component registers for its own interactions
// with NewReason.
type Reason uint8

// The shared reasons. Their String names are what agents read in
// agent.Change.Reason.
const (
	// ReasonTriggerPress is a press on the part that opens, closes or
	// toggles something: a popup's trigger, a disclosure's button, a toggle.
	ReasonTriggerPress Reason = iota + 1
	// ReasonOutsidePress is a press outside an open popup.
	ReasonOutsidePress
	// ReasonBackdropPress is a press on a modal's backdrop.
	ReasonBackdropPress
	// ReasonEscapeKey is the Escape key closing a popup or canceling a drag.
	ReasonEscapeKey
	// ReasonSelect is an item chosen without a press of its own, as an
	// option a typeahead or an input's Enter picks.
	ReasonSelect
	// ReasonHover is the pointer resting on or leaving a hover trigger.
	ReasonHover
	// ReasonLongPress is a press held past the long-press delay.
	ReasonLongPress
	// ReasonContextMenu is a secondary click or the context menu key.
	ReasonContextMenu
	// ReasonSwipe is a swipe gesture, as one closing a drawer or a toast.
	ReasonSwipe
	// ReasonFocus is the keyboard focus coming to a part, as to a tooltip's
	// trigger.
	ReasonFocus
	// ReasonInputChange is text typed or deleted in an input.
	ReasonInputChange
	// ReasonProgrammatic is application code: a controlled value, a State
	// set without a reason.
	ReasonProgrammatic
	// ReasonDrag is a pointer dragging an item or a handle.
	ReasonDrag
	// ReasonKeyboard is a key the component handles itself: moving an item
	// or a handle as a pointer drag would, committing a token.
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
	// ReasonItemPress is a press on an item of a collection: a tab, a
	// radio, a menu item, an option, a page button.
	ReasonItemPress
	// ReasonClosePress is a press on a part that closes, removes or
	// dismisses its container: a dialog's Close, a toast's close button, a
	// token's remove button.
	ReasonClosePress
	// ReasonFocusOut is the keyboard focus leaving a part, as it leaves a
	// dragged item or a hover popup.
	ReasonFocusOut
	// ReasonListNavigation is a key moving the selection through a list:
	// an arrow, Home or End selecting the item it reaches.
	ReasonListNavigation
	// ReasonStepKey is a key stepping a value: an arrow, Page Up or Down,
	// Home or End on a spin button.
	ReasonStepKey
	// ReasonBack is the platform's back gesture or button.
	ReasonBack
	// ReasonReset is a form reset putting a value back to its default.
	ReasonReset
	// ReasonRestore is a value restored from saved state.
	ReasonRestore
	// ReasonImperative is a call through a component's API from outside it:
	// a controller, an agent action.
	ReasonImperative
	// ReasonAnchorHidden is a popup closing because the element it is
	// placed against was removed, hidden or scrolled out of the window.
	ReasonAnchorHidden
	// ReasonSubmit is a form submitted: its submit button pressed, Enter in
	// one of its inputs, a controller's or an agent's call; the Source
	// tells them apart.
	ReasonSubmit
	// ReasonMoveKey is a key moving a picked-up item to another place, as
	// the arrows, Home and End do during a keyboard reorder, and the key
	// that drops it there.
	ReasonMoveKey
	// ReasonItemRemoved is a selection moving to another item because the
	// selected one was removed, as a closed tab's.
	ReasonItemRemoved

	reasonShared
)

// Former names of shared reasons.
const (
	// Deprecated: use ReasonOutsidePress.
	ReasonPressOutside = ReasonOutsidePress
	// Deprecated: use ReasonEscapeKey, or ReasonClosePress for a close
	// button.
	ReasonCancel = ReasonEscapeKey
)

var (
	reasonMu    sync.RWMutex
	reasonNames = []string{
		"", "triggerPress", "outsidePress", "backdropPress", "escapeKey",
		"select", "hover", "longPress", "contextMenu", "swipe",
		"focus", "inputChange", "programmatic", "drag", "keyboard", "wheel",
		"paste", "blur", "incrementPress", "decrementPress", "timeout",
		"itemPress", "closePress", "focusOut", "listNavigation", "stepKey",
		"back", "reset", "restore", "imperative", "anchorHidden",
		"submit", "moveKey", "itemRemoved",
	}
)

// NewReason registers a component's own reason named name, such as a token
// input's "delimiter", and returns it; registering a name again returns the
// same Reason. Call it in a package-level var declaration.
func NewReason(name string) Reason {
	reasonMu.Lock()
	defer reasonMu.Unlock()
	for i, n := range reasonNames {
		if i > 0 && n == name {
			return Reason(i)
		}
	}
	if len(reasonNames) > 255 {
		panic("behavior: too many reasons")
	}
	reasonNames = append(reasonNames, name)
	return Reason(len(reasonNames) - 1)
}

func (r Reason) String() string {
	reasonMu.RLock()
	defer reasonMu.RUnlock()
	if int(r) < len(reasonNames) {
		return reasonNames[r]
	}
	return ""
}

// IsDismissal reports whether reason closes something without the user
// choosing anything in it: Escape, a press outside or on the backdrop, the
// focus leaving, a close button, the back gesture, a swipe, a timeout or
// the anchor going away.
func IsDismissal(reason Reason) bool {
	switch reason {
	case ReasonEscapeKey, ReasonOutsidePress, ReasonBackdropPress, ReasonFocusOut,
		ReasonClosePress, ReasonBack, ReasonSwipe, ReasonTimeout, ReasonAnchorHidden:
		return true
	}
	return false
}
