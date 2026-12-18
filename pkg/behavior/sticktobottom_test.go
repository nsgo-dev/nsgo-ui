package behavior_test

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestStickToBottomList(t *testing.T) {
	var s *behavior.StickToBottom
	var first, count *core.Signal[int] // rows are first..first+count-1
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		first = core.NewSignal(cx, 100)
		count = core.NewSignal(cx, 30)
		s = behavior.NewStickToBottom(cx, behavior.StickToBottomOptions{})
		return core.View{Children: []core.Node{s.List(core.List{
			TestID:        "log",
			Style:         core.Style{Height: core.Pt(300)},
			Count:         count.Get,
			Key:           func(i int) any { return first.Get() + i },
			EstimatedSize: 30,
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				return core.View{Style: core.Style{Height: core.Pt(30)}, Children: []core.Node{
					core.Text{ContentFunc: func() string { return fmt.Sprint("msg ", first.Get()+row.Index()) }},
				}}
			},
		})}}
	}, desktopEnv)
	offset := func() core.Points { return app.Find("id:log").Offset.Y }
	if !s.AtBottom() || !s.Following() || offset() != 600 {
		t.Fatalf("starts at the end: at bottom %v, following %v, offset %v", s.AtBottom(), s.Following(), offset())
	}
	// New rows at the end are followed and seen.
	app.Post(func() { count.Set(33) })
	app.Settle()
	if offset() != 690 || s.Unseen() != 0 || !s.Following() {
		t.Fatalf("following: offset %v unseen %d", offset(), s.Unseen())
	}
	// Scrolled up, it stops following and counts what arrives.
	app.Scroll("id:log", -200)
	if s.Following() || s.AtBottom() {
		t.Fatal("scrolling up should pause following")
	}
	at := offset()
	app.Post(func() { count.Set(36) })
	app.Settle()
	if offset() != at || s.Unseen() != 3 {
		t.Fatalf("paused: offset %v (was %v), unseen %d", offset(), at, s.Unseen())
	}
	// Older rows loading above keep the visible ones in place, and are not unseen.
	if !app.Exists("text:msg 115") {
		t.Fatalf("msg 115 should show\n%s", app.Dump())
	}
	app.Post(func() { first.Set(95); count.Set(41) })
	app.Settle()
	if offset() != at+150 || s.Unseen() != 3 || !app.Exists("text:msg 115") {
		t.Fatalf("prepended: offset %v, unseen %d", offset(), s.Unseen())
	}
	// Back at the bottom it follows again.
	app.Post(s.ScrollToBottom)
	app.Settle()
	if !s.Following() || !s.AtBottom() || s.Unseen() != 0 {
		t.Fatalf("after ScrollToBottom: following %v, at bottom %v, unseen %d", s.Following(), s.AtBottom(), s.Unseen())
	}
	app.Scroll("id:log", -100)
	app.Scroll("id:log", 100)
	if !s.Following() {
		t.Fatal("scrolling back to the end follows again")
	}
}

func TestStickToBottomScroll(t *testing.T) {
	var s *behavior.StickToBottom
	var lines *core.Signal[int]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		lines = core.NewSignal(cx, 20)
		s = behavior.NewStickToBottom(cx, behavior.StickToBottomOptions{Count: lines.Get})
		return core.View{Children: []core.Node{s.Scroll(core.Scroll{
			TestID: "out",
			Style:  core.Style{Height: core.Pt(200)},
			Children: []core.Node{core.Each(func() []int {
				out := make([]int, lines.Get())
				for i := range out {
					out[i] = i
				}
				return out
			}, func(i int) int { return i }, func(cx *core.Scope, i func() int, _ func() int) core.Node {
				return core.View{Style: core.Style{Height: core.Pt(20)}, Children: []core.Node{core.Text{Content: fmt.Sprint("line ", i())}}}
			})},
		})}}
	}, desktopEnv)
	offset := func() core.Points { return app.Find("id:out").Offset.Y }
	if offset() != 200 {
		t.Fatalf("starts at the end: offset %v", offset())
	}
	app.Post(func() { lines.Set(25) })
	app.Settle()
	if offset() != 300 || s.Unseen() != 0 {
		t.Fatalf("follows: offset %v", offset())
	}
	app.Scroll("id:out", -60)
	app.Post(func() { lines.Set(27) })
	app.Settle()
	if offset() != 240 || s.Unseen() != 2 || s.Following() {
		t.Fatalf("paused: offset %v unseen %d", offset(), s.Unseen())
	}
}
