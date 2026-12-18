package behavior_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestInSafeArea(t *testing.T) {
	// A submenu to the right of a trigger left at (100, 50).
	sub := core.Bounds{Origin: core.Point{X: 120, Y: 40}, Size: core.Size{Width: 100, Height: 120}}
	apex := core.Point{X: 100, Y: 50}
	for _, c := range []struct {
		p    core.Point
		want bool
	}{
		{core.Point{X: 110, Y: 60}, true},   // heading down toward the submenu
		{core.Point{X: 115, Y: 130}, true},  // steeply down, near its edge
		{core.Point{X: 150, Y: 100}, true},  // inside it
		{core.Point{X: 98, Y: 50}, true},    // wobbling back over the edge
		{core.Point{X: 105, Y: 120}, false}, // straight down, over a sibling
		{core.Point{X: 80, Y: 50}, false},   // back over the trigger's parent
		{core.Point{X: 110, Y: 20}, false},  // above the submenu
	} {
		if got := behavior.InSafeArea(apex, sub, c.p); got != c.want {
			t.Errorf("InSafeArea(%v) = %v, want %v", c.p, got, c.want)
		}
	}
	// Mirrored: a submenu to the left of the trigger, as in RTL layouts.
	left := core.Bounds{Origin: core.Point{X: 0, Y: 40}, Size: core.Size{Width: 80, Height: 120}}
	if !behavior.InSafeArea(core.Point{X: 100, Y: 50}, left, core.Point{X: 90, Y: 70}) {
		t.Error("the mirrored triangle misses a point toward the submenu")
	}
	if behavior.InSafeArea(core.Point{X: 100, Y: 50}, left, core.Point{X: 110, Y: 70}) {
		t.Error("the mirrored triangle holds a point away from the submenu")
	}
}

func TestSafeAreaExpires(t *testing.T) {
	var (
		area    *behavior.SafeArea
		expired int
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		area = behavior.NewSafeArea(cx, behavior.SafeAreaOptions{OnExpire: func() { expired++ }})
		return core.View{}
	})
	sub := core.Bounds{Origin: core.Point{X: 120}, Size: core.Size{Width: 100, Height: 100}}
	app.Post(func() { area.Start(core.Point{X: 100, Y: 10}, sub) })
	app.Settle()
	if !area.Active() || !area.Contains(core.Point{X: 110, Y: 15}) {
		t.Fatal("a started area does not hold the way to the submenu")
	}
	app.Advance(behavior.DefaultSafeAreaTimeout + time.Millisecond)
	if area.Active() || expired != 1 || area.Contains(core.Point{X: 110, Y: 15}) {
		t.Fatalf("after the timeout: active=%v expired=%d", area.Active(), expired)
	}

	app.Post(func() { area.Start(core.Point{X: 100, Y: 10}, sub); area.Stop() })
	app.Advance(time.Second)
	if expired != 1 {
		t.Fatal("a stopped area expired")
	}
}
