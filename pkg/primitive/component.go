package primitive

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// ErrCanceled is returned by agent actions whose change a change callback
// canceled through Details.Cancel.
var ErrCanceled = errors.New("change was canceled")

// Spec describes a Component for its agent registration and root part.
type Spec struct {
	// Kind names the component type for agents ("tabs", "radiogroup", ...).
	Kind string
	// Slot is the root part's slot (data-slot), the component's name, as
	// Slot(name, "") returns it; none when empty.
	Slot string
	// Label and LabelFunc name the component; LabelFunc wins when it returns
	// a non-empty string.
	Label     string
	LabelFunc func() string
	// Ref is the root element; pass the caller's Ref here so Root keeps it.
	// A new Ref is created when nil.
	Ref *core.Ref
	// Role is the root part's default accessibility role.
	Role core.Role
	// Disabled reports whether the whole component is disabled.
	Disabled func() bool
	// ReadOnly reports whether the component's value can be focused and
	// read, and is submitted with its form, but not changed by a person or
	// an agent; agents read it as the "readOnly" state.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps the root a Tab stop while it is disabled.
	FocusableWhenDisabled bool
	// Visible optionally overrides the agent's mounted-bounds visibility check.
	Visible func() bool
	// Closed tells agents that values must match one of the Items.
	Closed bool
	// Secret marks the component's value as write-only for agents.
	Secret bool
	// Confirm requires human approval for agent actions when non-empty.
	Confirm string
	// API is the component's API, such as the value its Controller
	// attaches: while the component adds no Action, agents call its methods
	// named Set plus a capital letter or a default verb (Open, Close,
	// Toggle, Select, Clear, Next, Increment, ...), as agent.Entry.API says.
	API any
}

type exposed struct {
	key string
	get func() any
}

// Component is a control assembled on primitive: its agent registration,
// exposed State values, items, actions and reveal handler. When no
// agent.Bridge is active on its scope every method still works and the
// agent side is a no-op.
type Component struct {
	cx      *core.Scope
	spec    Spec
	id      string
	states  []exposed
	extra   func() map[string]any
	items   func() []agent.Item
	actions map[string]agent.ActionFunc
	reveals func(string) bool
	field   *FieldContext
	form    *FormControl
}

// New creates a Component owned by cx and registers it with the agent.Bridge
// active on cx until cx is cleaned up. Inside a field (FieldOf) the component
// is named by the field's label when it has none, inherits the field's
// disabled, invalid and required states, and its root adopts the field's
// ControlRef when Spec.Ref is nil.
func New(cx *core.Scope, spec Spec) *Component {
	field := FieldOf(cx)
	spec.Ref = field.ClaimRef(cx, spec.Ref)
	c := &Component{cx: cx, spec: spec, actions: map[string]agent.ActionFunc{}, field: field}
	c.id = agent.Register(cx, agent.Entry{
		Kind:     spec.Kind,
		Ref:      spec.Ref,
		Label:    c.Label,
		State:    c.state,
		Actions:  c.actions,
		Items:    c.Items,
		Reveals:  func(target string) bool { return c.reveals != nil && c.reveals(target) },
		Visible:  spec.Visible,
		Disabled: func() bool { return c.Disabled() },
		Secret:   spec.Secret,
		Closed:   spec.Closed,
		Confirm:  spec.Confirm,
		API:      spec.API,
	})
	return c
}

// Scope returns the scope owning c.
func (c *Component) Scope() *core.Scope { return c.cx }

// ID returns c's agent ref ID, empty when no Bridge is active.
func (c *Component) ID() string { return c.id }

// Ref returns the root element's Ref.
func (c *Component) Ref() *core.Ref { return c.spec.Ref }

// Kind returns Spec.Kind.
func (c *Component) Kind() string { return c.spec.Kind }

// Label returns the component's current label, or else its field's, or
// else the one a visible label for its Ref gives it (ProvideLabel).
func (c *Component) Label() string {
	if l := c.ownLabel(); l != "" {
		return l
	}
	if l := c.field.LabelText(); l != "" {
		return l
	}
	return LabelOfRef(c.cx, c.spec.Ref)
}

func (c *Component) ownLabel() string {
	if c.spec.LabelFunc != nil {
		if l := c.spec.LabelFunc(); l != "" {
			return l
		}
	}
	return c.spec.Label
}

// Field returns the FieldContext c was created in, or nil.
func (c *Component) Field() *FieldContext { return c.field }

// Disabled reports Spec.Disabled or its field's Disabled, tracked inside
// reactive computations. Pass it as StateOptions.Disabled.
func (c *Component) Disabled() bool {
	return c.spec.Disabled != nil && c.spec.Disabled() || c.field.IsDisabled()
}

// ReadOnly reports Spec.ReadOnly or its field's ReadOnly, tracked inside
// reactive computations. Pass it as StateOptions.ReadOnly.
func (c *Component) ReadOnly() bool {
	return c.spec.ReadOnly != nil && c.spec.ReadOnly() || c.field.IsReadOnly()
}

// FormControl returns the control RegisterState registered c's value as,
// or nil.
func (c *Component) FormControl() *FormControl { return c.form }

// Invalid reports whether c shows itself invalid: its field is invalid, or
// outside a field its form value failed validation after a submit attempt.
// Pass it as the Invalid of parts that take the value, as Root does.
func (c *Component) Invalid() bool { return c.field.IsInvalid() || c.form.Invalid() }

// FocusableWhenDisabled reports Spec.FocusableWhenDisabled, for the parts
// of c that take focus.
func (c *Component) FocusableWhenDisabled() bool { return c.spec.FocusableWhenDisabled }

// Root binds the component's root part (Ref, Role, label, Disabled,
// ReadOnly and its field's metadata) into v.
func (c *Component) Root(v core.View) core.View {
	p := Part{
		Slot:                  c.spec.Slot,
		Ref:                   c.spec.Ref,
		Role:                  c.spec.Role,
		Disabled:              c.spec.Disabled,
		ReadOnly:              c.spec.ReadOnly,
		Invalid:               c.Invalid,
		FocusableWhenDisabled: c.spec.FocusableWhenDisabled,
	}
	if c.spec.Label != "" || c.spec.LabelFunc != nil || c.field == nil {
		p.LabelFunc = c.Label
	}
	return c.field.Control(p).Bind(v)
}

// SetState adds fn's entries to the semantic state agents read, alongside
// values exposed with Expose.
func (c *Component) SetState(fn func() map[string]any) { c.extra = fn }

// SetItems sets the selectable options agents read.
func (c *Component) SetItems(fn func() []agent.Item) { c.items = fn }

// Items returns the selectable options agents read.
func (c *Component) Items() []agent.Item {
	if c.items == nil {
		return nil
	}
	return core.Untracked(c.cx, c.items)
}

// Action adds or replaces the agent action name.
func (c *Component) Action(name string, fn agent.ActionFunc) { c.actions[name] = fn }

// OnReveal sets the handler agents call to open or switch c so the component
// with targetID becomes visible.
func (c *Component) OnReveal(fn func(targetID string) bool) { c.reveals = fn }

// Region marks the components rendered below cx as lying inside c's pane key
// (a tab panel's value, an accordion item's value, ...), so an OnReveal
// handler can find the pane holding a target with Contains. While shown
// returns false agents treat those components as not visible and reveal them
// before acting. It is a no-op when no agent.Bridge is active.
func (c *Component) Region(cx *core.Scope, key string, shown func() bool) {
	if c.id != "" {
		agent.ProvideRegion(cx, c.regionToken(key), shown)
	}
}

// Contains reports whether the component with agent ref targetID was mounted
// inside c's pane key marked with Region.
func (c *Component) Contains(key, targetID string) bool {
	return c.id != "" && agent.InRegion(c.cx, targetID, c.regionToken(key))
}

func (c *Component) regionToken(key string) string { return c.id + "\x00" + key }

// Emit publishes a committed semantic change of key to agent observers.
func (c *Component) Emit(key string, before, after any, d *Details) {
	c.emit(key, before, after, d, false)
}

func (c *Component) emit(key string, before, after any, d *Details, live bool) {
	ev := agent.ChangeEvent{
		Live:   live,
		Ref:    c.id,
		Kind:   c.spec.Kind,
		Label:  c.Label(),
		Key:    key,
		Before: before,
		After:  after,
	}
	if d != nil {
		ev.Reason = d.Reason.String()
		ev.Source = d.Source
	}
	agent.EmitChange(c.cx, ev)
}

func (c *Component) state() map[string]any {
	out := c.form.State(c.field.State(map[string]any{}))
	if core.Untracked(c.cx, c.ReadOnly) {
		out["readOnly"] = true
	}
	if c.extra != nil {
		for k, v := range core.Untracked(c.cx, c.extra) {
			out[k] = v
		}
	}
	for _, e := range c.states {
		out[e.key] = e.get()
	}
	return out
}

// Expose publishes s as c's semantic state key: agents read it in Snapshot,
// every committed change is emitted to Bridge.Observe and the intermediate
// values of an interaction to observers in live mode.
func Expose[T any](c *Component, key string, s *State[T]) {
	ExposeAs(c, key, s, func(v T) any { return v })
}

// ExposeAs is Expose publishing view(value) instead of the value itself, so a
// component can show agents plain strings for values such as generic keys.
func ExposeAs[T any](c *Component, key string, s *State[T], view func(T) any) {
	c.states = append(c.states, exposed{key: key, get: func() any { return view(s.Peek()) }})
	s.onApplied(func(before, after T, d *Details, live bool) {
		if live {
			c.emit(key, view(before), view(after), d, true)
		}
	})
	s.onCommitted(func(before, after T, d *Details) { c.emit(key, view(before), view(after), d, false) })
}

// FindItem returns the index of the item whose value, or else label, matches
// want, ignoring case and surrounding space for the second pass, or -1.
func FindItem(items []agent.Item, want string) int {
	for i, it := range items {
		if it.Value == want {
			return i
		}
	}
	want = strings.TrimSpace(want)
	for i, it := range items {
		if strings.EqualFold(it.Value, want) || strings.EqualFold(strings.TrimSpace(it.Label), want) {
			return i
		}
	}
	return -1
}

// Choice binds a string State to a closed set of items: it exposes the value
// as "value", publishes the items and adds a "setValue" action that accepts
// an item's value or label.
type Choice struct {
	c     *Component
	s     *State[string]
	items func() []agent.Item
}

// NewChoice wires s and items onto c. Set Spec.Closed on c.
func NewChoice(c *Component, s *State[string], items func() []agent.Item) *Choice {
	ch := &Choice{c: c, s: s, items: items}
	Expose(c, "value", s)
	c.SetItems(items)
	c.Action("setValue", func(args []any) (any, error) {
		want, err := ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		it, err := ch.Select(want, behavior.ReasonImperative)
		if err != nil {
			return nil, err
		}
		return it.Value, nil
	})
	return ch
}

// Value returns the selected value, tracked inside reactive computations.
func (ch *Choice) Value() string { return ch.s.Get() }

// Is reports whether value is selected, tracked inside reactive computations.
func (ch *Choice) Is(value string) bool { return ch.s.Get() == value }

// Find returns the item whose value, or else label, matches want
// case-insensitively.
func (ch *Choice) Find(want string) (agent.Item, bool) {
	items := core.Untracked(ch.c.cx, ch.items)
	if i := FindItem(items, want); i >= 0 {
		return items[i], true
	}
	return agent.Item{}, false
}

// Select requests the item matching want for reason. Selecting the current
// item succeeds without a change.
func (ch *Choice) Select(want string, reason behavior.Reason) (agent.Item, error) {
	it, ok := ch.Find(want)
	switch {
	case !ok:
		return agent.Item{}, fmt.Errorf("unknown %s option %q", ch.c.spec.Kind, want)
	case it.Disabled:
		return agent.Item{}, fmt.Errorf("%s option %q is disabled", ch.c.spec.Kind, it.Label)
	}
	if ch.s.Set(it.Value, reason) || ch.s.Peek() == it.Value {
		return it, nil
	}
	if err := Blocked(ch.c, ch.s, reason); err != nil {
		return agent.Item{}, err
	}
	return agent.Item{}, ErrCanceled
}

// Blocked returns the error an agent action on c gets when s refused a
// change for reason because it is disabled or read-only, or nil.
func Blocked[T any](c *Component, s *State[T], reason behavior.Reason) error {
	if reason == behavior.ReasonProgrammatic || agent.Source(c.cx) == agent.SourceProgrammatic {
		return nil
	}
	switch {
	case core.Untracked(c.cx, s.disabled):
		return fmt.Errorf("%s %q is disabled", c.spec.Kind, c.Label())
	case core.Untracked(c.cx, s.readOnly):
		return fmt.Errorf("%s %q is read-only", c.spec.Kind, c.Label())
	}
	return nil
}
