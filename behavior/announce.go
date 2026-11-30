package behavior

import (
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// Politeness is how urgently Announce speaks.
type Politeness uint8

const (
	// Polite waits until the current event and its updates are done; only
	// the last polite text of an event is said, so a burst of changes is
	// read once, and an assertive one in the same event drops it.
	Polite Politeness = iota
	// Assertive is said at once, as an error or a finished drag.
	Assertive
)

// announcer holds a window's polite text waiting to be said; gen counts
// the calls, so only the last one's callback says it.
type announcer struct {
	text string
	gen  int
}

var announcers = struct {
	sync.Mutex
	m map[any]*announcer
}{m: map[any]*announcer{}}

// Announce has screen readers say text (Scope.Announce) as politeness
// says. Empty text says nothing.
func Announce(cx *core.Scope, text string, politeness Politeness) {
	if text == "" {
		return
	}
	var key any = cx
	if w := cx.CurrentWindow(); w != nil {
		key = w
	}
	announcers.Lock()
	a := announcers.m[key]
	if politeness == Assertive {
		if a != nil {
			a.text = ""
		}
		announcers.Unlock()
		cx.Announce(text)
		return
	}
	if a == nil {
		a = &announcer{}
		announcers.m[key] = a
	}
	a.text = text
	a.gen++
	gen := a.gen
	announcers.Unlock()
	cx.Post(func() {
		announcers.Lock()
		if a.gen != gen {
			announcers.Unlock()
			return
		}
		said := a.text
		if announcers.m[key] == a {
			delete(announcers.m, key)
		}
		announcers.Unlock()
		if said != "" {
			cx.Announce(said)
		}
	})
}
