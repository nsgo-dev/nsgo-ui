package carousel_test

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/carousel"
	"github.com/oneo-me/nsgo-ui/contract"
)

func TestCarouselSlotsAndStates(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		var slides, indicators []core.Node
		for i := range 3 {
			slides = append(slides, carousel.Item{View: probe.Bind(core.View{TestID: fmt.Sprintf("slide-%d", i), Style: core.Style{Height: core.Pt(100)}})})
			indicators = append(indicators, carousel.Indicator{Page: i, View: probe.Bind(core.View{TestID: fmt.Sprintf("ind-%d", i), Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}})})
		}
		button := func(id string) core.View {
			return probe.Bind(core.View{TestID: id, Style: core.Style{Width: core.Pt(40), Height: core.Pt(24)}})
		}
		return carousel.Root{View: probe.Bind(core.View{TestID: "root", Label: "Featured", Style: core.Style{Width: core.Pt(300)}, Children: []core.Node{
			carousel.Viewport{View: probe.Bind(core.View{TestID: "viewport", Style: core.Style{Width: core.Pt(300), Height: core.Pt(100)}, Children: []core.Node{
				// base's scroll view takes no class function, so the probe
				// cannot bind it: its slot shows through a fixed class.
				carousel.Content{View: core.View{TestID: "content", Class: "[&[data-slot=carousel-content]]:opacity-5", Children: slides}},
			}})},
			carousel.Previous{View: button("prev")},
			carousel.Next{View: button("next")},
			carousel.PlayToggle{View: button("play")},
			carousel.IndicatorGroup{View: probe.Bind(core.View{TestID: "group", Style: core.Style{Direction: core.Row}, Children: indicators})},
		}})}
	}, contract.Desktop)
	app.Settle()

	horizontal := "orientation=horizontal"
	probe.CheckData(t, app, "id:root", []string{"slot=carousel", horizontal, "can-next"}, "can-previous", "playing")
	probe.CheckData(t, app, "id:viewport", []string{"slot=carousel-viewport", horizontal})
	if o := app.FindMounted("id:content").Style.Opacity; o != 0.05 {
		t.Errorf("id:content: data-slot=carousel-content is not shown (opacity %v)", o)
	}
	probe.CheckData(t, app, "id:slide-0", []string{"slot=carousel-item", horizontal, "active", "selected"}, "inert")
	probe.CheckData(t, app, "id:slide-1", []string{"inert"}, "active", "selected")
	probe.CheckData(t, app, "id:prev", []string{"slot=carousel-previous", horizontal, "disabled"})
	probe.CheckData(t, app, "id:next", []string{"slot=carousel-next"}, "disabled")
	probe.CheckData(t, app, "id:play", []string{"slot=carousel-play-toggle"}, "playing")
	probe.CheckData(t, app, "id:group", []string{"slot=carousel-indicator-group", horizontal})
	probe.CheckData(t, app, "id:ind-0", []string{"slot=carousel-indicator", "selected"})
	if v := app.Find("id:slide-0"); v.Props.Role != core.RoleGroup || v.Props.Label != "1 of 3" {
		t.Fatalf("an Item, a base.CarouselItem, has role %v and label %q", v.Props.Role, v.Props.Label)
	}
	if v := app.Find("id:ind-1"); v.Props.Role != core.RoleTab {
		t.Fatalf("an Indicator, a base.Button, has role %v", v.Props.Role)
	}

	app.Press("id:next")
	app.Settle()
	probe.CheckData(t, app, "id:slide-1", []string{"active", "selected"})
	probe.CheckData(t, app, "id:prev", nil, "disabled")
	probe.CheckData(t, app, "id:ind-1", []string{"selected"})
	app.Press("id:play")
	probe.CheckData(t, app, "id:play", []string{"playing"})
}
