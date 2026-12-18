// Package pick is the selected-key model shared by the listbox and combobox
// packages: a primitive.State of keys kept in step with a behavior.Selection
// for toggling, Shift ranges and the cursor, plus the agent actions both
// components expose.
package pick

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Options configures a Set.
type Options[K comparable] struct {
	Kind     string
	Value    func() []K
	Default  []K
	OnChange func([]K, *primitive.Details)
	Multiple bool
	Disabled func() bool
	ReadOnly func() bool
	OnCommit func([]K, *primitive.Details)
	// Format names a key for agents; fmt.Sprint when nil.
	Format func(K) string
}

// Set is a controlled or uncontrolled set of selected keys.
type Set[K comparable] struct {
	cx       *core.Scope
	kind     string
	multiple bool
	format   func(K) string
	State    *primitive.State[[]K]
	Sel      *behavior.Selection[K]
}

// New creates a Set owned by cx.
func New[K comparable](cx *core.Scope, opts Options[K]) *Set[K] {
	format := opts.Format
	if format == nil {
		format = func(k K) string { return fmt.Sprint(k) }
	}
	s := &Set[K]{
		cx:       cx,
		kind:     opts.Kind,
		multiple: opts.Multiple,
		format:   format,
		Sel:      behavior.NewSelection[K](cx, opts.Multiple),
		State: primitive.NewStateFunc(cx, primitive.StateOptions[[]K]{
			Value:    opts.Value,
			Default:  slices.Clone(opts.Default),
			Disabled: opts.Disabled,
			ReadOnly: opts.ReadOnly,
			OnChange: opts.OnChange,
			OnCommit: opts.OnCommit,
		}, slices.Equal[[]K]),
	}
	s.resync()
	cx.Effect(func() {
		s.State.Get()
		cx.Untrack(s.resync)
	})
	return s
}

// resync makes Sel hold the State's keys, keeping the cursor.
func (s *Set[K]) resync() {
	want := s.State.Peek()
	if slices.Equal(core.Untracked(s.cx, s.Sel.Keys), want) {
		return
	}
	var (
		cur K
		ok  bool
	)
	s.cx.Untrack(func() { cur, ok = s.Sel.Cursor() })
	if len(want) == 0 {
		s.Sel.Clear()
	} else {
		s.Sel.Set(want...)
	}
	if ok {
		s.Sel.SetCursor(cur)
	}
}

// Multiple reports whether several keys may be selected.
func (s *Set[K]) Multiple() bool { return s.multiple }

// Has reports whether k is selected, tracked inside reactive computations.
func (s *Set[K]) Has(k K) bool { return slices.Contains(s.State.Get(), k) }

// Format names k for agents.
func (s *Set[K]) Format(k K) string { return s.format(k) }

// View is what agents read as the value: the selected key's name (empty when
// none) for a single selection, or the names of every selected key.
func (s *Set[K]) View(keys []K) any {
	if !s.multiple {
		if len(keys) == 0 {
			return ""
		}
		return s.format(keys[len(keys)-1])
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = s.format(k)
	}
	return out
}

// Commit requests next for reason. It returns nil when next was applied or is
// already the value, and an error when the Set is disabled or read-only or
// the change was canceled.
func (s *Set[K]) Commit(next []K, reason behavior.Reason) error {
	if !s.multiple && len(next) > 1 {
		next = next[len(next)-1:]
	}
	if next == nil {
		next = []K{}
	}
	if s.State.Set(next, reason) {
		return nil
	}
	defer s.resync()
	if slices.Equal(s.State.Peek(), next) {
		return nil
	}
	if reason != behavior.ReasonProgrammatic && reason != 0 && agent.Source(s.cx) != agent.SourceProgrammatic {
		switch {
		case core.Untracked(s.cx, s.State.Disabled):
			return fmt.Errorf("%s is disabled", s.kind)
		case core.Untracked(s.cx, s.State.ReadOnly):
			return fmt.Errorf("%s is read-only", s.kind)
		}
	}
	return primitive.ErrCanceled
}

// Select makes k the only selected key.
func (s *Set[K]) Select(k K, reason behavior.Reason) error {
	return s.Commit([]K{k}, reason)
}

// Toggle adds or removes k; with a single selection it selects k or clears it.
func (s *Set[K]) Toggle(k K, reason behavior.Reason) error {
	s.Sel.Toggle(k)
	return s.Commit(core.Untracked(s.cx, s.Sel.Keys), reason)
}

// Range selects the keys of ordered between the anchor and k.
func (s *Set[K]) Range(ordered []K, k K, reason behavior.Reason) error {
	s.Sel.SelectRange(ordered, k)
	return s.Commit(core.Untracked(s.cx, s.Sel.Keys), reason)
}

// Clear deselects every key.
func (s *Set[K]) Clear(reason behavior.Reason) error {
	return s.Commit([]K{}, reason)
}

// Agent are the operations behind a component's agent actions.
type Agent[K comparable] struct {
	// Entries returns the options agents may pick, with their keys.
	Entries func() ([]agent.Item, []K)
	// Set, Toggle and Clear apply a request; the Set's own methods with
	// ReasonImperative when nil.
	Set    func(keys []K) error
	Toggle func(k K) error
	Clear  func() error
	// Custom, when set, takes the text of a single setValue naming no
	// option, as a combobox taking custom values does.
	Custom func(text string) error
	// State, when set, adds to the component's state.
	State func() map[string]any
}

// Register exposes s as c's "value" with Items and the "setValue", "toggle"
// and "clear" actions. setValue takes one option for a single selection and
// any number (or a list) for a multiple one, each by value or label.
func (s *Set[K]) Register(c *primitive.Component, a Agent[K]) {
	if a.Set == nil {
		a.Set = func(keys []K) error { return s.Commit(keys, behavior.ReasonImperative) }
	}
	if a.Toggle == nil {
		a.Toggle = func(k K) error { return s.Toggle(k, behavior.ReasonImperative) }
	}
	if a.Clear == nil {
		a.Clear = func() error { return s.Clear(behavior.ReasonImperative) }
	}
	primitive.ExposeAs(c, "value", s.State, func(v []K) any { return s.View(v) })
	c.SetItems(func() []agent.Item { items, _ := a.Entries(); return items })
	c.SetState(func() map[string]any {
		st := map[string]any{"multiple": s.multiple}
		if a.State != nil {
			for k, v := range a.State() {
				st[k] = v
			}
		}
		return st
	})
	c.Action("setValue", func(args []any) (any, error) {
		wants, err := primitive.ArgStrings(args, "setValue")
		if err != nil {
			return nil, err
		}
		if !s.multiple && len(wants) != 1 {
			return nil, fmt.Errorf("setValue takes one %s option", s.kind)
		}
		keys, err := s.resolve(a, wants)
		if err != nil {
			if items, _ := a.Entries(); a.Custom != nil && len(wants) == 1 && primitive.FindItem(items, wants[0]) < 0 {
				if err := a.Custom(wants[0]); err != nil {
					return nil, err
				}
				return s.View(s.State.Peek()), nil
			}
			return nil, err
		}
		if err := a.Set(keys); err != nil {
			return nil, err
		}
		return s.View(s.State.Peek()), nil
	})
	c.Action("toggle", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "toggle")
		if err != nil {
			return nil, err
		}
		keys, err := s.resolve(a, []string{want})
		if err != nil {
			return nil, err
		}
		if err := a.Toggle(keys[0]); err != nil {
			return nil, err
		}
		return s.View(s.State.Peek()), nil
	})
	c.Action("clear", func([]any) (any, error) {
		if err := a.Clear(); err != nil {
			return nil, err
		}
		return s.View(s.State.Peek()), nil
	})
}

func (s *Set[K]) resolve(a Agent[K], wants []string) ([]K, error) {
	items, keys := a.Entries()
	out := make([]K, 0, len(wants))
	for _, want := range wants {
		i := primitive.FindItem(items, want)
		switch {
		case i < 0:
			return nil, fmt.Errorf("unknown %s option %q", s.kind, want)
		case items[i].Disabled:
			return nil, fmt.Errorf("%s option %q is disabled", s.kind, items[i].Label)
		}
		out = append(out, keys[i])
	}
	return out, nil
}
