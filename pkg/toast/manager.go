package toast

import (
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Type is the kind of news a toast brings, which its Toast part shows as
// the "type-success", "type-info", ... data state.
type Type string

const (
	TypeDefault Type = ""
	TypeSuccess Type = "success"
	TypeInfo    Type = "info"
	TypeWarning Type = "warning"
	// TypeError toasts are PriorityHigh unless their Priority says.
	TypeError Type = "error"
	// TypeLoading toasts stay until they are updated or dismissed, busy
	// for assistive technology.
	TypeLoading Type = "loading"
)

// Priority is how urgently a toast is shown and read out.
type Priority uint8

const (
	// PriorityDefault is PriorityHigh for TypeError toasts and PriorityLow
	// for the others.
	PriorityDefault Priority = iota
	// PriorityLow toasts are read out politely, once what is being said
	// ends, and wait for room behind the Toaster's Limit.
	PriorityLow
	// PriorityHigh toasts are read out at once, interrupting, and take a
	// place among the shown toasts at once, ahead of low ones however old.
	PriorityHigh
)

// String returns "default", "low" or "high".
func (p Priority) String() string {
	switch p {
	case PriorityLow:
		return "low"
	case PriorityHigh:
		return "high"
	}
	return "default"
}

// ReasonCancel is the reason a toast closes for after its Cancel part is
// pressed.
var ReasonCancel = behavior.NewReason("cancel")

// Message is what one toast shows and does.
type Message struct {
	// ID names the toast; Add makes one ("t1", "t2", ...) when empty, and
	// adding a message with the ID of a shown toast updates it.
	ID          string
	Title       string
	Description string
	// Type is the kind of news, shown as a data state; a TypeLoading toast
	// stays until it is updated or dismissed.
	Type Type
	// Priority is how urgently the toast shows and is read out; by its
	// Type when PriorityDefault.
	Priority Priority
	// Action is the toast's one action button, or nil.
	Action *MessageAction
	// Cancel is the toast's button that closes it with ReasonCancel, such
	// as "Not now", or nil.
	Cancel *MessageCancel
	// Duration is how long the toast shows before it closes on its own:
	// the Toaster's Duration when 0, and until dismissed when negative.
	Duration time.Duration
	// Dismissible, when it returns false, keeps people from dismissing the
	// toast: it does not swipe away, Escape leaves it and its Close part
	// shows nothing. Its timer, its Action and Cancel, Manager.Dismiss and
	// agents still close it.
	Dismissible func() bool
	// OnDismiss runs as the toast goes, with ReasonTimeout, ReasonSelect
	// after its action, ReasonClosePress after its Close part, ReasonCancel
	// after its Cancel part, ReasonSwipe after a swipe, ReasonEscapeKey
	// after Escape on it or ReasonImperative after Manager.Dismiss, Clear
	// or an agent's "dismiss".
	OnDismiss func(reason behavior.Reason)
}

// priority is the message's Priority, from its Type when PriorityDefault.
func (msg Message) priority() Priority {
	switch {
	case msg.Priority != PriorityDefault:
		return msg.Priority
	case msg.Type == TypeError:
		return PriorityHigh
	}
	return PriorityLow
}

// dismissible reports whether people may dismiss the toast.
func (msg Message) dismissible() bool { return msg.Dismissible == nil || msg.Dismissible() }

// MessageCancel is a toast's cancel button, which its Cancel part shows.
type MessageCancel struct {
	Label string
	// OnCancel runs as the button is pressed, before the toast closes.
	OnCancel func()
}

// MessageAction is a toast's action, such as "Undo", which its Action part
// shows as a button.
type MessageAction struct {
	Label string
	// OnPress runs as the action is pressed, before OnAction.
	OnPress func()
	// OnAction, when set, is an action that finishes later: the toast stays,
	// its timer held and its Action part pending (busy, ignoring presses,
	// still focusable), until it succeeds and the toast is dismissed with
	// ReasonSelect; a failure keeps the toast, its Action part in the error
	// state (data-error:) until the next press.
	OnAction primitive.AsyncAction
	// PendingAnnouncement is said once OnAction has run for about a second;
	// "Loading" when empty, and nothing with NoPendingAnnouncement.
	PendingAnnouncement   string
	NoPendingAnnouncement bool
}

type entry struct {
	msg     Message
	version int
}

// Manager holds the toasts of a Toaster: the app adds, updates and dismisses
// them through it from anywhere on its scope tree's goroutine.
type Manager struct {
	cx      *core.Scope
	entries *core.Signal[[]entry]
	next    int
}

// NewManager creates a Manager owned by cx.
func NewManager(cx *core.Scope) *Manager {
	return &Manager{cx: cx, entries: core.NewSignalFunc[[]entry](cx, nil, func(a, b []entry) bool { return false })}
}

func (m *Manager) peek() []entry { return m.entries.GetUntracked() }

func (m *Manager) index(id string) int {
	return slices.IndexFunc(m.peek(), func(e entry) bool { return e.msg.ID == id })
}

// Add shows msg as the newest toast and returns its ID. A message with the
// ID of a toast already there updates that toast instead.
func (m *Manager) Add(msg Message) string {
	if msg.ID != "" && m.Update(msg.ID, msg) {
		return msg.ID
	}
	if msg.ID == "" {
		for {
			m.next++
			msg.ID = fmt.Sprintf("t%d", m.next)
			if m.index(msg.ID) < 0 {
				break
			}
		}
	}
	m.entries.Set(append(slices.Clone(m.peek()), entry{msg: msg}))
	return msg.ID
}

// Update replaces the message of toast id, restarting its timer, and
// reports whether the toast was there.
func (m *Manager) Update(id string, msg Message) bool {
	i := m.index(id)
	if i < 0 {
		return false
	}
	msg.ID = id
	entries := slices.Clone(m.peek())
	entries[i] = entry{msg: msg, version: entries[i].version + 1}
	m.entries.Set(entries)
	return true
}

// PromiseMessages are the messages of a toast following work that
// finishes later: Loading while it runs, then Success or Error.
type PromiseMessages struct {
	// Loading shows while the work runs, as a TypeLoading toast unless its
	// Type says.
	Loading Message
	// Success replaces it once the work succeeds, as a TypeSuccess toast
	// unless its Type says.
	Success Message
	// Error returns the message that replaces it once the work fails, as
	// a TypeError toast unless its Type says; the error's text as the
	// title when nil.
	Error func(err error) Message
}

// Promise shows msgs.Loading and runs work, which calls done once it ends,
// from any goroutine; the toast then shows msgs.Success, or msgs.Error for
// a non-nil error, with its timer started anew. A toast dismissed while the
// work runs stays dismissed. Promise returns the toast's ID.
func (m *Manager) Promise(msgs PromiseMessages, work func(done func(err error))) string {
	loading := msgs.Loading
	if loading.Type == TypeDefault {
		loading.Type = TypeLoading
	}
	id := m.Add(loading)
	var once bool
	finish := func(err error) {
		if once {
			return
		}
		once = true
		var next Message
		switch {
		case err == nil:
			next = msgs.Success
			if next.Type == TypeDefault {
				next.Type = TypeSuccess
			}
		case msgs.Error != nil:
			next = msgs.Error(err)
		default:
			next = Message{Title: err.Error()}
		}
		if err != nil && next.Type == TypeDefault {
			next.Type = TypeError
		}
		if cur, ok := m.Get(id); ok && next.OnDismiss == nil {
			next.OnDismiss = cur.OnDismiss
		}
		m.Update(id, next)
	}
	work(func(err error) { m.cx.Post(func() { finish(err) }) })
	return id
}

// Dismiss removes toast id and reports whether it was there.
func (m *Manager) Dismiss(id string) bool { return m.dismiss(id, behavior.ReasonImperative) }

// Clear removes every toast.
func (m *Manager) Clear() {
	for _, e := range m.peek() {
		m.dismiss(e.msg.ID, behavior.ReasonImperative)
	}
}

func (m *Manager) dismiss(id string, reason behavior.Reason) bool {
	i := m.index(id)
	if i < 0 {
		return false
	}
	msg := m.peek()[i].msg
	m.entries.Set(slices.Delete(slices.Clone(m.peek()), i, i+1))
	if msg.OnDismiss != nil {
		msg.OnDismiss(reason)
	}
	return true
}

// Messages returns the toasts, oldest first, tracked inside reactive
// computations.
func (m *Manager) Messages() []Message {
	entries := m.entries.Get()
	out := make([]Message, len(entries))
	for i, e := range entries {
		out[i] = e.msg
	}
	return out
}

// Get returns the message of toast id.
func (m *Manager) Get(id string) (Message, bool) {
	if i := m.index(id); i >= 0 {
		return m.peek()[i].msg, true
	}
	return Message{}, false
}
