package behavior_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
)

// files is src/{ui/{button.go, menu.go}, main.go}, docs/{a.md}, go.mod.
var files = behavior.TreeFromPaths([]string{
	"src/ui/button.go", "src/main.go", "docs/a.md", "src/ui/menu.go", "go.mod", "src//ui/menu.go", "docs/",
}, "")

func TestTreeFromPathsAndCollection(t *testing.T) {
	c := behavior.NewTreeCollection(files)
	want := []string{"src", "src/ui", "src/ui/button.go", "src/ui/menu.go", "src/main.go", "docs", "docs/a.md", "go.mod"}
	if got := c.Keys(); !slices.Equal(got, want) {
		t.Fatalf("Keys = %v", got)
	}
	if it, _ := c.Item("src/ui"); it.Label != "ui" || len(it.Children) != 2 {
		t.Fatalf("src/ui = %+v", it)
	}
	if p, ok := c.Parent("src/ui/menu.go"); !ok || p != "src/ui" {
		t.Fatalf("Parent = %q %v", p, ok)
	}
	if _, ok := c.Parent("src"); ok {
		t.Fatal("a root has no parent")
	}
	if c.Level("src/ui/menu.go") != 3 || c.Level("go.mod") != 1 || c.Level("nope") != 0 {
		t.Fatal("levels")
	}
	if pos, size := c.Position("src/main.go"); pos != 2 || size != 2 {
		t.Fatalf("Position = %d of %d", pos, size)
	}
	if pos, size := c.Position("go.mod"); pos != 3 || size != 3 {
		t.Fatalf("root Position = %d of %d", pos, size)
	}
	if got := c.Children("src"); !slices.Equal(got, []string{"src/ui", "src/main.go"}) {
		t.Fatalf("Children = %v", got)
	}
	if got := c.Descendants("src"); !slices.Equal(got, want[1:5]) {
		t.Fatalf("Descendants = %v", got)
	}
	if got := c.Ancestors("src/ui/button.go"); !slices.Equal(got, []string{"src", "src/ui"}) {
		t.Fatalf("Ancestors = %v", got)
	}
	if !c.IsLeaf("go.mod") || c.IsLeaf("docs") || c.Len() != 8 || !slices.Equal(c.Roots(), []string{"src", "docs", "go.mod"}) {
		t.Fatal("leaves, length or roots")
	}

	open := map[string]bool{"src": true, "src/ui": false, "docs": true}
	var got []string
	for _, r := range behavior.VisibleTreeRows(files, func(k string) bool { return open[k] }) {
		got = append(got, r.Key)
		if r.Key == "src/ui" && (!r.Branch || r.Expanded || r.Level != 2 || r.Position != 1 || r.Size != 2 || r.Parent != "src") {
			t.Errorf("src/ui row = %+v", r)
		}
	}
	if !slices.Equal(got, []string{"src", "src/ui", "src/main.go", "docs", "docs/a.md", "go.mod"}) {
		t.Fatalf("visible rows = %v", got)
	}
	// A collapsed parent hides an expanded child's children.
	open = map[string]bool{"src/ui": true}
	if rows := c.VisibleRows(func(k string) bool { return open[k] }); len(rows) != 3 {
		t.Fatalf("rows under a collapsed parent: %+v", rows)
	}
}

// checkTree is a > {b > {b1, b2}, c (disabled), d}.
var checkTree = behavior.NewTreeCollection([]behavior.TreeItem[string]{
	{Key: "a", Children: []behavior.TreeItem[string]{
		{Key: "b", Children: []behavior.TreeItem[string]{{Key: "b1"}, {Key: "b2"}}},
		{Key: "c", Disabled: true},
		{Key: "d"},
	}},
})

func states(c *behavior.TreeCollection[string], checked []string, s behavior.TreeCheckStrategy) map[string]string {
	out := map[string]string{}
	for k, v := range behavior.TreeCheckedStates(c, checked, s) {
		out[k] = v.String()
	}
	return out
}

func TestTreeCheckedStrategies(t *testing.T) {
	c := checkTree
	type step struct {
		toggle string
		want   []string
	}
	for _, tc := range []struct {
		strategy behavior.TreeCheckStrategy
		steps    []step
	}{
		{behavior.TreeCheckLeaf, []step{
			{"b", []string{"b1", "b2"}},
			{"a", []string{"b1", "b2", "d"}}, // c is disabled and keeps its state
			{"b1", []string{"b2", "d"}},
			{"a", []string{"b1", "b2", "d"}},
			{"a", nil},
		}},
		{behavior.TreeCheckTrunk, []step{
			{"b1", []string{"b1"}},
			{"b2", []string{"b"}},
			{"d", []string{"b", "d"}},
			{"b2", []string{"b1", "d"}},
		}},
		{behavior.TreeCheckBranch, []step{
			{"b", []string{"b", "b1", "b2"}},
			{"d", []string{"b", "b1", "b2", "d"}},
			{"b1", []string{"b2", "d"}},
		}},
		{behavior.TreeCheckIndependent, []step{
			{"a", []string{"a"}},
			{"b1", []string{"a", "b1"}},
			{"a", []string{"b1"}},
			{"c", []string{"b1"}}, // disabled
		}},
	} {
		var checked []string
		for _, s := range tc.steps {
			checked = behavior.ToggleTreeChecked(c, checked, s.toggle, tc.strategy)
			if !slices.Equal(checked, s.want) {
				t.Fatalf("strategy %d: toggle %s = %v, want %v", tc.strategy, s.toggle, checked, s.want)
			}
		}
	}
	got := states(c, []string{"b1"}, behavior.TreeCheckLeaf)
	want := map[string]string{"a": "indeterminate", "b": "indeterminate", "b1": "checked", "b2": "unchecked", "c": "unchecked", "d": "unchecked"}
	if !maps.Equal(got, want) {
		t.Fatalf("leaf states = %v", got)
	}
	// A trunk value stands for its leaves.
	got = states(c, []string{"b"}, behavior.TreeCheckTrunk)
	if got["b"] != "checked" || got["b2"] != "checked" || got["a"] != "indeterminate" {
		t.Fatalf("trunk states = %v", got)
	}
	got = states(c, []string{"a"}, behavior.TreeCheckIndependent)
	if got["a"] != "checked" || got["b"] != "unchecked" {
		t.Fatalf("independent states = %v", got)
	}
}
