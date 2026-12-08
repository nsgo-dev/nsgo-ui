package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// ReasonUndo and ReasonRedo are an UndoStack putting back a state:
// Mod+Z, Mod+Shift+Z (or Control+Y off Apple platforms), an Undo or Redo
// button, or an agent's call.
var (
	ReasonUndo = NewReason("undo")
	ReasonRedo = NewReason("redo")
)

const defaultUndoMax = 100

// UndoOptions configures an UndoStack.
type UndoOptions[T any] struct {
	// Initial is the state before any change.
	Initial T
	// Equal compares two states, so a record that changes nothing is
	// dropped; every record counts when nil.
	Equal func(a, b T) bool
	// Max is how many steps are kept; 100 when zero. The oldest go first.
	Max int
	// MergeWithin merges a record into the previous one of the same group
	// (RecordGroup) made less than this long before it, as typing or
	// steps of one nudge, so one undo takes them all back; zero never
	// merges.
	MergeWithin time.Duration
	// OnRestore puts state back into the component, for ReasonUndo or
	// ReasonRedo. The UndoStack calls it; it must not Record.
	OnRestore func(state T, reason Reason)
	// Message is what screen readers hear after an undo or a redo of the
	// step labeled label; "Undo label" and "Redo label" when nil, or
	// "Undo" and "Redo" for a step without a label.
	Message func(label string, reason Reason) string
	// Disabled blocks Undo, Redo and their keys while it returns true;
	// Record still records.
	Disabled func() bool
}

type undoStep[T any] struct {
	state T
	label string
	group string
	at    time.Time
}

// UndoStack keeps snapshots of one component's state, as a canvas's
// nodes and edges, so its changes can be undone and redone: after each
// change the component commits, Record the new state with a label; Undo
// and Redo hand the snapshot to put back to OnRestore and announce it.
// Recording after an undo drops the steps that could be redone. Keys
// binds Mod+Z and Mod+Shift+Z (and Control+Y off Apple platforms) while
// the component shows; text inputs keep their own undo.
type UndoStack[T any] struct {
	cx      *core.Scope
	opts    UndoOptions[T]
	present *core.Signal[undoStep[T]]
	past    *core.Signal[[]undoStep[T]]
	future  *core.Signal[[]undoStep[T]]
}

// NewUndoStack creates an UndoStack owned by cx.
func NewUndoStack[T any](cx *core.Scope, opts UndoOptions[T]) *UndoStack[T] {
	if opts.Max <= 0 {
		opts.Max = defaultUndoMax
	}
	never := func(a, b []undoStep[T]) bool { return false }
	return &UndoStack[T]{
		cx:      cx,
		opts:    opts,
		present: core.NewSignalFunc(cx, undoStep[T]{state: opts.Initial}, func(a, b undoStep[T]) bool { return false }),
		past:    core.NewSignalFunc(cx, []undoStep[T](nil), never),
		future:  core.NewSignalFunc(cx, []undoStep[T](nil), never),
	}
}

// Present returns the state the stack holds as current: the last one
// recorded, undone to or redone to. Tracked.
func (u *UndoStack[T]) Present() T { return u.present.Get().state }

// CanUndo reports whether a step can be undone. Tracked.
func (u *UndoStack[T]) CanUndo() bool { return len(u.past.Get()) > 0 }

// CanRedo reports whether an undone step can be redone. Tracked.
func (u *UndoStack[T]) CanRedo() bool { return len(u.future.Get()) > 0 }

// UndoLabel returns the label of the step Undo takes back, "" when there
// is none. Tracked.
func (u *UndoStack[T]) UndoLabel() string {
	if !u.CanUndo() {
		return ""
	}
	return u.present.Get().label
}

// RedoLabel returns the label of the step Redo makes again, "" when there
// is none. Tracked.
func (u *UndoStack[T]) RedoLabel() string {
	f := u.future.Get()
	if len(f) == 0 {
		return ""
	}
	return f[len(f)-1].label
}

// Record keeps state, the component's state after a change labeled
// label, as the present, so Undo puts back the one before it. It drops
// the steps Redo could make and reports whether it recorded: a state
// Equal to the present is not.
func (u *UndoStack[T]) Record(state T, label string) bool {
	return u.RecordGroup(state, label, "")
}

// RecordGroup records state as Record does, merging it into the previous
// step when that one has the same non-empty group and was recorded less
// than MergeWithin before, so the steps of one gesture or one burst of
// keys undo together.
func (u *UndoStack[T]) RecordGroup(state T, label, group string) bool {
	cur := u.present.GetUntracked()
	if u.opts.Equal != nil && u.opts.Equal(cur.state, state) {
		return false
	}
	now := u.cx.Now()
	step := undoStep[T]{state: state, label: label, group: group, at: now}
	past := u.past.GetUntracked()
	if group != "" && cur.group == group && len(past) > 0 && u.opts.MergeWithin > 0 && now.Sub(cur.at) < u.opts.MergeWithin {
		// Merge: the step before it stays the one undo goes back to.
		u.cx.Batch(func() {
			u.present.Set(step)
			u.future.Set(nil)
		})
		return true
	}
	next := append(append([]undoStep[T](nil), past...), cur)
	if len(next) > u.opts.Max {
		next = next[len(next)-u.opts.Max:]
	}
	u.cx.Batch(func() {
		u.past.Set(next)
		u.present.Set(step)
		u.future.Set(nil)
	})
	return true
}

// Reset forgets every step, keeping state as the present, as after the
// component loads another document.
func (u *UndoStack[T]) Reset(state T) {
	u.cx.Batch(func() {
		u.past.Set(nil)
		u.future.Set(nil)
		u.present.Set(undoStep[T]{state: state})
	})
}

func (u *UndoStack[T]) disabled() bool {
	return u.opts.Disabled != nil && core.Untracked(u.cx, u.opts.Disabled)
}

// Undo puts back the state before the present, through OnRestore, and
// announces it. It reports whether there was a step to undo.
func (u *UndoStack[T]) Undo() bool {
	past := u.past.GetUntracked()
	if len(past) == 0 || u.disabled() {
		return false
	}
	cur := u.present.GetUntracked()
	prev := past[len(past)-1]
	u.cx.Batch(func() {
		u.past.Set(past[: len(past)-1 : len(past)-1])
		u.future.Set(append(append([]undoStep[T](nil), u.future.GetUntracked()...), cur))
		u.present.Set(prev)
	})
	u.restore(prev.state, cur.label, ReasonUndo)
	return true
}

// Redo makes the step Undo took back again, through OnRestore, and
// announces it. It reports whether there was a step to redo.
func (u *UndoStack[T]) Redo() bool {
	future := u.future.GetUntracked()
	if len(future) == 0 || u.disabled() {
		return false
	}
	next := future[len(future)-1]
	u.cx.Batch(func() {
		u.future.Set(future[: len(future)-1 : len(future)-1])
		u.past.Set(append(append([]undoStep[T](nil), u.past.GetUntracked()...), u.present.GetUntracked()))
		u.present.Set(next)
	})
	u.restore(next.state, next.label, ReasonRedo)
	return true
}

func (u *UndoStack[T]) restore(state T, label string, reason Reason) {
	if u.opts.OnRestore != nil {
		u.opts.OnRestore(state, reason)
	}
	Announce(u.cx, u.message(label, reason), Polite)
}

func (u *UndoStack[T]) message(label string, reason Reason) string {
	if u.opts.Message != nil {
		return u.opts.Message(label, reason)
	}
	return UndoMessage(label, reason)
}

// UndoMessage is the default announcement of an UndoStack: "Undo label"
// or "Redo label", without the label when it is empty.
func UndoMessage(label string, reason Reason) string {
	word := "Undo"
	if reason == ReasonRedo {
		word = "Redo"
	}
	if label == "" {
		return word
	}
	return word + " " + label
}

// Keys returns a node that binds Mod+Z to Undo, and Mod+Shift+Z, and
// Control+Y off Apple platforms, to Redo, while what renders it shows.
// A text input with the focus keeps those keys for its own undo.
func (u *UndoStack[T]) Keys() core.Node {
	return core.Show{
		When: func() bool { return true },
		Then: func(cx *core.Scope) core.Node {
			cx.OnKey("mod+z", func() { u.Undo() })
			cx.OnKey("mod+shift+z", func() { u.Redo() })
			if !u.apple(cx) {
				cx.OnKey("ctrl+y", func() { u.Redo() })
			}
			return nil
		},
	}
}

func (u *UndoStack[T]) apple(cx *core.Scope) bool {
	switch core.Untracked(cx, cx.Env().OS) {
	case core.OSMacOS, core.OSIOS:
		return true
	}
	return false
}
