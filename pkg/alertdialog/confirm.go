package alertdialog

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Request is a confirmation Confirmer.Confirm asks for.
type Request struct {
	// Title names the dialog and asks the question, Description says more.
	Title, Description string
	// ConfirmLabel and CancelLabel are the Action and Cancel parts' texts;
	// "OK" and "Cancel" when empty, as the Request a Confirmations'
	// Dialog gets them.
	ConfirmLabel, CancelLabel string
	// OnConfirm, when set, is the Action part's OnAction: the dialog stays
	// open, the Action pending, until it finishes, and confirms only once it
	// succeeds.
	OnConfirm primitive.AsyncAction
}

// Confirmer queues the confirmations an app asks for from anywhere, such as
// "Delete 3 files?", and shows them one at a time in its Confirmations:
// the next one opens once the one before has closed. Create one with
// NewConfirmer where the app starts and pass it to a Confirmations and to
// the code that asks.
type Confirmer struct {
	cx      *core.Scope
	ctrl    *Controller
	queue   *core.Signal[[]*entry]
	current *core.Signal[*entry]
}

type entry struct {
	req  Request
	done func(bool)
}

// NewConfirmer returns an empty Confirmer owned by cx.
func NewConfirmer(cx *core.Scope) *Confirmer {
	return &Confirmer{
		cx:      cx,
		ctrl:    NewController(),
		queue:   core.NewSignalFunc(cx, []*entry(nil), func(a, b []*entry) bool { return false }),
		current: core.NewSignal[*entry](cx, nil),
	}
}

// Confirm queues req and calls done, when non-nil, once it closes: with
// true when the person confirmed with the Action part (after its OnConfirm
// succeeded), false when they canceled with the Cancel part, a Close part
// or Escape. It opens at once when no other confirmation shows and its
// Confirmations is mounted, else after those before it.
func (c *Confirmer) Confirm(req Request, done func(confirmed bool)) {
	if req.ConfirmLabel == "" {
		req.ConfirmLabel = "OK"
	}
	if req.CancelLabel == "" {
		req.CancelLabel = "Cancel"
	}
	c.cx.Untrack(func() {
		c.queue.Update(func(q []*entry) []*entry { return append(q, &entry{req, done}) })
	})
	c.next()
}

// Waiting returns how many confirmations wait behind the one showing,
// tracked inside reactive computations.
func (c *Confirmer) Waiting() int { return len(c.queue.Get()) }

// Showing reports whether a confirmation shows, tracked.
func (c *Confirmer) Showing() bool { return c.current.Get() != nil }

// next opens the first queued confirmation when none shows and the
// Confirmations is mounted.
func (c *Confirmer) next() {
	if c.current.GetUntracked() != nil || !c.ctrl.Mounted() {
		return
	}
	q := c.queue.GetUntracked()
	if len(q) == 0 {
		return
	}
	e := q[0]
	c.cx.Batch(func() {
		c.queue.Set(q[1:])
		c.current.Set(e)
	})
	err := c.ctrl.Open(e, func(res Result) {
		if e.done != nil {
			e.done(res.Reason == behavior.ReasonSelect)
		}
	})
	if err != nil {
		c.current.Set(nil)
		if e.done != nil {
			e.done(false)
		}
		c.cx.Post(c.next)
	}
}

// Confirmations shows its Confirmer's confirmations, one at a time, as an
// alert dialog named by the request's Title: mount one where the app's
// overlays go. Agents see it as any alert dialog, confirming or canceling
// the one showing.
type Confirmations struct {
	Confirmer *Confirmer
	// Dialog lays out the request showing as the dialog's parts: a Backdrop
	// and a Content holding a Title, a Description, a Cancel and an Action
	// whose OnAction is req.OnConfirm. DefaultConfirmation when nil.
	Dialog func(cx *core.Scope, req Request) core.Node
	// Confirm requires a person to approve every agent action on the
	// dialogs, with this message, when non-empty.
	Confirm string
}

// Render implements core.Node.
func (s Confirmations) Render(cx *core.Scope) core.Node {
	c := s.Confirmer
	render := s.Dialog
	if render == nil {
		render = DefaultConfirmation
	}
	cx.Post(c.next)
	return Root{
		LabelFunc: func() string {
			if e := c.current.Get(); e != nil {
				return e.req.Title
			}
			return "Confirm"
		},
		Controller: c.ctrl,
		Confirm:    s.Confirm,
		OnOpenChangeComplete: func(open bool) {
			if !open {
				c.current.Set(nil)
				c.cx.Post(c.next)
			}
		},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			e := c.current.Get()
			if e == nil {
				return core.Group(nil)
			}
			return render(cx, e.req)
		})},
	}
}

// DefaultConfirmation lays out req without styles: a Backdrop and a
// Content holding its Title, its Description, a Cancel and an Action.
func DefaultConfirmation(cx *core.Scope, req Request) core.Node {
	body := []core.Node{Title{View: core.View{Children: []core.Node{core.Text{Content: req.Title}}}}}
	if req.Description != "" {
		body = append(body, Description{View: core.View{Children: []core.Node{core.Text{Content: req.Description}}}})
	}
	body = append(body,
		Cancel{View: core.View{Children: []core.Node{core.Text{Content: req.CancelLabel}}}},
		Action{View: core.View{Children: []core.Node{core.Text{Content: req.ConfirmLabel}}}, OnAction: req.OnConfirm},
	)
	return core.Group{Backdrop{}, Content{View: core.View{Children: body}}}
}
