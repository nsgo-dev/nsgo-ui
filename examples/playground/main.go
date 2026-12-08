// Command playground demonstrates github.com/oneo-me/nsgo-ui: every
// headless component, a custom component assembled from behavior and
// primitive, the agent-ready nsgoui controls, and an in-process Agent
// Console driving them all through agent.Bridge.
//
// Run it from the repository root with:
//
//	go tool nsgo dev examples/playground
package main

import (
	"slices"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-me/nsgo-ui/fileinput"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/segmented"
	"github.com/oneo-me/nsgo-ui/tabs"
	"github.com/oneo-me/nsgo-ui/toast"
)

func main() {
	nsgo.Run(Root,
		nsgo.WindowSize(1180, 800),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 900, MinHeight: 600}),
	)
}

// state is the workspace's data, which the sections render and agents
// change through them.
type state struct {
	projectName, nameSource, apiKey, visibility *core.Signal[string]
	rateLimit                                   *core.Signal[float64]
	billingRenew, alertsRenew                   *core.Signal[bool]

	bold, underline      *core.Signal[bool]
	settingsTab, plan    *core.Signal[string]
	twoFactor            *core.Signal[bool]
	webhook, nodeVersion *core.Signal[string]
	cache                *core.Signal[bool]
	region, framework    *core.Signal[[]string]

	renameOpen  *core.Signal[bool]
	newName     *core.Signal[string]
	onlyFailing *core.Signal[bool]
	lastAction  *core.Signal[string]

	priority *core.Signal[string]
	rating   *core.Signal[float64]
	tags     *core.Signal[[]string]
	deleted  *core.Signal[bool]

	pinned          *core.Signal[bool]
	align           *core.Signal[[]string]
	deploy, storage *core.Signal[float64]
	page            *core.Signal[int]

	replicas         *core.Signal[float64]
	dbPassword, code *core.Signal[string]
	verified         *core.Signal[bool]
	domains          *core.Signal[[]string]

	envOpen, previews, messaged, undone *core.Signal[bool]
	toasts                              *toast.Manager
	toastsTop, toastsExpanded           *core.Signal[bool]

	lastCommand  *core.Signal[string]
	commandQuery *core.Signal[string]
	files        *files
	releases     *releases
	popups       *popups
	invites      *invites

	inviteWelcome *core.Signal[bool]
}

func newState(cx *core.Scope) *state {
	strs := func(v ...string) *core.Signal[[]string] { return core.NewSignalFunc(cx, v, slices.Equal[[]string]) }
	return &state{
		projectName:  core.NewSignal(cx, "Starter"),
		nameSource:   core.NewSignal(cx, "user"),
		apiKey:       core.NewSignal(cx, "sk-demo-initial-key"),
		visibility:   core.NewSignal(cx, "private"),
		rateLimit:    core.NewSignal(cx, 120.0),
		billingRenew: core.NewSignal(cx, false),
		alertsRenew:  core.NewSignal(cx, false),

		bold:        core.NewSignal(cx, false),
		underline:   core.NewSignal(cx, false),
		settingsTab: core.NewSignal(cx, "general"),
		plan:        core.NewSignal(cx, "free"),
		twoFactor:   core.NewSignal(cx, false),
		webhook:     core.NewSignal(cx, ""),
		nodeVersion: core.NewSignal(cx, "22"),
		cache:       core.NewSignal(cx, false),
		region:      strs("us-east"),
		framework:   strs(),

		renameOpen:  core.NewSignal(cx, false),
		newName:     core.NewSignal(cx, ""),
		onlyFailing: core.NewSignal(cx, false),
		lastAction:  core.NewSignal(cx, ""),

		priority: core.NewSignal(cx, "medium"),
		rating:   core.NewSignal(cx, 3.0),
		tags:     strs("native", "accessible", "agent"),
		deleted:  core.NewSignal(cx, false),

		pinned:  core.NewSignal(cx, false),
		align:   strs("left"),
		deploy:  core.NewSignal(cx, 60.0),
		storage: core.NewSignal(cx, 18.0),
		page:    core.NewSignal(cx, 1),

		replicas:   core.NewSignal(cx, 2.0),
		dbPassword: core.NewSignal(cx, "pg-demo-password"),
		code:       core.NewSignal(cx, ""),
		verified:   core.NewSignal(cx, false),
		domains:    strs("example.com"),

		envOpen:  core.NewSignal(cx, false),
		previews: core.NewSignal(cx, false),
		messaged: core.NewSignal(cx, false),
		undone:   core.NewSignal(cx, false),
		toasts:   toast.NewManager(cx),

		toastsTop:      core.NewSignal(cx, false),
		toastsExpanded: core.NewSignal(cx, false),

		lastCommand:  core.NewSignal(cx, ""),
		commandQuery: core.NewSignal(cx, ""),
		files:        newFiles(cx),
		releases:     newReleases(cx),
		popups:       newPopups(cx),
		invites:      newInvites(cx),

		inviteWelcome: core.NewSignal(cx, true),
	}
}

type catalogGroupDef struct {
	id       string
	name     string
	sections []core.Node
}

// sidebarSchemeSwitcher renders a Light / Dark / System appearance control
// pinned to the bottom of the left catalog sidebar.
func sidebarSchemeSwitcher(cx *core.Scope) core.Node {
	t := newTheme(cx)
	scheme := primitive.NewColorScheme(cx, primitive.ColorSchemeOptions{Key: "playground.scheme", Apply: true})
	option := func(v primitive.ColorSchemeValue, label string) core.Node {
		return segmented.Item{
			Value: string(v),
			View: core.View{
				TestID: "sidebar-scheme-" + string(v),
				Label:  label,
				StyleFunc: func() core.Style {
					return t.control().Merge(core.Style{
						FlexGrow:   1,
						FlexShrink: core.Shrink(1),
						FlexBasis:  core.Pt(0),
						Padding:    core.Symmetric(4, 6),
						FontSize:   textXS,
					})
				},
				Children: text(label),
			},
		}
	}
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Padding:     core.All(space3),
				Borders:     core.Edges{Top: 1},
				BorderColor: t.LineFaint(),
			}
		},
		Children: []core.Node{
			segmented.Root{
				Value:         func() string { return string(scheme.Get()) },
				OnValueChange: func(v string, d *primitive.Details) { scheme.Change(primitive.ColorSchemeValue(v), d) },
				View: core.View{
					TestID: "sidebar-scheme",
					Label:  "Color scheme",
					Style:  core.Style{Direction: core.Row, Gap: space1},
					Children: []core.Node{
						option(primitive.ColorSchemeLight, "Light"),
						option(primitive.ColorSchemeDark, "Dark"),
						option(primitive.ColorSchemeSystem, "System"),
					},
				},
			},
		},
	}
}

// Root lays out the three-pane workspace: a fixed-width catalog sidebar on
// the left, the active catalog group in the center, and the Agent Console on
// the right.
func Root(cx *core.Scope) core.Node {
	cx.SetTheme(uiSDKTheme())
	t := newTheme(cx)
	s := newState(cx)
	console := newConsole(cx)
	uploads := fileinput.NewController()

	groups := []catalogGroupDef{
		{
			id:   "forms",
			name: "Forms",
			sections: []core.Node{
				projectSection(t, s),
				core.View{Style: core.Style{Direction: core.Row, Gap: 16}, Children: []core.Node{
					renewSection(t, "Billing", "billing-renew", s.billingRenew),
					renewSection(t, "Alerts", "alerts-renew", s.alertsRenew),
				}},
				inviteSection(t, s),
				textControlsSection(t),
				choicesSection(t),
				inputsSection(t, s),
				formInputsSection(t),
				selectsSection(t),
				uploadsSection(t, uploads),
			},
		},
		{
			id:   "navigation",
			name: "Navigation",
			sections: []core.Node{
				navigationSection(t, s),
				switchesSection(t),
				navMenusSection(t),
			},
		},
		{
			id:   "overlays",
			name: "Overlays",
			sections: []core.Node{
				overlaySection(t, s),
				popupSection(t, s),
				menusSection(t),
				floatingSection(t),
				feedbackSection(t, s),
				sheetsSection(t),
				noticesSection(t, s),
				safetySection(t, s),
			},
		},
		{
			id:   "collections",
			name: "Collections",
			sections: []core.Node{
				selectionSection(t, s),
				pickingSection(t),
				commandSection(t, s),
				palettesSection(t),
				treesSection(t),
			},
		},
		{
			id:   "dates",
			name: "Dates",
			sections: []core.Node{
				calendarsSection(t),
				dateTimesSection(t),
			},
		},
		{
			id:   "display",
			name: "Display and layout",
			sections: []core.Node{
				disclosureSection(t, s),
				controlsSection(t, s),
				layoutsSection(t),
				showcaseSection(t),
			},
		},
		{
			id:   "specialist",
			name: "Specialist controls",
			sections: []core.Node{
				triggersSection(t),
				colorPickerSection(t),
				croppersSection(t),
				waterfallsSection(t),
			},
		},
		{
			id:   "behaviors",
			name: "Behaviors",
			sections: []core.Node{
				releaseSection(t, s),
				customSection(t, s),
				behaviorsSection(t),
				focusSection(t),
				listsSection(t),
				dragSection(t),
				rangesSection(t),
				manipulateSection(t),
				motionSection(t),
				platformSection(t),
			},
		},
	}

	navTabs := make([]core.Node, len(groups))
	panels := make([]core.Node, len(groups))
	for i, g := range groups {
		navTabs[i] = tabs.Tab{
			Value: g.id,
			View: core.View{
				TestID:    "catalog-tab-" + g.id,
				Label:     g.name,
				StyleFunc: t.navItem,
				Children:  text(g.name),
			},
		}
		panels[i] = tabs.Panel{
			Value: g.id,
			View: core.View{
				TestID: "catalog-panel-" + g.id,
				Style:  core.Style{Gap: space4},
				Children: append([]core.Node{
					core.Text{Content: g.name, Style: ui.TypeHeading},
				}, g.sections...),
			},
		}
	}

	sidebar := core.View{
		TestID: "catalog-sidebar",
		StyleFunc: func() core.Style {
			return core.Style{
				Width:       core.Pt(220),
				MinWidth:    core.Pt(220),
				FlexShrink:  core.NoShrink,
				Height:      core.Pct(100),
				Background:  t.Surface1(),
				Borders:     core.Edges{Right: 1},
				BorderColor: t.LineFaint(),
			}
		},
		Children: []core.Node{
			core.Scroll{
				Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
				Children: []core.Node{
					tabs.List{
						View: core.View{
							TestID:   "catalog-list",
							Style:    core.Style{Padding: core.All(space3), Gap: space1},
							Children: navTabs,
						},
					},
				},
			},
			core.Func(sidebarSchemeSwitcher),
		},
	}

	workspace := core.Scroll{
		TestID: "catalog-workspace",
		Style:  core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Height: core.Pct(100)},
		Children: []core.Node{
			core.View{
				Style:    core.Style{Padding: core.All(space6), Gap: space4},
				Children: panels,
			},
		},
	}

	catalog := tabs.Root{
		DefaultValue: groups[0].id,
		Orientation:  primitive.Vertical,
		View: core.View{
			TestID: "catalog",
			Label:  "Catalog",
			Style: core.Style{
				Direction:  core.Row,
				FlexGrow:   1,
				FlexShrink: core.Shrink(1),
				MinWidth:   core.Pt(0),
				Height:     core.Pct(100),
			},
			Children: []core.Node{sidebar, workspace},
		},
	}

	// The window is a drop target for the Uploads section's attachments.
	return fileinput.Dropzone{Target: uploads, View: core.View{
		TestID: "window",
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pct(100),
				Height:     core.Pct(100),
				Direction:  core.Row,
				Background: t.Paper(),
				Color:      t.Ink(),
				FontSize:   textMD,
				LineHeight: textLeading,
			}
		},
		Children: []core.Node{catalog, console.view(t), toaster(t, s)},
	}}
}
