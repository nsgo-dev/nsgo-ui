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
// The autocomplete is built on core: the popup is an overlay placed
// against the Root's View, or a sheet, and the keys and the filtering are
// its own. Typing opens the list and filters the items as Filter says, or
// Match, Up and Down move the highlight, Return or a press on an item puts
// its text in the input and closes the list, Return with nothing
// highlighted submits the text (OnSubmit and the enclosing form), and
// Escape or a press outside closes the list. Nothing is highlighted until
// the arrows move, unless InlineComplete: then the first match is, one
// whose text starts with what was typed when there is one, and the rest of
// its text follows the typed text in the input, selected; End or Right
// takes it, and Backspace drops it. SubmitOnSelect submits a chosen item's
// text; OpenOnFocus opens the list as the input takes the focus. EmptyItems,
// such as recent searches, list while the input is empty. Items may load as
// the text changes: Loading and Error drive Status and OnLoadMore runs near
// the rows' end. Screen readers hear how many items match once typing
// pauses.
//
// The text and the open state change with cancelable changes, their
// reasons and sources.
//
// Changes report behavior.ReasonInputChange for typing and for End or
// Right taking a completion, behavior.ReasonItemPress for a press on an
// item, behavior.ReasonSelect for Return on one, ReasonClearPress for
// Clear, behavior.ReasonImperative for a Controller or an agent and
// behavior.ReasonReset for a form reset; Details.Cancel keeps the text.
//
// The Root shows data-slot "autocomplete" and "open" or "closed",
// "disabled", "readonly", "invalid" and "filled"; the parts show
// "autocomplete-label", "autocomplete-trigger"
// ("popup-open"), "autocomplete-clear", "autocomplete-content" ("open",
// "side", "align", "presentation=sheet", and the anchor-width / -height,
// available-width / -height and transform-origin-x / -y variables),
// "autocomplete-list", "autocomplete-item" ("highlighted", "disabled")
// with "autocomplete-item-icon", "autocomplete-group",
// "autocomplete-separator", "autocomplete-empty", "autocomplete-status"
// ("loading", "error") and "autocomplete-arrow" ("side"). The Input,
// ItemText and GroupLabel parts are a core.Input or a core.Text, which
// show no data states.
//
// Inside a field.Root the field names the input; inside a form.Root it
// submits the text under Name. Root registers an "autocomplete" component
// with the active agent.Bridge exposing "value" (the text), "open" and the
// items, with the "setValue", "clear", "open", "close" and "setOpen"
// actions.
package autocomplete

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-ui/internal/popuplist"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/input"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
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

// Filter is how the typed text matches an item, letter case and
// diacritics aside.
type Filter uint8

const (
	// FilterContains matches an item holding each word of the text.
	FilterContains Filter = iota
	// FilterWordStart matches an item with words starting with the text's.
	FilterWordStart
	// FilterPrefix matches an item starting with the text.
	FilterPrefix
	// FilterFuzzy matches an item holding the text's characters in order.
	FilterFuzzy
	// FilterNone lists every item: the app filters them itself, such as a
	// server's results for the text.
	FilterNone
)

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
	popup    *popuplist.Popup
	disabled func() bool
	readOnly func() bool
	input    *core.Ref
	focused  *core.Signal[bool]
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
	r := &root{cx: cx, cfg: c, focused: core.NewSignal(cx, false)}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "autocomplete",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       c.InputRef,
		Disabled:  v.Disabled,
		ReadOnly:  c.ReadOnly,
	})
	r.input = r.comp.Ref()
	if r.input == nil {
		r.input = new(core.Ref)
	}
	r.disabled, r.readOnly = r.comp.Disabled, r.comp.ReadOnly
	r.state = primitive.NewState(cx, primitive.StateOptions[string]{
		Value: c.Value, Default: c.DefaultValue, Disabled: r.disabled, ReadOnly: r.readOnly,
		OnChange: c.OnValueChange, OnCommit: c.OnValueCommit,
	})
	c.Controller.Attach(cx, r.state)
	o := popuplist.Options{
		Name:           "autocomplete",
		Component:      r.comp,
		Items:          r.entries,
		Open:           c.Open,
		DefaultOpen:    c.DefaultOpen,
		OnOpenChange:   c.OnOpenChange,
		Editable:       r.editable,
		Query:          r.state.Get,
		Filter:         popuplist.Filter(c.Filter),
		InlineComplete: c.InlineComplete,
		NoFirst:        !c.InlineComplete,
		Choose:         r.choose,
		None:           r.none,
		Loading:        c.Loading,
		Error:          c.Error,
		OnLoadMore:     c.OnLoadMore,
		Presentation:   c.Presentation,
		Placement:      c.Placement,
		Align:          c.Align,
		Offset:         c.Offset,
		KeepMounted:    c.KeepMounted,
		Focus:          func() *core.Ref { return r.input },
	}
	if c.Match != nil {
		o.Match = func(e popuplist.Entry, text string) bool {
			return c.Match(Option{Value: e.Title, Disabled: e.Disabled, Group: e.Group}, text)
		}
	}
	r.popup = popuplist.New(cx, o)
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
			out := []string{primitive.OpenData(r.popup.IsOpen())}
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
	v = r.popup.Anchor(v)
	v.Children = append(append([]core.Node(nil), v.Children...), r.keys())
	return v
}

// items are the suggestions for the text, tracked: EmptyItems while it is
// empty and there are some.
func (r *root) items() []Option {
	c := r.cfg
	if r.state.Get() == "" {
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

// entries are the items as the popup holds them.
func (r *root) entries() []popuplist.Entry {
	items := r.items()
	out := make([]popuplist.Entry, len(items))
	for i, it := range items {
		out[i] = popuplist.Entry{Value: it.Value, Title: it.Value, Disabled: it.Disabled, Group: it.Group}
	}
	return out
}

func (r *root) editable() bool { return !r.disabled() && !r.readOnly() }

// choose puts the text of the item at index in the input and closes the
// list: behavior.ReasonSelect for Return, the press's reason otherwise.
func (r *root) choose(index int, reason behavior.Reason) {
	items := core.Untracked(r.cx, r.items)
	if index < 0 || index >= len(items) {
		return
	}
	if reason == behavior.ReasonKeyboard {
		reason = behavior.ReasonSelect
	}
	text := items[index].Value
	r.state.Set(text, reason)
	r.popup.SetOpen(false, behavior.ReasonSelect, popuplist.OpenByPress)
	if r.cfg.SubmitOnSelect {
		r.submit(text)
	}
}

// none is Return with nothing highlighted: the list closes and the text is
// submitted.
func (r *root) none() {
	text := r.state.Peek()
	r.popup.SetOpen(false, behavior.ReasonSelect, popuplist.OpenByPress)
	r.submit(text)
}

// submit submits the text.
func (r *root) submit(text string) {
	if r.cfg.OnSubmit != nil {
		r.cfg.OnSubmit(text)
	}
	primitive.ImplicitSubmit(r.cx)
}

// typed takes text typed in the input: the text changes, unless Backspace
// took only the completion, and the list opens.
func (r *root) typed(text string) {
	if core.Untracked(r.cx, r.readOnly) || !r.popup.Edit(text) {
		return
	}
	r.state.Set(text, behavior.ReasonInputChange)
	if !r.popup.IsOpenUntracked() {
		r.popup.SetOpen(true, behavior.ReasonInputChange, popuplist.OpenByPress)
	}
}

// keys are the focused input's: Up and Down open the list, End or Right
// take the completion, and Mod+Return closes the list as it is.
func (r *root) keys() core.Node {
	bind := func(cx *core.Scope, k string, fn func()) {
		cx.OnKeyWith(k, core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, fn))
	}
	return core.Group{
		core.Show{When: func() bool { return r.focused.Get() && !r.popup.IsOpen() && r.editable() }, Then: func(cx *core.Scope) core.Node {
			bind(cx, "down", func() { r.popup.SetOpen(true, behavior.ReasonTriggerPress, popuplist.OpenByDown) })
			bind(cx, "up", func() { r.popup.SetOpen(true, behavior.ReasonTriggerPress, popuplist.OpenByUp) })
			return nil
		}},
		core.Show{When: func() bool { return r.focused.Get() && r.popup.Completion() != "" }, Then: func(cx *core.Scope) core.Node {
			take := func() {
				full, ok := r.popup.TakeCompletion()
				if !ok {
					return
				}
				r.state.Set(full, behavior.ReasonInputChange)
				at := len([]rune(full))
				r.input.SetSelection(at, at)
			}
			bind(cx, "end", take)
			bind(cx, "right", take)
			return nil
		}},
		core.Show{When: r.popup.IsOpen, Then: func(cx *core.Scope) core.Node {
			bind(cx, "mod+enter", func() { r.popup.SetOpen(false, behavior.ReasonSelect, popuplist.OpenByPress) })
			return nil
		}},
	}
}

// register exposes the autocomplete to agents.
func (r *root) register() {
	comp := r.comp
	primitive.Expose(comp, "value", r.state)
	primitive.Expose(comp, "open", r.popup.OpenState())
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
		if open && !core.Untracked(r.cx, r.editable) {
			return nil, fmt.Errorf("autocomplete %q is disabled or read-only", comp.Label())
		}
		if open != r.popup.IsOpenUntracked() && !r.popup.SetOpen(open, behavior.ReasonImperative, popuplist.OpenByPress) {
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
