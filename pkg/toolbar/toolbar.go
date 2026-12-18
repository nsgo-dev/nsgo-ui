// Package toolbar is a headless, unstyled toolbar: a Root grouping Item
// controls behind a single Tab stop.
//
//	toolbar.Root{View: core.View{Label: "Formatting"}, Children: ...}
//	  toolbar.Item{View: core.View{Label: "Bold", OnPress: ..., ...}}
//	  toolbar.Separator{}
//	  toolbar.Group{View: core.View{Label: "Align"}, Children: ...}
//	  toolbar.Link{URL: "https://example.com/help", View: core.View{Label: "Help"}}
//	  toolbar.Input{View: core.Input{Label: "Search"}}
//
// Arrow keys along Root.Orientation move focus between enabled items (Left
// and Right mirrored in RTL), Home and End jump to the ends, and Tab returns
// to the item focused last. With FocusableWhenDisabled the arrows reach
// disabled items too. An Item's As hands its bound View to another
// component's part, such as a menu.Trigger, which Down opens. An Input
// keeps the arrow keys that move its caret and leaves for the next or
// previous item only from the caret's edge; a number input inside it keeps
// Up and Down to step.
//
// Root registers a "toolbar" component with the active agent.Bridge and
// pushes its label onto the agent section path, so controls inside can be
// addressed as "Formatting > Bold". An Item with OnPress registers as a
// "button" and a Link as a "link", both with a "press" action.
package toolbar

import (
	"slices"
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/separator"
	"github.com/nsgo-dev/nsgo/core"
)

type rootCtx struct {
	comp        *primitive.Component
	roving      *behavior.RovingFocus
	orientation primitive.Orientation
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/toolbar.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("toolbar." + part + " must be rendered inside toolbar.Root")
	}
	return r
}

// groupDisabled is the Disabled of the Groups around a part.
var groupDisabled = core.NewKey[func() bool]("nsgo-ui/toolbar.Group", nil)

// disabled reports whether the toolbar, a Group around the part or the
// part's own disabled says so.
func (r *rootCtx) disabled(cx *core.Scope, own func() bool) func() bool {
	return primitive.Any(r.comp.Disabled, groupDisabled.Use(cx), own)
}

// Root groups the toolbar's items. Its View defaults to RoleToolbar;
// View.Label names the toolbar and its agent section, and View.Disabled
// disables every item.
type Root struct {
	View core.View
	// Orientation picks the arrow keys that move between items.
	Orientation primitive.Orientation
	// FocusableWhenDisabled keeps disabled items reachable with the arrow
	// keys, as toolbars commonly do; pressing them still does nothing.
	FocusableWhenDisabled bool
}

// Render implements core.Node.
func (t Root) Render(cx *core.Scope) core.Node {
	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "toolbar",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleToolbar,
		Disabled:  v.Disabled,

		FocusableWhenDisabled: t.FocusableWhenDisabled,
	})
	comp.SetState(func() map[string]any {
		return map[string]any{"orientation": t.Orientation.String()}
	})
	agent.ProvideSection(cx, core.Untracked(cx, comp.Label))
	r := &rootCtx{
		comp:        comp,
		orientation: t.Orientation,
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     t.Orientation.Axis(),
			HomeKeys: true,
			Remember: true,

			FocusableWhenDisabled: t.FocusableWhenDisabled,
		}),
	}
	rootKey.Provide(cx, r)
	v = comp.Root(v)
	v.Children = append(slices.Clone(v.Children), r.roving.Keys())
	return v
}

// Item is one focusable toolbar control. Its View defaults to RoleButton;
// View.Label names it for agents and View.Disabled skips it.
type Item struct {
	View core.View
	// As, when set, renders the bound View through another component's
	// part instead, as a menu.Trigger, a toggle or a popover trigger: the
	// part merges its own handlers and registers with agents itself, and
	// the item stays in the toolbar's arrow key order.
	//
	//	toolbar.Item{View: v, As: func(v core.View) core.Node { return menu.Trigger{View: v} }}
	As func(v core.View) core.Node
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := use(cx, "Item")
	v := r.bind(cx, it.View, core.RoleButton)
	if it.As != nil {
		return it.As(v)
	}
	if press := v.OnPress; press != nil {
		r.pressable(cx, "button", it.View, v, press)
	}
	return v
}

// bind makes v an item of the toolbar.
func (r *rootCtx) bind(cx *core.Scope, v core.View, role core.Role) core.View {
	disabled := r.disabled(cx, v.Disabled)
	v = primitive.Part{
		Scope:    cx,
		Role:     role,
		Disabled: r.disabled(cx, nil),

		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}.Bind(v)
	return r.roving.Bind(cx, v, behavior.RovingItem{Disabled: disabled})
}

// pressable registers v as an agent component of kind with a "press"
// action running press.
func (r *rootCtx) pressable(cx *core.Scope, kind string, own, v core.View, press func(core.PressEvent)) {
	disabled := r.disabled(cx, own.Disabled)
	c := primitive.New(cx, primitive.Spec{
		Kind:      kind,
		LabelFunc: primitive.LabelOf(own, ""),
		Ref:       v.Ref,
		Disabled:  disabled,
	})
	c.Action("press", func([]any) (any, error) {
		press(core.PressEvent{})
		return true, nil
	})
}

// Link is a toolbar item that opens URL when pressed, after the View's own
// OnPress. Its View defaults to RoleLink; View.Label names it for agents.
type Link struct {
	View core.View
	// URL is opened with core.Scope.OpenURL; empty opens nothing, for a
	// link the View's OnPress follows itself.
	URL string
}

// Render implements core.Node.
func (l Link) Render(cx *core.Scope) core.Node {
	r := use(cx, "Link")
	v := l.View
	if l.URL != "" {
		v.OnPress = primitive.Chain(v.OnPress, func(core.PressEvent) { cx.OpenURL(l.URL, nil) })
	}
	v = r.bind(cx, v, core.RoleLink)
	if press := v.OnPress; press != nil {
		r.pressable(cx, "link", l.View, v, press)
	}
	return v
}

// Group is a RoleGroup of items inside the Root, named by View.Label; its
// View.Disabled disables every item inside it. The items stay in the
// toolbar's arrow key order.
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	r := use(cx, "Group")
	groupDisabled.Provide(cx, r.disabled(cx, g.View.Disabled))
	v := g.View
	v.Disabled = nil
	return primitive.Part{Role: core.RoleGroup}.Bind(v)
}

// Separator divides the Root's items: a separator.Root across the
// toolbar, vertical in a horizontal toolbar and horizontal in a vertical
// one, out of the focus order.
type Separator struct {
	View core.View
}

// Render implements core.Node.
func (s Separator) Render(cx *core.Scope) core.Node {
	r := use(cx, "Separator")
	o := primitive.Vertical
	if r.orientation == primitive.Vertical {
		o = primitive.Horizontal
	}
	return separator.Root{View: s.View, Orientation: o}
}

// Input is a text field among the toolbar's items. It is an item the
// arrow keys reach, yet keeps the keys that move its caret: the arrow
// toward the previous item leaves it only with the caret at the start of
// the text, and the one toward the next item only at its end, mirrored in
// RTL. As a text field it stays a Tab stop of its own.
type Input struct {
	View core.Input
	// As, when set, renders the bound core.Input through another
	// component's input part, such as a numberinput.Input inside its
	// numberinput.Root, which keeps Up and Down to step.
	As func(in core.Input) core.Node
	// Steps marks an input Up and Down step, as a number input: in a
	// vertical toolbar it keeps them and is left with Tab.
	Steps bool
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	in := i.View
	in.Ref = primitive.RefOr(in.Ref)
	disabled := r.disabled(cx, in.Disabled)
	bound := r.roving.Bind(cx, core.View{Ref: in.Ref}, behavior.RovingItem{Disabled: disabled})

	length := core.NewSignal(cx, utf16Len(in.DefaultValue))
	if value := in.Value; value != nil {
		cx.Effect(func() { length.Set(utf16Len(value())) })
	}
	// caret is the selection, -1 while not known since the focus came.
	caret := core.NewSignal(cx, core.TextRange{Start: -1, End: -1})
	focused := core.NewSignal(cx, false)
	in.Disabled = disabled
	in.OnFocus = primitive.Chain0(bound.OnFocus, func() {
		caret.Set(core.TextRange{Start: -1, End: -1})
		focused.Set(true)
	}, in.OnFocus)
	in.OnBlur = primitive.Chain0(bound.OnBlur, func() { focused.Set(false) }, in.OnBlur)
	in.OnSelectionChange = primitive.Chain(func(sel core.TextRange) {
		caret.Set(sel)
		if sel.End > length.GetUntracked() {
			length.Set(sel.End)
		}
	}, in.OnSelectionChange)
	in.OnChange = primitive.Chain(func(text string) {
		n := utf16Len(text)
		length.Set(n)
		caret.Set(core.TextRange{Start: n, End: n})
	}, in.OnChange)

	atStart := func() bool {
		if length.Get() == 0 {
			return true
		}
		c := caret.Get()
		return c.Start == 0 && c.End == 0
	}
	atEnd := func() bool {
		n, c := length.Get(), caret.Get()
		return n == 0 || c.Start >= 0 && c.Start == c.End && c.Start >= n
	}
	leave := func(cx *core.Scope, key string, at func() bool, step behavior.RovingStep) core.Node {
		return core.Show{When: at, Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, func() { r.roving.Move(step) }))
			return nil
		}}
	}
	keys := core.Show{
		When: func() bool { return focused.Get() && !disabled() },
		Then: func(cx *core.Scope) core.Node {
			if r.orientation == primitive.Vertical {
				if i.Steps {
					return nil
				}
				return core.Group{
					leave(cx, "up", atStart, behavior.StepPrevious),
					leave(cx, "down", atEnd, behavior.StepNext),
				}
			}
			rtl := cx.Env().RTL
			return core.Show{When: rtl, Then: func(cx *core.Scope) core.Node {
				return core.Group{
					leave(cx, "right", atStart, behavior.StepPrevious),
					leave(cx, "left", atEnd, behavior.StepNext),
				}
			}, Else: func(cx *core.Scope) core.Node {
				return core.Group{
					leave(cx, "left", atStart, behavior.StepPrevious),
					leave(cx, "right", atEnd, behavior.StepNext),
				}
			}}
		},
	}
	var node core.Node = in
	if i.As != nil {
		node = i.As(in)
	}
	return core.Group{node, keys}
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }
