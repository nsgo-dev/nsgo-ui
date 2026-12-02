package scrollarea_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/scrollarea"
)

func TestScrollAreaSlotsAndStates(t *testing.T) {
	var (
		probe                       *contract.DataProbe
		cornerW, cornerH            func() float64
		thumbW, thumbH, hThumbWidth func() float64
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		var rows core.Group
		for range 20 {
			rows = append(rows, core.View{Style: core.Style{Height: core.Pt(50), Width: core.Pt(400)}})
		}
		return scrollarea.Root{Type: scrollarea.TypeAlways, View: probe.Bind(core.View{TestID: "root", Label: "Messages", Style: core.Style{Width: core.Pt(200), Height: core.Pt(200)}, Children: []core.Node{
			scrollarea.Viewport{Both: true, View: core.Scroll{Style: core.Style{Width: core.Pt(200), Height: core.Pt(200)}},
				Children: []core.Node{scrollarea.Content{View: probe.Bind(core.View{TestID: "content", Children: []core.Node{rows}})}}},
			scrollarea.Scrollbar{Orientation: primitive.Vertical, View: probe.Bind(core.View{TestID: "bar", Style: core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(0), Width: core.Pt(10), Height: core.Pt(200)},
				Children: []core.Node{scrollarea.Thumb{View: probe.Bind(core.View{TestID: "thumb", Style: core.Style{Width: core.Pt(10)}, Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						thumbW, thumbH = primitive.Var(cx, "scroll-area-thumb-width"), primitive.Var(cx, "scroll-area-thumb-height")
						return nil
					}),
				}})}}})},
			scrollarea.Scrollbar{View: probe.Bind(core.View{TestID: "hbar", Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(190), Height: core.Pt(8)},
				Children: []core.Node{scrollarea.Thumb{View: probe.Bind(core.View{TestID: "hthumb", Style: core.Style{Height: core.Pt(8)}, Children: []core.Node{
					core.Func(func(cx *core.Scope) core.Node {
						hThumbWidth = primitive.Var(cx, "scroll-area-thumb-width")
						return nil
					}),
				}})}}})},
			scrollarea.Corner{View: probe.Bind(core.View{TestID: "corner", Children: []core.Node{
				core.Func(func(cx *core.Scope) core.Node {
					cornerW, cornerH = primitive.Var(cx, "scroll-area-corner-width"), primitive.Var(cx, "scroll-area-corner-height")
					return nil
				}),
			}})},
			scrollarea.ScrollToEnd{View: probe.Bind(core.View{TestID: "to-end", Style: core.Style{Position: core.Absolute, Bottom: core.Pt(20), Left: core.Pt(20), Width: core.Pt(40), Height: core.Pt(20)}})},
		}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=scroll-area", "overflow-y", "overflow-y-end"}, "overflow-y-start")
	probe.CheckData(t, app, "id:content", []string{"slot=scroll-area-content", "overflow-x"})
	probe.CheckData(t, app, "id:bar", []string{"slot=scroll-area-scrollbar", "orientation=vertical"}, "hidden")
	probe.CheckData(t, app, "id:thumb", []string{"slot=scroll-area-thumb", "orientation=vertical"}, "dragging")
	probe.CheckData(t, app, "id:hbar", []string{"orientation=horizontal"})
	probe.CheckData(t, app, "id:corner", []string{"slot=scroll-area-corner"})
	probe.CheckData(t, app, "id:to-end", []string{"slot=scroll-area-scroll-to-end"})
	if v := app.Find("id:to-end"); v.Props.Role != core.RoleButton || v.Props.Label != "Scroll to end" {
		t.Fatalf("ScrollToEnd, a base.Button, has role %v and label %q", v.Props.Role, v.Props.Label)
	}
	if cornerW == nil || thumbH == nil || hThumbWidth == nil {
		t.Fatal("the scroll-area variables are not provided")
	}
	if cornerW() != 10 || cornerH() != 8 {
		t.Fatalf("scroll-area-corner = %v by %v, want 10 by 8", cornerW(), cornerH())
	}
	// 200 of 1000 points show: the thumb is a fifth of the 200-point bar.
	if thumbW() != 10 || thumbH() != 40 {
		t.Fatalf("vertical scroll-area-thumb = %v by %v, want 10 by 40", thumbW(), thumbH())
	}
	if hThumbWidth() != 95 {
		t.Fatalf("horizontal scroll-area-thumb-width = %v, want 95", hThumbWidth())
	}
}
