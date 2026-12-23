package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/button"
	"github.com/nsgo-dev/nsgo-ui/pkg/checkbox"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/rating"
	"github.com/nsgo-dev/nsgo-ui/pkg/slider"
	switchctl "github.com/nsgo-dev/nsgo-ui/pkg/switch"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
)

// choicesSection shows the headless checkbox, switch, slider and rating in
// a form: toppings with a select-all checkbox, a required consent switch,
// a price range whose thumbs stay 10 apart, a vertical volume, a
// half-star score and a read-only average shown as an image.
func choicesSection(t theme) core.Node {
	return agent.Section{
		Label: "Choices",
		Style: t.card(),
		Children: []core.Node{
			title("Choices (checkbox, switch, slider, rating)"),
			core.Func(choices),
		},
	}
}

func choices(cx *core.Scope) core.Node {
	t := newTheme(cx)
	sent := core.NewSignal(cx, "Nothing sent yet")
	box := core.Style{Width: core.Pt(16), Height: core.Pt(16), CornerRadius: 4, BorderWidth: 1, BorderColor: t.Border(), Background: t.Surface1(),
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Active: &core.Style{Background: t.Pressed()}}
	topping := func(value, label string, disabled bool) core.Node {
		v := core.View{TestID: "ch-" + value, Label: label, Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter},
			Children: []core.Node{
				core.View{Style: box, Children: []core.Node{checkbox.Indicator{View: core.View{Children: text("✓")}}}},
				core.Text{Content: label},
			}}
		if disabled {
			v.Disabled = func() bool { return true }
		}
		return checkbox.Root{Value: value, View: v}
	}
	knob := core.Style{Width: core.Pt(14), Height: core.Pt(14), CornerRadius: 7, Background: t.Accent()}
	track := core.Style{Position: core.Relative, FlexGrow: 1, Height: core.Pt(4), CornerRadius: 2, Background: t.Border()}

	return form.Root{
		OnSubmit: func(v form.Values, d *primitive.Details) {
			sent.Set(fmt.Sprintf("Sent toppings %v, consent %v, price %v, score %v (%s)",
				v.All("toppings"), v.Get("consent"), v.All("price"), v.Get("score"), d.Source))
		},
		View: core.View{Label: "Order form", Style: core.Style{Gap: 12}, Children: []core.Node{
			checkbox.Group{Name: "toppings", DefaultValue: []string{"cheese"}, View: core.View{TestID: "ch-toppings", Label: "Toppings", Style: core.Style{Gap: 4},
				Children: []core.Node{
					checkbox.Root{Parent: true, View: core.View{TestID: "ch-all", Label: "All toppings", Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter},
						Children: []core.Node{
							core.View{Style: box, Children: []core.Node{checkbox.Indicator{View: core.View{
								Class: "data-indeterminate:opacity-40", Children: text("✓"),
							}}}},
							core.Text{Content: "All toppings"},
						}}},
					topping("cheese", "Cheese", false),
					topping("olives", "Olives", false),
					topping("anchovies", "Anchovies (sold out)", true),
				}}},

			field.Root{Label: "Consent", Name: "consent", Required: func() bool { return true }, View: core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
				switchctl.Root{View: core.View{TestID: "ch-consent", Style: core.Style{Width: core.Pt(36), Height: core.Pt(20), CornerRadius: 10, Padding: core.All(3), Background: t.Border()},
					Class:    "data-checked:bg-blue-500",
					Children: []core.Node{switchctl.Thumb{View: core.View{Style: knob, Class: "data-checked:translate-x-4"}}}}},
				field.Label{View: core.View{Children: text("I agree to the terms")}},
			}}},

			labelled(t, "Price (two thumbs, at least 10 apart)", slider.Root{
				Name: "price", DefaultValue: []float64{20, 60}, Max: 100, MinStepsBetweenThumbs: 10, LargeStep: 10,
				Locale:        i18n.Language(cx),
				GetValueLabel: func(text string, _ float64, _ int) string { return "$" + text },
				View: core.View{TestID: "ch-price", Label: "Price", Style: core.Style{Gap: 6, Width: core.Pt(240)}, Children: []core.Node{
					slider.Value{View: core.View{TestID: "ch-price-value", Style: t.caption()}},
					slider.Control{View: core.View{TestID: "ch-price-control", Style: core.Style{Height: core.Pt(20), Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
						slider.Track{View: core.View{Style: track, Children: []core.Node{
							slider.Indicator{View: core.View{Style: core.Style{CornerRadius: 2, Background: t.Accent()}}},
							slider.Thumb{Index: 0, View: core.View{TestID: "ch-price-min", Label: "Minimum price", Style: knob, Class: "data-dragging:scale-125"}},
							slider.Thumb{Index: 1, View: core.View{TestID: "ch-price-max", Label: "Maximum price", Style: knob, Class: "data-dragging:scale-125"}},
						}}},
					}}},
				}},
			}),

			labelled(t, "Score (half stars, hover previews)", core.Func(func(cx *core.Scope) core.Node {
				return rating.Root{Name: "score", AllowHalf: true, Deselectable: true,
					View: core.View{TestID: "ch-score", Label: "Score", Style: core.Style{Direction: core.Row, Gap: 2}, Children: starItems(t, "ch-score-")}}
			})),
			labelled(t, "Average (read-only image)", rating.Root{DefaultValue: 4.5, AllowHalf: true, ReadOnly: func() bool { return true },
				GetValueLabel: func(v float64, max int) string { return fmt.Sprintf("Rated %v out of %d", v, max) },
				View:          core.View{TestID: "ch-average", Label: "Average rating", Style: core.Style{Direction: core.Row, Gap: 2}, Children: starItems(t, "ch-average-")}}),

			hstack(8,
				button.Root{Type: button.Submit, View: core.View{TestID: "ch-send", Style: t.control(), Children: text("Send order")}},
				core.Text{TestID: "ch-sent", Style: t.caption(), ContentFunc: sent.Get},
			),
		}},
	}
}

// starItems are five stars that fill by their rating-fill variable: a full
// star, a half one or an empty one.
func starItems(t theme, prefix string) []core.Node {
	out := make([]core.Node, 5)
	for i := range out {
		out[i] = rating.Item{Index: i + 1, View: core.View{TestID: fmt.Sprintf("%s%d", prefix, i+1), Style: core.Style{Padding: core.All(2)},
			Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
				fill := primitive.Var(cx, "rating-fill")
				return core.Text{Style: core.Style{Color: t.Accent()}, ContentFunc: func() string {
					switch f := fill(); {
					case f >= 1:
						return "★"
					case f > 0:
						return "⯪"
					}
					return "☆"
				}}
			})}}}
	}
	return out
}

// stars is the custom section's rating, bound to score.
func stars(cx *core.Scope, score *core.Signal[float64]) core.Node {
	t := newTheme(cx)
	return rating.Root{
		Value:         score.Get,
		OnValueChange: func(v float64, _ *primitive.Details) { score.Set(v) },
		View:          core.View{Label: "Rating", Style: core.Style{Direction: core.Row, Gap: 4}, Children: starItems(t, "rating-")},
	}
}
