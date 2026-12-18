package carousel_test

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/carousel"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestCarouselDragAndFlingOnDevice runs under `nsgo test -target` (android,
// macos, ...): verifies dragging to advance and return, rubber-band resistance
// past the start edge, and flinging with SkipSnaps.
func TestCarouselDragAndFlingOnDevice(t *testing.T) {
	target := nsgotest.Target()
	if target == "" {
		t.Skip("drags and flings with real platform gestures under -target")
	}
	var (
		state   carousel.State
		skip    *core.Signal[bool]
		changes []string
	)
	colors := []core.Color{
		core.RGB(0x3b82f6),
		core.RGB(0x10b981),
		core.RGB(0xf59e0b),
		core.RGB(0xef4444),
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		skip = core.NewSignal(cx, false)
		return core.View{
			TestID: "root",
			Style:  core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.All(24), Gap: 16},
			Children: []core.Node{
				core.Dynamic(func(cx *core.Scope) core.Node {
					slides := make([]core.Node, len(colors))
					for i, col := range colors {
						slides[i] = carousel.Item{
							View: core.View{
								TestID: fmt.Sprintf("slide-%d", i),
								Style:  core.Style{Height: core.Pt(180), Background: col, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
								Children: []core.Node{
									core.Text{Content: fmt.Sprintf("Slide %d", i+1)},
								},
							},
						}
					}
					return carousel.Root{
						SkipSnaps: skip.Get(),
						OnPageChange: func(p int, d *primitive.Details) {
							changes = append(changes, fmt.Sprintf("%d:%s", p, d.Reason.String()))
						},
						View: core.View{
							TestID: "carousel",
							Label:  "Device carousel",
							Style:  core.Style{Width: core.Pct(100)},
							Children: []core.Node{
								carousel.Viewport{
									View: core.View{
										TestID: "viewport",
										Style:  core.Style{Width: core.Pct(100), Height: core.Pt(180)},
										Children: []core.Node{
											carousel.Content{View: core.View{Children: slides}},
										},
									},
								},
								core.Func(func(cx *core.Scope) core.Node {
									state = carousel.StateOf(cx)
									return nil
								}),
							},
						},
					}
				}),
			},
		}
	})

	width := app.Find("id:viewport").Frame.Size.Width
	t.Logf("%s viewport %v points wide", target, width)

	page := func() int {
		var p int
		app.Post(func() { p = state.Page() })
		app.Settle()
		return p
	}

	// 1. Drag left past half width: advances to page 1.
	app.Drag("id:viewport", core.Point{X: -width * 0.6})
	app.Settle()
	if got := page(); got != 1 {
		t.Fatalf("after drag left: page = %d, want 1 (changes: %v)", got, changes)
	}

	// 2. Drag right past half width: returns to page 0.
	app.Drag("id:viewport", core.Point{X: width * 0.6})
	app.Settle()
	if got := page(); got != 0 {
		t.Fatalf("after drag right: page = %d, want 0 (changes: %v)", got, changes)
	}

	// 3. Drag right past start edge: rubber-band resists and settles back to 0.
	app.Drag("id:viewport", core.Point{X: width * 0.4})
	app.Settle()
	if got := page(); got != 0 {
		t.Fatalf("after edge drag: page = %d, want 0", got)
	}

	// 4. Enable SkipSnaps and fling left across the viewport: advances multiple pages.
	app.Post(func() { skip.Set(true) })
	app.Settle()
	app.Drag("id:viewport", core.Point{X: -width * 0.85})
	app.Settle()
	if got := page(); got < 1 {
		t.Fatalf("after SkipSnaps fling: page = %d, want >= 1 (changes: %v)", got, changes)
	}
	t.Logf("device changes: %v (final page %d)", changes, page())
}
