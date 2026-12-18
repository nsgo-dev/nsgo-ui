package menu

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// DefaultSubOpenDelay is how long the pointer rests on a SubTrigger before
// its submenu opens when Sub.OpenDelay is zero.
const DefaultSubOpenDelay = 100 * time.Millisecond

var subKey = core.NewKey[*level]("nsgo-ui/menu.sub", nil)

// Sub is a submenu: a SubTrigger item in the level it is in opens its
// SubContent beside it. It owns the submenu's open state and renders its
// Children, the SubTrigger first, without an element of its own; agents
// see it as a "menu" named by Label, else by its SubTrigger. It closes as
// its parent does, and Escape closes it alone.
type Sub struct {
	// Open makes the submenu controlled; OnOpenChange then stores changes.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	Label        string
	LabelFunc    func() string
	// OpenDelay is how long the pointer rests on the SubTrigger before the
	// submenu opens; DefaultSubOpenDelay when zero, at once when negative.
	OpenDelay time.Duration
	Children  []core.Node
}

// Render implements core.Node.
func (s Sub) Render(cx *core.Scope) core.Node {
	parent := use(cx)
	m := parent.m
	var lv *level
	label := s.LabelFunc
	if label == nil && s.Label == "" {
		label = func() string {
			if lv != nil && lv.trigger != nil {
				return lv.trigger.label()
			}
			return ""
		}
	}
	lv = newLevel(cx, m, parent, m.noWrap, overlay.Options{
		Kind:              "menu",
		Label:             s.Label,
		LabelFunc:         label,
		Open:              s.Open,
		DefaultOpen:       s.DefaultOpen,
		OnOpenChange:      s.OnOpenChange,
		NoTouchPanelFocus: true,
	})
	lv.openDelay = s.OpenDelay
	switch {
	case lv.openDelay == 0:
		lv.openDelay = DefaultSubOpenDelay
	case lv.openDelay < 0:
		lv.openDelay = 0
	}
	lv.safe = behavior.NewSafeArea(cx, behavior.SafeAreaOptions{OnExpire: func() {
		if !lv.onContent && parent.over != lv.trigger && lv.Peek() {
			_ = lv.SetOpen(false, behavior.ReasonHover)
		}
	}})
	cx.Cleanup(lv.cancelOpen)
	// In a sheet the trigger is hidden until its submenu has closed, so
	// the focus goes back to it once it shows again. A focus moved to the
	// trigger while it was still hidden does not take, so it is moved
	// again.
	was := false
	cx.Effect(func() {
		open := lv.Open()
		if was && !open && core.Untracked(cx, parent.Sheet) {
			cx.Post(func() {
				if parent.Peek() && lv.trigger != nil && (lv.trigger.ref.HoldsFocus() || !focusInside(cx, parent)) {
					parent.roving.Focus(lv.trigger.ref)
				}
			})
		}
		was = open
	})
	parent.subs = append(parent.subs, lv)
	changed := func() { cx.Untrack(func() { parent.subsChanged.Update(func(n int) int { return n + 1 }) }) }
	changed()
	cx.Cleanup(func() {
		parent.subs = slices.DeleteFunc(parent.subs, func(e *level) bool { return e == lv })
		if !parent.Scope().Disposed() {
			changed()
		}
	})
	subKey.Provide(cx, lv)
	return core.Group(s.Children)
}

// focusInside reports whether the focus is on one of lv's items.
func focusInside(cx *core.Scope, lv *level) bool {
	for _, it := range lv.items {
		if it.ref.HoldsFocus() {
			return true
		}
	}
	return false
}

// openFromTrigger opens the submenu as its trigger is pressed or its open
// key goes down, focusing its first item when the keyboard or a sheet
// asks for it; an open submenu takes the focus then.
func (lv *level) openFromTrigger(focus bool) {
	lv.cancelOpen()
	focus = focus || lv.parent.Sheet()
	if lv.Peek() {
		if focus {
			lv.initialFocus()
		}
		return
	}
	lv.hover = !focus && lv.parent.over == lv.trigger
	if lv.OpenFrom(lv.trigger.ref, nil, behavior.ReasonTriggerPress) != nil {
		lv.hover = false
	}
}

// closeToTrigger closes the submenu for reason and focuses its trigger.
func (lv *level) closeToTrigger(reason behavior.Reason) {
	_ = lv.SetOpen(false, reason)
	lv.parent.roving.Focus(lv.trigger.ref)
}

// rested is the pointer entering the trigger: the submenu opens after
// OpenDelay, leaving the focus on the trigger.
func (lv *level) rested() {
	lv.safe.Stop()
	if lv.Peek() || lv.stopOpen != nil || !lv.parent.enabled(lv.trigger) {
		return
	}
	open := func() {
		lv.stopOpen = nil
		if lv.parent.over != lv.trigger || lv.Peek() || !lv.parent.Peek() {
			return
		}
		lv.hover = true
		if lv.OpenFrom(lv.trigger.ref, nil, behavior.ReasonHover) != nil {
			lv.hover = false
		}
	}
	if lv.openDelay <= 0 {
		open()
		return
	}
	cx := lv.Scope()
	cx.Run(func() { lv.stopOpen = cx.AfterFunc(lv.openDelay, open) })
}

// left is the pointer leaving the trigger: an open submenu holds while
// the pointer crosses the safe area toward it.
func (lv *level) left() {
	lv.cancelOpen()
	lv.startSafe()
}

// startSafe starts the safe area toward the open submenu from where the
// pointer last moved on the trigger, once after it left.
func (lv *level) startSafe() {
	at := lv.exit
	lv.exit = nil
	if at == nil || !lv.Peek() || lv.onContent || lv.panel == nil || lv.safe.Active() {
		return
	}
	if b, ok := lv.panel.Bounds(); ok {
		lv.safe.Start(*at, b)
	}
}

func (lv *level) cancelOpen() {
	if lv.stopOpen != nil {
		stop := lv.stopOpen
		lv.stopOpen = nil
		stop()
	}
}

func useSub(cx *core.Scope, part string) *level {
	lv := subKey.Use(cx)
	if lv == nil {
		panic("menu: " + part + " rendered outside menu.Sub")
	}
	return lv
}

// SubTrigger is the item that opens its Sub's SubContent: the pointer
// resting on it, a press, Enter, Space or Right (Left in right-to-left
// layouts) opens it, the keys focusing its first item. Its View defaults
// to RoleMenuItem, expanded while the submenu is open, and is named and
// disabled as an Item's.
type SubTrigger struct {
	View core.View
	// Value identifies the trigger among its level's items.
	Value string
}

// Render implements core.Node.
func (t SubTrigger) Render(cx *core.Scope) core.Node {
	lv := useSub(cx, "SubTrigger")
	v := t.View
	if v.Ref == nil {
		v.Ref = lv.TriggerRef()
	}
	v = lv.Anchor(v)
	it := &item{kind: kindSub, value: t.Value, sub: lv}
	lv.trigger = it
	v = primitive.Part{Expanded: lv.Open, ShowsExpanded: true}.Bind(v)
	enter, leave := v.OnMouseEnter, v.OnMouseLeave
	v.OnMouseEnter = func(ev core.MouseEvent) {
		if enter != nil {
			enter(ev)
		}
		lv.rested()
	}
	v.OnMouseMove = primitive.Chain(v.OnMouseMove, func(ev core.MouseEvent) {
		at := ev.PagePosition
		lv.exit = &at
	})
	v.OnMouseLeave = func(ev core.MouseEvent) {
		lv.left()
		if leave != nil {
			leave(ev)
		}
	}
	// The item's own hover handlers run inside these.
	return lv.parent.bind(cx, it, v, core.RoleMenuItem, false)
}

// SubContent is the submenu's list, laid beside its SubTrigger at the end
// side (the start side in right-to-left layouts) aligned with it, flipped
// when there is no room; in a menu presented as a sheet it is a sheet
// too, taking its parent's place. It stays mounted, hidden, while the
// submenu is closed, as Content does.
type SubContent struct {
	View core.View
	// Side, Align, SideOffset, AlignOffset and CollisionPadding are
	// Content's; Side defaults to behavior.SideEnd and Align to
	// core.AlignStart.
	Side                                      behavior.Side
	Align                                     core.Align
	SideOffset, AlignOffset, CollisionPadding core.Points
}

// Render implements core.Node.
func (c SubContent) Render(cx *core.Scope) core.Node {
	lv := useSub(cx, "SubContent")
	p := overlay.Placement{Side: c.Side, Align: c.Align, SideOffset: c.SideOffset, AlignOffset: c.AlignOffset, CollisionPadding: c.CollisionPadding}
	if p.Side == behavior.SideDefault {
		p.Side = behavior.SideEnd
	}
	if p.Align == 0 {
		p.Align = core.AlignStart
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if lv.parent.Sheet() {
			p.Presentation = behavior.PresentSheet
		} else {
			p.Presentation = behavior.PresentPopover
		}
		return lv.content(cx, c.View, p)
	})
}
