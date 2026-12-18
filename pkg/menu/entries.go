package menu

import (
	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Entry is one item of a menu declared as data in Root.Items: an action, a
// checkbox item when Checked is set, a separator, or a submenu when it has
// Children.
type Entry struct {
	// Value identifies the item; Label names it.
	Value string
	Label string
	// Shortcut is a key chord that activates the item whether the menu is
	// open or not, for ReasonKeyboard, while the Root is mounted; the
	// item's Shortcut part shows it.
	Shortcut    string
	Disabled    bool
	Destructive bool
	// Separator makes the entry a Separator.
	Separator bool
	// Checked makes the entry a CheckboxItem, controlled by Checked and
	// OnCheckedChange.
	Checked         func() bool
	OnCheckedChange func(checked bool, details *primitive.Details)
	// OnSelect, OnAction and KeepOpen are Item's.
	OnSelect func(value string, details *primitive.Details)
	OnAction primitive.AsyncAction
	KeepOpen bool
	// Children make the entry a submenu holding them.
	Children []Entry
}

// declare records the items entries declare, with their shortcuts.
func (r *root) declare(cx *core.Scope, entries []Entry) {
	var walk func(list []Entry, top bool)
	walk = func(list []Entry, top bool) {
		for _, e := range list {
			switch {
			case e.Separator:
				continue
			case len(e.Children) > 0:
				walk(e.Children, false)
				continue
			}
			it := r.declared(cx, e)
			it.top = top
			r.data = append(r.data, it)
			if e.Shortcut == "" {
				continue
			}
			behavior.NewShortcut(cx, behavior.ShortcutOptions{
				Key:     e.Shortcut,
				Enabled: func() bool { return !e.Disabled },
				OnTrigger: primitive.KeyHandler(cx, func() {
					// The rendered item, which shows what it does, runs it.
					target := it
					for _, m := range r.all {
						if m.value == e.Value && m.kind != kindSub {
							target = m
							break
						}
					}
					_, _ = r.activate(cx, target, behavior.ReasonKeyboard, false)
				}),
			})
		}
	}
	walk(entries, true)
}

// declared returns the item e declares, for activation while no Entries
// part renders it.
func (r *root) declared(cx *core.Scope, e Entry) *item {
	it := &item{value: e.Value, label: func() string { return e.Label }, keepOpen: e.KeepOpen, shortcut: e.Shortcut,
		onSelect: e.OnSelect, act: overlay.Action(cx, primitive.ActionOptions{Run: e.OnAction})}
	if e.Disabled {
		it.disabled = func() bool { return true }
	}
	if e.Checked != nil {
		it.kind, it.checked, it.keepOpen = kindCheckbox, e.Checked, true
		it.toggle = func(reason behavior.Reason) {
			if e.OnCheckedChange != nil {
				primitive.Dispatch(cx, reason, func(d *primitive.Details) { e.OnCheckedChange(!e.Checked(), d) })
			}
		}
	}
	r.Track(cx, it.act)
	return it
}

// Entries renders the items Root.Items declares, in Content: each entry's
// view comes from Item, a separator's from Separator and a submenu's
// SubContent view from Sub, the entries' Children following its own. Item
// views get the entry's Label as their accessibility label and, without
// children of their own, its text.
type Entries struct {
	// Item returns the view of an item's row or a submenu's trigger; nil
	// renders bare views.
	Item func(e Entry) core.View
	// Separator returns a separator's view; nil renders a bare view.
	Separator func(e Entry) core.View
	// Sub returns the view of a submenu's SubContent; nil renders a bare
	// view.
	Sub func(e Entry) core.View
}

// Render implements core.Node.
func (es Entries) Render(cx *core.Scope) core.Node {
	return core.Group(es.nodes(useRoot(cx).entries))
}

func (es Entries) view(e Entry, fn func(Entry) core.View) core.View {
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
	if e.Disabled && v.Disabled == nil {
		v.Disabled = func() bool { return true }
	}
	return v
}

func (es Entries) nodes(list []Entry) []core.Node {
	out := make([]core.Node, 0, len(list))
	for _, e := range list {
		switch {
		case e.Separator:
			var v core.View
			if es.Separator != nil {
				v = es.Separator(e)
			}
			out = append(out, Separator{View: v})
		case len(e.Children) > 0:
			sv := core.View{}
			if es.Sub != nil {
				sv = es.Sub(e)
			}
			sv.Children = append(sv.Children, es.nodes(e.Children)...)
			out = append(out, Sub{Label: e.Label, Children: []core.Node{
				SubTrigger{Value: e.Value, View: es.view(e, es.Item)},
				SubContent{View: sv},
			}})
		case e.Checked != nil:
			out = append(out, CheckboxItem{Value: e.Value, View: es.view(e, es.Item), Checked: e.Checked,
				OnCheckedChange: e.OnCheckedChange, OnSelect: e.OnSelect, Destructive: e.Destructive, Shortcut: e.Shortcut})
		default:
			out = append(out, Item{Value: e.Value, View: es.view(e, es.Item), OnSelect: e.OnSelect, OnAction: e.OnAction,
				KeepOpen: e.KeepOpen, Destructive: e.Destructive, Shortcut: e.Shortcut})
		}
	}
	return out
}
