// Package combobox is a headless text input that filters a popup list of
// options as the user types.
//
// A Root holds the items, the selected keys, the input's text and the open
// state, and registers a "combobox" component with the active agent.Bridge.
// Its parts are an Input, an optional Trigger toggling the popup, a Content
// overlay mounted while the popup is open, a List rendering a row per item
// that matches the input, an Option for each row and an Empty shown when none
// matches:
//
//	combobox.Root[string]{
//		Items: []combobox.Item[string]{{Value: "apple", Label: "Apple"}, ...},
//		View: core.View{Label: "Fruit", Children: []core.Node{
//			combobox.Input{},
//			combobox.Trigger{View: core.View{...}},
//			combobox.Content{View: core.Overlay{Children: []core.Node{
//				combobox.Empty{View: core.View{...}},
//				combobox.List[string]{Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
//					return combobox.Option[string]{Value: item().Value, View: core.View{...}}
//				}},
//			}}},
//		}},
//	}
//
// The keyboard focus stays in the input: typing opens the popup and filters
// the items, Up and Down open it and move the highlighted option, Enter
// selects the highlighted option and Escape or a press outside closes it. A
// single selection puts the option's label in the input and closes the popup;
// a multiple one toggles the option and keeps it open. Disabled items are
// skipped and cannot be selected.
//
// Agents read the value (the selected key's name, or a list of them when
// Multiple), the input's text as "inputValue", "open" and every item as
// Items (Bridge.Query with Within filters and pages them), and act with
// "setValue", "toggle" and "clear".
package combobox

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/pick"
	"github.com/oneo-me/nsgo-ui/primitive"
)

var rootKey = core.NewKey[*base]("nsgo-ui/combobox.root", nil)

// Item is one option of a combobox.
type Item[K comparable] struct {
	Value K
	// Label is the text shown, matched by the input and put in it when the
	// item is selected; the key's name when empty.
	Label    string
	Disabled bool
}

// Root is a combobox of items keyed by K. Its View is the element holding
// the parts; View.Label names the combobox for agents and its input, and
// View.Disabled disables every part.
type Root[K comparable] struct {
	View core.View
	// Items, or ItemsFunc when non-nil, are every option in order.
	Items     []Item[K]
	ItemsFunc func() []Item[K]
	// Value makes the selection controlled; OnValueChange must store
	// accepted values. A single selection holds at most one key.
	Value func() []K
	// DefaultValue is the initial selection when Value is nil.
	DefaultValue []K
	// OnValueChange runs before each change; Details.Cancel keeps the value.
	OnValueChange func(value []K, details *primitive.Details)
	// OnValueCommit reports each selection change once it is applied; it
	// cannot cancel it.
	OnValueCommit func(value []K, details *primitive.Details)
	// Controller, when set, reads and sets the selection from outside.
	Controller *primitive.StateController[[]K]
	// Name is what an enclosing form.Root submits each selected key under;
	// empty takes the enclosing field.Root's Name. A form reset puts the
	// input text back with the selection.
	Name string
	// ReadOnly makes the input read-only, its text still selectable, and
	// stops a person or an agent from changing the selection.
	ReadOnly func() bool
	// Multiple allows several selected options.
	Multiple bool
	// InputValue makes the input's text controlled; OnInputValueChange must
	// store accepted text.
	InputValue func() string
	// DefaultInputValue is the input's initial text when InputValue is nil.
	DefaultInputValue string
	// OnInputValueChange runs before each change of the input's text.
	OnInputValueChange func(text string, details *primitive.Details)
	// Open makes the popup's open state controlled; OnOpenChange must store
	// accepted states.
	Open func() bool
	// DefaultOpen is the initial open state when Open is nil.
	DefaultOpen bool
	// OnOpenChange runs before the popup opens or closes.
	OnOpenChange func(open bool, details *primitive.Details)
	// Filter reports whether item matches the input's text; a
	// case-insensitive substring match of the label when nil. An empty
	// text, or with a single selection the selected item's label, matches
	// every item.
	Filter func(item Item[K], text string) bool
	// AutoHighlight highlights the first matching option as the list changes.
	AutoHighlight bool
	// Loop wraps the highlight from the last option to the first.
	Loop bool
	// Format names a key for agents; fmt.Sprint when nil.
	Format func(K) string
}

type highlight[K comparable] struct {
	key K
	ok  bool
}

// base is the state the parts not keyed by K use.
type base struct {
	cx       *core.Scope
	comp     *primitive.Component
	disabled func() bool
	input    *primitive.State[string]
	open     *primitive.State[bool]
	popup    *behavior.Popup
	dismiss  *behavior.Dismiss
	rootRef  *core.Ref
	inputRef *core.Ref
	panelRef *core.Ref
	focused  *core.Signal[bool]
	empty    func() bool
	typed    func(text string)
	typedKey any
}

type state[K comparable] struct {
	*base
	r        Root[K]
	set      *pick.Set[K]
	filtered *core.Memo[[]Item[K]]
	hl       *core.Signal[highlight[K]]
}

func use(cx *core.Scope, part string) *base {
	b := rootKey.Use(cx)
	if b == nil {
		panic("combobox: " + part + " must be inside a combobox.Root")
	}
	return b
}

func useKeyed[K comparable](cx *core.Scope, part string) *state[K] {
	s, ok := use(cx, part).typedKey.(*state[K])
	if !ok {
		panic("combobox: " + part + " must be inside a combobox.Root of the same key type")
	}
	return s
}

// Render implements core.Node.
func (r Root[K]) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "combobox",
		Label:     r.View.Label,
		LabelFunc: r.View.LabelFunc,
		Ref:       primitive.RefOr(r.View.Ref),
		Disabled:  r.View.Disabled,
		ReadOnly:  r.ReadOnly,
		Closed:    true,
	})
	disabled := comp.Disabled
	b := &base{
		cx:       cx,
		comp:     comp,
		disabled: disabled,
		rootRef:  comp.Ref(),
		inputRef: new(core.Ref),
		panelRef: new(core.Ref),
		focused:  core.NewSignal(cx, false),
		input: primitive.NewState(cx, primitive.StateOptions[string]{
			Value:    r.InputValue,
			Default:  r.DefaultInputValue,
			Disabled: disabled,
			ReadOnly: comp.ReadOnly,
			OnChange: r.OnInputValueChange,
		}),
		open: primitive.NewState(cx, primitive.StateOptions[bool]{
			Value:    r.Open,
			Default:  r.DefaultOpen,
			Disabled: disabled,
			OnChange: r.OnOpenChange,
		}),
	}
	s := &state[K]{
		base: b,
		r:    r,
		hl:   core.NewSignal(cx, highlight[K]{}),
		set: pick.New(cx, pick.Options[K]{
			Kind:     "combobox",
			Value:    r.Value,
			Default:  r.DefaultValue,
			OnChange: r.OnValueChange,
			Multiple: r.Multiple,
			Disabled: disabled,
			ReadOnly: comp.ReadOnly,
			OnCommit: r.OnValueCommit,
			Format:   r.Format,
		}),
	}
	r.Controller.Attach(cx, s.set.State)
	primitive.RegisterState(comp, s.set.State, primitive.FormValue{
		Name: r.Name,
		Reset: func() bool {
			changed := s.set.State.Reset()
			return b.input.Reset() || changed
		},
		Focus: func() { b.inputRef.Focus() },
	})
	b.typedKey = s
	b.popup = behavior.NewPopup(cx, behavior.PopupOptions{
		Open:         b.open.Get,
		OnOpenChange: func(open bool, reason behavior.Reason) { b.open.Set(open, reason) },
	})
	b.dismiss = behavior.NewDismiss(cx, behavior.DismissOptions{
		Popup:       b.popup,
		Trigger:     b.rootRef,
		Panel:       b.panelRef,
		ReturnFocus: func() *core.Ref { return b.inputRef },
	})
	s.filtered = core.NewMemoFunc(cx, s.match, slices.Equal[[]Item[K]])
	b.empty = func() bool { return len(s.filtered.Get()) == 0 }
	b.typed = s.typed
	rootKey.Provide(cx, b)
	s.followList()

	s.set.Register(b.comp, pick.Agent[K]{
		Entries: s.agentEntries,
		Set: func(keys []K) error {
			if s.set.Multiple() {
				return s.set.Commit(keys, behavior.ReasonImperative)
			}
			return s.choose(keys[0], behavior.ReasonImperative)
		},
		Toggle: func(k K) error {
			if s.set.Multiple() || !s.set.Has(k) {
				return s.choose(k, behavior.ReasonImperative)
			}
			return s.clear(behavior.ReasonImperative)
		},
		Clear: func() error { return s.clear(behavior.ReasonImperative) },
	})
	primitive.Expose(b.comp, "inputValue", b.input)
	primitive.Expose(b.comp, "open", b.open)

	v := r.View
	v.Ref = b.rootRef
	v.Children = append(slices.Clip(v.Children), s.keys())
	return b.comp.Root(v)
}

func (s *state[K]) items() []Item[K] {
	if s.r.ItemsFunc != nil {
		return s.r.ItemsFunc()
	}
	return s.r.Items
}

func (s *state[K]) label(it Item[K]) string {
	if it.Label != "" {
		return it.Label
	}
	return s.set.Format(it.Value)
}

func (s *state[K]) find(k K) (Item[K], bool) {
	for _, it := range s.items() {
		if it.Value == k {
			return it, true
		}
	}
	return Item[K]{}, false
}

// match returns the items matching the input's text.
func (s *state[K]) match() []Item[K] {
	all := s.items()
	text := s.input.Get()
	if !s.set.Multiple() {
		if sel := s.set.State.Get(); len(sel) == 1 {
			if it, ok := s.find(sel[0]); ok && s.label(it) == text {
				text = ""
			}
		}
	}
	if strings.TrimSpace(text) == "" {
		return slices.Clone(all)
	}
	filter := s.r.Filter
	if filter == nil {
		needle := strings.ToLower(strings.TrimSpace(text))
		filter = func(it Item[K], _ string) bool {
			return strings.Contains(strings.ToLower(s.label(it)), needle)
		}
	}
	var out []Item[K]
	for _, it := range all {
		if filter(it, text) {
			out = append(out, it)
		}
	}
	return out
}

func (s *state[K]) enabled() []Item[K] {
	if s.disabled() {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.filtered.Get()), func(it Item[K]) bool { return it.Disabled })
}

func (s *state[K]) index(list []Item[K], k K) int {
	return slices.IndexFunc(list, func(it Item[K]) bool { return it.Value == k })
}

// followList keeps the highlight on a matching enabled option: cleared while
// closed, moved to the selection or, with AutoHighlight, the first option when
// the highlighted one stops matching.
func (s *state[K]) followList() {
	s.cx.Effect(func() {
		open := s.open.Get()
		list := s.enabled()
		sel := s.set.State.Get()
		s.cx.Untrack(func() {
			h := s.hl.GetUntracked()
			switch {
			case !open:
				h = highlight[K]{}
			case h.ok && s.index(list, h.key) >= 0:
				return
			default:
				h = s.initial(list, sel)
			}
			s.hl.Set(h)
		})
	})
}

// initial is the highlight of a list just opened or changed: the selection of
// a single combobox when it matches, else the first option with AutoHighlight.
func (s *state[K]) initial(list []Item[K], sel []K) highlight[K] {
	switch {
	case len(sel) > 0 && !s.set.Multiple() && s.index(list, sel[0]) >= 0:
		return highlight[K]{key: sel[0], ok: true}
	case s.r.AutoHighlight && len(list) > 0:
		return highlight[K]{key: list[0].Value, ok: true}
	}
	return highlight[K]{}
}

// move highlights the next (delta 1) or previous (delta -1) enabled option.
func (s *state[K]) move(delta int) {
	list := core.Untracked(s.cx, s.enabled)
	if len(list) == 0 {
		return
	}
	h := s.hl.GetUntracked()
	i := -1
	if h.ok {
		i = s.index(list, h.key)
	}
	switch {
	case i < 0 && delta > 0:
		i = 0
	case i < 0:
		i = len(list) - 1
	default:
		i += delta
		switch {
		case i >= len(list) && s.r.Loop:
			i = 0
		case i >= len(list):
			i = len(list) - 1
		case i < 0 && s.r.Loop:
			i = len(list) - 1
		case i < 0:
			i = 0
		}
	}
	s.hl.Set(highlight[K]{key: list[i].Value, ok: true})
}

// keys binds Up, Down and Enter while the input has the focus.
func (s *state[K]) keys() core.Node {
	return core.Show{
		When: func() bool { return s.focused.Get() && !s.disabled() },
		Then: func(cx *core.Scope) core.Node {
			nav := func(key string, delta int) {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: true}, primitive.KeyHandler(cx, func() {
					if !s.open.Peek() {
						s.popup.Set(true, behavior.ReasonTriggerPress)
						if !s.open.Peek() {
							return
						}
						h := s.hl.GetUntracked()
						if !h.ok {
							h = s.initial(core.Untracked(s.cx, s.enabled), s.set.State.Peek())
						}
						if h.ok {
							s.hl.Set(h)
							return
						}
					}
					s.move(delta)
				}))
			}
			nav("down", 1)
			nav("up", -1)
			return core.Show{
				When: s.open.Get,
				Then: func(cx *core.Scope) core.Node {
					cx.OnKeyWith("enter", core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, func() {
						if h := s.hl.GetUntracked(); h.ok {
							_ = s.choose(h.key, behavior.ReasonItemPress)
						}
					}))
					return nil
				},
			}
		},
	}
}

// typed applies text the user typed in the input and opens the popup.
func (s *state[K]) typed(text string) {
	if s.input.Set(text, behavior.ReasonInputChange) {
		s.popup.Set(true, behavior.ReasonInputChange)
	}
}

// choose selects k: a single selection puts its label in the input and closes
// the popup, a multiple one toggles k.
func (s *state[K]) choose(k K, reason behavior.Reason) error {
	if s.set.Multiple() {
		return s.set.Toggle(k, reason)
	}
	if err := s.set.Select(k, reason); err != nil {
		return err
	}
	var (
		it Item[K]
		ok bool
	)
	s.cx.Untrack(func() { it, ok = s.find(k) })
	if ok {
		s.input.Set(s.label(it), reason)
	}
	s.popup.Set(false, reason)
	return nil
}

func (s *state[K]) clear(reason behavior.Reason) error {
	if err := s.set.Clear(reason); err != nil {
		return err
	}
	s.input.Set("", reason)
	return nil
}

func (s *state[K]) agentEntries() ([]agent.Item, []K) {
	all := s.items()
	items := make([]agent.Item, len(all))
	keys := make([]K, len(all))
	for i, it := range all {
		items[i] = agent.Item{Value: s.set.Format(it.Value), Label: s.label(it), Disabled: it.Disabled}
		keys[i] = it.Value
	}
	return items, keys
}

// Input is the combobox's text field. The Root owns its Value and OnChange
// runs after the Root has taken the text.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	b := use(cx, "Input")
	in := i.View
	if in.Ref != nil {
		b.inputRef = in.Ref
	}
	b.dismiss.Layer().AddRef(b.inputRef)
	in = primitive.Part{
		Ref:       b.inputRef,
		Role:      core.RoleCombobox,
		LabelFunc: b.comp.Label,
		Disabled:  b.disabled,
		ReadOnly:  b.comp.ReadOnly,
		Expanded:  b.open.Get,
		OnFocus:   func() { b.focused.Set(true) },
		OnBlur: func() {
			b.focused.Set(false)
			b.cx.Post(b.closeOnFocusOut)
		},
	}.BindInput(in)
	in.Value = b.input.Get
	in.OnChange = primitive.Chain(b.typed, in.OnChange)
	return in
}

// closeOnFocusOut closes the popup once the focus has moved somewhere other
// than the input and the popup's content.
func (b *base) closeOnFocusOut() {
	if b.focused.GetUntracked() || !b.open.Peek() {
		return
	}
	if core.FocusedRef(b.cx) == nil || b.inputRef.HoldsFocus() || b.panelRef.HoldsFocus() {
		return
	}
	b.popup.Set(false, behavior.ReasonFocusOut)
}

// Trigger is a button toggling the popup; it takes no keyboard focus and
// returns it to the input.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	b := use(cx, "Trigger")
	ref := primitive.RefOr(t.View.Ref)
	b.dismiss.Layer().AddRef(ref)
	return primitive.Part{
		Scope:         cx,
		Ref:           ref,
		Role:          core.RoleButton,
		Disabled:      b.disabled,
		Expanded:      b.open.Get,
		ShowsExpanded: true,
		NoFocus:       true,
		OnPress: func(core.PressEvent) {
			b.popup.Toggle(behavior.ReasonTriggerPress)
			b.inputRef.Focus()
		},
	}.Bind(t.View)
}

// Content is the popup: an overlay mounted while the combobox is open,
// anchored to the Root unless the caller anchors it. Escape and presses
// outside it and the Root close it.
type Content struct {
	View core.Overlay
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	b := use(cx, "Content")
	return core.Show{
		When: b.open.Get,
		Then: func(cx *core.Scope) core.Node {
			o := c.View
			if o.Ref == nil {
				o.Ref = b.panelRef
			} else {
				b.panelRef = o.Ref
				b.dismiss.Layer().AddRef(o.Ref)
			}
			if o.Anchor == nil && o.AnchorBounds == nil {
				o.Anchor = b.rootRef
			}
			return b.dismiss.BindOverlay(o)
		},
	}
}

// List is the listbox of the items matching the input, a Row per item after
// the View's own children.
type List[K comparable] struct {
	View core.View
	Row  func(cx *core.Scope, item func() Item[K]) core.Node
}

// Render implements core.Node.
func (l List[K]) Render(cx *core.Scope) core.Node {
	s := useKeyed[K](cx, "List")
	v := primitive.Part{
		Role:            core.RoleListbox,
		LabelFunc:       s.comp.Label,
		MultiSelectable: s.set.Multiple(),
	}.Bind(l.View)
	if l.Row != nil {
		v.Children = append(slices.Clip(v.Children), core.Each(s.filtered.Get,
			func(it Item[K]) K { return it.Value },
			func(cx *core.Scope, item func() Item[K], _ func() int) core.Node { return l.Row(cx, item) }))
	}
	return v
}

// Option is the row of one item; pressing it selects the item. It is styled
// Focused, with the "highlighted" data attribute, while highlighted.
//
// View.Label names the option; the item's label when empty.
type Option[K comparable] struct {
	View core.View
	// Value is the item's key.
	Value K
}

// Render implements core.Node.
func (o Option[K]) Render(cx *core.Scope) core.Node {
	s := useKeyed[K](cx, "Option")
	own := primitive.LabelOf(o.View, "")
	label := func() string {
		if l := own(); l != "" {
			return l
		}
		it, _ := s.find(o.Value)
		return s.label(it)
	}
	highlighted := func() bool {
		h := s.hl.Get()
		return h.ok && h.key == o.Value
	}
	return primitive.Part{
		Scope:     cx,
		Role:      core.RoleOption,
		LabelFunc: label,
		Disabled: func() bool {
			it, ok := s.find(o.Value)
			return s.disabled() || !ok || it.Disabled
		},
		Selected:      func() bool { return s.set.Has(o.Value) },
		SelectionItem: func() bool { return true },
		NoFocus:       true,
		PartStates: func() core.PartStates {
			if !highlighted() {
				return core.PartStates{}
			}
			return core.PartStates{Focused: true, Data: []string{"highlighted"}}
		},
		OnPress: func(core.PressEvent) { _ = s.choose(o.Value, behavior.ReasonItemPress) },
	}.Bind(o.View)
}

// Empty is shown while no item matches the input.
type Empty struct {
	View core.View
}

// Render implements core.Node.
func (e Empty) Render(cx *core.Scope) core.Node {
	b := use(cx, "Empty")
	return core.Show{
		When: b.empty,
		Then: func(*core.Scope) core.Node {
			return primitive.Part{Role: core.RoleStatus}.Bind(e.View)
		},
	}
}
