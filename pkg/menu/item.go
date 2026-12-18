package menu

import (
	"slices"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

type itemKind uint8

const (
	kindItem itemKind = iota
	kindCheckbox
	kindRadio
	kindSub
)

// item is one item of a level, or one Root.Items declares.
type item struct {
	lv       *level
	ref      *core.Ref
	kind     itemKind
	value    string
	label    func() string
	disabled func() bool
	// keepOpen keeps the menu open once the item is activated.
	keepOpen bool
	shortcut string
	checked  func() bool
	onSelect func(string, *primitive.Details)
	act      *primitive.Action
	// toggle checks a checkbox item or selects a radio item for reason.
	toggle func(reason behavior.Reason)
	// sub is the submenu a SubTrigger opens.
	sub *level
	// top marks a declared item at the top level of Root.Items.
	top bool
}

var itemKey = core.NewKey[*item]("nsgo-ui/menu.item", nil)

func (it *item) isChecked() bool { return it.checked != nil && it.checked() }

// register adds it to its level and the menu until cx is cleaned up.
func (lv *level) register(cx *core.Scope, it *item) {
	m := lv.m
	lv.items = append(lv.items, it)
	m.all = append(m.all, it)
	cx.Cleanup(func() {
		lv.items = slices.DeleteFunc(lv.items, func(e *item) bool { return e == it })
		m.all = slices.DeleteFunc(m.all, func(e *item) bool { return e == it })
		if lv.over == it {
			lv.over = nil
		}
	})
}

// bind registers it, mounted as v with role, in the level and binds v as
// one of its items: focused by the keys, the pointer resting on it and
// typeahead, and activated by a press, Enter or Space.
func (lv *level) bind(cx *core.Scope, it *item, v core.View, role core.Role, destructive bool) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	it.lv, it.ref = lv, v.Ref
	if it.label == nil {
		it.label = primitive.LabelOf(v, it.value)
	}
	lv.register(cx, it)
	itemKey.Provide(cx, it)
	lv.Track(cx, it.act)

	press := func(core.PressEvent) {
		// A pointer press focuses the item, as resting on it does, so the
		// keys go on from it while the menu stays open.
		if !it.ref.HoldsFocus() {
			lv.roving.Focus(it.ref)
		}
		_, _ = lv.m.activate(cx, it, behavior.ReasonItemPress, false)
	}
	if it.kind == kindSub {
		press = func(ev core.PressEvent) { it.sub.openFromTrigger(ev.Keyboard) }
	}
	v = primitive.Part{
		Scope:     cx,
		Role:      role,
		LabelFunc: it.label,
		Checked:   it.checked,
		OnPress:   press,
		OnKeyDown: func(ev core.KeyEvent) bool {
			if ev.Modifiers == (core.Modifiers{}) {
				switch {
				case it.kind == kindSub && ev.Key == openKey(cx):
					it.sub.openFromTrigger(true)
					return true
				case lv.parent != nil && ev.Key == closeKey(cx):
					lv.closeToTrigger(behavior.ReasonKeyboard)
					return true
				case lv.m.bar != nil && lv.m.bar.Vertical() && lv.parent == nil && ev.Key == closeKey(cx):
					_ = lv.SetOpen(false, behavior.ReasonKeyboard)
					return true
				case lv.m.bar != nil && !lv.m.bar.Vertical() && ev.Key == openKey(cx):
					return lv.m.bar.Move(lv.m.barEntry, 1, behavior.ReasonKeyboard)
				case lv.m.bar != nil && !lv.m.bar.Vertical() && lv.parent == nil && ev.Key == closeKey(cx):
					return lv.m.bar.Move(lv.m.barEntry, -1, behavior.ReasonKeyboard)
				}
			}
			ch, ok := behavior.IsTypeaheadKey(ev)
			return ok && lv.seek(ch, it)
		},
		PartStates: func() core.PartStates {
			var st core.PartStates
			if destructive {
				st.Data = append(st.Data, "destructive")
			}
			if it.checked != nil {
				if it.checked() {
					st.Data = append(st.Data, "checked")
				} else {
					st.Data = append(st.Data, "unchecked")
				}
			}
			return st
		},
	}.Bind(v)
	v = hideWhen(it.act.Bind(v), lv.replaced)
	enter, leave := v.OnMouseEnter, v.OnMouseLeave
	// Where the pointer is comes from its moves: entering and leaving
	// do not say on every platform.
	v.OnMouseEnter = func(ev core.MouseEvent) {
		lv.over = it
		if enter != nil {
			enter(ev)
		}
	}
	v.OnMouseLeave = func(ev core.MouseEvent) {
		if lv.over == it {
			lv.over = nil
		}
		if leave != nil {
			leave(ev)
		}
	}
	it.disabled = v.Disabled
	return lv.roving.Bind(cx, v, behavior.RovingItem{Disabled: v.Disabled})
}

// activate runs the item's OnSelect and the Root's for reason, then checks
// a checkbox item or selects a radio item and runs the item's OnAction;
// once that succeeds the menu closes, unless one of them canceled or the
// item keeps it open, returning the item's value to the Controller's Open
// callbacks. For an agent it returns the action's agent.Pending.
func (m *root) activate(cx *core.Scope, it *item, reason behavior.Reason, forAgent bool) (any, error) {
	if it.act.Pending() {
		return nil, primitive.ErrPending
	}
	var d *primitive.Details
	if !primitive.Dispatch(cx, reason, func(dd *primitive.Details) {
		d = dd
		if it.onSelect != nil {
			it.onSelect(it.value, d)
		}
		if !d.Canceled() && m.onSelect != nil {
			m.onSelect(it.value, d)
		}
	}) {
		return nil, primitive.ErrCanceled
	}
	if it.toggle != nil {
		it.toggle(reason)
	}
	m.Component().Emit("activated", nil, it.value, d)
	session := m.Session()
	done := func(d *primitive.Details, err error) {
		if err == nil && !d.Canceled() && !it.keepOpen && m.Session() == session {
			_ = m.CloseWith(it.value, reason)
		}
	}
	switch {
	case it.act == nil:
		done(d, nil)
	case forAgent:
		return it.act.Agent(reason, done)
	default:
		it.act.Start(reason, done)
	}
	return it.value, nil
}

// Item is one action in the menu. Its View defaults to RoleMenuItem;
// View.Label names it for typeahead, agents and screen readers (Value when
// empty) and View.Disabled keeps it from being focused or activated.
type Item struct {
	View core.View
	// Value identifies the item to OnSelect and agents.
	Value string
	// OnSelect runs when the item is activated; Details.Cancel keeps the
	// menu open and skips Root.OnSelect and OnAction.
	OnSelect func(value string, details *primitive.Details)
	// OnAction runs after OnSelect and may finish later: until it does the
	// item is pending (busy, its presses ignored) and the menu stays open;
	// it closes once the action succeeds, and a failure leaves the item
	// and the menu's agent component in the error state.
	OnAction primitive.AsyncAction
	// KeepOpen keeps the menu open once the item is activated.
	KeepOpen bool
	// Destructive marks an item that deletes or discards something; it
	// shows the "destructive" data state.
	Destructive bool
	// Shortcut is the key chord that does what the item does elsewhere in
	// the app, which a Shortcut part inside the item shows. It is a hint
	// only: Root.Items registers the shortcuts it declares.
	Shortcut string
}

// Render implements core.Node.
func (i Item) Render(cx *core.Scope) core.Node {
	lv := use(cx)
	it := &item{value: i.Value, keepOpen: i.KeepOpen, shortcut: i.Shortcut, onSelect: i.OnSelect,
		act: overlay.Action(cx, primitive.ActionOptions{Run: i.OnAction})}
	return lv.bind(cx, it, i.View, core.RoleMenuItem, i.Destructive)
}

// CheckboxItem is an item that turns an option on and off; its View
// defaults to RoleMenuItemCheckbox. Activating it keeps the menu open
// unless CloseOnSelect.
type CheckboxItem struct {
	View core.View
	// Value identifies the item to OnSelect and agents.
	Value string
	// Checked makes the item controlled; OnCheckedChange then stores
	// changes, which it may cancel.
	Checked         func() bool
	DefaultChecked  bool
	OnCheckedChange func(checked bool, details *primitive.Details)
	// OnSelect runs as the item is activated, before it changes;
	// Details.Cancel leaves it as it is.
	OnSelect func(value string, details *primitive.Details)
	// CloseOnSelect closes the menu once the item is activated.
	CloseOnSelect bool
	// Destructive and Shortcut are Item's.
	Destructive bool
	Shortcut    string
}

// Render implements core.Node.
func (c CheckboxItem) Render(cx *core.Scope) core.Node {
	lv := use(cx)
	v := c.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	label := primitive.LabelOf(v, c.Value)
	st := primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    c.Checked,
		Default:  c.DefaultChecked,
		OnChange: c.OnCheckedChange,
		Disabled: v.Disabled,
	})
	comp := primitive.New(cx, primitive.Spec{Kind: "checkbox", LabelFunc: label, Ref: v.Ref, Role: core.RoleMenuItemCheckbox})
	primitive.Expose(comp, "checked", st)
	set := func(checked bool) (any, error) {
		if st.Set(checked, behavior.ReasonImperative) || st.Peek() == checked {
			return checked, nil
		}
		if err := primitive.Blocked(comp, st, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		return nil, primitive.ErrCanceled
	}
	comp.Action("setChecked", func(args []any) (any, error) {
		checked, err := primitive.ArgBool(args, "setChecked")
		if err != nil {
			return nil, err
		}
		return set(checked)
	})
	comp.Action("toggle", func([]any) (any, error) { return set(!st.Peek()) })
	it := &item{kind: kindCheckbox, value: c.Value, label: label, keepOpen: !c.CloseOnSelect, shortcut: c.Shortcut,
		checked: st.Get, onSelect: c.OnSelect,
		toggle: func(reason behavior.Reason) { st.Set(!st.Peek(), reason) }}
	return lv.bind(cx, it, v, core.RoleMenuItemCheckbox, c.Destructive)
}

type radioGroup struct {
	st     *primitive.State[string]
	items  *primitive.ItemSet
	choice *primitive.Choice
}

var radioKey = core.NewKey[*radioGroup]("nsgo-ui/menu.radio", nil)

// RadioGroup holds RadioItems of which one is chosen; its View defaults to
// RoleGroup and is named by View.Label or its GroupLabel. Agents see it
// as a "radiogroup" with "setValue".
type RadioGroup struct {
	View core.View
	// Value makes the group controlled; OnValueChange then stores changes,
	// which it may cancel.
	Value         func() string
	DefaultValue  string
	OnValueChange func(value string, details *primitive.Details)
}

// Render implements core.Node.
func (g RadioGroup) Render(cx *core.Scope) core.Node {
	use(cx)
	v := g.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	rg := &radioGroup{items: primitive.NewItemSet(cx)}
	rg.st = primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    g.Value,
		Default:  g.DefaultValue,
		OnChange: g.OnValueChange,
		Disabled: v.Disabled,
	})
	gr := &group{label: new(core.Ref)}
	own := primitive.LabelOf(v, "")
	label := func() string {
		if l := own(); l != "" || gr.name == nil {
			return l
		}
		return gr.name()
	}
	comp := primitive.New(cx, primitive.Spec{Kind: "radiogroup", LabelFunc: label, Ref: v.Ref, Role: core.RoleGroup, Closed: true})
	rg.choice = primitive.NewChoice(comp, rg.st, rg.items.Items)
	radioKey.Provide(cx, rg)
	groupKey.Provide(cx, gr)
	return primitive.Part{Role: core.RoleGroup, LabelledBy: []*core.Ref{gr.label}}.Bind(v)
}

// RadioItem is a choice inside a RadioGroup; its View defaults to
// RoleMenuItemRadio. Activating it chooses it and keeps the menu open
// unless CloseOnSelect.
type RadioItem struct {
	View core.View
	// Value is the group's value while the item is chosen.
	Value string
	// OnSelect runs as the item is activated, before it is chosen;
	// Details.Cancel leaves the choice as it is.
	OnSelect func(value string, details *primitive.Details)
	// CloseOnSelect closes the menu once the item is activated.
	CloseOnSelect bool
	// Destructive and Shortcut are Item's.
	Destructive bool
	Shortcut    string
}

// Render implements core.Node.
func (r RadioItem) Render(cx *core.Scope) core.Node {
	lv := use(cx)
	rg := radioKey.Use(cx)
	if rg == nil {
		panic("menu: RadioItem rendered outside menu.RadioGroup")
	}
	v := r.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	label := primitive.LabelOf(v, r.Value)
	rg.items.Add(cx, v.Ref, r.Value, label, v.Disabled)
	it := &item{kind: kindRadio, value: r.Value, label: label, keepOpen: !r.CloseOnSelect, shortcut: r.Shortcut,
		checked: func() bool { return rg.choice.Is(r.Value) }, onSelect: r.OnSelect,
		toggle: func(reason behavior.Reason) { rg.st.Set(r.Value, reason) }}
	return lv.bind(cx, it, v, core.RoleMenuItemRadio, r.Destructive)
}

func useItem(cx *core.Scope, part string) *item {
	it := itemKey.Use(cx)
	if it == nil {
		panic("menu: " + part + " rendered outside a menu item")
	}
	return it
}

// ItemIndicator shows inside a CheckboxItem or RadioItem while it is
// checked, as its check mark; it is hidden otherwise, and from screen
// readers, which hear the item's checked state. It shows the "checked" and
// "unchecked" data states.
type ItemIndicator struct{ View core.View }

// Render implements core.Node.
func (i ItemIndicator) Render(cx *core.Scope) core.Node {
	it := useItem(cx, "ItemIndicator")
	v := i.View
	v.NoFocus = true
	v = hideWhen(v, func() bool { return !it.isChecked() })
	return primitive.Part{
		Hidden: func() bool { return true },
		PartStates: func() core.PartStates {
			if it.isChecked() {
				return core.PartStates{Data: []string{"checked"}}
			}
			return core.PartStates{Data: []string{"unchecked"}}
		},
	}.Bind(v)
}

// ItemIcon is an item's decorative icon, hidden from screen readers.
type ItemIcon struct{ View core.View }

// Render implements core.Node.
func (i ItemIcon) Render(cx *core.Scope) core.Node {
	useItem(cx, "ItemIcon")
	v := i.View
	v.NoFocus = true
	return primitive.Part{Hidden: func() bool { return true }}.Bind(v)
}

// Shortcut shows the item's Shortcut as the platform writes it, "⇧⌘S" on
// Apple platforms and "Ctrl+Shift+S" elsewhere, unless its View has
// children of its own; screen readers skip it.
type Shortcut struct{ View core.View }

// Render implements core.Node.
func (s Shortcut) Render(cx *core.Scope) core.Node {
	it := useItem(cx, "Shortcut")
	v := s.View
	v.NoFocus = true
	if len(v.Children) == 0 && it.shortcut != "" {
		v.Children = []core.Node{core.Text{ContentFunc: func() string { return behavior.FormatShortcut(cx, it.shortcut) }}}
	}
	return primitive.Part{Hidden: func() bool { return true }}.Bind(v)
}
