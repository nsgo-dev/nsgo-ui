package toast

import (
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Message is what one toast shows and does.
type Message struct {
	// ID names the toast; Add makes one ("t1", "t2", ...) when empty, and
	// adding a message with the ID of a shown toast updates it.
	ID          string
	Title       string
	Description string
	// Action is the toast's one action button, or nil.
	Action *MessageAction
	// Duration is how long the toast shows before it closes on its own:
	// the Toaster's Duration when 0, and until dismissed when negative.
	Duration time.Duration
	// OnDismiss runs as the toast goes, with ReasonTimeout, ReasonSelect
	// after its action, ReasonClosePress after its Close part, ReasonSwipe
	// after a swipe or ReasonImperative after Manager.Dismiss, Clear or an
	// agent's "dismiss".
	OnDismiss func(reason behavior.Reason)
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
