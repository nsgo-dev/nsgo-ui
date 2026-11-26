package agent

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// ChangeSource reports what initiated a component state change.
type ChangeSource uint8

const (
	// SourceUser is direct user input.
	SourceUser ChangeSource = iota
	// SourceAgent is an action executed through Bridge.Act.
	SourceAgent
	// SourceProgrammatic is an imperative change initiated by application code.
	SourceProgrammatic
)

func (s ChangeSource) String() string {
	switch s {
	case SourceAgent:
		return "agent"
	case SourceProgrammatic:
		return "programmatic"
	default:
		return "user"
	}
}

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
	shown       []func() bool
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
	Source ChangeSource
}

type registry struct {
	nextID    uint64
	entries   []*record
	watchers  []*watcher
	watchNext uint64
	source    ChangeSource
}

type record struct {
	entry Entry
	meta  Meta
}

type watcher struct {
	id uint64
	fn func(Change)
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

// Source returns the active ChangeSource on cx's agent registry.
func Source(cx *core.Scope) ChangeSource {
	if r := registryKey.Use(cx); r != nil {
		return r.source
	}
	return SourceUser
}

// WithSource runs fn with cx's ChangeSource temporarily set to src.
func WithSource(cx *core.Scope, src ChangeSource, fn func()) {
	r := registryKey.Use(cx)
	if r == nil {
		fn()
		return
	}
	prev := r.source
	r.source = src
	defer func() { r.source = prev }()
	fn()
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

// ProvideRegion marks the components registered below cx as lying inside
// token, so a container's Reveals can ask InRegion which of its panes holds a
// target. Tokens should be unique per container, such as its ref ID plus a
// pane key. While shown returns false (a collapsed or inactive pane kept
// mounted) those components count as not visible: Snapshot leaves them out
// and Act asks containers to reveal them first. shown may be nil.
func ProvideRegion(cx *core.Scope, token string, shown func() bool) {
	m := MetaOf(cx)
	m.Regions = append(slices.Clone(m.Regions), token)
	if shown != nil {
		m.shown = append(slices.Clone(m.shown), func() bool { return core.Untracked(cx, shown) })
	}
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
func Register(cx *core.Scope, entry Entry) string {
	r := registryKey.Use(cx)
	if r == nil {
		return ""
	}
	if entry.ID == "" {
		r.nextID++
		entry.ID = fmt.Sprintf("c%d", r.nextID)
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
	rec := &record{entry: entry, meta: meta}
	r.entries = append(r.entries, rec)
	cx.Cleanup(func() {
		r.entries = slices.DeleteFunc(r.entries, func(item *record) bool { return item == rec })
	})
	return entry.ID
}

// EmitChange publishes a semantic state transition to all Bridge.Observe
// listeners, automatically redacting Secret values and skipping Hidden scopes.
func EmitChange(cx *core.Scope, ev ChangeEvent) {
	r := registryKey.Use(cx)
	if r == nil || len(r.watchers) == 0 {
		return
	}
	var (
		hidden bool
		secret bool
		found  bool
	)
	if ev.Ref != "" {
		for _, rec := range r.entries {
			if rec.entry.ID == ev.Ref {
				found = true
				hidden = rec.meta.Hidden
				secret = rec.meta.Secret || rec.entry.Secret
				break
			}
		}
	}
	if !found {
		meta := MetaOf(cx)
		hidden = meta.Hidden
		secret = meta.Secret
	}
	if hidden {
		return
	}
	if secret {
		ev.Before = nil
		ev.After = nil
	}
	src := ev.Source
	if src == 0 {
		src = r.source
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
	}
	for _, w := range slices.Clone(r.watchers) {
		if w.fn != nil {
			w.fn(ch)
		}
	}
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
