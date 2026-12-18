package skilldocs_test

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/color"
	crop "github.com/nsgo-dev/nsgo-ui/pkg/value/image"
)

// Shades returns n steps from a brand color toward white, mixed in Oklch
// and mapped into sRGB, as hex for the app's palette.
func Shades(brand string, n int) ([]string, error) {
	c, err := color.ParseColor(brand)
	if err != nil {
		return nil, err
	}
	white := color.New(color.SRGB, 1, 1, 1)
	var out []string
	for i := range n {
		mix := color.MixColor(c, white, float64(i)/float64(n), color.MixOptions{Space: color.OKLCH})
		out = append(out, color.FormatColor(color.ToGamut(mix, color.SRGB), color.FormatOptions{Hex: true}))
	}
	return out, nil
}

// Avatar crops the largest square from the middle of a photo the person
// turned a quarter turn clockwise, and encodes it as a round 256-pixel PNG.
func Avatar(photo image.Image) ([]byte, error) {
	region := crop.Fit(photo.Bounds().Size(), 1, crop.Region{Rotation: 90})
	return crop.CropImage(photo, region, crop.CropOptions{Width: 256, Shape: crop.Circle})
}

func TestColorImageSnippets(t *testing.T) {
	shades, err := Shades("oklch(0.55 0.3 264)", 3)
	if err != nil {
		t.Fatal(err)
	}
	// The first shade is the brand color mapped into sRGB; white's missing
	// hue takes the brand's, so the steps stay blue.
	if len(shades) != 3 || shades[0] == shades[1] {
		t.Fatalf("shades = %v", shades)
	}
	for _, s := range shades {
		c, _ := color.ParseColor(s)
		if c.C[2] < c.C[0] || c.C[2] < c.C[1] {
			t.Errorf("shade %s is not blue", s)
		}
	}
	if _, err := Shades("not a color", 2); err == nil {
		t.Error("bad color: no error")
	}

	data, err := Avatar(image.NewRGBA(image.Rect(0, 0, 640, 480)))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Size() != image.Pt(256, 256) {
		t.Fatalf("avatar = %v, %v", img.Bounds(), err)
	}
}
