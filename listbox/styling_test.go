package listbox_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/listbox"
)

func TestListboxSlotsAndStates(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		option := func(value string, disabled bool) core.Node {
			v := core.View{TestID: value, Label: value, Style: core.Style{Height: core.Pt(20)}, Children: []core.Node{
				listbox.ItemIndicator{KeepMounted: true, View: probe.Bind(core.View{TestID: value + "-mark"})},
				listbox.ItemIcon{View: probe.Bind(core.View{TestID: value + "-icon"})},
			}}
			if disabled {
				v.Disabled = func() bool { return true }
			}
			return listbox.Option[string]{Value: value, View: probe.Bind(v)}
		}
		return core.View{Children: []core.Node{
			listbox.Root[string]{DefaultValue: []string{"a"}, View: probe.Bind(core.View{TestID: "root", Label: "Letters", Children: []core.Node{
				listbox.Group{View: probe.Bind(core.View{TestID: "group", Children: []core.Node{
					listbox.GroupLabel{View: probe.Bind(core.View{TestID: "group-label", Children: []core.Node{core.Text{Content: "First"}}})},
					option("a", false), option("b", false), option("c", true),
				}})},
			}})},
			listbox.Root[string]{
				Items: []listbox.Item[string]{{Value: "x"}, {Value: "y"}},
				View: core.View{Label: "Virtual", Children: []core.Node{
					listbox.VirtualList[string]{
						View: core.List{TestID: "scroller", Style: core.Style{Height: core.Pt(100)}},
						Row: func(cx *core.Scope, it listbox.Item[string], _ behavior.VirtualRow) core.Node {
							return listbox.Option[string]{Value: it.Value, View: probe.Bind(core.View{TestID: "v-" + it.Value, Style: core.Style{Height: core.Pt(20)}})}
						},
					},
				}},
			},
		}}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=listbox", "orientation=vertical"})
	probe.CheckData(t, app, "id:group", []string{"slot=listbox-group"})
	probe.CheckData(t, app, "id:group-label", []string{"slot=listbox-group-label"})
	probe.CheckData(t, app, "id:a", []string{"slot=listbox-item", "selected"}, "disabled")
	probe.CheckData(t, app, "id:a-mark", []string{"slot=listbox-item-indicator", "selected"})
	probe.CheckData(t, app, "id:a-icon", []string{"slot=listbox-item-icon", "selected"})
	probe.CheckData(t, app, "id:c", []string{"disabled"}, "selected")

	app.Focus("id:a")
	app.Key("down")
	probe.CheckData(t, app, "id:b", []string{"highlighted", "selected"})
	probe.CheckData(t, app, "id:b-mark", []string{"highlighted"})

	if !app.Exists("id:scroller") || !app.Exists("id:v-x") || app.Find("id:scroller").Props.Role != core.RoleListbox {
		t.Fatalf("the VirtualList renders its rows in a base.List, the listbox\n%s", app.Dump())
	}
	probe.CheckData(t, app, "id:v-x", []string{"slot=listbox-item"}, "selected")
	app.Press("id:v-y")
	probe.CheckData(t, app, "id:v-y", []string{"slot=listbox-item", "selected", "highlighted"})
	probe.CheckData(t, app, "id:v-x", nil, "selected", "highlighted")
}
