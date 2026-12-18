package main

import (
	stdimage "image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/imagecropper"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/image"
	"github.com/nsgo-dev/nsgo/core"
)

// croppersSection showcases imagecropper: a box to crop a picture at a
// chosen aspect ratio with a preview of the result, and a round frame
// that pans and zooms a profile picture under it.
func croppersSection(t theme) core.Node {
	return agent.Section{
		Label: "Image croppers",
		Style: t.card(),
		Children: []core.Node{
			title("Image croppers"),
			core.Func(croppers),
		},
	}
}

// landscape draws a 480 by 320 picture: a sky, a sun and hills, with a
// grid of dots so moves are easy to follow.
func landscape() *stdimage.RGBA {
	const w, h = 480, 320
	img := stdimage.NewRGBA(stdimage.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{R: uint8(90 + y/4), G: uint8(150 + y/5), B: 230, A: 255}
			if math.Hypot(float64(x-340), float64(y-90)) < 40 {
				c = color.RGBA{R: 250, G: 200, B: 60, A: 255}
			}
			if float64(y) > 220+30*math.Sin(float64(x)/50) {
				c = color.RGBA{R: 60, G: uint8(140 + y/8), B: 70, A: 255}
			}
			if x%40 == 20 && y%40 == 20 {
				c = color.RGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

var aspects = []struct {
	label string
	ratio float64
}{{"Free", 0}, {"1:1", 1}, {"16:9", 16.0 / 9}}

func croppers(cx *core.Scope) core.Node {
	t := newTheme(cx)
	pic := landscape()
	src := core.ImageSource{Pixels: pic, Size: core.Size{Width: 480, Height: 320}}
	size := pic.Bounds().Size()

	aspect := core.NewSignal(cx, 0)
	ctl := imagecropper.NewController()
	last := core.NewSignal(cx, "")
	preview := core.NewSignalFunc(cx, core.ImageSource{}, func(a, b core.ImageSource) bool { return false })
	render := func() {
		data, err := ctl.CropImage(pic, image.CropOptions{Width: 120})
		if err == nil {
			preview.Set(core.ImageSource{Data: data})
		}
	}
	cx.Post(render)

	handle := core.Style{Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 6, Background: t.Accent(),
		BorderWidth: 2, BorderColor: core.RGB(0xffffff), FocusVisible: &core.Style{BorderColor: t.Text()}}
	var handles []core.Node
	for _, h := range []behavior.ResizeHandle{behavior.ResizeNW, behavior.ResizeN, behavior.ResizeNE, behavior.ResizeE,
		behavior.ResizeSE, behavior.ResizeS, behavior.ResizeSW, behavior.ResizeW} {
		handles = append(handles, imagecropper.Handle{Position: h, View: core.View{TestID: "crop-h-" + h.String(), Style: handle}})
	}
	line := core.View{Style: core.Style{Background: core.RGBA(0xffffff, 0.5)}}
	selection := func(id string, extra ...core.Node) core.Node {
		return imagecropper.Selection{View: core.View{TestID: id,
			Style: core.Style{BorderWidth: 1, BorderColor: core.RGB(0xffffff), FocusVisible: &core.Style{BorderColor: t.Accent(), BorderWidth: 2}},
			Class: "[&[data-shape=circle]]:rounded-full",
			Children: append([]core.Node{
				imagecropper.Grid{Line: line},
			}, extra...)}}
	}
	viewport := func(id string, children ...core.Node) core.Node {
		return imagecropper.Viewport{View: core.View{TestID: id,
			Style:    core.Style{Width: core.Pt(360), Height: core.Pt(240), CornerRadius: 8, Background: core.RGB(0x202020)},
			Children: append([]core.Node{imagecropper.Image{View: core.Image{Source: src}}}, children...)}}
	}
	tools := func(prefix string) core.Node {
		b := func(id string) core.View { return core.View{TestID: prefix + id, Style: t.control()} }
		label := func(v core.View, s string) core.View { v.Children = text(s); return v }
		return core.View{Style: core.Style{Direction: core.Row, Gap: 6, Wrap: core.Wrap}, Children: []core.Node{
			imagecropper.Zoom{View: label(b("zoom-in"), "+")},
			imagecropper.Zoom{Out: true, View: label(b("zoom-out"), "−")},
			imagecropper.Rotate{CounterClockwise: true, View: label(b("rotate-left"), "⟲")},
			imagecropper.Rotate{View: label(b("rotate"), "⟳")},
			imagecropper.Flip{View: label(b("flip"), "⇋")},
			imagecropper.Flip{Vertical: true, View: label(b("flip-v"), "⇵")},
		}}
	}

	var aspectButtons []core.Node
	for i, a := range aspects {
		aspectButtons = append(aspectButtons, core.View{TestID: "aspect-" + a.label, Role: core.RoleButton, Label: a.label,
			Style: t.control(), Selected: func() bool { return aspect.Get() == i },
			OnPress: func(core.PressEvent) {
				// The cropper mounts again with the new ratio.
				aspect.Set(i)
				cx.Post(render)
			},
			Children: text(a.label)})
	}

	// mounts counts the box croppers mounted, so what reads the
	// controller reads the one mounted last.
	mounts := core.NewSignal(cx, 0)
	box := core.Dynamic(func(cx *core.Scope) core.Node {
		a := aspects[aspect.Get()].ratio
		cx.Post(func() { mounts.Set(mounts.GetUntracked() + 1) })
		return imagecropper.Root{
			ImageSize: size, AspectRatio: a, MinWidth: 40, MinHeight: 40, Controller: ctl,
			OnCropCommit: func(c image.Region, d *primitive.Details) {
				last.Set(d.Reason.String())
				render()
			},
			View: core.View{TestID: "cropper", Label: "Landscape", Style: core.Style{Gap: 8}, Children: []core.Node{
				viewport("crop-viewport", selection("crop-selection", handles...)),
				tools("crop-"),
			}},
		}
	})

	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: aspectButtons},
		core.View{Style: core.Style{Direction: core.Row, Gap: 16, Wrap: core.Wrap}, Children: []core.Node{
			box,
			core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
				core.Image{TestID: "crop-preview", SourceFunc: preview.Get, Label: "Preview", ResizeMode: core.Contain,
					Style: core.Style{Width: core.Pt(120), Height: core.Pt(120)}},
				core.Text{TestID: "crop-text", Style: t.caption(), ContentFunc: func() string {
					mounts.Get()
					return imagecropper.CropText(ctl.Crop())
				}},
				core.Text{TestID: "crop-last", Style: t.caption(), ContentFunc: func() string { return "Last commit: " + last.Get() }},
			}},
		}},
		imagecropper.Root{
			ImageSize: size, Mode: imagecropper.ModeFrame, AspectRatio: 1, Shape: image.Circle, MaxZoom: 6, Padding: 30,
			View: core.View{TestID: "avatar-cropper", Label: "Profile picture", Style: core.Style{Gap: 8}, Children: []core.Node{
				viewport("avatar-viewport", selection("avatar-selection")),
				tools("avatar-"),
			}},
		},
	}}
}
