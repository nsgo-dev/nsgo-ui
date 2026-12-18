package primitive

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// StateOptions configures a State.
type StateOptions[T any] struct {
	// Value makes the state controlled when non-nil: the State reads it and
	// expects OnChange to store accepted values.
	Value func() T
	// Default is the initial value when Value is nil.
	Default T
	// Disabled blocks every change a person or an agent requests while it
	// returns true; ReasonProgrammatic and application code
	// (SourceProgrammatic, as a controller's calls) still pass.
	Disabled func() bool
	// ReadOnly blocks changes as Disabled does while it returns true, for a
	// value that stays focusable and is still submitted.
	ReadOnly func() bool
	// OnChange runs for each requested change before it is applied; calling
	// Details.Cancel keeps the current value.
	OnChange func(next T, details *Details)
	// OnCommit reports the value once an interaction ends: after each
	// applied change outside an interaction, and once at Commit for the
	// changes between Begin and Commit, such as a number stepped while its
	// button is held. It cannot cancel anything and must not write the
	// state; its Details are not cancelable.
	OnCommit func(value T, details *Details)
}

// State is a controlled or uncontrolled component value with cancelable,
// reason-carrying change requests, in the shape of behavior.Disclosure.
type State[T any] struct {
	cx          *core.Scope
	value       func() T
	own         *core.Signal[T]
	equal       func(a, b T) bool
	disabled    func() bool
	readOnly    func() bool
	onChange    func(T, *Details)
	onCommit    func(T, *Details)
	lastReason  *core.Signal[behavior.Reason]
	applied     []func(before, after T, d *Details, live bool)
	committed   []func(before, after T, d *Details)
	interacting bool
	start       T
	initial     T
}

// NewState creates a State of a comparable value owned by cx.
func NewState[T comparable](cx *core.Scope, opts StateOptions[T]) *State[T] {
	return NewStateFunc(cx, opts, func(a, b T) bool { return a == b })
}

// NewStateFunc creates a State owned by cx whose values are compared with
// equal, for values such as slices that are not comparable.
func NewStateFunc[T any](cx *core.Scope, opts StateOptions[T], equal func(a, b T) bool) *State[T] {
	s := &State[T]{
		cx:         cx,
		value:      opts.Value,
		equal:      equal,
		disabled:   orFalse(opts.Disabled),
		readOnly:   orFalse(opts.ReadOnly),
		onChange:   opts.OnChange,
		onCommit:   opts.OnCommit,
		lastReason: core.NewSignal(cx, behavior.Reason(0)),
	}
	if s.value == nil {
		s.own = core.NewSignalFunc(cx, opts.Default, equal)
		s.value = s.own.Get
	}
	s.initial = s.Peek()
	return s
}

func orFalse(fn func() bool) func() bool {
	if fn == nil {
		return func() bool { return false }
	}
	return fn
}

// Get returns the current value, tracked inside reactive computations.
func (s *State[T]) Get() T { return s.value() }

// Peek returns the current value without tracking it.
func (s *State[T]) Peek() T { return core.Untracked(s.cx, s.value) }

// Controlled reports whether the value comes from StateOptions.Value.
func (s *State[T]) Controlled() bool { return s.own == nil }

// Disabled reports whether user and agent changes are blocked because the
// state is disabled, tracked inside reactive computations.
func (s *State[T]) Disabled() bool { return s.disabled() }

// ReadOnly reports whether user and agent changes are blocked because the
// state is read-only, tracked inside reactive computations.
func (s *State[T]) ReadOnly() bool { return s.readOnly() }

// LastReason returns the Reason of the most recent applied change, tracked
// inside reactive computations.
func (s *State[T]) LastReason() behavior.Reason { return s.lastReason.Get() }

// blocked reports whether d is a user or agent change the disabled or
// read-only state refuses.
func (s *State[T]) blocked(d *Details) bool {
	if d.Reason == behavior.ReasonProgrammatic || d.Source == agent.SourceProgrammatic {
		return false
	}
	return core.Untracked(s.cx, s.disabled) || core.Untracked(s.cx, s.readOnly)
}

// Set requests next for reason (defaulting to ReasonProgrammatic). It returns
// false when next equals the current value, the state is disabled or
// read-only (only ReasonProgrammatic and application code pass), OnChange
// cancels it, or a controlled owner did not store it. An applied change
// outside an interaction is also committed (OnCommit).
func (s *State[T]) Set(next T, reason behavior.Reason) bool {
	return s.set(next, reason, false)
}

func (s *State[T]) set(next T, reason behavior.Reason, force bool) bool {
	d := NewDetails(s.cx, reason)
	if !force && s.blocked(d) {
		return false
	}
	before := s.Peek()
	if s.equal(before, next) {
		return false
	}
	if s.onChange != nil {
		s.onChange(next, d)
		if d.canceled {
			return false
		}
	}
	if s.own != nil {
		s.own.Set(next)
	}
	after := s.Peek()
	if s.equal(before, after) {
		return false
	}
	s.lastReason.Set(d.Reason)
	live := s.interacting
	for _, fn := range s.applied {
		fn(before, after, d, live)
	}
	if !live {
		s.commit(before, after, &Details{Reason: d.Reason, Source: d.Source, commit: true})
	}
	return true
}

// Default returns the value a form reset puts back: Default for an
// uncontrolled state, the value a controlled one had when it was created.
func (s *State[T]) Default() T { return s.initial }

// Reset requests Default for ReasonReset, as a form reset does, and reports
// whether the value changed. It passes while the state is disabled or
// read-only, as those stop a person's edits but not a reset; OnChange can
// still cancel it, and a value already at its default reports nothing.
func (s *State[T]) Reset() bool { return s.set(s.initial, behavior.ReasonReset, true) }

// Update requests fn(current) for reason, as Set does.
func (s *State[T]) Update(fn func(T) T, reason behavior.Reason) bool {
	return s.Set(fn(s.Peek()), reason)
}

// Begin starts an interaction, such as a drag or a press held to repeat:
// the changes applied until Commit are intermediate, reported to OnChange
// and to agents observing in live mode, and committed once at its end.
// Begin during an interaction does nothing.
func (s *State[T]) Begin() {
	if !s.interacting {
		s.interacting = true
		s.start = s.Peek()
	}
}

// Interacting reports whether an interaction Begin started is under way.
func (s *State[T]) Interacting() bool { return s.interacting }

// Commit ends the interaction Begin started and reports its final value to
// OnCommit and agent observers for reason, when it differs from the value
// the interaction started with. It reports whether it committed a value.
func (s *State[T]) Commit(reason behavior.Reason) bool {
	if !s.interacting {
		return false
	}
	before := s.start
	var zero T
	s.interacting, s.start = false, zero
	after := s.Peek()
	if s.equal(before, after) {
		return false
	}
	d := NewDetails(s.cx, reason)
	d.commit = true
	s.commit(before, after, d)
	return true
}

func (s *State[T]) commit(before, after T, d *Details) {
	if s.onCommit != nil {
		s.onCommit(after, d)
	}
	for _, fn := range s.committed {
		fn(before, after, d)
	}
}

func (s *State[T]) onApplied(fn func(before, after T, d *Details, live bool)) {
	s.applied = append(s.applied, fn)
}

func (s *State[T]) onCommitted(fn func(before, after T, d *Details)) {
	s.committed = append(s.committed, fn)
}
