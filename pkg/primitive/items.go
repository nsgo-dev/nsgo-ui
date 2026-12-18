package primitive

import (
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

type itemEntry struct {
	ref      *core.Ref
	value    string
	label    func() string
	disabled func() bool
}

// ItemSet collects the item parts (tabs, radios, options, ...) a component's
// children mount, in tree order, as the agent.Items a Choice offers.
type ItemSet struct {
	cx    *core.Scope
	items []*itemEntry
}

// NewItemSet creates an empty ItemSet owned by cx.
func NewItemSet(cx *core.Scope) *ItemSet { return &ItemSet{cx: cx} }

// Add enrolls the item with value mounted at ref until cx is cleaned up.
// label and disabled may be nil.
func (s *ItemSet) Add(cx *core.Scope, ref *core.Ref, value string, label func() string, disabled func() bool) {
	e := &itemEntry{ref: ref, value: value, label: label, disabled: disabled}
	s.items = append(s.items, e)
	cx.Cleanup(func() {
		s.items = slices.DeleteFunc(s.items, func(it *itemEntry) bool { return it == e })
	})
}

func (s *ItemSet) sorted() []*itemEntry {
	out := slices.Clone(s.items)
	slices.SortStableFunc(out, func(a, b *itemEntry) int {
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

// Values returns the items' values in tree order.
func (s *ItemSet) Values() []string {
	var out []string
	for _, e := range s.sorted() {
		out = append(out, e.value)
	}
	return out
}

// Items returns the items in tree order as agent.Items.
func (s *ItemSet) Items() []agent.Item {
	var out []agent.Item
	for _, e := range s.sorted() {
		it := agent.Item{Value: e.value, Label: e.value}
		if e.label != nil {
			if l := core.Untracked(s.cx, e.label); l != "" {
				it.Label = l
			}
		}
		it.Disabled = e.disabled != nil && core.Untracked(s.cx, e.disabled)
		out = append(out, it)
	}
	return out
}

// LabelOf returns a func reading v's LabelFunc, else its Label, else
// fallback, as the name agents see for a part.
func LabelOf(v core.View, fallback string) func() string {
	return func() string {
		if v.LabelFunc != nil {
			if l := v.LabelFunc(); l != "" {
				return l
			}
		}
		if v.Label != "" {
			return v.Label
		}
		return fallback
	}
}

// FocusFirst focuses, through g, the item a form shows invalid: the
// current one, or else the first enabled item in tree order.
func (s *ItemSet) FocusFirst(g *behavior.RovingFocus) {
	if ref := core.Untracked(s.cx, g.Current); ref != nil && g.Focus(ref) {
		return
	}
	for _, e := range s.sorted() {
		if g.Focus(e.ref) {
			return
		}
	}
}
