package toast

import (
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// countdown is one shown toast's time left. Paused time is kept, never
// reset; an update of the toast starts it again.
type countdown struct {
	version   int
	remaining time.Duration
	started   time.Time
	stop      func() bool
	// forever keeps the toast until it is dismissed.
	forever bool
}

// timers closes a Toaster's shown toasts as their time runs out. Each pause
// reason (the pointer on the region, focus in it, the window inactive, an
// action running) is cleared on its own, and the countdowns run only while
// none is left.
type timers struct {
	cx       *core.Scope
	m        *Manager
	duration time.Duration
	counts   map[string]*countdown
	paused   map[string]bool
	shown    []entry
	disposed bool
}

func newTimers(cx *core.Scope, m *Manager, duration time.Duration) *timers {
	t := &timers{cx: cx, m: m, duration: duration, counts: map[string]*countdown{}, paused: map[string]bool{}}
	cx.Cleanup(func() {
		t.disposed = true
		for _, c := range t.counts {
			t.halt(c)
		}
	})
	return t
}

func (t *timers) pause(reason string, on bool) {
	if t.paused[reason] == on {
		return
	}
	if on {
		t.paused[reason] = true
	} else {
		delete(t.paused, reason)
	}
	t.apply()
}

// update sets the shown toasts and restarts the timers for them.
func (t *timers) update(shown []entry) {
	t.shown = shown
	t.apply()
}

func (t *timers) halt(c *countdown) {
	if c.stop == nil {
		return
	}
	c.stop()
	c.stop = nil
	c.remaining -= t.cx.Now().Sub(c.started)
}

func (t *timers) apply() {
	if t.disposed {
		return
	}
	ids := map[string]bool{}
	for _, e := range t.shown {
		ids[e.msg.ID] = true
	}
	for id, c := range t.counts {
		if !ids[id] {
			t.halt(c)
			if t.m.index(id) < 0 {
				delete(t.counts, id)
			}
		}
	}
	for _, e := range t.shown {
		id := e.msg.ID
		c := t.counts[id]
		if c == nil || c.version != e.version {
			if c != nil {
				t.halt(c)
			}
			d := e.msg.Duration
			if d == 0 {
				d = t.duration
			}
			c = &countdown{version: e.version, remaining: d, forever: d < 0 || e.msg.Type == TypeLoading}
			t.counts[id] = c
		}
		if len(t.paused) > 0 || c.forever {
			t.halt(c)
			continue
		}
		if c.stop != nil {
			continue
		}
		c.started = t.cx.Now()
		t.cx.Run(func() {
			c.stop = t.cx.AfterFunc(max(c.remaining, 0), func() {
				if t.disposed || t.counts[id] != c || c.stop == nil {
					return
				}
				c.stop = nil
				delete(t.counts, id)
				t.m.dismiss(id, behavior.ReasonTimeout)
			})
		})
	}
}
