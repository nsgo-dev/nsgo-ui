package imagecropper

import (
	"fmt"
	stdimage "image"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/image"
	"github.com/nsgo-dev/nsgo/core"
)

// changed turns the result of a change for reason into an action's error:
// none when it changed or there was nothing to change, the reason it was
// blocked otherwise.
func (r *rootCtx) changed(ok bool, reason behavior.Reason) error {
	if ok {
		return nil
	}
	return primitive.Blocked(r.comp, r.state, reason)
}

func (r *rootCtx) setCrop(c image.Region, reason behavior.Reason) error {
	size := core.Untracked(r.cx, r.size)
	if sameRegion(r.normalize(c, size), r.peek()) {
		return nil
	}
	if r.apply(c, reason) {
		return nil
	}
	if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
		return err
	}
	return primitive.ErrCanceled
}

func (r *rootCtx) actions() {
	const reason = behavior.ReasonImperative
	result := func() any { return cropMap(r.peek()) }
	r.comp.Action("setCrop", func(args []any) (any, error) {
		if len(args) < 4 {
			return nil, fmt.Errorf("setCrop requires x, y, width and height")
		}
		var f [4]float64
		for i := range f {
			v, err := primitive.ArgFloat(args[i:], "setCrop")
			if err != nil {
				return nil, err
			}
			f[i] = v
		}
		c := r.peek()
		c.X, c.Y, c.Width, c.Height = f[0], f[1], f[2], f[3]
		if err := r.setCrop(c, reason); err != nil {
			return nil, err
		}
		return result(), nil
	})
	r.comp.Action("setZoom", func(args []any) (any, error) {
		z, err := primitive.ArgFloat(args, "setZoom")
		if err != nil {
			return nil, err
		}
		if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
			return nil, err
		}
		r.setZoom(z, reason)
		return core.Untracked(r.cx, r.zoom), nil
	})
	r.comp.Action("rotate", func(args []any) (any, error) {
		t := 1.0
		if len(args) > 0 {
			v, err := primitive.ArgFloat(args, "rotate")
			if err != nil {
				return nil, err
			}
			t = v
		}
		if err := r.changed(r.rotate(int(t), reason) || int(t)%4 == 0, reason); err != nil {
			return nil, err
		}
		return result(), nil
	})
	r.comp.Action("flip", func(args []any) (any, error) {
		way := "horizontal"
		if len(args) > 0 {
			s, err := primitive.ArgString(args, "flip")
			if err != nil {
				return nil, err
			}
			way = s
		}
		if way != "horizontal" && way != "vertical" {
			return nil, fmt.Errorf("flip takes %q or %q, not %q", "horizontal", "vertical", way)
		}
		if err := r.changed(r.flip(way == "horizontal", reason), reason); err != nil {
			return nil, err
		}
		return result(), nil
	})
	r.comp.Action("reset", func([]any) (any, error) {
		if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
			return nil, err
		}
		r.reset(reason)
		return result(), nil
	})
}

// Controller is the API of a cropper for code outside it. Its calls go
// through OnCropChange for ReasonImperative.
type Controller struct {
	root primitive.Controller[*rootCtx]
}

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return &Controller{} }

func (c *Controller) attach(cx *core.Scope, r *rootCtx) {
	if c != nil {
		c.root.Attach(cx, r)
	}
}

func (c *Controller) get() (*rootCtx, error) {
	if c == nil {
		return nil, primitive.ErrNotMounted
	}
	r, ok := c.root.API()
	if !ok {
		return nil, primitive.ErrNotMounted
	}
	return r, nil
}

// Crop returns the crop as a drag shows it, tracked inside reactive
// computations; zero before the cropper mounts.
func (c *Controller) Crop() image.Region {
	r, err := c.get()
	if err != nil {
		return image.Region{}
	}
	return r.shown()
}

// SetCrop sets the crop, fitted to the image and the cropper's limits.
func (c *Controller) SetCrop(crop image.Region) error {
	r, err := c.get()
	if err != nil {
		return err
	}
	return r.setCrop(crop, behavior.ReasonImperative)
}

// Zoom returns the zoom, from 1 to MaxZoom, tracked inside reactive
// computations.
func (c *Controller) Zoom() float64 {
	r, err := c.get()
	if err != nil {
		return 0
	}
	return r.zoom()
}

// SetZoom zooms to zoom around the middle, kept between 1 and MaxZoom.
func (c *Controller) SetZoom(zoom float64) error {
	r, err := c.get()
	if err != nil {
		return err
	}
	r.setZoom(zoom, behavior.ReasonImperative)
	return nil
}

// Rotate turns the image quarterTurns clockwise, counterclockwise when
// negative.
func (c *Controller) Rotate(quarterTurns int) error {
	r, err := c.get()
	if err != nil {
		return err
	}
	r.rotate(quarterTurns, behavior.ReasonImperative)
	return nil
}

// Flip mirrors the image left to right when horizontal, top to bottom
// otherwise.
func (c *Controller) Flip(horizontal bool) error {
	r, err := c.get()
	if err != nil {
		return err
	}
	r.flip(horizontal, behavior.ReasonImperative)
	return nil
}

// Reset puts back the largest crop of the aspect ratio in the middle of
// the unturned image, and the view at zoom 1.
func (c *Controller) Reset() error {
	r, err := c.get()
	if err != nil {
		return err
	}
	r.reset(behavior.ReasonImperative)
	return nil
}

// CropImage crops source, the image the cropper shows, to the crop, in
// the Root's Shape, and returns it encoded as opts says.
func (c *Controller) CropImage(source stdimage.Image, opts image.CropOptions) ([]byte, error) {
	r, err := c.get()
	if err != nil {
		return nil, err
	}
	opts.Shape = r.g.Shape
	return image.CropImage(source, r.peek(), opts)
}
