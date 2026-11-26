// Package contract provides headless WAI-ARIA pattern, RTL direction and
// agent-readiness verification helpers built on NSGo's public nsgotest API.
package contract

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
)

// Pattern names a standard WAI-ARIA authoring practice verified by CheckPattern.
type Pattern uint8

const (
	// PatternTabs verifies a single-Tab-stop tablist with horizontal arrow,
	// Home/End navigation and disabled-tab skipping.
	PatternTabs Pattern = iota + 1
	// PatternRadioGroup verifies a single-Tab-stop radiogroup with arrow
	// navigation and checked state.
	PatternRadioGroup
	// PatternToolbar verifies a single-Tab-stop toolbar with arrow focus movement.
	PatternToolbar
	// PatternSwitch verifies a RoleSwitch toggle via Press and checked state.
	PatternSwitch
	// PatternCheckbox verifies a RoleCheckbox toggle via Press and checked state.
	PatternCheckbox
)

// PatternOptions configures CheckPattern and CheckRTL.
type PatternOptions struct {
	// Selector locates the root or control for toggle patterns.
	Selector string
	// Items lists selectors for interactive items in visual order.
	Items []string
	// Disabled lists selectors among Items that must be skipped by keyboard navigation.
	Disabled []string
	// ForwardKey overrides the forward arrow key (default "right").
	ForwardKey string
	// BackwardKey overrides the backward arrow key (default "left").
	BackwardKey string
	// BaseEnv optionally supplies the desktop environment used by CheckRTL when
	// toggling RTL on and off; defaults to macOS desktop.
	BaseEnv core.Environment
}

func isFocusable(v *nsgotest.View) bool {
	if v == nil || v.Props.Disabled || v.Props.NoFocus {
		return false
	}
	if v.Kind == nsgotest.KindInput {
		return !v.Input.Readonly
	}
	return v.Props.Focusable || v.Events.Has(nsgotest.EventPress) || v.Events.Has(nsgotest.EventPressDown)
}

// CheckPattern verifies keyboard focus, role and state invariants for pattern
// on a headless nsgotest.App.
func CheckPattern(t testing.TB, app *nsgotest.App, pattern Pattern, opts PatternOptions) {
	t.Helper()
	switch pattern {
	case PatternTabs, PatternRadioGroup, PatternToolbar:
		checkComposite(t, app, pattern, opts)
	case PatternSwitch:
		checkToggle(t, app, core.RoleSwitch, opts)
	case PatternCheckbox:
		checkToggle(t, app, core.RoleCheckbox, opts)
	default:
		t.Fatalf("contract.CheckPattern: unknown pattern %d", pattern)
	}
}

func checkComposite(t testing.TB, app *nsgotest.App, pattern Pattern, opts PatternOptions) {
	t.Helper()
	fwd := opts.ForwardKey
	if fwd == "" {
		fwd = "right"
	}
	bwd := opts.BackwardKey
	if bwd == "" {
		bwd = "left"
	}
	wantRole := core.RoleTab
	if pattern == PatternRadioGroup {
		wantRole = core.RoleRadio
	}

	var enabled []string
	for _, sel := range opts.Items {
		v := app.Find(sel)
		if pattern != PatternToolbar && v.Props.Role != wantRole {
			t.Errorf("CheckPattern: %q has role %v, want %v", sel, v.Props.Role, wantRole)
		}
		if !slices.Contains(opts.Disabled, sel) {
			enabled = append(enabled, sel)
		}
	}
	if len(enabled) < 2 {
		t.Fatalf("CheckPattern: need at least 2 enabled items, got %d", len(enabled))
	}

	stops := 0
	startIdx := 0
	for _, sel := range opts.Items {
		if isFocusable(app.Find(sel)) {
			stops++
			if idx := slices.Index(enabled, sel); idx >= 0 {
				startIdx = idx
			}
		}
	}
	if stops != 1 {
		t.Errorf("CheckPattern: composite has %d Tab stops among items, want exactly 1", stops)
	}

	nextIdx := (startIdx + 1) % len(enabled)
	app.Focus(enabled[startIdx])
	if !app.Find(enabled[startIdx]).Focused {
		t.Errorf("CheckPattern: expected %q focused", enabled[startIdx])
	}
	app.Key(fwd)
	if !app.Find(enabled[nextIdx]).Focused {
		t.Errorf("CheckPattern: expected %q focused after %s", enabled[nextIdx], fwd)
	}
	for _, dis := range opts.Disabled {
		if app.Find(dis).Focused {
			t.Errorf("CheckPattern: disabled item %q must not receive focus", dis)
		}
	}
	app.Key(bwd)
	if !app.Find(enabled[startIdx]).Focused {
		t.Errorf("CheckPattern: expected %q focused after %s", enabled[startIdx], bwd)
	}
	if pattern == PatternTabs {
		app.Key("end")
		if !app.Find(enabled[len(enabled)-1]).Focused {
			t.Errorf("CheckPattern: expected last enabled tab %q focused after end", enabled[len(enabled)-1])
		}
		app.Key("home")
		if !app.Find(enabled[0]).Focused {
			t.Errorf("CheckPattern: expected first enabled tab %q focused after home", enabled[0])
		}
	}
}

func checkToggle(t testing.TB, app *nsgotest.App, wantRole core.Role, opts PatternOptions) {
	t.Helper()
	sel := opts.Selector
	if sel == "" {
		t.Fatal("CheckPattern: Selector is required for toggle patterns")
	}
	v := app.Find(sel)
	if v.Props.Role != wantRole {
		t.Errorf("CheckPattern: %q has role %v, want %v", sel, v.Props.Role, wantRole)
	}
	before := v.Props.Checked
	app.Press(sel)
	after := app.Find(sel).Props.Checked
	if after == before {
		t.Errorf("CheckPattern: pressing %q did not toggle Checked (remained %v)", sel, before)
	}
}

// CheckRTL switches app to RTL layout, verifies Left moves focus forward across
// opts.Items (mirroring LTR Right), and restores LTR before returning.
func CheckRTL(t testing.TB, app *nsgotest.App, opts PatternOptions) {
	t.Helper()
	var enabled []string
	for _, sel := range opts.Items {
		if !slices.Contains(opts.Disabled, sel) {
			enabled = append(enabled, sel)
		}
	}
	if len(enabled) < 2 {
		t.Fatalf("CheckRTL: need at least 2 enabled items, got %d", len(enabled))
	}
	env := opts.BaseEnv
	if env.OS == "" && env.Idiom == 0 {
		env = core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	}
	startIdx := 0
	for i, sel := range enabled {
		if isFocusable(app.Find(sel)) {
			startIdx = i
			break
		}
	}
	nextIdx := (startIdx + 1) % len(enabled)

	rtlEnv := env
	rtlEnv.RTL = true
	app.SetEnvironment(rtlEnv)
	defer func() {
		ltrEnv := env
		ltrEnv.RTL = false
		app.SetEnvironment(ltrEnv)
	}()

	app.Focus(enabled[startIdx])
	if !app.Find(enabled[startIdx]).Focused {
		t.Errorf("CheckRTL: expected %q focused", enabled[startIdx])
	}
	app.Key("left")
	if !app.Find(enabled[nextIdx]).Focused {
		t.Errorf("CheckRTL: expected Left in RTL to move focus from %q to %q", enabled[startIdx], enabled[nextIdx])
	}
	app.Key("right")
	if !app.Find(enabled[startIdx]).Focused {
		t.Errorf("CheckRTL: expected Right in RTL to move focus back to %q", enabled[startIdx])
	}
}

// AgentReadyOptions configures CheckAgentReady.
type AgentReadyOptions struct {
	RequiredLabels []string
	SecretLabels   []string
	HiddenLabels   []string
	ConfirmSteps   []agent.Step
}

// CheckAgentReady verifies that mounted semantic components are named, expose
// required controls, redact secrets, hide excluded subtrees and refuse
// unapproved confirmed actions.
func CheckAgentReady(t testing.TB, app *nsgotest.App, bridge *agent.Bridge, opts AgentReadyOptions) {
	t.Helper()
	app.Post(func() {
		snap := bridge.Snapshot()
		byLabel := map[string]agent.Component{}
		for _, c := range snap {
			if c.Component == "more" || c.OffPage {
				continue
			}
			if strings.TrimSpace(c.Label) == "" {
				t.Errorf("CheckAgentReady: %s %s has no accessible label", c.Component, c.Ref)
				continue
			}
			if slices.Contains(opts.HiddenLabels, c.Label) {
				t.Errorf("CheckAgentReady: hidden component %q appeared in snapshot", c.Label)
			}
			byLabel[c.Label] = c
		}
		for _, req := range opts.RequiredLabels {
			if _, ok := byLabel[req]; !ok {
				t.Errorf("CheckAgentReady: required label %q missing from snapshot", req)
			}
		}
		for _, sec := range opts.SecretLabels {
			c, ok := byLabel[sec]
			if !ok {
				t.Errorf("CheckAgentReady: secret component %q missing from snapshot", sec)
				continue
			}
			if _, leaked := c.State["value"]; leaked {
				t.Errorf("CheckAgentReady: secret component %q leaked value in snapshot", sec)
			}
		}
		if len(opts.ConfirmSteps) > 0 {
			strict := agent.New(bridge.Scope(), agent.Options{})
			for _, step := range opts.ConfirmSteps {
				res := strict.Act(context.Background(), []agent.Step{step})
				if res.OK || res.Error == nil || res.Error.Code != "needs_confirmation" {
					t.Errorf("CheckAgentReady: step %+v was not refused with needs_confirmation (got %+v)", step, res)
				}
			}
		}
	})
	app.Settle()
}
