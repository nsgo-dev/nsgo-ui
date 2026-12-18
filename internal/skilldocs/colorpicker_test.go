package skilldocs

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/colorpicker"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/color"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// BrandColorPicker is a color picker with 2D area, hue slider, swatch, inputs,
// eye dropper and preset swatches.
func BrandColorPicker(cx *core.Scope) core.Node {
	ctl := colorpicker.NewController()
	return colorpicker.Root{
		Space:        color.HSV,
		Format:       colorpicker.FormatHex,
		Gamut:        color.SRGB,
		DefaultValue: color.New(color.HSV, 217, 76, 96),
		Controller:   ctl,
		Name:         "brand",
		View: core.View{Label: "Brand color", Children: []core.Node{
			colorpicker.Area{View: core.View{TestID: "area", Style: core.Style{Width: core.Pt(220), Height: core.Pt(140)}, Children: []core.Node{
				colorpicker.AreaThumb{View: core.View{TestID: "area-thumb", Style: core.Style{Width: core.Pt(12), Height: core.Pt(12)}}},
			}}},
			colorpicker.Slider{Channel: colorpicker.ChannelHue, View: core.View{TestID: "hue", Style: core.Style{Width: core.Pt(220), Height: core.Pt(16)}, Children: []core.Node{
				colorpicker.SliderThumb{View: core.View{TestID: "hue-thumb", Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}}},
			}}},
			colorpicker.Swatch{View: core.View{TestID: "swatch", Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}}},
			colorpicker.Input{View: core.Input{TestID: "input"}},
			colorpicker.ChannelInput{Channel: colorpicker.ChannelAlpha, View: core.Input{TestID: "alpha"}},
			colorpicker.EyeDropper{View: core.View{TestID: "dropper", Children: text("Pick")}},
			colorpicker.Swatches{View: core.View{TestID: "swatches", Children: []core.Node{
				colorpicker.SwatchItem{Value: color.New(color.SRGB, 1, 0, 0), View: core.View{TestID: "sw-red", Label: "Red", Style: core.Style{Width: core.Pt(24), Height: core.Pt(24)}}},
			}}},
		}},
	}
}

func TestBrandColorPicker(t *testing.T) {
	app := nsgotest.Start(t, BrandColorPicker, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{Selector: "id:hue-thumb"})
	app.Press("id:sw-red")
	if got := app.Find("id:input").Text; got != "#ff0000" {
		t.Fatalf("swatch pick: %q", got)
	}
}
