// Package listbox is a headless, always-visible list of selectable options.
//
// A Root holds the selected keys and registers a "listbox" component with the
// active agent.Bridge; each Option inside it is one selectable item:
//
//	listbox.Root[string]{
//		Multiple: true,
//		View: core.View{Label: "Fruit", Children: []core.Node{
//			listbox.Option[string]{Value: "apple", View: core.View{Label: "Apple", ...}},
//			listbox.Option[string]{Value: "pear", View: core.View{Label: "Pear", ...}},
//		}},
//	}
//
// Options form one Tab stop moved with the arrow keys, Home and End, and by
// typing an option's label. A single selection follows the focus and Enter,
// Space or a press select. A multiple selection keeps the focus apart: Enter,
// Space or a press toggle the focused option, Shift with an arrow, Home, End
// or a press extends a range from the last toggled option, and mod+a selects
// every enabled option. Disabled options are skipped and cannot be selected.
//
// Agents read the value (the selected key's name, or a list of them when
// Multiple), the options as Items, and act with "setValue", "toggle" and
// "clear".
package listbox

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/pick"
	"github.com/oneo-me/nsgo-ui/primitive"
)

var rootKey = core.NewKey[any]("nsgo-ui/listbox.root", nil)

// Root is a listbox of options keyed by K. Its View defaults to RoleListbox;
// View.Label names it for agents and View.Disabled disables every option.
type Root[K comparable] struct {
	View core.View
	// Value makes the selection controlled; OnValueChange must store
	// accepted values. A single selection holds at most one key.
	Value func() []K
	// DefaultValue is the initial selection when Value is nil.
	DefaultValue []K
	// OnValueChange runs before each change; Details.Cancel keeps the value.
	OnValueChange func(value []K, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value []K, details *primitive.Details)
	// Controller, when set, reads and sets the selection from outside.
	Controller *primitive.StateController[[]K]
	// Name is what an enclosing form.Root submits each selected key under;
	// empty takes the enclosing field.Root's Name.
	Name string
	// ReadOnly keeps the options focusable but stops a person or an agent
	// from changing the selection.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps disabled options reachable with the arrow
	// keys; they still cannot be selected.
	FocusableWhenDisabled bool
	// Multiple allows several selected options.
	Multiple bool
	// Loop wraps arrow navigation from the last option to the first.
	Loop bool
	// Format names a key for agents; fmt.Sprint when nil.
	Format func(K) string
}

type entry[K comparable] struct {
	ref      *core.Ref
	key      K
	label    func() string
	disabled func() bool
}

type state[K comparable] struct {
	cx       *core.Scope
	set      *pick.Set[K]
	roving   *behavior.RovingFocus
	ta       *behavior.Typeahead
	disabled func() bool
	entries  []*entry[K]
	comp     *primitive.Component
}

// Render implements core.Node.
func (r Root[K]) Render(cx *core.Scope) core.Node {
	v := r.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "listbox",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleListbox,
		Disabled:  v.Disabled,
		ReadOnly:  r.ReadOnly,
		Closed:    true,

		FocusableWhenDisabled: r.FocusableWhenDisabled,
	})
	disabled := comp.Disabled
	s := &state[K]{
		cx:       cx,
		disabled: disabled,
		ta:       behavior.NewTypeahead(cx, behavior.TypeaheadOptions{}),
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     behavior.AxisVertical,
			HomeKeys: true,
			NoWrap:   !r.Loop,
			Manual:   r.Multiple,
		}),
		set: pick.New(cx, pick.Options[K]{
			Kind:     "listbox",
			Value:    r.Value,
			Default:  r.DefaultValue,
			OnChange: r.OnValueChange,
			Multiple: r.Multiple,
			Disabled: disabled,
			ReadOnly: comp.ReadOnly,
			OnCommit: r.OnValueCommit,
			Format:   r.Format,
		}),
	}
	r.Controller.Attach(cx, s.set.State)
	primitive.RegisterState(comp, s.set.State, primitive.FormValue{Name: r.Name, Focus: s.focusFirst})
	s.comp = comp
	rootKey.Provide(cx, s)
	s.set.Register(comp, pick.Agent[K]{Entries: s.agentEntries})

	v.Children = append(slices.Clip(v.Children), s.roving.Keys())
	if s.set.Multiple() {
		v.Children = append(v.Children, s.rangeKeys())
	}
	return comp.Root(primitive.Part{MultiSelectable: r.Multiple}.Bind(v))
}

// rangeKeys binds the multiple-selection range and select-all keys while an
// option has the focus.
func (s *state[K]) rangeKeys() core.Node {
	return core.Show{
		When: func() bool { return s.roving.Focused() != nil },
		Then: func(cx *core.Scope) core.Node {
			opts := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
			extend := func(key string, step behavior.RovingStep) {
				cx.OnKeyWith(key, opts, func() {
					if s.roving.Move(step) {
						if e := s.focused(); e != nil {
							_ = s.set.Range(s.enabledKeys(), e.key, behavior.ReasonListNavigation)
						}
					}
				})
			}
			extend("shift+up", behavior.StepPrevious)
			extend("shift+down", behavior.StepNext)
			extend("shift+home", behavior.StepFirst)
			extend("shift+end", behavior.StepLast)
			cx.OnKeyWith("mod+a", core.KeyOptions{When: core.KeyNotEditing}, func() {
				_ = s.set.Commit(s.enabledKeys(), behavior.ReasonKeyboard)
			})
			return nil
		},
	}
}

// focusFirst focuses the first selected option, or else the first enabled
// one, as a form showing the listbox invalid does.
func (s *state[K]) focusFirst() {
	sel := s.set.State.Peek()
	sorted := s.sorted()
	for _, e := range sorted {
		if slices.Contains(sel, e.key) && s.roving.Focus(e.ref) {
			return
		}
	}
	for _, e := range sorted {
		if s.roving.Focus(e.ref) {
			return
		}
	}
}

func (s *state[K]) sorted() []*entry[K] {
	out := slices.Clone(s.entries)
	slices.SortStableFunc(out, func(a, b *entry[K]) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	return out
}

func (s *state[K]) enabledKeys() []K {
	var keys []K
	for _, e := range s.sorted() {
		if !core.Untracked(s.cx, e.disabled) {
			keys = append(keys, e.key)
		}
	}
	return keys
}

func (s *state[K]) focused() *entry[K] {
	ref := core.Untracked(s.cx, s.roving.Focused)
	for _, e := range s.entries {
		if e.ref == ref {
			return e
		}
	}
	return nil
}

func (s *state[K]) agentEntries() ([]agent.Item, []K) {
	sorted := s.sorted()
	items := make([]agent.Item, len(sorted))
	keys := make([]K, len(sorted))
	for i, e := range sorted {
		items[i] = agent.Item{
			Value:    s.set.Format(e.key),
			Label:    core.Untracked(s.cx, e.label),
			Disabled: core.Untracked(s.cx, e.disabled),
		}
		keys[i] = e.key
	}
	return items, keys
}

// press selects or toggles e as a press with mods does.
func (s *state[K]) press(e *entry[K], mods core.Modifiers) {
	switch {
	case core.Untracked(s.cx, e.disabled):
	case !s.set.Multiple():
		_ = s.set.Select(e.key, behavior.ReasonItemPress)
	case mods.Shift:
		_ = s.set.Range(s.enabledKeys(), e.key, behavior.ReasonItemPress)
	default:
		_ = s.set.Toggle(e.key, behavior.ReasonItemPress)
	}
}

// typeahead focuses the next option whose label starts with what was typed,
// which a single selection follows.
func (s *state[K]) typeahead(ev core.KeyEvent) bool {
	ch, ok := behavior.IsTypeaheadKey(ev)
	if !ok {
		return false
	}
	sorted := s.sorted()
	cur := slices.IndexFunc(sorted, func(e *entry[K]) bool { return e == s.focused() })
	i, ok := s.ta.Match(ch, len(sorted),
		func(i int) string { return core.Untracked(s.cx, sorted[i].label) },
		func(i int) bool { return core.Untracked(s.cx, sorted[i].disabled) },
		cur)
	if ok && s.roving.Focus(sorted[i].ref) && !s.set.Multiple() {
		_ = s.set.Select(sorted[i].key, behavior.ReasonSelect)
	}
	return true
}

// Option is one selectable item of the Root it is inside. Its View defaults
// to RoleOption; View.Label names it for typeahead and agents (the key's name
// when empty) and View.Disabled keeps it from being focused by the arrow keys
// and selected.
type Option[K comparable] struct {
	View core.View
	// Value is the option's key.
	Value K
}

// Render implements core.Node.
func (o Option[K]) Render(cx *core.Scope) core.Node {
	s, ok := rootKey.Use(cx).(*state[K])
	if !ok {
		panic("listbox: Option must be inside a listbox.Root of the same key type")
	}
	e := &entry[K]{
		ref:   primitive.RefOr(o.View.Ref),
		key:   o.Value,
		label: primitive.LabelOf(o.View, s.set.Format(o.Value)),
	}
	selected := func() bool { return s.set.Has(o.Value) }
	v := primitive.Part{
		Scope:         cx,
		ReadOnly:      s.comp.ReadOnly,
		Ref:           e.ref,
		Role:          core.RoleOption,
		LabelFunc:     e.label,
		Disabled:      s.disabled,
		Selected:      selected,
		SelectionItem: func() bool { return true },
		OnPress:       func(ev core.PressEvent) { s.press(e, ev.Modifiers) },
		OnKeyDown:     s.typeahead,
		OnFocus:       func() { s.set.Sel.SetCursor(o.Value) },

		FocusableWhenDisabled: s.comp.FocusableWhenDisabled(),
	}.Bind(o.View)
	e.disabled = primitive.Any(s.disabled, o.View.Disabled)

	s.entries = append(s.entries, e)
	cx.Cleanup(func() {
		s.entries = slices.DeleteFunc(s.entries, func(x *entry[K]) bool { return x == e })
	})

	var activate func()
	if !s.set.Multiple() {
		activate = func() {
			if !core.Untracked(cx, e.disabled) {
				_ = s.set.Select(o.Value, behavior.ReasonListNavigation)
			}
		}
	}
	navigable := e.disabled
	if s.comp.FocusableWhenDisabled() {
		navigable = func() bool { return false }
	}
	return s.roving.Bind(cx, v, behavior.RovingItem{
		Current:  selected,
		Disabled: navigable,
		Activate: activate,
	})
}
