package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/colorpicker"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/color"
	"github.com/nsgo-dev/nsgo/core"
)

func colorPickerSection(t theme) core.Node {
	cx := t.cx
	space := core.NewSignal(cx, color.HSV)
	format := core.NewSignal(cx, colorpicker.FormatHex)
	gamut := core.NewSignal(cx, color.SRGB)
	commits := core.NewSignal(cx, 0)
	lastReason := core.NewSignal(cx, "none")
	ctl := colorpicker.NewController()

	presets := []struct {
		id, label string
		c         color.Color
	}{
		{"red", "Crimson", color.New(color.SRGB, 0.86, 0.15, 0.27)},
		{"amber", "Amber", color.New(color.SRGB, 0.96, 0.62, 0.04)},
		{"emerald", "Emerald", color.New(color.SRGB, 0.06, 0.73, 0.51)},
		{"blue", "Cobalt", color.New(color.SRGB, 0.23, 0.51, 0.96)},
		{"p3", "P3 Red", color.New(color.DisplayP3, 1, 0, 0)},
	}

	swatchItems := make([]core.Node, 0, len(presets))
	for _, p := range presets {
		swatchItems = append(swatchItems, colorpicker.SwatchItem{
			Value: p.c,
			View: core.View{
				TestID: "cp-sw-" + p.id,
				Label:  p.label,
				Style: core.Style{
					Width:        core.Pt(24),
					Height:       core.Pt(24),
					CornerRadius: 6,
				},
			},
		})
	}

	segItem := func(id, value, label string) core.Node {
		return segmented.Item{
			Value: value,
			View: core.View{
				TestID: id,
				Label:  label,
				Style: core.Style{
					Padding:      core.Edges{Left: 10, Right: 10, Top: 4, Bottom: 4},
					CornerRadius: 6,
				},
				Children: []core.Node{core.Text{Content: label}},
			},
		}
	}

	return agent.Section{
		Label: "Color Picker",
		Style: t.card(),
		Children: []core.Node{
			title("Color Picker"),
			core.View{
				Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignCenter},
				Children: []core.Node{
					segmented.Root{
						Value: func() string { return string(space.Get()) },
						OnValueChange: func(v string, _ *primitive.Details) {
							space.Set(color.Space(v))
						},
						View: core.View{
							Label: "Color space",
							Style: core.Style{Direction: core.Row, Gap: 4},
							Children: []core.Node{
								segItem("cp-space-hsv", string(color.HSV), "HSV"),
								segItem("cp-space-hsl", string(color.HSL), "HSL"),
								segItem("cp-space-srgb", string(color.SRGB), "sRGB"),
								segItem("cp-space-oklch", string(color.OKLCH), "OKLCH"),
							},
						},
					},
					segmented.Root{
						Value: func() string { return string(gamut.Get()) },
						OnValueChange: func(v string, _ *primitive.Details) {
							gamut.Set(color.Space(v))
						},
						View: core.View{
							Label: "Target gamut",
							Style: core.Style{Direction: core.Row, Gap: 4},
							Children: []core.Node{
								segItem("cp-gamut-srgb", string(color.SRGB), "sRGB"),
								segItem("cp-gamut-p3", string(color.DisplayP3), "P3"),
							},
						},
					},
				},
			},
			colorpicker.Root{
				SpaceFunc:    space.Get,
				FormatFunc:   format.Get,
				GamutFunc:    gamut.Get,
				DefaultValue: color.New(color.HSV, 217, 76, 96),
				Controller:   ctl,
				OnValueCommit: func(_ color.Color, d *primitive.Details) {
					commits.Update(func(n int) int { return n + 1 })
					lastReason.Set(d.Reason.String())
				},
				View: core.View{
					TestID: "cp-root",
					Label:  "Brand color",
					Style:  core.Style{Gap: 12},
					Children: []core.Node{
						colorpicker.Area{
							View: core.View{
								TestID: "cp-area",
								StyleFunc: func() core.Style {
									return core.Style{
										Width:        core.Pt(240),
										Height:       core.Pt(140),
										CornerRadius: 8,
										Background:   colorpicker.ToCoreColor(ctl.Value(), gamut.Get()),
									}
								},
								Children: []core.Node{
									colorpicker.AreaThumb{
										View: core.View{
											TestID: "cp-area-thumb",
											Style: core.Style{
												Width:        core.Pt(14),
												Height:       core.Pt(14),
												CornerRadius: 7,
												Background:   core.RGB(0xffffff),
											},
										},
									},
								},
							},
						},
						colorpicker.Slider{
							Channel:     colorpicker.ChannelHue,
							Orientation: colorpicker.Horizontal,
							View: core.View{
								TestID: "cp-hue-track",
								Style: core.Style{
									Width:        core.Pt(240),
									Height:       core.Pt(16),
									CornerRadius: 8,
									Background:   t.Surface(),
								},
								Children: []core.Node{
									colorpicker.SliderThumb{
										View: core.View{
											TestID: "cp-hue-thumb",
											Style: core.Style{
												Width:        core.Pt(16),
												Height:       core.Pt(16),
												CornerRadius: 8,
												Background:   core.RGB(0xffffff),
											},
										},
									},
								},
							},
						},
						colorpicker.Slider{
							Channel:     colorpicker.ChannelAlpha,
							Orientation: colorpicker.Horizontal,
							View: core.View{
								TestID: "cp-alpha-track",
								Style: core.Style{
									Width:        core.Pt(240),
									Height:       core.Pt(16),
									CornerRadius: 8,
									Background:   t.Surface(),
								},
								Children: []core.Node{
									colorpicker.SliderThumb{
										View: core.View{
											TestID: "cp-alpha-thumb",
											Style: core.Style{
												Width:        core.Pt(16),
												Height:       core.Pt(16),
												CornerRadius: 8,
												Background:   core.RGB(0xffffff),
											},
										},
									},
								},
							},
						},
						core.View{
							Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter},
							Children: []core.Node{
								colorpicker.Swatch{
									View: core.View{
										TestID: "cp-swatch",
										Style:  core.Style{Width: core.Pt(32), Height: core.Pt(32), CornerRadius: 6},
									},
								},
								colorpicker.Input{View: core.Input{TestID: "cp-input"}},
								colorpicker.ChannelInput{Channel: colorpicker.ChannelHue, View: core.Input{TestID: "cp-ch-hue"}},
								colorpicker.EyeDropper{
									View: core.View{
										TestID: "cp-eyedropper",
										Style: core.Style{
											Padding:      core.Edges{Left: 10, Right: 10, Top: 6, Bottom: 6},
											CornerRadius: 6,
											Background:   t.Surface(),
										},
										Children: []core.Node{core.Text{Content: "Pick"}},
									},
								},
							},
						},
						colorpicker.Swatches{
							Orientation: colorpicker.Horizontal,
							View: core.View{
								TestID:   "cp-swatches",
								Label:    "Brand presets",
								Style:    core.Style{Direction: core.Row, Gap: 8},
								Children: swatchItems,
							},
						},
						core.Text{
							TestID: "cp-status",
							Style:  t.caption(),
							ContentFunc: func() string {
								oog := ""
								if ctl.OutOfGamut() {
									oog = " · out of gamut"
								}
								return fmt.Sprintf("Value: %s%s · commits: %d (%s)", ctl.Formatted(), oog, commits.Get(), lastReason.Get())
							},
						},
					},
				},
			},
		},
	}
}
