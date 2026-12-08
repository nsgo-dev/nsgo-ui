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

// catalogGroup heads a group of the catalog's sections: forms, navigation,
// overlays, collections, dates, display and layout, specialist controls and
// behaviors.
func catalogGroup(name string, sections ...core.Node) core.Node {
	return core.View{Style: core.Style{Gap: 16}, Children: append([]core.Node{
		core.Text{Content: name, Style: ui.TypeHeading.Merge(core.Style{Margin: core.Edges{Top: 8}})},
	}, sections...)}
}

// Root lays the workspace, its sections grouped as a catalog, beside the
// Agent Console.
func Root(cx *core.Scope) core.Node {
	cx.SetTheme(uiSDKTheme())
	t := newTheme(cx)
	s := newState(cx)
	console := newConsole(cx)
	uploads := fileinput.NewController()

	workspace := core.Scroll{
		Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
		Children: []core.Node{
			core.View{
				Style: core.Style{Padding: core.All(space6), Gap: space4},
				Children: []core.Node{
					core.Text{Content: "Project Workspace", Style: ui.TypeHeading},
					catalogGroup("Forms",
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
					),
					catalogGroup("Navigation",
						navigationSection(t, s),
						switchesSection(t),
						navMenusSection(t),
					),
					catalogGroup("Overlays",
						overlaySection(t, s),
						popupSection(t, s),
						menusSection(t),
						floatingSection(t),
						feedbackSection(t, s),
						sheetsSection(t),
						noticesSection(t, s),
						safetySection(t, s),
					),
					catalogGroup("Collections",
						selectionSection(t, s),
						pickingSection(t),
						commandSection(t, s),
						palettesSection(t),
						treesSection(t),
					),
					catalogGroup("Dates",
						calendarsSection(t),
						dateTimesSection(t),
					),
					catalogGroup("Display and layout",
						disclosureSection(t, s),
						controlsSection(t, s),
						layoutsSection(t),
						showcaseSection(t),
					),
					catalogGroup("Specialist controls",
						triggersSection(t),
						colorPickerSection(t),
						croppersSection(t),
						waterfallsSection(t),
					),
					catalogGroup("Behaviors",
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
					),
				},
			},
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
		Children: []core.Node{workspace, console.view(t), toaster(t, s)},
	}}
}
