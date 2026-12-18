package tree

import (
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
)

// Controller is a handle on a tree for code outside it: its embedded
// StateController reads and sets the selection, and its own methods expand,
// collapse, reveal and check items. Pass one from NewController in
// Root.Controller. Calls go through the tree's change callbacks for
// ReasonImperative and return primitive.ErrNotMounted before the tree
// mounts.
type Controller[K comparable] struct {
	primitive.StateController[[]K]
	tree primitive.Controller[*state[K]]
}

// NewController returns a Controller to pass in Root.Controller.
func NewController[K comparable]() *Controller[K] { return &Controller[K]{} }

func (c *Controller[K]) attach(s *state[K]) {
	if c == nil {
		return
	}
	c.StateController.Attach(s.cx, s.set.State)
	c.tree.Attach(s.cx, s)
}

func (c *Controller[K]) state() (*state[K], error) {
	if c == nil {
		return nil, primitive.ErrNotMounted
	}
	s, ok := c.tree.API()
	if !ok {
		return nil, primitive.ErrNotMounted
	}
	return s, nil
}

// Expanded returns the expanded items, tracked inside reactive
// computations; nil before the tree mounts.
func (c *Controller[K]) Expanded() []K {
	s, err := c.state()
	if err != nil {
		return nil
	}
	return slices.Clone(s.expanded.Get())
}

// ExpandAll expands every branch, leaving out the items whose children are
// still to load, which would load them all.
func (c *Controller[K]) ExpandAll() error {
	s, err := c.state()
	if err != nil {
		return err
	}
	return s.expandAll(true, behavior.ReasonImperative)
}

// CollapseAll collapses every branch.
func (c *Controller[K]) CollapseAll() error {
	s, err := c.state()
	if err != nil {
		return err
	}
	return s.expandAll(false, behavior.ReasonImperative)
}

// Reveal expands the ancestors of the item key and scrolls it into view.
func (c *Controller[K]) Reveal(key K) error {
	s, err := c.state()
	if err != nil {
		return err
	}
	return s.reveal(key, behavior.ReasonImperative)
}

// Checked returns the checked items, tracked inside reactive computations;
// nil before the tree mounts or when it is not Checkable.
func (c *Controller[K]) Checked() []K {
	s, err := c.state()
	if err != nil || s.checked == nil {
		return nil
	}
	return slices.Clone(s.checked.Get())
}

// SetChecked requests keys as the checked items, as they are: it does not
// spread through CheckStrategy.
func (c *Controller[K]) SetChecked(keys []K) error {
	s, err := c.state()
	if err != nil {
		return err
	}
	return s.setChecked(keys, behavior.ReasonImperative)
}
