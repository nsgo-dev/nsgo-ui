package behavior_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDisclosureUncontrolledAndAccessibility(t *testing.T) {
	var (
		disc     *behavior.Disclosure
		disabled *core.Signal[bool]
		changes  []string
		mounted  int
		cleaned  int
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		disabled = core.NewSignal(cx, false)
		disc = behavior.NewDisclosure(cx, behavior.DisclosureOptions{
			Disabled: disabled.Get,
			OnOpenChange: func(open bool, reason behavior.Reason) {
				state := "closed"
				if open {
					state = "open"
				}
				changes = append(changes, state+":"+reason.String())
			},
		})
		return core.View{
			Children: []core.Node{
				disc.BindTrigger(core.View{
					TestID: "disc-trigger",
					Label:  "Details",
					Children: []core.Node{
						core.Text{Content: "Details"},
					},
				}),
				disc.Panel(func(cx *core.Scope) core.Node {
					mounted++
					cx.Cleanup(func() { cleaned++ })
					return core.View{
						TestID: "disc-content",
						Children: []core.Node{
							core.Text{Content: "Hidden body"},
						},
					}
				}),
			},
		}
	}, desktopEnv)

	trig := app.Find("id:disc-trigger")
	if trig.Props.Role != core.RoleButton || trig.Props.Expanded {
		t.Fatalf("initial trigger role=%v expanded=%v, want button/false", trig.Props.Role, trig.Props.Expanded)
	}
	if app.Exists("id:disc-content") {
		t.Fatal("expected collapsed panel content unmounted when KeepMounted is false")
	}

	app.Press("id:disc-trigger")
	trig = app.Find("id:disc-trigger")
	if !disc.Open() || !trig.Props.Expanded || disc.LastReason() != behavior.ReasonTriggerPress {
		t.Fatalf("after press: open=%v expanded=%v reason=%v", disc.Open(), trig.Props.Expanded, disc.LastReason())
	}
	if !app.Exists("id:disc-content") || mounted != 1 {
		t.Fatalf("expected panel mounted once, mounted=%d", mounted)
	}

	// Disabled blocks user press/toggle but allows ReasonProgrammatic.
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if disc.Toggle(behavior.ReasonTriggerPress) {
		t.Fatal("Toggle(ReasonTriggerPress) should return false while disabled")
	}
	if !disc.Open() {
		t.Fatal("expected disclosure to remain open while disabled")
	}
	app.Post(func() { disc.Collapse(behavior.ReasonProgrammatic) })
	app.Settle()
	if disc.Open() || cleaned != 1 {
		t.Fatalf("programmatic collapse failed: open=%v cleaned=%d", disc.Open(), cleaned)
	}

	want := []string{"open:triggerPress", "closed:programmatic"}
	if !slices.Equal(changes, want) {
		t.Fatalf("changes = %v, want %v", changes, want)
	}
}

func TestDisclosureControlledAndKeepMounted(t *testing.T) {
	var (
		openSig  *core.Signal[bool]
		allowSet bool
		disc     *behavior.Disclosure
		reasons  []behavior.Reason
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		openSig = core.NewSignal(cx, false)
		disc = behavior.NewDisclosure(cx, behavior.DisclosureOptions{
			Open:        openSig.Get,
			KeepMounted: true,
			OnOpenChange: func(next bool, reason behavior.Reason) {
				reasons = append(reasons, reason)
				if allowSet {
					openSig.Set(next)
				}
			},
		})
		return core.View{
			Children: []core.Node{
				disc.BindTrigger(core.View{
					TestID: "ctrl-trigger",
					Label:  "Advanced",
					Children: []core.Node{
						core.Text{Content: "Advanced"},
					},
				}),
				disc.BindPanel(core.View{
					TestID: "ctrl-panel",
					Children: []core.Node{
						core.Text{Content: "Advanced settings"},
					},
				}),
			},
		}
	}, desktopEnv)

	// Panel stays mounted while collapsed when bound directly or KeepMounted is set.
	if app.FindMounted("id:ctrl-panel") == nil {
		t.Fatal("expected ctrl-panel mounted while collapsed")
	}
	if app.Exists("id:ctrl-panel") {
		t.Fatal("expected ctrl-panel hidden while collapsed")
	}

	// Controlled parent refuses update: OnOpenChange fires, state remains false.
	app.Press("id:ctrl-trigger")
	if disc.Open() {
		t.Fatal("controlled disclosure should remain closed when parent ignores change")
	}
	if !slices.Equal(reasons, []behavior.Reason{behavior.ReasonTriggerPress}) {
		t.Fatalf("reasons = %v, want [triggerPress]", reasons)
	}

	// Controlled parent accepts update.
	allowSet = true
	app.Press("id:ctrl-trigger")
	if !disc.Open() {
		t.Fatal("controlled disclosure should open when parent updates signal")
	}
	panel := app.Find("id:ctrl-panel")
	if panel == nil || panel.Props.Role != core.RoleRegion {
		t.Fatalf("expected visible region panel, got %+v", panel)
	}
	if panel.Props.Label != "Advanced" {
		t.Fatalf("expected panel LabelledBy trigger to resolve label %q, got %q", "Advanced", panel.Props.Label)
	}

	// Idempotent Set with same value does not emit another OnOpenChange.
	prevLen := len(reasons)
	if disc.Expand(behavior.ReasonSelect) {
		t.Fatal("Expand on already open disclosure should return false")
	}
	if len(reasons) != prevLen {
		t.Fatalf("expected no duplicate OnOpenChange, got %v", reasons)
	}
}
