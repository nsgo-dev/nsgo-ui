package main

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestColorPickerSection(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return colorPickerSection(newTheme(cx))
	}, contract.Desktop, nsgotest.Size(640, 720))

	// Hue slider satisfies PatternSlider.
	contract.CheckPattern(t, app, contract.PatternSlider, contract.PatternOptions{
		Selector: "id:cp-hue-thumb",
	})

	// Selecting P3 red preset flags out of sRGB gamut; switching to P3 clears it.
	app.Press("id:cp-sw-p3")
	if got := caption(app, "id:cp-status"); !strings.Contains(got, "out of gamut") {
		t.Fatalf("expected out of gamut status for P3 red, got %q", got)
	}
	app.Press("id:cp-gamut-p3")
	if got := caption(app, "id:cp-status"); strings.Contains(got, "out of gamut") {
		t.Fatalf("expected in gamut under Display P3, got %q", got)
	}

	// Escape reverts typed draft in Input.
	before := app.Find("id:cp-input").Text
	app.Focus("id:cp-input")
	app.Clear("id:cp-input")
	app.Type("id:cp-input", "#112233")
	app.Key("escape")
	if got := app.Find("id:cp-input").Text; got != before {
		t.Errorf("Escape left %q, want %q", got, before)
	}
}
