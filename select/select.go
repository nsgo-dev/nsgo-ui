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
// Root renders base.Select with Parts, and the parts base's: Trigger is a
// base.SelectTrigger, Value a base.SelectValue (MaxLabels aside), Clear a
// base.SelectClear, Content a base.SelectContent, Input a
// base.SelectSearch, List a base.SelectList whose rows are Items
// (base.SelectOption), Group a base.SelectGroupLabel, Separator a
// base.SelectSeparator, Empty a base.SelectEmpty, Status a
// base.SelectStatus and SelectAll a base.SelectAll. So the popup, the keys
// and the choices are base's: Up, Down, Return and Space open the list
// from the focused trigger, letters typed on the closed trigger choose an
// item (typeahead), the open list starts on the chosen item, over the
// trigger unless NoItemAlign or Multiple, the arrows, Home, End and the
// Page keys move the highlight, Return or a press chooses, and on desktops
// a press on the trigger dragged onto an item and released there chooses
// it. One value closes the list as it is chosen; with Multiple a choice
// toggles an item and the list stays open. The rows are virtualized, so a
// list may be long, and an Input filters them by label. Items may load
// later: Loading and Error drive Status, OnLoadMore runs near the rows'
// end, and a value no item holds yet shows ValueLabel's label.
//
// nsgo-ui adds the value and the open state with cancelable changes and
// their reasons and sources, ReadOnly, the item model keyed by K, forms,
// the Controller, agents, MaxLabels, the Arrow and the parts' slots,
// states and variables.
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
// "select-value" ("placeholder"), "select-value-icon", "select-clear",
// "select-content" ("open", "side", "align", "presentation=sheet", and the
// anchor-width / -height, available-width / -height and
// transform-origin-x / -y variables), "select-input", "select-list",
// "select-item" ("highlighted", "selected", "disabled") with
// "select-item-text", "select-item-icon" and "select-item-indicator",
// "select-group" with "select-group-label", "select-separator",
// "select-empty", "select-status" ("loading", "error"), "select-all"
// ("checked", "indeterminate") and "select-arrow" ("side").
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

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/input"
	"github.com/oneo-me/nsgo-ui/internal/pick"
	"github.com/oneo-me/nsgo-ui/internal/popuplist"
	"github.com/oneo-me/nsgo-ui/primitive"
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
	// As, when set, renders the select from the base.Select Root
	// configures, without Parts: its value, items, open state, trigger
	// hooks and names set, its look left to As.
	As func(s base.Select) core.Node
}

type root[K comparable] struct {
	cx       *core.Scope
	cfg      Root[K]
	comp     *primitive.Component
	set      *pick.Set[K]
	open     *primitive.State[bool]
	popup    *popuplist.Popup
	items    *core.Memo[[]Option[K]]
	format   func(K) string
	disabled func() bool
	readOnly func() bool
	trigger  *core.Ref
	// releasing is set while a press on the trigger dragged onto a row is
	// released, which chooses it with the mouse.
	releasing bool
	// latest is the last key of each name the select saw, chosen or
	// listed, so a name maps back to its key.
	latest map[string]K
}

var rootKey = core.NewKey[any]("nsgo-ui/select.root", nil)

// shared is what the parts not keyed by K use.
type shared interface {
	scope() *core.Scope
	component() *primitive.Component
	editable() bool
	isOpen() bool
	filled() bool
	triggerRef() *core.Ref
	isReadOnly() bool
	labels() []string
	allChosen() (all, some bool)
	triggerStates(v core.View) core.View
	release(fn func())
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
	r := &root[K]{cx: cx, cfg: c, format: c.Format, latest: map[string]K{}}
	if r.format == nil {
		r.format = func(k K) string { return fmt.Sprint(k) }
	}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "select",
		Slot:      primitive.Slot("select", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       c.TriggerRef,
		Disabled:  v.Disabled,
		ReadOnly:  c.ReadOnly,
		Closed:    true,
	})
	r.trigger = r.comp.Ref()
	r.disabled, r.readOnly = r.comp.Disabled, r.comp.ReadOnly
	r.items = core.NewMemoFunc(cx, func() []Option[K] {
		if c.ItemsFunc != nil {
			return c.ItemsFunc()
		}
		return c.Items
	}, func(a, b []Option[K]) bool { return slices.Equal(a, b) })
	r.set = pick.New(cx, pick.Options[K]{
		Kind: "select", Value: c.Value, Default: c.DefaultValue, OnChange: c.OnValueChange, OnCommit: c.OnValueCommit,
		Multiple: c.Multiple, Disabled: r.disabled, ReadOnly: r.readOnly, Format: r.format,
	})
	c.Controller.Attach(cx, r.set.State)
	r.open = primitive.NewState(cx, primitive.StateOptions[bool]{Value: c.Open, Default: c.DefaultOpen, OnChange: c.OnOpenChange})
	env := cx.Env()
	sheet := c.Presentation.Resolve(core.Untracked(cx, env.Window).Width, core.Untracked(cx, env.Pointer)) == behavior.PresentSheet
	r.popup = popuplist.New(cx, "select", r.open.Get, sheet)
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
			out := []string{primitive.OpenData(r.open.Get())}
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
	presentation := base.PresentPopup
	if sheet {
		presentation = base.PresentSheet
	}
	placement := c.Placement
	if placement == 0 {
		placement = core.PlaceBottom
	}
	bs := base.Select{
		Items:        r.baseItems,
		Multiple:     c.Multiple,
		ValueTitle:   r.valueTitle,
		Open:         r.open.Get,
		Disabled:     r.disabled,
		Invalid:      r.comp.Invalid,
		Loading:      c.Loading,
		OnLoadMore:   c.OnLoadMore,
		Presentation: presentation,
		NoItemAlign:  c.NoItemAlign,
		Placement:    placement,
		Align:        c.Align,
		Offset:       c.Offset,
		KeepMounted:  c.KeepMounted,
		OnPosition:   r.popup.OnPosition,
		OnChange:     r.changed,
		OnOpenChange: r.openChange,
		LabelFunc:    r.comp.Label,
	}
	if c.Error != nil {
		bs.Error = func() string {
			if err := c.Error(); err != nil {
				return err.Error()
			}
			return ""
		}
	}
	if c.Multiple {
		bs.Values = r.keys
	} else {
		bs.Value = func() *string {
			if k := r.keys(); len(k) > 0 {
				return &k[0]
			}
			return nil
		}
	}
	if c.As != nil {
		bs.Ref, bs.Hooks = r.trigger, primitive.Hooks(r.triggerStates(core.View{}))
		bs.TestID = v.TestID
		return c.As(bs)
	}
	bs.Ref, bs.Hooks = v.Ref, primitive.Hooks(v)
	bs.Parts, bs.Children = true, v.Children
	bs.RootClass, bs.RootStyle = v.Class, v.Style
	bs.TestID, bs.OnLayout, bs.Tooltip = v.TestID, v.OnLayout, v.Tooltip
	return primitive.Adopt(cx, bs, v)
}

func (r *root[K]) release(fn func()) {
	r.releasing = true
	defer func() { r.releasing = false }()
	fn()
}
func (r *root[K]) scope() *core.Scope               { return r.cx }
func (r *root[K]) component() *primitive.Component  { return r.comp }
func (r *root[K]) editable() bool                   { return !r.disabled() && !r.readOnly() }
func (r *root[K]) isOpen() bool                     { return r.open.Get() }
func (r *root[K]) filled() bool                     { return len(r.set.State.Get()) > 0 }
func (r *root[K]) triggerRef() *core.Ref            { return r.trigger }
func (r *root[K]) isReadOnly() bool                 { return r.readOnly() }
func (r *root[K]) labels() []string                 { return r.chosenLabels() }
func (r *root[K]) allChosen() (all bool, some bool) { return r.chosenOfEnabled() }
func (r *root[K]) label(it Option[K]) string        { return labelOf(it, r.format) }
func labelOf[K comparable](it Option[K], f func(K) string) string {
	if it.Label != "" {
		return it.Label
	}
	return f(it.Value)
}

// baseItems are the items as base.Select holds them, keyed by name.
func (r *root[K]) baseItems() []base.SelectItem {
	items := r.items.Get()
	out := make([]base.SelectItem, len(items))
	for i, it := range items {
		name := r.format(it.Value)
		r.latest[name] = it.Value
		out[i] = base.SelectItem{Value: name, Title: r.label(it), Disabled: it.Disabled, Group: it.Group}
	}
	return out
}

// keys are the chosen keys' names, tracked.
func (r *root[K]) keys() []string {
	cur := r.set.State.Get()
	out := make([]string, len(cur))
	for i, k := range cur {
		name := r.format(k)
		r.latest[name] = k
		out[i] = name
	}
	return out
}

// valueTitle is the label of a chosen key no item has.
func (r *root[K]) valueTitle(name string) string {
	if k, ok := r.latest[name]; ok && r.cfg.ValueLabel != nil {
		return r.cfg.ValueLabel(k)
	}
	return name
}

// fromNames are the keys of names.
func (r *root[K]) fromNames(names []string) []K {
	out := make([]K, 0, len(names))
	for _, n := range names {
		if k, ok := r.latest[n]; ok {
			out = append(out, k)
		}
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

// chosenOfEnabled reports whether every enabled item is chosen, and
// whether some are, tracked.
func (r *root[K]) chosenOfEnabled() (all, some bool) {
	n, enabled := 0, 0
	cur := r.set.State.Get()
	for _, it := range r.items.Get() {
		if it.Disabled {
			continue
		}
		enabled++
		if slices.Contains(cur, it.Value) {
			n++
		}
	}
	return enabled > 0 && n == enabled, n > 0
}

// changed takes a change base reports.
func (r *root[K]) changed(c base.SelectChange) {
	reason, src := behavior.ReasonItemPress, primitive.SourceOf(r.cx, c.Press)
	if r.releasing {
		src = agent.SourceMouse
	}
	switch c.Reason {
	case base.SelectChangeKey:
		reason, src = behavior.ReasonKeyboard, agent.SourceKeyboard
	case base.SelectChangeTypeahead:
		reason, src = ReasonTypeahead, agent.SourceKeyboard
	case base.SelectChangeClear:
		reason = ReasonClearPress
	case base.SelectChangeSelectAll:
		reason = ReasonSelectAll
	}
	next := r.fromNames(c.Values)
	agent.WithSource(r.cx, src, func() { _ = r.set.Commit(next, reason) })
}

// openReason is the reason of base's request to open or close the list.
func openReason(reason base.Reason) behavior.Reason {
	switch reason {
	case base.ReasonPressOutside:
		return behavior.ReasonOutsidePress
	case base.ReasonBackdropPress:
		return behavior.ReasonBackdropPress
	case base.ReasonCancel:
		return behavior.ReasonEscapeKey
	case base.ReasonSwipe:
		return behavior.ReasonSwipe
	case base.ReasonSelect:
		return behavior.ReasonSelect
	case base.ReasonFocus:
		return behavior.ReasonFocus
	case base.ReasonInputChange:
		return behavior.ReasonInputChange
	}
	return behavior.ReasonTriggerPress
}

// openChange takes base's request to open or close the list.
func (r *root[K]) openChange(open bool, reason base.Reason) {
	if open && r.readOnly() {
		return
	}
	r.open.Set(open, openReason(reason))
}

// triggerStates binds the trigger's slot and states into v.
func (r *root[K]) triggerStates(v core.View) core.View {
	return primitive.Part{
		Slot:     primitive.Slot("select", "trigger"),
		ReadOnly: r.readOnly,
		PartStates: primitive.DataStates(func() []string {
			var out []string
			if r.open.Get() {
				out = append(out, primitive.DataPopupOpen)
			}
			if r.disabled() {
				out = append(out, primitive.DataDisabled)
			}
			if r.comp.Invalid() {
				out = append(out, primitive.DataInvalid)
			}
			return out
		}),
	}.Bind(v)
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
		State: func() map[string]any { return map[string]any{"open": r.open.Get()} },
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
		if open && !r.editable() {
			return nil, fmt.Errorf("select %q is disabled or read-only", comp.Label())
		}
		if open != r.open.Peek() && !r.open.Set(open, behavior.ReasonImperative) {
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
