package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/combobox"
	"github.com/nsgo-dev/nsgo-ui/pkg/listbox"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// pickingSection shows the listbox and combobox options: a row of sizes
// with virtual focus, a virtualized list of members, labels picked as chips
// and created, and cities loaded as the text changes.
func pickingSection(t theme) core.Node {
	return agent.Section{
		Label: "Picking",
		Style: t.card(),
		Children: []core.Node{
			title("Picking"),
			core.View{Style: core.Style{Direction: core.Row, Gap: 24, AlignItems: core.AlignStart, Wrap: core.Wrap}, Children: []core.Node{
				labelled(t, "Size — listbox: horizontal, virtual focus, deselectable", core.Func(sizePicker)),
				labelled(t, "Members — listbox: VirtualList, multiple, mod+A, Page keys", core.Func(memberList)),
			}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 24, AlignItems: core.AlignStart, Wrap: core.Wrap}, Children: []core.Node{
				labelled(t, "Labels — combobox: chips, select all, create, at most 6", core.Func(labelPicker)),
				labelled(t, "City — combobox: async options, fuzzy, recent, sheet on phones", core.Func(cityPicker)),
			}},
		},
	}
}

var sizes = []string{"XS", "S", "M", "L", "XL"}

// sizePicker is a row of sizes: the focus stays on the row, Left and Right
// move the selection, and a press on the selected size clears it.
func sizePicker(cx *core.Scope) core.Node {
	t := newTheme(cx)
	picked := core.NewSignalFunc(cx, []string{"M"}, func(a, b []string) bool { return strings.Join(a, ",") == strings.Join(b, ",") })
	var options []core.Node
	for _, s := range sizes {
		options = append(options, listbox.Option[string]{Value: s, View: core.View{
			TestID: "size-" + s, Label: s,
			Style: t.control().Merge(core.Style{Focus: &core.Style{BorderColor: t.Accent()}}),
			Children: []core.Node{
				listbox.ItemIndicator{View: core.View{Style: core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: t.OnAccent()}}},
				core.Text{Content: s},
			},
		}})
	}
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		listbox.Root[string]{
			Orientation:   listbox.Horizontal,
			VirtualFocus:  true,
			Deselectable:  true,
			Value:         picked.Get,
			OnValueChange: func(v []string, _ *primitive.Details) { picked.Set(v) },
			View: core.View{TestID: "sizes", Label: "Size", Style: t.list().Merge(core.Style{Direction: core.Row, Gap: 4}),
				Children: options},
		},
		core.Text{TestID: "size-picked", Style: t.caption(), ContentFunc: func() string {
			if len(picked.Get()) == 0 {
				return "No size"
			}
			return "Size " + picked.Get()[0]
		}},
	}}
}

const memberCount = 400

var memberTeams = []string{"Research", "Platform", "Support", "Sales"}

func members() []listbox.Item[string] {
	out := make([]listbox.Item[string], memberCount)
	per := memberCount / len(memberTeams)
	for i := range out {
		out[i] = listbox.Item[string]{
			Value:    fmt.Sprintf("m%03d", i),
			Label:    fmt.Sprintf("Member %03d", i),
			Group:    memberTeams[i/per],
			Disabled: i%25 == 24,
		}
	}
	return out
}

// memberList is a multiple listbox of 400 members rendered near its
// viewport: each option says its place ("12 of 400"), the keys reach every
// one, mod+A selects all and again clears.
func memberList(cx *core.Scope) core.Node {
	t := newTheme(cx)
	all := members()
	picked := core.NewSignalFunc(cx, []string{}, func(a, b []string) bool { return strings.Join(a, ",") == strings.Join(b, ",") })
	return core.View{Style: core.Style{Width: core.Pt(260), Gap: 6}, Children: []core.Node{
		listbox.Root[string]{
			Multiple:      true,
			Items:         all,
			Value:         picked.Get,
			OnValueChange: func(v []string, _ *primitive.Details) { picked.Set(v) },
			View: core.View{TestID: "members", Label: "Members", Style: t.list(), Children: []core.Node{
				listbox.VirtualList[string]{
					View:          core.List{TestID: "member-list", Style: core.Style{Height: core.Pt(200)}},
					EstimatedSize: 30,
					Heading: func(cx *core.Scope, team string) core.Node {
						return listbox.GroupLabel{View: core.View{Style: core.Style{Padding: core.Symmetric(6, 10)}, Children: []core.Node{
							core.Text{Content: team, Style: t.caption()},
						}}}
					},
					Row: func(cx *core.Scope, it listbox.Item[string], row behavior.VirtualRow) core.Node {
						id := it.Value
						if row.Kept {
							id += "-kept"
						}
						return listbox.Option[string]{Value: it.Value, View: core.View{
							TestID: id, Style: t.row().Merge(core.Style{Height: core.Pt(30), Gap: 8}),
							Children: []core.Node{
								listbox.ItemIndicator{KeepMounted: true, View: core.View{Style: core.Style{
									Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 3, BorderWidth: 1, BorderColor: t.Border(),
									Selected: &core.Style{Background: t.OnAccent()},
								}}},
								core.Text{Content: it.Label},
							},
						}}
					},
				},
			}},
		},
		core.Text{TestID: "member-count", Style: t.caption(), ContentFunc: func() string {
			return fmt.Sprintf("%d selected", len(picked.Get()))
		}},
	}}
}

var labelItems = []combobox.Item[string]{
	{Value: "bug", Label: "Bug", Group: "Type"},
	{Value: "feature", Label: "Feature", Group: "Type"},
	{Value: "docs", Label: "Docs", Group: "Type"},
	{Value: "p0", Label: "Urgent", Group: "Priority", Keywords: []string{"p0"}},
	{Value: "p1", Label: "High", Group: "Priority", Keywords: []string{"p1"}},
	{Value: "p2", Label: "Low", Group: "Priority", Keywords: []string{"p2"}},
	{Value: "wontfix", Label: "Won't fix", Group: "Priority", Disabled: true},
}

// labelPicker picks labels as chips: Backspace removes the last, the
// arrows move between them, a group's heading selects the group, and text
// naming no label creates one after a moment.
func labelPicker(cx *core.Scope) core.Node {
	t := newTheme(cx)
	items := core.NewSignalFunc(cx, labelItems, func(a, b []combobox.Item[string]) bool { return false })
	chip := t.control().Merge(core.Style{Padding: core.Symmetric(2, 8), FocusVisible: t.focusRing()})
	return core.View{Style: core.Style{Width: core.Pt(320)}, Children: []core.Node{
		combobox.Root[string]{
			ItemsFunc:    items.Get,
			Multiple:     true,
			MaxSelected:  6,
			DefaultValue: []string{"bug"},
			OnCreate: func(text string, done func(string, error)) {
				// A server would save it; the playground takes a moment.
				cx.AfterFunc(300*time.Millisecond, func() {
					key := "label-" + strings.ToLower(strings.ReplaceAll(text, " ", "-"))
					items.Set(append(items.GetUntracked(), combobox.Item[string]{Value: key, Label: text, Group: "Custom"}))
					done(key, nil)
				})
			},
			View: core.View{Label: "Labels", Style: t.list().Merge(core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 4, AlignItems: core.AlignCenter}), Children: []core.Node{
				combobox.Chips[string]{
					View:  core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 4}},
					Limit: 3,
					Chip: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
						it := item()
						return combobox.Chip[string]{Value: it.Value, View: core.View{TestID: "chip-" + it.Value, Style: chip, Children: []core.Node{
							core.Text{Content: it.Label},
							combobox.ChipRemove{View: core.View{TestID: "chip-remove-" + it.Value, Children: text("×")}},
						}}}
					},
				},
				combobox.ChipsOverflow{View: core.View{TestID: "chips-more", Style: t.caption()}},
				combobox.Input{View: core.Input{TestID: "labels", Placeholder: "Add labels", Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(80)}}},
				combobox.Clear{View: core.View{TestID: "labels-clear", Style: t.caption(), Children: text("Clear")}},
				combobox.Content{View: core.Overlay{TestID: "labels-popup", Placement: core.PlaceBottom, Offset: 4, Children: []core.Node{
					core.View{Style: t.list().Merge(core.Style{Width: core.Pt(240)}), Children: []core.Node{
						combobox.SelectAll{View: core.View{TestID: "labels-all", Style: t.row(), Children: text("Select all")}},
						combobox.List[string]{
							View: core.View{Style: core.Style{Gap: 2}},
							Heading: func(cx *core.Scope, group string) core.Node {
								return combobox.SelectAll{Group: group, View: core.View{TestID: "labels-all-" + group, Style: t.row().Merge(t.caption()), Children: []core.Node{
									combobox.GroupLabel{View: core.View{Children: text(group)}},
								}}}
							},
							Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
								it := item()
								return combobox.Option[string]{Value: it.Value, View: core.View{TestID: "label-" + it.Value, Style: t.row().Merge(core.Style{Gap: 6}), Children: []core.Node{
									combobox.ItemIndicator{View: core.View{Children: text("✓")}},
									combobox.ItemText{Text: core.Text{}},
								}}}
							},
						},
						combobox.Create{View: core.View{TestID: "labels-create", Style: t.row()}},
						combobox.Empty{View: core.View{Style: t.row().Merge(t.caption()), Children: text("No label matches")}},
					}},
				}}},
			}},
		},
	}}
}

var cityNames = []string{
	"Amsterdam", "Athens", "Auckland", "Bangkok", "Barcelona", "Berlin", "Bogotá", "Boston", "Brussels", "Budapest",
	"Buenos Aires", "Cairo", "Cape Town", "Chicago", "Copenhagen", "Dublin", "Dubai", "Edinburgh", "Helsinki", "Hong Kong",
	"Istanbul", "Jakarta", "Kyoto", "Lagos", "Lima", "Lisbon", "London", "Los Angeles", "Madrid", "Melbourne",
	"Mexico City", "Montréal", "Mumbai", "Munich", "Nairobi", "New York", "Osaka", "Oslo", "Paris", "Prague",
	"Reykjavík", "Rome", "San Francisco", "São Paulo", "Seoul", "Shanghai", "Singapore", "Stockholm", "Sydney", "Taipei",
	"Tokyo", "Toronto", "Vancouver", "Vienna", "Warsaw", "Zürich",
}

const cityPage = 8

// searchCities stands for a server: the cities fuzzily matching query, a
// page at a time, after a short delay.
func searchCities(ctx context.Context, cx *core.Scope, query string, page int) ([]combobox.Item[string], bool, error) {
	if err := serverDelay(ctx, cx, 150*time.Millisecond); err != nil {
		return nil, false, err
	}
	var all []combobox.Item[string]
	for _, r := range behavior.ListRows(cityItems(), query, behavior.FilterFuzzy, nil) {
		if r.Kind == behavior.ListRowOption {
			all = append(all, combobox.Item[string]{Value: r.Key, Label: r.Label})
		}
	}
	from := min(page*cityPage, len(all))
	to := min(from+cityPage, len(all))
	return all[from:to], to < len(all), nil
}

func cityItems() []behavior.ListItem[string] {
	out := make([]behavior.ListItem[string], len(cityNames))
	for i, n := range cityNames {
		out[i] = behavior.ListItem[string]{Key: strings.ToLower(n), Label: n}
	}
	return out
}

// cityPicker loads cities as the text changes: recent cities while it is
// empty, the matches a page at a time with the parts matched in bold, a
// status while loading, and a sheet on small touch screens.
func cityPicker(cx *core.Scope) core.Node {
	t := newTheme(cx)
	query := core.NewSignal(cx, "")
	cities := behavior.NewAsyncOptions(cx, behavior.AsyncOptionsConfig[combobox.Item[string]]{
		Query: query.Get,
		Load: func(ctx context.Context, q string, page int) ([]combobox.Item[string], bool, error) {
			return searchCities(ctx, cx, q, page)
		},
		MinLength: 1,
	})
	recent := []combobox.Item[string]{{Value: "lisbon", Label: "Lisbon"}, {Value: "tokyo", Label: "Tokyo"}}
	return core.View{Style: core.Style{Width: core.Pt(280)}, Children: []core.Node{
		combobox.Root[string]{
			ItemsFunc:          cities.Items,
			EmptyItems:         recent,
			NoFilter:           true,
			FilterMode:         behavior.FilterFuzzy,
			Highlight:          combobox.HighlightOnInput,
			Loading:            cities.Loading,
			Error:              cities.Err,
			OnLoadMore:         cities.LoadMore,
			InputValue:         query.Get,
			OnInputValueChange: func(v string, _ *primitive.Details) { query.Set(v) },
			View: core.View{Label: "City", Style: core.Style{Gap: 4}, Children: []core.Node{
				combobox.Label{View: core.View{Children: []core.Node{core.Text{Content: "Travel to", Style: t.caption()}}}},
				core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{
					combobox.Input{View: core.Input{TestID: "city", Placeholder: "Search cities", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}}},
					combobox.Clear{View: core.View{TestID: "city-clear", Style: t.control(), Children: text("×")}},
				}},
				combobox.Value[string]{View: core.View{TestID: "city-value", Style: t.caption()}, Placeholder: "No city yet"},
				combobox.Content{Presentation: behavior.PresentAuto, View: core.Overlay{TestID: "city-popup", Placement: core.PlaceBottom, Offset: 4, Children: []core.Node{
					core.View{Style: t.panel().Merge(core.Style{Width: core.Pt(260), Gap: 4}), Children: []core.Node{
						combobox.Status{View: core.View{TestID: "city-status", Style: t.caption()}},
						combobox.VirtualList[string]{
							View:          core.List{TestID: "city-list", Style: core.Style{MaxHeight: core.Pt(200)}},
							EstimatedSize: 30,
							Row: func(cx *core.Scope, it combobox.Item[string], row behavior.VirtualRow) core.Node {
								id := "city-" + it.Value
								if row.Kept {
									id += "-kept"
								}
								return combobox.Option[string]{Value: it.Value, View: core.View{TestID: id, Style: t.row().Merge(core.Style{Height: core.Pt(30)}), Children: []core.Node{
									combobox.ItemText{Text: core.Text{}},
								}}}
							},
						},
						combobox.Empty{View: core.View{Style: t.row().Merge(t.caption()), Children: text("No city matches")}},
					}},
				}}},
			}},
		},
	}}
}
