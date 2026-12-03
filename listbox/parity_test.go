package listbox_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/listbox"
	"github.com/oneo-me/nsgo-ui/primitive"
)

func TestHorizontalVirtualFocusMirrorsAndAnnounces(t *testing.T) {
	var (
		value  []string
		bridge *agent.Bridge
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return listbox.Root[string]{
			Orientation:   listbox.Horizontal,
			VirtualFocus:  true,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			View: core.View{Label: "Fruit", TestID: "list", Style: core.Style{Direction: core.Row},
				Children: options()},
		}
	}, contract.Desktop)
	log := contract.Changes(app, bridge)
	app.Key("tab")
	contract.CheckFocus(t, app, "id:list")
	app.Key("right")
	app.Key("right")
	contract.CheckFocus(t, app, "id:list")
	if !slices.Equal(value, []string{"apricot"}) {
		t.Fatalf("right should move the selection with the highlight: %v", value)
	}
	if !app.Find("id:opt-apricot").Props.Selected {
		t.Fatal("apricot not selected")
	}
	contract.Announced(t, app, "Apple", "Apricot")
	app.Key("down")
	if !slices.Equal(value, []string{"apricot"}) {
		t.Fatalf("down moved a horizontal list: %v", value)
	}
	app.Key("c")
	if !slices.Equal(value, []string{"cherry"}) {
		t.Fatalf("typeahead on the list = %v", value)
	}
	log.Expect(t, contract.ChangeCheck{Label: "Fruit", Key: "value", After: "cherry", Reason: "listNavigation", Source: "keyboard"})
	app.Post(func() {
		c := bridge.Snapshot()[0]
		if c.State["orientation"] != "horizontal" {
			t.Errorf("state = %v", c.State)
		}
	})
	app.Settle()

	contract.CheckRTL(t, app, contract.PatternOptions{
		LayoutOnly: true,
		Items:      []string{"id:opt-apple", "id:opt-apricot", "id:opt-blueberry", "id:opt-cherry"},
		Disabled:   []string{"id:opt-banana"},
	})
}

func TestVirtualFocusMultipleSpaceAndRanges(t *testing.T) {
	var value []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return listbox.Root[string]{
			Multiple:      true,
			VirtualFocus:  true,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			View:          core.View{Label: "Fruit", TestID: "list", Children: options()},
		}
	}, contract.Desktop)
	app.Focus("id:list")
	app.Key("down")
	app.Key("space")
	if !slices.Equal(value, []string{"apple"}) {
		t.Fatalf("space = %v", value)
	}
	if !app.Find("id:list").Focused {
		t.Fatal("the focus left the list")
	}
	app.Key("mod+shift+end")
	if !slices.Equal(value, []string{"apple", "apricot", "blueberry", "cherry"}) {
		t.Fatalf("mod+shift+end = %v", value)
	}
	app.Key("enter")
	if !slices.Equal(value, []string{"apple", "apricot", "blueberry"}) {
		t.Fatalf("enter toggles cherry off: %v", value)
	}
	// Enter made cherry the anchor: the range runs from it to the first.
	app.Key("mod+shift+home")
	if !slices.Equal(value, []string{"apple", "apricot", "blueberry", "cherry"}) {
		t.Fatalf("mod+shift+home from the anchor = %v", value)
	}
	app.Press("id:opt-apricot")
	app.PressWith("id:opt-cherry", core.Modifiers{Shift: true})
	if !slices.Equal(value, []string{"apricot", "blueberry", "cherry"}) {
		t.Fatalf("shift press = %v", value)
	}
}

func many(n int) []listbox.Item[string] {
	out := make([]listbox.Item[string], n)
	for i := range out {
		out[i] = listbox.Item[string]{Value: fmt.Sprintf("t%d", i), Label: fmt.Sprintf("Task %03d", i), Disabled: i == 3}
	}
	return out
}

func TestPageKeysDeselectableAndReadOnly(t *testing.T) {
	var (
		value    *core.Signal[[]string]
		readOnly *core.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
		readOnly = core.NewSignal(cx, false)
		var children []core.Node
		for _, it := range many(25) {
			disabled := it.Disabled
			children = append(children, listbox.Option[string]{Value: it.Value, View: core.View{
				TestID: it.Value, Label: it.Label, Disabled: func() bool { return disabled },
				Children: []core.Node{
					core.Text{Content: it.Label},
					listbox.ItemIndicator{View: core.View{TestID: "check-" + it.Value, Style: core.Style{Height: core.Pt(4)}}},
					listbox.ItemIcon{View: core.View{TestID: "icon-" + it.Value, Style: core.Style{Height: core.Pt(4)}}},
				},
			}})
		}
		return listbox.Root[string]{
			Deselectable:  true,
			Value:         value.Get,
			OnValueChange: func(v []string, _ *primitive.Details) { value.Set(v) },
			ReadOnly:      readOnly.Get,
			View:          core.View{Label: "Tasks", TestID: "list", Children: children},
		}
	}, contract.Desktop)
	app.Key("tab")
	contract.CheckFocus(t, app, "id:t0")
	app.Key("pagedown")
	contract.CheckFocus(t, app, "id:t10") // ten rows on, as base.ListNav pages
	app.Key("pagedown")
	app.Key("pagedown")
	contract.CheckFocus(t, app, "id:t24")
	app.Key("pageup")
	contract.CheckFocus(t, app, "id:t14")
	if !slices.Equal(value.Get(), []string{"t14"}) {
		t.Fatalf("value = %v", value.Get())
	}
	if !app.Exists("id:check-t14") || app.Exists("id:check-t13") {
		t.Fatal("the indicator shows on the selected option alone")
	}
	if icon := app.Find("id:icon-t14"); !icon.Props.ElementsHidden {
		t.Fatal("the icon should be hidden from assistive technology")
	}
	app.Key("space")
	if len(value.Get()) != 0 {
		t.Fatalf("space on the selected option of a deselectable list = %v", value.Get())
	}
	app.Press("id:t5")
	if !slices.Equal(value.Get(), []string{"t5"}) {
		t.Fatalf("press = %v", value.Get())
	}
	app.Post(func() { readOnly.Set(true) })
	app.Settle()
	app.Key("tab") // a press leaves the focus; Tab enters on the selected option
	app.Key("down")
	contract.CheckFocus(t, app, "id:t6") // the keys still move while read-only
	app.Press("id:t9")
	if !slices.Equal(value.Get(), []string{"t5"}) {
		t.Fatalf("read-only changed to %v", value.Get())
	}
}

func TestVirtualListPositionsAndLoadMore(t *testing.T) {
	var (
		items  *core.Signal[[]listbox.Item[string]]
		value  []string
		loaded int
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		all := many(600)
		for i := range all {
			all[i].Group = fmt.Sprintf("Week %d", i/100+1)
		}
		items = core.NewSignalFunc(cx, all, func(a, b []listbox.Item[string]) bool { return false })
		return listbox.Root[string]{
			ItemsFunc:     items.Get,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
			OnLoadMore:    func() { loaded++ },
			View: core.View{Label: "Tasks", TestID: "list", Children: []core.Node{
				listbox.VirtualList[string]{
					View:          core.List{TestID: "scroller", Style: core.Style{Height: core.Pt(200)}},
					EstimatedSize: 20,
					Heading: func(cx *core.Scope, group string) core.Node {
						return listbox.GroupLabel{View: core.View{Children: []core.Node{core.Text{Content: group}}}}
					},
					Row: func(cx *core.Scope, it listbox.Item[string], row behavior.VirtualRow) core.Node {
						id := it.Value
						if row.Kept {
							id += "-kept"
						}
						return listbox.Option[string]{Value: it.Value, View: core.View{
							TestID: id, Style: core.Style{Height: core.Pt(20)},
							Children: []core.Node{core.Text{Content: it.Label}},
						}}
					},
				},
			}},
		}
	}, contract.Desktop)
	// The option is the row base.List makes around the Option's content.
	row := func(id string) *nsgotest.View { return app.Find(id).Parent }
	app.Key("tab")
	if !row("id:t0").Focused {
		t.Fatalf("tab should focus the first option\n%s", app.Dump())
	}
	if p := row("id:t0").Props.Position; p.PosInSet != 1 || p.SetSize != 600 {
		t.Fatalf("position = %+v", p)
	}
	app.Key("end")
	app.Settle()
	if !app.Exists("id:t599") || !row("id:t599").Focused {
		t.Fatalf("end should reveal and focus the last option\n%s", app.Dump())
	}
	if p := row("id:t599").Props.Position; p.PosInSet != 600 || p.SetSize != 600 {
		t.Fatalf("position = %+v", p)
	}
	if !slices.Equal(value, []string{"t599"}) || loaded == 0 {
		t.Fatalf("value = %v loaded = %d", value, loaded)
	}
	app.Press("id:t598")
	if !slices.Equal(value, []string{"t598"}) {
		t.Fatalf("a press should select t598, value = %v", value)
	}
}

func TestGroupLabelNamesGroup(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return listbox.Root[string]{View: core.View{Label: "Fruit", TestID: "list", Children: []core.Node{
			listbox.Group{View: core.View{TestID: "group", Children: []core.Node{
				listbox.GroupLabel{View: core.View{TestID: "heading", Children: []core.Node{core.Text{Content: "Berries"}}}},
				listbox.Option[string]{Value: "blueberry", View: core.View{TestID: "blueberry", Label: "Blueberry"}},
			}}},
		}}}
	}, contract.Desktop)
	g := app.Find("id:group")
	if g.Props.Role != core.RoleGroup || g.Props.LabelledBy == nil || len(*g.Props.LabelledBy) != 1 || (*g.Props.LabelledBy)[0] != app.Find("id:heading").ID {
		t.Fatalf("group props = %+v", g.Props)
	}
}

func TestAgentHorizontalReadyAndPattern(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return listbox.Root[string]{
			Orientation: listbox.Horizontal,
			View:        core.View{Label: "Fruit", TestID: "list", Style: core.Style{Direction: core.Row}, Children: options()},
		}
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternListbox, contract.PatternOptions{
		Selector: "id:list", ForwardKey: "right", BackwardKey: "left",
		Items:    fruitOptions.Items,
		Disabled: fruitOptions.Disabled,
	})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Fruit"},
		Components: []contract.ComponentCheck{{
			Ref: "Fruit", Kind: "listbox", State: map[string]any{"orientation": "horizontal"},
			Actions: []string{"clear", "setValue", "toggle"},
			Items:   []string{"apple", "apricot", "banana", "blueberry", "cherry"},
		}},
	})
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Fruit", Action: "setValue", Args: []any{"Cherry"}}}); !res.OK {
			t.Errorf("setValue: %+v", res)
		}
	})
	app.Settle()
	if !app.Find("id:opt-cherry").Props.Selected {
		t.Fatal("agent selection not shown")
	}
}

func TestVirtualListMultipleCancelAndSelectAll(t *testing.T) {
	var (
		value  *core.Signal[[]string]
		cancel bool
		reason behavior.Reason
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignalFunc(cx, []string{"c"}, slices.Equal[[]string])
		return listbox.Root[string]{
			Multiple: true,
			Value:    value.Get,
			OnValueChange: func(v []string, d *primitive.Details) {
				reason = d.Reason
				if cancel {
					d.Cancel()
					return
				}
				value.Set(v)
			},
			Items: []listbox.Item[string]{{Value: "a"}, {Value: "b"}, {Value: "c", Disabled: true}, {Value: "d"}},
			View: core.View{Label: "Letters", Children: []core.Node{
				listbox.VirtualList[string]{
					View: core.List{TestID: "list", Style: core.Style{Height: core.Pt(200)}},
					Row: func(cx *core.Scope, it listbox.Item[string], _ behavior.VirtualRow) core.Node {
						return listbox.Option[string]{Value: it.Value, View: core.View{TestID: it.Value, Style: core.Style{Height: core.Pt(20)},
							Children: []core.Node{core.Text{Content: it.Value}}}}
					},
				},
			}},
		}
	}, contract.Desktop)
	if !app.Find("id:list").Props.MultiSelectable {
		t.Fatal("the list should be multi-selectable")
	}
	app.Press("id:a")
	if !slices.Equal(value.Get(), []string{"c", "a"}) || reason != behavior.ReasonItemPress {
		t.Fatalf("a press should add a: %v (%v)", value.Get(), reason)
	}
	app.Key("down") // the cursor moves apart from the selection
	if !slices.Equal(value.Get(), []string{"c", "a"}) {
		t.Fatalf("the arrows should not select: %v", value.Get())
	}
	cancel = true
	app.Key("space")
	if !slices.Equal(value.Get(), []string{"c", "a"}) || app.Find("id:b").Parent.Props.Selected {
		t.Fatalf("a canceled change should keep the value: %v", value.Get())
	}
	cancel = false
	app.Key("mod+a")
	got := slices.Clone(value.Get())
	slices.Sort(got)
	if !slices.Equal(got, []string{"a", "b", "c", "d"}) || reason != behavior.ReasonKeyboard {
		t.Fatalf("mod+a should select every enabled option and keep c: %v (%v)", value.Get(), reason)
	}
	app.Key("mod+a")
	if !slices.Equal(value.Get(), []string{"c"}) {
		t.Fatalf("mod+a again should clear the enabled options and keep c: %v", value.Get())
	}
}
