package main

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/menubar"
	"github.com/nsgo-dev/nsgo-ui/pkg/navigationmenu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// navMenusSection shows menubar (application menu bar with File, Edit and View
// menus) and navigationmenu (horizontal site navigation with a shared Viewport
// and sliding Indicator, plus a vertical click-only sidebar variant).
func navMenusSection(t theme) core.Node {
	return agent.Section{
		Label: "Navigation & Menubar",
		Style: t.card(),
		Children: []core.Node{
			title("Navigation & Menubar"),
			core.Func(navMenus),
		},
	}
}

func navMenus(cx *core.Scope) core.Node {
	t := newTheme(cx)
	last := core.NewSignal(cx, "none")
	autoSave := core.NewSignal(cx, true)
	currentPage := core.NewSignal(cx, "pricing")

	chose := func(v string, d *primitive.Details) {
		last.Set(v + " · " + d.Reason.String())
	}

	barTrigger := func(id, label string) core.View {
		return core.View{
			TestID:   id,
			Label:    label,
			Style:    t.control().Merge(core.Style{Expanded: &core.Style{Background: t.Tint()}}),
			Children: text(label),
		}
	}
	menuPanel := func(id string, children ...core.Node) core.View {
		return core.View{
			TestID:   id,
			Class:    "transition-opacity duration-100 data-starting-style:opacity-0 data-ending-style:opacity-0",
			Style:    t.panel().Merge(core.Style{Width: core.Pt(180), Padding: core.All(4), Gap: 0}),
			Children: children,
		}
	}
	menuRow := func(id, label string, extra ...core.Node) core.View {
		return core.View{
			TestID:   id,
			Label:    label,
			Style:    t.row().Merge(core.Style{Gap: 8}),
			Children: append([]core.Node{core.Text{Content: label, Style: core.Style{FlexGrow: 1}}}, extra...),
		}
	}
	check := func() core.Node {
		return menu.ItemIndicator{View: core.View{Children: []core.Node{core.Text{Content: "✓", Style: ui.TypeBody}}}}
	}

	// Application menubar.
	appBar := menubar.Root{
		View: core.View{
			TestID: "app-menubar",
			Label:  "App bar",
			Style:  core.Style{Direction: core.Row, Gap: 4},
			Children: []core.Node{
				menu.Root{Label: "Workspace", OnSelect: chose, Children: []core.Node{
					menu.Trigger{View: barTrigger("mb-file", "Workspace")},
					menu.Content{View: menuPanel("mb-file-menu",
						menu.Item{Value: "new-doc", View: menuRow("mb-new", "New document")},
						menu.CheckboxItem{
							Value:           "autosave",
							Checked:         autoSave.Get,
							OnCheckedChange: func(v bool, _ *primitive.Details) { autoSave.Set(v) },
							View:            menuRow("mb-autosave", "Auto save", check()),
						},
					)},
				}},
				menu.Root{Label: "Format", OnSelect: chose, Children: []core.Node{
					menu.Trigger{View: barTrigger("mb-edit", "Format")},
					menu.Content{View: menuPanel("mb-edit-menu",
						menu.Item{Value: "cut", View: menuRow("mb-cut", "Indent")},
						menu.Item{Value: "copy", View: menuRow("mb-copy", "Outdent")},
					)},
				}},
				menu.Root{Label: "Window", OnSelect: chose, Children: []core.Node{
					menu.Trigger{View: barTrigger("mb-help", "Window")},
					menu.Content{View: menuPanel("mb-help-menu",
						menu.Item{Value: "about", View: menuRow("mb-about", "Minimize")},
					)},
				}},
			},
		},
	}

	navBtn := func(id, label string) core.View {
		return core.View{
			TestID:   id,
			Label:    label,
			Style:    t.control().Merge(core.Style{Expanded: &core.Style{Background: t.Tint()}}),
			Children: text(label),
		}
	}
	navLink := func(id, label, page string, closeOnSelect bool) core.Node {
		return navigationmenu.Link{
			CloseOnSelect: closeOnSelect,
			Current:       func() bool { return currentPage.Get() == page },
			View: core.View{
				TestID: id,
				Label:  label,
				Style:  t.row().Merge(core.Style{Gap: 6, Selected: &core.Style{Background: t.Tint(), Color: t.Ink()}}),
				OnPress: func(core.PressEvent) {
					currentPage.Set(page)
					last.Set("page:" + page)
				},
				Children: []core.Node{
					core.Text{Content: label, Style: ui.TypeBody},
					navigationmenu.LinkIcon{Mirror: true, View: core.View{Children: text("→")}},
				},
			},
		}
	}

	// Horizontal site navigation menu with shared Viewport and FollowHover Indicator.
	siteNav := navigationmenu.Root{
		View: core.View{
			TestID: "site-nav",
			Label:  "Site nav",
			Style:  core.Style{Gap: 8},
			Children: []core.Node{
				navigationmenu.List{View: core.View{
					TestID: "site-nav-list",
					Style:  core.Style{Direction: core.Row, Gap: 8},
					Children: []core.Node{
						navigationmenu.Item{Value: "docs", View: core.View{Children: []core.Node{
							navigationmenu.Trigger{View: navBtn("nav-docs", "Docs")},
							navigationmenu.Content{View: core.View{
								TestID: "nav-docs-panel",
								Style:  core.Style{Width: core.Pt(260), Padding: core.All(8), Gap: 4},
								Children: []core.Node{
									navLink("nav-start", "Getting started", "start", true),
									navLink("nav-api", "API reference", "api", false),
								},
							}},
						}}},
						navigationmenu.Item{Value: "guides", View: core.View{Children: []core.Node{
							navigationmenu.Trigger{View: navBtn("nav-guides", "Guides")},
							navigationmenu.Content{View: core.View{
								TestID: "nav-guides-panel",
								Style:  core.Style{Width: core.Pt(300), Padding: core.All(8), Gap: 4},
								Children: []core.Node{
									navLink("nav-layout", "Layout", "layout", true),
								},
							}},
						}}},
						navigationmenu.Item{View: core.View{Children: []core.Node{
							navLink("nav-pricing", "Pricing", "pricing", false),
						}}},
						navigationmenu.Indicator{
							FollowHover: true,
							View: core.View{
								TestID: "nav-indicator",
								Class:  "transition-all duration-150",
								Children: []core.Node{
									core.View{Style: core.Style{
										Position:   core.Absolute,
										Left:       core.Pt(0),
										Right:      core.Pt(0),
										Bottom:     core.Pt(0),
										Height:     core.Pt(2),
										Background: t.Accent(),
									}},
								},
							},
						},
					},
				}},
				navigationmenu.Viewport{View: core.View{
					TestID: "nav-viewport",
					Class:  "transition-opacity duration-150 data-starting-style:opacity-0 data-ending-style:opacity-0",
					Style:  t.panel().Merge(core.Style{Padding: core.All(4)}),
				}},
			},
		},
	}

	// Vertical click-only sidebar navigation variant.
	sideNav := navigationmenu.Root{
		Orientation: primitive.Vertical,
		ClickOnly:   true,
		View: core.View{
			TestID: "side-nav",
			Label:  "Sidebar nav",
			Style:  core.Style{Width: core.Pt(200), Gap: 4},
			Children: []core.Node{
				navigationmenu.List{View: core.View{
					Style: core.Style{Direction: core.Column, Gap: 4},
					Children: []core.Node{
						navigationmenu.Item{Value: "workspace", View: core.View{Children: []core.Node{
							navigationmenu.Trigger{View: navBtn("side-ws", "Workspace")},
							navigationmenu.Content{View: core.View{
								TestID: "side-ws-panel",
								Style:  core.Style{Padding: core.Edges{Left: 12}, Gap: 2},
								Children: []core.Node{
									navLink("side-members", "Members", "members", true),
								},
							}},
						}}},
					},
				}},
			},
		},
	}

	return core.View{
		Style: core.Style{Gap: 12},
		Children: []core.Node{
			appBar,
			siteNav,
			sideNav,
			core.Text{
				TestID:      "navmenus-state",
				ContentFunc: func() string { return last.Get() },
				Style:       t.caption(),
			},
		},
	}
}
