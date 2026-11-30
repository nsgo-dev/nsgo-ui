package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
)

// pendingConfirm is an Act refused for a person's approval, with the steps
// to run again once they approve.
type pendingConfirm struct {
	action agent.Action
	label  string
	steps  []agent.Step
}

// console is the in-process Agent Console: it drives the workspace through
// the agent.Bridge the way an agent connected over MCP would.
type console struct {
	cx     *core.Scope
	bridge *agent.Bridge

	approving   bool
	activeLabel string
	activeSteps []agent.Step
	pending     *core.Signal[*pendingConfirm]

	status, snapshot, result *core.Signal[string]
	events                   *core.Signal[[]string]
	command                  *core.Signal[string]
	history                  *behavior.InputHistory
}

func newConsole(cx *core.Scope) *console {
	c := &console{
		cx:       cx,
		pending:  core.NewSignal[*pendingConfirm](cx, nil),
		status:   core.NewSignal(cx, "Ready"),
		snapshot: core.NewSignal(cx, ""),
		result:   core.NewSignal(cx, ""),
		events:   core.NewSignalFunc(cx, []string(nil), slices.Equal[[]string]),
		command:  core.NewSignal(cx, ""),
		history: behavior.NewInputHistory(behavior.HistoryOptions{Initial: []string{
			"query Region = eu",
			"set Project name = Nova",
			"set Billing > Auto renew = true",
			"set Priority = high",
			"set Rating = 4 stars",
		}}),
	}
	c.bridge = agent.New(cx, agent.Options{Allow: c.allow})
	_ = c.bridge.RegisterMCP(cx)
	c.bridge.Observe(c.observe)
	cx.Post(c.refreshSnapshot)
	return c
}

// allow approves actions without a confirmation message, and confirmed ones
// only while running steps a person approved; otherwise it keeps the steps
// for the approval banner.
func (c *console) allow(_ context.Context, act agent.Action) (bool, error) {
	if act.Confirm == "" || c.approving {
		return true, nil
	}
	c.pending.Set(&pendingConfirm{action: act, label: c.activeLabel, steps: slices.Clone(c.activeSteps)})
	return false, nil
}

func (c *console) observe(ch agent.Change) {
	line := fmt.Sprintf("[%s] %s %q.%s", ch.Source, ch.Component, ch.Label, ch.Key)
	if ch.Reason != "" {
		line += " (" + ch.Reason + ")"
	}
	if ch.Before != nil || ch.After != nil {
		line += fmt.Sprintf(": %v -> %v", ch.Before, ch.After)
	} else {
		line += ": (redacted)"
	}
	next := append([]string{line}, c.events.GetUntracked()...)
	c.events.Set(next[:min(len(next), 20)])
}

func pretty(v any) string {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err.Error()
	}
	return string(raw)
}

func (c *console) refreshSnapshot() { c.snapshot.Set(pretty(c.bridge.Snapshot())) }

// act runs steps through the bridge and reports the result.
func (c *console) act(label string, steps []agent.Step) agent.ActResult {
	c.activeLabel, c.activeSteps = label, steps
	res := c.bridge.Act(context.Background(), steps)
	c.activeLabel, c.activeSteps = "", nil
	switch {
	case res.OK:
		c.status.Set(fmt.Sprintf("%s: ok (%d changes)", label, len(res.Changes)))
	case res.Error != nil:
		c.status.Set(fmt.Sprintf("%s: %s — %s", label, res.Error.Code, res.Error.Message))
	}
	c.result.Set(pretty(res))
	c.cx.Post(c.refreshSnapshot)
	return res
}

// actAsync is act for steps whose actions finish later: it waits for each
// before the next and reports the result once the last finishes.
func (c *console) actAsync(label string, steps []agent.Step) {
	c.status.Set(label + ": running…")
	c.bridge.ActAsync(context.Background(), steps, func(res agent.ActResult) {
		switch {
		case res.OK:
			c.status.Set(fmt.Sprintf("%s: ok (%d changes)", label, len(res.Changes)))
		case res.Error != nil:
			c.status.Set(fmt.Sprintf("%s: %s — %s", label, res.Error.Code, res.Error.Message))
		}
		c.result.Set(pretty(res))
		c.refreshSnapshot()
	})
	c.cx.Post(c.refreshSnapshot)
}

func (c *console) query(q agent.QueryParams) {
	res := c.bridge.Query(q)
	if res.Error != "" {
		c.status.Set("Query: " + res.Error)
	} else {
		c.status.Set(fmt.Sprintf("Query within %q for %q: %d items, %d components", q.Within, q.Text, len(res.Items), len(res.Components)))
	}
	c.result.Set(pretty(res))
}

func (c *console) approve() {
	p := c.pending.GetUntracked()
	if p == nil {
		return
	}
	c.pending.Set(nil)
	c.approving = true
	c.act(p.label+" (approved)", p.steps)
	c.approving = false
}

func (c *console) deny() {
	if c.pending.GetUntracked() == nil {
		return
	}
	c.pending.Set(nil)
	c.status.Set("Confirmation denied by user")
}

// scenario is one Agent Console button.
type scenario struct {
	id, label string
	variant   ui.ButtonVariant
	run       func()
}

func (c *console) scenarios() []scenario {
	return []scenario{
		{"scenario-snapshot", "Snapshot", ui.ButtonOutline, func() {
			c.refreshSnapshot()
			c.status.Set(fmt.Sprintf("Snapshot: %d components", len(c.bridge.Snapshot())))
		}},
		{"scenario-query", "Query regions", ui.ButtonOutline, func() {
			c.query(agent.QueryParams{Within: "Region", Text: "eu"})
		}},
		{"scenario-configure", "Configure project", ui.ButtonPrimary, func() {
			c.act("Configure project", []agent.Step{
				{Ref: "Project name", Action: "setValue", Args: []any{"Atlas"}},
				{Ref: "Visibility", Action: "setValue", Args: []any{"Internal"}},
				{Ref: "Rate limit", Action: "setValue", Args: []any{300.0}},
				{Ref: "Billing > Auto renew", Action: "setChecked", Args: []any{true}},
				{Ref: "Plan", Action: "setValue", Args: []any{"Pro"}},
				{Ref: "Region", Action: "setValue", Args: []any{"EU West"}},
				{Ref: "Framework", Action: "setValue", Args: []any{"SvelteKit"}},
				{Ref: "Priority", Action: "setValue", Args: []any{"High"}},
				{Ref: "Rating", Action: "setValue", Args: []any{"5 stars"}},
				{Ref: "Pin project", Action: "setPressed", Args: []any{true}},
				{Ref: "Alignment", Action: "setValue", Args: []any{"Center"}},
				{Ref: "Deployments", Action: "setPage", Args: []any{3}},
				{Ref: "Replicas", Action: "setValue", Args: []any{4}},
				{Ref: "Domains", Action: "add", Args: []any{"app.example.com"}},
				{Ref: "Formatting > Bold", Action: "press"},
				{Ref: "Actions", Action: "activate", Args: []any{"Duplicate"}},
				{Ref: "Project name", Action: "expect", Args: []any{"Atlas"}},
			})
		}},
		{"scenario-reveal", "Reveal hidden controls", ui.ButtonOutline, func() {
			c.act("Reveal", []agent.Step{
				{Ref: "Two-factor auth", Action: "setChecked", Args: []any{true}},
				{Ref: "Webhook URL", Action: "setValue", Args: []any{"https://hooks.example.com/deploy"}},
				{Ref: "Cache dependencies", Action: "setChecked", Args: []any{true}},
				{Ref: "Only failing", Action: "setChecked", Args: []any{true}},
				{Ref: "Filters", Action: "close"},
			})
		}},
		{"scenario-command", "Run command", ui.ButtonOutline, func() {
			c.act("Run command", []agent.Step{
				{Ref: "Commands", Action: "run", Args: []any{"View > Open environment"}},
				{Ref: "Preview deployments", Action: "setChecked", Args: []any{true}},
				{Ref: "Environment", Action: "close"},
			})
		}},
		{"scenario-code", "Enter code", ui.ButtonOutline, func() {
			c.act("Enter code", []agent.Step{{Ref: "Verification code", Action: "setValue", Args: []any{"482913"}}})
		}},
		{"scenario-move", "Move file", ui.ButtonOutline, func() {
			c.act("Move file", []agent.Step{{Ref: "Files", Action: "move", Args: []any{"README.md", "docs", "inside"}}})
		}},
		{"scenario-toast", "Undo deploy", ui.ButtonOutline, func() {
			c.act("Undo deploy", []agent.Step{
				{Ref: "Deploy", Action: "press"},
				{Ref: "Notifications", Action: "act", Args: []any{"Deployed"}},
			})
		}},
		{"scenario-secret", "Rotate secret", ui.ButtonOutline, func() {
			res := c.act("Rotate secret", []agent.Step{{Ref: "API key", Action: "setValue", Args: []any{"sk-rotated-by-agent"}}})
			if !res.OK {
				return
			}
			read := c.bridge.Act(context.Background(), []agent.Step{{Ref: "API key", Action: "expect", Args: []any{"sk-rotated-by-agent"}}})
			if read.Error != nil {
				c.status.Set("Rotate secret: written; reading it back refused — " + read.Error.Message)
			}
		}},
		{"scenario-invite", "Invite member", ui.ButtonOutline, func() {
			c.act("Invite member", []agent.Step{
				{Ref: "Member email", Action: "setValue", Args: []any{"grace@example.com"}},
				{Ref: "Seats", Action: "setValue", Args: []any{3}},
				{Ref: "Member role", Action: "setValue", Args: []any{"Editor"}},
				{Ref: "Invite member", Action: "submit"},
			})
		}},
		{"scenario-channel", "Switch channel", ui.ButtonOutline, func() {
			c.act("Switch channel", []agent.Step{{Ref: "Release channel", Action: "setValue", Args: []any{"Nightly"}}})
		}},
		{"scenario-publish", "Publish release", ui.ButtonOutline, func() {
			c.actAsync("Publish release", []agent.Step{{Ref: "Release > Publish release", Action: "press"}})
		}},
		{"scenario-hidden", "Try hidden", ui.ButtonOutline, func() {
			c.act("Try hidden", []agent.Step{{Ref: "Copy recovery code", Action: "press"}})
		}},
		{"scenario-delete", "Delete project", ui.ButtonDanger, func() {
			c.act("Delete project", []agent.Step{
				{Ref: "Delete project", Action: "open"},
				{Ref: "Delete project", Action: "confirm"},
			})
		}},
	}
}

// run parses a console command.
func (c *console) run(raw string) {
	line := strings.TrimSpace(raw)
	if line == "" {
		return
	}
	c.history.Push(line)
	c.command.Set("")
	verb, rest, _ := strings.Cut(line, " ")
	rest = strings.TrimSpace(rest)
	switch strings.ToLower(verb) {
	case "snapshot":
		c.refreshSnapshot()
		c.status.Set("Snapshot refreshed")
	case "query":
		within, textQ, _ := strings.Cut(rest, "=")
		c.query(agent.QueryParams{Within: strings.TrimSpace(within), Text: strings.TrimSpace(textQ)})
	case "press":
		c.act("Command", []agent.Step{{Ref: rest, Action: "press"}})
	case "set":
		ref, val, ok := strings.Cut(rest, "=")
		if !ok {
			c.status.Set("Usage: set <label> = <value>")
			return
		}
		ref, val = strings.TrimSpace(ref), strings.TrimSpace(val)
		if b, err := strconv.ParseBool(val); err == nil {
			c.act("Command", []agent.Step{{Ref: ref, Action: "setChecked", Args: []any{b}}})
		} else if f, err := strconv.ParseFloat(val, 64); err == nil {
			c.act("Command", []agent.Step{{Ref: ref, Action: "setValue", Args: []any{f}}})
		} else {
			c.act("Command", []agent.Step{{Ref: ref, Action: "setValue", Args: []any{val}}})
		}
	default:
		c.status.Set("Try: snapshot | query Region = eu | set Project name = Nova | press Formatting > Bold")
	}
}

func (c *console) onKey(key string) {
	switch key {
	case "ArrowUp":
		if v, ok := c.history.Prev(c.command.GetUntracked()); ok {
			c.command.Set(v)
		}
	case "ArrowDown":
		if v, ok := c.history.Next(); ok {
			c.command.Set(v)
		}
	}
}

// view is the console sidebar, hidden from agents so they only see the
// workspace.
func (c *console) view(t theme) core.Node {
	var buttons []core.Node
	for _, sc := range c.scenarios() {
		buttons = append(buttons, ui.Button{TestID: sc.id, Text: sc.label, Variant: sc.variant, Size: ui.SizeSmall, OnPress: sc.run})
	}
	output := func(caption, testID string, content func() string) core.Node {
		return labelled(t, caption, core.View{Style: t.codeBox(), Children: []core.Node{
			core.Text{TestID: testID, ContentFunc: content, Style: t.mono()},
		}})
	}
	return agent.Hidden{
		Style: core.Style{
			Width:       core.Pt(400),
			MinWidth:    core.Pt(400),
			FlexShrink:  0,
			Background:  t.Surface(),
			Borders:     core.Edges{Left: 1},
			BorderColor: t.Border(),
		},
		Children: []core.Node{
			core.Scroll{
				Style: core.Style{FlexGrow: 1, FlexShrink: 1},
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.All(16), Gap: 14},
						Children: []core.Node{
							core.Text{Content: "Agent Console", Style: ui.TypeTitle},
							core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8}, Children: buttons},
							core.Text{TestID: "agent-status", ContentFunc: c.status.Get, Style: t.caption()},
							core.Show{When: func() bool { return c.pending.Get() != nil }, Then: func(*core.Scope) core.Node { return c.banner(t) }},
							labelled(t, "Command (Up/Down for InputHistory)", ui.Input{
								TestID:      "agent-command",
								Placeholder: "query Region = eu",
								Value:       c.command.Get,
								OnChange:    c.command.Set,
								OnSubmit:    c.run,
								OnKeyPress:  c.onKey,
							}),
							output("Last result", "agent-result", c.result.Get),
							output("Observed changes", "observe-log", func() string {
								if list := c.events.Get(); len(list) > 0 {
									return strings.Join(list, "\n")
								}
								return "(no changes yet)"
							}),
							output("Live snapshot", "snapshot-json", c.snapshot.Get),
						},
					},
				},
			},
		},
	}
}

func (c *console) banner(t theme) core.Node {
	return core.View{
		TestID: "confirm-banner",
		Style:  t.codeBox().Merge(core.Style{BorderColor: t.Danger(), Padding: core.All(12), Gap: 8}),
		Children: []core.Node{
			core.Text{Content: "Approval required", Style: ui.TypeTitle},
			core.Text{
				ContentFunc: func() string {
					if p := c.pending.Get(); p != nil {
						return p.action.Confirm
					}
					return ""
				},
				Style: ui.TypeCaption,
			},
			hstack(8,
				ui.Button{TestID: "confirm-approve", Text: "Approve", Variant: ui.ButtonDanger, Size: ui.SizeSmall, OnPress: c.approve},
				ui.Button{TestID: "confirm-deny", Text: "Deny", Variant: ui.ButtonOutline, Size: ui.SizeSmall, OnPress: c.deny},
			),
		},
	}
}
