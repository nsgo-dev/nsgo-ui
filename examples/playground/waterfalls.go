package main

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/waterfall"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// pageLoad is a page's requests, the ones a script made under it.
var pageLoad = []waterfall.Item[string]{
	{Key: "document", Label: "index.html", Start: 0, Duration: 320, Children: []waterfall.Item[string]{
		{Key: "styles", Label: "styles.css", Start: 120, Duration: 140},
		{Key: "app", Label: "app.js", Start: 130, Duration: 380, Children: []waterfall.Item[string]{
			{Key: "user", Label: "api/user", Start: 520, Duration: 210},
			{Key: "feed", Label: "api/feed", Start: 540, Duration: 640},
		}},
		{Key: "font", Label: "inter.woff2", Start: 300, Duration: 180},
	}},
	{Key: "hero", Label: "hero.avif", Start: 340, Duration: 520},
	{Key: "analytics", Label: "analytics.js", Start: 900, Duration: 260},
	{Key: "beacon", Label: "beacon", Start: 1600, Duration: 40},
}

// pageLoaded is when the page's load event fired.
const pageLoaded = 1240

// waterfallsSection shows waterfall: a page load's requests on a shared
// time axis, expanding into the requests a script made, zoomed and panned
// on the axis or with the buttons, with the load event marked.
func waterfallsSection(t theme) core.Node {
	return agent.Section{
		Label: "Waterfall",
		Style: t.card(),
		Children: []core.Node{
			title("Waterfall"),
			core.Func(func(cx *core.Scope) core.Node { return requests(cx, t) }),
		},
	}
}

func requests(_ *core.Scope, t theme) core.Node {
	ctl := waterfall.NewController[string]()
	const nameWidth, timeWidth = 160, 420
	button := func(id, label string, press func()) core.Node {
		return nsgoui.Button{TestID: "waterfall-" + id, Label: label, Text: label, Variant: ui.ButtonOutline, Size: ui.SizeSmall, OnPress: press}
	}
	fixed := func(w core.Points) core.Style {
		return core.Style{Width: core.Pt(w), MinWidth: core.Pt(w), FlexShrink: core.Shrink(0)}
	}
	// A line at the load event, across the timeline.
	mark := func(id string) core.Node {
		return waterfall.Mark{At: pageLoaded, View: core.View{TestID: id + "-load",
			Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(1)},
			Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
				at := primitive.Var(cx, "waterfall-mark")
				return core.View{StyleFunc: func() core.Style {
					return core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(1),
						Left: core.Pct(float32(at())), Background: t.Danger()}
				}}
			})}}}
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
			button("zoom-in", "Zoom in", func() { _ = ctl.Zoom(2) }),
			button("zoom-out", "Zoom out", func() { _ = ctl.Zoom(0.5) }),
			button("fit", "Fit", func() { _ = ctl.Fit() }),
		}},
		waterfall.Root[string]{
			Controller:      ctl,
			DefaultExpanded: []string{"document"},
			View: core.View{TestID: "waterfall", Label: "Page load", Style: core.Style{BorderWidth: 1, BorderColor: t.Border(), CornerRadius: 8},
				Children: []core.Node{
					waterfall.HeaderRow{View: core.View{Style: core.Style{BorderColor: t.Border(), Padding: core.Symmetric(4, 0)}, Children: []core.Node{
						waterfall.ColumnHeader{View: core.View{Style: fixed(nameWidth).Merge(t.caption()).Merge(core.Style{Padding: core.Edges{Left: 8}}), Children: text("Name")}},
						waterfall.ColumnHeader{View: core.View{Style: fixed(timeWidth), Children: []core.Node{
							waterfall.Axis{View: core.View{TestID: "waterfall-axis", Style: core.Style{Height: core.Pt(18), Overflow: core.Hidden}},
								Tick: func(tick waterfall.TickData) core.Node {
									return waterfall.Tick{View: core.View{Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
										at := primitive.Var(cx, "waterfall-tick")
										return core.Text{Content: tick.Label, StyleFunc: func() core.Style {
											return t.caption().Merge(core.Style{Position: core.Absolute, Left: core.Pct(float32(at()))})
										}}
									})}}}
								}},
						}}},
					}}},
				}},
			List:  core.List{Style: core.Style{Height: core.Pt(220)}},
			Items: func() []waterfall.Item[string] { return pageLoad },
			Row: func(row waterfall.RowData[string]) core.Node {
				id := "waterfall-" + row.Item.Key
				return waterfall.Row{View: core.View{TestID: id, Style: t.row().Merge(core.Style{Padding: core.Symmetric(2, 0)}), Children: []core.Node{
					waterfall.RowHeader{View: core.View{TestID: id + "-name", Style: fixed(nameWidth).Merge(core.Style{Direction: core.Row, Gap: 4,
						Padding: core.Edges{Left: core.Points(8 + 12*(row.Level-1))}, FocusVisible: t.focusRing()}), Children: []core.Node{
						waterfall.Indicator{View: core.View{TestID: id + "-toggle", Style: core.Style{Width: core.Pt(12)},
							Children: []core.Node{core.Text{ContentFunc: func() string { return chevron(row) }}}}},
						core.Text{Content: row.Item.Label},
					}}},
					waterfall.Cell{View: core.View{TestID: id + "-time", Style: fixed(timeWidth).Merge(core.Style{Height: core.Pt(18), Overflow: core.Hidden,
						FocusVisible: t.focusRing()}), Children: []core.Node{
						waterfall.Bar{View: core.View{TestID: id + "-bar", Style: core.Style{Position: core.Absolute, Top: core.Pt(4), Bottom: core.Pt(4), Left: core.Pt(0), Right: core.Pt(0)},
							Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
								start, size := primitive.Var(cx, "waterfall-start"), primitive.Var(cx, "waterfall-size")
								return core.View{StyleFunc: func() core.Style {
									return core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), CornerRadius: 3,
										Left: core.Pct(float32(start())), Width: core.Pct(float32(max(size(), 0.5))), Background: t.Accent()}
								}}
							})}}},
						mark(id),
					}}},
				}}}
			},
		},
	}}
}

// chevron is a row's indicator: which way its branch is open.
func chevron(row waterfall.RowData[string]) string {
	switch {
	case !row.Branch:
		return ""
	case row.Expanded():
		return "▾"
	}
	return "▸"
}
