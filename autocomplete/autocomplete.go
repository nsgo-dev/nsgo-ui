// Package autocomplete is a headless text input that suggests what to
// type: its value is the free text the user types, and a popup lists the
// suggestions that match it, which put their text in the input when
// chosen.
//
//	autocomplete.Root{
//		Items: []autocomplete.Option{{Value: "Amsterdam"}, {Value: "Athens"}, ...},
//		View: core.View{Label: "City", Children: []core.Node{
//			autocomplete.Input{View: core.Input{Placeholder: "Search cities"}},
//			autocomplete.Clear{View: ...},
//			autocomplete.Content{View: core.View{Children: []core.Node{
//				autocomplete.List{},                       // an Item per match
//				autocomplete.Empty{View: ...},
//			}}},
//		}},
//	}
//
// Root renders base.Combobox with Autocomplete and Parts, and the parts
// base's: Input is a base.ComboboxInput, Trigger a base.ComboboxTrigger,
// Clear a base.ComboboxClear, Content a base.SelectContent, List a
// base.SelectList whose rows are Items (base.SelectOption), Group a
// base.SelectGroupLabel, Separator a base.SelectSeparator, Empty a
// base.SelectEmpty and Status a base.SelectStatus. So the popup, the keys
// and the filtering are base's: typing opens the list and filters the
// items as Filter says, or Match, Up and Down move the highlight, Return
// or a press on an item puts its text in the input and closes the list,
// Return with nothing highlighted submits the text (OnSubmit and the
// enclosing form), and Escape or a press outside closes the list. Nothing
// is highlighted until the arrows move, unless InlineComplete: then the
// first match is, one whose text starts with what was typed when there is
// one, and the rest of its text follows the typed text in the input,
// selected; End or Right takes it, and Backspace drops it. SubmitOnSelect
// submits a chosen item's text; OpenOnFocus opens the list as the input
// takes the focus. EmptyItems, such as recent searches, list while the
// input is empty. Items may load as the text changes: Loading and Error
// drive Status and OnLoadMore runs near the rows' end. Screen readers hear
// how many items match once typing pauses.
//
// nsgo-ui adds the value and the open state with cancelable changes and
// their reasons and sources, ReadOnly, EmptyItems, forms, the Controller,
// agents, the Arrow and the parts' slots, states and variables.
//
// Changes report behavior.ReasonInputChange for typing and for End or
// Right taking a completion, behavior.ReasonItemPress for a press on an
// item, behavior.ReasonSelect for Return on one, ReasonClearPress for
// Clear, behavior.ReasonImperative for a Controller or an agent and
// behavior.ReasonReset for a form reset; Details.Cancel keeps the text.
//
// The Root shows data-slot "autocomplete" and "open" or "closed",
// "disabled", "readonly", "invalid" and "filled"; the parts show
// "autocomplete-label", "autocomplete-input", "autocomplete-trigger"
// ("popup-open"), "autocomplete-clear", "autocomplete-content" ("open",
// "side", "align", "presentation=sheet", and the anchor-width / -height,
// available-width / -height and transform-origin-x / -y variables),
// "autocomplete-list", "autocomplete-item" ("highlighted", "disabled")
// with "autocomplete-item-text" and "autocomplete-item-icon",
// "autocomplete-group" with "autocomplete-group-label",
// "autocomplete-separator", "autocomplete-empty", "autocomplete-status"
// ("loading", "error") and "autocomplete-arrow" ("side").
//
// Inside a field.Root the field names the input; inside a form.Root it
// submits the text under Name. Root registers an "autocomplete" component
// with the active agent.Bridge exposing "value" (the text), "open" and the
// items, with the "setValue", "clear", "open", "close" and "setOpen"
// actions.
package autocomplete

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/input"
	"github.com/oneo-me/nsgo-ui/internal/popuplist"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// ReasonClearPress is the Clear part pressed.
var ReasonClearPress = input.ReasonClearPress

// Option is one suggestion.
type Option struct {
	// Value is the text shown, matched and put in the input when chosen.
	Value    string
	Disabled bool
	// Group is the header of the group the item is in: adjacent items of
	// one group show under one Group.
	Group string
}

// Filter is how the typed text matches an item, letter case aside.
type Filter uint8

const (
	// FilterContains matches an item holding the text anywhere.
	FilterContains Filter = iota
	// FilterWordStart matches an item with a word starting with the text.
	FilterWordStart
	// FilterPrefix matches an item starting with the text.
	FilterPrefix
	// FilterFuzzy matches an item holding the text's characters in order.
	FilterFuzzy
	// FilterNone lists every item: the app filters them itself, such as a
	// server's results for the text.
	FilterNone
)

func (f Filter) base() base.SelectFilter {
	switch f {
	case FilterWordStart:
		return base.FilterWordStart
	case FilterPrefix:
		return base.FilterPrefix
	case FilterFuzzy:
		return base.FilterFuzzy
	case FilterNone:
		return base.FilterNone
	}
	return base.FilterContains
}

// Root is an autocomplete. Its View is the element holding the parts and
// anchoring the popup; View.Label names the input (the enclosing field's
// label when empty) and View.Disabled disables every part.
type Root struct {
	View core.View
	// Items, or ItemsFunc when non-nil, are every suggestion in order.
	Items     []Option
	ItemsFunc func() []Option
	// EmptyItems, or EmptyItemsFunc when non-nil, list while the input is
	// empty in place of Items, such as recent searches.
	EmptyItems     []Option
	EmptyItemsFunc func() []Option
	// Value makes the text controlled; OnValueChange must store it.
	Value func() string
	// DefaultValue is the initial text when Value is nil.
	DefaultValue string
	// OnValueChange runs before each change; Details.Cancel keeps the
	// text.
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports each change once it is applied.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and sets the text from outside.
	Controller *primitive.StateController[string]
	// Open makes the list's open state controlled; OnOpenChange must
	// store it.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// InlineComplete highlights the first match as the user types and
	// puts the rest of its text after what was typed, selected: End or
	// Right takes it, Backspace drops it.
	InlineComplete bool
	// SubmitOnSelect submits a chosen item's text, as Return with nothing
	// highlighted does.
	SubmitOnSelect bool
	// OnSubmit hears the text submitted; an enclosing form.Root submits
	// too.
	OnSubmit func(text string)
	// OpenOnFocus opens the list as the input takes the focus.
	OpenOnFocus bool
	// Filter is how the text matches the items, and Match, when set, the
	// app's own way, which hears the text as typed.
	Filter Filter
	Match  func(option Option, text string) bool
	// Loading and Error say the items load, or why they failed, for
	// Status; OnLoadMore runs as the rows' end comes near.
	Loading    func() bool
	Error      func() error
	OnLoadMore func()
	// Presentation is PresentPopover by default, the list under the
	// Root's View; PresentSheet shows a sheet along the window's bottom,
	// and PresentAuto does so on small touch screens.
	Presentation behavior.Presentation
	// Placement, Align and Offset place the popup against the Root's View,
	// below it at its start by default.
	Placement core.Placement
	Align     core.Align
	Offset    core.Points
	// KeepMounted keeps the popup's content, with its state, from its
	// first opening on.
	KeepMounted bool
	// ReadOnly keeps the input focusable but stops a person or an agent
	// from changing the text; the list does not open.
	ReadOnly func() bool
	// Name is what an enclosing form.Root submits the text under; empty
	// takes the enclosing field.Root's Name.
	Name string
	// InputRef is the Input's Ref, which a field's label and the form
	// focus; a new one when nil.
	InputRef *core.Ref
}

type root struct {
	cx       *core.Scope
	cfg      Root
	comp     *primitive.Component
	state    *primitive.State[string]
	open     *primitive.State[bool]
	popup    *popuplist.Popup
	disabled func() bool
	readOnly func() bool
	input    *core.Ref
	// pending is the reason of the part base is handling.
	pending behavior.Reason
	// typed is the input's text, ahead of the value while base takes an
	// edit, so the items it filters are already those for the text.
	typed *core.Signal[string]
}

var rootKey = core.NewKey[*root]("nsgo-ui/autocomplete.root", nil)

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("autocomplete." + part + " must be rendered inside autocomplete.Root")
	}
	return r
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	v := c.View
	r := &root{cx: cx, cfg: c}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "autocomplete",
		Slot:      primitive.Slot("autocomplete", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       c.InputRef,
		Disabled:  v.Disabled,
		ReadOnly:  c.ReadOnly,
	})
	r.input = r.comp.Ref()
	r.disabled, r.readOnly = r.comp.Disabled, r.comp.ReadOnly
	r.state = primitive.NewState(cx, primitive.StateOptions[string]{
		Value: c.Value, Default: c.DefaultValue, Disabled: r.disabled, ReadOnly: r.readOnly,
		OnChange: c.OnValueChange, OnCommit: c.OnValueCommit,
	})
	c.Controller.Attach(cx, r.state)
	r.typed = core.NewSignal(cx, r.state.Peek())
	cx.Effect(func() {
		v := r.state.Get()
		cx.Untrack(func() { r.typed.Set(v) })
	})
	r.open = primitive.NewState(cx, primitive.StateOptions[bool]{Value: c.Open, Default: c.DefaultOpen, OnChange: c.OnOpenChange})
	env := cx.Env()
	sheet := c.Presentation.Resolve(core.Untracked(cx, env.Window).Width, core.Untracked(cx, env.Pointer)) == behavior.PresentSheet
	r.popup = popuplist.New(cx, "autocomplete", r.open.Get, sheet)
	r.popup.Choosing = func(run func()) { r.under(behavior.ReasonItemPress, run) }
	popuplist.Provide(cx, r.popup)
	rootKey.Provide(cx, r)
	primitive.RegisterState(r.comp, r.state, primitive.FormValue{
		Name: c.Name,
		Entries: func() []any {
			if s := r.state.Get(); s != "" {
				return []any{s}
			}
			return nil
		},
		Focus:    func() { r.input.Focus() },
		Disabled: r.disabled,
	})
	r.register()
	v.Ref = primitive.RefOr(v.Ref)
	v = primitive.Part{
		Slot:     primitive.Slot("autocomplete", ""),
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
			if r.state.Get() != "" {
				out = append(out, primitive.DataFilled)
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
	bc := base.Combobox{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Items:          r.baseItems,
		Autocomplete:   true,
		InlineComplete: c.InlineComplete,
		SubmitOnSelect: c.SubmitOnSelect,
		OpenOnFocus:    c.OpenOnFocus,
		Filter:         c.Filter.base(),
		Query:          func() *string { s := r.typed.Get(); return &s },
		OnQueryChange:  r.queried,
		OnSubmit:       r.submit,
		Open:           r.open.Get,
		OnOpenChange:   r.openChange,
		Disabled:       r.disabled,
		Invalid:        r.comp.Invalid,
		Loading:        c.Loading,
		OnLoadMore:     c.OnLoadMore,
		Presentation:   presentation,
		Placement:      placement,
		Align:          c.Align,
		Offset:         c.Offset,
		KeepMounted:    c.KeepMounted,
		OnPosition:     r.popup.OnPosition,
		Label:          r.comp.Label(),
		Parts:          true,
		Children:       v.Children,
		Class:          v.Class, Style: v.Style, StyleFunc: v.StyleFunc,
		TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}
	if c.Match != nil {
		bc.Match = func(it base.SelectItem, text string) bool {
			return c.Match(Option{Value: it.Title, Disabled: it.Disabled, Group: it.Group}, text)
		}
	}
	if c.Error != nil {
		bc.Error = func() string {
			if err := c.Error(); err != nil {
				return err.Error()
			}
			return ""
		}
	}
	return primitive.Adopt(cx, bc, v)
}

// items are the suggestions for the text, tracked: EmptyItems while it is
// empty and there are some.
func (r *root) items() []Option {
	c := r.cfg
	if r.typed.Get() == "" {
		empty := c.EmptyItems
		if c.EmptyItemsFunc != nil {
			empty = c.EmptyItemsFunc()
		}
		if len(empty) > 0 {
			return empty
		}
	}
	if c.ItemsFunc != nil {
		return c.ItemsFunc()
	}
	return c.Items
}

// baseItems are the items as base.Combobox holds them.
func (r *root) baseItems() []base.SelectItem {
	items := r.items()
	out := make([]base.SelectItem, len(items))
	for i, it := range items {
		out[i] = base.SelectItem{Value: it.Value, Title: it.Value, Disabled: it.Disabled, Group: it.Group}
	}
	return out
}

// under runs fn, a part base handles, under reason.
func (r *root) under(reason behavior.Reason, fn func()) {
	was := r.pending
	r.pending = reason
	defer func() { r.pending = was }()
	fn()
}

// queried takes the text base reports: what the part it handles says, a
// choice from the keyboard when none does, or Clear for no text.
func (r *root) queried(text string) {
	reason := r.pending
	switch {
	case reason != 0:
	case text == "":
		reason = ReasonClearPress
	default:
		reason = behavior.ReasonSelect
		agent.WithSource(r.cx, agent.SourceKeyboard, func() { r.state.Set(text, reason) })
		return
	}
	r.state.Set(text, reason)
}

// submit hears base submit the text.
func (r *root) submit(text string) {
	if r.cfg.OnSubmit != nil {
		r.cfg.OnSubmit(text)
	}
	primitive.ImplicitSubmit(r.cx)
}

// openChange takes base's request to open or close the list.
func (r *root) openChange(open bool, reason base.Reason) {
	if open && r.readOnly() {
		return
	}
	rs := behavior.ReasonTriggerPress
	switch reason {
	case base.ReasonPressOutside:
		rs = behavior.ReasonOutsidePress
	case base.ReasonBackdropPress:
		rs = behavior.ReasonBackdropPress
	case base.ReasonCancel:
		rs = behavior.ReasonEscapeKey
	case base.ReasonSwipe:
		rs = behavior.ReasonSwipe
	case base.ReasonSelect:
		rs = behavior.ReasonSelect
	case base.ReasonFocus:
		rs = behavior.ReasonFocus
	case base.ReasonInputChange:
		rs = behavior.ReasonInputChange
	}
	r.open.Set(open, rs)
}

func (r *root) editable() bool { return !r.disabled() && !r.readOnly() }

// register exposes the autocomplete to agents.
func (r *root) register() {
	comp := r.comp
	primitive.Expose(comp, "value", r.state)
	primitive.Expose(comp, "open", r.open)
	comp.SetItems(func() []agent.Item {
		items := core.Untracked(r.cx, r.items)
		out := make([]agent.Item, len(items))
		for i, it := range items {
			out[i] = agent.Item{Value: it.Value, Label: it.Value, Disabled: it.Disabled}
		}
		return out
	})
	set := func(text string) (any, error) {
		if err := primitive.Blocked(comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if text != r.state.Peek() && !r.state.Set(text, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return r.state.Peek(), nil
	}
	comp.Action("setValue", func(args []any) (any, error) {
		text, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		return set(text)
	})
	comp.Action("clear", func([]any) (any, error) { return set("") })
	setOpen := func(open bool) (any, error) {
		if open && !r.editable() {
			return nil, fmt.Errorf("autocomplete %q is disabled or read-only", comp.Label())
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
