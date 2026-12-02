// Package toast is a headless notification region: a Toaster shows the
// toasts an app adds through a Manager, each closing on its own after its
// duration. The timers pause while the pointer is on the region or focus is
// inside it, keep the time left, and stop as the Toaster unmounts. Only the
// newest Limit toasts show; older ones wait, their time held, until room
// frees. A keyboard shortcut, F6 by default, moves focus to the newest toast.
// Swiping a toast toward the region's Side or the edge it is aligned to
// dismisses it, through behavior.Swipe; its timer holds while the swipe
// lasts. The timers also hold while the window is inactive and while a
// toast's action, or a Close part's OnAction, runs.
//
// A message's Type (success, info, warning, error, loading) shows as a data
// state; loading toasts stay until updated, as Manager.Promise does once its
// work ends. High Priority toasts, errors unless they say, are read out at
// once and take a shown place ahead of low ones. The toasts gather at the
// bottom end corner unless the Toaster's Side and Align say, and StateOf
// gives the parts inside a toast its Index, Offset and Height and the
// stack's FrontHeight, StackHeight and Expanded state (expanded while the
// pointer or the focus is in the region, or always with Expanded) to lay
// out a stack.
//
//	toasts := toast.NewManager(cx)
//	...
//	toast.Toaster{Manager: toasts, Label: "Notifications", Toast: func(cx *core.Scope, msg func() toast.Message) core.Node {
//		return toast.Toast{View: core.View{Class: "rounded p-3 bg-zinc-800", Children: []core.Node{
//			toast.Title{}, toast.Description{}, toast.Action{}, toast.Close{View: core.View{Children: ...}},
//		}}}
//	}}
//	...
//	toasts.Add(toast.Message{Title: "Saved", Action: &toast.MessageAction{Label: "Undo", OnPress: undo}})
//
// Every Toast renders base/toast's Toast, and the Action, Close and Cancel
// buttons base.Button. The swipe stays nsgo-ui's behavior.Swipe, whose
// movement the toast-swipe-movement variables read (base keeps it in
// animated values on the platform's side), and so do the Toaster and the
// Manager, whose timers hold per toast and by reason. Every part shows its slot ("toaster",
// "toast", "toast-title", "toast-description", "toast-action",
// "toast-close", "toast-cancel"); a Toast shows "swiping" while it is
// swiped. Inside a Toast, primitive.Var reads the "toast-index",
// "toast-offset-y" and "toast-height" variables, its Index, Offset and
// Height, and "toast-swipe-movement-x" and "-y", how far the swipe in
// progress has moved it.
//
// Agents see a "toaster" component named by Label, whose items are the
// toasts and whose "dismiss", "act" and "clear" actions take a toast's ID or
// title, and a "toast" component for each shown toast, named by its title,
// with "description", "type" and "action" states and "dismiss", "act" and
// "cancel" actions.
package toast

import (
	"fmt"
	"maps"
	"slices"
	"time"

	basetoast "github.com/nsgo-dev/nsgo/base/toast"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/overlay"
	"github.com/oneo-me/nsgo-ui/primitive"
)

const (
	defaultLabel    = "Notifications"
	defaultLimit    = 3
	defaultDuration = 5 * time.Second
	defaultShortcut = "f6"
)

// Toaster is the region the toasts show in, laid in an overlay above the
// app and its modals, at the bottom end corner unless LayerStyle says else.
type Toaster struct {
	Manager *Manager
	// Label names the region for agents and screen readers;
	// "Notifications" when empty.
	Label string
	// Limit is how many toasts show at once; 3 when 0 or less.
	Limit int
	// Duration is how long a toast shows unless its Message says; 5s when
	// 0, and until dismissed when negative.
	Duration time.Duration
	// Shortcut moves focus to the newest toast; "f6" when empty, and none
	// with NoShortcut.
	Shortcut   string
	NoShortcut bool
	// SwipeDirections are the directions a toast is swiped away in; toward
	// the end edge, Right or Left in RTL, when zero, and none with NoSwipe.
	SwipeDirections behavior.SwipeDirection
	NoSwipe         bool
	// Side is the window edge the toasts gather at: the bottom when
	// behavior.SideDefault, or behavior.SideTop, where the newest shows on
	// top.
	Side behavior.Side
	// Align places the toasts along that edge: core.AlignEnd when zero,
	// or core.AlignStart or core.AlignCenter; start and end follow the
	// text direction.
	Align core.Align
	// Expanded keeps the stack expanded; otherwise it expands while the
	// pointer is on the region or the focus is in it.
	Expanded bool
	// Gap is the space between two toasts that a toast's Offset and the
	// stack's StackHeight count.
	Gap core.Points
	// View is the region's own view, around the toasts; it shows the
	// "expanded" data state while the stack is expanded.
	View core.View
	// LayerStyle styles the layer holding the region over its default,
	// which covers the app and lays the region at Side and Align.
	LayerStyle core.Style
	// Toast renders one toast from its message; a Toast of its Title,
	// Description and Action when nil.
	Toast func(cx *core.Scope, msg func() Message) core.Node
}

type region struct {
	cx *core.Scope
	m  *Manager
	// actions are the shown toasts' actions, by toast ID.
	actions map[string]*primitive.Action
	timers  *timers
	refs    map[string]*core.Ref
	swipe   behavior.SwipeDirection
	noSwipe bool
	side    behavior.Side
	align   core.Align
	gap     core.Points
	shown   *core.Memo[[]entry]
	// heights are the shown toasts' heights, by toast ID.
	heights  *core.Signal[map[string]core.Points]
	hovered  *core.Signal[bool]
	focused  *core.Signal[bool]
	expanded bool
}

// Stack is the state of a Toaster's shown toasts, tracked inside reactive
// computations.
type Stack interface {
	// Count is how many toasts show.
	Count() int
	// Expanded reports whether the stack is expanded: always with the
	// Toaster's Expanded, else while the pointer is on the region or the
	// focus is in it.
	Expanded() bool
	// FrontHeight is the height of the newest shown toast.
	FrontHeight() core.Points
	// StackHeight is the height of every shown toast, with a Gap between
	// each two.
	StackHeight() core.Points
}

// State is the state of one toast, tracked inside reactive computations.
type State interface {
	Stack
	// Message is the toast's message.
	Message() Message
	// Index is the toast's place in the stack: 0 for the newest shown.
	Index() int
	// Front reports whether it is the newest shown toast.
	Front() bool
	// Height is its laid-out height.
	Height() core.Points
	// Offset is the height of the toasts in front of it, newer ones, with
	// a Gap after each.
	Offset() core.Points
}

var stackKey = core.NewKey[*region]("nsgo-ui/toast.Toaster", nil)

// StackOf returns the stack of the Toaster cx renders in, for the region's
// own children to size it. Call it inside the Toaster.
func StackOf(cx *core.Scope) Stack {
	r := stackKey.Use(cx)
	if r == nil {
		panic("toast.StackOf called outside a Toaster")
	}
	return r
}

// StateOf returns the state of the toast cx renders in, which its parts'
// views read to lay out a stack. Call it inside a toast.
func StateOf(cx *core.Scope) State { return use(cx) }

func (r *region) Count() int { return len(r.shown.Get()) }

func (r *region) Expanded() bool { return r.expanded || r.hovered.Get() || r.focused.Get() }

func (r *region) FrontHeight() core.Points {
	s := r.shown.Get()
	if len(s) == 0 {
		return 0
	}
	return r.heights.Get()[s[len(s)-1].msg.ID]
}

func (r *region) StackHeight() core.Points {
	s := r.shown.Get()
	h := r.heights.Get()
	var sum core.Points
	for i, e := range s {
		if i > 0 {
			sum += r.gap
		}
		sum += h[e.msg.ID]
	}
	return sum
}

// pick returns the toasts to show out of entries, oldest first: the newest
// limit of them, high priority ones first.
func pick(entries []entry, limit int) []entry {
	if len(entries) <= limit {
		return entries
	}
	keep := make([]bool, len(entries))
	n := 0
	for _, want := range []Priority{PriorityHigh, PriorityLow} {
		for i := len(entries) - 1; i >= 0 && n < limit; i-- {
			if !keep[i] && entries[i].msg.priority() == want {
				keep[i] = true
				n++
			}
		}
	}
	out := make([]entry, 0, limit)
	for i, e := range entries {
		if keep[i] {
			out = append(out, e)
		}
	}
	return out
}

type item struct {
	r     *region
	id    string
	msg   func() Message
	ver   func() int
	pos   func() int
	title *core.Ref
}

var itemKey = core.NewKey[*item]("nsgo-ui/toast.item", nil)

func (it *item) Count() int               { return it.r.Count() }
func (it *item) Expanded() bool           { return it.r.Expanded() }
func (it *item) FrontHeight() core.Points { return it.r.FrontHeight() }
func (it *item) StackHeight() core.Points { return it.r.StackHeight() }
func (it *item) Message() Message         { return it.msg() }
func (it *item) Index() int               { return it.r.Count() - 1 - it.pos() }
func (it *item) Front() bool              { return it.Index() == 0 }
func (it *item) Height() core.Points      { return it.r.heights.Get()[it.id] }

func (it *item) Offset() core.Points {
	s := it.r.shown.Get()
	h := it.r.heights.Get()
	var sum core.Points
	for i := it.pos() + 1; i < len(s); i++ {
		sum += h[s[i].msg.ID] + it.r.gap
	}
	return sum
}

func use(cx *core.Scope) *item {
	it := itemKey.Use(cx)
	if it == nil {
		panic("toast: part rendered outside a Toaster's toast")
	}
	return it
}

// Render implements core.Node.
func (t Toaster) Render(cx *core.Scope) core.Node {
	m := t.Manager
	if m == nil {
		panic("toast: Toaster without a Manager")
	}
	label := t.Label
	if label == "" {
		label = defaultLabel
	}
	limit := t.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	duration := t.Duration
	if duration == 0 {
		duration = defaultDuration
	}
	r := &region{cx: cx, m: m, actions: map[string]*primitive.Action{}, timers: newTimers(cx, m, duration), refs: map[string]*core.Ref{},
		swipe: t.SwipeDirections, noSwipe: t.NoSwipe, side: t.Side, align: t.Align, gap: t.Gap, expanded: t.Expanded,
		heights: core.NewSignalFunc(cx, map[string]core.Points{}, func(a, b map[string]core.Points) bool { return false }),
		hovered: core.NewSignal(cx, false), focused: core.NewSignal(cx, false)}
	r.shown = core.NewMemoFunc(cx, func() []entry { return pick(m.entries.Get(), limit) }, func(a, b []entry) bool { return false })
	shown := r.shown.Get
	cx.Effect(func() {
		s := shown()
		cx.Untrack(func() { r.timers.update(s) })
	})
	env := cx.Env()
	cx.Effect(func() {
		inactive := env.Lifecycle() != core.LifecycleActive
		cx.Untrack(func() { r.timers.pause("inactive", inactive) })
	})
	stackKey.Provide(cx, r)

	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "toaster", Slot: primitive.Slot("toaster", ""), Label: label, Ref: v.Ref, Visible: func() bool { return true }})
	comp.SetItems(func() []agent.Item {
		var items []agent.Item
		for _, msg := range m.Messages() {
			items = append(items, agent.Item{Value: msg.ID, Label: msg.Title})
		}
		return items
	})
	comp.SetState(func() map[string]any { return map[string]any{"count": len(m.Messages())} })
	find := func(args []any, name string) (string, error) {
		want, err := primitive.ArgString(args, name)
		if err != nil {
			return "", err
		}
		i := primitive.FindItem(comp.Items(), want)
		if i < 0 {
			return "", errNoToast(want)
		}
		return comp.Items()[i].Value, nil
	}
	comp.Action("dismiss", func(args []any) (any, error) {
		id, err := find(args, "dismiss")
		if err != nil {
			return nil, err
		}
		return m.dismiss(id, behavior.ReasonImperative), nil
	})
	comp.Action("act", func(args []any) (any, error) {
		id, err := find(args, "act")
		if err != nil {
			return nil, err
		}
		return r.act(id)
	})
	comp.Action("clear", func([]any) (any, error) { m.Clear(); return nil, nil })

	behavior.NewPersistentLayer(cx, v.Ref)
	if !t.NoShortcut {
		key := t.Shortcut
		if key == "" {
			key = defaultShortcut
		}
		cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, OverModals: true}, func() {
			if s := core.Untracked(cx, shown); len(s) > 0 {
				if ref := r.refs[s[len(s)-1].msg.ID]; ref != nil {
					ref.Focus()
				}
			}
		})
	}

	render := t.Toast
	if render == nil {
		render = func(*core.Scope, func() Message) core.Node {
			return Toast{View: core.View{Children: []core.Node{Title{}, Description{}, Action{}, Cancel{}}}}
		}
	}
	if t.Side == behavior.SideTop && v.Style.Direction == 0 {
		// The newest toast, the region's last child, shows on top.
		v.Style.Direction = core.ColumnReverse
	}
	v = primitive.Part{
		Slot:   primitive.Slot("toaster", ""),
		Role:   core.RoleRegion,
		Label:  label,
		Hidden: func() bool { return len(shown()) == 0 },
		PartStates: func() core.PartStates {
			if r.Expanded() {
				return core.PartStates{Data: []string{primitive.DataExpanded}}
			}
			return core.PartStates{}
		},
	}.Bind(v)
	v.OnMouseEnter = primitive.Chain(v.OnMouseEnter, func(core.MouseEvent) { r.timers.pause("hover", true); r.hovered.Set(true) })
	v.OnMouseLeave = primitive.Chain(v.OnMouseLeave, func(core.MouseEvent) { r.timers.pause("hover", false); r.hovered.Set(false) })
	v.OnFocusIn = primitive.Chain0(v.OnFocusIn, func() { r.timers.pause("focus", true); r.focused.Set(true) })
	v.OnFocusOut = primitive.Chain0(v.OnFocusOut, func() { r.timers.pause("focus", false); r.focused.Set(false) })
	v.Children = append(slices.Clone(v.Children), core.Each(shown, func(e entry) string { return e.msg.ID },
		func(cx *core.Scope, e func() entry, pos func() int) core.Node {
			id := core.Untracked(cx, e).msg.ID
			it := &item{r: r, id: id, msg: func() Message { return e().msg }, ver: func() int { return e().version }, pos: pos, title: new(core.Ref)}
			r.actions[id] = r.newAction(cx, id)
			cx.Cleanup(func() {
				delete(r.actions, id)
				r.timers.pause(hold(id), false)
				r.timers.pause(holdClose(id), false)
				if _, ok := r.heights.GetUntracked()[id]; ok {
					h := maps.Clone(r.heights.GetUntracked())
					delete(h, id)
					r.heights.Set(h)
				}
			})
			itemKey.Provide(cx, it)
			return render(cx, it.msg)
		}))
	return core.Overlay{
		Style:         layerStyle(t.Side, t.Align).Merge(t.LayerStyle),
		PointerEvents: core.PointerEventsBoxNone,
		Topmost:       true,
		Children:      []core.Node{v},
	}
}

// layerStyle lays the region at side and align of the layer covering the
// app.
func layerStyle(side behavior.Side, align core.Align) core.Style {
	if align == 0 {
		align = core.AlignEnd
	}
	justify := core.JustifyEnd
	if side == behavior.SideTop {
		justify = core.JustifyStart
	}
	return overlay.Cover.Merge(core.Style{Direction: core.Column, JustifyContent: justify, AlignItems: align})
}

type errNoToast string

func (e errNoToast) Error() string { return "no toast " + string(e) }

// newAction is the Action of toast id's message action, owned by cx; it
// runs the OnAction of the message the toast has as it is pressed.
func (r *region) newAction(cx *core.Scope, id string) *primitive.Action {
	var opts primitive.ActionOptions
	if msg, ok := r.m.Get(id); ok && msg.Action != nil {
		opts.PendingAnnouncement, opts.NoPendingAnnouncement = msg.Action.PendingAnnouncement, msg.Action.NoPendingAnnouncement
	}
	opts.Run = func(d *primitive.Details, done func(error)) {
		msg, ok := r.m.Get(id)
		if !ok || msg.Action == nil || msg.Action.OnAction == nil {
			done(nil)
			return
		}
		msg.Action.OnAction(d, done)
	}
	return primitive.NewAction(cx, opts)
}

// hold is the timers' pause reason while toast id's action runs.
func hold(id string) string { return "action " + id }

// holdClose is the timers' pause reason while toast id's Close part's
// OnAction runs.
func holdClose(id string) string { return "close " + id }

// act presses toast id's action: it runs OnPress, then OnAction, and
// dismisses the toast with ReasonSelect once that succeeds, holding the
// timers while it runs. It returns what an agent action returns.
func (r *region) act(id string) (any, error) {
	msg, ok := r.m.Get(id)
	switch {
	case !ok:
		return nil, errNoToast(id)
	case msg.Action == nil:
		return nil, fmt.Errorf("toast %q has no action", id)
	}
	a := r.actions[id]
	if a == nil {
		// A toast waiting for room has no part to hold its state.
		a = r.newAction(r.cx, id)
	}
	if a.Pending() {
		return nil, fmt.Errorf("toast %q: %w", msg.Title, primitive.ErrPending)
	}
	if msg.Action.OnPress != nil {
		msg.Action.OnPress()
	}
	r.timers.pause(hold(id), true)
	return a.Agent(behavior.ReasonSelect, func(d *primitive.Details, err error) {
		r.timers.pause(hold(id), false)
		if err == nil && !d.Canceled() {
			r.m.dismiss(id, behavior.ReasonSelect)
		}
	})
}

// Toast is one toast, a status read out as it shows, politely unless its
// priority is high, named by its Title and described by its description. It
// takes focus, so the Toaster's shortcut and Tab reach it, and Escape on it
// dismisses it. It shows its Type as the "type-success", "type-info", ...
// data state, "front" while it is the newest shown and "expanded" while the
// stack is, and is busy while it is a TypeLoading toast.
type Toast struct{ View core.View }

// Render implements core.Node.
func (t Toast) Render(cx *core.Scope) core.Node {
	it := use(cx)
	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	id := it.id
	it.r.refs[id] = v.Ref
	cx.Cleanup(func() {
		if it.r.refs[id] == v.Ref {
			delete(it.r.refs, id)
		}
	})
	comp := primitive.New(cx, primitive.Spec{Kind: "toast", Slot: primitive.Slot("toast", ""), LabelFunc: func() string { return it.msg().Title }, Ref: v.Ref})
	comp.SetState(func() map[string]any {
		msg := it.msg()
		st := map[string]any{"description": msg.Description}
		if msg.Type != TypeDefault {
			st["type"] = string(msg.Type)
		}
		if a := msg.Action; a != nil {
			st["action"] = a.Label
			it.r.actions[id].State(st)
		}
		if c := msg.Cancel; c != nil {
			st["cancel"] = c.Label
		}
		return st
	})
	comp.Action("dismiss", func([]any) (any, error) {
		return it.r.m.dismiss(id, behavior.ReasonImperative), nil
	})
	comp.Action("act", func([]any) (any, error) { return it.r.act(id) })
	comp.Action("cancel", func([]any) (any, error) { return it.r.cancel(id) })
	if v.Focusable == nil {
		v.Focusable = func() bool { return true }
	}
	moved := core.NewSignal(cx, core.Point{})
	swiping := func() bool { return false }
	if !it.r.noSwipe {
		sw := it.r.swiper(cx, id, it.msg, moved)
		swiping = sw.Swiping
		v = sw.Bind(v)
	}
	primitive.ProvideVars(cx, primitive.Vars{
		"toast-index":            func() float64 { return float64(it.Index()) },
		"toast-offset-y":         func() float64 { return float64(it.Offset()) },
		"toast-height":           func() float64 { return float64(it.Height()) },
		"toast-swipe-movement-x": func() float64 { return float64(moved.Get().X) },
		"toast-swipe-movement-y": func() float64 { return float64(moved.Get().Y) },
	})
	ownKey := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if ownKey != nil && ownKey(ev) {
			return true
		}
		if ev.Key != "escape" || !core.Untracked(cx, it.msg).dismissible() {
			return false
		}
		return it.r.m.dismiss(id, behavior.ReasonEscapeKey)
	}
	own := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		if h := it.r.heights.GetUntracked(); h[id] != b.Size.Height {
			h = maps.Clone(h)
			h[id] = b.Size.Height
			it.r.heights.Set(h)
		}
		if own != nil {
			own(b)
		}
	}
	v.Busy = primitive.Any(func() bool { return it.msg().Type == TypeLoading }, v.Busy)
	// The live region is set as the toast mounts: a toast raised to high
	// priority later, as a promise's failure, is read out at once on top.
	high := core.Untracked(cx, it.msg).priority() == PriorityHigh
	if high && v.LiveRegion == core.LiveRegionNone {
		v.LiveRegion = core.LiveRegionAssertive
	}
	version := core.Untracked(cx, func() int { return it.ver() })
	cx.Effect(func() {
		msg, ver := it.msg(), it.ver()
		if ver == version || high || msg.priority() != PriorityHigh {
			return
		}
		version = ver
		cx.Untrack(func() { behavior.Announce(cx, spoken(msg), behavior.Assertive) })
	})
	// base's Toast, a polite status reading itself out no more, as nsgo-ui
	// announces by priority, with nsgo-ui's swipe: its movement is what the
	// toast-swipe-movement variables read, which base keeps on the
	// platform's side.
	v = primitive.Adopt(cx, basetoast.Toast{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Polite: true, NoAnnounce: true, SwipeOnRoot: true, SwipeDirection: basetoast.SwipeOff,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}, v)
	return primitive.Part{
		Slot:        primitive.Slot("toast", ""),
		Role:        core.RoleStatus,
		LabelledBy:  []*core.Ref{it.title},
		Description: func() string { return it.msg().Description },
		PartStates: func() core.PartStates {
			var st core.PartStates
			if ty := it.msg().Type; ty != TypeDefault {
				st.Data = append(st.Data, "type-"+string(ty))
			}
			if it.Front() {
				st.Data = append(st.Data, "front")
			}
			if it.Expanded() {
				st.Data = append(st.Data, primitive.DataExpanded)
			}
			if swiping() {
				st.Data = append(st.Data, primitive.DataSwiping)
			}
			return st
		},
	}.Bind(v)
}

// spoken is what a toast raised to high priority says.
func spoken(msg Message) string {
	if msg.Description == "" {
		return msg.Title
	}
	return msg.Title + ", " + msg.Description
}

// swiper dismisses the toast id with behavior.ReasonSwipe as it is swiped
// toward the region's side or the edge it is aligned to, holding the timers
// while the swipe lasts and setting moved to how far it has moved the
// toast; a toast that is not dismissible does not swipe.
func (r *region) swiper(cx *core.Scope, id string, msg func() Message, moved *core.Signal[core.Point]) *behavior.Swipe {
	env := cx.Env()
	toward := behavior.SwipeDown
	if r.side == behavior.SideTop {
		toward = behavior.SwipeUp
	}
	dirs := r.swipe
	if dirs == 0 {
		dirs = toward
		if r.align != core.AlignCenter {
			dirs |= behavior.SwipeLeft | behavior.SwipeRight
		}
	}
	allowed := func(d behavior.SwipeDirection) bool {
		switch {
		case !core.Untracked(cx, msg).dismissible():
			return false
		case r.swipe != 0, d == toward:
			return true
		}
		end := r.align != core.AlignStart
		if core.Untracked(cx, env.RTL) {
			end = !end
		}
		if end {
			return d == behavior.SwipeRight
		}
		return d == behavior.SwipeLeft
	}
	return behavior.NewSwipe(cx, behavior.SwipeOptions{
		Directions:   dirs,
		Disabled:     func() bool { return !msg().dismissible() },
		OnSwipeStart: func(behavior.SwipeEvent) { r.timers.pause("swipe", true) },
		OnSwipeMove:  func(e behavior.SwipeEvent) { moved.Set(movement(e)) },
		OnSwipe: func(e behavior.SwipeEvent) {
			moved.Set(core.Point{})
			if allowed(e.Direction) {
				r.m.dismiss(id, behavior.ReasonSwipe)
			}
			r.timers.pause("swipe", false)
		},
		OnSwipeCancel: func(behavior.SwipeEvent) {
			moved.Set(core.Point{})
			r.timers.pause("swipe", false)
		},
	})
}

// movement returns how far e has moved the toast toward its direction, as
// a point along the axis it swipes on.
func movement(e behavior.SwipeEvent) core.Point {
	switch e.Direction {
	case behavior.SwipeLeft:
		return core.Point{X: -e.Distance}
	case behavior.SwipeRight:
		return core.Point{X: e.Distance}
	case behavior.SwipeUp:
		return core.Point{Y: -e.Distance}
	case behavior.SwipeDown:
		return core.Point{Y: e.Distance}
	}
	return core.Point{}
}

// cancel presses toast id's Cancel: it runs OnCancel and dismisses the toast
// with ReasonCancel. It returns what an agent action returns.
func (r *region) cancel(id string) (any, error) {
	msg, ok := r.m.Get(id)
	switch {
	case !ok:
		return nil, errNoToast(id)
	case msg.Cancel == nil:
		return nil, fmt.Errorf("toast %q has no cancel", msg.Title)
	}
	if msg.Cancel.OnCancel != nil {
		msg.Cancel.OnCancel()
	}
	return r.m.dismiss(id, ReasonCancel), nil
}

func textOf(v core.View, s func() string) core.View {
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{ContentFunc: s}}
	}
	return v
}

// Title shows the toast's title unless its View has children of its own.
type Title struct{ View core.View }

// Render implements core.Node.
func (t Title) Render(cx *core.Scope) core.Node {
	it := use(cx)
	v := textOf(t.View, func() string { return it.msg().Title })
	return primitive.Part{Slot: primitive.Slot("toast", "title"), Ref: it.title, Role: core.RoleHeader}.Bind(v)
}

// Description shows the toast's description unless its View has children of
// its own; it renders nothing for a toast without one.
type Description struct{ View core.View }

// Render implements core.Node.
func (d Description) Render(cx *core.Scope) core.Node {
	it := use(cx)
	return core.Show{
		When: func() bool { return it.msg().Description != "" },
		Then: func(*core.Scope) core.Node {
			v := textOf(d.View, func() string { return it.msg().Description })
			return primitive.Part{Slot: primitive.Slot("toast", "description")}.Bind(v)
		},
	}
}

// Action is the button of the toast's action, showing its label unless its
// View has children of its own: pressing it runs the action and dismisses
// the toast with ReasonSelect, once its OnAction succeeds when it has one.
// It renders nothing for a toast without one.
type Action struct{ View core.View }

// Render implements core.Node.
func (a Action) Render(cx *core.Scope) core.Node {
	it := use(cx)
	label := func() string {
		if a := it.msg().Action; a != nil {
			return a.Label
		}
		return ""
	}
	return core.Show{
		When: func() bool { return it.msg().Action != nil },
		Then: func(*core.Scope) core.Node {
			v := textOf(a.View, label)
			id := core.Untracked(cx, it.msg).ID
			return it.r.actions[id].Bind(primitive.Part{
				Slot:      primitive.Slot("toast", "action"),
				Scope:     cx,
				LabelFunc: label,
				OnPress:   func(core.PressEvent) { _, _ = it.r.act(id) },
			}.Bind(primitive.Button(cx, v)))
		},
	}
}

// Close is a button that dismisses the toast with ReasonClosePress, after its
// own OnPress; it is named "Dismiss" unless its View has a label, and shows
// nothing for a toast that is not dismissible. With OnAction, the toast
// stays, its timer held and the part pending, until the action succeeds.
type Close struct {
	View core.View
	// OnAction, when set, runs as the part is pressed and finishes later:
	// the toast closes once it succeeds, and a failure keeps it, the part
	// in the error state until the next press.
	OnAction primitive.AsyncAction
}

// Render implements core.Node.
func (c Close) Render(cx *core.Scope) core.Node {
	it := use(cx)
	v := c.View
	press := v.OnPress
	v.OnPress = nil
	id := it.id
	var action *primitive.Action
	if c.OnAction != nil {
		action = primitive.NewAction(cx, primitive.ActionOptions{Run: c.OnAction})
	}
	dismiss := func() {
		if action == nil {
			it.r.m.dismiss(id, behavior.ReasonClosePress)
			return
		}
		it.r.timers.pause(holdClose(id), true)
		action.Start(behavior.ReasonClosePress, func(d *primitive.Details, err error) {
			it.r.timers.pause(holdClose(id), false)
			if err == nil && !d.Canceled() {
				it.r.m.dismiss(id, behavior.ReasonClosePress)
			}
		})
	}
	return core.Show{
		When: func() bool { return it.msg().dismissible() },
		Then: func(*core.Scope) core.Node {
			return action.Bind(primitive.Part{
				Slot:  primitive.Slot("toast", "close"),
				Scope: cx,
				Label: "Dismiss",
				OnPress: func(ev core.PressEvent) {
					if press != nil {
						press(ev)
					}
					dismiss()
				},
			}.Bind(primitive.Button(cx, v)))
		},
	}
}

// Cancel is the button of the toast's cancel, showing its label unless its
// View has children of its own: pressing it runs OnCancel and dismisses the
// toast with ReasonCancel. It renders nothing for a toast without one.
type Cancel struct{ View core.View }

// Render implements core.Node.
func (c Cancel) Render(cx *core.Scope) core.Node {
	it := use(cx)
	label := func() string {
		if c := it.msg().Cancel; c != nil {
			return c.Label
		}
		return ""
	}
	return core.Show{
		When: func() bool { return it.msg().Cancel != nil },
		Then: func(*core.Scope) core.Node {
			return primitive.Part{
				Slot:      primitive.Slot("toast", "cancel"),
				Scope:     cx,
				LabelFunc: label,
				OnPress:   func(core.PressEvent) { _, _ = it.r.cancel(it.id) },
			}.Bind(primitive.Button(cx, textOf(c.View, label)))
		},
	}
}
