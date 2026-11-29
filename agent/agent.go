// Package agent provides a decoupled, in-process semantic runtime bridge over
// NSGo applications using only NSGo's public core.NewKey and automation APIs.
package agent

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultMaxSnapshot = 100
	defaultMaxItems    = 10
	defaultQueryLimit  = 50
)

// ErrNeedsConfirmation is returned when a step targets a component inside an
// agent.Confirm scope without approval from Options.Allow.
var ErrNeedsConfirmation = errors.New("needs confirmation")

// Options configures a Bridge.
type Options struct {
	// Allow decides whether an action may execute. When nil, actions without a
	// Confirm message are allowed and actions with a Confirm message fail with
	// ErrNeedsConfirmation.
	Allow func(ctx context.Context, action Action) (bool, error)
	// MaxSnapshot caps how many components Snapshot returns before appending a
	// trailing "more" entry; defaults to 100.
	MaxSnapshot int
	// MaxItems caps how many Items Snapshot includes inline per component;
	// defaults to 10.
	MaxItems int
}

// Component is one mounted semantic component as seen by an agent.
type Component struct {
	Ref       string `json:"ref"`
	Component string `json:"component"`
	Label     string `json:"label,omitempty"`
	Section   string `json:"section,omitempty"`
	// Description says more about the component, such as its tooltip.
	Description string         `json:"description,omitempty"`
	State       map[string]any `json:"state,omitempty"`
	Items       []Item         `json:"items,omitempty"`
	More        int            `json:"more,omitempty"`
	Confirm     string         `json:"confirm,omitempty"`
	OffPage     bool           `json:"offPage,omitempty"`
	Actions     []string       `json:"actions"`
}

// Step is one operation in an Act batch.
type Step struct {
	Ref    string `json:"ref"`
	Action string `json:"action"`
	Args   []any  `json:"args,omitempty"`
}

// Action is a resolved step passed to Options.Allow for approval.
type Action struct {
	Ref       string `json:"ref"`
	Component string `json:"component"`
	Label     string `json:"label,omitempty"`
	Action    string `json:"action"`
	Args      []any  `json:"args,omitempty"`
	Confirm   string `json:"confirm,omitempty"`
}

// Change records one semantic state mutation observed by a Bridge. Without
// live mode a watcher sees each committed value: a change outside an
// interaction, or the final value of an interaction (a number stepped while
// its button is held) once it ends.
type Change struct {
	Ref       string `json:"ref,omitempty"`
	Component string `json:"component"`
	Label     string `json:"label,omitempty"`
	Key       string `json:"key"`
	Before    any    `json:"before,omitempty"`
	After     any    `json:"after,omitempty"`
	Reason    string `json:"reason,omitempty"`
	// Source is "keyboard", "mouse", "touch", "pen", "virtual", "agent",
	// "programmatic" or, for user input of an unknown device, "user".
	Source string `json:"source"`
	// Live marks an intermediate value of an interaction still in
	// progress, reported only to watchers in live mode.
	Live bool `json:"live,omitempty"`
}

// ObserveOptions configures ObserveWith.
type ObserveOptions struct {
	// Live also reports the intermediate values of interactions in
	// progress (Change.Live), not only committed ones.
	Live bool
}

// ActError describes why an Act batch stopped.
type ActError struct {
	Step    int      `json:"step"`
	Ref     string   `json:"ref"`
	Action  string   `json:"action"`
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Matches []string `json:"matches,omitempty"`
}

func (e *ActError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("step %d (%s.%s): %s: %s", e.Step, e.Ref, e.Action, e.Code, e.Message)
}

// ActResult is returned by Bridge.Act.
type ActResult struct {
	OK      bool      `json:"ok"`
	Changes []Change  `json:"changes,omitempty"`
	Error   *ActError `json:"error,omitempty"`
}

// QueryParams filters components or paginates items inside a component.
type QueryParams struct {
	Text   string `json:"text,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Within string `json:"within,omitempty"`
	From   int    `json:"from,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// QueryResult is returned by Bridge.Query.
type QueryResult struct {
	Components []Component `json:"components,omitempty"`
	Items      []Item      `json:"items,omitempty"`
	More       int         `json:"more,omitempty"`
	Error      string      `json:"error,omitempty"`
}

// Bridge reads and operates live registered components semantically.
type Bridge struct {
	cx   *core.Scope
	reg  *registry
	opts Options
}

// New creates a Bridge and installs its per-graph registry on cx (reusing an
// existing registry if cx already has one). Call New in your root component
// before returning children so every child control registers automatically.
func New(cx *core.Scope, opts Options) *Bridge {
	if opts.MaxSnapshot <= 0 {
		opts.MaxSnapshot = defaultMaxSnapshot
	}
	if opts.MaxItems <= 0 {
		opts.MaxItems = defaultMaxItems
	}
	return &Bridge{
		cx:   cx,
		reg:  ensureRegistry(cx),
		opts: opts,
	}
}

// Scope returns the core.Scope this Bridge is attached to.
func (b *Bridge) Scope() *core.Scope { return b.cx }

// ElementOf returns the core.Ref for a component ref ID from Snapshot or
// Observe, or nil if unavailable.
func (b *Bridge) ElementOf(ref string) *core.Ref {
	for _, rec := range b.orderedRecords() {
		if rec.entry.ID == ref {
			return rec.entry.Ref
		}
	}
	return nil
}

// Observe subscribes fn to committed semantic component changes until stop
// runs or cx is cleaned up. Intermediate values of an interaction in
// progress are left out; ObserveWith reports them in live mode.
func (b *Bridge) Observe(fn func(Change)) (stop func()) {
	return b.ObserveWith(ObserveOptions{}, fn)
}

// ObserveWith subscribes fn to semantic component changes as opts says until
// stop runs or cx is cleaned up.
func (b *Bridge) ObserveWith(opts ObserveOptions, fn func(Change)) (stop func()) {
	if b.reg == nil || fn == nil {
		return func() {}
	}
	b.reg.watchNext++
	w := &watcher{id: b.reg.watchNext, fn: fn, live: opts.Live}
	b.reg.watchers = append(b.reg.watchers, w)
	remove := func() {
		b.reg.watchers = slices.DeleteFunc(b.reg.watchers, func(item *watcher) bool { return item == w })
	}
	b.cx.Cleanup(remove)
	return remove
}

// Snapshot returns the currently visible semantic components in document order.
func (b *Bridge) Snapshot() []Component {
	recs := b.orderedRecords()
	out := make([]Component, 0, min(len(recs), b.opts.MaxSnapshot))
	total := 0
	for _, rec := range recs {
		if rec.meta.Hidden || !isVisible(rec) {
			continue
		}
		total++
		if len(out) < b.opts.MaxSnapshot {
			out = append(out, b.describe(rec, false))
		}
	}
	if total > b.opts.MaxSnapshot {
		out = append(out, Component{
			Component: "more",
			More:      total - b.opts.MaxSnapshot,
			Actions:   []string{},
		})
	}
	return out
}

// Query searches components by text/kind, or paginates a component's Items when
// Within is given.
func (b *Bridge) Query(q QueryParams) QueryResult {
	limit := q.Limit
	if limit <= 0 {
		limit = defaultQueryLimit
	}
	from := max(q.From, 0)

	if q.Within != "" {
		rec, actErr := b.resolve(q.Within, false)
		if actErr != nil {
			return QueryResult{Error: actErr.Message}
		}
		if rec.entry.Items == nil {
			return QueryResult{}
		}
		all := rec.entry.Items()
		var matched []Item
		needle := strings.ToLower(strings.TrimSpace(q.Text))
		for _, it := range all {
			if needle == "" ||
				strings.Contains(strings.ToLower(it.Label), needle) ||
				strings.Contains(strings.ToLower(it.Value), needle) {
				matched = append(matched, it)
			}
		}
		if from >= len(matched) {
			return QueryResult{}
		}
		end := min(from+limit, len(matched))
		return QueryResult{
			Items: matched[from:end],
			More:  len(matched) - end,
		}
	}

	needle := strings.ToLower(strings.TrimSpace(q.Text))
	kind := strings.ToLower(strings.TrimSpace(q.Kind))
	var matched []Component
	for _, rec := range b.orderedRecords() {
		if rec.meta.Hidden {
			continue
		}
		if kind != "" && strings.ToLower(rec.entry.Kind) != kind {
			continue
		}
		comp := b.describe(rec, !isVisible(rec))
		if needle != "" {
			hay := strings.ToLower(comp.Label + " " + comp.Section + " " + comp.Component)
			if !strings.Contains(hay, needle) {
				continue
			}
		}
		matched = append(matched, comp)
	}
	if from >= len(matched) {
		return QueryResult{}
	}
	end := min(from+limit, len(matched))
	return QueryResult{
		Components: matched[from:end],
		More:       len(matched) - end,
	}
}

// Act executes steps sequentially under SourceAgent and stops on the first
// error. A step whose action finishes later (it returned a Pending) is
// waited for only when it finished before its handler returned; one still
// running stops the batch with the "pending" code, as Act cannot wait on the
// graph goroutine it runs on. ActAsync waits for it.
func (b *Bridge) Act(ctx context.Context, steps []Step) ActResult {
	var changes []Change
	stop := b.Observe(func(c Change) {
		changes = append(changes, c)
	})
	defer stop()

	for i, step := range steps {
		res, actErr := b.step(ctx, i, step)
		if actErr == nil {
			if p, ok := res.(*Pending); ok {
				if done, err := p.Done(); !done {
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

// ActAsync executes steps as Act does, but waits for each step whose action
// finishes later (it returned a Pending) before the next, reporting the
// error it finishes with as the step's failure, and calls done with the
// result on the graph goroutine. A ctx canceled while a step is waiting
// stops the batch with the "canceled" code; the action itself goes on.
func (b *Bridge) ActAsync(ctx context.Context, steps []Step, done func(ActResult)) {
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
	}
	var run func(i int)
	run = func(i int) {
		for ; i < len(steps); i++ {
			step := steps[i]
			res, actErr := b.step(ctx, i, step)
			if actErr != nil {
				finish(ActResult{Error: actErr})
				return
			}
			p, ok := res.(*Pending)
			if !ok {
				continue
			}
			if d, err := p.Done(); d {
				if err != nil {
					finish(ActResult{Error: stepError(i, step, "failed", err.Error())})
					return
				}
				continue
			}
			next := i + 1
			unwatch := context.AfterFunc(ctx, func() {
				b.cx.Post(func() {
					finish(ActResult{Error: stepError(i, step, "canceled", ctx.Err().Error())})
				})
			})
			p.Wait(func(err error) {
				unwatch()
				switch {
				case finished:
				case err != nil:
					finish(ActResult{Error: stepError(i, step, "failed", err.Error())})
				default:
					run(next)
				}
			})
			return
		}
		finish(ActResult{OK: true})
	}
	run(0)
}

func stepError(i int, step Step, code, msg string) *ActError {
	return &ActError{Step: i, Ref: step.Ref, Action: step.Action, Code: code, Message: msg}
}

// step runs one step of an Act batch and returns its action's result.
func (b *Bridge) step(ctx context.Context, i int, step Step) (any, *ActError) {
	if err := ctx.Err(); err != nil {
		return nil, stepError(i, step, "canceled", err.Error())
	}

	rec, actErr := b.resolve(step.Ref, true)
	if actErr != nil {
		actErr.Step = i
		actErr.Action = step.Action
		return nil, actErr
	}

	if !isVisible(rec) {
		b.tryReveal(rec.entry.ID)
	}

	if step.Action == "expect" {
		if err := b.checkExpect(rec, step.Args); err != nil {
			return nil, stepError(i, step, "expectation_failed", err.Error())
		}
		return nil, nil
	}

	if isDisabled(rec.entry) {
		return nil, stepError(i, step, "disabled", fmt.Sprintf("%s %q is disabled", rec.entry.Kind, labelOf(rec.entry)))
	}

	handler, actionName := lookupAction(rec.entry, step.Action)
	if handler == nil {
		return nil, stepError(i, step, "unknown_action", fmt.Sprintf("%s %q does not support action %q (available: %v)", rec.entry.Kind, labelOf(rec.entry), step.Action, actionNames(rec.entry, false)))
	}

	act := Action{
		Ref:       rec.entry.ID,
		Component: rec.entry.Kind,
		Label:     labelOf(rec.entry),
		Action:    actionName,
		Args:      step.Args,
		Confirm:   rec.meta.Confirm,
	}
	if b.opts.Allow != nil {
		ok, err := b.opts.Allow(ctx, act)
		if err != nil {
			return nil, stepError(i, step, "refused", err.Error())
		}
		if !ok {
			if rec.meta.Confirm != "" {
				return nil, stepError(i, step, "needs_confirmation", fmt.Sprintf("%s: %s", ErrNeedsConfirmation, rec.meta.Confirm))
			}
			return nil, stepError(i, step, "refused", "action was refused")
		}
	} else if rec.meta.Confirm != "" {
		return nil, stepError(i, step, "needs_confirmation", fmt.Sprintf("%s: %s", ErrNeedsConfirmation, rec.meta.Confirm))
	}

	var (
		res    any
		runErr error
	)
	WithSource(b.cx, SourceAgent, func() {
		res, runErr = handler(step.Args)
	})
	if runErr != nil {
		return nil, stepError(i, step, "failed", runErr.Error())
	}
	return res, nil
}

func (b *Bridge) orderedRecords() []*record {
	if b.reg == nil || len(b.reg.entries) == 0 {
		return nil
	}
	out := slices.Clone(b.reg.entries)
	slices.SortStableFunc(out, func(a, b *record) int {
		switch {
		case a.entry.Ref != nil && b.entry.Ref != nil && a.entry.Ref.Before(b.entry.Ref):
			return -1
		case a.entry.Ref != nil && b.entry.Ref != nil && b.entry.Ref.Before(a.entry.Ref):
			return 1
		}
		return 0
	})
	return out
}

func isVisible(rec *record) bool {
	for _, shown := range rec.meta.shown {
		if !shown() {
			return false
		}
	}
	e := rec.entry
	if e.Visible != nil {
		return e.Visible()
	}
	if e.Ref != nil {
		_, ok := e.Ref.Bounds()
		return ok
	}
	return true
}

func isDisabled(e Entry) bool {
	if e.Disabled != nil {
		return e.Disabled()
	}
	return false
}

func labelOf(e Entry) string {
	if e.Label != nil {
		return strings.TrimSpace(e.Label())
	}
	return ""
}

func sectionOf(m Meta) string {
	return strings.Join(m.Sections, " > ")
}

func descriptionOf(m Meta) string {
	if m.Description == nil {
		return ""
	}
	return m.Description()
}

func actionNames(e Entry, disabled bool) []string {
	if disabled || len(e.Actions) == 0 {
		return []string{}
	}
	names := make([]string, 0, len(e.Actions))
	for k := range e.Actions {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}

func (b *Bridge) describe(rec *record, offPage bool) Component {
	e, m := rec.entry, rec.meta
	disabled := isDisabled(e)
	var state map[string]any
	if e.State != nil {
		if raw := e.State(); len(raw) > 0 {
			state = maps.Clone(raw)
			if m.Secret || e.Secret {
				delete(state, "value")
				state["secret"] = true
			}
		}
	}
	var items []Item
	more := 0
	if e.Items != nil {
		all := e.Items()
		if len(all) > b.opts.MaxItems {
			items = slices.Clone(all[:b.opts.MaxItems])
			more = len(all) - b.opts.MaxItems
		} else if len(all) > 0 {
			items = slices.Clone(all)
		}
	}
	return Component{
		Ref:         e.ID,
		Component:   e.Kind,
		Label:       labelOf(e),
		Section:     sectionOf(m),
		Description: descriptionOf(m),
		State:       state,
		Items:       items,
		More:        more,
		Confirm:     m.Confirm,
		OffPage:     offPage,
		Actions:     actionNames(e, disabled),
	}
}

func (b *Bridge) resolve(ref string, allowHidden bool) (*record, *ActError) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, &ActError{Ref: ref, Code: "invalid_ref", Message: "empty ref"}
	}
	var candidates []*record
	for _, rec := range b.orderedRecords() {
		if rec.meta.Hidden {
			continue
		}
		if !allowHidden && !isVisible(rec) {
			continue
		}
		candidates = append(candidates, rec)
	}

	// 1. Exact ID match.
	for _, rec := range candidates {
		if rec.entry.ID == ref {
			return rec, nil
		}
	}

	// 2. Section-qualified match: "Section > Label".
	sectionFilter := ""
	targetName := ref
	if idx := strings.LastIndex(ref, ">"); idx >= 0 {
		sectionFilter = strings.ToLower(strings.TrimSpace(ref[:idx]))
		targetName = strings.TrimSpace(ref[idx+1:])
	}
	targetLower := strings.ToLower(targetName)

	matchesSection := func(rec *record) bool {
		if sectionFilter == "" {
			return true
		}
		return strings.Contains(strings.ToLower(sectionOf(rec.meta)), sectionFilter)
	}

	var exactVis, exactHid, subVis, subHid, kindVis []*record
	for _, rec := range candidates {
		if !matchesSection(rec) {
			continue
		}
		lbl := strings.ToLower(labelOf(rec.entry))
		vis := isVisible(rec)
		switch {
		case lbl != "" && lbl == targetLower:
			if vis {
				exactVis = append(exactVis, rec)
			} else {
				exactHid = append(exactHid, rec)
			}
		case lbl != "" && strings.Contains(lbl, targetLower):
			if vis {
				subVis = append(subVis, rec)
			} else {
				subHid = append(subHid, rec)
			}
		case sectionFilter == "" && strings.ToLower(rec.entry.Kind) == targetLower && vis:
			kindVis = append(kindVis, rec)
		}
	}

	pick := func(list []*record) (*record, *ActError, bool) {
		if len(list) == 1 {
			return list[0], nil, true
		}
		if len(list) > 1 {
			var names []string
			for _, rec := range list {
				names = append(names, fmt.Sprintf("%s (%s %q)", rec.entry.ID, rec.entry.Kind, labelOf(rec.entry)))
			}
			return nil, &ActError{
				Ref:     ref,
				Code:    "ambiguous",
				Message: fmt.Sprintf("ref %q matched %d components: %s", ref, len(list), strings.Join(names, ", ")),
				Matches: names,
			}, true
		}
		return nil, nil, false
	}

	for _, group := range [][]*record{exactVis, subVis, exactHid, subHid, kindVis} {
		if rec, err, done := pick(group); done {
			return rec, err
		}
	}

	var available []string
	for _, rec := range candidates {
		if isVisible(rec) {
			available = append(available, fmt.Sprintf("%s (%s %q)", rec.entry.ID, rec.entry.Kind, labelOf(rec.entry)))
		}
	}
	return nil, &ActError{
		Ref:     ref,
		Code:    "not_found",
		Message: fmt.Sprintf("no component matched %q; visible: [%s]", ref, strings.Join(available, ", ")),
	}
}

// tryReveal asks every container in document order to reveal targetID, so
// nested containers (tabs inside a tab panel, ...) each switch to the pane
// holding it.
func (b *Bridge) tryReveal(targetID string) {
	WithSource(b.cx, SourceAgent, func() {
		for _, rec := range b.orderedRecords() {
			if rec.entry.Reveals != nil {
				rec.entry.Reveals(targetID)
			}
		}
	})
}

func (b *Bridge) checkExpect(rec *record, args []any) error {
	if len(args) == 0 {
		return errors.New("expect requires an expected value")
	}
	if rec.meta.Secret || rec.entry.Secret {
		return errors.New("cannot inspect secret component value")
	}
	if rec.entry.State == nil {
		return fmt.Errorf("%s %q exposes no state", rec.entry.Kind, labelOf(rec.entry))
	}
	st := rec.entry.State()
	want := args[0]
	for _, key := range []string{"value", "checked", "open", "selected"} {
		if got, ok := st[key]; ok {
			if fmt.Sprint(got) == fmt.Sprint(want) {
				return nil
			}
			return fmt.Errorf("expected %s=%v, got %v", key, want, got)
		}
	}
	return fmt.Errorf("state %v did not match %v", st, want)
}

var actionSynonyms = map[string][]string{
	"open":   {"setOpen"},
	"close":  {"setOpen"},
	"toggle": {"setChecked", "setOpen", "press"},
	"select": {"setValue"},
}

func lookupAction(e Entry, name string) (ActionFunc, string) {
	if fn, ok := e.Actions[name]; ok {
		return fn, name
	}
	if alts, ok := actionSynonyms[name]; ok {
		for _, alt := range alts {
			if fn, ok := e.Actions[alt]; ok {
				switch name {
				case "open":
					return func(_ []any) (any, error) { return fn([]any{true}) }, alt
				case "close":
					return func(_ []any) (any, error) { return fn([]any{false}) }, alt
				default:
					return fn, alt
				}
			}
		}
	}
	return nil, ""
}
