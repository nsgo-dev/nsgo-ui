package behavior

import (
	"slices"
	"strings"
)

// TreeItem is a node of the hierarchy a TreeCollection indexes: a key
// unique in the whole tree, a label, and its children in order. An item
// without children is a leaf.
type TreeItem[K comparable] struct {
	Key      K
	Label    string
	Disabled bool
	Children []TreeItem[K]
}

// treeNode is a TreeItem's place in its collection.
type treeNode[K comparable] struct {
	item     *TreeItem[K]
	parent   K
	hasPar   bool
	level    int
	pos      int // 1-based among its siblings
	siblings int
	children []K
	order    int // preorder index
}

// TreeCollection indexes a hierarchy of TreeItems by key, as a tree view,
// a nested menu or a file picker reads it: each node's parent, level and
// position among its siblings, its children, descendants and ancestors,
// and the rows that show for a set of expanded branches. It is plain data:
// build a new one when the items change, in a core.NewMemo for reactive
// items. A key that appears twice keeps its first node.
type TreeCollection[K comparable] struct {
	roots []K
	nodes map[K]*treeNode[K]
	order []K
}

// NewTreeCollection indexes items, the tree's roots in order.
func NewTreeCollection[K comparable](items []TreeItem[K]) *TreeCollection[K] {
	c := &TreeCollection[K]{nodes: map[K]*treeNode[K]{}}
	var walk func(items []TreeItem[K], parent K, hasParent bool, level int) []K
	walk = func(items []TreeItem[K], parent K, hasParent bool, level int) []K {
		var keys []K
		for i := range items {
			if _, dup := c.nodes[items[i].Key]; !dup {
				keys = append(keys, items[i].Key)
			}
		}
		pos := 0
		for i := range items {
			it := &items[i]
			if _, dup := c.nodes[it.Key]; dup {
				continue
			}
			pos++
			n := &treeNode[K]{item: it, parent: parent, hasPar: hasParent, level: level, pos: pos, siblings: len(keys), order: len(c.order)}
			c.nodes[it.Key] = n
			c.order = append(c.order, it.Key)
			n.children = walk(it.Children, it.Key, true, level+1)
		}
		return keys
	}
	var zero K
	c.roots = walk(items, zero, false, 1)
	return c
}

// Len returns the number of nodes.
func (c *TreeCollection[K]) Len() int { return len(c.order) }

// Has reports whether key is a node of the tree.
func (c *TreeCollection[K]) Has(key K) bool { _, ok := c.nodes[key]; return ok }

// Item returns the node key names.
func (c *TreeCollection[K]) Item(key K) (TreeItem[K], bool) {
	if n, ok := c.nodes[key]; ok {
		return *n.item, true
	}
	return TreeItem[K]{}, false
}

// Keys returns every key in preorder: each node before its children, as
// the rows read top to bottom with every branch expanded.
func (c *TreeCollection[K]) Keys() []K { return slices.Clone(c.order) }

// Roots returns the keys of the top-level nodes.
func (c *TreeCollection[K]) Roots() []K { return slices.Clone(c.roots) }

// Parent returns key's parent; false for a root or a key not in the tree.
func (c *TreeCollection[K]) Parent(key K) (K, bool) {
	n, ok := c.nodes[key]
	if !ok || !n.hasPar {
		var zero K
		return zero, false
	}
	return n.parent, true
}

// Level returns key's depth, 1 for a root (as AccessibilityLevel takes
// it), 0 for a key not in the tree.
func (c *TreeCollection[K]) Level(key K) int {
	if n, ok := c.nodes[key]; ok {
		return n.level
	}
	return 0
}

// Position returns key's 1-based place among its siblings and how many
// siblings there are, it included: what a screen reader says as "2 of 5".
func (c *TreeCollection[K]) Position(key K) (pos, size int) {
	if n, ok := c.nodes[key]; ok {
		return n.pos, n.siblings
	}
	return 0, 0
}

// Children returns key's children in order.
func (c *TreeCollection[K]) Children(key K) []K {
	if n, ok := c.nodes[key]; ok {
		return slices.Clone(n.children)
	}
	return nil
}

// IsLeaf reports whether key has no children.
func (c *TreeCollection[K]) IsLeaf(key K) bool {
	n, ok := c.nodes[key]
	return ok && len(n.children) == 0
}

// Disabled reports whether key or one of its ancestors is disabled.
func (c *TreeCollection[K]) Disabled(key K) bool {
	for n, ok := c.nodes[key]; ok; n, ok = c.nodes[n.parent] {
		if n.item.Disabled {
			return true
		}
		if !n.hasPar {
			break
		}
	}
	return false
}

// Descendants returns every node under key in preorder, key excluded.
func (c *TreeCollection[K]) Descendants(key K) []K {
	n, ok := c.nodes[key]
	if !ok {
		return nil
	}
	var out []K
	var walk func(keys []K)
	walk = func(keys []K) {
		for _, k := range keys {
			out = append(out, k)
			walk(c.nodes[k].children)
		}
	}
	walk(n.children)
	return out
}

// Ancestors returns key's ancestors from its root down to its parent.
func (c *TreeCollection[K]) Ancestors(key K) []K {
	var out []K
	for p, ok := c.Parent(key); ok; p, ok = c.Parent(p) {
		out = append(out, p)
	}
	slices.Reverse(out)
	return out
}

// leaves returns the leaves at or under key, in preorder.
func (c *TreeCollection[K]) leaves(key K) []K {
	if c.IsLeaf(key) {
		return []K{key}
	}
	var out []K
	for _, d := range c.Descendants(key) {
		if c.IsLeaf(d) {
			out = append(out, d)
		}
	}
	return out
}

// TreeRow is a row a tree shows: a node whose ancestors are all expanded,
// with what its view tells assistive technology.
type TreeRow[K comparable] struct {
	Key K
	// Level is 1 for a root.
	Level int
	// Position and Size are the node's 1-based place among its siblings
	// and their count.
	Position, Size int
	// Parent is the parent's key, valid when HasParent.
	Parent    K
	HasParent bool
	// Branch reports a node with children; Expanded whether they show.
	Branch, Expanded bool
}

// VisibleRows returns the rows that show while expanded reports the
// open branches: every root, and the children of each expanded branch
// that shows, in order. Rows are what a flat or virtualized tree renders,
// one per row; nil expanded expands nothing.
func (c *TreeCollection[K]) VisibleRows(expanded func(K) bool) []TreeRow[K] {
	var out []TreeRow[K]
	var walk func(keys []K)
	walk = func(keys []K) {
		for _, k := range keys {
			n := c.nodes[k]
			open := len(n.children) > 0 && expanded != nil && expanded(k)
			out = append(out, TreeRow[K]{
				Key: k, Level: n.level, Position: n.pos, Size: n.siblings,
				Parent: n.parent, HasParent: n.hasPar,
				Branch: len(n.children) > 0, Expanded: open,
			})
			if open {
				walk(n.children)
			}
		}
	}
	walk(c.roots)
	return out
}

// VisibleTreeRows returns the rows of items that show while expanded
// reports the open branches; it is NewTreeCollection(items).VisibleRows.
func VisibleTreeRows[K comparable](items []TreeItem[K], expanded func(K) bool) []TreeRow[K] {
	return NewTreeCollection(items).VisibleRows(expanded)
}

// TreeFromPaths builds the hierarchy of paths split at sep ("/" when
// empty), as a file tree from a list of files: each node's Key is its path
// up to it ("src/ui"), its Label the last part ("ui"). Nodes keep the
// order in which the paths first name them. Empty parts, as in "a//b" or a trailing "/",
// are skipped, and a path given twice adds one node.
func TreeFromPaths(paths []string, sep string) []TreeItem[string] {
	if sep == "" {
		sep = "/"
	}
	type dir struct {
		key, label string
		children   []*dir
		index      map[string]*dir
	}
	root := &dir{index: map[string]*dir{}}
	for _, p := range paths {
		at := root
		for part := range strings.SplitSeq(p, sep) {
			if part == "" {
				continue
			}
			next, ok := at.index[part]
			if !ok {
				key := part
				if at != root {
					key = at.key + sep + part
				}
				next = &dir{key: key, label: part, index: map[string]*dir{}}
				at.index[part] = next
				at.children = append(at.children, next)
			}
			at = next
		}
	}
	var build func(ds []*dir) []TreeItem[string]
	build = func(ds []*dir) []TreeItem[string] {
		if len(ds) == 0 {
			return nil
		}
		out := make([]TreeItem[string], len(ds))
		for i, d := range ds {
			out[i] = TreeItem[string]{Key: d.key, Label: d.label, Children: build(d.children)}
		}
		return out
	}
	return build(root.children)
}

// TreeCheck is a node's checkbox state.
type TreeCheck uint8

const (
	TreeUnchecked TreeCheck = iota
	TreeChecked
	// TreeIndeterminate is a branch with some of its leaves checked.
	TreeIndeterminate
)

func (s TreeCheck) String() string {
	switch s {
	case TreeChecked:
		return "checked"
	case TreeIndeterminate:
		return "indeterminate"
	}
	return "unchecked"
}

// TreeCheckStrategy is how checking a node spreads through a tree and
// which keys the checked value holds.
type TreeCheckStrategy uint8

const (
	// TreeCheckLeaf cascades, and the value holds only the checked leaves:
	// what a file picker uploads.
	TreeCheckLeaf TreeCheckStrategy = iota
	// TreeCheckTrunk cascades, and the value holds the topmost checked
	// nodes: a branch whose leaves are all checked stands for them.
	TreeCheckTrunk
	// TreeCheckBranch cascades, and the value holds every checked node,
	// branches and leaves.
	TreeCheckBranch
	// TreeCheckIndependent checks each node alone: no cascade and no
	// indeterminate state.
	TreeCheckIndependent
)

// checkedLeaves returns the leaves checked holds under the cascading
// strategies: the leaves under each checked node.
func (c *TreeCollection[K]) checkedLeaves(checked []K) map[K]bool {
	on := map[K]bool{}
	for _, k := range checked {
		if !c.Has(k) {
			continue
		}
		for _, l := range c.leaves(k) {
			on[l] = true
		}
	}
	return on
}

// TreeCheckedStates returns the state of every node of c for the checked
// value under strategy. With a cascading strategy a branch is checked when
// all its leaves are, indeterminate when some are; keys not in c are
// ignored.
func TreeCheckedStates[K comparable](c *TreeCollection[K], checked []K, strategy TreeCheckStrategy) map[K]TreeCheck {
	out := make(map[K]TreeCheck, c.Len())
	if strategy == TreeCheckIndependent {
		for _, k := range c.order {
			out[k] = TreeUnchecked
		}
		for _, k := range checked {
			if c.Has(k) {
				out[k] = TreeChecked
			}
		}
		return out
	}
	on := c.checkedLeaves(checked)
	// Postorder: a branch's state comes from its children's.
	var walk func(k K) (all, some bool)
	walk = func(k K) (all, some bool) {
		n := c.nodes[k]
		if len(n.children) == 0 {
			if on[k] {
				out[k] = TreeChecked
				return true, true
			}
			out[k] = TreeUnchecked
			return false, false
		}
		all = true
		for _, ch := range n.children {
			a, s := walk(ch)
			all = all && a
			some = some || s
		}
		switch {
		case all:
			out[k] = TreeChecked
		case some:
			out[k] = TreeIndeterminate
		default:
			out[k] = TreeUnchecked
		}
		return all, some
	}
	for _, r := range c.roots {
		walk(r)
	}
	return out
}

// ToggleTreeChecked returns the checked value after the user toggles key
// under strategy. With a cascading strategy a node whose enabled leaves
// are all checked unchecks them and any other node checks them; disabled
// leaves keep their state.
// The value comes back in preorder, holding what strategy says. A key not
// in c, or a disabled one, leaves the value as it was.
func ToggleTreeChecked[K comparable](c *TreeCollection[K], checked []K, key K, strategy TreeCheckStrategy) []K {
	if !c.Has(key) || c.Disabled(key) {
		return slices.Clone(checked)
	}
	if strategy == TreeCheckIndependent {
		if slices.Contains(checked, key) {
			return slices.DeleteFunc(slices.Clone(checked), func(k K) bool { return k == key })
		}
		return c.preorder(append(slices.Clone(checked), key))
	}
	on := c.checkedLeaves(checked)
	// Checked once every leaf it can change is: a disabled leaf left
	// unchecked does not keep its branch checking forever.
	turnOn := false
	for _, l := range c.leaves(key) {
		if !c.Disabled(l) && !on[l] {
			turnOn = true
		}
	}
	for _, l := range c.leaves(key) {
		if !c.Disabled(l) {
			on[l] = turnOn
		}
	}
	var leaves []K
	for _, k := range c.order {
		if on[k] {
			leaves = append(leaves, k)
		}
	}
	if strategy == TreeCheckLeaf {
		return leaves
	}
	states := TreeCheckedStates(c, leaves, TreeCheckLeaf)
	var out []K
	for _, k := range c.order {
		if states[k] != TreeChecked {
			continue
		}
		if strategy == TreeCheckTrunk {
			if p, ok := c.Parent(k); ok && states[p] == TreeChecked {
				continue
			}
		}
		out = append(out, k)
	}
	return out
}

// preorder returns the keys of c among keys, once each, in preorder.
func (c *TreeCollection[K]) preorder(keys []K) []K {
	set := map[K]bool{}
	for _, k := range keys {
		set[k] = true
	}
	var out []K
	for _, k := range c.order {
		if set[k] {
			out = append(out, k)
		}
	}
	return out
}
