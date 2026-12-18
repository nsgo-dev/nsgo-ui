package carousel_test

import (
	"context"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/carousel"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type fixture struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	ctl     *carousel.Controller
	state   carousel.State
	reasons []string
	sources []agent.ChangeSource
	commits []int
	deny    bool
}

func start(t *testing.T, root carousel.Root, count int) *fixture {
	t.Helper()
	f := &fixture{ctl: carousel.NewController()}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.bridge = agent.New(cx, agent.Options{})
		root.Controller = f.ctl
		if root.OnPageChange == nil {
			root.OnPageChange = func(_ int, d *primitive.Details) {
				f.reasons = append(f.reasons, d.Reason.String())
				f.sources = append(f.sources, d.Source)
				if f.deny {
					d.Cancel()
				}
			}
		}
		if root.OnPageCommit == nil {
			root.OnPageCommit = func(p int, _ *primitive.Details) {
				f.commits = append(f.commits, p)
			}
		}

		slides := make([]core.Node, count)
		indicators := make([]core.Node, count)
		for i := range count {
			idx := i
			slideStyle := core.Style{Height: core.Pt(120)}
			if root.SlidesPerPage == carousel.SlidesPerPageAuto {
				slideStyle.Width = core.Pt(core.Points(120 + (idx%2)*60))
			}
			slides[i] = carousel.Item{
				View: core.View{
					TestID: fmt.Sprintf("slide-%d", i),
					Style:  slideStyle,
					Children: []core.Node{
						core.Text{Content: fmt.Sprintf("Slide %d", i+1)},
					},
				},
			}
			indicators[i] = carousel.Indicator{
				Page: i,
				View: core.View{
					TestID: fmt.Sprintf("ind-%d", i),
					Style:  core.Style{Width: core.Pt(20), Height: core.Pt(20)},
				},
			}
		}

		root.View = core.View{
			TestID: "carousel",
			Label:  "Featured",
			Style:  core.Style{Width: core.Pt(300)},
			Children: []core.Node{
				carousel.Viewport{
					View: core.View{
						TestID: "viewport",
						Style:  core.Style{Width: core.Pt(300), Height: core.Pt(120)},
						Children: []core.Node{
							carousel.Content{
								View: core.View{
									TestID:   "content",
									Children: slides,
								},
							},
						},
					},
				},
				carousel.Previous{View: core.View{TestID: "prev", Style: core.Style{Width: core.Pt(40), Height: core.Pt(24)}}},
				carousel.Next{View: core.View{TestID: "next", Style: core.Style{Width: core.Pt(40), Height: core.Pt(24)}}},
				carousel.PlayToggle{View: core.View{TestID: "play", Style: core.Style{Width: core.Pt(40), Height: core.Pt(24)}}},
				carousel.IndicatorGroup{
					View: core.View{
						TestID:   "indicators",
						Style:    core.Style{Direction: core.Row},
						Children: indicators,
					},
				},
				core.Func(func(cx *core.Scope) core.Node {
					f.state = carousel.StateOf(cx)
					return nil
				}),
			},
		}
		return core.View{
			Children: []core.Node{
				core.View{
					TestID:       "outside",
					Role:         core.RoleButton,
					Label:        "Outside",
					Style:        core.Style{Width: core.Pt(60), Height: core.Pt(24)},
					OnPress:      func(core.PressEvent) {},
					OnMouseEnter: func(core.MouseEvent) {},
				},
				root,
			},
		}
	}, contract.Desktop)
	return f
}

func (f *fixture) read(fn func(s carousel.State)) {
	f.app.Post(func() { fn(f.state) })
	f.app.Settle()
}

func TestCarouselPatternAndRTL(t *testing.T) {
	f := start(t, carousel.Root{Autoplay: false}, 4)
	contract.CheckPattern(t, f.app, contract.PatternCarousel, contract.PatternOptions{
		Selector: "id:carousel",
		Previous: "id:prev",
		Next:     "id:next",
		Trigger:  "id:play",
		Content:  "id:indicators",
		Items:    []string{"id:slide-0", "id:slide-1", "id:slide-2", "id:slide-3"},
		SubItems: []string{"id:ind-0", "id:ind-1", "id:ind-2", "id:ind-3"},
	})

	contract.CheckRTL(t, f.app, contract.PatternOptions{
		Selector: "id:indicators",
		Items:    []string{"id:ind-0", "id:ind-1", "id:ind-2", "id:ind-3"},
	})
}

func TestCarouselLoopSlidesPerPageAlignAndProgress(t *testing.T) {
	// Loop wraps from first to last and last to first.
	f := start(t, carousel.Root{Loop: true}, 3)
	f.app.Press("id:prev")
	f.read(func(s carousel.State) {
		if s.Page() != 2 {
			t.Fatalf("loop prev from 0 = %d, want 2", s.Page())
		}
	})
	f.app.Press("id:next")
	f.read(func(s carousel.State) {
		if s.Page() != 0 {
			t.Fatalf("loop next from 2 = %d, want 0", s.Page())
		}
	})

	// Progress follows the offset: in a seamless loop, its share of a
	// period of the three slides.
	f.app.Press("id:next")
	f.app.Advance(500 * time.Millisecond)
	f.read(func(s carousel.State) {
		if math.Abs(s.Progress()-1.0/3) > 0.01 {
			t.Fatalf("progress on the second of three looping slides = %v, want ~1/3", s.Progress())
		}
	})

	// SlidesPerPage=2 with 4 slides moves two slides a page: 2 pages,
	// showing 2 slides at a time.
	f2 := start(t, carousel.Root{SlidesPerPage: 2, Align: carousel.AlignStart}, 4)
	f2.read(func(s carousel.State) {
		if s.PageCount() != 2 {
			t.Fatalf("SlidesPerPage=2 pageCount = %d, want 2", s.PageCount())
		}
	})
	if f2.app.Find("id:slide-0").Props.ElementsHidden || f2.app.Find("id:slide-1").Props.ElementsHidden {
		t.Fatal("slides 0 and 1 should both be visible with SlidesPerPage=2")
	}
	if !f2.app.FindMounted("id:slide-2").Props.ElementsHidden {
		t.Fatal("slide 2 should be inert on page 0")
	}
	f2.app.Press("id:next")
	f2.app.Advance(time.Second)
	if x := f2.app.Find("id:content").Offset.X; x != 300 {
		t.Fatalf("the second page rests at %v, want 300", x)
	}
	if f2.app.FindMounted("id:slide-2").Props.ElementsHidden || !f2.app.FindMounted("id:slide-1").Props.ElementsHidden {
		t.Fatal("the second page shows slides 2 and 3")
	}

	// SlidesPerPageAuto measures each slide's own width.
	fAuto := start(t, carousel.Root{SlidesPerPage: carousel.SlidesPerPageAuto, Align: carousel.AlignCenter}, 4)
	fAuto.read(func(s carousel.State) {
		if s.PageCount() < 2 {
			t.Fatalf("SlidesPerPageAuto pageCount = %d, want >= 2", s.PageCount())
		}
	})
}

func TestCarouselDragFlingSkipSnapsAndDragFree(t *testing.T) {
	// A drag let go past half a page rests on the next one.
	f := start(t, carousel.Root{}, 4)
	f.app.DragScroll("id:content", core.Point{X: 180}, 0)
	f.app.Advance(500 * time.Millisecond)
	f.read(func(s carousel.State) {
		if s.Page() != 1 || s.Offset() != 300 {
			t.Fatalf("drag left page = %d at %v, want 1 at 300", s.Page(), s.Offset())
		}
	})
	if !slices.Contains(f.reasons, behavior.ReasonDrag.String()) {
		t.Fatalf("reasons = %v, want drag", f.reasons)
	}
	if f.app.FindMounted("id:slide-1").Props.ElementsHidden || !f.app.FindMounted("id:slide-0").Props.ElementsHidden {
		t.Fatal("after the drag slide 1 shows and slide 0 is inert")
	}

	// A drag the app cancels goes back to the page shown.
	f.deny = true
	f.app.DragScroll("id:content", core.Point{X: 500}, 0)
	f.app.Advance(time.Second)
	f.read(func(s carousel.State) {
		if s.Page() != 1 || f.app.Find("id:content").Offset.X != 300 {
			t.Fatalf("a canceled drag left page %d at %v, want 1 at 300", s.Page(), f.app.Find("id:content").Offset.X)
		}
	})

	// A drag past the start edge stays on the first page.
	fEdge := start(t, carousel.Root{}, 3)
	fEdge.app.DragScroll("id:content", core.Point{X: -120}, 0)
	fEdge.app.Advance(500 * time.Millisecond)
	fEdge.read(func(s carousel.State) {
		if s.Page() != 0 || math.Abs(float64(s.Offset())) > 1 {
			t.Fatalf("edge drag settle: page=%d offset=%v", s.Page(), s.Offset())
		}
	})

	// DragFree rests where the drag lets go, the nearest page selected.
	fFree := start(t, carousel.Root{DragFree: true}, 4)
	fFree.app.DragScroll("id:content", core.Point{X: 80}, 0)
	fFree.app.Advance(500 * time.Millisecond)
	fFree.read(func(s carousel.State) {
		if s.Offset() != 80 || s.Page() != 0 {
			t.Fatalf("DragFree rests at %v on page %d, want 80 on 0", s.Offset(), s.Page())
		}
	})
	if fFree.app.FindMounted("id:slide-1").Props.ElementsHidden {
		t.Fatal("the slide a free drag brought partly in view is inert")
	}

	// SkipSnaps lets a fast fling carry past page 1.
	fSkip := start(t, carousel.Root{SkipSnaps: true}, 4)
	fSkip.app.DragScroll("id:content", core.Point{X: 40}, 3000)
	fSkip.app.Advance(500 * time.Millisecond)
	fSkip.read(func(s carousel.State) {
		if s.Page() < 2 {
			t.Fatalf("SkipSnaps page = %d, want >= 2", s.Page())
		}
	})
}

func TestCarouselAutoplayPausesAndReducedMotion(t *testing.T) {
	f := start(t, carousel.Root{
		Autoplay:         true,
		AutoplayInterval: 500 * time.Millisecond,
		Loop:             true,
	}, 3)

	// Advances automatically after interval.
	f.app.Advance(550 * time.Millisecond)
	f.read(func(s carousel.State) {
		if s.Page() != 1 {
			t.Fatalf("autoplay after 550ms: page = %d, want 1", s.Page())
		}
	})
	if !slices.Contains(f.reasons, carousel.ReasonAutoplay.String()) {
		t.Fatalf("reasons = %v, want autoplay", f.reasons)
	}

	// Pause on hover.
	f.app.Hover("id:carousel")
	f.read(func(s carousel.State) {
		if !s.Paused() || s.Autoplaying() {
			t.Fatal("autoplay should pause on hover")
		}
	})
	f.app.Advance(1000 * time.Millisecond)
	f.read(func(s carousel.State) {
		if s.Page() != 1 {
			t.Fatalf("page advanced while hovered: %d", s.Page())
		}
	})
	f.app.Hover("id:outside")

	// Pause on focus inside carousel.
	f.app.Focus("id:next")
	f.read(func(s carousel.State) {
		if !s.Paused() {
			t.Fatal("autoplay should pause while focused inside")
		}
	})
	f.app.Advance(1000 * time.Millisecond)
	f.read(func(s carousel.State) {
		if s.Page() != 1 {
			t.Fatalf("page advanced while focused: %d", s.Page())
		}
	})
	f.app.Focus("id:outside")

	// Pause when window is inactive/hidden.
	f.app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleInactive})
	f.read(func(s carousel.State) {
		if !s.Paused() {
			t.Fatal("autoplay should pause when window is inactive")
		}
	})
	f.app.Advance(1000 * time.Millisecond)
	f.read(func(s carousel.State) {
		if s.Page() != 1 {
			t.Fatalf("page advanced while window inactive: %d", s.Page())
		}
	})

	// No autoplay under reduced motion.
	f.app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, ReduceMotion: true})
	f.read(func(s carousel.State) {
		if !s.Paused() || s.Autoplaying() {
			t.Fatal("autoplay must not run under reduced motion")
		}
	})
	f.app.Advance(1000 * time.Millisecond)
	f.read(func(s carousel.State) {
		if s.Page() != 1 {
			t.Fatalf("page advanced under reduced motion: %d", s.Page())
		}
	})

	// Restoring active + normal motion resumes autoplay.
	f.app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive})
	f.app.Advance(550 * time.Millisecond)
	f.read(func(s carousel.State) {
		if s.Page() != 2 {
			t.Fatalf("autoplay did not resume: page = %d, want 2", s.Page())
		}
	})
}

func TestCarouselControlledCancelAndAgent(t *testing.T) {
	var pageSig *core.Signal[int]
	var bridge *agent.Bridge
	deny := false

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		pageSig = core.NewSignal(cx, 0)
		return carousel.Root{
			Page: pageSig.Get,
			OnPageChange: func(next int, d *primitive.Details) {
				if deny {
					d.Cancel()
					return
				}
				pageSig.Set(next)
			},
			View: core.View{
				TestID: "carousel",
				Label:  "Gallery",
				Style:  core.Style{Width: core.Pt(300)},
				Children: []core.Node{
					carousel.Viewport{
						View: core.View{
							Style: core.Style{Width: core.Pt(300), Height: core.Pt(100)},
							Children: []core.Node{
								carousel.Content{
									View: core.View{
										Children: []core.Node{
											carousel.Item{View: core.View{TestID: "s0", Label: "One", Style: core.Style{Height: core.Pt(100)}}},
											carousel.Item{View: core.View{TestID: "s1", Label: "Two", Style: core.Style{Height: core.Pt(100)}}},
											carousel.Item{View: core.View{TestID: "s2", Label: "Three", Style: core.Style{Height: core.Pt(100)}}},
										},
									},
								},
							},
						},
					},
					carousel.Next{View: core.View{TestID: "next"}},
				},
			},
		}
	}, contract.Desktop)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{
				Ref:     "Gallery",
				Kind:    "carousel",
				Actions: []string{"setPage", "next", "previous", "play", "pause", "togglePlay"},
				Items:   []string{"0", "1", "2"},
				State:   map[string]any{"page": 0, "pageCount": 3, "slideCount": 3, "playing": false},
			},
		},
	})

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Gallery", Action: "setPage", Args: []any{2}}})
		if !res.OK {
			t.Fatalf("agent setPage failed: %+v", res.Error)
		}
	})
	app.Settle()
	app.Post(func() {
		if pageSig.Get() != 2 {
			t.Fatalf("page after agent setPage = %d, want 2", pageSig.Get())
		}
	})
	app.Settle()

	deny = true
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Gallery", Action: "previous"}})
		if res.OK {
			t.Fatal("canceled agent previous should fail")
		}
	})
	app.Settle()
}

// TestCarouselDisabled keeps the user from moving a disabled carousel:
// its content does not scroll and its buttons are disabled.
func TestCarouselDisabled(t *testing.T) {
	f := start(t, carousel.Root{Disabled: func() bool { return true }}, 3)
	f.app.DragScroll("id:content", core.Point{X: 300}, 0)
	f.app.Advance(time.Second)
	f.read(func(s carousel.State) {
		if s.Page() != 0 || s.Offset() != 0 {
			t.Fatalf("a disabled carousel moved to page %d at %v", s.Page(), s.Offset())
		}
	})
	if f.app.Enabled("id:next") {
		t.Fatal("Next is enabled in a disabled carousel")
	}
}

// TestCarouselRootKeys moves a focused Root with the arrows, mirrored right
// to left, and Home and End.
func TestCarouselRootKeys(t *testing.T) {
	f := start(t, carousel.Root{}, 4)
	page := func(want int, after string) {
		t.Helper()
		f.read(func(s carousel.State) {
			if s.Page() != want {
				t.Fatalf("page after %s = %d, want %d", after, s.Page(), want)
			}
		})
	}
	f.app.Focus("id:carousel")
	f.app.Key("right")
	page(1, "Right")
	f.app.Key("end")
	page(3, "End")
	f.app.Key("left")
	page(2, "Left")
	f.app.Key("home")
	page(0, "Home")
	if f.reasons[len(f.reasons)-1] != behavior.ReasonKeyboard.String() {
		t.Fatalf("reasons = %v, want keyboard", f.reasons)
	}

	f.app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, RTL: true})
	f.app.Focus("id:carousel")
	f.app.Key("left")
	page(1, "Left right to left")
}
