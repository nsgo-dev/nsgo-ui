package accordion

import (
	"errors"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// ErrNotMultiple is returned by Controller.OpenAll for an accordion
// without Multiple, which keeps one item open at a time.
var ErrNotMultiple = errors.New("accordion: opening every item needs Multiple")

// Controller is a handle on an accordion for code outside it: its embedded
// StateController reads and sets the open items, and its own methods open,
// close and toggle one item or all of them. Pass one from NewController in
// Root.Controller. Calls go through the items' OnOpenChange and the root's
// change callbacks for ReasonImperative and return primitive.ErrNotMounted
// before the accordion mounts and primitive.ErrCanceled when a callback
// canceled the change.
type Controller struct {
	primitive.StateController[[]string]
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

func result(ok bool) error {
	if !ok {
		return primitive.ErrCanceled
	}
	return nil
}

// IsOpen reports whether the item value is open, tracked inside reactive
// computations; false before the accordion mounts.
func (c *Controller) IsOpen(value string) bool { return slices.Contains(c.Value(), value) }

// Open opens the item value, closing the open one unless the accordion
// has Multiple.
func (c *Controller) Open(value string) error { return c.set(value, func(bool) bool { return true }) }

// Close closes the item value.
func (c *Controller) Close(value string) error {
	return c.set(value, func(bool) bool { return false })
}

// Toggle opens the item value when it is closed and closes it when open.
func (c *Controller) Toggle(value string) error {
	return c.set(value, func(open bool) bool { return !open })
}

func (c *Controller) set(value string, next func(open bool) bool) error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	cur := r.state.Peek()
	has := slices.Contains(cur, value)
	open := next(has)
	if open == has && (!open || r.multiple || len(cur) == 1) {
		return nil
	}
	var want []string
	switch {
	case open && r.multiple:
		want = append(slices.Clone(cur), value)
	case open:
		want = []string{value}
	default:
		want = slices.DeleteFunc(slices.Clone(cur), func(v string) bool { return v == value })
	}
	return result(r.change(want, behavior.ReasonImperative))
}

// OpenAll opens every enabled item; it returns ErrNotMultiple for an
// accordion without Multiple.
func (c *Controller) OpenAll() error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	if !r.multiple {
		return ErrNotMultiple
	}
	return result(r.all(true, behavior.ReasonImperative))
}

// CloseAll closes every item.
func (c *Controller) CloseAll() error {
	r, err := c.rootCtx()
	if err != nil {
		return err
	}
	return result(r.all(false, behavior.ReasonImperative))
}
