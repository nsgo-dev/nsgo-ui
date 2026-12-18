package combobox_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/combobox"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var grouped = []combobox.Item[string]{
	{Value: "apple", Label: "Apple", Group: "Pome"},
	{Value: "pear", Label: "Pear", Group: "Pome"},
	{Value: "cherry", Label: "Cherry", Group: "Drupe", Keywords: []string{"sour"}},
	{Value: "plum", Label: "Plum", Group: "Drupe"},
	{Value: "peach", Label: "Peach", Group: "Drupe", Disabled: true},
}

func row(cx *core.Scope, item func() combobox.Item[string]) core.Node {
	it := item()
	return combobox.Option[string]{Value: it.Value, View: core.View{
		TestID: "opt-" + it.Value,
		Children: []core.Node{
			combobox.ItemText{Text: core.Text{TestID: "text-" + it.Value}},
			combobox.ItemIndicator{View: core.View{TestID: "check-" + it.Value, Style: core.Style{Height: core.Pt(4)}}},
		},
	}}
}

func chipParts(extra ...core.Node) []core.Node {
	return append([]core.Node{
		combobox.Chips[string]{
			View:  core.View{TestID: "chips"},
			Limit: 2,
			Chip: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
				it := item()
				return combobox.Chip[string]{Value: it.Value, View: core.View{TestID: "chip-" + it.Value, Children: []core.Node{
					core.Text{Content: it.Label},
					combobox.ChipRemove{View: core.View{TestID: "remove-" + it.Value, Children: []core.Node{core.Text{Content: "×"}}}},
				}}}
			},
		},
		combobox.ChipsOverflow{View: core.View{TestID: "overflow"}},
		combobox.Input{View: core.Input{TestID: "input"}},
		combobox.Clear{View: core.View{TestID: "clear", Children: []core.Node{core.Text{Content: "×"}}}},
		combobox.Content{View: core.Overlay{TestID: "content", Children: append([]core.Node{
			combobox.SelectAll{View: core.View{TestID: "all", Children: []core.Node{core.Text{Content: "All"}}}},
			combobox.List[string]{
				View: core.View{TestID: "list"},
				Row:  row,
				Heading: func(cx *core.Scope, group string) core.Node {
					return core.View{Children: []core.Node{
						combobox.GroupLabel{View: core.View{TestID: "heading-" + group, Children: []core.Node{core.Text{Content: group}}}},
						combobox.SelectAll{Group: group, View: core.View{TestID: "all-" + group, Children: []core.Node{core.Text{Content: "All " + group}}}},
					}}
				},
			},
			combobox.Empty{View: core.View{TestID: "empty", Children: []core.Node{core.Text{Content: "None"}}}},
		}, extra...)}},
	}, nil...)
}

func TestChipsBackspaceArrowsOverflowAndClear(t *testing.T) {
	var (
		value  []string
		bridge *agent.Bridge
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			core.View{TestID: "outside", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "Elsewhere"}}},
			combobox.Root[string]{
				Items:         grouped,
				Multiple:      true,
				DefaultValue:  []string{"apple", "pear", "cherry"},
				OnValueChange: func(v []string, _ *primitive.Details) { value = v },
				View:          core.View{Label: "Fruit", Children: chipParts()},
			},
		}}
	}, contract.Desktop)
	log := contract.Changes(app, bridge)
	// Blurred, two chips show and the rest are counted.
	if !app.Exists("id:chip-apple") || !app.Exists("id:chip-pear") || app.Exists("id:chip-cherry") {
		t.Fatal("limit should show two chips while blurred")
	}
	if o := app.Find("id:overflow"); o.Props.Label != "1 more" || !strings.Contains(app.Dump(), `"+1"`) {
		t.Fatalf("overflow = %+v", o.Props)
	}
	app.Focus("id:input")
	if !app.Exists("id:chip-cherry") || app.Exists("id:overflow") {
		t.Fatal("focused, every chip shows")
	}
	// Left in the empty input focuses the last chip; arrows move between chips.
	app.Key("left")
	contract.CheckFocus(t, app, "id:chip-cherry")
	app.Key("left")
	contract.CheckFocus(t, app, "id:chip-pear")
	app.Key("right")
	app.Key("right")
	contract.CheckFocus(t, app, "id:input")
	app.Key("left")
	app.Key("left")
	// Backspace on a chip removes it and focuses the one before.
	app.Key("backspace")
	if !slices.Equal(value, []string{"apple", "cherry"}) {
		t.Fatalf("backspace on pear = %v", value)
	}
	contract.CheckFocus(t, app, "id:chip-apple")
	app.Key("escape")
	contract.CheckFocus(t, app, "id:input")
	// Backspace in the empty input removes the last chip.
	app.KeyPress("id:input", "Backspace")
	if !slices.Equal(value, []string{"apple"}) {
		t.Fatalf("backspace in the input = %v", value)
	}
	log.Expect(t,
		contract.ChangeCheck{Key: "value", Reason: "chipRemove", Source: "keyboard", After: []string{"apple", "cherry"}},
		contract.ChangeCheck{Key: "value", Reason: "chipRemove", Source: "keyboard", After: []string{"apple"}},
	)
	app.Press("id:remove-apple")
	if len(value) != 0 {
		t.Fatalf("chip remove = %v", value)
	}
	contract.CheckFocus(t, app, "id:input")
	if app.Exists("id:clear") {
		t.Fatal("Clear shows with nothing to clear")
	}
	app.Type("id:input", "p")
	app.Press("id:clear")
	if app.Find("id:input").Text != "" {
		t.Fatal("clear left the text")
	}
	log.Expect(t, contract.ChangeCheck{Key: "inputValue", Reason: "clearPress", After: ""})
	contract.CheckFocus(t, app, "id:input")
}

func TestSelectAllGroupsMaxSelectedAndKeepQuery(t *testing.T) {
	var value []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return combobox.Root[string]{
			Items:         grouped,
			Multiple:      true,
			MaxSelected:   3,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			View:          core.View{Label: "Fruit", Children: chipParts()},
		}
	}, contract.Desktop)
	app.Focus("id:input")
	app.Key("down")
	// The keys reach the SelectAll options ahead of what they select.
	if !app.Find("id:all").Props.Selected == false {
		t.Fatal("select all starts unselected")
	}
	app.Key("down")
	app.Key("enter")
	if !slices.Equal(value, []string{"apple", "pear", "cherry"}) {
		t.Fatalf("select all with max 3 = %v", value)
	}
	if !app.Find("id:opt-plum").Props.Disabled || app.Find("id:opt-apple").Props.Disabled {
		t.Fatal("max selected should disable the unselected options alone")
	}
	if !app.Find("id:all-Pome").Props.Selected || !app.Find("id:all-Drupe").Props.Indeterminate {
		t.Fatalf("group states: pome=%+v drupe=%+v", app.Find("id:all-Pome").Props, app.Find("id:all-Drupe").Props)
	}
	app.Press("id:all-Pome")
	if !slices.Equal(value, []string{"cherry"}) {
		t.Fatalf("group select all again clears it = %v", value)
	}
	// A pick clears the text for the next search.
	app.Type("id:input", "plu")
	app.Press("id:opt-plum")
	if !slices.Equal(value, []string{"cherry", "plum"}) || app.Find("id:input").Text != "" || !app.Exists("id:content") {
		t.Fatalf("pick: value=%v text=%q", value, app.Find("id:input").Text)
	}
}

func TestHighlightModesFilterModesAndMatches(t *testing.T) {
	for _, c := range []struct {
		name  string
		mode  combobox.HighlightMode
		typed string
		want  string
	}{
		{"none", combobox.HighlightNone, "p", ""},
		{"input", combobox.HighlightOnInput, "p", "apple"},
		{"always", combobox.HighlightAlways, "", "apple"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var value []string
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return combobox.Root[string]{
					Items:         grouped,
					Highlight:     c.mode,
					OnValueChange: func(v []string, _ *primitive.Details) { value = v },
					View: core.View{Label: "Fruit", Children: []core.Node{
						combobox.Input{View: core.Input{TestID: "input"}},
						combobox.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
							combobox.List[string]{View: core.View{TestID: "list"}, Row: row},
						}}},
					}},
				}
			}, contract.Desktop)
			app.Focus("id:input")
			if c.typed != "" {
				app.Type("id:input", c.typed)
			} else {
				app.Key("down")
			}
			app.Key("enter")
			got := ""
			if len(value) > 0 {
				got = value[0]
			}
			if got != c.want {
				t.Fatalf("enter after %q picked %q, want %q", c.typed, got, c.want)
			}
		})
	}

	var shownKeys func() []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return combobox.Root[string]{
			Items:      grouped,
			FilterMode: behavior.FilterFuzzy,
			View: core.View{Label: "Fruit", Children: []core.Node{
				combobox.Input{View: core.Input{TestID: "input"}},
				combobox.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
					combobox.List[string]{View: core.View{TestID: "list"}, Row: row},
				}}},
			}},
		}
	}, contract.Desktop)
	shownKeys = func() []string {
		var out []string
		for _, v := range app.Query("role:option") {
			out = append(out, strings.TrimPrefix(v.Props.TestID, "opt-"))
		}
		return out
	}
	app.Type("id:input", "pl")
	if got := shownKeys(); !slices.Equal(got, []string{"plum", "apple"}) {
		t.Fatalf("fuzzy ranks plum first: %v", got)
	}
	if v := app.Find("id:text-plum"); v.Text != "Plum" || len(v.Spans) != 2 || v.Spans[0].End != 2 || v.Spans[0].Style.Font.Weight != core.FontWeightBold {
		t.Fatalf("plum text = %q spans = %+v", v.Text, v.Spans)
	}
	app.Clear("id:input")
	app.Type("id:input", "sour")
	if got := shownKeys(); !slices.Equal(got, []string{"cherry"}) {
		t.Fatalf("keywords match: %v", got)
	}
}

func TestCreateAsyncMinLengthAndAgent(t *testing.T) {
	var (
		items  *core.Signal[[]combobox.Item[string]]
		value  []string
		bridge *agent.Bridge
		fail   bool
		now    bool
		finish func()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		items = core.NewSignalFunc(cx, slices.Clone(grouped), func(a, b []combobox.Item[string]) bool { return false })
		return combobox.Root[string]{
			ItemsFunc:     items.Get,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			OnCreate: func(text string, done func(string, error)) {
				finish = func() {
					if fail {
						done("", errors.New("taken"))
						return
					}
					key := strings.ToLower(text)
					items.Set(append(items.GetUntracked(), combobox.Item[string]{Value: key, Label: text}))
					done(key, nil)
				}
				if now {
					finish()
				}
			},
			View: core.View{Label: "Fruit", Children: []core.Node{
				combobox.Input{View: core.Input{TestID: "input"}},
				combobox.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
					combobox.List[string]{View: core.View{TestID: "list"}, Row: row},
					combobox.Create{MinLength: 3, View: core.View{TestID: "create"}},
				}}},
			}},
		}
	}, contract.Desktop)
	log := contract.Changes(app, bridge)
	app.Type("id:input", "Ki")
	if app.Exists("id:create") {
		t.Fatal("create shown under MinLength")
	}
	app.Type("id:input", "wi")
	if !app.Exists("id:create") || app.Find("id:create").Props.Label != `Create "Kiwi"` {
		t.Fatal("create should show for text naming no item")
	}
	// Enter with nothing highlighted creates; the part is pending until done.
	fail = true
	app.Key("enter")
	if !app.Find("id:create").Props.Busy {
		t.Fatal("create should be busy while OnCreate runs")
	}
	app.Post(finish)
	app.Settle()
	if len(value) != 0 || app.Find("id:create").Props.Busy {
		t.Fatalf("a failed create selected %v", value)
	}
	fail = false
	app.Key("down")
	contract.CheckFocus(t, app, "id:input")
	app.Key("enter")
	app.Post(finish)
	app.Settle()
	if !slices.Equal(value, []string{"kiwi"}) || app.Find("id:input").Text != "Kiwi" || app.Exists("id:content") {
		t.Fatalf("created: value=%v text=%q", value, app.Find("id:input").Text)
	}
	log.Expect(t, contract.ChangeCheck{Key: "value", Reason: "create", Source: "keyboard", After: "kiwi"})

	now = true
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "create", Args: []any{"Fig"}}})
		if !res.OK {
			t.Errorf("create: %+v", res)
		}
	})
	app.Settle()
	if !slices.Equal(value, []string{"fig"}) {
		t.Fatalf("agent create = %v", value)
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "create", Args: []any{"apple"}}}); res.OK {
			t.Error("created an item that exists")
		}
	})
	app.Settle()
}

func TestCustomValueRevertAndEmptyItems(t *testing.T) {
	var bridge *agent.Bridge
	start := func(t *testing.T, custom bool) *nsgotest.App {
		return nsgotest.Start(t, func(cx *core.Scope) core.Node {
			bridge = agent.New(cx, agent.Options{})
			return core.View{Children: []core.Node{
				core.View{TestID: "outside", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "Elsewhere"}}},
				combobox.Root[string]{
					Items:             grouped,
					EmptyItems:        []combobox.Item[string]{{Value: "plum", Label: "Plum"}},
					AllowCustomValue:  custom,
					DefaultValue:      []string{"cherry"},
					DefaultInputValue: "Cherry",
					View: core.View{Label: "Fruit", Children: []core.Node{
						combobox.Input{View: core.Input{TestID: "input"}},
						combobox.Value[string]{View: core.View{TestID: "value"}, Placeholder: "Pick one"},
						combobox.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
							combobox.List[string]{View: core.View{TestID: "list"}, Row: row},
						}}},
					}},
				},
			}}
		}, contract.Desktop)
	}
	t.Run("revert", func(t *testing.T) {
		app := start(t, false)
		app.Clear("id:input")
		if !app.Exists("id:opt-plum") || app.Exists("id:opt-apple") {
			t.Fatal("an empty input lists the empty items")
		}
		app.Type("id:input", "xyz")
		app.Press("id:outside")
		if app.Find("id:input").Text != "Cherry" {
			t.Fatalf("text kept: %q", app.Find("id:input").Text)
		}
		if !strings.Contains(app.Dump(), `"Cherry"`) {
			t.Fatal("Value should show the selected label")
		}
	})
	t.Run("custom", func(t *testing.T) {
		app := start(t, true)
		app.Clear("id:input")
		app.Type("id:input", "Durian")
		app.Press("id:outside")
		if app.Find("id:input").Text != "Durian" {
			t.Fatalf("custom text lost: %q", app.Find("id:input").Text)
		}
		if !strings.Contains(app.Dump(), `"Pick one"`) {
			t.Fatal("the selection the text no longer names should clear")
		}
		app.Post(func() {
			res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "setValue", Args: []any{"Rambutan"}}})
			if !res.OK || bridge.Snapshot()[0].State["inputValue"] != "Rambutan" {
				t.Errorf("custom setValue: %+v", res)
			}
		})
		app.Settle()
	})
}

func TestAsyncOptionsStatusLoadMoreAndCount(t *testing.T) {
	var loads []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		text := core.NewSignal(cx, "")
		opts := behavior.NewAsyncOptions(cx, behavior.AsyncOptionsConfig[combobox.Item[string]]{
			Query:     text.Get,
			MinLength: 1,
			Load: func(ctx context.Context, q string, page int) ([]combobox.Item[string], bool, error) {
				loads = append(loads, fmt.Sprintf("%s#%d", q, page))
				if q == "zz" {
					return nil, false, errors.New("offline")
				}
				var out []combobox.Item[string]
				for i := range 3 {
					n := page*3 + i
					out = append(out, combobox.Item[string]{Value: fmt.Sprint(n), Label: fmt.Sprintf("%s %d", q, n)})
				}
				return out, page == 0, nil
			},
		})
		return combobox.Root[string]{
			ItemsFunc:          opts.Items,
			NoFilter:           true,
			Loading:            opts.Loading,
			Error:              opts.Err,
			OnLoadMore:         opts.LoadMore,
			InputValue:         text.Get,
			OnInputValueChange: func(v string, _ *primitive.Details) { text.Set(v) },
			View: core.View{Label: "City", Children: []core.Node{
				combobox.Input{View: core.Input{TestID: "input"}},
				combobox.Content{View: core.Overlay{TestID: "content", Children: []core.Node{
					combobox.Status{View: core.View{TestID: "status"}},
					combobox.List[string]{View: core.View{TestID: "list"}, Row: row},
					combobox.Empty{View: core.View{TestID: "empty", Children: []core.Node{core.Text{Content: "None"}}}},
				}}},
			}},
		}
	}, contract.Desktop)
	app.Type("id:input", "ber")
	if !strings.Contains(app.Dump(), `"Loading"`) || app.Exists("id:empty") {
		t.Fatal("status should say Loading and Empty wait")
	}
	if !app.FindMounted("id:list").Props.Busy {
		t.Fatal("the list is busy while loading")
	}
	app.Advance(behavior.DefaultAsyncDebounce)
	app.WaitUntil(time.Second, func() bool { return app.Exists("id:opt-2") })
	app.Advance(combobox.CountAnnounceDelay)
	contract.Announced(t, app, "3 results")
	// The highlight reaching the end loads the next page.
	app.Key("end")
	for range 3 {
		app.Key("down")
	}
	app.WaitUntil(time.Second, func() bool { return app.Exists("id:opt-5") })
	if !slices.Equal(loads, []string{"ber#0", "ber#1"}) {
		t.Fatalf("loads = %v", loads)
	}
	app.Clear("id:input")
	app.Type("id:input", "zz")
	app.Advance(behavior.DefaultAsyncDebounce)
	app.WaitUntil(time.Second, func() bool { return strings.Contains(app.Dump(), `"offline"`) })
}

func TestVirtualListSheetAndPattern(t *testing.T) {
	var (
		value  []string
		bridge *agent.Bridge
	)
	items := make([]combobox.Item[string], 300)
	for i := range items {
		items[i] = combobox.Item[string]{Value: fmt.Sprintf("c%d", i), Label: fmt.Sprintf("City %03d", i)}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return combobox.Root[string]{
			Items:         items,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			View: core.View{Label: "City", Children: []core.Node{
				combobox.Input{View: core.Input{TestID: "input"}},
				combobox.Content{Presentation: behavior.PresentSheet, View: core.Overlay{TestID: "content", Children: []core.Node{
					combobox.Input{View: core.Input{TestID: "sheet-input"}},
					combobox.VirtualList[string]{
						View:          core.List{TestID: "scroller", Style: core.Style{Height: core.Pt(200)}},
						EstimatedSize: 20,
						Row: func(cx *core.Scope, it combobox.Item[string], r behavior.VirtualRow) core.Node {
							id := "opt-" + it.Value
							if r.Kept {
								id += "-kept"
							}
							return combobox.Option[string]{Value: it.Value, View: core.View{TestID: id, Style: core.Style{Height: core.Pt(20)},
								Children: []core.Node{core.Text{Content: it.Label}}}}
						},
					},
				}}},
			}},
		}
	}, contract.Desktop)
	app.Focus("id:input")
	app.Key("down")
	app.Settle()
	if !app.Exists("id:content") || !app.Find("id:sheet-input").Focused {
		t.Fatalf("the sheet should open with its input focused\n%s", app.Dump())
	}
	for range 30 {
		app.Key("pagedown")
	}
	app.Settle()
	last := "id:opt-c299"
	if !app.Exists(last) {
		t.Fatalf("pagedown should reveal the last option\n%s", app.Dump())
	}
	if d := app.Find(last).Props.Description; d != "300 of 300" {
		t.Fatalf("description = %q", d)
	}
	app.Key("enter")
	if !slices.Equal(value, []string{"c299"}) || app.Exists("id:content") {
		t.Fatalf("enter in the sheet: %v", value)
	}
	contract.CheckFocus(t, app, "id:input")
	app.Key("down")
	app.Drag("id:content", core.Point{Y: 120})
	if app.Exists("id:content") {
		t.Fatal("a swipe down should close the sheet")
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{RequiredLabels: []string{"City"}})
}

func TestMultiplePatternRTLChipsAndAgent(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return combobox.Root[string]{
			Items:    grouped,
			Multiple: true,
			View:     core.View{Label: "Fruit", Children: chipParts()},
		}
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternCombobox, contract.PatternOptions{
		Trigger:  "id:input",
		Content:  "id:content",
		Items:    []string{"id:opt-apple", "id:opt-pear", "id:opt-cherry", "id:opt-plum", "id:opt-peach"},
		Disabled: []string{"id:opt-peach"},
	})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Fruit"},
		Components: []contract.ComponentCheck{{
			Ref: "Fruit", Kind: "combobox", State: map[string]any{"multiple": true},
			Actions: []string{"clear", "selectAll", "setValue", "toggle"},
		}},
	})
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "selectAll"}})
		if !res.OK || len(bridge.Snapshot()[0].State["value"].([]string)) != 4 {
			t.Errorf("selectAll: %+v", res)
		}
	})
	app.Settle()
	// In RTL, Right in the empty input reaches the last chip and Left goes on.
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
	app.Focus("id:input")
	app.Key("right")
	contract.CheckFocus(t, app, "id:chip-plum")
	app.Key("right")
	contract.CheckFocus(t, app, "id:chip-cherry")
	app.Key("left")
	app.Key("left")
	contract.CheckFocus(t, app, "id:input")
}
