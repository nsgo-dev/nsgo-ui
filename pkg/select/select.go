// Package selectctl (imported from .../select) is a headless select: a
// trigger that opens a list of items in a popup, or a sheet, and shows the
// chosen one, or with Multiple several.
//
//	selectctl.Root[string]{
//		Items: []selectctl.Option[string]{{Value: "apple", Label: "Apple"}, ...},
//		View: core.View{Children: []core.Node{
//			selectctl.Label{View: ...},                   // "Fruit"
//			selectctl.Trigger{View: core.View{Children: []core.Node{
//				selectctl.Value{Placeholder: "Pick a fruit"},
//				selectctl.ValueIcon{View: ...},
//			}}},
//			selectctl.Clear{View: ...},
//			selectctl.Content{View: core.View{Children: []core.Node{
//				selectctl.Input{},                         // search
//				selectctl.List{Item: func(cx *core.Scope) core.Node {
//					return selectctl.Item{View: core.View{Children: []core.Node{
//						selectctl.ItemText{}, selectctl.ItemIndicator{View: ...},
//					}}}
//				}},
//				selectctl.Empty{View: ...},
//			}}},
//		}},
//	}
//
// The select is built on core: the popup is an overlay placed against the
// trigger, or a sheet, and the keys and choices are the select's own. Up,
// Down, Return and Space open the list from the focused trigger, which
// keeps the keyboard, letters typed on the closed trigger choose an item
// (typeahead), the open list starts on the chosen item, over the trigger
// unless NoItemAlign or Multiple, the arrows, Home, End and the Page keys
// move the highlight, letters jump it while the popup has no Input, Return
// or a press chooses, and on desktops a press on the trigger dragged onto
// an item and released there chooses it. One value closes the list as it
// is chosen; with Multiple a choice toggles an item and the list stays
// open. The rows are virtualized, so a list may be long, and an Input
// filters them by label. Items may load later: Loading and Error drive
// Status, OnLoadMore runs near the rows' end, and a value no item holds yet
// shows ValueLabel's label.
//
// The value and the open state change with cancelable changes, their
// reasons and sources.
//
// Changes report behavior.ReasonItemPress for a press on an item,
// behavior.ReasonKeyboard for Return or Space on it, ReasonTypeahead for
// letters on the closed trigger, ReasonClearPress for Clear,
// ReasonSelectAll for SelectAll, behavior.ReasonImperative for a
// Controller or an agent and behavior.ReasonReset for a form reset;
// Details.Cancel keeps the value. The open state reports
// behavior.ReasonTriggerPress, ReasonEscapeKey, ReasonOutsidePress,
// ReasonBackdropPress, ReasonSwipe and ReasonSelect.
//
// The Root shows data-slot "select" and "open" or "closed", "disabled",
// "readonly", "invalid", "filled" and "placeholder"; the parts show
// "select-label", "select-trigger" (with "popup-open" and "placeholder"),
// "select-value-icon", "select-clear",
// "select-content" ("open", "side", "align", "presentation=sheet", and the
// anchor-width / -height, available-width / -height and
// transform-origin-x / -y variables), "select-list", "select-item"
// ("highlighted", "selected", "disabled") with "select-item-icon" and
// "select-item-indicator", "select-group", "select-separator",
// "select-empty", "select-status" ("loading", "error"), "select-all"
// ("checked", "unchecked", "indeterminate") and "select-arrow" ("side").
// The Value, Input, ItemText and GroupLabel parts are a core.Text or a
// core.Input, which show no data states.
//
// Inside a field.Root the field names the trigger; inside a form.Root it
// submits each chosen key, formatted, under Name. Root registers a
// "select" component with the active agent.Bridge exposing "value" (the
// chosen key's name, or a list of them with Multiple), "open",
// "multiple" and the items, with the "setValue", "toggle", "clear",
// "selectAll" (Multiple), "open", "close" and "setOpen" actions.
package selectctl

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/internal/pick"
	"github.com/nsgo-dev/nsgo-ui/internal/popuplist"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/input"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Reasons of the changes only a select makes.
var (
	// ReasonTypeahead is a letter typed on the closed trigger.
	ReasonTypeahead = behavior.NewReason("typeahead")
	// ReasonSelectAll is the SelectAll part pressed.
	ReasonSelectAll = behavior.NewReason("selectAll")
	// ReasonClearPress is the Clear part pressed.
	ReasonClearPress = input.ReasonClearPress
)

// Option is one item of a select.
type Option[K comparable] struct {
	Value K
	// Label is the text shown and matched by the search; the key's name
	// when empty.
	Label    string
	Disabled bool
	// Group is the header of the group the item is in: adjacent items of
	// one group show under one Group.
	Group string
}

// Root is a select of items keyed by K. Its View is the element holding
// the parts; View.Label names the select (the enclosing field's label
// when empty) and View.Disabled disables every part.
type Root[K comparable] struct {
	View core.View
	// Items, or ItemsFunc when non-nil, are every item in order.
	Items     []Option[K]
	ItemsFunc func() []Option[K]
	// Multiple holds any number of chosen items.
	Multiple bool
	// Value makes the value controlled; OnValueChange must store it. One
	// value holds at most one key.
	Value func() []K
	// DefaultValue is the initial value when Value is nil.
	DefaultValue []K
	// OnValueChange runs before each change; Details.Cancel keeps the
	// value.
	OnValueChange func(value []K, details *primitive.Details)
	// OnValueCommit reports each change once it is applied.
	OnValueCommit func(value []K, details *primitive.Details)
	// Controller, when set, reads and sets the value from outside.
	Controller *primitive.StateController[[]K]
	// Open makes the list's open state controlled; OnOpenChange must
	// store it.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Query makes the Input search field's text controlled; OnQueryChange
	// must store accepted edits. DefaultQuery is the search field's text as
	// each opening starts when Query is nil.
	Query         func() string
	DefaultQuery  string
	OnQueryChange func(query string, details *primitive.Details)
	// ReadOnly keeps the trigger focusable but stops a person or an agent
	// from changing the value; the list does not open.
	ReadOnly func() bool
	// Name is what an enclosing form.Root submits each chosen key under;
	// empty takes the enclosing field.Root's Name.
	Name string
	// Format names a key for agents and forms, and keys the items; it
	// must name each key apart. fmt.Sprint when nil.
	Format func(K) string
	// ValueLabel is the label of a chosen key no item has, such as one
	// whose item has not loaded yet; its name when nil.
	ValueLabel func(K) string
	// Loading and Error say the items load, or why they failed, for
	// Status; OnLoadMore runs as the rows' end comes near.
	Loading    func() bool
	Error      func() error
	OnLoadMore func()
	// Presentation is PresentPopover by default, the list at the trigger;
	// PresentSheet shows a sheet along the window's bottom, and
	// PresentAuto does so on small touch screens.
	Presentation behavior.Presentation
	// NoItemAlign places the popup by Placement and Align rather than
	// with the chosen item over the trigger; Multiple always does.
	NoItemAlign bool
	// Placement, Align and Offset place the popup against the trigger,
	// below it at its start by default.
	Placement core.Placement
	Align     core.Align
	Offset    core.Points
	// KeepMounted keeps the popup's content, with its state, from its
	// first opening on.
	KeepMounted bool
	// TriggerRef is the Trigger's Ref, which a field's label and the form
	// focus; a new one when nil.
	TriggerRef *core.Ref
}

type root[K comparable] struct {
	cx       *core.Scope
	cfg      Root[K]
	comp     *primitive.Component
	set      *pick.Set[K]
	popup    *popuplist.Popup
	items    *core.Memo[[]Option[K]]
	format   func(K) string
	disabled func() bool
	readOnly func() bool
	trigger  *core.Ref
	focused  *core.Signal[bool]
	// latest is the last key of each name the select saw, chosen or
	// listed, so a name maps back to its key.
	latest map[string]K
}

var rootKey = core.NewKey[any]("nsgo-ui/select.root", nil)

// shared is what the parts not keyed by K use.
type shared interface {
	component() *primitive.Component
	editable() bool
	isOpen() bool
	filled() bool
	triggerRef() *core.Ref
	labels() []string
	allChosen() (all, some bool)
	selectAll()
	clear()
	bindTrigger(cx *core.Scope, v core.View) core.View
}

func use(cx *core.Scope, part string) shared {
	r, ok := rootKey.Use(cx).(shared)
	if !ok {
		panic("selectctl." + part + " must be rendered inside selectctl.Root")
	}
	return r
}

// Render implements core.Node.
func (c Root[K]) Render(cx *core.Scope) core.Node {
	v := c.View
	r := &root[K]{cx: cx, cfg: c, format: c.Format, latest: map[string]K{}, focused: core.NewSignal(cx, false)}
	if r.format == nil {
		r.format = func(k K) string { return fmt.Sprint(k) }
	}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "select",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       c.TriggerRef,
		Disabled:  v.Disabled,
		ReadOnly:  c.ReadOnly,
		Closed:    true,
	})
	r.trigger = r.comp.Ref()
	if r.trigger == nil {
		r.trigger = new(core.Ref)
	}
	r.disabled, r.readOnly = r.comp.Disabled, r.comp.ReadOnly
	r.items = core.NewMemoFunc(cx, func() []Option[K] {
		if c.ItemsFunc != nil {
			return c.ItemsFunc()
		}
		return c.Items
	}, slices.Equal[[]Option[K]])
	r.set = pick.New(cx, pick.Options[K]{
		Kind: "select", Value: c.Value, Default: c.DefaultValue, OnChange: c.OnValueChange, OnCommit: c.OnValueCommit,
		Multiple: c.Multiple, Disabled: r.disabled, ReadOnly: r.readOnly, Format: r.format,
	})
	c.Controller.Attach(cx, r.set.State)
	r.popup = popuplist.New(cx, popuplist.Options{
		Name:          "select",
		Component:     r.comp,
		Items:         r.entries,
		Open:          c.Open,
		DefaultOpen:   c.DefaultOpen,
		OnOpenChange:  c.OnOpenChange,
		Query:         c.Query,
		DefaultQuery:  c.DefaultQuery,
		OnQueryChange: c.OnQueryChange,
		Editable:      r.editable,
		Selected: func(name string) bool {
			k, ok := r.latest[name]
			return ok && slices.Contains(r.set.State.Get(), k)
		},
		Choose:       r.choose,
		Typeahead:    true,
		Loading:      c.Loading,
		Error:        c.Error,
		OnLoadMore:   c.OnLoadMore,
		Presentation: c.Presentation,
		Placement:    c.Placement,
		Align:        c.Align,
		Offset:       c.Offset,
		ItemAlign:    !c.NoItemAlign && !c.Multiple,
		KeepMounted:  c.KeepMounted,
		Focus:        func() *core.Ref { return r.trigger },
	})
	popuplist.Provide(cx, r.popup)
	rootKey.Provide(cx, shared(r))
	primitive.RegisterState(r.comp, r.set.State, primitive.FormValue{
		Name: c.Name,
		Entries: func() []any {
			cur := r.set.State.Get()
			out := make([]any, len(cur))
			for i, k := range cur {
				out[i] = r.format(k)
			}
			return out
		},
		Focus:    func() { r.trigger.Focus() },
		Disabled: r.disabled,
	})
	r.register()
	v.Ref = primitive.RefOr(v.Ref)
	v = primitive.Part{
		Slot:     primitive.Slot("select", ""),
		Disabled: r.disabled,
		ReadOnly: r.readOnly,
		Invalid:  r.comp.Invalid,
		PartStates: primitive.DataStates(func() []string {
			out := []string{primitive.OpenData(r.popup.IsOpen())}
			if r.disabled() {
				out = append(out, primitive.DataDisabled)
			}
			if r.comp.Invalid() {
				out = append(out, primitive.DataInvalid)
			}
			if r.filled() {
				out = append(out, primitive.DataFilled)
			} else {
				out = append(out, primitive.DataPlaceholder)
			}
			return out
		}),
	}.Bind(v)
	v = r.popup.Anchor(v)
	v.Children = append(slices.Clip(v.Children), r.keys())
	return v
}

func (r *root[K]) component() *primitive.Component  { return r.comp }
func (r *root[K]) editable() bool                   { return !r.disabled() && !r.readOnly() }
func (r *root[K]) isOpen() bool                     { return r.popup.IsOpen() }
func (r *root[K]) filled() bool                     { return len(r.set.State.Get()) > 0 }
func (r *root[K]) triggerRef() *core.Ref            { return r.trigger }
func (r *root[K]) labels() []string                 { return r.chosenLabels() }
func (r *root[K]) allChosen() (all bool, some bool) { return r.chosenOfEnabled() }
func (r *root[K]) label(it Option[K]) string        { return labelOf(it, r.format) }
func labelOf[K comparable](it Option[K], f func(K) string) string {
	if it.Label != "" {
		return it.Label
	}
	return f(it.Value)
}

// entries are the items as the popup holds them, keyed by name.
func (r *root[K]) entries() []popuplist.Entry {
	items := r.items.Get()
	out := make([]popuplist.Entry, len(items))
	for i, it := range items {
		name := r.format(it.Value)
		r.latest[name] = it.Value
		out[i] = popuplist.Entry{Value: name, Title: r.label(it), Disabled: it.Disabled, Group: it.Group}
	}
	return out
}

// chosenLabels are the chosen keys' labels, in their order, tracked.
func (r *root[K]) chosenLabels() []string {
	cur := r.set.State.Get()
	items := r.items.Get()
	out := make([]string, 0, len(cur))
	for _, k := range cur {
		if i := slices.IndexFunc(items, func(it Option[K]) bool { return it.Value == k }); i >= 0 {
			out = append(out, r.label(items[i]))
		} else if r.cfg.ValueLabel != nil {
			out = append(out, r.cfg.ValueLabel(k))
		} else {
			out = append(out, r.format(k))
		}
	}
	return out
}

// enabled are the keys of the enabled items, in order.
func (r *root[K]) enabled() []K {
	var out []K
	for _, it := range r.items.Get() {
		if !it.Disabled {
			out = append(out, it.Value)
		}
	}
	return out
}

// chosenOfEnabled reports whether every enabled item is chosen, and
// whether some are, tracked.
func (r *root[K]) chosenOfEnabled() (all, some bool) {
	n := 0
	cur := r.set.State.Get()
	enabled := r.enabled()
	for _, k := range enabled {
		if slices.Contains(cur, k) {
			n++
		}
	}
	return len(enabled) > 0 && n == len(enabled), n > 0
}

// choose takes the item at index chosen in the list for reason: one value
// closes the list, several toggle it.
func (r *root[K]) choose(index int, reason behavior.Reason) {
	items := core.Untracked(r.cx, r.items.Get)
	if index < 0 || index >= len(items) {
		return
	}
	k := items[index].Value
	if !r.cfg.Multiple {
		_ = r.set.Commit([]K{k}, reason)
		r.popup.SetOpen(false, behavior.ReasonSelect, popuplist.OpenByPress)
		return
	}
	next := slices.Clone(r.set.State.Peek())
	if at := slices.Index(next, k); at >= 0 {
		next = slices.Delete(next, at, at+1)
	} else {
		next = append(next, k)
	}
	_ = r.set.Commit(next, reason)
}

// selectAll chooses every enabled item, or clears them once all are.
func (r *root[K]) selectAll() {
	enabled := core.Untracked(r.cx, r.enabled)
	cur := r.set.State.Peek()
	var all bool
	r.cx.Untrack(func() { all, _ = r.chosenOfEnabled() })
	var next []K
	if all {
		next = slices.DeleteFunc(slices.Clone(cur), func(k K) bool { return slices.Contains(enabled, k) })
	} else {
		next = slices.Clone(cur)
		for _, k := range enabled {
			if !slices.Contains(next, k) {
				next = append(next, k)
			}
		}
	}
	_ = r.set.Commit(next, ReasonSelectAll)
}

// clear empties the value, as the Clear part does.
func (r *root[K]) clear() { _ = r.set.Commit(nil, ReasonClearPress) }

// bindTrigger binds v as the trigger: a combobox named as the select,
// whose value is the chosen labels, that opens and closes the list and
// keeps the keyboard while it is open.
func (r *root[K]) bindTrigger(cx *core.Scope, v core.View) core.View {
	v.Ref = r.trigger
	v = r.popup.Trigger(cx, v)
	v = r.comp.Field().Control(primitive.Part{
		Scope:         cx,
		Slot:          primitive.Slot("select", "trigger"),
		Role:          core.RoleCombobox,
		LabelFunc:     r.comp.Label,
		Disabled:      r.disabled,
		Invalid:       r.comp.Invalid,
		ReadOnly:      r.readOnly,
		Expanded:      r.popup.IsOpen,
		ShowsExpanded: true,
		OnFocus:       func() { r.focused.Set(true) },
		OnBlur:        func() { r.focused.Set(false) },
		PartStates: primitive.DataStates(func() []string {
			var out []string
			if r.popup.IsOpen() {
				out = append(out, primitive.DataPopupOpen)
			}
			if r.disabled() {
				out = append(out, primitive.DataDisabled)
			}
			if r.comp.Invalid() {
				out = append(out, primitive.DataInvalid)
			}
			if !r.filled() {
				out = append(out, primitive.DataPlaceholder)
			}
			return out
		}),
	}).Bind(v)
	if v.Focusable == nil {
		v.Focusable = func() bool { return !r.disabled() }
	}
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue {
			return core.AccessibilityValue{Text: strings.Join(r.chosenLabels(), ", ")}
		}
	}
	return v
}

// keys are the focused closed trigger's: Up, Down, Return and Space open
// the list, and letters choose the item they lead to (typeahead).
func (r *root[K]) keys() core.Node {
	closed := func() bool { return r.focused.Get() && !r.popup.IsOpen() && r.editable() }
	return core.Group{
		core.Show{When: closed, Then: func(cx *core.Scope) core.Node {
			open := func(k string, how popuplist.Opening) {
				cx.OnKeyWith(k, core.KeyOptions{When: core.KeyNotEditing}, primitive.KeyHandler(cx, func() {
					r.popup.SetOpen(true, behavior.ReasonTriggerPress, how)
				}))
			}
			open("down", popuplist.OpenByDown)
			open("up", popuplist.OpenByUp)
			open("enter", popuplist.OpenByDown)
			open("space", popuplist.OpenByDown)
			return nil
		}},
		core.Show{When: func() bool { return closed() && !r.cfg.Multiple }, Then: func(cx *core.Scope) core.Node {
			for _, c := range "abcdefghijklmnopqrstuvwxyz0123456789" {
				cx.OnKeyWith(string(c), core.KeyOptions{When: core.KeyNotEditing}, primitive.KeyHandler(cx, func() { r.typed(c) }))
			}
			return nil
		}},
	}
}

// typed chooses the item letter c leads to from the chosen one.
func (r *root[K]) typed(c rune) {
	items := core.Untracked(r.cx, r.items.Get)
	from := -1
	if cur := r.set.State.Peek(); len(cur) > 0 {
		from = slices.IndexFunc(items, func(it Option[K]) bool { return it.Value == cur[0] })
	}
	if i := r.popup.Typed(c, from); i >= 0 && i < len(items) {
		_ = r.set.Commit([]K{items[i].Value}, ReasonTypeahead)
	}
}

// register exposes the select to agents.
func (r *root[K]) register() {
	comp := r.comp
	r.set.Register(comp, pick.Agent[K]{
		Entries: func() ([]agent.Item, []K) {
			items := core.Untracked(r.cx, r.items.Get)
			out, keys := make([]agent.Item, len(items)), make([]K, len(items))
			for i, it := range items {
				out[i] = agent.Item{Value: r.format(it.Value), Label: r.label(it), Disabled: it.Disabled}
				keys[i] = it.Value
			}
			return out, keys
		},
		State: func() map[string]any { return map[string]any{"open": r.popup.IsOpen()} },
	})
	if r.cfg.Multiple {
		comp.Action("selectAll", func([]any) (any, error) {
			var next []K
			for _, it := range core.Untracked(r.cx, r.items.Get) {
				if !it.Disabled {
					next = append(next, it.Value)
				}
			}
			if err := r.set.Commit(next, behavior.ReasonImperative); err != nil {
				return nil, err
			}
			return r.set.View(r.set.State.Peek()), nil
		})
	}
	setOpen := func(open bool) (any, error) {
		if open && !core.Untracked(r.cx, r.editable) {
			return nil, fmt.Errorf("select %q is disabled or read-only", comp.Label())
		}
		if open != core.Untracked(r.cx, r.popup.IsOpen) && !r.popup.SetOpen(open, behavior.ReasonImperative, popuplist.OpenByPress) {
			return nil, primitive.ErrCanceled
		}
		return nil, nil
	}
	comp.Action("setOpen", func(args []any) (any, error) {
		open, err := primitive.ArgBool(args, "setOpen")
		if err != nil {
			return nil, err
		}
		return setOpen(open)
	})
	comp.Action("open", func([]any) (any, error) { return setOpen(true) })
	comp.Action("close", func([]any) (any, error) { return setOpen(false) })
}
