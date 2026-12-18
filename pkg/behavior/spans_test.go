package behavior_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type booking = behavior.Span[string]

// rooms is two columns from 8 to 18 hours, 400 points tall (40 an hour),
// booked by the half-hour.
func rooms(t *testing.T, opts behavior.SpansOptions[string]) (*nsgotest.App, *behavior.Spans[string], *[]behavior.SpansChange[string]) {
	t.Helper()
	changes := new([]behavior.SpansChange[string])
	var s *behavior.Spans[string]
	n := 0
	opts.Min, opts.Max, opts.Step = 8, 18, 0.5
	opts.OnChange = func(c behavior.SpansChange[string]) { *changes = append(*changes, c) }
	opts.Create = func(x booking) (booking, bool) {
		n++
		x.Key = fmt.Sprintf("new%d", n)
		return x, true
	}
	opts.Label = func(x booking) string { return x.Key }
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s = behavior.NewSpans(cx, opts)
		track := func(name string) core.Node {
			return s.BindTrack(cx, core.View{
				TestID: name, Label: name,
				Style: core.Style{Width: core.Pt(100), Height: core.Pt(400)},
				Children: []core.Node{core.Each(func() []booking { return s.On(name) }, func(x booking) string { return x.Key },
					func(cx *core.Scope, x func() booking, _ func() int) core.Node {
						key := x().Key
						return s.BindSpan(cx, core.View{
							TestID: key, Label: key,
							StyleFunc: func() core.Style {
								at, size := s.Extent(x())
								return core.Style{
									Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(core.Points(at * 400)), Height: core.Pt(core.Points(size * 400)),
									Transform: core.Transform{TranslateX: s.Offset(key).X},
								}
							},
							Children: []core.Node{
								s.BindEdge(core.View{TestID: key + "-end", Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Height: core.Pt(6)}}, key, behavior.SpanEdgeEnd),
							},
						}, key)
					})},
			}, name)
		}
		return core.View{Style: core.Style{Direction: core.Row, Gap: 10}, Children: []core.Node{track("A"), track("B"), s.Keys()}}
	}, contract.Desktop, nsgotest.Size(400, 600))
	return app, s, changes
}

func reasonsOf(changes []behavior.SpansChange[string]) []string {
	var out []string
	for _, c := range changes {
		out = append(out, c.Action.String()+":"+c.Reason.String())
	}
	return out
}

func TestSpansDrawMoveResizeAndOverlap(t *testing.T) {
	app, s, changes := rooms(t, behavior.SpansOptions[string]{
		Default: []booking{{Key: "standup", Track: "A", Start: 9, End: 10}, {Key: "review", Track: "A", Start: 12, End: 13}},
	})

	// Drawing from 14:00 down to about 15:40 lands on 14:00 to 15:30.
	app.DragAt("id:A", core.Point{X: 50, Y: 240}, core.Point{Y: 30}, core.Point{Y: 65})
	got, ok := s.Span("new1")
	if !ok || got != (booking{Key: "new1", Track: "A", Start: 14, End: 15.5}) {
		t.Fatalf("drawn %v %v", got, ok)
	}
	contract.Announced(t, app, "Added new1.")

	// Moving standup down stops where it meets review.
	app.Drag("id:standup", core.Point{Y: 100})
	if got, _ := s.Span("standup"); got.Start != 11 || got.End != 12 {
		t.Fatalf("moved into review: %v", got)
	}
	// Moving it across to B keeps its time; it shows over B meanwhile.
	f := app.Touch("id:standup", core.Point{X: 50, Y: 20})
	f.Move(core.Point{X: 100, Y: 20})
	f.Move(core.Point{X: 160, Y: 20})
	f.Hold(20 * time.Millisecond)
	if off := s.Offset("standup"); off.X != 110 {
		t.Fatalf("offset over B: %v", off)
	}
	f.Lift()
	if got, _ := s.Span("standup"); got.Track != "B" || got.Start != 11 {
		t.Fatalf("moved to B: %v", got)
	}
	// Resizing review's end stops at new1's start.
	app.Drag("id:review-end", core.Point{Y: 200})
	if got, _ := s.Span("review"); got.End != 14 {
		t.Fatalf("resized review: %v", got)
	}

	// Escape puts a drag back.
	f = app.Touch("id:new1", core.Point{X: 50, Y: 20})
	f.Move(core.Point{X: 50, Y: 60})
	f.Move(core.Point{X: 50, Y: 70})
	if s.Action("new1") != behavior.SpanMove {
		t.Fatalf("dragging: %v", s.Action("new1"))
	}
	app.Key("escape")
	f.Lift()
	if got, _ := s.Span("new1"); got.Start != 14 {
		t.Fatalf("escape: %v", got)
	}

	want := []string{"create:drag", "move:drag", "move:drag", "resize:drag"}
	if got := reasonsOf(*changes); !slices.Equal(got, want) {
		t.Fatalf("changes %v", got)
	}
}

func TestSpansPressCreatesAndKeysEdit(t *testing.T) {
	app, s, changes := rooms(t, behavior.SpansOptions[string]{
		Size:    1,
		Default: []booking{{Key: "standup", Track: "A", Start: 9, End: 10}, {Key: "lunch", Track: "A", Start: 11, End: 12}, {Key: "locked", Track: "B", Start: 9, End: 10}},
		Disabled: func(x booking) bool {
			return x.Key == "locked"
		},
	})
	// A press on an empty stretch creates a span Size long.
	app.PressAt("id:B", core.Point{X: 50, Y: 300})
	if got, ok := s.Span("new1"); !ok || got.Start != 15.5 || got.End != 16.5 {
		t.Fatalf("pressed %v %v", got, ok)
	}

	app.Focus("id:standup")
	app.Key("down") // 9:30
	app.Key("down") // stops against lunch
	app.Key("shift+up")
	if got, _ := s.Span("standup"); got.Start != 10 || got.End != 10.5 {
		t.Fatalf("keys along: %v", got)
	}
	// Right moves it to the next track, where it fits.
	app.Key("right")
	if got, _ := s.Span("standup"); got.Track != "B" {
		t.Fatalf("keys across: %v", got)
	}
	contract.CheckFocus(t, app, "id:standup")
	// Delete removes it.
	app.Key("delete")
	if _, ok := s.Span("standup"); ok {
		t.Fatal("delete left the span")
	}
	contract.Announced(t, app, "Moved standup.", "Removed standup.")

	// A disabled span takes no keys.
	app.Focus("id:locked")
	app.Key("down")
	if got, _ := s.Span("locked"); got.Start != 9 {
		t.Fatalf("locked moved: %v", got)
	}

	// Update and Remove report imperative.
	app.Post(func() {
		s.Update(booking{Key: "lunch", Track: "A", Start: 9, End: 9.25})
		s.Remove("locked")
	})
	app.Settle()
	if got, _ := s.Span("lunch"); got.Start != 9 || got.End != 9.5 {
		t.Fatalf("update keeps MinSize: %v", got)
	}
	want := []string{"create:trackPress", "move:moveKey", "move:moveKey", "resize:resizeKey", "move:moveKey", "remove:keyboard", "update:imperative", "remove:imperative"}
	if got := reasonsOf(*changes); !slices.Equal(got, want) {
		t.Fatalf("changes %v", got)
	}
}

func TestStackSpansAndIsSpanFree(t *testing.T) {
	spans := []booking{
		{Key: "a", Start: 9, End: 11}, {Key: "b", Start: 10, End: 12}, {Key: "c", Start: 11, End: 13},
		{Key: "d", Start: 14, End: 15},
	}
	got := behavior.StackSpans(spans)
	want := map[string]behavior.SpanLane{"a": {Lane: 0, Lanes: 2}, "b": {Lane: 1, Lanes: 2}, "c": {Lane: 0, Lanes: 2}, "d": {Lane: 0, Lanes: 1}}
	if !maps.Equal(got, want) {
		t.Fatalf("lanes %v", got)
	}
	if !behavior.IsSpanFree(spans, booking{Key: "x", Start: 13, End: 14}) {
		t.Fatal("touching spans overlap")
	}
	if behavior.IsSpanFree(spans, booking{Key: "x", Start: 12.5, End: 14}) {
		t.Fatal("overlap not found")
	}
	if !behavior.IsSpanFree(spans, booking{Key: "x", Track: "other", Start: 9, End: 15}) {
		t.Fatal("other tracks overlap")
	}
}
