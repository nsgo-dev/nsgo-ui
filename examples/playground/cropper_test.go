package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCroppersSection(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return croppersSection(newTheme(cx))
	}, contract.Desktop, nsgotest.Size(800, 1000))

	if got := caption(app, "id:crop-text"); got != "Crop 480 by 320 at 0, 0" {
		t.Fatalf("crop text %q", got)
	}
	// A square ratio mounts a square crop.
	app.Press("id:aspect-1:1")
	if got := caption(app, "id:crop-text"); got != "Crop 320 by 320 at 80, 0" {
		t.Fatalf("square crop %q", got)
	}
	app.Focus("id:crop-selection")
	app.Key("shift+left")
	app.Key("r")
	if got := caption(app, "id:crop-text"); got != "Crop 320 by 320 at 0, 70, rotated 90°" {
		t.Fatalf("crop after keys %q", got)
	}
	if got := caption(app, "id:crop-last"); got != "Last commit: rotateKey" {
		t.Fatalf("last commit %q", got)
	}
	contract.Drag(app, "id:crop-h-se", contract.By(core.Point{X: -60, Y: -60}))
	if got := caption(app, "id:crop-last"); got != "Last commit: drag" {
		t.Fatalf("last commit after a drag %q", got)
	}

	// The profile picture zooms under its round frame.
	app.Pinch("id:avatar-viewport", 2)
	app.Focus("id:avatar-selection")
	app.Key("=")
	contract.Announced(t, app, "Zoom 250%")
	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{Selector: "id:avatar-selection"})
}
