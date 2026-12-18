package behavior_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

func TestSelectionAddRangeAndAnchor(t *testing.T) {
	root := core.NewRoot(core.RootOptions{})
	defer root.Dispose()
	ordered := []string{"a", "b", "c", "d", "e", "f"}
	sel := behavior.NewSelection[string](root, true)

	sel.Set("a")
	sel.Toggle("c") // the anchor moves to c, keeping a
	sel.AddRange(ordered, "e")
	if got := sel.Keys(); !slices.Equal(got, []string{"a", "c", "d", "e"}) {
		t.Fatalf("AddRange keys = %v, want [a c d e]", got)
	}
	// Extending again replaces only the range.
	sel.AddRange(ordered, "b")
	if got := sel.Keys(); !slices.Equal(got, []string{"a", "c", "b"}) {
		t.Fatalf("AddRange again = %v, want [a c b]", got)
	}
	// SelectRange replaces everything, from the same anchor.
	sel.SelectRange(ordered, "d")
	if got := sel.Keys(); !slices.Equal(got, []string{"c", "d"}) {
		t.Fatalf("SelectRange = %v, want [c d]", got)
	}
	if a, ok := sel.Anchor(); !ok || a != "c" {
		t.Fatalf("anchor = %q %v, want c", a, ok)
	}
	if c, _ := sel.Cursor(); c != "d" {
		t.Fatalf("cursor = %q, want d", c)
	}

	// SetAnchor moves the anchor alone, and the next AddRange keeps what
	// is selected now.
	sel.SetAnchor("f")
	if got := sel.Keys(); !slices.Equal(got, []string{"c", "d"}) {
		t.Fatalf("SetAnchor changed the selection: %v", got)
	}
	sel.AddRange(ordered, "e")
	if got := sel.Keys(); !slices.Equal(got, []string{"c", "d", "e", "f"}) {
		t.Fatalf("AddRange from f = %v", got)
	}
	sel.ClearAnchor()
	if _, ok := sel.Anchor(); ok {
		t.Fatal("ClearAnchor should remove the anchor")
	}
	sel.SelectRange(ordered, "b") // starts at its target
	if got := sel.Keys(); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("range without an anchor = %v", got)
	}

	// A single selection takes the target alone.
	one := behavior.NewSelection[string](root, false)
	one.Set("a")
	one.AddRange(ordered, "c")
	if got := one.Keys(); !slices.Equal(got, []string{"c"}) {
		t.Fatalf("single AddRange = %v", got)
	}
}

func TestSelectionSelectableAndToggleAll(t *testing.T) {
	root := core.NewRoot(core.RootOptions{})
	defer root.Dispose()
	ordered := []string{"owner", "a", "b", "c"}
	sel := behavior.NewSelectionWith(root, behavior.SelectionOptions[string]{
		Multiple:   true,
		Selectable: func(k string) bool { return k != "b" },
	})
	if sel.Selectable("b") || !sel.Selectable("a") {
		t.Fatal("Selectable should follow the option")
	}
	sel.Toggle("b")
	if sel.Len() != 0 {
		t.Fatalf("toggling an unselectable key selected it: %v", sel.Keys())
	}
	sel.Set("a", "b")
	if got := sel.Keys(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("Set should leave b out, got %v", got)
	}
	sel.SelectRange(ordered, "c")
	if got := sel.Keys(); !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("a range skips b, got %v", got)
	}

	sel.Set("owner")
	sel.ToggleAll(ordered)
	if got := sel.Keys(); !slices.Equal(got, []string{"owner", "a", "c"}) || !sel.AllSelected(ordered) {
		t.Fatalf("ToggleAll should select every selectable key, got %v", got)
	}
	sel.ToggleAll(ordered)
	if got := sel.Keys(); len(got) != 0 || sel.AllSelected(ordered) {
		t.Fatalf("ToggleAll again should clear them, got %v", got)
	}

	// Unselectable keys keep their state through ToggleAll: a pinned
	// member stays selected while the others toggle.
	pinned := behavior.NewSelectionWith(root, behavior.SelectionOptions[string]{
		Multiple:   true,
		Selectable: func(k string) bool { return k != "owner" },
	})
	pinned.Set("owner")
	if pinned.Len() != 0 {
		t.Fatal("Set leaves an unselectable key out")
	}
	pinned.ToggleAll(ordered)
	pinned.ToggleAll(ordered)
	if pinned.Len() != 0 {
		t.Fatalf("ToggleAll twice = %v", pinned.Keys())
	}

	single := behavior.NewSelection[string](root, false)
	single.ToggleAll(ordered)
	if single.Len() != 0 {
		t.Fatal("ToggleAll does nothing for a single selection")
	}
}
