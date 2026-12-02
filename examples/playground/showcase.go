package main

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/carousel"
	"github.com/oneo-me/nsgo-ui/preferences"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/segmented"
	"github.com/oneo-me/nsgo-ui/timeline"
)

// showcaseSection demonstrates carousel, timeline (including feed mode and
// busy state) and preferences (Preference and ColorScheme with ApplySubtree).
func showcaseSection(t theme) core.Node {
	return agent.Section{
		Label: "Showcase",
		Style: t.card(),
		Children: []core.Node{
			title("Carousel, timeline and preferences"),
			core.Func(showcase),
		},
	}
}

func showcase(cx *core.Scope) core.Node {
	t := newTheme(cx)
	return core.View{
		Style: core.Style{Gap: 16},
		Children: []core.Node{
			carouselDemo(cx, t),
			timelineDemo(cx, t),
			preferencesDemo(cx, t),
		},
	}
}

func carouselDemo(cx *core.Scope, t theme) core.Node {
	slidesData := []struct {
		title, body string
		bg          core.Color
	}{
		{"Gestures", "VelocityTracker, ProjectDistance, SolveSpring and RubberBand.", core.RGBA(0x3b82f6, 0.16)},
		{"Autoplay", "Pauses on hover, focus, pointer down, hidden window and reduced motion.", core.RGBA(0x10b981, 0.16)},
		{"Accessible", "Slides read N of M and off-screen slides are inert.", core.RGBA(0xf59e0b, 0.16)},
	}
	slides := make([]core.Node, len(slidesData))
	indicators := make([]core.Node, len(slidesData))
	for i, sd := range slidesData {
		slides[i] = carousel.Item{
			View: core.View{
				TestID: fmt.Sprintf("carousel-slide-%d", i),
				Style: core.Style{
					Height: core.Pt(96), Padding: core.All(16), Gap: 4,
					CornerRadius: 8, Background: sd.bg, JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					core.Text{Content: sd.title},
					core.Text{Content: sd.body, Style: t.caption()},
				},
			},
		}
		indicators[i] = carousel.Indicator{
			Page: i,
			View: core.View{
				TestID: fmt.Sprintf("carousel-ind-%d", i),
				Style:  core.Style{Width: core.Pt(24), Height: core.Pt(8), CornerRadius: 4},
				Class:  "bg-zinc-400/40 aria-selected:bg-blue-500",
			},
		}
	}

	return carousel.Root{
		Loop:             true,
		Autoplay:         false,
		AutoplayInterval: 3 * time.Second,
		View: core.View{
			TestID: "showcase-carousel",
			Label:  "Highlights",
			Style:  core.Style{Gap: 8},
			Children: []core.Node{
				carousel.Viewport{
					View: core.View{
						TestID: "carousel-viewport",
						Style:  core.Style{Width: core.Pct(100), Height: core.Pt(96), CornerRadius: 8},
						Children: []core.Node{
							carousel.Content{View: core.View{Children: slides}},
						},
					},
				},
				hstack(8,
					carousel.Previous{View: core.View{TestID: "carousel-prev", Style: t.control(), Children: text("Prev")}},
					carousel.Next{View: core.View{TestID: "carousel-next", Style: t.control(), Children: text("Next")}},
					carousel.PlayToggle{View: core.View{TestID: "carousel-play", Style: t.control(), Children: []core.Node{
						core.Func(func(cx *core.Scope) core.Node {
							st := carousel.StateOf(cx)
							return core.Text{ContentFunc: func() string {
								if st.Playing() {
									return "Pause"
								}
								return "Play"
							}}
						}),
					}}},
					carousel.IndicatorGroup{View: core.View{
						TestID:   "carousel-indicators",
						Style:    core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter},
						Children: indicators,
					}},
					core.Func(func(cx *core.Scope) core.Node {
						st := carousel.StateOf(cx)
						return core.Text{
							TestID: "carousel-progress",
							Style:  t.caption(),
							ContentFunc: func() string {
								return fmt.Sprintf("Page %d/%d (%.0f%%)", st.Page()+1, max(st.PageCount(), 1), st.Progress()*100)
							},
						}
					}),
				),
			},
		},
	}
}

func timelineDemo(cx *core.Scope, t theme) core.Node {
	busy := core.NewSignal(cx, false)
	events := []struct {
		val, heading, when, desc string
	}{
		{"spec", "Draft spec", "09:00", "Define headless contracts and options."},
		{"impl", "Implement packages", "10:30", "Add carousel, timeline and preferences."},
		{"verify", "Verify & ship", "12:00", "Run headless and device tests."},
	}
	items := make([]core.Node, len(events))
	for i, ev := range events {
		items[i] = timeline.Item{
			Value: ev.val,
			View: core.View{
				TestID: fmt.Sprintf("tl-item-%s", ev.val),
				Style:  core.Style{Direction: core.Row, Gap: 10, Padding: core.All(8), CornerRadius: 6},
				Class:  "data-current:bg-blue-500/10",
				Children: []core.Node{
					core.View{
						Style: core.Style{AlignItems: core.AlignCenter, Width: core.Pt(14)},
						Children: []core.Node{
							timeline.Marker{View: core.View{
								Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 5},
								Class: "data-complete:bg-emerald-500 data-current:bg-blue-500 data-upcoming:bg-zinc-400/50",
							}},
							timeline.Connector{View: core.View{
								Style: core.Style{Width: core.Pt(2), Height: core.Pt(20)},
								Class: "bg-zinc-400/40 data-last:opacity-0",
							}},
						},
					},
					core.View{
						Style: core.Style{Gap: 2},
						Children: []core.Node{
							hstack(8,
								timeline.Title{View: core.View{Children: []core.Node{core.Text{Content: ev.heading}}}},
								timeline.Time{View: core.View{Children: []core.Node{core.Text{Content: ev.when, Style: t.caption()}}}},
							),
							timeline.Description{View: core.View{Children: []core.Node{core.Text{Content: ev.desc, Style: t.caption()}}}},
						},
					},
				},
			},
		}
	}

	return core.View{
		Style: core.Style{Gap: 8},
		Children: []core.Node{
			hstack(8,
				core.Text{Content: "Release feed", Style: t.caption()},
				core.View{
					TestID:  "tl-toggle-busy",
					Role:    core.RoleButton,
					Label:   "Toggle feed busy",
					Style:   t.control(),
					OnPress: func(core.PressEvent) { busy.Set(!busy.Get()) },
					Children: []core.Node{core.Text{ContentFunc: func() string {
						if busy.Get() {
							return "Busy: on"
						}
						return "Busy: off"
					}}},
				},
			),
			timeline.Root{
				DefaultValue: "impl",
				Feed:         true,
				PageSize:     2,
				Busy:         busy.Get,
				View: core.View{
					TestID:   "showcase-timeline",
					Label:    "Release feed",
					Style:    core.Style{Gap: 4},
					Children: items,
				},
			},
		},
	}
}

func preferencesDemo(cx *core.Scope, t theme) core.Node {
	return preferences.ColorScheme{
		Default:      preferences.ColorSchemeSystem,
		Key:          "playground.preview.scheme",
		ApplySubtree: true,
		View: core.View{
			TestID: "showcase-scheme",
			Label:  "Preview scheme",
			Style:  core.Style{Gap: 8, Padding: core.All(12), CornerRadius: 8, BorderWidth: 1, BorderColor: t.Border()},
			Class:  "[&[data-appearance=dark]]:bg-zinc-900 [&[data-appearance=light]]:bg-white",
			Children: []core.Node{
				core.Func(func(cx *core.Scope) core.Node {
					cs := preferences.ColorSchemeOf(cx)
					return hstack(8,
						segmented.Root{
							Value: func() string { return string(cs.Get()) },
							OnValueChange: func(v string, d *primitive.Details) {
								cs.Change(preferences.ColorSchemeValue(v), d)
							},
							View: core.View{
								TestID: "showcase-scheme-segmented",
								Label:  "Scheme choice",
								Style:  core.Style{Direction: core.Row, Gap: 4},
								Children: []core.Node{
									segmented.Item{Value: string(preferences.ColorSchemeSystem), View: core.View{TestID: "showcase-scheme-system", Style: t.control(), Children: text("System")}},
									segmented.Item{Value: string(preferences.ColorSchemeLight), View: core.View{TestID: "showcase-scheme-light", Style: t.control(), Children: text("Light")}},
									segmented.Item{Value: string(preferences.ColorSchemeDark), View: core.View{TestID: "showcase-scheme-dark", Style: t.control(), Children: text("Dark")}},
								},
							},
						},
						preferences.ColorSchemeToggle{View: core.View{TestID: "showcase-scheme-toggle", Style: t.control(), Children: text("Toggle")}},
						preferences.Reset{View: core.View{TestID: "showcase-scheme-reset", Style: t.control(), Children: text("Reset")}},
						core.Text{
							TestID: "showcase-scheme-status",
							Style:  t.caption(),
							ContentFunc: func() string {
								return fmt.Sprintf("choice=%s resolved=%s", cs.Get(), cs.Resolved())
							},
						},
					)
				}),
			},
		},
	}
}
