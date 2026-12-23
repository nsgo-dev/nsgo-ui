package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/examples/playground/locales"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// approval is a step waiting for a person in the approval banner: Allow
// waits on answer while the banner shows the step.
type approval struct {
	action agent.Action
	answer chan bool
}

// console is the in-process Agent Console: it drives the workspace through
// the agent.Bridge the way an agent connected over MCP would.
type console struct {
	cx *core.Scope
	// bridge runs the console's steps with Act and serves MCP: its Allow
	// answers on the graph goroutine, so it refuses confirmed steps.
	bridge *agent.Bridge
	// prompting shares bridge's components but asks a person: its Allow
	// waits for the approval banner, so it runs steps with ActAsync.
	prompting *agent.Bridge
	// changes records every change, so an agent's can be undone.
	changes *agent.History
	// staged holds the values the stage scenario tried, until reverted.
	staged *agent.Staged

	pending *core.Signal[*approval]

	status, snapshot, result *core.Signal[string]
	// timelineRev bumps when changes updates so timelineText recomputes in
	// the active language.
	timelineRev *core.Signal[int]
	events      *core.Signal[[]string]
	command     *core.Signal[string]
	history     *behavior.InputHistory
}

func newConsole(cx *core.Scope) *console {
	c := &console{
		cx:          cx,
		pending:     core.NewSignal[*approval](cx, nil),
		status:      core.NewSignal(cx, ""),
		snapshot:    core.NewSignal(cx, ""),
		result:      core.NewSignal(cx, ""),
		timelineRev: core.NewSignal(cx, 0),
		events:      core.NewSignalFunc(cx, []string(nil), slices.Equal[[]string]),
		command:     core.NewSignal(cx, ""),
		history: behavior.NewInputHistory(behavior.HistoryOptions{Initial: []string{
			"query Region = eu",
			"set Project name = Nova",
			"set Billing > Auto renew = true",
			"set Priority = high",
			"set Rating = 4 stars",
		}}),
	}
	c.bridge = agent.New(cx, agent.Options{Allow: c.allow})
	c.prompting = agent.New(cx, agent.Options{Allow: c.ask})
	_ = c.bridge.RegisterMCP(cx)
	c.bridge.Observe(c.observe)
	c.changes = agent.NewHistory(c.bridge, agent.HistoryOptions{})
	c.changes.Subscribe(c.refreshTimeline)
	cx.Post(c.refreshSnapshot)
	c.refreshTimeline()
	return c
}

// allow approves steps without a confirmation message; it runs on the
// graph goroutine, where no person can answer, so it refuses the others.
func (c *console) allow(_ context.Context, act agent.Action) (bool, error) {
	if act.Confirm != "" {
		return false, errors.New("needs a person: use the approval prompt")
	}
	return true, nil
}

// ask approves steps without a confirmation message and, for the others,
// shows the approval banner and waits for the person's answer. It runs on a
// goroutine of ActAsync's, so it reaches the graph through Post.
func (c *console) ask(ctx context.Context, act agent.Action) (bool, error) {
	if act.Confirm == "" {
		return true, nil
	}
	a := &approval{action: act, answer: make(chan bool, 1)}
	c.cx.Post(func() { c.pending.Set(a) })
	defer c.cx.Post(func() {
		if c.pending.GetUntracked() == a {
			c.pending.Set(nil)
		}
	})
	select {
	case ok := <-a.answer:
		return ok, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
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
	res := c.bridge.Act(context.Background(), steps)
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

// actAsync is act for steps whose actions finish later, or that wait for a
// person's approval: it waits for each before the next and reports the
// result once the last finishes.
func (c *console) actAsync(label string, steps []agent.Step) {
	c.status.Set(label + ": running…")
	c.prompting.ActAsync(context.Background(), steps, func(res agent.ActResult) {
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

// answer gives the person's answer to the step waiting in the banner.
func (c *console) answer(ok bool) {
	a := c.pending.GetUntracked()
	if a == nil {
		return
	}
	c.pending.Set(nil)
	a.answer <- ok
}

// undoAgent puts back every change the agent made, keeping a person's.
func (c *console) undoAgent() {
	failed := c.changes.UndoSource(agent.SourceAgent)
	reverted := 0
	for _, e := range c.changes.Entries() {
		if e.Reverted && e.Source == agent.SourceAgent.String() {
			reverted++
		}
	}
	c.status.Set(fmt.Sprintf("Undo agent changes: %d reverted, %d not restored", reverted, len(failed)))
	c.result.Set(pretty(c.changes.Entries()))
	c.cx.Post(c.refreshSnapshot)
}

// refreshTimeline triggers a recompute of the history timeline text.
func (c *console) refreshTimeline() {
	c.timelineRev.Update(func(n int) int { return n + 1 })
}

// timelineText lists the history's entries, newest first, marking the last
// one applied and those put back, localized with msgs.
func (c *console) timelineText(msgs locales.Messages) string {
	_ = c.timelineRev.Get()
	entries, pos := c.changes.Entries(), c.changes.Position()
	var lines []string
	for i := len(entries) - 1; i >= max(len(entries)-12, 0); i-- {
		mark := "  "
		switch {
		case entries[i].Reverted:
			mark = "× "
		case i == pos-1:
			mark = "→ "
		case i >= pos:
			mark = "· "
		}
		lines = append(lines, mark+c.changes.DescribeEntry(entries[i]))
	}
	if len(lines) == 0 {
		return msgs.ConsoleNoChanges()
	}
	return fmt.Sprintf("%s\n%s", msgs.ConsoleTimelinePosition(pos, len(entries)), strings.Join(lines, "\n"))
}

// seek moves the controls by steps entries through the history: back
// puts each entry's previous value back, forward its value again.
func (c *console) seek(label string, steps int) {
	from := c.changes.Position()
	failed := c.changes.Seek(from + steps)
	c.status.Set(fmt.Sprintf("%s: position %d → %d of %d, %d not restored", label, from, c.changes.Position(), len(c.changes.Entries()), len(failed)))
	c.refreshTimeline()
	c.cx.Post(c.refreshSnapshot)
}

// stage tries a plan on the real controls, to keep or revert.
func (c *console) stage() {
	if c.staged != nil {
		c.staged.Revert(context.Background())
	}
	c.staged = agent.StageChanges(context.Background(), c.bridge, []agent.StageChange{
		{Ref: "Visibility", Value: "Public"},
		{Ref: "Rate limit", Value: 450},
		{Ref: "Billing > Auto renew", Value: true},
	})
	c.status.Set(fmt.Sprintf("Stage changes: %d staged; Revert staged puts them back", len(c.staged.Applied)))
	c.result.Set(pretty(c.staged.Applied))
	c.cx.Post(c.refreshSnapshot)
}

func (c *console) revertStaged() {
	if c.staged == nil {
		c.status.Set("Revert staged: nothing staged")
		return
	}
	failed := c.staged.Revert(context.Background())
	c.status.Set(fmt.Sprintf("Revert staged: %d put back, %d not restored", len(c.staged.Applied)-len(failed), len(failed)))
	c.staged = nil
	c.cx.Post(c.refreshSnapshot)
}

// scenario is one Agent Console button.
type scenario struct {
	id, label string
	variant   ui.ButtonVariant
	run       func()
}

func (c *console) scenarios(msgs locales.Messages) []scenario {
	return []scenario{
		{"scenario-snapshot", msgs.ScenarioSnapshot(), ui.ButtonOutline, func() {
			c.refreshSnapshot()
			c.status.Set(fmt.Sprintf("Snapshot: %d components", len(c.bridge.Snapshot())))
		}},
		{"scenario-query", msgs.ScenarioQuery(), ui.ButtonOutline, func() {
			q := agent.QueryParams{Within: "Region", Text: "eu"}
			if c.bridge.Query(q).Error != "" {
				c.bridge.Act(context.Background(), []agent.Step{{Ref: "Catalog", Action: "setValue", Args: []any{"collections"}}})
			}
			c.query(q)
		}},
		{"scenario-configure", msgs.ScenarioConfigure(), ui.ButtonPrimary, func() {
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
		{"scenario-reveal", msgs.ScenarioReveal(), ui.ButtonOutline, func() {
			c.act("Reveal", []agent.Step{
				{Ref: "Two-factor auth", Action: "setChecked", Args: []any{true}},
				{Ref: "Webhook URL", Action: "setValue", Args: []any{"https://hooks.example.com/deploy"}},
				{Ref: "Cache dependencies", Action: "setChecked", Args: []any{true}},
				{Ref: "Only failing", Action: "setChecked", Args: []any{true}},
				{Ref: "Filters", Action: "close"},
			})
		}},
		{"scenario-command", msgs.ScenarioCommand(), ui.ButtonOutline, func() {
			c.act("Run command", []agent.Step{
				{Ref: "Commands", Action: "run", Args: []any{"View > Open environment"}},
				{Ref: "Preview deployments", Action: "setChecked", Args: []any{true}},
				{Ref: "Environment", Action: "close"},
			})
		}},
		{"scenario-code", msgs.ScenarioCode(), ui.ButtonOutline, func() {
			c.act("Enter code", []agent.Step{{Ref: "Verification code", Action: "setValue", Args: []any{"482913"}}})
		}},
		{"scenario-move", msgs.ScenarioMove(), ui.ButtonOutline, func() {
			c.act("Move file", []agent.Step{{Ref: "Files", Action: "move", Args: []any{"README.md", "docs", "inside"}}})
		}},
		{"scenario-toast", msgs.ScenarioToast(), ui.ButtonOutline, func() {
			c.act("Undo deploy", []agent.Step{
				{Ref: "Deploy", Action: "press"},
				{Ref: "Notifications", Action: "act", Args: []any{"Deployed"}},
			})
		}},
		{"scenario-secret", msgs.ScenarioSecret(), ui.ButtonOutline, func() {
			res := c.act("Rotate secret", []agent.Step{{Ref: "API key", Action: "setValue", Args: []any{"sk-rotated-by-agent"}}})
			if !res.OK {
				return
			}
			read := c.bridge.Act(context.Background(), []agent.Step{{Ref: "API key", Action: "expect", Args: []any{"sk-rotated-by-agent"}}})
			if read.Error != nil {
				c.status.Set("Rotate secret: written; reading it back refused — " + read.Error.Message)
			}
		}},
		{"scenario-invite", msgs.ScenarioInvite(), ui.ButtonOutline, func() {
			c.act("Invite member", []agent.Step{
				{Ref: "Member email", Action: "setValue", Args: []any{"grace@example.com"}},
				{Ref: "Seats", Action: "setValue", Args: []any{3}},
				{Ref: "Member role", Action: "setValue", Args: []any{"Editor"}},
				{Ref: "Invite member", Action: "submit"},
			})
		}},
		{"scenario-channel", msgs.ScenarioChannel(), ui.ButtonOutline, func() {
			c.act("Switch channel", []agent.Step{{Ref: "Release channel", Action: "setValue", Args: []any{"Nightly"}}})
		}},
		{"scenario-publish", msgs.ScenarioPublish(), ui.ButtonOutline, func() {
			c.actAsync("Publish release", []agent.Step{{Ref: "Release > Publish release", Action: "press"}})
		}},
		{"scenario-hidden", msgs.ScenarioHidden(), ui.ButtonOutline, func() {
			c.act("Try hidden", []agent.Step{{Ref: "Copy recovery code", Action: "press"}})
		}},
		{"scenario-undo", msgs.ScenarioUndo(), ui.ButtonOutline, c.undoAgent},
		{"scenario-back", msgs.ScenarioBack(), ui.ButtonOutline, func() { c.seek("Step back", -1) }},
		{"scenario-forward", msgs.ScenarioForward(), ui.ButtonOutline, func() { c.seek("Step forward", 1) }},
		{"scenario-stage", msgs.ScenarioStage(), ui.ButtonOutline, c.stage},
		{"scenario-revert", msgs.ScenarioRevert(), ui.ButtonOutline, c.revertStaged},
		{"scenario-delete", msgs.ScenarioDelete(), ui.ButtonDanger, func() {
			c.actAsync("Delete project", []agent.Step{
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
	msgs := locales.For(t.cx)
	var buttons []core.Node
	for _, sc := range c.scenarios(msgs) {
		buttons = append(buttons, nsgoui.Button{TestID: sc.id, Text: sc.label, Variant: sc.variant, Size: ui.SizeSmall, OnPress: sc.run})
	}
	output := func(caption, testID string, content func() string) core.Node {
		return labelled(t, caption, core.View{Style: t.codeBox(), Children: []core.Node{
			core.Text{TestID: testID, ContentFunc: content, Style: t.mono(), MaxLines: 24, EllipsizeMode: core.EllipsizeTail},
		}})
	}
	return agent.Hidden{
		TestID: "agent-console",
		Style: core.Style{
			Width:       core.Pt(400),
			MinWidth:    core.Pt(400),
			FlexShrink:  core.NoShrink,
			Height:      core.Pct(100),
			Background:  t.Chrome(),
			Borders:     core.Edges{Left: 1},
			BorderColor: t.LineFaint(),
		},
		Children: []core.Node{
			core.Scroll{
				Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.All(space5), Gap: space4},
						Children: []core.Node{
							core.Text{
								TestID:  "agent-console-title",
								Content: msgs.ConsoleTitle(),
								Style: core.Style{
									FontSize:   textLG,
									FontWeight: core.FontWeightSemibold,
									LineHeight: 22,
								},
							},
							core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: buttons},
							core.View{
								Style: core.Style{
									Background:   t.Surface1(),
									BorderWidth:  1,
									BorderColor:  t.LineFaint(),
									CornerRadius: radiusControl,
									Padding:      core.Symmetric(8, 12),
								},
								Children: []core.Node{
									core.Text{TestID: "agent-status", ContentFunc: func() string {
										if s := c.status.Get(); s != "" {
											return s
										}
										return msgs.ConsoleReady()
									}, Style: t.caption()},
								},
							},
							core.Show{When: func() bool { return c.pending.Get() != nil }, Then: func(*core.Scope) core.Node { return c.banner(t) }},
							labelled(t, msgs.ConsoleCommandLabel(), nsgoui.Input{
								TestID:      "agent-command",
								Placeholder: msgs.ConsoleCommandPlaceholder(),
								Value:       c.command.Get,
								OnChange:    c.command.Set,
								OnSubmit:    c.run,
								OnKeyPress:  c.onKey,
							}),
							output(msgs.ConsoleLastResult(), "agent-result", c.result.Get),
							output(msgs.ConsoleObservedChanges(), "observe-log", func() string {
								if list := c.events.Get(); len(list) > 0 {
									return strings.Join(list, "\n")
								}
								return msgs.ConsoleNoChanges()
							}),
							output(msgs.ConsoleHistory(), "history-log", func() string { return c.timelineText(msgs) }),
							output(msgs.ConsoleLiveSnapshot(), "snapshot-json", c.snapshot.Get),
						},
					},
				},
			},
		},
	}
}

func (c *console) banner(t theme) core.Node {
	msgs := locales.For(t.cx)
	return core.View{
		TestID: "confirm-banner",
		Style:  t.codeBox().Merge(core.Style{Background: t.DangerTint(), BorderColor: t.Danger(), Padding: core.All(space3), Gap: space2}),
		Children: []core.Node{
			title(msgs.ConsoleApprovalRequired()),
			core.Text{
				TestID: "confirm-message",
				ContentFunc: func() string {
					if a := c.pending.Get(); a != nil {
						return msgs.ConsoleApprovalMessage(a.action.Action, a.action.Label, a.action.Confirm)
					}
					return ""
				},
				Style: t.caption(),
			},
			hstack(8,
				nsgoui.Button{TestID: "confirm-approve", Text: msgs.ConsoleApprove(), Variant: ui.ButtonDanger, Size: ui.SizeSmall, OnPress: func() { c.answer(true) }},
				nsgoui.Button{TestID: "confirm-deny", Text: msgs.ConsoleDeny(), Variant: ui.ButtonOutline, Size: ui.SizeSmall, OnPress: func() { c.answer(false) }},
			),
		},
	}
}
