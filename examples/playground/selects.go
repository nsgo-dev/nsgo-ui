package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/autocomplete"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	selectctl "github.com/nsgo-dev/nsgo-ui/pkg/select"
	"github.com/nsgo-dev/nsgo/core"
)

// selectsSection shows the headless select and autocomplete in a form: a
// fruit chosen from a searchable, grouped list with an arrow, toppings
// chosen several at a time with a select-all row and at most two labels
// shown, a country from a thousand virtualized rows that load later, a
// city typed freely with inline completion and recent searches, and a
// size shown as a sheet on phones.
func selectsSection(t theme) core.Node {
	return agent.Section{
		Label: "Selects",
		Style: t.card(),
		Children: []core.Node{
			title("Select and autocomplete"),
			core.Func(selects),
		},
	}
}

var fruitOptions = []selectctl.Option[string]{
	{Value: "apple", Label: "Apple", Group: "Pome"},
	{Value: "pear", Label: "Pear", Group: "Pome"},
	{Value: "quince", Label: "Quince (out of season)", Group: "Pome", Disabled: true},
	{Value: "plum", Label: "Plum", Group: "Stone"},
	{Value: "peach", Label: "Peach", Group: "Stone"},
	{Value: "cherry", Label: "Cherry", Group: "Stone"},
}

var toppingOptions = []selectctl.Option[string]{
	{Value: "cheese", Label: "Cheese"}, {Value: "olives", Label: "Olives"},
	{Value: "basil", Label: "Basil"}, {Value: "chili", Label: "Chili"},
}

var cityOptions = []autocomplete.Option{
	{Value: "Amsterdam", Group: "Europe"}, {Value: "Athens", Group: "Europe"}, {Value: "Berlin", Group: "Europe"},
	{Value: "Lisbon", Group: "Europe"}, {Value: "Boston", Group: "America"}, {Value: "Buenos Aires", Group: "America"},
	{Value: "Lima", Group: "America"}, {Value: "Tokyo", Group: "Asia"}, {Value: "Taipei", Group: "Asia"},
}

// countries are a thousand made-up countries, to scroll through.
func countries() []selectctl.Option[int] {
	out := make([]selectctl.Option[int], 1000)
	for i := range out {
		out[i] = selectctl.Option[int]{Value: i + 1, Label: fmt.Sprintf("Country %03d", i+1)}
	}
	return out
}

func selects(cx *core.Scope) core.Node {
	t := newTheme(cx)
	sent := core.NewSignal(cx, "Nothing sent yet")
	loaded := core.NewSignalFunc[[]selectctl.Option[int]](cx, nil, func(a, b []selectctl.Option[int]) bool { return len(a) == len(b) })
	loading := core.NewSignal(cx, false)
	load := func() {
		if loading.GetUntracked() || len(loaded.GetUntracked()) > 0 {
			return
		}
		loading.Set(true)
		cx.AfterFunc(300*time.Millisecond, func() {
			loaded.Set(countries())
			loading.Set(false)
		})
	}
	popup := func(id string, children ...core.Node) selectctl.Content {
		s := t.panel()
		s.MinWidth, s.MaxHeight, s.Gap = core.Pt(220), core.Pt(280), 4
		return selectctl.Content{View: core.View{TestID: id, Style: s, Class: "data-starting-style:opacity-0", Children: children}}
	}
	row := func(id string) func(cx *core.Scope) core.Node {
		return func(cx *core.Scope) core.Node {
			it := core.Untracked(cx, selectctl.ItemOf[string](cx))
			return selectctl.Item{View: core.View{TestID: id + "-" + it.Value, Style: t.row(),
				Class: "data-highlighted:bg-blue-500 data-highlighted:text-white data-disabled:opacity-40", Children: []core.Node{
					selectctl.ItemIndicator{KeepMounted: true, View: core.View{Style: core.Style{Width: core.Pt(14)}, Class: "opacity-0 data-selected:opacity-100",
						Children: text("✓")}},
					selectctl.ItemText{},
				}}}
		}
	}
	group := func(cx *core.Scope) core.Node {
		return selectctl.Group{View: core.View{Style: core.Style{Padding: core.Symmetric(4, 8)}, Children: []core.Node{
			selectctl.GroupLabel{Text: core.Text{Style: t.caption()}},
		}}}
	}
	icon := selectctl.ValueIcon{View: core.View{Class: "data-popup-open:rotate-180", Children: text("▾")}}
	trigger := func(id string, value selectctl.Value) selectctl.Trigger {
		s := t.control()
		s.Width, s.Direction, s.AlignItems, s.Gap = core.Pt(220), core.Row, core.AlignCenter, 6
		value.Text.TestID, value.Text.Style = id+"-value", core.Style{FlexGrow: 1}
		return selectctl.Trigger{View: core.View{TestID: id, Style: s, Class: "data-placeholder:opacity-60", Children: []core.Node{value, icon}}}
	}

	return form.Root{
		OnSubmit: func(v form.Values, d *primitive.Details) {
			sent.Set(fmt.Sprintf("Sent fruit %v, toppings %v, country %v, city %v, size %v (%s)",
				v.Get("fruit"), v.All("toppings"), v.Get("country"), v.Get("city"), v.Get("size"), d.Source))
		},
		View: core.View{Label: "Picnic form", Style: core.Style{Gap: 12}, Children: []core.Node{
			labelled(t, "Fruit (search, groups, arrow)", selectctl.Root[string]{Name: "fruit", Items: fruitOptions, NoItemAlign: true,
				View: core.View{Label: "Fruit", Children: []core.Node{
					trigger("sel-fruit", selectctl.Value{Placeholder: "Pick a fruit"}),
					selectctl.Clear{View: core.View{TestID: "sel-fruit-clear", Children: text("Clear")}},
					popup("sel-fruit-content",
						selectctl.Arrow{View: core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(5), Background: t.Border()}}},
						selectctl.Input{View: core.Input{TestID: "sel-fruit-search", Placeholder: "Search fruit", Style: t.input()}},
						selectctl.List{Item: row("sel-fruit"), Group: group},
						selectctl.Empty{View: core.View{Children: text("No fruit matches")}},
					),
				}}}),
			labelled(t, "Toppings (several, at most two shown)", selectctl.Root[string]{Name: "toppings", Items: toppingOptions, Multiple: true,
				View: core.View{Label: "Toppings", Children: []core.Node{
					trigger("sel-toppings", selectctl.Value{Placeholder: "No toppings", MaxLabels: 2}),
					popup("sel-toppings-content",
						selectctl.SelectAll{View: core.View{TestID: "sel-toppings-all", Style: t.row(), Class: "data-checked:font-bold", Children: text("All toppings")}},
						selectctl.Separator{View: core.View{Style: core.Style{Height: core.Pt(1), Background: t.LineFaint()}}},
						selectctl.List{Item: row("sel-toppings")},
					),
				}}}),
			labelled(t, "Country (1000 rows, loaded on open)", selectctl.Root[int]{Name: "country", ItemsFunc: loaded.Get, Loading: loading.Get,
				OnOpenChange: func(open bool, _ *primitive.Details) {
					if open {
						load()
					}
				},
				View: core.View{Label: "Country", Children: []core.Node{
					trigger("sel-country", selectctl.Value{Placeholder: "Pick a country"}),
					popup("sel-country-content",
						selectctl.Status{View: core.View{TestID: "sel-country-status", Style: t.caption()}, Loading: core.Text{Content: "Loading countries…"}},
						selectctl.List{Item: func(cx *core.Scope) core.Node {
							it := core.Untracked(cx, selectctl.ItemOf[int](cx))
							return selectctl.Item{View: core.View{TestID: fmt.Sprintf("sel-country-%d", it.Value), Style: t.row(),
								Class: "data-highlighted:bg-blue-500 data-highlighted:text-white"}}
						}},
					),
				}}}),
			labelled(t, "City (free text, inline completion)", autocomplete.Root{Name: "city", Items: cityOptions, InlineComplete: true,
				EmptyItems: []autocomplete.Option{{Value: "Lisbon", Group: "Recent"}, {Value: "Tokyo", Group: "Recent"}},
				View: core.View{Label: "City", Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{
					autocomplete.Input{View: core.Input{TestID: "ac-city", Placeholder: "Type a city", Style: t.input().Merge(core.Style{Width: core.Pt(220)})}},
					autocomplete.Clear{View: core.View{TestID: "ac-city-clear", Children: text("×")}},
					autocomplete.Content{View: core.View{TestID: "ac-city-content", Style: t.panel(), Children: []core.Node{
						autocomplete.List{Item: func(cx *core.Scope) core.Node {
							v := core.Untracked(cx, autocomplete.ItemOf(cx)).Value
							return autocomplete.Item{View: core.View{TestID: "ac-city-" + strings.ReplaceAll(v, " ", "-"), Style: t.row(),
								Class: "data-highlighted:bg-blue-500 data-highlighted:text-white"}}
						}},
						autocomplete.Empty{View: core.View{Children: text("Any city is fine")}},
					}}},
				}}}),
			labelled(t, "Size (sheet on phones)", selectctl.Root[string]{Name: "size", Presentation: behavior.PresentAuto, DefaultValue: []string{"m"},
				Items: []selectctl.Option[string]{{Value: "s", Label: "Small"}, {Value: "m", Label: "Medium"}, {Value: "l", Label: "Large"}},
				View: core.View{Label: "Size", Children: []core.Node{
					trigger("sel-size", selectctl.Value{}),
					popup("sel-size-content", selectctl.List{Item: row("sel-size")}),
				}}}),
			core.View{Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignCenter}, Children: []core.Node{
				form.Submit{View: core.View{TestID: "sel-submit", Style: t.control(), Children: text("Send")}},
				core.Text{ContentFunc: sent.Get, Style: t.caption()},
			}},
		}},
	}
}
