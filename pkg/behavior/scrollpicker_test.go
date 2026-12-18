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
			Children: []core.Node{f.p.Scroll(core.Scroll{TestID: "wheel", Children: options})},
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
	f.app.Wheel("id:hours", core.Point{Y: 64}, core.Modifiers{})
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
