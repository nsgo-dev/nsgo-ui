package primitive

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
)

// Details describes one requested state change: why it was requested, who
// initiated it, and whether a change callback canceled it.
type Details struct {
	// Reason is the interaction that requested the change.
	Reason behavior.Reason
	// Source is who initiated the change: the user, an agent through
	// agent.Bridge.Act, or application code (ReasonProgrammatic outside Act).
	Source   agent.ChangeSource
	canceled bool
}

// Cancel vetoes the change; the State keeps its current value and nothing is
// published to agent observers.
func (d *Details) Cancel() { d.canceled = true }

// Canceled reports whether Cancel was called.
func (d *Details) Canceled() bool { return d.canceled }

// NewDetails returns the Details of a change requested on cx for reason,
// defaulting reason to ReasonProgrammatic and reading the source from
// agent.Source. A programmatic change outside an agent action is reported as
// agent.SourceProgrammatic.
func NewDetails(cx *core.Scope, reason behavior.Reason) *Details {
	if reason == 0 {
		reason = behavior.ReasonProgrammatic
	}
	src := agent.Source(cx)
	if src == agent.SourceUser && reason == behavior.ReasonProgrammatic {
		src = agent.SourceProgrammatic
	}
	return &Details{Reason: reason, Source: src}
}

// StateOptions configures a State.
type StateOptions[T any] struct {
	// Value makes the state controlled when non-nil: the State reads it and
	// expects OnChange to store accepted values.
	Value func() T
	// Default is the initial value when Value is nil.
	Default T
	// Disabled blocks every change except ReasonProgrammatic when it returns
	// true.
	Disabled func() bool
	// OnChange runs for each requested change before it is applied; calling
	// Details.Cancel keeps the current value.
	OnChange func(next T, details *Details)
}

// State is a controlled or uncontrolled component value with cancelable,
// reason-carrying change requests, in the shape of behavior.Disclosure.
type State[T any] struct {
	cx         *core.Scope
	value      func() T
	own        *core.Signal[T]
	equal      func(a, b T) bool
	disabled   func() bool
	onChange   func(T, *Details)
	lastReason *core.Signal[behavior.Reason]
	applied    []func(before, after T, d *Details)
}

// NewState creates a State of a comparable value owned by cx.
func NewState[T comparable](cx *core.Scope, opts StateOptions[T]) *State[T] {
	return NewStateFunc(cx, opts, func(a, b T) bool { return a == b })
}

// NewStateFunc creates a State owned by cx whose values are compared with
// equal, for values such as slices that are not comparable.
func NewStateFunc[T any](cx *core.Scope, opts StateOptions[T], equal func(a, b T) bool) *State[T] {
	disabled := opts.Disabled
	if disabled == nil {
		disabled = func() bool { return false }
	}
	s := &State[T]{
		cx:         cx,
		value:      opts.Value,
		equal:      equal,
		disabled:   disabled,
		onChange:   opts.OnChange,
		lastReason: core.NewSignal(cx, behavior.Reason(0)),
	}
	if s.value == nil {
		s.own = core.NewSignalFunc(cx, opts.Default, equal)
		s.value = s.own.Get
	}
	return s
}

// Get returns the current value, tracked inside reactive computations.
func (s *State[T]) Get() T { return s.value() }

// Peek returns the current value without tracking it.
func (s *State[T]) Peek() T { return core.Untracked(s.cx, s.value) }

// Controlled reports whether the value comes from StateOptions.Value.
func (s *State[T]) Controlled() bool { return s.own == nil }

// Disabled reports whether non-programmatic changes are blocked, tracked
// inside reactive computations.
func (s *State[T]) Disabled() bool { return s.disabled() }

// LastReason returns the Reason of the most recent applied change, tracked
// inside reactive computations.
func (s *State[T]) LastReason() behavior.Reason { return s.lastReason.Get() }

// Set requests next for reason (defaulting to ReasonProgrammatic). It returns
// false when next equals the current value, the state is disabled (only
// ReasonProgrammatic passes), OnChange cancels it, or a controlled owner did
// not store it.
func (s *State[T]) Set(next T, reason behavior.Reason) bool {
	d := NewDetails(s.cx, reason)
	if d.Reason != behavior.ReasonProgrammatic && core.Untracked(s.cx, s.disabled) {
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
	for _, fn := range s.applied {
		fn(before, after, d)
	}
	return true
}

// Update requests fn(current) for reason, as Set does.
func (s *State[T]) Update(fn func(T) T, reason behavior.Reason) bool {
	return s.Set(fn(s.Peek()), reason)
}

func (s *State[T]) onApplied(fn func(before, after T, d *Details)) {
	s.applied = append(s.applied, fn)
}
