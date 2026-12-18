package scrollarea_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/scrollarea"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type fixture struct {
	app    *nsgotest.App
	bridge *agent.Bridge
	ctl    *scrollarea.Controller
	state  scrollarea.State
	rows   *core.Signal[int]
}

// start mounts a 200 by 200 area over rows 50 points tall (20 by default,
// 1000 points) with a vertical scroll bar 200 points long.
func start(t *testing.T, root scrollarea.Root, both bool) *fixture {
	f := &fixture{ctl: scrollarea.NewController()}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.bridge = agent.New(cx, agent.Options{})
		f.rows = core.NewSignal(cx, 20)
		root.Controller = f.ctl
		width := core.Pt(200)
		if both {
			width = core.Pt(600)
		}
		rows := core.Dynamic(func(*core.Scope) core.Node {
			var out core.Group
			for range f.rows.Get() {
				out = append(out, core.View{Style: core.Style{Height: core.Pt(50), Width: width}})
			}
			return out
		})
		v := root.View
		v.TestID, v.Label = "area", "Messages"
		v.Style = core.Style{Width: core.Pt(200), Height: core.Pt(200)}
		v.Children = []core.Node{
			scrollarea.Viewport{Both: both, View: core.Scroll{TestID: "viewport", Style: core.Style{Width: core.Pt(200), Height: core.Pt(200)}},
				Children: []core.Node{scrollarea.Content{View: core.View{TestID: "content", Children: []core.Node{rows}}}}},
			scrollarea.Scrollbar{Orientation: primitive.Vertical, View: core.View{TestID: "bar", Style: core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(0), Width: core.Pt(10), Height: core.Pt(200)},
				Children: []core.Node{scrollarea.Thumb{View: core.View{TestID: "thumb", Style: core.Style{Width: core.Pt(10)}}}}}},
			scrollarea.Scrollbar{View: core.View{TestID: "hbar", Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(190), Height: core.Pt(10)},
				Children: []core.Node{scrollarea.Thumb{View: core.View{TestID: "hthumb", Style: core.Style{Height: core.Pt(10)}}}}}},
			scrollarea.Corner{View: core.View{TestID: "corner"}},
			scrollarea.ScrollToEnd{View: core.View{TestID: "to-end", Style: core.Style{Position: core.Absolute, Bottom: core.Pt(20), Left: core.Pt(20), Width: core.Pt(40), Height: core.Pt(20)}}},
			core.Func(func(cx *core.Scope) core.Node { f.state = scrollarea.StateOf(cx); return nil }),
		}
		root.View = v
		return root
	}, contract.Desktop)
	return f
}

func (f *fixture) read(fn func(s scrollarea.State)) {
	f.app.Post(func() { fn(f.state) })
	f.app.Settle()
}

func (f *fixture) offset() core.Point {
	var p core.Point
	f.read(func(s scrollarea.State) { p = s.Offset() })
	return p
}

func near(a, b core.Points) bool { return math.Abs(float64(a-b)) < 0.5 }

func TestScrollAreaAutoThumbAndTrack(t *testing.T) {
	f := start(t, scrollarea.Root{Type: scrollarea.TypeAuto}, false)
	app := f.app
	if !app.Exists("bar") || app.Exists("hbar") || app.Exists("corner") {
		t.Fatalf("auto: bar %v hbar %v corner %v", app.Exists("bar"), app.Exists("hbar"), app.Exists("corner"))
	}
	if h := app.Find("thumb").Frame.Size.Height; !near(h, 40) {
		t.Fatalf("thumb height = %v, want 40", h)
	}
	if !app.Find("bar").Props.ElementsHidden {
		t.Fatal("the scroll bar must be hidden from assistive technology")
	}
	f.read(func(s scrollarea.State) {
		if !s.Overflow(primitive.Vertical) || s.Overflow(primitive.Horizontal) || !s.AtStart(primitive.Vertical) || s.AtEnd(primitive.Vertical) {
			t.Errorf("start: overflow %v/%v at start %v end %v", s.Overflow(primitive.Vertical), s.Overflow(primitive.Horizontal), s.AtStart(primitive.Vertical), s.AtEnd(primitive.Vertical))
		}
	})

	app.Scroll("viewport", 400)
	if off := f.offset(); !near(off.Y, 400) {
		t.Fatalf("offset after scrolling = %v", off)
	}
	f.read(func(s scrollarea.State) {
		if p := s.Progress(primitive.Vertical); math.Abs(p-0.5) > 0.001 || !s.Scrolling() {
			t.Errorf("progress %v scrolling %v", p, s.Scrolling())
		}
	})
	if y := app.Find("thumb").WindowFrame().Origin.Y - app.Find("bar").WindowFrame().Origin.Y; !near(y, 80) {
		t.Fatalf("thumb top = %v, want 80", y)
	}

	// A press after the thumb scrolls a page down, before it a page up.
	app.PressAt("bar", core.Point{X: 5, Y: 190})
	if off := f.offset(); !near(off.Y, 600) {
		t.Fatalf("offset after paging down = %v", off)
	}
	app.PressAt("bar", core.Point{X: 5, Y: 5})
	app.PressAt("bar", core.Point{X: 5, Y: 5})
	if off := f.offset(); !near(off.Y, 200) {
		t.Fatalf("offset after paging up twice = %v", off)
	}

	// Dragging the thumb 40 points scrolls 200: the content's 800 over the
	// track's free 160.
	contract.Drag(app, "thumb", contract.By(core.Point{Y: 40}))
	if off := f.offset(); !near(off.Y, 400) {
		t.Fatalf("offset after dragging the thumb = %v", off)
	}
	// Escape mid drag puts it back.
	finger := app.Touch("thumb", core.Point{X: 5, Y: 5})
	for _, y := range []core.Points{15, 25, 35} {
		finger.Move(core.Point{X: 5, Y: y})
	}
	if off := f.offset(); near(off.Y, 400) {
		t.Fatalf("the thumb drag did not scroll: %v", off)
	}
	app.Key("escape")
	finger.Lift()
	if off := f.offset(); !near(off.Y, 400) {
		t.Fatalf("offset after Escape = %v, want 400", off)
	}

	// The content no longer overflowing hides the auto scroll bar.
	app.Post(func() { f.rows.Set(3) })
	app.Settle()
	if app.Exists("bar") {
		t.Fatal("an auto scroll bar must hide without overflow")
	}
}

func TestScrollAreaHoverAndScrollTypes(t *testing.T) {
	f := start(t, scrollarea.Root{}, false)
	app := f.app
	if app.Exists("bar") {
		t.Fatal("a hover scroll bar must start hidden")
	}
	app.Hover("area")
	if !app.Exists("bar") {
		t.Fatal("hovering the area must show the scroll bar")
	}
	app.HoverOut()
	app.Advance(300 * time.Millisecond)
	if !app.Exists("bar") {
		t.Fatal("the scroll bar must stay for its hide delay")
	}
	app.Advance(300 * time.Millisecond)
	if app.Exists("bar") {
		t.Fatal("the scroll bar must hide after its hide delay")
	}

	g := start(t, scrollarea.Root{Type: scrollarea.TypeScroll, ScrollHideDelay: 200 * time.Millisecond}, false)
	app = g.app
	app.Hover("area")
	if app.Exists("bar") {
		t.Fatal("a scroll scroll bar must not show on hover")
	}
	app.Scroll("viewport", 100)
	if !app.Exists("bar") {
		t.Fatal("scrolling must show the scroll bar")
	}
	app.Advance(200 * time.Millisecond)
	if app.Exists("bar") {
		t.Fatal("the scroll bar must hide after scrolling stops")
	}
}

func TestScrollAreaBothAxesAndCorner(t *testing.T) {
	f := start(t, scrollarea.Root{Type: scrollarea.TypeAlways}, true)
	app := f.app
	if !app.Exists("bar") || !app.Exists("hbar") || !app.Exists("corner") {
		t.Fatalf("always: bar %v hbar %v corner %v", app.Exists("bar"), app.Exists("hbar"), app.Exists("corner"))
	}
	if c := app.Find("corner").Frame.Size; !near(c.Width, 10) || !near(c.Height, 10) {
		t.Fatalf("corner size = %v", c)
	}
	app.Post(func() { _ = f.ctl.ScrollTo(core.Point{X: 150, Y: 300}) })
	app.Settle()
	if off := f.offset(); !near(off.X, 150) || !near(off.Y, 300) {
		t.Fatalf("offset after ScrollTo = %v", off)
	}
	// The 190-point track shows a third of the 600 points: a 63-point
	// thumb 37.5% along the free 127.
	if x := app.Find("hthumb").WindowFrame().Origin.X - app.Find("hbar").WindowFrame().Origin.X; math.Abs(float64(x)-47.5) > 1 {
		t.Fatalf("horizontal thumb at %v", x)
	}
	app.Post(func() { _ = f.ctl.ScrollToStart() })
	app.Settle()
	if off := f.offset(); off.X != 0 || off.Y != 0 {
		t.Fatalf("offset after ScrollToStart = %v", off)
	}
}

func TestScrollAreaStickToEnd(t *testing.T) {
	f := start(t, scrollarea.Root{StickToEnd: true}, false)
	app := f.app
	if off := f.offset(); !near(off.Y, 800) {
		t.Fatalf("a sticking area must open at its end, at %v", off)
	}
	if app.Exists("to-end") {
		t.Fatal("ScrollToEnd must hide at the end")
	}
	app.Post(func() { f.rows.Set(22) })
	app.Settle()
	if off := f.offset(); !near(off.Y, 900) {
		t.Fatalf("new rows must keep the area at its end, at %v", off)
	}
	app.Scroll("viewport", -300)
	f.read(func(s scrollarea.State) {
		if s.Following() {
			t.Error("scrolling up must stop following")
		}
	})
	if !app.Exists("to-end") || app.Find("to-end").Props.Label != "Scroll to end" {
		t.Fatal("ScrollToEnd must show away from the end")
	}
	app.Post(func() { f.rows.Set(24) })
	app.Settle()
	if off := f.offset(); !near(off.Y, 600) {
		t.Fatalf("new rows must not move an area scrolled away, at %v", off)
	}
	app.Press("to-end")
	if off := f.offset(); !near(off.Y, 1000) {
		t.Fatalf("ScrollToEnd left the area at %v", off)
	}
	f.read(func(s scrollarea.State) {
		if !s.Following() {
			t.Error("ScrollToEnd must follow again")
		}
	})
}

func TestScrollAreaAgentAndController(t *testing.T) {
	f := start(t, scrollarea.Root{Type: scrollarea.TypeAuto}, false)
	app := f.app
	contract.CheckAgentReady(t, app, f.bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Messages", Kind: "scrollarea",
			Actions: []string{"scrollToStart", "scrollToEnd", "scrollTo"},
			State:   map[string]any{"progress": 0, "overflow": true, "atStart": true, "atEnd": false},
		}},
	})
	act := func(action string, args ...any) {
		t.Helper()
		var res agent.ActResult
		app.Post(func() {
			res = f.bridge.Act(context.Background(), []agent.Step{{Ref: "Messages", Action: action, Args: args}})
		})
		app.Settle()
		if !res.OK {
			t.Fatalf("%s: %+v", action, res.Error)
		}
	}
	act("scrollToEnd")
	if off := f.offset(); !near(off.Y, 800) {
		t.Fatalf("scrollToEnd: %v", off)
	}
	act("scrollTo", 0.25)
	if off := f.offset(); !near(off.Y, 200) {
		t.Fatalf("scrollTo: %v", off)
	}
	act("scrollToStart")
	if off := f.offset(); !near(off.Y, 0) {
		t.Fatalf("scrollToStart: %v", off)
	}
	app.Post(func() { _ = f.ctl.ScrollToEnd() })
	app.Settle()
	f.read(func(s scrollarea.State) {
		if !s.AtEnd(primitive.Vertical) || f.ctl.State() == nil {
			t.Error("the controller did not scroll to the end")
		}
	})
	if err := scrollarea.NewController().ScrollToEnd(); err != primitive.ErrNotMounted {
		t.Fatalf("unmounted ScrollToEnd = %v", err)
	}
	for ty, want := range map[scrollarea.Type]string{scrollarea.TypeHover: "hover", scrollarea.TypeScroll: "scroll", scrollarea.TypeAuto: "auto", scrollarea.TypeAlways: "always"} {
		if ty.String() != want {
			t.Errorf("%d.String() = %q", ty, ty.String())
		}
	}
}
