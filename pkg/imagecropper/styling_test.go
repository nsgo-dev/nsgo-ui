package imagecropper_test

import (
	stdimage "image"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/imagecropper"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/image"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestImageCropperSlotsStatesAndVars(t *testing.T) {
	var (
		probe       *contract.DataProbe
		aspect, zum func() float64
		ctl         = imagecropper.NewController()
	)
	btn := core.Style{Height: core.Pt(20)}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return imagecropper.Root{AspectRatio: 1.5, Shape: image.Circle, Controller: ctl, View: probe.Bind(core.View{TestID: "root", Label: "Photo", Class: "[&_[data-slot=image-cropper-image]]:opacity-5", Children: []core.Node{
			imagecropper.Viewport{View: probe.Bind(core.View{TestID: "viewport", Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
				imagecropper.Image{View: core.Image{TestID: "image", Source: core.Src("photo.png")}},
				imagecropper.Selection{View: probe.Bind(core.View{TestID: "selection", Children: []core.Node{
					imagecropper.Grid{View: probe.Bind(core.View{TestID: "grid"}), Line: core.View{TestID: "line"}},
					imagecropper.Handle{Position: behavior.ResizeNE, View: probe.Bind(core.View{TestID: "handle", Style: core.Style{Width: core.Pt(10), Height: core.Pt(10)}})},
				}})},
			}})},
			imagecropper.Zoom{View: probe.Bind(core.View{TestID: "zoom", Style: btn})},
			imagecropper.Rotate{View: probe.Bind(core.View{TestID: "rotate", Style: btn})},
			imagecropper.Flip{View: probe.Bind(core.View{TestID: "flip", Style: btn})},
			core.Func(func(cx *core.Scope) core.Node {
				aspect, zum = primitive.Var(cx, "image-cropper-aspect-ratio"), primitive.Var(cx, "image-cropper-zoom")
				return nil
			}),
		}}), ImageSize: stdimage.Pt(400, 300)}
	}, contract.Desktop, nsgotest.Size(600, 500))
	app.Settle()

	mode := []string{"mode=box", "shape=circle"}
	probe.CheckData(t, app, "id:root", append([]string{"slot=image-cropper"}, mode...), "box", "circle", "dragging")
	probe.CheckData(t, app, "id:viewport", append([]string{"slot=image-cropper-viewport"}, mode...))
	probe.CheckData(t, app, "id:selection", append([]string{"slot=image-cropper-selection"}, mode...), "disabled")
	probe.CheckData(t, app, "id:grid", append([]string{"slot=image-cropper-grid"}, mode...))
	probe.CheckData(t, app, "id:handle", append([]string{"slot=image-cropper-handle", "position=ne"}, mode...), "ne")
	probe.CheckData(t, app, "id:zoom", []string{"slot=image-cropper-zoom"}, "disabled")
	probe.CheckData(t, app, "id:rotate", []string{"slot=image-cropper-rotate"})
	probe.CheckData(t, app, "id:flip", []string{"slot=image-cropper-flip"}, "pressed")
	// A core.Image shows no part states: the view holding the picture
	// shows the Image's slot.
	if p := app.FindMounted("id:image").Parent; p == nil || p.Style.Opacity != 0.05 {
		t.Error("the view around the Image does not show data-slot=image-cropper-image")
	}
	for _, id := range []string{"id:zoom", "id:rotate", "id:flip"} {
		if v := app.FindMounted(id); v.Props.Role != core.RoleButton {
			t.Fatalf("%s role = %v, want a button", id, v.Props.Role)
		}
	}
	if aspect == nil || zum == nil {
		t.Fatal("the Root provides no image-cropper-aspect-ratio or image-cropper-zoom variable")
	}
	if aspect() != 1.5 || zum() != 1 {
		t.Fatalf("image-cropper-aspect-ratio = %v, image-cropper-zoom = %v; want 1.5 and 1", aspect(), zum())
	}

	app.Press("id:flip")
	app.Settle()
	probe.CheckData(t, app, "id:flip", []string{"pressed"})
	app.Press("id:zoom")
	app.Settle()
	if zum() <= 1 {
		t.Fatalf("image-cropper-zoom = %v after zooming in", zum())
	}
}
