package skilldocs

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/combobox"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/listbox"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Sizes is a row of sizes keeping the focus on the row: Left and Right
// move the selection, and a press on the selected size clears it.
func Sizes(cx *core.Scope) core.Node {
	var options []core.Node
	for _, s := range []string{"S", "M", "L"} {
		options = append(options, listbox.Option[string]{Value: s, View: core.View{TestID: "size-" + s, Label: s, Children: []core.Node{
			listbox.ItemIndicator{View: core.View{Children: text("•")}},
			core.Text{Content: s},
		}}})
	}
	return listbox.Root[string]{
		Orientation:  listbox.Horizontal,
		VirtualFocus: true,
		Deselectable: true,
		DefaultValue: []string{"M"},
		View:         core.View{TestID: "sizes", Label: "Size", Style: core.Style{Direction: core.Row}, Children: options},
	}
}

// People renders a long multiple list near its viewport: each option says
// its place ("12 of 400") and the keys reach every one.
func People(cx *core.Scope, people []listbox.Item[string]) core.Node {
	return listbox.Root[string]{
		Multiple: true,
		Items:    people,
		View: core.View{Label: "People", Children: []core.Node{
			listbox.VirtualList[string]{
				View:          core.List{Style: core.Style{Height: core.Pt(240)}},
				EstimatedSize: 28,
				Heading: func(cx *core.Scope, team string) core.Node {
					return listbox.GroupLabel{View: core.View{Children: text(team)}}
				},
				Row: func(cx *core.Scope, it listbox.Item[string], row behavior.VirtualRow) core.Node {
					id := it.Value
					if row.Kept {
						id += "-kept"
					}
					return listbox.Option[string]{Value: it.Value, View: core.View{TestID: id, Children: text(it.Label)}}
				},
			},
		}},
	}
}

func TestListboxSnippets(t *testing.T) {
	people := make([]listbox.Item[string], 400)
	for i := range people {
		people[i] = listbox.Item[string]{Value: fmt.Sprint("p", i), Label: fmt.Sprint("Person ", i), Group: fmt.Sprint("Team ", i/100+1)}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{Sizes(cx), People(cx, people)}}
	}, contract.Desktop)
	app.Focus("id:sizes")
	app.Key("right")
	if !app.Find("id:size-L").Props.Selected {
		t.Fatal("right should select L")
	}
	app.Key("tab")
	app.Key("end")
	app.Settle()
	if d := app.Find("id:p399").Props.Description; d != "400 of 400" {
		t.Fatalf("description = %q", d)
	}
}

// Labels picks labels as chips and creates the ones it does not have.
func Labels(cx *core.Scope, items *core.Signal[[]combobox.Item[string]]) core.Node {
	return combobox.Root[string]{
		ItemsFunc:   items.Get,
		Multiple:    true,
		MaxSelected: 5,
		OnCreate: func(text string, done func(string, error)) {
			key := strings.ToLower(text)
			items.Set(append(items.Get(), combobox.Item[string]{Value: key, Label: text}))
			done(key, nil)
		},
		View: core.View{Label: "Labels", Style: core.Style{Direction: core.Row, Wrap: core.Wrap}, Children: []core.Node{
			combobox.Chips[string]{Limit: 3, Chip: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
				it := item()
				return combobox.Chip[string]{Value: it.Value, View: core.View{TestID: "chip-" + it.Value, Children: []core.Node{
					core.Text{Content: it.Label},
					combobox.ChipRemove{View: core.View{Children: text("×")}},
				}}}
			}},
			combobox.ChipsOverflow{},
			combobox.Input{View: core.Input{TestID: "labels", Placeholder: "Add labels"}},
			combobox.Content{View: core.Overlay{Placement: core.PlaceBottom, Children: []core.Node{
				combobox.SelectAll{View: core.View{Children: text("Select all")}},
				combobox.List[string]{
					Heading: func(cx *core.Scope, group string) core.Node {
						return combobox.SelectAll{Group: group, View: core.View{Children: []core.Node{
							combobox.GroupLabel{View: core.View{Children: text(group)}},
						}}}
					},
					Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
						return combobox.Option[string]{Value: item().Value, View: core.View{TestID: "label-" + item().Value, Children: []core.Node{
							combobox.ItemIndicator{View: core.View{Children: text("✓")}},
							combobox.ItemText{},
						}}}
					},
				},
				combobox.Create{View: core.View{TestID: "create"}},
			}}},
		}},
	}
}

// Cities loads its options from a server as the text changes.
func Cities(cx *core.Scope, search behavior.AsyncLoad[combobox.Item[string]]) core.Node {
	query := core.NewSignal(cx, "")
	cities := behavior.NewAsyncOptions(cx, behavior.AsyncOptionsConfig[combobox.Item[string]]{
		Query: query.Get, Load: search, MinLength: 2,
	})
	return combobox.Root[string]{
		ItemsFunc:          cities.Items,
		NoFilter:           true,
		Highlight:          combobox.HighlightOnInput,
		Loading:            cities.Loading,
		Error:              cities.Err,
		OnLoadMore:         cities.LoadMore,
		InputValue:         query.Get,
		OnInputValueChange: func(v string, _ *primitive.Details) { query.Set(v) },
		View: core.View{Label: "City", Children: []core.Node{
			combobox.Input{View: core.Input{TestID: "city"}},
			combobox.Clear{View: core.View{Children: text("×")}},
			combobox.Content{Presentation: behavior.PresentAuto, View: core.Overlay{Children: []core.Node{
				combobox.Status{},
				combobox.VirtualList[string]{
					View:          core.List{Style: core.Style{MaxHeight: core.Pt(240)}},
					EstimatedSize: 28,
					Row: func(cx *core.Scope, it combobox.Item[string], _ behavior.VirtualRow) core.Node {
						return combobox.Option[string]{Value: it.Value, View: core.View{Children: []core.Node{combobox.ItemText{}}}}
					},
				},
				combobox.Empty{View: core.View{Children: text("No city")}},
			}}},
		}},
	}
}

func TestComboboxSnippets(t *testing.T) {
	var items *core.Signal[[]combobox.Item[string]]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		items = core.NewSignalFunc(cx, []combobox.Item[string]{{Value: "bug", Label: "Bug", Group: "Type"}}, func(a, b []combobox.Item[string]) bool { return false })
		return core.View{Children: []core.Node{
			Labels(cx, items),
			Cities(cx, func(ctx context.Context, q string, page int) ([]combobox.Item[string], bool, error) {
				return []combobox.Item[string]{{Value: "kyoto", Label: "Kyoto"}}, false, nil
			}),
		}}
	}, contract.Desktop)
	app.Type("id:labels", "Docs")
	app.Key("enter")
	if !app.Exists("id:chip-docs") {
		t.Fatalf("created chip missing\n%s", app.Dump())
	}
	app.Key("escape")
	app.Type("id:city", "ky")
	app.Advance(behavior.DefaultAsyncDebounce)
	app.WaitUntil(time.Second, func() bool { return strings.Contains(app.Dump(), "Kyoto") })
	app.Key("enter")
	if city := app.Find("id:city").Text; city != "Kyoto" {
		t.Fatalf("city = %q", city)
	}
}
