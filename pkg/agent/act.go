package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// plan is one step of an Act batch resolved on the graph goroutine: its
// target, its action, the closed places to open on the way and what
// Options.Allow is asked before anything changes.
type plan struct {
	i      int
	step   Step
	rec    *record
	run    ActionFunc // nil for "expect"
	name   string     // the action run, such as setOpen for "open"
	places []*record  // closed containers holding the target, outermost first
	asks   []Action
}

// Act executes steps sequentially under SourceAgent and stops on the first
// error. The steps are checked first: a step without an action, or an
// expect step without its value, fails the batch before any step runs.
// Options.Allow is asked about each step on the graph goroutine. A step
// whose action finishes later (it returned a Pending) is waited for only
// when it finished before its handler returned; one still running stops the
// batch with the "pending" code, as Act cannot wait on the graph goroutine
// it runs on. ActAsync waits for it, and for an Allow waiting for a person.
func (b *Bridge) Act(ctx context.Context, steps []Step) ActResult {
	var changes []Change
	stop := b.Observe(func(c Change) {
		changes = append(changes, c)
	})
	defer stop()

	if actErr := validateSteps(steps); actErr != nil {
		return ActResult{Error: actErr}
	}
	for i, step := range steps {
		p, actErr := b.prepare(ctx, i, step)
		if actErr == nil {
			actErr = b.approve(ctx, p)
		}
		var res any
		if actErr == nil {
			res, actErr = b.execute(ctx, p)
		}
		if actErr == nil {
			if pend, ok := res.(*Pending); ok {
				if done, err := pend.Done(); !done {
					actErr = stepError(i, step, "pending", "action is still running; read its pending and error states in a snapshot, or use ActAsync")
				} else if err != nil {
					actErr = stepError(i, step, "failed", err.Error())
				}
			}
		}
		if actErr != nil {
			return ActResult{OK: false, Changes: changes, Error: actErr}
		}
	}
	return ActResult{OK: true, Changes: changes}
}

// ActAsync executes steps as Act does, but asks Options.Allow on a
// goroutine of its own, so it may wait for a person, and waits for each step
// whose action finishes later (it returned a Pending) before the next,
// reporting the error it finishes with as the step's failure. It calls done
// with the result on the graph goroutine. Batches run one at a time in call
// order: one started while another waits starts once it finishes. A ctx
// canceled while a step waits stops the batch with the "canceled" code; an
// action already running goes on.
func (b *Bridge) ActAsync(ctx context.Context, steps []Step, done func(ActResult)) {
	start := func() { b.actAsync(ctx, steps, done) }
	if b.running {
		b.queue = append(b.queue, start)
		return
	}
	start()
}

func (b *Bridge) actAsync(ctx context.Context, steps []Step, done func(ActResult)) {
	b.running = true
	var changes []Change
	stop := b.Observe(func(c Change) {
		changes = append(changes, c)
	})
	finished := false
	finish := func(res ActResult) {
		if finished {
			return
		}
		finished = true
		stop()
		res.Changes = changes
		if done != nil {
			done(res)
		}
		b.running = false
		if len(b.queue) > 0 {
			next := b.queue[0]
			b.queue = b.queue[1:]
			next()
		}
	}
	if actErr := validateSteps(steps); actErr != nil {
		finish(ActResult{Error: actErr})
		return
	}
	var run func(i int)
	run = func(i int) {
		if finished {
			return
		}
		if i >= len(steps) {
			finish(ActResult{OK: true})
			return
		}
		step := steps[i]
		p, actErr := b.prepare(ctx, i, step)
		if actErr != nil {
			finish(ActResult{Error: actErr})
			return
		}
		b.approveAsync(ctx, p, func(actErr *ActError) {
			if finished {
				return
			}
			if actErr != nil {
				finish(ActResult{Error: actErr})
				return
			}
			res, actErr := b.execute(ctx, p)
			if actErr != nil {
				finish(ActResult{Error: actErr})
				return
			}
			pend, ok := res.(*Pending)
			if !ok {
				run(i + 1)
				return
			}
			if d, err := pend.Done(); d {
				if err != nil {
					finish(ActResult{Error: stepError(i, step, "failed", err.Error())})
					return
				}
				run(i + 1)
				return
			}
			unwatch := context.AfterFunc(ctx, func() {
				b.cx.Post(func() {
					finish(ActResult{Error: stepError(i, step, "canceled", ctx.Err().Error())})
				})
			})
			pend.Wait(func(err error) {
				unwatch()
				switch {
				case finished:
				case err != nil:
					finish(ActResult{Error: stepError(i, step, "failed", err.Error())})
				default:
					run(i + 1)
				}
			})
		})
	}
	run(0)
}

func stepError(i int, step Step, code, msg string) *ActError {
	return &ActError{Step: i, Ref: step.Ref, Action: step.Action, Code: code, Message: msg}
}

// validateSteps checks the shape of a batch before any step runs.
func validateSteps(steps []Step) *ActError {
	for i, step := range steps {
		action := strings.TrimSpace(step.Action)
		switch {
		case action == "":
			return stepError(i, step, "invalid_args", fmt.Sprintf("steps[%d] has no action. No step ran.", i))
		case len(step.Args) == 0 && action == "expect":
			return stepError(i, step, "invalid_args", fmt.Sprintf("steps[%d] (%s) needs a value in args. No step ran.", i, action))
		}
	}
	return nil
}

// isSetter reports whether action is "set" plus a capital letter.
func isSetter(action string) bool {
	return len(action) > 3 && strings.HasPrefix(action, "set") && action[3] >= 'A' && action[3] <= 'Z'
}

// prepare resolves step on the graph goroutine without changing anything.
func (b *Bridge) prepare(ctx context.Context, i int, step Step) (*plan, *ActError) {
	if err := ctx.Err(); err != nil {
		return nil, stepError(i, step, "canceled", err.Error())
	}
	rec, actErr := b.resolve(step.Ref, true)
	if actErr != nil {
		actErr.Step = i
		actErr.Action = step.Action
		return nil, actErr
	}
	p := &plan{i: i, step: step, rec: rec}
	if step.Action == "expect" {
		return p, nil
	}
	if isDisabled(rec.entry) {
		return nil, stepError(i, step, "disabled", fmt.Sprintf("%s is disabled", nameOf(rec)))
	}
	p.run, p.name = lookupAction(rec, step.Action)
	if p.run == nil {
		return nil, stepError(i, step, "unknown_action", fmt.Sprintf("%s %q does not support action %q (available: %v)", rec.entry.Kind, labelOf(rec.entry), step.Action, actionNames(rec.entry, false)))
	}
	if msg := checkRange(rec, p.name, step.Args); msg != "" {
		return nil, stepError(i, step, "out_of_range", msg)
	}
	if !shownNow(rec) {
		p.places = b.closedPlaces(rec)
		if len(p.places) > maxRevealPlaces {
			return nil, stepError(i, step, "unreachable", fmt.Sprintf("%s is behind %d closed places; at most %d are opened for one step", nameOf(rec), len(p.places), maxRevealPlaces))
		}
	}
	for _, place := range p.places {
		p.asks = append(p.asks, Action{
			Ref:       place.entry.ID,
			Component: place.entry.Kind,
			Label:     labelOf(place.entry),
			Action:    "reveal",
			Args:      []any{rec.entry.ID},
			Confirm:   place.meta.Confirm,
		})
	}
	p.asks = append(p.asks, Action{
		Ref:       rec.entry.ID,
		Component: rec.entry.Kind,
		Label:     labelOf(rec.entry),
		Action:    p.name,
		Args:      step.Args,
		Confirm:   rec.meta.Confirm,
	})
	return p, nil
}

// approve asks Options.Allow about p on the calling goroutine.
func (b *Bridge) approve(ctx context.Context, p *plan) *ActError {
	for _, act := range p.asks {
		if b.opts.Allow == nil {
			if act.Confirm != "" {
				return stepError(p.i, p.step, "needs_confirmation", needsPerson(act))
			}
			continue
		}
		actx, cancel := context.WithTimeout(ctx, b.opts.AllowTimeout)
		ok, err := b.opts.Allow(actx, act)
		actErr := b.answer(ctx, actx, p, act, ok, err)
		cancel()
		if actErr != nil {
			return actErr
		}
	}
	return nil
}

// approveAsync asks Options.Allow about p on a goroutine of its own and
// calls done on the graph goroutine; at once when there is no Allow.
func (b *Bridge) approveAsync(ctx context.Context, p *plan, done func(*ActError)) {
	if b.opts.Allow == nil {
		done(b.approve(ctx, p))
		return
	}
	allow, timeout := b.opts.Allow, b.opts.AllowTimeout
	go func() {
		var actErr *ActError
		for _, act := range p.asks {
			actx, cancel := context.WithTimeout(ctx, timeout)
			type answer struct {
				ok  bool
				err error
			}
			ch := make(chan answer, 1)
			go func() {
				ok, err := allow(actx, act)
				ch <- answer{ok, err}
			}()
			var a answer
			select {
			case a = <-ch:
			case <-actx.Done():
				a.err = actx.Err()
			}
			actErr = b.answer(ctx, actx, p, act, a.ok, a.err)
			cancel()
			if actErr != nil {
				break
			}
		}
		b.cx.Post(func() { done(actErr) })
	}()
}

// answer turns Allow's answer about act into p's failure, or nil.
func (b *Bridge) answer(ctx, actx context.Context, p *plan, act Action, ok bool, err error) *ActError {
	switch {
	case ctx.Err() != nil:
		return stepError(p.i, p.step, "canceled", ctx.Err().Error())
	case errors.Is(actx.Err(), context.DeadlineExceeded) && (err != nil || !ok):
		return stepError(p.i, p.step, "timeout", fmt.Sprintf("no answer about %s within %s", describeAction(act), b.opts.AllowTimeout))
	case err != nil:
		return stepError(p.i, p.step, "refused", err.Error())
	case !ok:
		return stepError(p.i, p.step, "refused", saidNo(act))
	}
	return nil
}

func describeAction(act Action) string {
	name := act.Label
	if name == "" {
		name = act.Component
	}
	return fmt.Sprintf("%s on %s (%s)", act.Action, name, act.Ref)
}

func needsPerson(act Action) string {
	verb := "change"
	switch act.Action {
	case "press", "confirm", "activate", "run":
		verb = "press"
	case "reveal":
		verb = "open"
	}
	name := act.Label
	if name == "" {
		name = act.Component
	}
	return fmt.Sprintf("%s: %q. Ask them to %s %q themselves.", ErrNeedsConfirmation, act.Confirm, verb, name)
}

func saidNo(act Action) string {
	if act.Confirm != "" {
		return fmt.Sprintf("the person said no to %q", act.Confirm)
	}
	return "the person said no to " + describeAction(act)
}

// execute runs an approved p on the graph goroutine.
func (b *Bridge) execute(ctx context.Context, p *plan) (any, *ActError) {
	if err := ctx.Err(); err != nil {
		return nil, stepError(p.i, p.step, "canceled", err.Error())
	}
	rec := p.rec
	if p.run == nil {
		if err := b.checkExpect(rec, p.step.Args); err != nil {
			return nil, stepError(p.i, p.step, "expectation_failed", err.Error())
		}
		return nil, nil
	}
	if !shownNow(rec) || !isVisible(rec) {
		b.reveal(p)
	}
	before := rawState(rec)
	var (
		res    any
		runErr error
	)
	WithSource(b.cx, SourceAgent, func() {
		res, runErr = p.run(p.step.Args)
	})
	if runErr != nil {
		return nil, stepError(p.i, p.step, "failed", runErr.Error())
	}
	if code, msg := verify(rec, p.step, p.name, before, res); code != "" {
		return nil, stepError(p.i, p.step, code, msg)
	}
	return res, nil
}

// reveal opens the closed places holding p's target, outermost first and
// again while one more opens, then asks every container in document order,
// for targets no place was found for.
func (b *Bridge) reveal(p *plan) {
	target := p.rec.entry.ID
	WithSource(b.cx, SourceAgent, func() {
		for round := 0; round < maxRevealPlaces && len(p.places) > 0 && !shownNow(p.rec); round++ {
			opened := false
			for _, place := range p.places {
				if place.entry.Reveals != nil && place.entry.Reveals(target) {
					opened = true
				}
			}
			if !opened {
				break
			}
		}
		if shownNow(p.rec) && len(p.places) > 0 {
			return
		}
		for _, rec := range b.orderedRecords() {
			if rec.entry.Reveals != nil {
				rec.entry.Reveals(target)
			}
		}
	})
}

// closedPlaces returns the registered containers holding rec in a pane
// that is not shown, outermost first.
func (b *Bridge) closedPlaces(rec *record) []*record {
	var out []*record
	for i, token := range rec.meta.Regions {
		if i < len(rec.meta.shown) && (rec.meta.shown[i] == nil || rec.meta.shown[i]()) {
			continue
		}
		place := b.recordByID(placeID(token))
		if place != nil && place != rec && !containsRecord(out, place) {
			out = append(out, place)
		}
	}
	return out
}

func containsRecord(list []*record, rec *record) bool {
	for _, item := range list {
		if item == rec {
			return true
		}
	}
	return false
}

// placeID returns the ref of the container a ProvideRegion token names: the
// part before its NUL byte.
func placeID(token string) string {
	id, _, _ := strings.Cut(token, "\x00")
	return id
}

func (b *Bridge) recordByID(id string) *record {
	if b.reg == nil || id == "" {
		return nil
	}
	for _, rec := range b.reg.entries {
		if rec.entry.ID == id {
			return rec
		}
	}
	return nil
}
