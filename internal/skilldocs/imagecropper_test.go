package skilldocs

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/imagecropper"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	crop "github.com/nsgo-dev/nsgo-ui/pkg/value/image"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// PhotoCropper crops a photo to a square, round for a profile picture,
// and saves it as a 256-pixel PNG each time a change ends.
func PhotoCropper(cx *core.Scope, photo image.Image, saved *[]byte) core.Node {
	ctl := imagecropper.NewController()
	var handles []core.Node
	for _, h := range []behavior.ResizeHandle{behavior.ResizeNW, behavior.ResizeNE, behavior.ResizeSE, behavior.ResizeSW} {
		handles = append(handles, imagecropper.Handle{Position: h, View: core.View{TestID: "h-" + h.String(),
			Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), Background: core.RGB(0xffffff)}}})
	}
	return imagecropper.Root{
		ImageSize: photo.Bounds().Size(), AspectRatio: 1, Shape: crop.Circle, MinWidth: 64, MinHeight: 64,
		Controller: ctl,
		OnCropCommit: func(_ crop.Region, _ *primitive.Details) {
			*saved, _ = ctl.CropImage(photo, crop.CropOptions{Width: 256})
		},
		View: core.View{Label: "Profile photo", Children: []core.Node{
			imagecropper.Viewport{View: core.View{Style: core.Style{Width: core.Pt(320), Height: core.Pt(240)}, Children: []core.Node{
				imagecropper.Image{View: core.Image{Source: core.ImageSource{Pixels: rgba(photo)}}},
				imagecropper.Selection{View: core.View{TestID: "crop", Class: "[&[data-shape=circle]]:rounded-full",
					Style: core.Style{BorderWidth: 1, BorderColor: core.RGB(0xffffff)},
					Children: append([]core.Node{
						imagecropper.Grid{Line: core.View{Style: core.Style{Background: core.RGBA(0xffffff, 0.5)}}},
					}, handles...)}},
			}}},
			imagecropper.Zoom{View: core.View{Children: text("+")}},
			imagecropper.Zoom{Out: true, View: core.View{Children: text("−")}},
			imagecropper.Rotate{View: core.View{TestID: "rotate", Children: text("Rotate")}},
			imagecropper.Flip{View: core.View{Children: text("Flip")}},
		}},
	}
}

func rgba(img image.Image) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out
}

func TestPhotoCropper(t *testing.T) {
	var saved []byte
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return PhotoCropper(cx, image.NewRGBA(image.Rect(0, 0, 640, 480)), &saved)
	}, contract.Desktop)
	app.Focus("id:crop")
	app.Key("shift+left")
	if saved == nil {
		t.Fatal("no crop saved after a key")
	}
	img, err := png.Decode(bytes.NewReader(saved))
	if err != nil || img.Bounds().Dx() != 256 {
		t.Fatalf("saved %v %v", img, err)
	}
	app.Focus("id:h-se")
	app.Key("home")
	contract.Drag(app, "id:crop", contract.By(core.Point{X: 40, Y: 40}))
	if got := app.Find("id:crop").Props.Value.Text; got != "Crop 64 by 64 at 150, 80" {
		t.Fatalf("crop %q", got)
	}
	app.Press("id:rotate")
	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{Selector: "id:crop"})
}
