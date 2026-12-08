package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// defaultSettle is how long a SettleDraft waits for its value.
const defaultSettle = time.Second

// SettleDraftOptions configures a SettleDraft.
type SettleDraftOptions[T any] struct {
	// Value is the controlled value the draft stands in for.
	Value func() T
	// Equal compares two values; a draft is settled once Value equals it.
	Equal func(a, b T) bool
	// Timeout is how long a draft waits for Value to catch up before it
	// is dropped, as when the application rejects the change; one second
	// when zero, forever when negative.
	Timeout time.Duration
}

// SettleDraft keeps a draft value visible until a controlled value
// catches up with it. After a drop, say, a list shows the order it was
// dropped in while the application stores it, perhaps through a server,
// instead of flashing back to the old order for a few frames. The draft
// goes as soon as Value equals it, as Value changes to anything else
// (another change won), on Clear, or after Timeout.
type SettleDraft[T any] struct {
	cx      *core.Scope
	opts    SettleDraftOptions[T]
	draft   *core.Signal[*T]
	base    T
	stopper func() bool
}

// NewSettleDraft creates a SettleDraft owned by cx.
func NewSettleDraft[T any](cx *core.Scope, opts SettleDraftOptions[T]) *SettleDraft[T] {
	if opts.Timeout == 0 {
		opts.Timeout = defaultSettle
	}
	s := &SettleDraft[T]{cx: cx, opts: opts, draft: core.NewSignal[*T](cx, nil)}
	cx.Effect(func() {
		v := opts.Value()
		d := s.draft.GetUntracked()
		if d == nil {
			return
		}
		if opts.Equal(v, *d) || !opts.Equal(v, s.base) {
			cx.Untrack(s.Clear)
		}
	})
	cx.Cleanup(s.stopTimer)
	return s
}

// Get returns the draft while there is one, else Value. Tracked.
func (s *SettleDraft[T]) Get() T {
	if d := s.draft.Get(); d != nil {
		return *d
	}
	return s.opts.Value()
}

// Settling reports whether a draft is shown. Tracked.
func (s *SettleDraft[T]) Settling() bool { return s.draft.Get() != nil }

// Set shows v until Value catches up with it. Call it as the change is
// handed to the application: a Value that already equals v leaves no
// draft.
func (s *SettleDraft[T]) Set(v T) {
	s.stopTimer()
	s.base = core.Untracked(s.cx, s.opts.Value)
	if s.opts.Equal(s.base, v) {
		s.draft.Set(nil)
		return
	}
	s.draft.Set(&v)
	if s.opts.Timeout > 0 {
		s.stopper = s.cx.AfterFunc(s.opts.Timeout, func() { s.stopper = nil; s.Clear() })
	}
}

// Clear drops the draft, showing Value again.
func (s *SettleDraft[T]) Clear() {
	s.stopTimer()
	if s.draft.GetUntracked() != nil {
		s.draft.Set(nil)
	}
}

func (s *SettleDraft[T]) stopTimer() {
	if s.stopper != nil {
		s.stopper()
		s.stopper = nil
	}
}
