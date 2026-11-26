package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/accordion"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/alertdialog"
	"github.com/oneo-me/nsgo-ui/collapsible"
	"github.com/oneo-me/nsgo-ui/combobox"
	"github.com/oneo-me/nsgo-ui/dialog"
	"github.com/oneo-me/nsgo-ui/field"
	"github.com/oneo-me/nsgo-ui/listbox"
	"github.com/oneo-me/nsgo-ui/menu"
	"github.com/oneo-me/nsgo-ui/popover"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/radiogroup"
	"github.com/oneo-me/nsgo-ui/tabs"
	"github.com/oneo-me/nsgo-ui/toolbar"
)

var (
	regions = []struct{ value, label string }{
		{"us-east", "US East"},
		{"eu-west", "EU West"},
		{"eu-central", "EU Central"},
		{"ap-south", "AP South"},
		{"sa-east", "SA East"},
	}
	frameworks = []combobox.Item[string]{
		{Value: "next", Label: "Next.js"},
		{Value: "nuxt", Label: "Nuxt"},
		{Value: "remix", Label: "Remix"},
		{Value: "svelte", Label: "SvelteKit"},
		{Value: "astro", Label: "Astro"},
		{Value: "gatsby", Label: "Gatsby", Disabled: true},
	}
	priorities = []agent.Item{
		{Value: "low", Label: "Low"},
		{Value: "medium", Label: "Medium"},
		{Value: "urgent", Label: "Urgent", Disabled: true},
		{Value: "high", Label: "High"},
	}
)

const disabledRegion = "ap-south"

func always() bool { return true }

// projectSection shows field.Root naming nsgoui controls, a secret input
// and the Select and Slider wrappers.
func projectSection(t theme, s *state) core.Node {
	return agent.Section{
		Label: "Project",
		Style: t.card(),
		Children: []core.Node{
			title("Project"),
			field.Root{
				Label: "Project name",
				DescriptionFunc: func() string {
					return fmt.Sprintf("Shown in dashboards — last edited by %s", s.nameSource.Get())
				},
				Error:    "A project needs a name.",
				Required: always,
				Invalid:  func() bool { return s.projectName.Get() == "" },
				View: core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
					field.Label{View: core.View{Style: t.caption()}},
					nsgoui.Input{
						TestID: "project-name",
						Value:  s.projectName.Get,
						OnChange: func(v string) {
							s.nameSource.Set(agent.Source(t.cx).String())
							s.projectName.Set(v)
						},
					},
					field.Description{View: core.View{Style: t.caption()}},
					field.Error{View: core.View{TestID: "project-name-error", Style: t.caption().Merge(core.Style{Color: t.Danger()})}},
				}},
			},
			field.Root{
				Label:       "API key",
				Description: "Secret — agents can write it but never read it back.",
				View: core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
					field.Label{View: core.View{Style: t.caption()}},
					nsgoui.Input{TestID: "api-key", Masked: true, Value: s.apiKey.Get, OnChange: s.apiKey.Set},
					field.Description{View: core.View{Style: t.caption()}},
				}},
			},
			core.View{
				Style: core.Style{Direction: core.Row, Gap: 16},
				Children: []core.Node{
					core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, FlexBasis: core.Pt(0)}, Children: []core.Node{
						labelled(t, "Visibility", nsgoui.Select[string]{
							Label: "Visibility",
							Value: s.visibility.Get,
							Options: []ui.Option[string]{
								{Value: "private", Label: "Private"},
								{Value: "internal", Label: "Internal"},
								{Value: "public", Label: "Public"},
							},
							OnChange: s.visibility.Set,
						}),
					}},
					core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, FlexBasis: core.Pt(0), Gap: 6}, Children: []core.Node{
						core.Text{
							ContentFunc: func() string { return fmt.Sprintf("Rate limit: %.0f req/s", s.rateLimit.Get()) },
							Style:       t.caption(),
						},
						nsgoui.Slider{Label: "Rate limit", Min: 10, Max: 500, Step: 10, Value: s.rateLimit.Get, OnChange: s.rateLimit.Set},
					}},
				},
			},
		},
	}
}

// renewSection is one of two sections with an "Auto renew" switch, which
// agents tell apart as "Billing > Auto renew" and "Alerts > Auto renew".
func renewSection(t theme, label, testID string, on *core.Signal[bool]) core.Node {
	return agent.Section{
		Label: label,
		Style: t.grow(),
		Children: []core.Node{
			title(label),
			core.View{
				Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter},
				Children: []core.Node{
					core.Text{Content: "Auto renew", Style: ui.TypeBody},
					nsgoui.Switch{Label: "Auto renew", TestID: testID, Checked: on.Get, OnChange: on.Set},
				},
			},
		},
	}
}

// navigationSection shows a toolbar and tabs whose panels hold a radio
// group and a switch agents reveal by selecting their tab.
func navigationSection(t theme, s *state) core.Node {
	tool := func(id, label string, on *core.Signal[bool], disabled bool) core.Node {
		v := core.View{TestID: "tool-" + id, Label: label, Style: t.control(), Children: text(label)}
		if on != nil {
			v.Pressed = on.Get
			v.OnPress = func(core.PressEvent) { on.Set(!on.GetUntracked()) }
		}
		if disabled {
			v.Disabled = always
		}
		return toolbar.Item{View: v}
	}
	tab := func(value, label string, disabled bool) core.Node {
		v := core.View{TestID: "tab-" + value, Label: label, Style: t.control(), Children: text(label)}
		if disabled {
			v.Disabled = always
		}
		return tabs.Tab{Value: value, View: v}
	}
	radio := func(value, label string, disabled bool) core.Node {
		v := core.View{TestID: "plan-" + value, Label: label, Style: t.control(), Children: text(label)}
		if disabled {
			v.Disabled = always
		}
		return radiogroup.Item{Value: value, View: v}
	}
	panel := func(value string, children ...core.Node) core.Node {
		return tabs.Panel{Value: value, View: core.View{TestID: "panel-" + value, Style: core.Style{Gap: 10, Padding: core.Edges{Top: 4}}, Children: children}}
	}
	return agent.Section{
		Label: "Navigation",
		Style: t.card(),
		Children: []core.Node{
			title("Navigation"),
			labelled(t, "Toolbar (toolbar)", toolbar.Root{View: core.View{
				TestID: "formatting",
				Label:  "Formatting",
				Style:  core.Style{Direction: core.Row, Gap: 6},
				Children: []core.Node{
					tool("bold", "Bold", s.bold, false),
					tool("italic", "Italic", nil, true),
					tool("underline", "Underline", s.underline, false),
				},
			}}),
			labelled(t, "Tabs (tabs) with a radio group (radiogroup)", tabs.Root{
				Value:         s.settingsTab.Get,
				OnValueChange: func(v string, _ *primitive.Details) { s.settingsTab.Set(v) },
				View: core.View{Label: "Settings", Style: core.Style{Gap: 10}, Children: []core.Node{
					tabs.List{View: core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
						tab("general", "General", false),
						tab("billing", "Billing", true),
						tab("security", "Security", false),
					}}},
					panel("general", radiogroup.Root{
						Value:         s.plan.Get,
						OnValueChange: func(v string, _ *primitive.Details) { s.plan.Set(v) },
						View: core.View{Label: "Plan", Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
							radio("free", "Free", false),
							radio("team", "Team", true),
							radio("pro", "Pro", false),
						}},
					}),
					panel("billing"),
					panel("security", core.View{
						Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter},
						Children: []core.Node{
							core.Text{Content: "Two-factor auth", Style: ui.TypeBody},
							nsgoui.Switch{TestID: "two-factor", Label: "Two-factor auth", Checked: s.twoFactor.Get, OnChange: s.twoFactor.Set},
						},
					}),
				}},
			}),
		},
	}
}

// disclosureSection shows a collapsible and an accordion whose closed
// content agents reveal.
func disclosureSection(t theme, s *state) core.Node {
	item := func(value, label string, disabled bool, body core.Node) core.Node {
		v := core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
			accordion.Trigger{View: core.View{TestID: "step-" + value, Label: label, Style: t.control(), Children: text(label)}},
			accordion.Content{View: core.View{TestID: "step-" + value + "-content", Style: core.Style{Padding: core.Symmetric(4, 2)}, Children: []core.Node{body}}},
		}}
		if disabled {
			v.Disabled = always
		}
		return accordion.Item{Value: value, View: v}
	}
	return agent.Section{
		Label: "Disclosure",
		Style: t.grow(),
		Children: []core.Node{
			title("Disclosure"),
			labelled(t, "Collapsible (collapsible)", collapsible.Root{View: core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				collapsible.Trigger{View: core.View{TestID: "advanced", Label: "Advanced", Style: t.control(), Children: text("Advanced ▸")}},
				collapsible.Content{View: core.View{TestID: "advanced-content", Children: []core.Node{
					labelled(t, "Webhook URL", nsgoui.Input{Label: "Webhook URL", TestID: "webhook", Value: s.webhook.Get, OnChange: s.webhook.Set}),
				}}},
			}}}),
			labelled(t, "Accordion (accordion)", accordion.Root{
				Collapsible: true,
				View: core.View{Label: "Deployment", Style: core.Style{Gap: 6}, Children: []core.Node{
					item("build", "Build", false, core.View{
						Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter},
						Children: []core.Node{
							core.Text{Content: "Cache dependencies", Style: ui.TypeBody},
							nsgoui.Switch{TestID: "cache", Label: "Cache dependencies", Checked: s.cache.Get, OnChange: s.cache.Set},
						},
					}),
					item("runtime", "Runtime", false, nsgoui.Input{Label: "Node version", TestID: "node-version", Value: s.nodeVersion.Get, OnChange: s.nodeVersion.Set}),
					item("enterprise", "Enterprise", true, core.Text{Content: "Contact sales."}),
				}},
			}),
		},
	}
}

// selectionSection shows a listbox and a filtering combobox.
func selectionSection(t theme, s *state) core.Node {
	var options []core.Node
	for _, r := range regions {
		v := core.View{TestID: "region-" + r.value, Label: r.label, Style: t.row(), Children: text(r.label)}
		if r.value == disabledRegion {
			v.Disabled = always
		}
		options = append(options, listbox.Option[string]{Value: r.value, View: v})
	}
	return agent.Section{
		Label: "Selection",
		Style: t.grow(),
		Children: []core.Node{
			title("Selection"),
			labelled(t, "Region (listbox)", listbox.Root[string]{
				Value:         s.region.Get,
				OnValueChange: func(v []string, _ *primitive.Details) { s.region.Set(v) },
				View:          core.View{TestID: "region", Label: "Region", Style: t.list(), Children: options},
			}),
			labelled(t, "Framework (combobox)", combobox.Root[string]{
				Items:         frameworks,
				Value:         s.framework.Get,
				OnValueChange: func(v []string, _ *primitive.Details) { s.framework.Set(v) },
				View: core.View{Label: "Framework", Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{
					combobox.Input{View: core.Input{TestID: "framework", Placeholder: "Search frameworks", Style: core.Style{FlexGrow: 1, FlexShrink: 1}}},
					combobox.Trigger{View: core.View{TestID: "framework-toggle", Label: "Show frameworks", Style: t.control(), Children: text("▾")}},
					combobox.Content{View: core.Overlay{TestID: "framework-popup", Placement: core.PlaceBottom, Offset: 4, Children: []core.Node{
						core.View{Style: t.list().Merge(core.Style{Width: core.Pt(220)}), Children: []core.Node{
							combobox.Empty{View: core.View{Style: t.row().Merge(t.caption()), Children: text("No framework matches")}},
							combobox.List[string]{
								View: core.View{Style: core.Style{Gap: 2}},
								Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
									it := item()
									return combobox.Option[string]{Value: it.Value, View: core.View{
										TestID:   "framework-" + it.Value,
										Style:    t.row(),
										Children: text(it.Label),
									}}
								},
							},
						}},
					}}},
				}},
			}),
		},
	}
}

// overlaySection shows a dialog, a popover and a menu.
func overlaySection(t theme, s *state) core.Node {
	menuItem := func(value, label string, disabled bool) menu.Item {
		v := core.View{TestID: "action-" + value, Label: label, Style: t.row(), Children: text(label)}
		if disabled {
			v.Disabled = always
		}
		return menu.Item{Value: value, View: v}
	}
	return agent.Section{
		Label: "Overlays",
		Style: t.card(),
		Children: []core.Node{
			title("Overlays"),
			hstack(10,
				dialog.Root{
					Label:        "Rename project",
					Open:         s.renameOpen.Get,
					OnOpenChange: func(open bool, _ *primitive.Details) { s.renameOpen.Set(open) },
					Children: []core.Node{
						dialog.Trigger{View: core.View{TestID: "rename", Style: t.control(), Children: text("Rename… (dialog)")}},
						dialog.Backdrop{View: core.View{Style: t.backdrop()}},
						dialog.Content{View: core.View{TestID: "rename-dialog", Style: t.panel().Merge(core.Style{Width: core.Pt(320)}), Children: []core.Node{
							dialog.Title{View: core.View{Style: ui.TypeTitle, Children: text("Rename project")}},
							dialog.Description{View: core.View{Style: t.caption(), Children: text("The new name shows everywhere at once.")}},
							nsgoui.Input{Label: "New name", TestID: "new-name", Value: s.newName.Get, OnChange: s.newName.Set},
							hstack(8,
								nsgoui.Button{Label: "Save name", Text: "Save", Size: ui.SizeSmall, OnPress: func() {
									if n := s.newName.GetUntracked(); n != "" {
										s.projectName.Set(n)
									}
									s.renameOpen.Set(false)
								}},
								dialog.Close{View: core.View{TestID: "rename-cancel", Style: t.control(), Children: text("Cancel")}},
							),
						}}},
					},
				},
				popover.Root{
					Label: "Filters",
					Children: []core.Node{
						popover.Trigger{View: core.View{TestID: "filters", Style: t.control(), Children: text("Filters (popover)")}},
						popover.Content{Placement: core.PlaceBottom, Offset: 6, View: core.View{TestID: "filters-panel", Style: t.panel().Merge(core.Style{Width: core.Pt(240)}), Children: []core.Node{
							core.View{
								Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter},
								Children: []core.Node{
									core.Text{Content: "Only failing", Style: ui.TypeBody},
									nsgoui.Switch{TestID: "only-failing", Label: "Only failing", Checked: s.onlyFailing.Get, OnChange: s.onlyFailing.Set},
								},
							},
							popover.Close{View: core.View{TestID: "filters-done", Style: t.control(), Children: text("Done")}},
						}}},
					},
				},
				menu.Root{
					Label:    "Actions",
					OnSelect: func(v string, _ *primitive.Details) { s.lastAction.Set(v) },
					Children: []core.Node{
						menu.Trigger{View: core.View{TestID: "actions", Style: t.control(), Children: text("Actions ▾ (menu)")}},
						menu.Content{Placement: core.PlaceBottom, Offset: 6, View: core.View{TestID: "actions-menu", Style: t.list().Merge(core.Style{Width: core.Pt(200)}), Children: []core.Node{
							menuItem("duplicate", "Duplicate", false),
							menuItem("archive", "Archive", false),
							menu.Separator{View: core.View{Style: core.Style{Height: core.Pt(1), Background: t.Border(), Margin: core.Symmetric(4, 0)}}},
							menu.Group{View: core.View{Label: "Export", Children: []core.Node{
								menuItem("export-json", "Export JSON", false),
								menuItem("export-csv", "Export CSV", false),
							}}},
							menuItem("transfer", "Transfer", true),
						}}},
					},
				},
			),
			core.Text{
				TestID: "last-action",
				ContentFunc: func() string {
					if a := s.lastAction.Get(); a != "" {
						return "Last action: " + a
					}
					return "No action yet"
				},
				Style: t.caption(),
			},
		},
	}
}

// customSection shows components assembled from behavior and primitive.
func customSection(t theme, s *state) core.Node {
	return agent.Section{
		Label: "Custom Components",
		Style: t.card(),
		Children: []core.Node{
			title("Custom Components (behavior + primitive)"),
			labelled(t, "Priority — Segmented: primitive.State + Component + Choice, behavior.RovingFocus", Segmented{
				View:          core.View{Label: "Priority"},
				Options:       priorities,
				Value:         s.priority.Get,
				OnValueChange: func(v string, _ *primitive.Details) { s.priority.Set(v) },
				TestIDPrefix:  "priority-",
			}),
			labelled(t, "Tags — behavior.FocusRecovery on delete", core.Func(func(cx *core.Scope) core.Node { return tagChips(cx, s.tags) })),
			labelled(t, "Quick matrix — behavior.GridFocus 2D arrows", core.Func(quickMatrix)),
		},
	}
}

// safetySection shows agent.Hidden and an alert dialog every agent action
// on which needs a person's approval.
func safetySection(t theme, s *state) core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, Gap: 16},
		Children: []core.Node{
			agent.Hidden{
				Style: t.grow(),
				Children: []core.Node{
					title("Recovery Codes (agent.Hidden)"),
					core.Text{Content: "XXXX-9281-KLMN", Style: core.Style{FontFamily: ui.Mono, FontSize: 13}},
					nsgoui.Button{Label: "Copy recovery code", Text: "Copy code", Variant: ui.ButtonOutline, Size: ui.SizeSmall, OnPress: func() {}},
				},
			},
			agent.Section{
				Label: "Danger Zone",
				Style: t.grow(),
				Children: []core.Node{
					title("Danger Zone (alertdialog + Confirm)"),
					core.Text{
						TestID: "delete-state",
						ContentFunc: func() string {
							if s.deleted.Get() {
								return "Project deleted"
							}
							return "Project active"
						},
						Style: t.caption(),
					},
					alertdialog.Root{
						Label:   "Delete project",
						Confirm: "Deletes the project and all deployments",
						Children: []core.Node{
							alertdialog.Trigger{View: core.View{TestID: "delete-project", Style: t.control().Merge(core.Style{Color: t.Danger(), BorderColor: t.Danger()}), Children: text("Delete project…")}},
							alertdialog.Backdrop{View: core.View{Style: t.backdrop()}},
							alertdialog.Content{View: core.View{TestID: "delete-dialog", Style: t.panel().Merge(core.Style{Width: core.Pt(320)}), Children: []core.Node{
								alertdialog.Title{View: core.View{Style: ui.TypeTitle, Children: text("Delete project?")}},
								alertdialog.Description{View: core.View{Style: t.caption(), Children: text("This removes every deployment and cannot be undone.")}},
								hstack(8,
									alertdialog.Cancel{View: core.View{TestID: "delete-cancel", Style: t.control(), Children: text("Keep project")}},
									alertdialog.Action{View: core.View{
										TestID:   "delete-confirm",
										OnPress:  func(core.PressEvent) { s.deleted.Set(true) },
										Style:    t.control().Merge(core.Style{Background: t.Danger(), BorderColor: t.Danger(), Color: t.OnAccent()}),
										Children: text("Delete"),
									}},
								),
							}}},
						},
					},
				},
			},
		},
	}
}
