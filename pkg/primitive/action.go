package primitive

import (
	"errors"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// DefaultPendingAnnouncement is what an Action pending for
// PendingAnnouncementDelay has screen readers say unless its
// ActionOptions.PendingAnnouncement says otherwise.
const DefaultPendingAnnouncement = "Loading"

// PendingAnnouncementDelay is how long an Action is pending before its
// PendingAnnouncement is said, so quick actions stay quiet.
const PendingAnnouncementDelay = time.Second

// ErrPending is returned for a press an Action ignores because the action
// it started before is still running.
var ErrPending = errors.New("action is still running")

// AsyncAction is an action that may finish after it returns, such as saving
// or deleting: it runs for d and calls done once, before returning or later
// and from any goroutine, with nil when it succeeded or the error it failed
// with. Calling d.Cancel succeeds without the part's default effect, such as
// closing its dialog. Calls of done after the first do nothing.
type AsyncAction func(d *Details, done func(err error))

// Go returns the AsyncAction running fn on a goroutine of its own and
// finishing with its error. fn must not touch the UI: reach it with
// core.Scope.Post.
func Go(fn func() error) AsyncAction {
	return func(_ *Details, done func(error)) {
		go func() { done(fn()) }()
	}
}

// ActionOptions configures an Action.
type ActionOptions struct {
	// Run is the action. A nil Run finishes at once.
	Run AsyncAction
	// PendingAnnouncement is what screen readers are told once
	// the action has been pending for PendingAnnouncementDelay;
	// DefaultPendingAnnouncement ("Loading") when empty, and nothing with
	// NoPendingAnnouncement.
	PendingAnnouncement   string
	NoPendingAnnouncement bool
}

// Action runs a part's AsyncAction and holds its pending and error states,
// the shape every component gives work that finishes later: while the
// action runs the part is pending (it ignores presses, reports busy to
// assistive technology and stays focusable), a screen reader is told
// PendingAnnouncement after about a second, and a failure leaves the part
// in an error state until its next press. Bind a part's view with Bind and
// start the action with Start or, for an agent, Agent.
type Action struct {
	cx       *core.Scope
	run      AsyncAction
	announce string
	pending  *core.Signal[bool]
	failed   *core.Signal[error]
	current  *attempt
	stop     func() bool
	// abort finishes the agent wait of the current attempt as its part
	// unmounts.
	abort func(error)
}

// attempt is one run of an Action: done may be called from any goroutine.
type attempt struct {
	mu     sync.Mutex
	inRun  bool
	called bool
	err    error
}

// NewAction creates an Action owned by cx.
func NewAction(cx *core.Scope, opts ActionOptions) *Action {
	a := &Action{
		cx:      cx,
		run:     opts.Run,
		pending: core.NewSignal(cx, false),
		failed:  core.NewSignalFunc[error](cx, nil, func(x, y error) bool { return x == nil && y == nil }),
	}
	switch {
	case opts.NoPendingAnnouncement:
	case opts.PendingAnnouncement != "":
		a.announce = opts.PendingAnnouncement
	default:
		a.announce = DefaultPendingAnnouncement
	}
	cx.Cleanup(func() {
		a.current = nil
		if a.stop != nil {
			a.stop()
		}
		if abort := a.abort; abort != nil {
			a.abort = nil
			abort(ErrNotMounted)
		}
	})
	return a
}

// Pending reports whether the action is running, tracked inside reactive
// computations; nil reports false.
func (a *Action) Pending() bool { return a != nil && a.pending.Get() }

// Error returns the error the action last failed with, nil once a press
// starts it again, tracked inside reactive computations; nil for a nil
// Action.
func (a *Action) Error() error {
	if a == nil {
		return nil
	}
	return a.failed.Get()
}

// Clear drops the error state, as a dialog does when it opens again.
func (a *Action) Clear() {
	if a != nil {
		a.failed.Set(nil)
	}
}

// Start runs the action for reason, its Details' Source the one active on
// the scope (NewDetails), unless it is still running; it reports whether it
// started. then, when non-nil, runs on the graph goroutine once the action
// finishes, with its Details and error, as the pending state clears, so
// a part can go on with its default effect (closing a dialog) only when err
// is nil and the Details were not canceled. Starting clears the error
// state; a failure sets it.
func (a *Action) Start(reason behavior.Reason, then func(d *Details, err error)) bool {
	if a.pending.GetUntracked() {
		return false
	}
	d := NewDetails(a.cx, reason)
	a.failed.Set(nil)
	if a.run == nil {
		if then != nil {
			then(d, nil)
		}
		return true
	}
	t := &attempt{inRun: true}
	a.current = t
	a.pending.Set(true)
	done := func(err error) {
		t.mu.Lock()
		if t.called {
			t.mu.Unlock()
			return
		}
		t.called, t.err = true, err
		sync := t.inRun
		t.mu.Unlock()
		if !sync {
			a.cx.Post(func() { a.finish(t, d, err, then) })
		}
	}
	a.run(d, done)
	t.mu.Lock()
	t.inRun = false
	called, err := t.called, t.err
	t.mu.Unlock()
	if called {
		a.finish(t, d, err, then)
		return true
	}
	if a.announce != "" && a.current == t {
		a.cx.Run(func() {
			a.stop = a.cx.AfterFunc(PendingAnnouncementDelay, func() {
				if a.current == t {
					behavior.Announce(a.cx, a.announce, behavior.Polite)
				}
			})
		})
	}
	return true
}

func (a *Action) finish(t *attempt, d *Details, err error, then func(*Details, error)) {
	if a.current != t {
		return
	}
	a.current, a.abort = nil, nil
	if a.stop != nil {
		a.stop()
		a.stop = nil
	}
	a.cx.Batch(func() {
		a.failed.Set(err)
		a.pending.Set(false)
		if then != nil {
			then(d, err)
		}
	})
}

// Agent starts the action for an agent's press, for reason, and returns
// what the agent ActionFunc returns: a Pending that finishes with the
// action's error (agent.Bridge.ActAsync waits for it) or ErrNotMounted
// when the part unmounts first, or ErrPending when the action is still
// running from an earlier press.
func (a *Action) Agent(reason behavior.Reason, then func(d *Details, err error)) (any, error) {
	if a.pending.GetUntracked() {
		return nil, ErrPending
	}
	p, finish := agent.NewPending()
	a.abort = finish
	a.Start(reason, func(d *Details, err error) {
		if then != nil {
			then(d, err)
		}
		finish(err)
	})
	return p, nil
}

// State adds the action's "pending" and "error" agent states to st: pending
// while it runs and the error's message after a failure. A nil Action
// leaves st as it is.
func (a *Action) State(st map[string]any) map[string]any {
	if a == nil {
		return st
	}
	if core.Untracked(a.cx, a.pending.Get) {
		st["pending"] = true
	}
	if err := core.Untracked(a.cx, a.failed.Get); err != nil {
		st["error"] = err.Error()
	}
	return st
}

// Bind marks v as the action's part: Busy while pending, so assistive
// technology reports it busy (aria-busy: styles), with the "pending" and
// "error" data states (data-pending:, data-error:), and presses ignored while
// pending; the part stays focusable. A nil Action returns v as it is.
func (a *Action) Bind(v core.View) core.View {
	if a == nil {
		return v
	}
	v.Busy = Any(a.Pending, v.Busy)
	v.PartStates = mergeStates(v.PartStates, func() core.PartStates {
		var st core.PartStates
		if a.Pending() {
			st.Data = append(st.Data, "pending")
		}
		if a.Error() != nil {
			st.Data = append(st.Data, "error")
		}
		return st
	})
	if press := v.OnPress; press != nil {
		v.OnPress = func(ev core.PressEvent) {
			if !a.pending.GetUntracked() {
				press(ev)
			}
		}
	}
	return v
}
