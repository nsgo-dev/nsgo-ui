package agent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// Meta holds inherited agent safety and section metadata for a subtree.
type Meta struct {
	Confirm  string
	Secret   bool
	Hidden   bool
	Sections []string
	// Regions lists the ProvideRegion tokens enclosing the subtree, outermost
	// first, so a container's Reveals can find the targets it holds.
	Regions []string
	// Description says more about the components of the subtree, as a
	// tooltip does about its trigger; empty when nothing describes them.
	Description func() string
	// Label names the components of the subtree that have no label of
	// their own, as a tooltip names an icon button; nil when nothing does.
	Label func() string
	// shown holds, for each of Regions, whether that pane is shown now; nil
	// for a pane always shown.
	shown []func() bool
}

// Item is one selectable option exposed by a component.
type Item struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Disabled bool   `json:"disabled,omitempty"`
}

// ActionFunc invokes one named operation on a component.
type ActionFunc func(args []any) (any, error)

// Entry describes one mounted semantic component registered with the active
// Bridge on its scope tree.
type Entry struct {
	// ID is assigned automatically when empty ("c1", "c2", ...).
	ID string
	// Kind names the component type (e.g. "button", "input", "select", "switch").
	Kind string
	// Ref optionally points to the component's primary mounted element for
	// document-order sorting and ElementOf lookups.
	Ref *core.Ref
	// Label returns the human-readable control name.
	Label func() string
	// State returns the component's current semantic state map.
	State func() map[string]any
	// Actions maps action names (e.g. "setValue", "setChecked", "press") to handlers.
	Actions map[string]ActionFunc
	// Items returns selectable options for pickers, lists, menus or tabs.
	Items func() []Item
	// Reveals attempts to open or switch this container so target becomes visible.
	Reveals func(targetID string) bool
	// Visible optionally reports whether this component is currently visible;
	// defaults to true (or mounted check when Ref is set).
	Visible func() bool
	// Disabled reports whether the control is currently disabled.
	Disabled func() bool
	// Secret marks the component's value as write-only in addition to inherited Meta.Secret.
	Secret bool
	// Closed indicates values must match one of Items.
	Closed bool
	// Confirm overrides inherited Meta.Confirm when non-empty.
	Confirm string
	// Hidden overrides inherited Meta.Hidden when true.
	Hidden bool
	// API is the component's API (a controller's, say) whose methods agents
	// call when Actions is empty: methods named Set plus a capital letter
	// become "set..." actions and those named for a default verb (Open,
	// Close, Toggle, Select, Clear, Next, Previous, First, Last, Play, Pause,
	// Show, Hide, Expand, Collapse, Increment, Decrement, Reset, Submit, Add,
	// Remove, Insert) become that verb. Arguments are converted to the
	// method's parameter types; a trailing error result fails the step.
	API any
}

// ChangeEvent is passed to EmitChange when a registered component changes state.
type ChangeEvent struct {
	Ref    string
	Kind   string
	Label  string
	Key    string
	Before any
	After  any
	Reason string
	// Source is who initiated the change; SourceUser reads the source
	// active on the scope (WithSource).
	Source ChangeSource
	// Live marks an intermediate value of an interaction still in
	// progress, such as a number stepped while its button is held; only
	// watchers in live mode (ObserveOptions.Live) receive it.
	Live bool
}

type registry struct {
	nextID    uint64
	entries   []*record
	watchers  []*watcher
	watchNext uint64
	source    ChangeSource
	// left remembers the components that unmounted, oldest first, so one
	// coming back gets its ref again and Query still lists them.
	left []*leftRecord
}

// maxLeft caps how many departed components a registry remembers.
const maxLeft = 500

type record struct {
	entry Entry
	meta  Meta
	// identity is the kind, sections and label the component registered
	// with, matched against departed components to give back their ref.
	identity string
	// last is how the component last looked to an agent.
	last Component
	// initial holds each state key's value before the first change the
	// registry saw, for the inferred "reset" verb.
	initial map[string]any
}

// leftRecord is a component that unmounted: its ref and how it last looked.
type leftRecord struct {
	identity string
	last     Component
}

type watcher struct {
	id   uint64
	fn   func(Change)
	live bool
}

var (
	registryKey = core.NewKey[*registry]("nsgo-ui/agent.registry", nil)
	metaKey     = core.NewKey[Meta]("nsgo-ui/agent.meta", Meta{})
)

func ensureRegistry(cx *core.Scope) *registry {
	if cx == nil {
		return nil
	}
	if r := registryKey.Use(cx); r != nil {
		return r
	}
	r := &registry{}
	registryKey.Provide(cx, r)
	return r
}

// MetaOf returns the inherited Meta active at cx.
func MetaOf(cx *core.Scope) Meta {
	if cx == nil {
		return Meta{}
	}
	return metaKey.Use(cx)
}

// ProvideSection pushes label onto the section path inherited by components
// registered below cx, as Section does, for containers that render their own
// root view (a toolbar, a fieldset, ...). An empty label is ignored.
func ProvideSection(cx *core.Scope, label string) {
	if label == "" {
		return
	}
	m := MetaOf(cx)
	m.Sections = append(slices.Clone(m.Sections), label)
	metaKey.Provide(cx, m)
}

// ProvideDescription describes the components registered below cx with
// desc, as a tooltip describes its trigger: agents read it as their
// "description". The nearest description wins; a nil desc is ignored.
func ProvideDescription(cx *core.Scope, desc func() string) {
	if desc == nil {
		return
	}
	m := MetaOf(cx)
	m.Description = func() string { return core.Untracked(cx, desc) }
	metaKey.Provide(cx, m)
}

// ProvideLabel names the components registered below cx that have no
// label of their own with label, as a tooltip names the icon button it is
// the name of. The nearest label wins; a nil label is ignored.
func ProvideLabel(cx *core.Scope, label func() string) {
	if label == nil {
		return
	}
	m := MetaOf(cx)
	m.Label = func() string { return core.Untracked(cx, label) }
	metaKey.Provide(cx, m)
}

// ProvideRegion marks the components registered below cx as lying inside
// token, so a container's Reveals can ask InRegion which of its panes holds a
// target. Tokens should be unique per container, such as its ref ID plus a
// pane key. While shown returns false (a collapsed or inactive pane kept
// mounted) those components count as not visible: Snapshot leaves them out
// and Act asks containers to reveal them first. shown may be nil.
func ProvideRegion(cx *core.Scope, token string, shown func() bool) {
	m := MetaOf(cx)
	m.Regions = append(slices.Clone(m.Regions), token)
	var fn func() bool
	if shown != nil {
		fn = func() bool { return core.Untracked(cx, shown) }
	}
	m.shown = append(slices.Clone(m.shown), fn)
	metaKey.Provide(cx, m)
}

// InRegion reports whether the component registered as id on cx's agent
// registry was mounted inside ProvideRegion token.
func InRegion(cx *core.Scope, id, token string) bool {
	r := registryKey.Use(cx)
	if r == nil || id == "" {
		return false
	}
	for _, rec := range r.entries {
		if rec.entry.ID == id {
			return slices.Contains(rec.meta.Regions, token)
		}
	}
	return false
}

// Register enrolls a live semantic component into cx's agent registry until cx
// is cleaned up, returning its stable Ref ID (empty if no Bridge is active on cx).
// A component given no ID that comes back after unmounting, with the same
// kind, sections and label, gets the ref it had, so an agent's refs stay
// valid across pages.
func Register(cx *core.Scope, entry Entry) string {
	r := registryKey.Use(cx)
	if r == nil {
		return ""
	}
	meta := MetaOf(cx)
	if entry.Confirm != "" {
		meta.Confirm = entry.Confirm
	}
	if entry.Secret {
		meta.Secret = true
	}
	if entry.Hidden {
		meta.Hidden = true
	}
	if named := meta.Label; named != nil {
		own := entry.Label
		entry.Label = func() string {
			if own != nil {
				if l := strings.TrimSpace(own()); l != "" {
					return l
				}
			}
			return named()
		}
	}
	label := ""
	if entry.Label != nil {
		label = strings.TrimSpace(core.Untracked(cx, entry.Label))
	}
	identity := entry.Kind + "\x00" + strings.Join(meta.Sections, "\x00") + "\x00" + label
	if entry.ID == "" {
		if i := slices.IndexFunc(r.left, func(l *leftRecord) bool { return l.identity == identity }); i >= 0 {
			entry.ID = r.left[i].last.Ref
			r.left = slices.Delete(r.left, i, i+1)
		} else {
			r.nextID++
			entry.ID = fmt.Sprintf("c%d", r.nextID)
		}
	} else {
		r.left = slices.DeleteFunc(r.left, func(l *leftRecord) bool { return l.last.Ref == entry.ID })
	}
	rec := &record{entry: entry, meta: meta, identity: identity}
	rec.last = Component{Ref: entry.ID, Component: entry.Kind, Label: label, Section: sectionOf(meta), Actions: []string{}}
	r.entries = append(r.entries, rec)
	cx.Cleanup(func() {
		r.entries = slices.DeleteFunc(r.entries, func(item *record) bool { return item == rec })
		if meta.Hidden {
			return
		}
		last := rec.last
		last.Actions, last.OffPage = []string{}, true
		last.Pending, last.Error = false, ""
		if meta.Secret || entry.Secret {
			last.State = nil
		}
		r.left = append(r.left, &leftRecord{identity: identity, last: last})
		if len(r.left) > maxLeft {
			r.left = slices.Delete(r.left, 0, len(r.left)-maxLeft)
		}
	})
	return entry.ID
}

// EmitChange publishes a semantic state transition to all Bridge.Observe
// listeners, automatically redacting Secret values and skipping Hidden scopes.
// A change of a component that is not shown at the time (inside a closed
// pane, say) is not reported either, except for "open": popups opening and
// closing always are.
func EmitChange(cx *core.Scope, ev ChangeEvent) {
	r := registryKey.Use(cx)
	if r == nil {
		return
	}
	var (
		hidden bool
		secret bool
		rec    *record
	)
	if ev.Ref != "" {
		for _, item := range r.entries {
			if item.entry.ID == ev.Ref {
				rec = item
				hidden = item.meta.Hidden
				secret = item.meta.Secret || item.entry.Secret
				break
			}
		}
	}
	if rec == nil {
		meta := MetaOf(cx)
		hidden = meta.Hidden
		secret = meta.Secret
	}
	if hidden {
		return
	}
	if rec != nil && !ev.Live {
		if rec.initial == nil {
			rec.initial = map[string]any{}
		}
		if _, ok := rec.initial[ev.Key]; !ok {
			rec.initial[ev.Key] = ev.Before
		}
	}
	if len(r.watchers) == 0 {
		return
	}
	if rec != nil && ev.Key != "open" && !shownNow(rec) {
		return
	}
	if secret {
		ev.Before = nil
		ev.After = nil
	}
	src := ev.Source
	if src == SourceUser {
		src = Source(cx)
	}
	ch := Change{
		Ref:       ev.Ref,
		Component: ev.Kind,
		Label:     ev.Label,
		Key:       ev.Key,
		Before:    ev.Before,
		After:     ev.After,
		Reason:    ev.Reason,
		Source:    src.String(),
		Secret:    secret,
		Live:      ev.Live,
	}
	for _, w := range slices.Clone(r.watchers) {
		if w.fn != nil && (w.live || !ev.Live) {
			w.fn(ch)
		}
	}
}

// shownNow reports whether rec is shown by its panes and its own Visible,
// leaving out the mounted-bounds check, which lags behind a change.
func shownNow(rec *record) bool {
	for _, shown := range rec.meta.shown {
		if shown != nil && !shown() {
			return false
		}
	}
	return rec.entry.Visible == nil || rec.entry.Visible()
}

// Confirm wraps children so any agent action inside requires human approval
// with Message.
type Confirm struct {
	Message   string
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	TestID    string
	Children  []core.Node
}

// Render implements core.Node.
func (c Confirm) Render(cx *core.Scope) core.Node {
	m := MetaOf(cx)
	m.Confirm = c.Message
	metaKey.Provide(cx, m)
	return core.View{
		Class:     c.Class,
		Style:     c.Style,
		StyleFunc: c.StyleFunc,
		TestID:    c.TestID,
		Children:  c.Children,
	}
}

// Secret wraps children so agents may write controls inside without reading
// their values in Snapshot or Observe.
type Secret struct {
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	TestID    string
	Children  []core.Node
}

// Render implements core.Node.
func (s Secret) Render(cx *core.Scope) core.Node {
	m := MetaOf(cx)
	m.Secret = true
	metaKey.Provide(cx, m)
	return core.View{
		Class:     s.Class,
		Style:     s.Style,
		StyleFunc: s.StyleFunc,
		TestID:    s.TestID,
		Children:  s.Children,
	}
}

// Hidden wraps children so they are invisible to Snapshot, Query, Act and Observe.
type Hidden struct {
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	TestID    string
	Children  []core.Node
}

// Render implements core.Node.
func (h Hidden) Render(cx *core.Scope) core.Node {
	m := MetaOf(cx)
	m.Hidden = true
	metaKey.Provide(cx, m)
	return core.View{
		Class:     h.Class,
		Style:     h.Style,
		StyleFunc: h.StyleFunc,
		TestID:    h.TestID,
		Children:  h.Children,
	}
}

// Section renders a named RoleRegion and pushes Label onto the agent section
// path so duplicate child labels can be addressed as "Section > Label".
type Section struct {
	Label     string
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	TestID    string
	Children  []core.Node
}

// Render implements core.Node.
func (s Section) Render(cx *core.Scope) core.Node {
	ProvideSection(cx, s.Label)
	return core.View{
		Role:      core.RoleRegion,
		Label:     s.Label,
		Class:     s.Class,
		Style:     s.Style,
		StyleFunc: s.StyleFunc,
		TestID:    s.TestID,
		Children:  s.Children,
	}
}

// leftRecords returns the departed components r remembers, oldest first.
func (r *registry) leftRecords() []*leftRecord {
	if r == nil {
		return nil
	}
	return r.left
}

// leftByID returns the remembered departed component with ref id, or nil.
func (r *registry) leftByID(id string) *leftRecord {
	for _, l := range r.leftRecords() {
		if l.last.Ref == id {
			return l
		}
	}
	return nil
}
