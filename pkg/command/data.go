package command

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Entry is a command declared as data in Root.Items: a command, a
// separator, a group of commands headed by its Label, or a command opening
// a page that lists its Children.
type Entry struct {
	// Value identifies the command, and names the page it opens; its
	// Label when empty. Values must be unique within a Root.
	Value string
	// Label is the text shown and matched.
	Label string
	// Keywords are more words the query matches the command by.
	Keywords []string
	Disabled bool
	// Shortcut is a key chord running the command while the Root is
	// mounted, on any page and whatever the query; a Shortcut part shows
	// it.
	Shortcut string
	// OnSelect and OnAction are Item's.
	OnSelect func(value string, details *primitive.Details)
	OnAction primitive.AsyncAction
	// Separator makes the entry a divider, shown between commands that
	// match.
	Separator bool
	// Group makes the entry a group of its Children headed by Label.
	Group bool
	// Children make a command open a page listing them, or are a Group's
	// commands.
	Children []Entry
}

func (r *root) items() []Entry {
	if r.opts.ItemsFunc != nil {
		return r.opts.ItemsFunc()
	}
	return r.opts.Items
}

func (r *root) emptyItems() []Entry {
	if r.opts.EmptyItemsFunc != nil {
		return r.opts.EmptyItemsFunc()
	}
	return r.opts.EmptyItems
}

func (r *root) hasEmptyItems() bool {
	return r.opts.EmptyItemsFunc != nil || r.opts.EmptyItems != nil
}

// flatten returns every data command and separator, with the page and
// group it is in: Items', then EmptyItems'.
func (r *root) flatten() []*entry {
	var out []*entry
	var walk func(list []Entry, page, heading string, empty bool)
	walk = func(list []Entry, page, heading string, empty bool) {
		for _, x := range list {
			switch {
			case x.Separator:
				out = append(out, &entry{data: true, sep: true, page: page, empty: empty, value: fmt.Sprintf("\x00separator %d", len(out))})
			case x.Group:
				walk(x.Children, page, x.Label, empty)
			default:
				value := x.Value
				if value == "" {
					value = x.Label
				}
				label := x.Label
				if label == "" {
					label = value
				}
				x.Value, x.Label = value, label
				e := &entry{data: true, src: x, value: value, label: func() string { return label },
					keywords: x.Keywords, heading: heading, page: page, empty: empty, shortcut: x.Shortcut,
					onSelect: x.OnSelect, onAction: x.OnAction}
				if x.Disabled {
					e.disabled = func() bool { return true }
				}
				out = append(out, e)
				if len(x.Children) > 0 {
					e.opens = value
					walk(x.Children, value, "", empty)
				}
			}
		}
	}
	walk(r.items(), "", "", false)
	walk(r.emptyItems(), "", "", true)
	return out
}

// dataShortcuts registers the shortcuts of the data commands.
func (r *root) dataShortcuts() core.Node {
	type bound struct{ value, key string }
	list := func() []bound {
		var out []bound
		for _, e := range r.tree.Get() {
			if e.shortcut != "" && !slices.ContainsFunc(out, func(b bound) bool { return b.value == e.value }) {
				out = append(out, bound{e.value, e.shortcut})
			}
		}
		return out
	}
	return core.Each(list, func(b bound) bound { return b }, func(cx *core.Scope, b func() bound, _ func() int) core.Node {
		v := core.Untracked(cx, b).value
		lookup := func() *entry {
			for _, e := range r.all() {
				if e.value == v {
					return e
				}
			}
			return nil
		}
		r.shortcut(cx, core.Untracked(cx, b).key, lookup)
		return nil
	})
}

// shortcut registers key as running the command lookup returns while the
// palette shows.
func (r *root) shortcut(cx *core.Scope, key string, lookup func() *entry) {
	behavior.NewShortcut(cx, behavior.ShortcutOptions{
		Key:          key,
		AllowInInput: true,
		OverModals:   r.dlg != nil,
		Enabled: func() bool {
			e := lookup()
			return e != nil && r.enabled(e) && (r.dlg == nil || r.dlg.open.Get())
		},
		OnTrigger: primitive.KeyHandler(cx, func() {
			if e := lookup(); e != nil {
				_, _ = r.run(e, behavior.ReasonKeyboard, false)
			}
		}),
	})
}

// entryView is the view fn makes of e, named and showing its label unless
// fn says otherwise.
func entryView(e Entry, fn func(Entry) core.View) core.View {
	var v core.View
	if fn != nil {
		v = fn(e)
	}
	if v.Label == "" && v.LabelFunc == nil {
		v.Label = e.Label
	}
	if len(v.Children) == 0 && e.Label != "" {
		v.Children = []core.Node{core.Text{Content: e.Label}}
	}
	return v
}

type rowKey struct {
	kind  behavior.ListRowKind
	value string
	empty bool
	label string
	item  int
}

// rowID keys a data row by its command's value, which outlives its place
// in the items as they change. Tracked.
func (r *root) rowID(row behavior.ListRow[int]) any {
	if row.Kind == behavior.ListRowGroup {
		return rowKey{kind: row.Kind, label: row.Label, item: row.Item}
	}
	e := r.tree.Get()[row.Key]
	return rowKey{kind: row.Kind, value: e.value, empty: e.empty}
}

// useBlock makes ref the view the data rows render in until cx is cleaned
// up.
func (r *root) useBlock(cx *core.Scope, ref *core.Ref) {
	r.block.Set(ref)
	cx.Cleanup(func() {
		if r.block.GetUntracked() == ref {
			r.block.Set(nil)
		}
	})
}

// Entries renders the data commands of Root.Items listed now, inside a
// List: in View, a command's view from Item, a group's heading from
// Heading and a separator's view from Separator. Item views get the
// command's Label as their accessibility label and, without children of
// their own, its text. Data commands rank best match first.
type Entries struct {
	View core.View
	// Item returns the view of a command; nil renders bare views.
	Item func(e Entry) core.View
	// Heading returns the view of a group's heading; nil renders none.
	Heading func(label string) core.View
	// Separator returns a separator's view; nil renders a bare view.
	Separator func() core.View
}

// Render implements core.Node.
func (es Entries) Render(cx *core.Scope) core.Node {
	r := use(cx, "Entries")
	v := es.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	r.useBlock(cx, v.Ref)
	v.Children = append(slices.Clip(v.Children), core.Each(r.rows.Get,
		func(row behavior.ListRow[int]) any { return r.rowID(row) },
		func(cx *core.Scope, row func() behavior.ListRow[int], _ func() int) core.Node {
			x := core.Untracked(cx, row)
			switch x.Kind {
			case behavior.ListRowGroup:
				if es.Heading == nil {
					return nil
				}
				return es.Heading(x.Label)
			case behavior.ListRowSeparator:
				var sv core.View
				if es.Separator != nil {
					sv = es.Separator()
				}
				return primitive.Part{Hidden: func() bool { return true }, NoFocus: true}.Bind(sv)
			}
			e := core.Untracked(cx, r.tree.Get)[x.Key]
			return r.bindItem(cx, entryView(e.src, es.Item), e, nil)
		}))
	return v
}

// VirtualList renders the data commands listed now near the viewport of a
// core.List (behavior.Virtualizer), inside a List: the keys still move
// through every command, scrolling the highlighted one into view, the list
// scrolled near its end runs Root.OnLoadMore, and each command tells
// assistive technology its position among the results ("3 of 600") as its
// description.
type VirtualList struct {
	View core.List
	// Row returns the view of command e; row.Kept reports a copy rendered
	// outside the window so the highlight stays on it, which needs a
	// TestID of its own. The view gets e's Label as its accessibility
	// label unless it has one.
	Row func(cx *core.Scope, e Entry, row behavior.VirtualRow) core.View
	// Heading and Separator render a group's heading and a separator.
	Heading   func(cx *core.Scope, label string) core.Node
	Separator func(cx *core.Scope) core.Node
	// EstimatedSize is a row's expected size before it is measured; 40
	// when 0.
	EstimatedSize core.Points
}

// Render implements core.Node.
func (l VirtualList) Render(cx *core.Scope) core.Node {
	r := use(cx, "VirtualList")
	v := behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
		Count:         func() int { return len(r.rows.Get()) },
		Key:           func(i int) any { return r.rowID(r.rows.Get()[i]) },
		EstimatedSize: l.EstimatedSize,
		Keep: func() []int {
			cur := r.value.Get()
			tree := r.tree.Get()
			for i, row := range r.rows.Get() {
				if row.Kind == behavior.ListRowOption && cur != "" && tree[row.Key].value == cur {
					return []int{i}
				}
			}
			return nil
		},
		OnEnd: func() { r.loadMore(len(core.Untracked(r.cx, r.listed))) },
		Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
			rows := core.Untracked(cx, r.rows.Get)
			i := core.Untracked(cx, row.Index)
			if i < 0 || i >= len(rows) {
				return nil
			}
			x := rows[i]
			switch x.Kind {
			case behavior.ListRowGroup:
				if l.Heading == nil {
					return nil
				}
				return l.Heading(cx, x.Label)
			case behavior.ListRowSeparator:
				if l.Separator == nil {
					return nil
				}
				return l.Separator(cx)
			}
			if l.Row == nil {
				return nil
			}
			e := core.Untracked(cx, r.tree.Get)[x.Key]
			rv := l.Row(cx, e.src, row)
			if rv.Label == "" && rv.LabelFunc == nil {
				rv.Label = e.src.Label
			}
			return r.bindItem(cx, rv, e, func() string {
				list := r.listed()
				if i := slices.IndexFunc(list, func(x *entry) bool { return x.value == e.value }); i >= 0 {
					return fmt.Sprintf("%d of %d", i+1, len(list))
				}
				return ""
			})
		},
	})
	r.virt.Set(v)
	r.useBlock(cx, v.Ref())
	cx.Cleanup(func() {
		if r.virt.GetUntracked() == v {
			r.virt.Set(nil)
		}
	})
	return v.List(l.View)
}
