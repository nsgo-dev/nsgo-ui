package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo-ui/pkg/tabs"
	"github.com/nsgo-dev/nsgo-ui/pkg/toggle"
	"github.com/nsgo-dev/nsgo-ui/pkg/toolbar"
	"github.com/nsgo-dev/nsgo/core"
)

// switchesSection shows tabs, segmented controls, toggles, a toolbar and a
// radio group with indicators: document tabs under a sliding underline that
// close onto their neighbor and keep a draft while an agent switches them,
// a zoom control whose thumb follows the pointer, text style toggles
// submitted with a form, a toolbar with a group, a separator, a find field,
// a font size, a menu and a help link, and shipping options with an
// animated dot, all of which a lock makes read-only.
func switchesSection(t theme) core.Node {
	return agent.Section{
		Label: "Switches",
		Style: t.card(),
		Children: []core.Node{
			title("Switches"),
			core.Func(switches),
		},
	}
}

func switches(cx *core.Scope) core.Node {
	t := newTheme(cx)
	docs := core.NewSignalFunc(cx, []string{"readme", "notes", "todo", "changelog"}, slices.Equal[[]string])
	tabLog := core.NewSignal(cx, "")
	locked := core.NewSignal(cx, false)
	zoom := core.NewSignal(cx, "100")
	submitted := core.NewSignal(cx, "")
	size := core.NewSignal(cx, 14.0)
	inserted := core.NewSignal(cx, "")
	shipping := core.NewSignal(cx, "standard")
	readOnly := locked.Get

	// The indicator takes the tab's whole box; its child draws the line.
	underline := core.Style{JustifyContent: core.JustifyEnd, Transition: core.Transition{Duration: 200}}
	thumb := core.Style{CornerRadius: 6, Background: t.Border(), Transition: core.Transition{Duration: 200}}

	docTab := func(cx *core.Scope, doc func() string, _ func() int) core.Node {
		d := doc()
		return tabs.Tab{Value: d, View: core.View{TestID: "doc-" + d, Label: d, Style: core.Style{Direction: core.Row, Gap: 4, Padding: core.Symmetric(6, 10)},
			Children: []core.Node{core.Text{Content: d}, tabs.TabIcon{Mirror: true, View: core.View{Children: text("›")}}}}}
	}
	docPanel := func(cx *core.Scope, doc func() string, _ func() int) core.Node {
		d := doc()
		// Lazy: a person's switch unmounts it, an agent's keeps the draft.
		return tabs.Panel{Value: d, Lazy: true, View: core.View{TestID: "doc-panel-" + d, Style: core.Style{Padding: core.Symmetric(8, 0)}, Children: []core.Node{
			core.Input{TestID: "draft-" + d, Label: "Draft of " + d, Placeholder: "Write in " + d + "…"},
		}}}
	}
	closeCurrent := func(current string) {
		docs.Set(slices.DeleteFunc(slices.Clone(docs.GetUntracked()), func(d string) bool { return d == current }))
	}
	current := core.NewSignal(cx, "readme")

	styleItem := func(value, label string) core.Node {
		return toggle.Item{Value: value, View: core.View{TestID: "style-" + value, Label: label, Style: t.control(), Children: []core.Node{
			toggle.Icon{View: core.View{Class: "opacity-40 data-pressed:opacity-100", Children: text(label[:1])}},
		}}}
	}
	button := func(id, label string, press func()) core.View {
		return core.View{TestID: id, Label: label, Style: t.control(), Children: text(label), OnPress: func(core.PressEvent) { press() }}
	}
	ship := func(value, label string) core.Node {
		return radiogroup.Item{Value: value, View: core.View{TestID: "ship-" + value, Label: label, Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), CornerRadius: 7, BorderWidth: 1, BorderColor: t.Border(), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
				radiogroup.Indicator{View: core.View{TestID: "ship-dot-" + value, Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: t.Accent()},
					Class: "transition-opacity duration-200 data-starting-style:opacity-0 data-ending-style:opacity-0"}},
			}},
			core.Text{Content: label},
		}}}
	}

	return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{
		hstack(8,
			toggle.Root{Pressed: locked.Get, OnPressedChange: func(on bool, _ *primitive.Details) { locked.Set(on) },
				View: core.View{TestID: "switches-lock", Label: "Lock choices", Style: t.control(), Children: []core.Node{
					toggle.Icon{View: core.View{Class: "data-pressed:opacity-100 opacity-50", Children: text("🔒")}},
					core.Text{Content: "Lock"},
				}}},
			core.Text{TestID: "switches-locked", Style: t.caption(), ContentFunc: func() string {
				if locked.Get() {
					return "zoom and shipping are read-only"
				}
				return "everything can change"
			}},
		),

		labelled(t, "Documents (tabs: indicator, closing, kept drafts)", core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
			tabs.Root{
				Value: current.Get,
				OnValueChange: func(v string, d *primitive.Details) {
					current.Set(v)
					tabLog.Set(fmt.Sprintf("%s (%s, %s)", v, d.Reason, d.Source))
				},
				View: core.View{TestID: "docs", Label: "Documents", Children: []core.Node{
					tabs.List{View: core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
						core.Each(docs.Get, func(d string) string { return d }, docTab),
						tabs.Indicator{View: core.View{TestID: "docs-underline", Style: underline, Children: []core.Node{
							core.View{Style: core.Style{Height: core.Pt(2), Background: t.Accent()}},
						}}},
					}}},
					core.Each(docs.Get, func(d string) string { return d }, docPanel),
				}},
			},
			hstack(8,
				core.View(button("docs-close", "Close tab", func() { closeCurrent(current.GetUntracked()) })),
				core.Text{TestID: "docs-log", Style: t.caption(), ContentFunc: func() string { return "selected: " + tabLog.Get() }},
			),
		}}),

		hstack(24,
			labelled(t, "Zoom (segmented: thumb follows the pointer)", segmented.Root{
				Value:         zoom.Get,
				OnValueChange: func(v string, _ *primitive.Details) { zoom.Set(v) },
				ReadOnly:      readOnly,
				View: core.View{TestID: "zoom", Label: "Zoom", Style: core.Style{Direction: core.Row}, Children: []core.Node{
					segmented.Indicator{FollowHover: true, View: core.View{TestID: "zoom-thumb", Style: thumb}},
					segmented.Item{Value: "75", View: core.View{TestID: "zoom-75", Label: "75%", Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: text("75%")}},
					segmented.Item{Value: "100", View: core.View{TestID: "zoom-100", Label: "100%", Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: text("100%")}},
					segmented.Item{Value: "150", View: core.View{TestID: "zoom-150", Label: "150%", Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: text("150%")}},
				}},
			}),
			labelled(t, "Shipping (radiogroup: animated dot, no wrap)", radiogroup.Root{
				Value:         shipping.Get,
				OnValueChange: func(v string, _ *primitive.Details) { shipping.Set(v) },
				ReadOnly:      readOnly,
				NoLoop:        true,
				View: core.View{TestID: "shipping", Label: "Shipping", Style: core.Style{Gap: 6}, Children: []core.Node{
					ship("standard", "Standard"), ship("express", "Express"), ship("pickup", "Pickup"),
				}},
			}),
		),

		labelled(t, "Text style (toggle groups in a form)", form.Root{
			OnSubmit: func(v form.Values, _ *primitive.Details) {
				var parts []string
				for _, name := range []string{"style", "heading"} {
					var vals []string
					for _, x := range v.All(name) {
						vals = append(vals, fmt.Sprint(x))
					}
					parts = append(parts, name+"="+strings.Join(vals, ","))
				}
				submitted.Set(strings.Join(parts, " "))
			},
			View: core.View{Label: "Text style", Style: core.Style{Gap: 8}, Children: []core.Node{
				hstack(8,
					toggle.Group{Name: "style", Multiple: true, DefaultValue: []string{"bold"},
						View: core.View{TestID: "text-style", Label: "Style", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
							styleItem("bold", "Bold"), styleItem("italic", "Italic"), styleItem("underline", "Underline"),
						}}},
					toggle.Group{Name: "heading", Deselectable: true,
						View: core.View{TestID: "heading", Label: "Heading", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
							toggle.Item{Value: "h1", View: core.View{TestID: "heading-h1", Label: "Heading 1", Style: t.control(), Children: text("H1")}},
							toggle.Item{Value: "h2", View: core.View{TestID: "heading-h2", Label: "Heading 2", Style: t.control(), Children: text("H2")}},
						}}},
				),
				hstack(8,
					form.Submit{View: core.View{TestID: "text-style-submit", Label: "Apply", Style: t.control(), Children: text("Apply")}},
					form.ResetButton{View: core.View{TestID: "text-style-reset", Label: "Reset", Style: t.control(), Children: text("Reset")}},
					core.Text{TestID: "text-style-state", Style: t.caption(), ContentFunc: submitted.Get},
				),
			}},
		}),

		labelled(t, "Editor (toolbar: group, separator, find, size, menu, link)", core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
			toolbar.Root{FocusableWhenDisabled: true, View: core.View{TestID: "editor-bar", Label: "Editor", Style: core.Style{Direction: core.Row, Gap: 4, AlignItems: core.AlignCenter}, Children: []core.Node{
				toolbar.Item{View: button("bar-undo", "Undo", func() {})},
				toolbar.Group{View: core.View{Label: "Align", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
					toolbar.Item{View: button("bar-left", "Left", func() {})},
					toolbar.Item{View: button("bar-right", "Right", func() {})},
				}}},
				toolbar.Separator{View: core.View{Style: core.Style{Width: core.Pt(1), Height: core.Pt(20), Background: t.Border()}}},
				toolbar.Input{View: core.Input{TestID: "bar-find", Label: "Find", Placeholder: "Find", Style: core.Style{Width: core.Pt(100)}}},
				numberinput.Root{Value: size.Get, OnValueChange: func(v float64, _ *primitive.Details) { size.Set(v) }, Min: 8, Max: 72,
					View: core.View{Label: "Font size", Children: []core.Node{
						toolbar.Input{View: core.Input{TestID: "bar-size", Style: core.Style{Width: core.Pt(44)}},
							As: func(in core.Input) core.Node { return numberinput.Input{View: in} }},
					}}},
				menu.Root{Label: "Insert", OnSelect: func(v string, _ *primitive.Details) { inserted.Set(v) }, Children: []core.Node{
					toolbar.Item{View: core.View{TestID: "bar-insert", Style: t.control(), Children: text("Insert ▾")},
						As: func(v core.View) core.Node { return menu.Trigger{View: v} }},
					menu.Content{View: core.View{Style: t.panel(), Children: []core.Node{
						menu.Item{Value: "table", View: core.View{TestID: "insert-table", Label: "Table", Style: t.row(), Children: text("Table")}},
						menu.Item{Value: "image", View: core.View{TestID: "insert-image", Label: "Image", Style: t.row(), Children: text("Image")}},
					}}},
				}},
				toolbar.Item{View: core.View{TestID: "bar-publish", Label: "Publish", Style: t.control(), Children: text("Publish"), Disabled: always, OnPress: func(core.PressEvent) {}}},
				toolbar.Link{URL: "https://github.com/nsgo-dev/nsgo-ui", View: core.View{TestID: "bar-help", Label: "Help", Style: t.control(), Children: text("Help ↗")}},
			}}},
			core.Text{TestID: "editor-state", Style: t.caption(), ContentFunc: func() string {
				return fmt.Sprintf("font size %v, inserted %q", size.Get(), inserted.Get())
			}},
		}}),
	}}
}
