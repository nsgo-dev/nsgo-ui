package calendar

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Controller is a handle on a calendar for code outside it: its embedded
// StateController reads and sets the value, and its own methods read and
// turn the months and pick a date as a press would. Pass one from
// NewController in Root.Controller. Calls go through the root's change
// callbacks for ReasonImperative and return primitive.ErrNotMounted before
// it mounts and primitive.ErrCanceled when a callback canceled the change
// or the date cannot be picked.
type Controller struct {
	primitive.StateController[[]date.ISODate]
	root primitive.Controller[*rootCtx]
}

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return &Controller{} }

func (c *Controller) attach(cx *core.Scope, r *rootCtx) {
	if c == nil {
		return
	}
	c.StateController.Attach(cx, r.state)
	c.root.Attach(cx, r)
}

func (c *Controller) rootCtx() (*rootCtx, error) {
	if c == nil {
		return nil, primitive.ErrNotMounted
	}
	r, ok := c.root.API()
	if !ok {
		return nil, primitive.ErrNotMounted
	}
	return r, nil
}

// Month returns the first of the first month shown, tracked inside reactive
// computations; the zero date before the calendar mounts.
func (c *Controller) Month() date.ISODate {
	r, err := c.rootCtx()
	if err != nil {
		return date.ISODate{}
	}
	return r.page()
}

// SetMonth shows the months from m's, kept within Min and Max.
func (c *Controller) SetMonth(m date.ISODate) error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	return c.turnTo(r, m)
}

// Next turns the months on by PageBy.
func (c *Controller) Next() error { return c.turn(1) }

// Previous turns the months back by PageBy.
func (c *Controller) Previous() error { return c.turn(-1) }

func (c *Controller) turn(dir int) error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	return c.turnTo(r, date.AddMonths(core.Untracked(r.cx, r.page), dir*r.pageStep()))
}

func (c *Controller) turnTo(r *rootCtx, m date.ISODate) error {
	if r.clampPage(date.StartOfMonth(m)) == core.Untracked(r.cx, r.page) {
		return nil
	}
	if !r.setMonth(m, behavior.ReasonImperative) {
		return primitive.ErrCanceled
	}
	return nil
}

// Select picks d as a press would: in Range mode the first call sets the
// anchor and the second reports the range. The months turn to show d.
func (c *Controller) Select(d date.ISODate) error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	r.reveal(d, behavior.ReasonImperative)
	if !r.pick(d, behavior.ReasonImperative) {
		return primitive.ErrCanceled
	}
	return nil
}

// CancelRange drops a drafted range's anchor, and reports whether there
// was one.
func (c *Controller) CancelRange() bool {
	r, err := c.rootCtx()
	return err == nil && r.cancelDraft()
}
