package pagination

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Controller is a handle on a pagination control for code outside it: its
// embedded StateController reads and sets the page, and its own methods jump
// to the first, last, previous and next pages. Pass one from NewController in
// Root.Controller. Calls go through the root's change callbacks for
// ReasonImperative and return primitive.ErrNotMounted before it mounts and
// primitive.ErrCanceled when the root is disabled or a callback canceled the
// change.
type Controller struct {
	primitive.StateController[int]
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

// Page returns the current page clamped to 1..Count, tracked inside reactive
// computations; 0 before the pagination mounts.
func (c *Controller) Page() int {
	r, err := c.rootCtx()
	if err != nil {
		return 0
	}
	return r.page()
}

// Count returns the page count, tracked inside reactive computations; 0 before
// the pagination mounts.
func (c *Controller) Count() int {
	r, err := c.rootCtx()
	if err != nil {
		return 0
	}
	return r.count()
}

// First moves to page 1.
func (c *Controller) First() error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	return c.goTo(r, 1)
}

// Last moves to the last page.
func (c *Controller) Last() error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	return c.goTo(r, core.Untracked(r.comp.Scope(), r.count))
}

// Next moves to the next page; it does nothing on the last page.
func (c *Controller) Next() error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	cx := r.comp.Scope()
	page := core.Untracked(cx, r.page)
	count := core.Untracked(cx, r.count)
	return c.goTo(r, min(page+1, count))
}

// Previous moves to the previous page; it does nothing on the first page.
func (c *Controller) Previous() error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	page := core.Untracked(r.comp.Scope(), r.page)
	return c.goTo(r, max(page-1, 1))
}

func (c *Controller) goTo(r *rootCtx, page int) error {
	cx := r.comp.Scope()
	if page == core.Untracked(cx, r.page) {
		return nil
	}
	if r.goTo(page, behavior.ReasonImperative) || core.Untracked(cx, r.page) == page {
		return nil
	}
	return primitive.ErrCanceled
}
