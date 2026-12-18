package menu

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// ContextTrigger is an area that opens the menu as its context menu: a
// secondary click (ReasonContextMenu) or a long press (ReasonLongPress)
// opens it at the pointer, and Shift+F10 while the focus is in the area
// (ReasonContextMenu) along the area. Place it before Content, which then
// lies with its start corner at the point. The area keeps its own presses,
// and those of the views inside it; focus returns to where it was as the
// menu closes.
type ContextTrigger struct {
	View core.View
	// Payload is what the menu opens with, as Trigger's.
	Payload any
}

// Render implements core.Node.
func (t ContextTrigger) Render(cx *core.Scope) core.Node {
	r := useRoot(cx)
	r.contexts++
	cx.Cleanup(func() { r.contexts-- })
	v := t.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	// Without a Trigger the area is the menu's element for agents.
	r.Mount(ref)
	disabled := v.Disabled
	open := func(at *core.Point, reason behavior.Reason) {
		if disabled != nil && disabled() {
			return
		}
		r.point.Set(at)
		r.last = false
		_ = r.OpenFrom(ref, t.Payload, reason)
	}
	v.OnContextMenu = primitive.Chain(v.OnContextMenu, func(ev core.ContextMenuEvent) {
		at := ev.PagePosition
		agent.WithSource(cx, agent.SourceMouse, func() { open(&at, behavior.ReasonContextMenu) })
	})
	v.OnLongPress = primitive.Chain(v.OnLongPress, func(ev core.PressEvent) {
		at := ev.PagePosition
		open(&at, behavior.ReasonLongPress)
	})
	within := core.NewSignal(cx, false)
	v.OnFocusIn = primitive.Chain0(v.OnFocusIn, func() { within.Set(true) })
	v.OnFocusOut = primitive.Chain0(v.OnFocusOut, func() { within.Set(false) })
	behavior.NewShortcut(cx, behavior.ShortcutOptions{
		Key:       "shift+f10",
		Enabled:   func() bool { return within.Get() || ref.HoldsFocus() },
		OnTrigger: primitive.KeyHandler(cx, func() { open(nil, behavior.ReasonContextMenu) }),
	})
	return primitive.TrackInput(cx, v)
}
