package agent

// Pending is the result an ActionFunc returns for an action that finishes
// after the handler returns, such as a button whose OnAction saves in the
// background. ActAsync waits for it before the next step and reports the
// error it finishes with as the step's failure; Act reports one that is still
// running with the "pending" code. Create one with NewPending and finish it
// once, on the graph goroutine.
type Pending struct {
	done    bool
	err     error
	waiters []func(error)
}

// NewPending returns a Pending and the func that finishes it with err, nil
// when the action succeeded. Finishing it again does nothing.
func NewPending() (*Pending, func(err error)) {
	p := &Pending{}
	return p, p.finish
}

func (p *Pending) finish(err error) {
	if p.done {
		return
	}
	p.done, p.err = true, err
	waiters := p.waiters
	p.waiters = nil
	for _, fn := range waiters {
		fn(err)
	}
}

// Done reports whether the action finished, and the error it finished with.
func (p *Pending) Done() (bool, error) { return p.done, p.err }

// Wait calls fn with the action's error once it finishes, at once when it
// already has.
func (p *Pending) Wait(fn func(error)) {
	if p.done {
		fn(p.err)
		return
	}
	p.waiters = append(p.waiters, fn)
}
