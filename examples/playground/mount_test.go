package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/fileinput"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// part renders one section of the workspace from its theme and state.
type part func(t theme, s *state) core.Node

// alone is a part for a section that needs no state.
func alone(section func(theme) core.Node) part {
	return func(t theme, _ *state) core.Node { return section(t) }
}

// mount starts the workspace with only parts in it, in Root's window and
// with its toaster. Each step lays out every mounted view, so a test that
// mounts the sections it drives instead of the whole workspace runs many
// times faster: a test for a new section mounts that section alone, and
// only TestPlaygroundAgentReady mounts the whole of Root.
func mount(t *testing.T, parts ...part) (*nsgotest.App, *agent.Bridge) {
	return mountWith(t, false, parts)
}

// mountConsole is mount with the Agent Console beside the parts, as Root
// lays it beside the workspace.
func mountConsole(t *testing.T, parts ...part) (*nsgotest.App, *agent.Bridge) {
	return mountWith(t, true, parts)
}

func mountWith(t *testing.T, withConsole bool, parts []part) (*nsgotest.App, *agent.Bridge) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(uiSDKTheme())
		bridge = agent.New(cx, agent.Options{MaxSnapshot: 400})
		th := newTheme(cx)
		s := newState(cx)
		children := make([]core.Node, len(parts))
		for i, p := range parts {
			children[i] = p(th, s)
		}
		window := []core.Node{core.Scroll{
			Style:    core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
			Children: []core.Node{core.View{Style: core.Style{Padding: core.All(24), Gap: 16}, Children: children}},
		}}
		if withConsole {
			window = append(window, newConsole(cx).view(th))
		}
		window = append(window, toaster(th, s))
		return core.View{
			TestID: "window",
			StyleFunc: func() core.Style {
				return core.Style{
					Width:      core.Pct(100),
					Height:     core.Pct(100),
					Direction:  core.Row,
					Background: cx.Palette().Background,
					Color:      th.Text(),
				}
			},
			Children: window,
		}
	}, desktopOpts...)
	return app, bridge
}

// uploadsPart is the Uploads section beside the Project section, both in a
// drop target for the attachments as Root's window is.
func uploadsPart(t theme, s *state) core.Node {
	uploads := fileinput.NewController()
	return fileinput.Dropzone{Target: uploads, View: core.View{
		Style:    core.Style{Gap: 16},
		Children: []core.Node{projectSection(t, s), uploadsSection(t, uploads)},
	}}
}

// billingPart is the Billing section, whose switch shares its label with
// the Alerts one.
func billingPart(t theme, s *state) core.Node {
	return renewSection(t, "Billing", "billing-renew", s.billingRenew)
}

// alertsPart is the Alerts section, the other one with an "Auto renew"
// switch.
func alertsPart(t theme, s *state) core.Node {
	return renewSection(t, "Alerts", "alerts-renew", s.alertsRenew)
}

// consoleParts are the sections the Agent Console's scenarios drive.
var consoleParts = []part{
	projectSection, billingPart, alertsPart, navigationSection, disclosureSection, selectionSection,
	overlaySection, inviteSection, controlsSection, inputsSection, feedbackSection, commandSection,
	releaseSection, customSection, safetySection,
}

// settleUntil settles app until cond holds, failing after five seconds of
// real time. Steps that agent.Bridge.ActAsync approves come back from a
// goroutine of its own, so the test clock alone cannot wait for them; the
// clock stays where it is meanwhile.
func settleUntil(t *testing.T, app *nsgotest.App, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for app.Settle(); !cond(); app.Settle() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}
