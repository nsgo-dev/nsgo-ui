package waterfall

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Controller is a handle on a waterfall for code outside it: its embedded
// StateController reads and sets the selection, and its own methods
// expand and collapse rows and zoom and pan the Range. Pass one from
// NewController in Root.Controller. Calls go through the waterfall's change
// callbacks for ReasonImperative and return primitive.ErrNotMounted before
// it mounts.
type Controller[K comparable] struct {
	primitive.StateController[[]K]
	api primitive.Controller[*state[K]]
}

// NewController returns a Controller to pass in Root.Controller.
func NewController[K comparable]() *Controller[K] { return &Controller[K]{} }

func (c *Controller[K]) attach(s *state[K]) {
	if c == nil {
		return
	}
	c.StateController.Attach(s.cx, s.selected)
	c.api.Attach(s.cx, s)
}

func (c *Controller[K]) state() (*state[K], error) {
	if c == nil {
		return nil, primitive.ErrNotMounted
	}
	s, ok := c.api.API()
	if !ok {
		return nil, primitive.ErrNotMounted
	}
	return s, nil
}

// Expanded returns the expanded rows, tracked inside reactive
// computations; nil before the waterfall mounts.
func (c *Controller[K]) Expanded() []K {
	s, err := c.state()
	if err != nil {
		return nil
	}
	return slices.Clone(s.expanded.Get())
}

// Expand expands the rows of keys.
func (c *Controller[K]) Expand(keys ...K) error { return c.setExpanded(keys, true) }

// Collapse collapses the rows of keys.
func (c *Controller[K]) Collapse(keys ...K) error { return c.setExpanded(keys, false) }

func (c *Controller[K]) setExpanded(keys []K, open bool) error {
	s, err := c.state()
	if err != nil {
		return err
	}
	next := s.nextExpanded(keys, open)
	if slices.Equal(next, s.expanded.Peek()) {
		return nil
	}
	if !s.expanded.Set(next, behavior.ReasonImperative) {
		return primitive.ErrCanceled
	}
	return nil
}

// ExpandAll expands every branch.
func (c *Controller[K]) ExpandAll() error {
	s, err := c.state()
	if err != nil {
		return err
	}
	s.expandAll(true, behavior.ReasonImperative)
	return nil
}

// CollapseAll collapses every branch.
func (c *Controller[K]) CollapseAll() error {
	s, err := c.state()
	if err != nil {
		return err
	}
	s.expandAll(false, behavior.ReasonImperative)
	return nil
}

// Range returns the Range shown, the items' extent while none is set,
// tracked inside reactive computations.
func (c *Controller[K]) Range() Range {
	s, err := c.state()
	if err != nil {
		return Range{}
	}
	return s.currentRange()
}

// SetRange shows r; the zero Range shows the items' extent.
func (c *Controller[K]) SetRange(r Range) error {
	s, err := c.state()
	if err != nil {
		return err
	}
	return s.request(r)
}

// Fit shows the items' extent.
func (c *Controller[K]) Fit() error { return c.SetRange(Range{}) }

// ZoomBy shows factor times less of the axis (more when below 1), keeping
// the time at where it is.
func (c *Controller[K]) ZoomBy(factor, at float64) error {
	s, err := c.state()
	if err != nil {
		return err
	}
	return s.zoom(factor, at)
}

// Zoom is ZoomBy around the middle of the Range.
func (c *Controller[K]) Zoom(factor float64) error { return c.ZoomBy(factor, math.NaN()) }

// PanBy moves the Range by delta, toward later times when positive.
func (c *Controller[K]) PanBy(delta float64) error {
	s, err := c.state()
	if err != nil {
		return err
	}
	return s.pan(delta)
}

// RowCount returns how many rows show, tracked inside reactive
// computations.
func (c *Controller[K]) RowCount() int {
	s, err := c.state()
	if err != nil {
		return 0
	}
	return len(s.rows.Get())
}

// RowIndex returns the row of key among the visible rows, from 0, or -1
// while it does not show. Tracked.
func (c *Controller[K]) RowIndex(key K) int {
	s, err := c.state()
	if err != nil {
		return -1
	}
	return s.rowIndex(key)
}

// Reveal expands the ancestors of key and scrolls its row into view.
func (c *Controller[K]) Reveal(key K) error {
	s, err := c.state()
	if err != nil {
		return err
	}
	d := core.Untracked(s.cx, s.data.Get)
	if !d.coll.Has(key) {
		return nil
	}
	if anc := d.coll.Ancestors(key); len(anc) > 0 {
		next := s.nextExpanded(anc, true)
		if !slices.Equal(next, s.expanded.Peek()) && !s.expanded.Set(next, behavior.ReasonImperative) {
			return primitive.ErrCanceled
		}
	}
	if i := core.Untracked(s.cx, func() int { return s.rowIndex(key) }); i >= 0 {
		s.virt.ScrollToIndex(i, core.ScrollAlignNearest, false)
	}
	return nil
}
