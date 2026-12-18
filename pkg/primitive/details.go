package primitive

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// Details describes one requested state change, commit or action: why it
// was requested, who initiated it, and whether a callback canceled it.
type Details struct {
	// Reason is the interaction that requested the change.
	Reason behavior.Reason
	// Source is who initiated the change: a person with a keyboard, mouse,
	// touch, pen or assistive technology, an agent through agent.Bridge.Act,
	// or application code.
	Source   agent.ChangeSource
	canceled bool
	commit   bool
}

// Cancel vetoes the change; the State keeps its current value and nothing is
// published to agent observers. Commits cannot be canceled, and Cancel does
// nothing on their Details.
func (d *Details) Cancel() {
	if !d.commit {
		d.canceled = true
	}
}

// Canceled reports whether Cancel was called.
func (d *Details) Canceled() bool { return d.canceled }

// Cancelable reports whether Cancel can veto what d describes: false for a
// commit (StateOptions.OnCommit), which reports a value already applied.
func (d *Details) Cancelable() bool { return !d.commit }

// IsDismissal reports whether d's reason closes something without the user
// choosing anything in it (behavior.IsDismissal).
func (d *Details) IsDismissal() bool { return behavior.IsDismissal(d.Reason) }

// NewDetails returns the cancelable Details of a change requested on cx for
// reason, defaulting reason to ReasonProgrammatic.
//
// The source is the one active on cx's window (agent.WithSource): the
// device of the press or key whose handler is running, as Part.Bind and
// SourceOf record it, or SourceAgent inside Bridge.Act. ReasonProgrammatic,
// ReasonImperative and ReasonItemRemoved outside an agent action are
// SourceProgrammatic. User input of no recorded device takes the device
// its reason implies (Escape, arrows and typing are keyboard, hover and the
// wheel are the mouse) or the window's last input, and stays
// agent.SourceUser when neither tells.
func NewDetails(cx *core.Scope, reason behavior.Reason) *Details {
	if reason == 0 {
		reason = behavior.ReasonProgrammatic
	}
	return &Details{Reason: reason, Source: sourceFor(cx, reason)}
}

func sourceFor(cx *core.Scope, reason behavior.Reason) agent.ChangeSource {
	src := agent.Source(cx)
	switch {
	case reason == behavior.ReasonProgrammatic || reason == behavior.ReasonImperative || reason == behavior.ReasonItemRemoved:
		if src != agent.SourceAgent {
			src = agent.SourceProgrammatic
		}
	case src == agent.SourceUser:
		src = impliedSource(cx, reason)
	}
	return src
}

// impliedSource is the device a user change for reason most likely came
// from when no handler recorded it.
func impliedSource(cx *core.Scope, reason behavior.Reason) agent.ChangeSource {
	switch reason {
	case behavior.ReasonEscapeKey, behavior.ReasonKeyboard, behavior.ReasonStepKey,
		behavior.ReasonListNavigation, behavior.ReasonInputChange, behavior.ReasonPaste:
		return agent.SourceKeyboard
	case behavior.ReasonHover, behavior.ReasonWheel:
		return agent.SourceMouse
	case behavior.ReasonFocus:
		if IsFocusFromKeyboard(cx) {
			return agent.SourceKeyboard
		}
	case behavior.ReasonTimeout, behavior.ReasonBack, behavior.ReasonReset, behavior.ReasonRestore:
		return agent.SourceUser
	}
	if mouseHeld(cx) {
		return agent.SourceMouse
	}
	switch reason {
	case behavior.ReasonSwipe, behavior.ReasonDrag, behavior.ReasonOutsidePress:
		// A pointer that held no mouse button.
		return agent.SourceTouch
	}
	if w := inputOf(cx); w != nil && w.last != agent.SourceUser {
		return w.last
	}
	return agent.SourceUser
}

// Dispatch calls fn, an action-style callback such as an item's OnSelect, a
// row's OnDelete or a tree's OnMove, with a cancelable Details for reason
// (its Source resolved as NewDetails does) and reports whether fn left it
// uncanceled, so the component goes on with the action's default effect
// (closing a menu, moving a node) only then. A nil fn reports true.
func Dispatch(cx *core.Scope, reason behavior.Reason, fn func(*Details)) bool {
	d := NewDetails(cx, reason)
	if fn != nil {
		fn(d)
	}
	return !d.canceled
}
