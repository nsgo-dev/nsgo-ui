package calendar

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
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

// Select picks dates as presses would: a date in Single mode, a date
// toggled for each in Multiple mode and a range's start and end in Range
// mode, refusing unavailable days and ranges MinDays, MaxDays or an
// unavailable day forbid. The months turn to show the first date.
func (c *Controller) Select(dates ...date.ISODate) error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	return r.pick(dates, behavior.ReasonImperative)
}
