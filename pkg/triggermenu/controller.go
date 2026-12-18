package triggermenu

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Controller reads and drives a trigger menu from outside it, on the UI
// goroutine, for behavior.ReasonImperative. Before the Root mounts its
// reads return zero values and its writes primitive.ErrNotMounted.
type Controller struct {
	c primitive.Controller[*root]
}

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return &Controller{} }

// attach makes r the controller's menu until cx is cleaned up.
func (c *Controller) attach(cx *core.Scope, r *root) {
	if c != nil {
		c.c.Attach(cx, r)
	}
}

func (c *Controller) root() (*root, bool) {
	if c == nil {
		return nil, false
	}
	return c.c.API()
}

// Mounted reports whether the Root is mounted.
func (c *Controller) Mounted() bool { _, ok := c.root(); return ok }

// IsOpen reports whether the menu is open. Tracked.
func (c *Controller) IsOpen() bool {
	r, ok := c.root()
	return ok && r.open.Get()
}

// Query returns the query of the open match, or a zero Query. Tracked.
func (c *Controller) Query() Query {
	if r, ok := c.root(); ok {
		return r.query()
	}
	return Query{}
}

// Match returns the match the menu lists suggestions for. Tracked.
func (c *Controller) Match() (Match, bool) {
	if r, ok := c.root(); ok {
		if ctx := r.ctx.Get(); ctx.ok {
			return ctx.match, true
		}
	}
	return Match{}, false
}

// Open opens the menu of the trigger whose Char is char (the first
// trigger's when empty) at the caret, typing char there unless the caret
// is in one of its matches already.
func (c *Controller) Open(char string) error {
	r, ok := c.root()
	if !ok {
		return primitive.ErrNotMounted
	}
	r.focus()
	return r.openTrigger(char, behavior.ReasonImperative)
}

// Close closes the menu without dismissing the match, so typing opens it
// again; it reports whether the menu closed.
func (c *Controller) Close() bool {
	r, ok := c.root()
	return ok && r.close(behavior.ReasonImperative)
}

// Insert replaces the open match with text, or inserts it at the caret.
func (c *Controller) Insert(text string) error {
	r, ok := c.root()
	if !ok {
		return primitive.ErrNotMounted
	}
	return r.insertAt(text, behavior.ReasonImperative)
}

// Focus gives the field the keyboard focus.
func (c *Controller) Focus() {
	if r, ok := c.root(); ok {
		r.ref().Focus()
	}
}
