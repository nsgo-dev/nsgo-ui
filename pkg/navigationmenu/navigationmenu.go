// Package navigationmenu is a headless site navigation component following
// the WAI-ARIA disclosure-navigation pattern: a Root landmark (RoleNavigation)
// with a List of Items containing top-level Links or disclosure Triggers that
// open Content panels, optionally rendered inside a shared Viewport with
// motion direction and size signals, and an Indicator following the active or
// hovered item.
//
//	navigationmenu.Root{View: core.View{Label: "Main", Children: []core.Node{
//		navigationmenu.List{View: core.View{Children: []core.Node{
//			navigationmenu.Item{Value: "docs", View: core.View{Children: []core.Node{
//				navigationmenu.Trigger{View: core.View{Label: "Docs", Children: ...}},
//				navigationmenu.Content{View: core.View{Children: []core.Node{
//					navigationmenu.Link{URL: "/docs/start", CloseOnSelect: true, View: ...},
//				}}},
//			}}},
//			navigationmenu.Item{View: core.View{Children: []core.Node{
//				navigationmenu.Link{URL: "/pricing", Current: isPricing, View: ...},
//			}}},
//			navigationmenu.Indicator{FollowHover: true, View: ...},
//		}}},
//		navigationmenu.Viewport{View: ...},
//	}}}
//
// Every enabled top-level Trigger and Link is its own Tab stop, so Tab moves
// naturally through the navigation bar and into any open Content panel; arrow
// keys along Root.Orientation (Left and Right mirrored in RTL; Up and Down in
// a vertical sidebar) and Home/End also step between top-level items. Enter,
// Space or a press on a Trigger toggles its Content, and Escape or an outside
// press closes it, returning focus to the Trigger on Escape. By default,
// resting the pointer on a Trigger opens its Content after Delay and switches
// immediately between Triggers while open; set ClickOnly to require presses.
//
// Without a Viewport, each Content renders inline inside its Item as a
// behavior.Panel (suited to a vertical sidebar). With a Viewport, all Content
// panels render inside the shared Viewport, which exposes ViewportOf (size,
// motion phase and direction signals) and shows "starting-style", "ending-style" and
// "activation-direction" data state.
//
// Root registers a "navigationmenu" component with the active agent.Bridge
// exposing "value", "open" and "orientation", its disclosure items as Items,
// and the "setValue", "open" and "close" actions, and pushes its label onto
// the agent section path so Links inside closed Content panels are reached
// through Reveals.
package navigationmenu

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultDelay is how long the pointer rests on a Trigger before its
	// Content opens when Root.Delay is zero.
	DefaultDelay = 200 * time.Millisecond
	// DefaultCloseDelay is how long after the pointer leaves both Trigger
	// and Content/Viewport before a hover-opened panel closes when
	// Root.CloseDelay is zero.
	DefaultCloseDelay = 300 * time.Millisecond
)

type topEntry struct {
	ref      *core.Ref
	disabled func() bool
	current  func() bool
}

type contentEntry struct {
	value string
	view  core.View
	ref   *core.Ref
}

type rootCtx struct {
	cx                   *core.Scope
	comp                 *primitive.Component
	state                *primitive.State[string]
	items                *primitive.ItemSet
	dismiss              *behavior.Dismiss
	ind                  *primitive.Indicator
	orientation          primitive.Orientation
	delay                time.Duration
	closeDelay           time.Duration
	clickOnly            bool
	onOpenChangeComplete func(bool)

	triggerRefs map[string]*core.Ref
	topItems    []*topEntry
	topChanged  *core.Signal[int]
	seq         int

	hasViewport *core.Signal[bool]
	contents    *core.Signal[[]*contentEntry]
	viewport    *ViewportState

	// hoverOpen is true while the currently open panel was opened by hover.
	hoverOpen bool
	stopOpen  func() bool
	stopClose func() bool
	prev      *core.Signal[string]
}

var (
	rootKey    = core.NewKey[*rootCtx]("nsgo-ui/navigationmenu.Root", nil)
	itemKey    = core.NewKey[*itemCtx]("nsgo-ui/navigationmenu.Item", nil)
	contentKey = core.NewKey[bool]("nsgo-ui/navigationmenu.Content", false)
	linkKey    = core.NewKey[*linkCtx]("nsgo-ui/navigationmenu.Link", nil)
	vpKey      = core.NewKey[*ViewportState]("nsgo-ui/navigationmenu.Viewport", nil)
)

type itemCtx struct {
	value string
}

type linkCtx struct {
	current  func() bool
	disabled func() bool
}

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("navigationmenu." + part + " must be rendered inside navigationmenu.Root")
	}
	return r
}

func useItem(cx *core.Scope, part string) *itemCtx {
	it := itemKey.Use(cx)
	if it == nil {
		panic("navigationmenu." + part + " must be rendered inside navigationmenu.Item")
	}
	return it
}

// ViewportState exposes reactive state and layout measurements of the shared
// Viewport for views rendered inside it via ViewportOf.
type ViewportState struct {
	r        *rootCtx
	presence *behavior.Presence
	size     *core.Signal[core.Size]
}

// ViewportOf returns the ViewportState of the enclosing navigationmenu.Viewport,
// or nil outside one.
func ViewportOf(cx *core.Scope) *ViewportState { return vpKey.Use(cx) }

// Open reports whether any Content panel is open, tracked.
func (v *ViewportState) Open() bool { return v.r.state.Get() != "" }

// Mounted reports whether the Viewport is shown (open, or exiting through its
// transition), tracked.
func (v *ViewportState) Mounted() bool { return v.presence.Mounted() }

// Phase returns the Viewport's motion phase, tracked.
func (v *ViewportState) Phase() behavior.MotionPhase { return v.presence.Phase() }

// Size returns the measured size of the active Content panel, tracked.
func (v *ViewportState) Size() core.Size { return v.size.Get() }

// Width returns the measured width of the active Content panel, tracked.
func (v *ViewportState) Width() core.Points { return v.size.Get().Width }

// Height returns the measured height of the active Content panel, tracked.
func (v *ViewportState) Height() core.Points { return v.size.Get().Height }

// Direction returns where the active item lies on screen from the item open
// before it, tracked.
func (v *ViewportState) Direction() primitive.ActivationDirection { return v.r.ind.Direction() }

// Active returns the value of the currently open item, or "" when closed, tracked.
func (v *ViewportState) Active() string { return v.r.state.Get() }

// Previous returns the value of the item open before the current one, tracked.
func (v *ViewportState) Previous() string { return v.r.prev.Get() }

// Root owns the open item value, hover timers, dismissal and agent
// registration. Its View defaults to RoleNavigation; View.Label names the
// landmark and its agent section, and View.Disabled disables every trigger
// and link inside it.
type Root struct {
	View core.View
	// Value makes the open item controlled ("" means closed); OnValueChange
	// then stores changes.
	Value func() string
	// DefaultValue is the initially open item when Value is nil.
	DefaultValue string
	// OnValueChange runs before each open item change; Details.Cancel keeps
	// the current item.
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports each applied change; it cannot cancel it.
	OnValueCommit func(value string, details *primitive.Details)
	// OnOpenChangeComplete runs once the Viewport or inline Content has
	// finished its enter or exit transition.
	OnOpenChangeComplete func(open bool)
	// Controller, when set, reads and sets the open item from outside.
	Controller *primitive.StateController[string]
	// Orientation picks the arrow-key axis and sidebar layout direction;
	// Horizontal by default, Vertical for a sidebar navigation menu.
	Orientation primitive.Orientation
	// Delay is how long the pointer rests on a Trigger before opening;
	// DefaultDelay when zero, immediate when negative.
	Delay time.Duration
	// CloseDelay is how long after the pointer leaves Trigger and
	// Content/Viewport before closing; DefaultCloseDelay when zero,
	// immediate when negative.
	CloseDelay time.Duration
	// ClickOnly disables hover opening and closing so panels only open and
	// close on presses, keyboard or imperative calls.
	ClickOnly bool
	// NoCloseOnEscape and NoCloseOnOutsidePress opt out of those dismissals.
	NoCloseOnEscape       bool
	NoCloseOnOutsidePress bool
	// FocusableWhenDisabled keeps disabled triggers and links focusable.
	FocusableWhenDisabled bool
}

// Render implements core.Node.
func (n Root) Render(cx *core.Scope) core.Node {
	v := n.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "navigationmenu",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleNavigation,
		Disabled:  v.Disabled,

		FocusableWhenDisabled: n.FocusableWhenDisabled,
	})

	delay := n.Delay
	switch {
	case delay == 0:
		delay = DefaultDelay
	case delay < 0:
		delay = 0
	}
	closeDelay := n.CloseDelay
	switch {
	case closeDelay == 0:
		closeDelay = DefaultCloseDelay
	case closeDelay < 0:
		closeDelay = 0
	}

	var r *rootCtx
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    n.Value,
		Default:  n.DefaultValue,
		Disabled: comp.Disabled,
		OnChange: n.OnValueChange,
		OnCommit: func(next string, d *primitive.Details) {
			if next == "" || d.Reason != behavior.ReasonHover {
				r.hoverOpen = false
			}
			if n.OnValueCommit != nil {
				n.OnValueCommit(next, d)
			}
		},
	})
	n.Controller.Attach(cx, state)

	r = &rootCtx{
		cx:                   cx,
		comp:                 comp,
		state:                state,
		items:                primitive.NewItemSet(cx),
		orientation:          n.Orientation,
		delay:                delay,
		closeDelay:           closeDelay,
		clickOnly:            n.ClickOnly,
		onOpenChangeComplete: n.OnOpenChangeComplete,
		triggerRefs:          map[string]*core.Ref{},
		topChanged:           core.NewSignal(cx, 0),
		hasViewport:          core.NewSignal(cx, false),
		contents:             core.NewSignalFunc[[]*contentEntry](cx, nil, slices.Equal),
		prev:                 core.NewSignal(cx, ""),
	}
	r.viewport = &ViewportState{
		r:        r,
		presence: behavior.NewPresence(cx, behavior.PresenceOptions{Present: func() bool { return state.Get() != "" }, OnComplete: n.OnOpenChangeComplete}),
		size:     core.NewSignal(cx, core.Size{}),
	}

	// Track previous open value for directional transitions.
	lastVal := core.Untracked(cx, state.Get)
	cx.Effect(func() {
		now := state.Get()
		if now != lastVal {
			prev := lastVal
			lastVal = now
			cx.Untrack(func() { r.prev.Set(prev) })
		}
	})

	popup := behavior.NewPopup(cx, behavior.PopupOptions{
		Open: func() bool { return state.Get() != "" },
		OnOpenChange: func(open bool, reason behavior.Reason) {
			if !open {
				r.cancelTimers()
				r.state.Set("", reason)
			}
		},
	})
	r.dismiss = behavior.NewDismiss(cx, behavior.DismissOptions{
		Popup:           popup,
		NoCloseOnEscape: n.NoCloseOnEscape,
		Allow: func(reason behavior.Reason) bool {
			if reason == behavior.ReasonOutsidePress {
				return !n.NoCloseOnOutsidePress
			}
			return true
		},
		ReturnFocus: func() *core.Ref {
			cur := r.state.Peek()
			if cur == "" {
				cur = r.prev.GetUntracked()
			}
			return r.triggerRefs[cur]
		},
	})

	r.ind = primitive.NewIndicator(cx, primitive.IndicatorOptions{
		Selected: func() *core.Ref {
			if cur := state.Get(); cur != "" {
				if ref := r.triggerRefs[cur]; ref != nil {
					return ref
				}
			}
			r.topChanged.Get()
			for _, e := range r.topItems {
				if e.current != nil && e.current() {
					return e.ref
				}
			}
			return nil
		},
	})

	cx.Cleanup(r.cancelTimers)

	primitive.Expose(comp, "value", state)
	comp.SetItems(r.items.Items)
	comp.SetState(func() map[string]any {
		return map[string]any{
			"open":        state.Get() != "",
			"orientation": n.Orientation.String(),
		}
	})
	comp.Action("setValue", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		return r.agentSet(want)
	})
	comp.Action("open", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "open")
		if err != nil {
			return nil, err
		}
		if want == "" {
			return nil, fmt.Errorf("open requires a non-empty item value or label")
		}
		return r.agentSet(want)
	})
	comp.Action("close", func([]any) (any, error) {
		r.cancelTimers()
		if !r.state.Set("", behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return "", nil
	})
	comp.OnReveal(func(target string) bool {
		for _, val := range r.items.Values() {
			if comp.Contains(val, target) {
				r.cancelTimers()
				return r.state.Set(val, behavior.ReasonImperative)
			}
		}
		return false
	})
	agent.ProvideSection(cx, core.Untracked(cx, comp.Label))

	rootKey.Provide(cx, r)
	return comp.Root(v)
}

func (r *rootCtx) agentSet(want string) (any, error) {
	r.cancelTimers()
	if want == "" {
		if !r.state.Set("", behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return "", nil
	}
	items := r.items.Items()
	for _, exact := range []bool{true, false} {
		for _, it := range items {
			match := it.Value == want
			if !exact {
				match = strings.EqualFold(it.Value, strings.TrimSpace(want)) ||
					strings.EqualFold(strings.TrimSpace(it.Label), strings.TrimSpace(want))
			}
			if !match {
				continue
			}
			if it.Disabled {
				return nil, fmt.Errorf("navigation item %q is disabled", it.Label)
			}
			if !r.state.Set(it.Value, behavior.ReasonImperative) {
				return nil, primitive.ErrCanceled
			}
			return it.Value, nil
		}
	}
	return nil, fmt.Errorf("unknown navigation item %q", want)
}

func (r *rootCtx) cancelOpen() {
	if r.stopOpen != nil {
		stop := r.stopOpen
		r.stopOpen = nil
		stop()
	}
}

func (r *rootCtx) cancelClose() {
	if r.stopClose != nil {
		stop := r.stopClose
		r.stopClose = nil
		stop()
	}
}

func (r *rootCtx) cancelTimers() {
	r.cancelOpen()
	r.cancelClose()
}

func (r *rootCtx) enterTrigger(value string) {
	r.cancelClose()
	r.cancelOpen()
	if cur := r.state.Peek(); cur == value {
		return
	} else if cur != "" {
		// Another panel is already open: switch immediately.
		r.hoverOpen = true
		r.state.Set(value, behavior.ReasonHover)
		return
	}
	open := func() {
		r.stopOpen = nil
		r.hoverOpen = true
		r.state.Set(value, behavior.ReasonHover)
	}
	if r.delay <= 0 {
		open()
		return
	}
	r.cx.Run(func() { r.stopOpen = r.cx.AfterFunc(r.delay, open) })
}

func (r *rootCtx) leaveTrigger(value string) {
	r.cancelOpen()
	if !r.hoverOpen || r.state.Peek() != value {
		return
	}
	r.scheduleClose()
}

func (r *rootCtx) enterContent() {
	r.cancelClose()
}

func (r *rootCtx) leaveContent() {
	if !r.hoverOpen || r.state.Peek() == "" {
		return
	}
	r.scheduleClose()
}

func (r *rootCtx) scheduleClose() {
	r.cancelClose()
	closeNow := func() {
		r.stopClose = nil
		if r.hoverOpen {
			r.state.Set("", behavior.ReasonHover)
		}
	}
	if r.closeDelay <= 0 {
		closeNow()
		return
	}
	r.cx.Run(func() { r.stopClose = r.cx.AfterFunc(r.closeDelay, closeNow) })
}

func (r *rootCtx) registerTop(cx *core.Scope, e *topEntry) {
	r.topItems = append(r.topItems, e)
	cx.Untrack(func() { r.topChanged.Update(func(n int) int { return n + 1 }) })
	cx.Cleanup(func() {
		r.topItems = slices.DeleteFunc(r.topItems, func(x *topEntry) bool { return x == e })
		if !r.cx.Disposed() {
			cx.Untrack(func() { r.topChanged.Update(func(n int) int { return n + 1 }) })
		}
	})
}

func (r *rootCtx) sortedTop() []*topEntry {
	out := slices.Clone(r.topItems)
	slices.SortStableFunc(out, func(a, b *topEntry) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	return out
}

func (r *rootCtx) handleTopKey(cx *core.Scope, ref *core.Ref, ev core.KeyEvent) bool {
	if ev.Modifiers != (core.Modifiers{}) {
		return false
	}
	var step int
	switch r.orientation {
	case primitive.Vertical:
		switch ev.Key {
		case "down":
			step = 1
		case "up":
			step = -1
		case "home":
			step = -2
		case "end":
			step = 2
		default:
			return false
		}
	default:
		rtl := core.Untracked(cx, cx.Env().RTL)
		switch ev.Key {
		case "right":
			if rtl {
				step = -1
			} else {
				step = 1
			}
		case "left":
			if rtl {
				step = 1
			} else {
				step = -1
			}
		case "home":
			step = -2
		case "end":
			step = 2
		default:
			return false
		}
	}
	var reachable []*topEntry
	for _, e := range r.sortedTop() {
		if r.comp.FocusableWhenDisabled() || e.disabled == nil || !core.Untracked(cx, e.disabled) {
			reachable = append(reachable, e)
		}
	}
	if len(reachable) == 0 {
		return false
	}
	idx := slices.IndexFunc(reachable, func(e *topEntry) bool { return e.ref == ref })
	if idx < 0 {
		return false
	}
	var next int
	switch step {
	case -2:
		next = 0
	case 2:
		next = len(reachable) - 1
	default:
		next = (idx + step + len(reachable)) % len(reachable)
	}
	if next == idx {
		return false
	}
	reachable[next].ref.Focus()
	return true
}

func (r *rootCtx) triggerRef(value string, own *core.Ref) *core.Ref {
	if own != nil {
		r.triggerRefs[value] = own
		return own
	}
	if ref, ok := r.triggerRefs[value]; ok {
		return ref
	}
	ref := new(core.Ref)
	r.triggerRefs[value] = ref
	return ref
}

func (r *rootCtx) registerContent(cx *core.Scope, entry *contentEntry) {
	cx.Untrack(func() {
		r.contents.Update(func(list []*contentEntry) []*contentEntry {
			return append(slices.Clone(list), entry)
		})
	})
	cx.Cleanup(func() {
		if !r.cx.Disposed() {
			cx.Untrack(func() {
				r.contents.Update(func(list []*contentEntry) []*contentEntry {
					return slices.DeleteFunc(slices.Clone(list), func(e *contentEntry) bool { return e == entry })
				})
			})
		}
	})
}

// List holds the top-level navigation Items and optional Indicator. Its View
// defaults to RoleGroup named after the Root.
type List struct {
	View core.View
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	r := use(cx, "List")
	v := primitive.Part{Role: core.RoleGroup, LabelFunc: r.comp.Label, Ref: new(core.Ref)}.Bind(l.View)
	r.ind.SetContainer(v.Ref)
	return r.ind.BindContainer(v)
}

// Item groups one navigation entry: either a top-level Link, or a Trigger
// paired with a Content panel. Value identifies the item to Root.Value and
// agents (generated when empty).
type Item struct {
	View  core.View
	Value string
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := use(cx, "Item")
	val := it.Value
	if val == "" {
		r.seq++
		val = fmt.Sprintf("item-%d", r.seq)
	}
	itemKey.Provide(cx, &itemCtx{value: val})
	return it.View
}

// Trigger is the disclosure button that opens and closes its Item's Content.
// Its View defaults to RoleButton, Expanded while its Item is open, and is a
// Tab stop of its own.
type Trigger struct {
	View core.View
	// ClickOnly disables hover opening for this trigger even when Root.ClickOnly
	// is false.
	ClickOnly bool
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx, "Trigger")
	it := useItem(cx, "Trigger")
	open := func() bool { return r.state.Get() == it.value }
	disabled := primitive.Any(r.comp.Disabled, t.View.Disabled)
	ref := r.triggerRef(it.value, t.View.Ref)

	v := primitive.Part{
		Scope:         cx,
		Ref:           ref,
		Role:          core.RoleButton,
		Expanded:      open,
		ShowsExpanded: true,
		Disabled:      r.comp.Disabled,
		OnPress: func(core.PressEvent) {
			r.cancelTimers()
			if r.hoverOpen && r.state.Peek() == it.value {
				// Pressing a hover-opened trigger keeps it open.
				r.hoverOpen = false
				return
			}
			if r.state.Peek() == it.value {
				r.state.Set("", behavior.ReasonTriggerPress)
			} else {
				r.state.Set(it.value, behavior.ReasonTriggerPress)
			}
		},
		OnKeyDown: func(ev core.KeyEvent) bool {
			return r.handleTopKey(cx, ref, ev)
		},
		PartStates: func() core.PartStates {
			if open() {
				return core.PartStates{Data: []string{"open"}}
			}
			return core.PartStates{Data: []string{"closed"}}
		},
		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}.Bind(t.View)

	if !r.clickOnly && !t.ClickOnly {
		v.OnMouseEnter = primitive.Chain(func(core.MouseEvent) {
			if disabled != nil && core.Untracked(cx, disabled) {
				return
			}
			r.enterTrigger(it.value)
		}, v.OnMouseEnter)
		v.OnMouseLeave = primitive.Chain(func(core.MouseEvent) {
			r.leaveTrigger(it.value)
		}, v.OnMouseLeave)
	}

	r.items.Add(cx, ref, it.value, primitive.LabelOf(t.View, it.value), disabled)
	r.registerTop(cx, &topEntry{ref: ref, disabled: disabled})
	v = r.ind.BindItem(v)
	return r.dismiss.BindTrigger(v)
}

// Content is the disclosure panel of its Item. When a Viewport is rendered in
// the same Root, Content renders inside the shared Viewport; otherwise it
// renders inline inside its Item as a behavior.Panel (ideal for a vertical
// sidebar). Closed Content stays mounted but hidden so agents can reach Links
// inside it through Reveals.
type Content struct {
	View core.View
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx, "Content")
	it := useItem(cx, "Content")
	entry := &contentEntry{
		value: it.value,
		view:  c.View,
		ref:   primitive.RefOr(c.View.Ref),
	}
	r.registerContent(cx, entry)

	return core.Show{
		When: func() bool { return !r.hasViewport.Get() },
		Then: func(cx *core.Scope) core.Node {
			return r.renderInlineContent(cx, entry)
		},
	}
}

func (r *rootCtx) renderInlineContent(cx *core.Scope, entry *contentEntry) core.Node {
	active := func() bool { return r.state.Get() == entry.value }
	panel := behavior.NewPanel(cx, behavior.PanelOptions{
		Open:                 active,
		Trigger:              func() *core.Ref { return r.triggerRefs[entry.value] },
		OnOpenChangeComplete: r.onOpenChangeComplete,
	})
	v := entry.view
	v.Ref = entry.ref
	v = primitive.Part{
		Role:       core.RoleGroup,
		LabelledBy: []*core.Ref{r.triggerRef(entry.value, nil)},
		PartStates: func() core.PartStates {
			data := r.ind.Direction().Data()
			if active() {
				data = append(data, "open")
			} else {
				data = append(data, "closed")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
	if !r.clickOnly {
		v.OnMouseEnter = primitive.Chain(func(core.MouseEvent) { r.enterContent() }, v.OnMouseEnter)
		v.OnMouseLeave = primitive.Chain(func(core.MouseEvent) { r.leaveContent() }, v.OnMouseLeave)
	}
	v = panel.Bind(cx, v)
	v = r.dismiss.BindPanel(cx, v)
	r.comp.Region(cx, entry.value, active)
	contentKey.Provide(cx, true)
	return v
}

// Viewport is the shared container rendering the Root's Content panels with
// directional motion ("activation-direction", "starting-style" and
// "ending-style") and size signals accessible via ViewportOf.
type Viewport struct {
	View core.View
}

// Render implements core.Node.
func (vp Viewport) Render(cx *core.Scope) core.Node {
	r := use(cx, "Viewport")
	cx.Untrack(func() { r.hasViewport.Set(true) })
	cx.Cleanup(func() {
		if !r.cx.Disposed() {
			cx.Untrack(func() { r.hasViewport.Set(false) })
		}
	})

	vs := r.viewport
	vpKey.Provide(cx, vs)

	v := vp.View
	v.Ref = primitive.RefOr(v.Ref)
	v = primitive.Part{
		Role: core.RoleGroup,
		PartStates: func() core.PartStates {
			data := r.ind.Direction().Data()
			if vs.Open() {
				data = append(data, "open")
			} else {
				data = append(data, "closed")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)

	prevHidden := v.AccessibilityElementsHidden
	v.AccessibilityElementsHidden = func() bool {
		return !vs.Open() || (prevHidden != nil && prevHidden())
	}
	prevStyle, baseStyle := v.StyleFunc, v.Style
	v.StyleFunc = func() core.Style {
		s := baseStyle
		if prevStyle != nil {
			s = s.Merge(prevStyle())
		}
		if !vs.Mounted() {
			s.Display = core.DisplayNone
		}
		return s
	}
	if !r.clickOnly {
		v.OnMouseEnter = primitive.Chain(func(core.MouseEvent) { r.enterContent() }, v.OnMouseEnter)
		v.OnMouseLeave = primitive.Chain(func(core.MouseEvent) { r.leaveContent() }, v.OnMouseLeave)
	}
	v = vs.presence.Bind(cx, v)
	v = r.dismiss.BindPanel(cx, v)

	panels := core.Each(r.contents.Get, func(e *contentEntry) string { return e.value },
		func(cx *core.Scope, item func() *contentEntry, _ func() int) core.Node {
			return r.renderViewportContent(cx, core.Untracked(cx, item))
		})
	v.Children = append(slices.Clone(v.Children), panels)
	return v
}

func (r *rootCtx) renderViewportContent(cx *core.Scope, entry *contentEntry) core.Node {
	active := func() bool { return r.state.Get() == entry.value }
	v := entry.view
	v.Ref = entry.ref
	v = primitive.Part{
		Role:       core.RoleGroup,
		LabelledBy: []*core.Ref{r.triggerRef(entry.value, nil)},
		PartStates: func() core.PartStates {
			data := r.ind.Direction().Data()
			if active() {
				data = append(data, "open")
			} else {
				data = append(data, "closed")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
	prevHidden := v.AccessibilityElementsHidden
	v.AccessibilityElementsHidden = func() bool {
		return !active() || (prevHidden != nil && prevHidden())
	}
	prevStyle, baseStyle := v.StyleFunc, v.Style
	v.StyleFunc = func() core.Style {
		s := baseStyle
		if prevStyle != nil {
			s = s.Merge(prevStyle())
		}
		if !active() {
			s.Display = core.DisplayNone
		}
		return s
	}
	v.OnLayout = primitive.Chain(func(b core.Bounds) {
		if core.Untracked(cx, active) {
			r.viewport.size.Set(b.Size)
		}
	}, v.OnLayout)
	r.comp.Region(cx, entry.value, active)
	contentKey.Provide(cx, true)
	return v
}

// Link is a navigation link, either a top-level Item or inside a Content
// panel. Its View defaults to RoleLink; View.Label names it for agents.
type Link struct {
	View core.View
	// URL is opened with core.Scope.OpenURL when pressed, after View.OnPress;
	// empty opens nothing.
	URL string
	// Current reports whether this link represents the current page; when
	// true, the link is Selected and shows the "current" data state.
	Current func() bool
	// CloseOnSelect closes the open Content panel when this link is pressed.
	CloseOnSelect bool
}

// Render implements core.Node.
func (l Link) Render(cx *core.Scope) core.Node {
	r := use(cx, "Link")
	inContent := contentKey.Use(cx)
	disabled := primitive.Any(r.comp.Disabled, l.View.Disabled)
	current := l.Current
	if current == nil {
		current = func() bool { return false }
	}
	ref := primitive.RefOr(l.View.Ref)

	activate := func(ev core.PressEvent) {
		if l.URL != "" {
			cx.OpenURL(l.URL, nil)
		}
		if l.CloseOnSelect && r.state.Peek() != "" {
			r.cancelTimers()
			r.state.Set("", behavior.ReasonItemPress)
		}
	}

	part := primitive.Part{
		Scope:    cx,
		Ref:      ref,
		Role:     core.RoleLink,
		Selected: current,
		Disabled: r.comp.Disabled,
		OnPress:  activate,
		PartStates: func() core.PartStates {
			if current() {
				return core.PartStates{Data: []string{"current"}}
			}
			return core.PartStates{}
		},
		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
	}
	if !inContent {
		part.OnKeyDown = func(ev core.KeyEvent) bool {
			return r.handleTopKey(cx, ref, ev)
		}
	}
	v := part.Bind(l.View)
	if !inContent {
		r.registerTop(cx, &topEntry{ref: ref, disabled: disabled, current: current})
		v = r.ind.BindItem(v)
	}

	c := primitive.New(cx, primitive.Spec{
		Kind:      "link",
		LabelFunc: primitive.LabelOf(l.View, ""),
		Ref:       ref,
		Disabled:  disabled,
	})
	c.SetState(func() map[string]any {
		return map[string]any{"current": current()}
	})
	c.Action("press", func([]any) (any, error) {
		if v.OnPress != nil {
			v.OnPress(core.PressEvent{})
		}
		return true, nil
	})

	linkKey.Provide(cx, &linkCtx{current: current, disabled: disabled})
	return v
}

// LinkIcon is a decorative icon inside a Link, styled by the link's current
// (Selected) and disabled states and skipped by assistive technology. Mirror
// flips it horizontally in right-to-left layouts with the "mirror" data state.
type LinkIcon struct {
	View   core.View
	Mirror bool
}

// Render implements core.Node.
func (i LinkIcon) Render(cx *core.Scope) core.Node {
	l := linkKey.Use(cx)
	if l == nil {
		panic("navigationmenu.LinkIcon must be rendered inside navigationmenu.Link")
	}
	v := i.View
	if i.Mirror {
		v = primitive.Mirror(cx, v)
	}
	return primitive.Part{
		NoFocus: true,
		Hidden:  func() bool { return true },
		PartStates: func() core.PartStates {
			return core.PartStates{
				Selected: l.current(),
				Disabled: l.disabled != nil && l.disabled(),
			}
		},
	}.Bind(v)
}

// Indicator follows the active Trigger (or Current top-level Link): render it
// inside the List, which positions it. It takes the active item's rectangle in
// the List (Left, Top, Width and Height), hidden while none is active, shows
// "activation-direction" and "hovering" data states, and provides primitive.IndicatorOf
// to views inside it.
type Indicator struct {
	View core.View
	// FollowHover moves the indicator to the hovered top-level item, returning
	// to the active one as the pointer leaves.
	FollowHover bool
}

// Render implements core.Node.
func (i Indicator) Render(cx *core.Scope) core.Node {
	r := use(cx, "Indicator")
	r.ind.Provide(cx)
	return r.ind.Bind(i.View, i.FollowHover)
}
