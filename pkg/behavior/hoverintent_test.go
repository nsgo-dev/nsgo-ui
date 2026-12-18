package behavior_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func hoverTip(h *behavior.HoverIntent, id string) core.Node {
	return core.View{Children: []core.Node{
		h.BindTrigger(core.View{TestID: id, Label: id, OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: id}}}),
		core.Show{When: h.Open, Then: func(*core.Scope) core.Node {
			return h.BindContent(core.View{TestID: id + "-tip", Children: []core.Node{core.Text{Content: id + " tip"}}})
		}},
	}}
}

func TestHoverIntentDelays(t *testing.T) {
	var (
		h       *behavior.HoverIntent
		changes []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h = behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{
			OnOpenChange: func(open bool, reason behavior.Reason) {
				state := "close"
				if open {
					state = "open"
				}
				changes = append(changes, state+":"+reason.String())
			},
		})
		return core.View{Children: []core.Node{
			hoverTip(h, "a"),
			core.View{TestID: "away", Label: "away", OnMouseEnter: func(core.MouseEvent) {}, Children: []core.Node{core.Text{Content: "away"}}},
			h.Keys(),
		}}
	}, desktopEnv)

	app.Hover("id:a")
	app.Advance(599 * time.Millisecond)
	if h.Open() || !h.Pending() {
		t.Fatalf("before open delay: open=%v pending=%v", h.Open(), h.Pending())
	}
	app.Advance(time.Millisecond)
	if !h.Open() || !app.Exists("id:a-tip") {
		t.Fatal("expected open after 600ms")
	}

	// Crossing to the popup within the close delay keeps it open.
	app.Hover("id:a-tip")
	app.Advance(time.Second)
	if !h.Open() {
		t.Fatal("expected popup to stay open while hovered")
	}
	app.Hover("id:away")
	app.Advance(299 * time.Millisecond)
	if !h.Open() {
		t.Fatal("expected popup open before close delay")
	}
	app.Advance(time.Millisecond)
	if h.Open() {
		t.Fatal("expected popup closed after 300ms")
	}

	// Leaving before the open delay cancels the open.
	app.Hover("id:a")
	app.Advance(300 * time.Millisecond)
	app.Hover("id:away")
	app.Advance(time.Second)
	if h.Open() {
		t.Fatal("expected leave to cancel a pending open")
	}

	// Escape closes and keeps it closed while the pointer stays.
	app.Hover("id:a")
	app.Advance(600 * time.Millisecond)
	app.Key("escape")
	app.Advance(time.Second)
	if h.Open() {
		t.Fatal("expected Escape to close the popup")
	}
	app.Hover("id:away")
	app.Hover("id:a")
	app.Advance(600 * time.Millisecond)
	if !h.Open() {
		t.Fatal("expected reopen after leaving and coming back")
	}

	// Pressing the trigger closes and cancels a pending open.
	app.PressDown("id:a")
	app.Advance(time.Second)
	if h.Open() {
		t.Fatal("expected press to close the popup")
	}

	want := []string{"open:hover", "close:hover", "open:hover", "close:escapeKey", "open:hover", "close:triggerPress"}
	if !slices.Equal(changes, want) {
		t.Fatalf("changes = %v, want %v", changes, want)
	}
}

func TestHoverIntentFocus(t *testing.T) {
	var h *behavior.HoverIntent
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h = behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{})
		return core.View{Children: []core.Node{
			hoverTip(h, "a"),
			core.View{TestID: "b", Label: "b", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "b"}}},
		}}
	}, desktopEnv)

	app.Focus("id:a")
	if !h.Open() {
		t.Fatal("expected focus to open at once")
	}
	app.Focus("id:b")
	if h.Open() {
		t.Fatal("expected blur to close at once")
	}
}

func TestHoverIntentNegativeDelaysAndDisabled(t *testing.T) {
	var (
		h        *behavior.HoverIntent
		disabled *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		h = behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{
			OpenDelay:  -1,
			CloseDelay: -1,
			Disabled:   disabled.Get,
			NoFocus:    true,
		})
		return core.View{Children: []core.Node{
			hoverTip(h, "a"),
			core.View{TestID: "away", Label: "away", OnMouseEnter: func(core.MouseEvent) {}, Children: []core.Node{core.Text{Content: "away"}}},
		}}
	}, desktopEnv)

	app.Hover("id:a")
	if !h.Open() {
		t.Fatal("expected a negative OpenDelay to open at once")
	}
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if h.Open() {
		t.Fatal("expected Disabled to close the popup")
	}
	app.Hover("id:away")
	app.Hover("id:a")
	if h.Open() {
		t.Fatal("expected Disabled to block opening")
	}
	app.Post(func() { disabled.Set(false) })
	app.Settle()
	app.Hover("id:away")
	app.Hover("id:a")
	app.Hover("id:away")
	if h.Open() {
		t.Fatal("expected a negative CloseDelay to close at once")
	}
}

func TestHoverGroupOneOpenAndWarm(t *testing.T) {
	var (
		a, b, c *behavior.HoverIntent
		group   *behavior.HoverGroup
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		group = behavior.NewHoverGroup(cx, behavior.HoverGroupOptions{})
		a = behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{})
		b = behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{})
		c = behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{Group: group})
		return core.View{Children: []core.Node{
			hoverTip(a, "a"), hoverTip(b, "b"), hoverTip(c, "c"),
			core.View{TestID: "away", Label: "away", OnMouseEnter: func(core.MouseEvent) {}, Children: []core.Node{core.Text{Content: "away"}}},
		}}
	}, desktopEnv)

	app.Hover("id:a")
	app.Advance(600 * time.Millisecond)
	if !a.Open() || group.Open() != a {
		t.Fatal("expected a open after its delay")
	}
	// Moving to b while a is open opens b at once and closes a.
	app.Hover("id:b")
	if !b.Open() || a.Open() || group.Open() != b {
		t.Fatalf("after moving to b: a=%v b=%v", a.Open(), b.Open())
	}
	// Opening c programmatically still leaves one open.
	app.Post(func() { c.Set(true, behavior.ReasonProgrammatic) })
	app.Settle()
	if b.Open() || !c.Open() {
		t.Fatalf("after opening c: b=%v c=%v", b.Open(), c.Open())
	}
	app.Post(func() { c.Set(false, behavior.ReasonProgrammatic) })
	app.Settle()

	// Right after a close the group is warm: a opens without delay.
	app.Hover("id:a")
	if !a.Open() {
		t.Fatal("expected a to open at once while the group is warm")
	}
	app.Hover("id:away")
	app.Advance(300 * time.Millisecond)
	if a.Open() || !group.Warm() {
		t.Fatalf("after close: a=%v warm=%v", a.Open(), group.Warm())
	}
	app.Advance(400 * time.Millisecond)
	if group.Warm() {
		t.Fatal("expected group cold 400ms after the last close")
	}
	app.Hover("id:b")
	if b.Open() {
		t.Fatal("expected b to wait for its delay once the group is cold")
	}
	app.Advance(600 * time.Millisecond)
	if !b.Open() {
		t.Fatal("expected b open after its delay")
	}
}

func TestHoverIntentStopsOnUnmount(t *testing.T) {
	var (
		shown   *core.Signal[bool]
		changes int
		group   *behavior.HoverGroup
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		shown = core.NewSignal(cx, true)
		group = behavior.NewHoverGroup(cx, behavior.HoverGroupOptions{})
		return core.View{Children: []core.Node{
			core.Show{When: shown.Get, Then: func(cx *core.Scope) core.Node {
				h := behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{
					OnOpenChange: func(bool, behavior.Reason) { changes++ },
				})
				return hoverTip(h, "a")
			}},
			core.View{TestID: "away", Label: "away", OnMouseEnter: func(core.MouseEvent) {}, Children: []core.Node{core.Text{Content: "away"}}},
		}}
	}, desktopEnv)

	// A pending open does not fire after unmount.
	app.Hover("id:a")
	app.Advance(300 * time.Millisecond)
	app.Post(func() { shown.Set(false) })
	app.Settle()
	app.Advance(5 * time.Second)
	if changes != 0 {
		t.Fatalf("open fired after unmount: changes=%d", changes)
	}

	// A pending close does not fire after unmount, and the group forgets it.
	app.Post(func() { shown.Set(true) })
	app.Settle()
	app.Hover("id:a")
	app.Advance(600 * time.Millisecond)
	if changes != 1 || group.Open() == nil {
		t.Fatalf("expected open: changes=%d", changes)
	}
	app.Hover("id:away")
	app.Advance(100 * time.Millisecond)
	app.Post(func() { shown.Set(false) })
	app.Settle()
	app.Advance(5 * time.Second)
	if changes != 1 {
		t.Fatalf("close fired after unmount: changes=%d", changes)
	}
	if group.Open() != nil {
		t.Fatal("expected group to forget the unmounted member")
	}
}
