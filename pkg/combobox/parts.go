package combobox

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/internal/pick"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
)

// inSheetKey marks the parts rendered inside a Content.
var inSheetKey = core.NewKey[bool]("nsgo-ui/combobox.sheet", false)

// Input is the combobox's text field. The Root owns its Value and OnChange
// runs after the Root has taken the text. In a multiple combobox Backspace
// in the empty input removes the last selected option, and Left (Right in
// RTL) moves the focus to the last Chip.
//
// An Input inside the Content is a second field for a sheet: it takes the
// focus as the sheet opens, the Input outside getting it back as it
// closes.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	b := use(cx, "Input")
	in := i.View
	ref := in.Ref
	switch {
	case inSheetKey.Use(cx):
		if ref == nil {
			ref = new(core.Ref)
		}
		b.sheetInput = ref
		cx.Cleanup(func() {
			if b.sheetInput == ref {
				b.sheetInput = nil
			}
		})
	case ref != nil:
		b.inputRef = ref
	default:
		ref = b.inputRef
	}
	b.dismiss.Layer().AddRef(ref)
	in = primitive.Part{
		Ref:        ref,
		Role:       core.RoleCombobox,
		LabelFunc:  b.comp.Label,
		LabelledBy: b.labelledBy(),
		Disabled:   b.disabled,
		ReadOnly:   b.comp.ReadOnly,
		Expanded:   b.open.Get,
		OnFocus:    func() { b.focused.Set(true) },
		OnBlur: func() {
			b.focused.Set(false)
			b.cx.Post(b.closeOnFocusOut)
		},
	}.BindInput(in)
	in.Value = b.input.Get
	in.OnChange = primitive.Chain(b.typed, in.OnChange)
	in.OnKeyPress = primitive.Chain(func(key string) {
		if key == "Backspace" {
			b.cx.Untrack(func() { primitive.KeyHandler(b.cx, func() { b.backspace() })() })
		}
	}, in.OnKeyPress)
	return in
}

func (b *base) labelledBy() []*core.Ref {
	if b.labelRef == nil {
		return nil
	}
	return []*core.Ref{b.labelRef}
}

// closeOnFocusOut closes the popup once the focus has moved somewhere other
// than the input and the popup's content.
func (b *base) closeOnFocusOut() {
	if b.focused.GetUntracked() || !b.open.Peek() {
		return
	}
	if core.FocusedRef(b.cx) == nil || b.inputRef.HoldsFocus() || b.panelRef.HoldsFocus() || b.rootRef.HoldsFocus() {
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

// Label is the visible label of the combobox's input: pressing it focuses
// the input, which screen readers name by it. Render it after the Input
// when the Input has a Ref of its own.
type Label struct {
	View core.View
}

// Render implements core.Node.
func (l Label) Render(cx *core.Scope) core.Node {
	b := use(cx, "Label")
	v := l.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	if b.labelRef == nil {
		b.labelRef = v.Ref
	}
	if v.LabelFor == nil {
		v.LabelFor = b.inputRef
	}
	return v
}

// Content is the popup: an overlay mounted while the combobox is open,
// anchored to the Root unless the caller anchors it. Escape and presses
// outside it and the Root close it.
//
// With Presentation PresentSheet, or PresentAuto on a small touch screen,
// its children lie in a sheet along the window's bottom instead, over an
// inert page: a modal dialog named as the combobox, with the "presentation=sheet" data
// state, that a swipe down or a press beside it closes. Put an Input in it
// to type in the sheet.
type Content struct {
	View         core.Overlay
	Presentation behavior.Presentation
}

var (
	cover     = core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Width: core.Pct(100), Height: core.Pct(100)}
	fill      = core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0)}
	sheetArea = cover.Merge(core.Style{Direction: core.Column, JustifyContent: core.JustifyEnd, AlignItems: core.AlignStretch})
)

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	b := use(cx, "Content")
	env := cx.Env()
	return core.Show{
		When: b.open.Get,
		Then: func(cx *core.Scope) core.Node {
			inSheetKey.Provide(cx, true)
			if c.Presentation != behavior.PresentPopover {
				cx.Effect(func() {
					sheet := c.Presentation.Resolve(env.Window().Width, env.Pointer()) == behavior.PresentSheet
					cx.Untrack(func() {
						b.sheet.Set(sheet)
						b.dismiss.SetModal(sheet, sheet)
					})
				})
				cx.Cleanup(func() {
					if !b.cx.Disposed() {
						b.sheet.Set(false)
						b.dismiss.SetModal(false, false)
					}
				})
			}
			return core.Dynamic(func(cx *core.Scope) core.Node {
				if b.sheet.Get() {
					return b.sheetLayer(cx, c.View)
				}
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
			})
		},
	}
}

// sheetLayer lays o's children in a sheet along the window's bottom.
func (b *base) sheetLayer(cx *core.Scope, o core.Overlay) core.Node {
	swipe := behavior.NewSwipe(cx, behavior.SwipeOptions{
		Directions: behavior.SwipeDown,
		OnSwipe: func(e behavior.SwipeEvent) {
			if e.Direction == behavior.SwipeDown {
				b.dismiss.Dismiss(behavior.ReasonSwipe)
			}
		},
	})
	panel := core.View{
		Ref:       b.panelRef,
		TestID:    o.TestID,
		Class:     o.Class,
		ClassFunc: o.ClassFunc,
		Style:     o.Style,
		StyleFunc: o.StyleFunc,
		Children:  o.Children,
		PartStates: func() core.PartStates {
			return core.PartStates{Data: []string{primitive.DataValue(primitive.DataPresentation, "sheet")}}
		},
	}
	panel = b.dismiss.BindPanel(cx, swipe.Bind(panel))
	backdrop := b.dismiss.BindBackdrop(core.View{Style: fill, OnPress: func(core.PressEvent) {}})
	cx.Post(func() {
		if b.sheetInput != nil {
			b.sheetInput.Focus()
		}
	})
	return b.dismiss.BindOverlay(core.Overlay{
		Ref:       new(core.Ref),
		Style:     sheetArea,
		Role:      core.RoleDialog,
		LabelFunc: b.comp.Label,
		Children:  []core.Node{primitive.TrackInput(cx, backdrop), panel},
	})
}

// List is the listbox of the items matching the input, a Row per item after
// the View's own children, below the Heading of its group when set.
type List[K comparable] struct {
	View    core.View
	Row     func(cx *core.Scope, item func() Item[K]) core.Node
	Heading func(cx *core.Scope, group string) core.Node
}

// Render implements core.Node.
func (l List[K]) Render(cx *core.Scope) core.Node {
	s := useKeyed[K](cx, "List")
	v := s.bindList(l.View)
	if l.Row == nil && l.Heading == nil {
		return v
	}
	v.Children = append(slices.Clip(v.Children), core.Each(s.rows.Get,
		func(r behavior.ListRow[K]) any { return r.ID() },
		func(cx *core.Scope, row func() behavior.ListRow[K], _ func() int) core.Node {
			r := core.Untracked(cx, row)
			if r.Kind == behavior.ListRowGroup {
				if l.Heading == nil {
					return nil
				}
				return l.Heading(cx, r.Label)
			}
			if l.Row == nil {
				return nil
			}
			return l.Row(cx, func() Item[K] { return s.itemOf(row().Key) })
		}))
	return v
}

func (s *state[K]) listPart() primitive.Part {
	return primitive.Part{
		Role:            core.RoleListbox,
		LabelFunc:       s.comp.Label,
		MultiSelectable: s.set.Multiple(),
	}
}

func (s *state[K]) bindList(v core.View) core.View {
	v = s.listPart().Bind(v)
	if s.r.Loading != nil {
		v.Busy = primitive.Any(s.r.Loading, v.Busy)
	}
	return v
}

// itemOf returns the item of k, or one holding k alone. Tracked.
func (s *state[K]) itemOf(k K) Item[K] {
	if it, ok := s.find(k); ok {
		return it
	}
	return Item[K]{Value: k}
}

// VirtualList is a List whose rows render near the viewport of a core.List
// (behavior.Virtualizer): the keys still move through every option,
// scrolling the highlighted one into view, the list scrolled near its end
// runs the Root's OnLoadMore, and each option tells assistive technology
// its position and the number of matches ("3 of 600") as its description.
type VirtualList[K comparable] struct {
	View core.List
	// Row builds the row of item; row.Kept reports a copy rendered outside
	// the window so the highlight stays on it, which needs a TestID of its
	// own.
	Row     func(cx *core.Scope, item Item[K], row behavior.VirtualRow) core.Node
	Heading func(cx *core.Scope, group string) core.Node
	// EstimatedSize is a row's expected size before it is measured; 40
	// when 0.
	EstimatedSize core.Points
}

// Render implements core.Node.
func (l VirtualList[K]) Render(cx *core.Scope) core.Node {
	s := useKeyed[K](cx, "VirtualList")
	v := behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
		Count:         func() int { return len(s.rows.Get()) },
		Key:           func(i int) any { return s.rows.Get()[i].ID() },
		EstimatedSize: l.EstimatedSize,
		Keep: func() []int {
			k, ok := s.lb.Highlighted()
			if !ok || k.kind != rowOption {
				return nil
			}
			return []int{slices.IndexFunc(s.rows.Get(), func(r behavior.ListRow[K]) bool { return r.Kind == behavior.ListRowOption && r.Key == k.key })}
		},
		OnEnd: s.r.OnLoadMore,
		Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
			rows := core.Untracked(cx, s.rows.Get)
			i := core.Untracked(cx, row.Index)
			if i < 0 || i >= len(rows) {
				return nil
			}
			r := rows[i]
			if r.Kind == behavior.ListRowGroup {
				if l.Heading == nil {
					return nil
				}
				return l.Heading(cx, r.Label)
			}
			if l.Row == nil {
				return nil
			}
			return l.Row(cx, core.Untracked(cx, func() Item[K] { return s.itemOf(r.Key) }), row)
		},
	})
	s.virt.Set(v)
	cx.Cleanup(func() {
		if s.virt.GetUntracked() == v {
			s.virt.Set(nil)
		}
	})
	list := l.View
	return primitive.TrackInput(cx, s.bindList(core.View{
		Style:    core.Style{Direction: core.Column, MinHeight: core.Pt(0)},
		Children: []core.Node{v.List(list)},
	}))
}

// Option is the row of one item; pressing it, or Enter while it is
// highlighted, picks the item. The pointer resting on it highlights it. It
// is styled Focused, with the "highlighted" data attribute, while
// highlighted.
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
	key := navKey[K]{kind: rowOption, key: o.Value}
	own := primitive.LabelOf(o.View, "")
	label := func() string {
		if l := own(); l != "" {
			return l
		}
		return s.label(s.itemOf(o.Value))
	}
	shown := func() (behavior.ListRow[K], bool) { return s.row(o.Value) }
	selected := func() bool { return s.set.Has(o.Value) }
	disabled := func() bool {
		r, ok := shown()
		return s.disabled() || !ok || r.Disabled
	}
	pick.ProvideItem(cx, &pick.Item{
		Selected:    selected,
		Highlighted: func() bool { return s.lb.IsHighlighted(key) },
		Disabled:    disabled,
		Label:       label,
		Matches: func() []text.Range {
			r, _ := shown()
			return r.Matches
		},
	})
	v := s.bindRow(cx, o.View, key)
	return primitive.Part{
		Scope:         cx,
		Role:          core.RoleOption,
		LabelFunc:     label,
		Disabled:      disabled,
		Selected:      selected,
		SelectionItem: func() bool { return true },
		Description: func() string {
			if s.virt.Get() == nil {
				return ""
			}
			opts := s.options()
			if i := slices.IndexFunc(opts, func(r behavior.ListRow[K]) bool { return r.Key == o.Value }); i >= 0 {
				return fmt.Sprintf("%d of %d", i+1, len(opts))
			}
			return ""
		},
	}.Bind(v)
}

// ItemIndicator marks the selected state of the Option it is inside, as a
// check mark: it renders while the option is selected, or always with
// KeepMounted, styled by the option's states. Assistive technology skips
// it.
type ItemIndicator struct {
	View        core.View
	KeepMounted bool
}

// Render implements core.Node.
func (i ItemIndicator) Render(cx *core.Scope) core.Node {
	return pick.UseItem(cx, "combobox: ItemIndicator").Indicator(i.View, i.KeepMounted)
}

// ItemText shows the label of the Option it is inside, or Text's own
// content, with the parts the input's text matched in Match's style (bold
// when zero).
type ItemText struct {
	Text  core.Text
	Match core.Style
}

// Render implements core.Node.
func (i ItemText) Render(cx *core.Scope) core.Node {
	match := i.Match
	if reflect.ValueOf(match).IsZero() {
		match.FontWeight = core.FontWeightBold
	}
	return pick.UseItem(cx, "combobox: ItemText").Text(i.Text, match)
}

// GroupLabel is the heading of a group of options, as a List's Heading
// renders.
type GroupLabel struct {
	View core.View
}

// Render implements core.Node.
func (g GroupLabel) Render(cx *core.Scope) core.Node { return g.View }

// Empty is shown while no item matches the input and none is loading.
type Empty struct {
	View core.View
}

// Render implements core.Node.
func (e Empty) Render(cx *core.Scope) core.Node {
	b := use(cx, "Empty")
	return core.Show{
		When: func() bool { return b.empty() && !b.loading() },
		Then: func(*core.Scope) core.Node {
			return primitive.Part{Role: core.RoleStatus}.Bind(e.View)
		},
	}
}

func (b *base) loading() bool {
	s := b.typedKey.(interface{ isLoading() bool })
	return s.isLoading()
}

func (s *state[K]) isLoading() bool { return s.r.Loading != nil && s.r.Loading() }

func (s *state[K]) loadError() error {
	if s.r.Error == nil {
		return nil
	}
	return s.r.Error()
}

// Clear is a button that clears the selection and the input's text, for
// ReasonClearPress; it renders while there is either, takes no keyboard
// focus and keeps it in the input. Its label is "Clear" unless View says
// otherwise.
type Clear struct {
	View core.View
}

// Render implements core.Node.
func (c Clear) Render(cx *core.Scope) core.Node {
	b := use(cx, "Clear")
	return core.Show{
		When: func() bool {
			return (b.hasValue() || b.input.Get() != "") && !b.disabled() && !b.comp.ReadOnly()
		},
		Then: func(cx *core.Scope) core.Node {
			ref := primitive.RefOr(c.View.Ref)
			b.dismiss.Layer().AddRef(ref)
			return primitive.Part{
				Scope:   cx,
				Ref:     ref,
				Role:    core.RoleButton,
				Label:   "Clear",
				NoFocus: true,
				OnPress: func(core.PressEvent) {
					_ = b.clear(ReasonClearPress)
					b.inputRef.Focus()
				},
			}.Bind(c.View)
		},
	}
}

// Value shows the labels of the selected items, joined by commas, or
// Placeholder with the "placeholder" data state while none is selected.
// Format, when set, writes the text instead.
type Value[K comparable] struct {
	View        core.View
	Placeholder string
	Format      func(selected []Item[K]) string
}

// Render implements core.Node.
func (v Value[K]) Render(cx *core.Scope) core.Node {
	s := useKeyed[K](cx, "Value")
	selected := func() []Item[K] {
		var out []Item[K]
		for _, k := range s.set.State.Get() {
			out = append(out, s.itemOf(k))
		}
		return out
	}
	content := func() string {
		sel := selected()
		if v.Format != nil {
			return v.Format(sel)
		}
		if len(sel) == 0 {
			return v.Placeholder
		}
		labels := make([]string, len(sel))
		for i, it := range sel {
			labels[i] = s.label(it)
		}
		return strings.Join(labels, ", ")
	}
	view := primitive.Part{PartStates: func() core.PartStates {
		if len(s.set.State.Get()) == 0 {
			return core.PartStates{Data: []string{"placeholder"}}
		}
		return core.PartStates{}
	}}.Bind(v.View)
	view.Children = append(slices.Clip(view.Children), core.Text{ContentFunc: content})
	return view
}

// StatusState is what a Status part shows.
type StatusState struct {
	// Loading and Err are the Root's Loading and Error.
	Loading bool
	Err     error
	// Count is the number of matches shown.
	Count int
}

// Status is a polite live region (RoleStatus) for the state of items that
// load: "Loading" while the Root's Loading reports true, the error's
// message once Error returns one, or what Text writes. It shows the
// "loading" and "error" data states and stays mounted so screen readers
// hear it change.
type Status struct {
	View core.View
	Text func(st StatusState) string
}

// Render implements core.Node.
func (st Status) Render(cx *core.Scope) core.Node {
	b := use(cx, "Status")
	s := b.typedKey.(interface {
		isLoading() bool
		loadError() error
	})
	state := func() StatusState { return StatusState{Loading: s.isLoading(), Err: s.loadError(), Count: b.count()} }
	content := func() string {
		x := state()
		if st.Text != nil {
			return st.Text(x)
		}
		switch {
		case x.Loading:
			return "Loading"
		case x.Err != nil:
			return x.Err.Error()
		}
		return ""
	}
	v := primitive.Part{Role: core.RoleStatus, PartStates: func() core.PartStates {
		x := state()
		var data []string
		if x.Loading {
			data = append(data, "loading")
		}
		if x.Err != nil {
			data = append(data, "error")
		}
		return core.PartStates{Data: data}
	}}.Bind(st.View)
	v.Children = append(slices.Clip(v.Children), core.Text{ContentFunc: content})
	return v
}
