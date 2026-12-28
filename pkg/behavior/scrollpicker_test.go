package behavior_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type pickerFixture struct {
	app     *nsgotest.App
	p       *behavior.ScrollPicker
	value   *core.Signal[int]
	changes []string
	refuse  bool
}

// startPicker renders hours 0..23, hour 5 disabled, in a controlled
// picker starting at 8.
func startPicker(t *testing.T) *pickerFixture {
	t.Helper()
	f := &pickerFixture{}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.value = core.NewSignal(cx, 8)
		f.p = behavior.NewScrollPicker(cx, behavior.ScrollPickerOptions{
			Count:    func() int { return 24 },
			Label:    func(i int) string { return fmt.Sprintf("%02d", i) },
			Disabled: func(i int) bool { return i == 5 },
			Value:    f.value.Get,
			OnValueChange: func(i int, reason behavior.Reason) {
				f.changes = append(f.changes, fmt.Sprintf("%d:%s", i, reason))
				if !f.refuse {
					f.value.Set(i)
				}
			},
		})
		var options []core.Node
		for i := range 24 {
			options = append(options, f.p.Option(core.View{
				TestID:   fmt.Sprint("h", i),
				Label:    fmt.Sprintf("%02d", i),
				Children: []core.Node{core.Text{Content: fmt.Sprintf("%02d", i)}},
			}, i))
		}
		return core.View{Children: []core.Node{f.p.Root(core.View{
			TestID: "hours", Label: "Hours",
			Children: []core.Node{
				core.View{TestID: "title", Style: core.Style{Height: core.Pt(20)}},
				f.p.Scroll(core.Scroll{TestID: "wheel", Children: options}),
			},
		})}}
	}, desktopEnv)
	return f
}

func (f *pickerFixture) last(t *testing.T, want string) {
	t.Helper()
	if len(f.changes) == 0 || f.changes[len(f.changes)-1] != want {
		t.Fatalf("changes = %v, want last %s", f.changes, want)
	}
}

func (f *pickerFixture) offset() core.Points { return f.app.Find("id:wheel").Offset.Y }

func TestScrollPickerKeysWheelAndPress(t *testing.T) {
	f := startPicker(t)
	if f.offset() != 8*32 || f.app.Find("id:hours").Props.Value.Text != "08" {
		t.Fatalf("starts at 08: offset %v", f.offset())
	}
	if got := f.p.Offset(10); got != 2 {
		t.Fatalf("Offset(10) = %v", got)
	}
	f.app.Focus("id:hours")
	f.app.Key("up")
	f.app.Key("up")
	f.app.Key("up") // past the disabled 5
	f.last(t, "4:stepKey")
	if f.offset() != 4*32 || !f.app.Find("id:h4").Props.Selected {
		t.Fatalf("offset %v after the keys", f.offset())
	}
	f.app.Key("end")
	f.last(t, "23:stepKey")
	f.app.Key("pageup")
	f.last(t, "18:stepKey")
	f.app.Key("home")
	f.last(t, "0:stepKey")
	// Over the options the scroll view takes the wheel itself, and the
	// picker selects where it comes to rest.
	f.app.Wheel("id:h0", core.Point{Y: -64}, core.Modifiers{})
	f.last(t, "2:wheel")
	contract.CheckFocus(t, f.app, "id:hours")
	f.app.Press("id:h3")
	f.last(t, "3:itemPress")
	// A screen reader's swipes step it.
	f.app.AccessibilityAction("id:hours", core.ActionIncrement)
	f.last(t, "4:incrementPress")
	f.app.AccessibilityAction("id:hours", core.ActionDecrement)
	f.app.AccessibilityAction("id:hours", core.ActionDecrement)
	f.last(t, "2:decrementPress")
}

func TestScrollPickerDragSettlesOnTheMiddle(t *testing.T) {
	f := startPicker(t)
	// A drag that stops between options settles on the nearest enabled one.
	f.app.Scroll("id:wheel", -100) // 8 -> about 4.9: 5 is disabled
	f.app.Settle()
	f.last(t, "4:drag")
	if f.offset() != 4*32 {
		t.Fatalf("snapped to %v", f.offset())
	}
	if got := f.p.Offset(4); got != 0 {
		t.Fatalf("Offset(4) = %v", got)
	}
	// A refused change turns the wheel back.
	f.refuse = true
	f.changes = nil
	f.app.Scroll("id:wheel", 64)
	f.app.Settle()
	if !slices.Equal(f.changes, []string{"6:drag"}) {
		t.Fatalf("changes %v", f.changes)
	}
	f.app.Post(func() { f.value.Set(12) })
	f.app.Settle()
	if f.offset() != 12*32 {
		t.Fatalf("a value set outside turns the wheel: %v", f.offset())
	}
}

func TestScrollPickerWheelEdgeCases(t *testing.T) {
	// 1. Touchpad vertical scroll resets accumulator on GestureEnded, and
	// horizontal-dominant swipes do not step the picker. The title is part of
	// the Root outside its scroll view, where the Root takes the wheel.
	f := startPicker(t)
	f.changes = nil
	// Partial delta (12 < ItemSize/2=16) ends without stepping and resets.
	f.app.TouchpadScroll("id:title", core.Point{}, core.Point{Y: 12})
	if f.p.Value() != 8 || len(f.changes) != 0 {
		t.Fatalf("partial touchpad scroll stepped: value=%d changes=%v", f.p.Value(), f.changes)
	}
	// Another partial delta (12) starts fresh and still does not step.
	f.app.TouchpadScroll("id:title", core.Point{}, core.Point{Y: 12})
	if f.p.Value() != 8 || len(f.changes) != 0 {
		t.Fatalf("stale accumulator leaked across gestures: value=%d changes=%v", f.p.Value(), f.changes)
	}
	// Horizontal-dominant touchpad swipe does not step.
	f.app.TouchpadScroll("id:title", core.Point{}, core.Point{X: 60, Y: 20})
	if f.p.Value() != 8 || len(f.changes) != 0 {
		t.Fatalf("horizontal touchpad swipe stepped picker: value=%d changes=%v", f.p.Value(), f.changes)
	}
	// Full vertical touchpad scroll steps once.
	f.app.TouchpadScroll("id:title", core.Point{}, core.Point{Y: 12}, core.Point{Y: 12})
	f.last(t, "9:wheel")
	// So does a mouse wheel's notch.
	f.app.Wheel("id:title", core.Point{Y: 32}, core.Modifiers{})
	f.last(t, "10:wheel")

	// 2. Empty picker (Count == 0) declines wheel and touchpad to enclosing scroll.
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		p := behavior.NewScrollPicker(cx, behavior.ScrollPickerOptions{
			Count: func() int { return 0 },
		})
		return core.Scroll{
			TestID: "page",
			Style:  core.Style{Width: core.Pt(240), Height: core.Pt(120)},
			Children: []core.Node{
				core.View{
					Style: core.Style{Height: core.Pt(600)},
					Children: []core.Node{
						p.Root(core.View{
							TestID: "empty-picker",
							Label:  "Empty",
							Style:  core.Style{Height: core.Pt(100)},
						}),
					},
				},
			},
		}
	}, desktopEnv)
	app.Wheel("id:empty-picker", core.Point{Y: -40}, core.Modifiers{})
	if y := app.Find("id:page").Offset.Y; y != 40 {
		t.Fatalf("empty picker did not decline wheel to enclosing scroll: offset %v", y)
	}
	app.TouchpadScroll("id:empty-picker", core.Point{}, core.Point{Y: -30})
	if y := app.Find("id:page").Offset.Y; y != 70 {
		t.Fatalf("empty picker did not decline touchpad scroll to enclosing scroll: offset %v", y)
	}
}
