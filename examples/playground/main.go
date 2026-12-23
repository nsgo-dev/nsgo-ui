// Command playground demonstrates github.com/nsgo-dev/nsgo-ui: every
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
	"github.com/nsgo-dev/nsgo-ui/examples/playground/locales"
	"github.com/nsgo-dev/nsgo-ui/pkg/fileinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo-ui/pkg/tabs"
	"github.com/nsgo-dev/nsgo-ui/pkg/toast"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/ui"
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

const languageStorageKey = "playground.language"

type catalogGroupDef struct {
	id       string
	name     string
	sections []core.Node
}

// sidebarControls renders the appearance (Light / Dark / System) and
// language (English / 简体中文) controls pinned to the bottom of the left
// catalog sidebar.
func sidebarControls(cx *core.Scope, scheme *primitive.ColorScheme) core.Node {
	t := newTheme(cx)
	msgs := locales.For(cx)
	option := func(testID, value, label string) core.Node {
		return segmented.Item{
			Value: value,
			View: core.View{
				TestID: testID,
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
				Gap:         space2,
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
					Label:  msgs.SidebarColorScheme(),
					Style:  core.Style{Direction: core.Row, Gap: space1},
					Children: []core.Node{
						option("sidebar-scheme-"+string(primitive.ColorSchemeLight), string(primitive.ColorSchemeLight), msgs.SchemeLight()),
						option("sidebar-scheme-"+string(primitive.ColorSchemeDark), string(primitive.ColorSchemeDark), msgs.SchemeDark()),
						option("sidebar-scheme-"+string(primitive.ColorSchemeSystem), string(primitive.ColorSchemeSystem), msgs.SchemeSystem()),
					},
				},
			},
			segmented.Root{
				Value: func() string { return locales.Catalog.Match(i18n.Language(cx)) },
				OnValueChange: func(v string, _ *primitive.Details) {
					cx.SetLocale(v)
					cx.Storage().SetItem(languageStorageKey, v)
				},
				View: core.View{
					TestID: "sidebar-language",
					Label:  msgs.SidebarLanguage(),
					Style:  core.Style{Direction: core.Row, Gap: space1},
					Children: []core.Node{
						option("sidebar-language-en", "en", locales.In("en").LanguageName()),
						option("sidebar-language-zh-CN", "zh-CN", locales.In("zh-CN").LanguageName()),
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
	if lang, ok := cx.Storage().GetItem(languageStorageKey); ok && lang != "" {
		cx.SetLocale(lang)
	}
	scheme := primitive.NewColorScheme(cx, primitive.ColorSchemeOptions{Key: "playground.scheme", Apply: true})
	s := newState(cx)
	activeGroup := core.NewSignal(cx, "forms")
	workspaceRef := new(core.Ref)
	cx.Effect(func() {
		activeGroup.Get()
		workspaceRef.ScrollTo(core.Point{}, false)
	})
	console := newConsole(cx)
	uploads := fileinput.NewController()

	return core.Dynamic(func(cx *core.Scope) core.Node {
		// Rebuilding on language change updates localized labels, headings,
		// Agent Console chrome, and locale-aware showcase components live
		// while preserving workspace state in Root's scope.
		i18n.Language(cx)
		return core.Func(func(cx *core.Scope) core.Node {
			t := newTheme(cx)
			msgs := locales.For(cx)

			groups := []catalogGroupDef{
				{
					id:   "forms",
					name: msgs.GroupForms(),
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
					name: msgs.GroupNavigation(),
					sections: []core.Node{
						navigationSection(t, s),
						switchesSection(t),
						navMenusSection(t),
					},
				},
				{
					id:   "overlays",
					name: msgs.GroupOverlays(),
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
					name: msgs.GroupCollections(),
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
					name: msgs.GroupDates(),
					sections: []core.Node{
						calendarsSection(t),
						dateTimesSection(t),
					},
				},
				{
					id:   "display",
					name: msgs.GroupDisplay(),
					sections: []core.Node{
						disclosureSection(t, s),
						controlsSection(t, s),
						layoutsSection(t),
						showcaseSection(t),
					},
				},
				{
					id:   "specialist",
					name: msgs.GroupSpecialist(),
					sections: []core.Node{
						triggersSection(t),
						colorPickerSection(t),
						croppersSection(t),
						waterfallsSection(t),
					},
				},
				{
					id:   "behaviors",
					name: msgs.GroupBehaviors(),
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
							core.Text{TestID: "catalog-heading-" + g.id, Content: g.name, Style: ui.TypeHeading},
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
					core.Func(func(cx *core.Scope) core.Node { return sidebarControls(cx, scheme) }),
				},
			}

			workspace := core.Scroll{
				Ref:    workspaceRef,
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
				Value:         activeGroup.Get,
				OnValueChange: func(v string, _ *primitive.Details) { activeGroup.Set(v) },
				Orientation:   primitive.Vertical,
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
		})
	})
}
