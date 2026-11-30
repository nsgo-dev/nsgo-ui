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
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultMaxSnapshot  = 100
	defaultMaxItems     = 10
	defaultQueryLimit   = 50
	defaultAllowTimeout = 5 * time.Minute
	// maxRevealPlaces caps how many closed places (tabs, sections, popups)
	// one step opens to reach its target.
	maxRevealPlaces = 24
)

// ErrNeedsConfirmation is returned when a step targets a component inside an
// agent.Confirm scope without approval from Options.Allow.
var ErrNeedsConfirmation = errors.New("needs a person")

// Options configures a Bridge.
type Options struct {
	// Allow decides whether a step may run, before it changes anything. It
	// is asked about every step but "expect", and about every closed place
	// (a tab, a section, a popup) a step opens to reach its target, as an
	// Action named "reveal". Action.Confirm carries the message of an
	// agent.Confirm the target is in: answering true without reading it
	// approves for the person. A false or an error refuses the step and
	// stops the batch with ok false; earlier steps stay applied.
	//
	// Act and the MCP tools ask on the graph goroutine, so there Allow must
	// answer without waiting for the interface. ActAsync asks on a
	// goroutine of its own, so Allow may wait for a person to answer in the
	// app (it touches the graph through cx.Post). Either way ctx ends after
	// AllowTimeout and the step fails with the "timeout" code.
	//
	// When nil, steps are allowed except those on a component inside an
	// agent.Confirm, which fail with ErrNeedsConfirmation.
	Allow func(ctx context.Context, action Action) (bool, error)
	// AllowTimeout caps how long Allow may take to answer; defaults to 5
	// minutes.
	AllowTimeout time.Duration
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
	// Pending marks a component whose action is still running, and Error
	// is the message of the one that last failed.
	Pending bool   `json:"pending,omitempty"`
	Error   string `json:"error,omitempty"`
	// Disabled marks a component that takes no actions now.
	Disabled bool `json:"disabled,omitempty"`
	// OffPage marks a component that is not shown: inside a closed place,
	// or one that left and is remembered as it last looked.
	OffPage bool     `json:"offPage,omitempty"`
	Actions []string `json:"actions"`
}

// Step is one operation in an Act batch.
type Step struct {
	Ref    string `json:"ref"`
	Action string `json:"action"`
	Args   []any  `json:"args,omitempty"`
}

// Action is a resolved step passed to Options.Allow for approval: Ref is
// the target's ref even when the step named it by label.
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
	// Secret marks a change of a secret component, whose Before and After
	// are left out.
	Secret bool `json:"secret,omitempty"`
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

// ActError describes why an Act batch stopped. Code is one of
// "invalid_ref", "not_found", "gone" (the component left), "ambiguous"
// (Matches lists the candidate refs), "disabled", "unknown_action",
// "invalid_args", "out_of_range", "not_applied" (a set did not take),
// "no_change" (a step such as increment could not move),
// "expectation_failed", "needs_confirmation", "refused", "timeout",
// "canceled", "failed" and "pending".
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
// Results come in pages of Limit (50 by default); From skips that many to
// read the next page.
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
	// queue holds the ActAsync batches waiting for the running one.
	queue   []func()
	running bool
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
	if opts.AllowTimeout <= 0 {
		opts.AllowTimeout = defaultAllowTimeout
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

// Snapshot returns the currently visible semantic components in document
// order, at most Options.MaxSnapshot (100) of them and then a "more" entry
// counting the rest, which Query reaches.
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
			Ref:       "more",
			Component: "more",
			More:      total - b.opts.MaxSnapshot,
			Actions:   []string{},
		})
	}
	return out
}

// Query searches components by text/kind, or paginates a component's Items when
// Within is given. Components that are not shown, and those that left and
// are remembered as they last looked, come with OffPage set.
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
	for _, l := range b.reg.leftRecords() {
		comp := l.last
		if kind != "" && strings.ToLower(comp.Component) != kind {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(comp.Label+" "+comp.Section+" "+comp.Component), needle) {
			continue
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
		if shown != nil && !shown() {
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
	if disabled {
		return []string{}
	}
	actions := actionsOf(e)
	names := make([]string, 0, len(actions))
	for k := range actions {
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
	comp := Component{
		Ref:         e.ID,
		Component:   e.Kind,
		Label:       labelOf(e),
		Section:     sectionOf(m),
		Description: descriptionOf(m),
		State:       state,
		Items:       items,
		More:        more,
		Confirm:     m.Confirm,
		Disabled:    disabled,
		OffPage:     offPage,
		Actions:     actionNames(e, disabled || offPage),
	}
	if p, _ := state["pending"].(bool); p {
		comp.Pending = true
	}
	if msg, _ := state["error"].(string); msg != "" {
		comp.Error = msg
	}
	rec.last = comp
	return comp
}
