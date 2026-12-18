package primitive

import (
	"errors"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// ErrNotMounted is returned by a controller's calls while no component it
// was passed to is mounted.
var ErrNotMounted = errors.New("component is not mounted")

// Controller is a handle on a component's API for code outside it. Create
// one, pass it in the component's Controller field and call it from
// anywhere on the UI goroutine: the component attaches its API as it
// renders and detaches it as it unmounts, so reads before the component
// mounts return zero values and writes return ErrNotMounted. The calls go
// through the component's change callbacks and controlled-state rules, as a
// person's would, for ReasonImperative and SourceProgrammatic.
//
// Component packages wrap a Controller in their own controller type
// (StateController, OpenController); a custom component attaches its own
// API with Attach.
type Controller[API any] struct {
	api API
	ok  bool
	gen uint64
}

// Attach makes api the controller's API until cx is cleaned up. A nil
// controller ignores it; attaching again, as a second component given the
// same controller, replaces the first until either unmounts.
func (c *Controller[API]) Attach(cx *core.Scope, api API) {
	if c == nil {
		return
	}
	c.gen++
	gen := c.gen
	c.api, c.ok = api, true
	cx.Cleanup(func() {
		if c.gen == gen {
			var zero API
			c.api, c.ok = zero, false
		}
	})
}

// API returns the attached API and whether a component is mounted.
func (c *Controller[API]) API() (API, bool) {
	if c == nil {
		var zero API
		return zero, false
	}
	return c.api, c.ok
}

// Mounted reports whether a component the controller was passed to is
// mounted.
func (c *Controller[API]) Mounted() bool { return c != nil && c.ok }

// StateController is the controller of a component's main value, such as
// tabs' selected value or a number input's number.
type StateController[T any] struct {
	Controller[*State[T]]
}

// NewStateController returns a controller to pass in a component's
// Controller field.
func NewStateController[T any]() *StateController[T] { return &StateController[T]{} }

// Attach makes s the controller's state until cx is cleaned up; a nil
// controller ignores it.
func (c *StateController[T]) Attach(cx *core.Scope, s *State[T]) {
	if c != nil {
		c.Controller.Attach(cx, s)
	}
}

// Mounted reports whether a component the controller was passed to is
// mounted; false for a nil controller.
func (c *StateController[T]) Mounted() bool { return c != nil && c.Controller.Mounted() }

func (c *StateController[T]) state() (*State[T], bool) {
	if c == nil {
		return nil, false
	}
	return c.API()
}

// Value returns the component's value, tracked inside reactive
// computations, or the zero value before it mounts.
func (c *StateController[T]) Value() T {
	if s, ok := c.state(); ok {
		return s.Get()
	}
	var zero T
	return zero
}

// SetValue requests v through the component's change callback for
// ReasonImperative. It returns ErrNotMounted before the component mounts and
// ErrCanceled when the callback canceled the change or a controlled owner
// did not store it.
func (c *StateController[T]) SetValue(v T) error {
	s, ok := c.state()
	if !ok {
		return ErrNotMounted
	}
	if s.Set(v, behavior.ReasonImperative) || s.equal(s.Peek(), v) {
		return nil
	}
	return ErrCanceled
}

// OpenResult is how an overlay opened with OpenController.Open closed: the
// reason it closed for and the value the closing part or call returned (a
// Close part's ReturnValue, OpenController.Close's argument), nil when it
// was dismissed.
type OpenResult struct {
	Reason      behavior.Reason
	ReturnValue any
}

// OpenAPI is what an overlay attaches to its OpenController.
type OpenAPI interface {
	// IsOpen reports whether the overlay is open, tracked.
	IsOpen() bool
	// Payload returns the payload it was opened with, tracked.
	Payload() any
	// Open opens it with payload, calling done once as it next closes.
	Open(payload any, done func(OpenResult)) error
	// Close closes it, returning value to the Open callbacks.
	Close(value any) error
}

// OpenController is the controller of an overlay (a dialog, a popover, a
// menu, ...): it opens the overlay from outside with a payload, which
// several triggers sharing one overlay also pass, and hears how it closed.
type OpenController struct {
	Controller[OpenAPI]
}

// NewOpenController returns a controller to pass in an overlay's
// Controller field.
func NewOpenController() *OpenController { return &OpenController{} }

// Attach makes api the controller's API until cx is cleaned up; a nil
// controller ignores it.
func (c *OpenController) Attach(cx *core.Scope, api OpenAPI) {
	if c != nil {
		c.Controller.Attach(cx, api)
	}
}

// Mounted reports whether an overlay the controller was passed to is
// mounted; false for a nil controller.
func (c *OpenController) Mounted() bool { return c != nil && c.Controller.Mounted() }

func (c *OpenController) api() (OpenAPI, bool) {
	if c == nil {
		return nil, false
	}
	return c.API()
}

// IsOpen reports whether the overlay is open, tracked inside reactive
// computations; false before it mounts.
func (c *OpenController) IsOpen() bool {
	if api, ok := c.api(); ok {
		return api.IsOpen()
	}
	return false
}

// Payload returns the payload the overlay was last opened with, by Open or
// by a trigger's Payload, tracked inside reactive computations; nil before
// it mounts.
func (c *OpenController) Payload() any {
	if api, ok := c.api(); ok {
		return api.Payload()
	}
	return nil
}

// Open opens the overlay with payload for ReasonImperative and calls done,
// when non-nil, once as it next closes. Opening an open overlay switches its
// payload and keeps it open. It returns ErrNotMounted before the overlay
// mounts and ErrCanceled when its OnOpenChange canceled the open; done then
// never runs.
func (c *OpenController) Open(payload any, done func(OpenResult)) error {
	api, ok := c.api()
	if !ok {
		return ErrNotMounted
	}
	return api.Open(payload, done)
}

// Close closes the overlay for ReasonImperative, passing value to the Open
// callbacks as OpenResult.ReturnValue. Closing a closed overlay does nothing.
func (c *OpenController) Close(value any) error {
	api, ok := c.api()
	if !ok {
		return ErrNotMounted
	}
	return api.Close(value)
}
