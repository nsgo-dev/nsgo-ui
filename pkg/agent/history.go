package agent

import (
	"fmt"
	"slices"
	"strings"
)

const defaultHistoryLimit = 500

// HistoryOptions configures NewHistory.
type HistoryOptions struct {
	// Keys lists the state keys recorded; defaults to "value", "checked"
	// and "pressed". Restoring a key runs the component's set<Key> action
	// (setValue, setChecked, ...).
	Keys []string
	// Within records only the components inside the place it names: a
	// Section or a container (a tab list, a dialog, ...) by label or kind,
	// each of its words matched as in Act's "A > B" refs. Empty records
	// every component.
	Within string
	// NoCoalesce records every change as an entry of its own. By default
	// consecutive changes of one component and key with the same source and
	// reason are one entry (typing a word is one entry), except those for
	// the "itemPress" and "imperative" reasons.
	NoCoalesce bool
	// Limit caps how many entries are kept, dropping the oldest; defaults
	// to 500.
	Limit int
}

// HistoryEntry is one recorded change, or a run of coalesced ones.
type HistoryEntry struct {
	ID        int    `json:"id"`
	Ref       string `json:"ref"`
	Component string `json:"component"`
	Label     string `json:"label,omitempty"`
	Key       string `json:"key"`
	// Value is the value the change left and Previous the one before it;
	// both nil when Redacted.
	Value    any    `json:"value,omitempty"`
	Previous any    `json:"previous,omitempty"`
	Source   string `json:"source"`
	Reason   string `json:"reason,omitempty"`
	// Redacted marks a change of a secret component: its values are not
	// kept, and seeking leaves it as it is.
	Redacted bool `json:"redacted,omitempty"`
	// Reverted marks a change UndoSource put back; seeking skips it.
	Reverted bool `json:"reverted,omitempty"`
}

// Unrestored is a change Seek or UndoSource could not put back: its
// component left or is disabled, has no set<Key> action, refused the value,
// or is secret.
type Unrestored struct {
	Ref   string `json:"ref"`
	Key   string `json:"key"`
	Value any    `json:"value,omitempty"`
}

// History records the committed changes a Bridge observes, from people,
// agents and application code alike, and moves the controls back and forth
// through them. Create it with NewHistory and use it on the graph
// goroutine.
type History struct {
	b         *Bridge
	opts      HistoryOptions
	entries   []HistoryEntry
	pos       int
	nextID    int
	restoring bool
	subs      map[int]func()
	nextSub   int
	stop      func()
}

// NewHistory starts recording the changes b observes until Stop runs or
// b's scope is cleaned up.
func NewHistory(b *Bridge, opts HistoryOptions) *History {
	if len(opts.Keys) == 0 {
		opts.Keys = []string{"value", "checked", "pressed"}
	}
	if opts.Limit <= 0 {
		opts.Limit = defaultHistoryLimit
	}
	h := &History{b: b, opts: opts, subs: map[int]func(){}}
	h.stop = b.Observe(h.record)
	return h
}

// Stop ends recording and drops the subscribers; the entries stay readable.
func (h *History) Stop() {
	h.stop()
	clear(h.subs)
}

// Entries returns the recorded entries, oldest first.
func (h *History) Entries() []HistoryEntry { return slices.Clone(h.entries) }

// Position is how many entries are applied: 0 before the first, and
// len(Entries()) at the end. Seeking back lowers it; a change recorded
// then drops the entries after it.
func (h *History) Position() int { return h.pos }

// Subscribe calls fn whenever the entries or the position change, until
// stop runs.
func (h *History) Subscribe(fn func()) (stop func()) {
	if fn == nil {
		return func() {}
	}
	h.nextSub++
	id := h.nextSub
	h.subs[id] = fn
	return func() { delete(h.subs, id) }
}

// Clear forgets every entry and leaves the controls as they are.
func (h *History) Clear() {
	if len(h.entries) == 0 && h.pos == 0 {
		return
	}
	h.entries, h.pos = nil, 0
	h.notify()
}

func (h *History) notify() {
	ids := make([]int, 0, len(h.subs))
	for id := range h.subs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if fn := h.subs[id]; fn != nil {
			fn()
		}
	}
}

func (h *History) record(ch Change) {
	if h.restoring || ch.Ref == "" || !slices.Contains(h.opts.Keys, ch.Key) {
		return
	}
	if h.opts.Within != "" {
		rec := h.b.recordByID(ch.Ref)
		if rec == nil || !h.within(rec) {
			return
		}
	}
	if h.pos < len(h.entries) {
		h.entries = h.entries[:h.pos]
	}
	if n := len(h.entries); n > 0 && !h.opts.NoCoalesce {
		last := &h.entries[n-1]
		if !last.Reverted && last.Ref == ch.Ref && last.Key == ch.Key && last.Source == ch.Source &&
			last.Reason == ch.Reason && ch.Reason != "itemPress" && ch.Reason != "imperative" {
			last.Value = ch.After
			if !last.Redacted && same(last.Value, last.Previous) {
				h.entries = h.entries[:n-1]
			}
			h.pos = len(h.entries)
			h.notify()
			return
		}
	}
	h.nextID++
	h.entries = append(h.entries, HistoryEntry{
		ID:        h.nextID,
		Ref:       ch.Ref,
		Component: ch.Component,
		Label:     ch.Label,
		Key:       ch.Key,
		Value:     ch.After,
		Previous:  ch.Before,
		Source:    ch.Source,
		Reason:    ch.Reason,
		Redacted:  ch.Secret,
	})
	if len(h.entries) > h.opts.Limit {
		h.entries = slices.Delete(h.entries, 0, len(h.entries)-h.opts.Limit)
	}
	h.pos = len(h.entries)
	h.notify()
}

func (h *History) within(rec *record) bool {
	hay := strings.ToLower(strings.Join(h.b.placeNames(rec), " "))
	for _, word := range strings.Fields(strings.ToLower(h.opts.Within)) {
		if !strings.Contains(hay, word) {
			return false
		}
	}
	return true
}

// Seek moves the controls to position n, clamped to the entries: back
// through the entries after n, putting back each one's previous value, or
// forward through those up to n, putting back each one's value. Reverted
// entries are skipped. Each control is restored with its set<Key> action
// for SourceProgrammatic, so change callbacks and disabled states apply but
// Options.Allow is not asked, and restoring is not recorded; a control that
// cannot be restored does not stop the others. Seek returns the changes it
// could not put back; when none went back, the position stays.
func (h *History) Seek(n int) []Unrestored {
	n = max(0, min(n, len(h.entries)))
	if n == h.pos {
		return nil
	}
	var failed []Unrestored
	tried, restored := 0, 0
	put := func(e HistoryEntry, v any) {
		if e.Reverted {
			return
		}
		tried++
		if h.restore(e, v) {
			restored++
		} else {
			failed = append(failed, Unrestored{Ref: e.Ref, Key: e.Key, Value: v})
		}
	}
	if n < h.pos {
		for i := h.pos - 1; i >= n; i-- {
			put(h.entries[i], h.entries[i].Previous)
		}
	} else {
		for i := h.pos; i < n; i++ {
			put(h.entries[i], h.entries[i].Value)
		}
	}
	if tried > 0 && restored == 0 {
		return failed
	}
	h.pos = n
	h.notify()
	return failed
}

// UndoSource puts back the applied changes src made, such as SourceAgent's:
// each key they touched goes back to the latest value another source left
// it at, or to the value it had before the first recorded change. The
// entries stay, marked Reverted. SourceUser stands for every source of a
// person (keyboard, mouse, touch, ...). It returns the changes it could not
// put back, whose entries stay applied.
func (h *History) UndoSource(src ChangeSource) []Unrestored {
	type target struct{ ref, key string }
	var order []target
	touched := map[target][]int{}
	for i, e := range h.entries[:h.pos] {
		if e.Reverted || !sourceMatches(e.Source, src) {
			continue
		}
		t := target{e.Ref, e.Key}
		if _, ok := touched[t]; !ok {
			order = append(order, t)
		}
		touched[t] = append(touched[t], i)
	}
	if len(order) == 0 {
		return nil
	}
	var failed []Unrestored
	for _, t := range order {
		var (
			value any
			found bool
			first = -1
		)
		for i, e := range h.entries[:h.pos] {
			if e.Ref != t.ref || e.Key != t.key {
				continue
			}
			if first < 0 {
				first = i
			}
			if !e.Reverted && !sourceMatches(e.Source, src) {
				value, found = e.Value, true
			}
		}
		if !found {
			value = h.entries[first].Previous
		}
		probe := h.entries[touched[t][len(touched[t])-1]]
		if !h.restore(probe, value) {
			failed = append(failed, Unrestored{Ref: t.ref, Key: t.key, Value: value})
			continue
		}
		for _, i := range touched[t] {
			h.entries[i].Reverted = true
		}
	}
	h.notify()
	return failed
}

func sourceMatches(name string, src ChangeSource) bool {
	if name == src.String() {
		return true
	}
	if src != SourceUser {
		return false
	}
	return name != SourceAgent.String() && name != SourceProgrammatic.String()
}

// restore sets e's key on its component to v and reports whether it did.
func (h *History) restore(e HistoryEntry, v any) bool {
	if e.Redacted {
		return false
	}
	rec := h.b.recordByID(e.Ref)
	if rec == nil || isDisabled(rec.entry) {
		return false
	}
	fn, _ := setterOf(rec, e.Key)
	if fn == nil {
		return false
	}
	if cur, ok := rawState(rec)[e.Key]; ok && same(cur, v) {
		return true
	}
	var err error
	h.restoring = true
	WithSource(h.b.cx, SourceProgrammatic, func() { _, err = fn([]any{v}) })
	h.restoring = false
	if err != nil {
		return false
	}
	if cur, ok := rawState(rec)[e.Key]; ok && !same(cur, v) {
		return false
	}
	return true
}

// DescribeEntry writes e as a sentence, such as `Agent set "Project name"
// to "Atlas"`.
func (h *History) DescribeEntry(e HistoryEntry) string {
	who := upperFirst(e.Source)
	if who == "" {
		who = "Someone"
	}
	name := e.Label
	if name == "" {
		name = e.Component
	}
	what := fmt.Sprintf("%s set %q", who, name)
	if e.Key != "value" {
		what += " " + e.Key
	}
	if e.Redacted {
		what += " (redacted)"
	} else {
		what += " to " + show(e.Value)
	}
	if e.Reverted {
		what += " (undone)"
	}
	return what
}
