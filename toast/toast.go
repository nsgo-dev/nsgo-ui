// Package toast is a headless notification region: a Toaster shows the
// toasts an app adds through a Manager, each closing on its own after its
// duration. The timers pause while the pointer is on the region or focus is
// inside it, keep the time left, and stop as the Toaster unmounts. Only the
// newest Limit toasts show; older ones wait, their time held, until room
// frees. A keyboard shortcut, F6 by default, moves focus to the newest toast.
// Swiping a toast toward the region's end edge dismisses it, through
// behavior.Swipe; its timer holds while the swipe lasts.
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
// Agents see a "toaster" component named by Label, whose items are the
// toasts and whose "dismiss", "act" and "clear" actions take a toast's ID or
// title, and a "toast" component for each shown toast, named by its title,
// with "description" and "action" states and "dismiss" and "act" actions.
package toast

import (
	"fmt"
	"time"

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
	// View is the region's own view, around the toasts.
	View core.View
	// LayerStyle styles the layer holding the region over its default,
	// which covers the app and lays the region in its bottom end corner.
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
}

type item struct {
	r     *region
	msg   func() Message
	title *core.Ref
}

var itemKey = core.NewKey[*item]("nsgo-ui/toast.item", nil)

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
	r := &region{cx: cx, m: m, actions: map[string]*primitive.Action{}, timers: newTimers(cx, m, duration), refs: map[string]*core.Ref{}, swipe: t.SwipeDirections, noSwipe: t.NoSwipe}
	shown := func() []entry {
		entries := m.entries.Get()
		return entries[max(0, len(entries)-limit):]
	}
	cx.Effect(func() {
		s := shown()
		cx.Untrack(func() { r.timers.update(s) })
	})

	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "toaster", Label: label, Ref: v.Ref, Visible: func() bool { return true }})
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
			return Toast{View: core.View{Children: []core.Node{Title{}, Description{}, Action{}}}}
		}
	}
	v = primitive.Part{
		Role:   core.RoleRegion,
		Label:  label,
		Hidden: func() bool { return len(shown()) == 0 },
	}.Bind(v)
	v.OnMouseEnter = primitive.Chain(v.OnMouseEnter, func(core.MouseEvent) { r.timers.pause("hover", true) })
	v.OnMouseLeave = primitive.Chain(v.OnMouseLeave, func(core.MouseEvent) { r.timers.pause("hover", false) })
	v.OnFocusIn = primitive.Chain0(v.OnFocusIn, func() { r.timers.pause("focus", true) })
	v.OnFocusOut = primitive.Chain0(v.OnFocusOut, func() { r.timers.pause("focus", false) })
	v.Children = append(v.Children, core.Each(shown, func(e entry) string { return e.msg.ID },
		func(cx *core.Scope, e func() entry, _ func() int) core.Node {
			it := &item{r: r, msg: func() Message { return e().msg }, title: new(core.Ref)}
			id := core.Untracked(cx, e).msg.ID
			r.actions[id] = r.newAction(cx, id)
			cx.Cleanup(func() {
				delete(r.actions, id)
				r.timers.pause(hold(id), false)
			})
			itemKey.Provide(cx, it)
			return render(cx, it.msg)
		}))
	return core.Overlay{
		Style:         layer.Merge(t.LayerStyle),
		PointerEvents: core.PointerEventsBoxNone,
		Topmost:       true,
		Children:      []core.Node{v},
	}
}

var layer = overlay.Cover.Merge(core.Style{Direction: core.Column, JustifyContent: core.JustifyEnd, AlignItems: core.AlignEnd})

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

// Toast is one toast, a polite status read out as it shows, named by its
// Title and described by its description. It takes focus, so the Toaster's
// shortcut and Tab reach it.
type Toast struct{ View core.View }

// Render implements core.Node.
func (t Toast) Render(cx *core.Scope) core.Node {
	it := use(cx)
	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	id := core.Untracked(cx, it.msg).ID
	it.r.refs[id] = v.Ref
	cx.Cleanup(func() {
		if it.r.refs[id] == v.Ref {
			delete(it.r.refs, id)
		}
	})
	comp := primitive.New(cx, primitive.Spec{Kind: "toast", LabelFunc: func() string { return it.msg().Title }, Ref: v.Ref})
	comp.SetState(func() map[string]any {
		st := map[string]any{"description": it.msg().Description}
		if a := it.msg().Action; a != nil {
			st["action"] = a.Label
			it.r.actions[id].State(st)
		}
		return st
	})
	comp.Action("dismiss", func([]any) (any, error) {
		return it.r.m.dismiss(id, behavior.ReasonImperative), nil
	})
	comp.Action("act", func([]any) (any, error) { return it.r.act(id) })
	if v.Focusable == nil {
		v.Focusable = func() bool { return true }
	}
	if !it.r.noSwipe {
		v = it.r.swiper(cx, id).Bind(v)
	}
	return primitive.Part{
		Role:        core.RoleStatus,
		LabelledBy:  []*core.Ref{it.title},
		Description: func() string { return it.msg().Description },
	}.Bind(v)
}

// swiper dismisses the toast id with behavior.ReasonSwipe as it is swiped
// away, holding the timers while the swipe lasts.
func (r *region) swiper(cx *core.Scope, id string) *behavior.Swipe {
	env := cx.Env()
	dirs := r.swipe
	if dirs == 0 {
		dirs = behavior.SwipeLeft | behavior.SwipeRight
	}
	allowed := func(d behavior.SwipeDirection) bool {
		if r.swipe != 0 {
			return true
		}
		if core.Untracked(cx, env.RTL) {
			return d == behavior.SwipeLeft
		}
		return d == behavior.SwipeRight
	}
	return behavior.NewSwipe(cx, behavior.SwipeOptions{
		Directions:   dirs,
		OnSwipeStart: func(behavior.SwipeEvent) { r.timers.pause("swipe", true) },
		OnSwipe: func(e behavior.SwipeEvent) {
			if allowed(e.Direction) {
				r.m.dismiss(id, behavior.ReasonSwipe)
			}
			r.timers.pause("swipe", false)
		},
		OnSwipeCancel: func(behavior.SwipeEvent) { r.timers.pause("swipe", false) },
	})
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
	return primitive.Part{Ref: it.title, Role: core.RoleHeader}.Bind(v)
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
			return textOf(d.View, func() string { return it.msg().Description })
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
				Scope:     cx,
				Role:      core.RoleButton,
				LabelFunc: label,
				OnPress:   func(core.PressEvent) { _, _ = it.r.act(id) },
			}.Bind(v))
		},
	}
}

// Close is a button that dismisses the toast with ReasonClosePress, after its
// own OnPress; it is named "Dismiss" unless its View has a label.
type Close struct{ View core.View }

// Render implements core.Node.
func (c Close) Render(cx *core.Scope) core.Node {
	it := use(cx)
	v := c.View
	press := v.OnPress
	v.OnPress = nil
	return primitive.Part{
		Scope: cx,
		Role:  core.RoleButton,
		Label: "Dismiss",
		OnPress: func(ev core.PressEvent) {
			if press != nil {
				press(ev)
			}
			it.r.m.dismiss(core.Untracked(cx, it.msg).ID, behavior.ReasonClosePress)
		},
	}.Bind(v)
}
