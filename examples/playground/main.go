// Command playground demonstrates github.com/oneo-me/nsgo-ui: composable
// behaviors (behavior), decoupled semantic agent bridge (agent), agent-ready
// controls (nsgoui), and contract testing (contract).
//
// Run it from the repository root with:
//
//	go tool nsgo dev examples/playground
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
)

func main() {
	nsgo.Run(Root,
		nsgo.WindowSize(1080, 760),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 820, MinHeight: 600}),
	)
}

type pendingConfirm struct {
	action agent.Action
	steps  []agent.Step
}

func Root(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)

	projectName := core.NewSignal(cx, "Starter")
	lastNameSource := core.NewSignal(cx, "user")
	apiKey := core.NewSignal(cx, "sk-demo-initial-key")
	visibility := core.NewSignal(cx, "private")
	rateLimit := core.NewSignal(cx, 120.0)
	billingRenew := core.NewSignal(cx, false)
	alertsRenew := core.NewSignal(cx, false)
	priority := core.NewSignal(cx, "medium")
	tags := core.NewSignalFunc(cx, []string{"native", "accessible", "agent"}, slices.Equal[[]string])
	nextTagSeq := 1
	deleted := core.NewSignal(cx, false)

	approvedOnce := false
	pending := core.NewSignal[*pendingConfirm](cx, nil)
	statusText := core.NewSignal(cx, "Ready")
	snapshotJSON := core.NewSignal(cx, "")
	events := core.NewSignalFunc(cx, []string(nil), slices.Equal[[]string])
	cmdInput := core.NewSignal(cx, "")
	cmdHistory := behavior.NewInputHistory(behavior.HistoryOptions{
		Initial: []string{
			"set Project name = Nova",
			"set Billing > Auto renew = true",
			"set Priority = high",
			"press Delete project",
		},
	})

	var activeSteps []agent.Step
	bridge := agent.New(cx, agent.Options{
		Allow: func(_ context.Context, act agent.Action) (bool, error) {
			if act.Confirm == "" {
				return true, nil
			}
			if approvedOnce {
				approvedOnce = false
				return true, nil
			}
			pending.Set(&pendingConfirm{
				action: act,
				steps:  slices.Clone(activeSteps),
			})
			return false, nil
		},
	})
	_ = bridge.RegisterMCP(cx)

	appendEvent := func(line string) {
		cur := events.GetUntracked()
		next := append([]string{line}, cur...)
		if len(next) > 20 {
			next = next[:20]
		}
		events.Set(next)
	}

	bridge.Observe(func(c agent.Change) {
		detail := fmt.Sprintf("[%s] %s %q.%s", c.Source, c.Component, c.Label, c.Key)
		if c.Before != nil || c.After != nil {
			detail += fmt.Sprintf(": %v -> %v", c.Before, c.After)
		} else {
			detail += ": (redacted)"
		}
		appendEvent(detail)
	})

	refreshSnapshot := func() {
		raw, err := json.MarshalIndent(bridge.Snapshot(), "", "  ")
		if err != nil {
			snapshotJSON.Set(err.Error())
			return
		}
		snapshotJSON.Set(string(raw))
	}

	runSteps := func(label string, steps []agent.Step) {
		activeSteps = steps
		res := bridge.Act(context.Background(), steps)
		activeSteps = nil
		if res.OK {
			statusText.Set(fmt.Sprintf("%s: ok (%d changes)", label, len(res.Changes)))
		} else if res.Error != nil {
			statusText.Set(fmt.Sprintf("%s: %s — %s", label, res.Error.Code, res.Error.Message))
		}
		refreshSnapshot()
	}

	approvePending := func() {
		p := pending.GetUntracked()
		if p == nil {
			return
		}
		pending.Set(nil)
		approvedOnce = true
		runSteps("Approved", p.steps)
	}

	denyPending := func() {
		if pending.GetUntracked() == nil {
			return
		}
		pending.Set(nil)
		statusText.Set("Confirmation denied by user")
	}

	runCommand := func(raw string) {
		line := strings.TrimSpace(raw)
		if line == "" {
			return
		}
		cmdHistory.Push(line)
		cmdInput.Set("")
		switch {
		case strings.EqualFold(line, "snapshot"):
			refreshSnapshot()
			statusText.Set("Snapshot refreshed")
		case strings.HasPrefix(strings.ToLower(line), "press "):
			target := strings.TrimSpace(line[len("press "):])
			runSteps("Command", []agent.Step{{Ref: target, Action: "press"}})
		case strings.HasPrefix(strings.ToLower(line), "set "):
			rest := strings.TrimSpace(line[len("set "):])
			ref, valStr, ok := strings.Cut(rest, "=")
			if !ok {
				statusText.Set("Usage: set <label> = <value>")
				return
			}
			ref, valStr = strings.TrimSpace(ref), strings.TrimSpace(valStr)
			if b, err := strconv.ParseBool(valStr); err == nil {
				runSteps("Command", []agent.Step{{Ref: ref, Action: "setChecked", Args: []any{b}}})
				return
			}
			if f, err := strconv.ParseFloat(valStr, 64); err == nil {
				runSteps("Command", []agent.Step{{Ref: ref, Action: "setValue", Args: []any{f}}})
				return
			}
			runSteps("Command", []agent.Step{{Ref: ref, Action: "setValue", Args: []any{valStr}}})
		default:
			statusText.Set("Try: snapshot | set Project name = Nova | set Billing > Auto renew = true | press Delete project")
		}
	}

	cx.Post(refreshSnapshot)

	cardStyle := func() core.Style {
		return core.Style{
			Background:   colors.Surface(),
			BorderWidth:  1,
			BorderColor:  colors.Border(),
			CornerRadius: 10,
			Padding:      core.All(16),
			Gap:          12,
		}
	}

	priorityPicker := func(cx *core.Scope) core.Node {
		rootRef := new(core.Ref)
		rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     behavior.AxisHorizontal,
			HomeKeys: true,
		})
		levels := []struct {
			id, title string
			disabled  bool
		}{
			{"low", "Low", false},
			{"medium", "Medium", false},
			{"urgent", "Urgent", true},
			{"high", "High", false},
		}
		var refID string
		selectLevel := func(id string) {
			prev := priority.GetUntracked()
			if prev == id {
				return
			}
			priority.Set(id)
			agent.EmitChange(cx, agent.ChangeEvent{
				Ref:    refID,
				Kind:   "priority-picker",
				Label:  "Priority",
				Key:    "value",
				Before: prev,
				After:  id,
				Reason: "select",
			})
		}
		refID = agent.Register(cx, agent.Entry{
			Kind:   "priority-picker",
			Ref:    rootRef,
			Closed: true,
			Label:  func() string { return "Priority" },
			State: func() map[string]any {
				return map[string]any{"value": priority.GetUntracked()}
			},
			Items: func() []agent.Item {
				out := make([]agent.Item, len(levels))
				for i, l := range levels {
					out[i] = agent.Item{Value: l.id, Label: l.title, Disabled: l.disabled}
				}
				return out
			},
			Actions: map[string]agent.ActionFunc{
				"setValue": func(args []any) (any, error) {
					if len(args) == 0 {
						return nil, fmt.Errorf("setValue requires priority level")
					}
					want, ok := args[0].(string)
					if !ok {
						return nil, fmt.Errorf("priority must be a string")
					}
					for _, l := range levels {
						if strings.EqualFold(l.id, want) || strings.EqualFold(l.title, want) {
							if l.disabled {
								return nil, fmt.Errorf("priority %q is disabled", l.title)
							}
							selectLevel(l.id)
							return l.id, nil
						}
					}
					return nil, fmt.Errorf("unknown priority %q", want)
				},
			},
		})

		items := make([]core.Node, 0, len(levels)+1)
		for _, lvl := range levels {
			l := lvl
			items = append(items, rf.Bind(cx, core.View{
				Role:     core.RoleRadio,
				Label:    l.title,
				TestID:   "priority-" + l.id,
				Disabled: func() bool { return l.disabled },
				Selected: func() bool { return priority.Get() == l.id },
				Checked:  func() bool { return priority.Get() == l.id },
				OnPress:  func(core.PressEvent) { selectLevel(l.id) },
				StyleFunc: func() core.Style {
					st := core.Style{
						Padding:      core.Symmetric(6, 12),
						CornerRadius: 6,
						BorderWidth:  1,
						BorderColor:  colors.Border(),
						Background:   cx.Palette().Background,
					}
					if l.disabled {
						st.Opacity = core.Alpha(0.45)
					} else if priority.Get() == l.id {
						st.Background = colors.Accent()
						st.BorderColor = colors.Accent()
					}
					return st
				},
				Children: []core.Node{
					core.Text{
						Content: l.title,
						StyleFunc: func() core.Style {
							c := colors.Text()
							if priority.Get() == l.id && !l.disabled {
								c = colors.OnAccent()
							}
							return ui.TypeBody.Merge(core.Style{Color: c})
						},
					},
				},
			}, behavior.RovingItem{
				Current:  func() bool { return priority.Get() == l.id },
				Activate: func() { selectLevel(l.id) },
			}))
		}
		items = append(items, rf.Keys())
		return core.View{
			Ref:      rootRef,
			Role:     core.RoleRadioGroup,
			Label:    "Priority",
			Style:    core.Style{Direction: core.Row, Gap: 8},
			Children: items,
		}
	}

	tagChips := func(cx *core.Scope) core.Node {
		addRef := new(core.Ref)
		rec := behavior.NewFocusRecovery(cx, behavior.RecoveryOptions{
			Fallback: func() *core.Ref { return addRef },
		})
		removeTag := func(target string) {
			cur := tags.GetUntracked()
			tags.Set(slices.DeleteFunc(slices.Clone(cur), func(s string) bool { return s == target }))
		}
		return core.View{
			Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignCenter},
			Children: []core.Node{
				core.Each(tags.Get, func(s string) string { return s }, func(cx *core.Scope, item func() string, _ func() int) core.Node {
					tag := item()
					return rec.Bind(cx, core.View{
						Role:    core.RoleButton,
						Label:   "Remove tag " + tag,
						TestID:  "chip-" + tag,
						OnPress: func(core.PressEvent) { removeTag(tag) },
						StyleFunc: func() core.Style {
							return core.Style{
								Padding:      core.Symmetric(5, 10),
								CornerRadius: 999,
								BorderWidth:  1,
								BorderColor:  colors.Border(),
								Background:   cx.Palette().Background,
							}
						},
						Children: []core.Node{
							core.Text{Content: tag + " ×", Style: ui.TypeCaption},
						},
					})
				}),
				nsgoui.Button{
					Ref:     addRef,
					TestID:  "add-tag",
					Text:    "Add tag",
					Label:   "Add tag",
					Variant: ui.ButtonOutline,
					Size:    ui.SizeSmall,
					OnPress: func() {
						name := fmt.Sprintf("tag-%d", nextTagSeq)
						nextTagSeq++
						tags.Set(append(slices.Clone(tags.GetUntracked()), name))
					},
				},
			},
		}
	}

	quickMatrix := func(cx *core.Scope) core.Node {
		grid := behavior.NewGridFocus(cx, behavior.GridOptions{})
		activeCell := core.NewSignal(cx, "A")
		var rows []core.Node
		for r := range 2 {
			var cols []core.Node
			for c := range 3 {
				id := string(rune('A' + r*3 + c))
				disabled := r == 0 && c == 1
				cols = append(cols, grid.Bind(cx, core.View{
					Role:     core.RoleCell,
					Label:    "Cell " + id,
					TestID:   "grid-" + id,
					Disabled: func() bool { return disabled },
					OnPress:  func(core.PressEvent) { activeCell.Set(id) },
					StyleFunc: func() core.Style {
						st := core.Style{
							Width:          core.Pt(56),
							Height:         core.Pt(34),
							AlignItems:     core.AlignCenter,
							JustifyContent: core.JustifyCenter,
							CornerRadius:   6,
							BorderWidth:    1,
							BorderColor:    colors.Border(),
							Background:     cx.Palette().Background,
						}
						if disabled {
							st.Opacity = core.Alpha(0.4)
						} else if activeCell.Get() == id {
							st.BorderColor = colors.Accent()
							st.BorderWidth = 2
						}
						return st
					},
					Children: []core.Node{
						core.Text{Content: id, Style: ui.TypeBody},
					},
				}, behavior.GridCell{
					Row:      r,
					Col:      c,
					Current:  func() bool { return activeCell.Get() == id },
					Activate: func() { activeCell.Set(id) },
				}))
			}
			rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: cols})
		}
		rows = append(rows, grid.Keys())
		return core.View{Role: core.RoleGrid, Label: "Quick matrix", Style: core.Style{Gap: 8}, Children: rows}
	}

	workspace := core.Scroll{
		Style: core.Style{FlexGrow: 1, FlexShrink: 1},
		Children: []core.Node{
			core.View{
				Style: core.Style{Padding: core.All(24), Gap: 16},
				Children: []core.Node{
					core.Text{Content: "Project Workspace", Style: ui.TypeHeading},

					agent.Section{
						Label:     "Project",
						StyleFunc: cardStyle,
						Children: []core.Node{
							core.Text{Content: "Project", Style: ui.TypeTitle},
							core.View{
								Style: core.Style{Gap: 6},
								Children: []core.Node{
									core.Text{
										ContentFunc: func() string {
											return fmt.Sprintf("Project name (last edited by %s)", lastNameSource.Get())
										},
										Style: ui.TypeCaption,
									},
									nsgoui.Input{
										Label:  "Project name",
										TestID: "project-name",
										Value:  projectName.Get,
										OnChange: func(v string) {
											lastNameSource.Set(agent.Source(cx).String())
											projectName.Set(v)
										},
									},
								},
							},
							core.View{
								Style: core.Style{Gap: 6},
								Children: []core.Node{
									core.Text{Content: "API key (secret — agent can write, never read)", Style: ui.TypeCaption},
									nsgoui.Input{
										Label:    "API key",
										TestID:   "api-key",
										Masked:   true,
										Value:    apiKey.Get,
										OnChange: apiKey.Set,
									},
								},
							},
							core.View{
								Style: core.Style{Direction: core.Row, Gap: 16},
								Children: []core.Node{
									core.View{
										Style: core.Style{FlexGrow: 1, FlexShrink: 1, Gap: 6},
										Children: []core.Node{
											core.Text{Content: "Visibility", Style: ui.TypeCaption},
											nsgoui.Select[string]{
												Label: "Visibility",
												Value: visibility.Get,
												Options: []ui.Option[string]{
													{Value: "private", Label: "Private"},
													{Value: "internal", Label: "Internal"},
													{Value: "public", Label: "Public"},
												},
												OnChange: visibility.Set,
											},
										},
									},
									core.View{
										Style: core.Style{FlexGrow: 1, FlexShrink: 1, Gap: 6},
										Children: []core.Node{
											core.Text{
												ContentFunc: func() string { return fmt.Sprintf("Rate limit: %.0f req/s", rateLimit.Get()) },
												Style:       ui.TypeCaption,
											},
											nsgoui.Slider{
												Label:    "Rate limit",
												Min:      10,
												Max:      500,
												Step:     10,
												Value:    rateLimit.Get,
												OnChange: rateLimit.Set,
											},
										},
									},
								},
							},
						},
					},

					core.View{
						Style: core.Style{Direction: core.Row, Gap: 16},
						Children: []core.Node{
							agent.Section{
								Label:     "Billing",
								StyleFunc: func() core.Style { return cardStyle().Merge(core.Style{FlexGrow: 1, FlexShrink: 1}) },
								Children: []core.Node{
									core.Text{Content: "Billing", Style: ui.TypeTitle},
									core.View{
										Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter},
										Children: []core.Node{
											core.Text{Content: "Auto renew", Style: ui.TypeBody},
											nsgoui.Switch{
												Label:    "Auto renew",
												TestID:   "billing-renew",
												Checked:  billingRenew.Get,
												OnChange: billingRenew.Set,
											},
										},
									},
								},
							},
							agent.Section{
								Label:     "Alerts",
								StyleFunc: func() core.Style { return cardStyle().Merge(core.Style{FlexGrow: 1, FlexShrink: 1}) },
								Children: []core.Node{
									core.Text{Content: "Alerts", Style: ui.TypeTitle},
									core.View{
										Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter},
										Children: []core.Node{
											core.Text{Content: "Auto renew", Style: ui.TypeBody},
											nsgoui.Switch{
												Label:    "Auto renew",
												TestID:   "alerts-renew",
												Checked:  alertsRenew.Get,
												OnChange: alertsRenew.Set,
											},
										},
									},
								},
							},
						},
					},

					agent.Section{
						Label:     "Custom Behaviors",
						StyleFunc: cardStyle,
						Children: []core.Node{
							core.Text{Content: "Custom Behaviors (behavior)", Style: ui.TypeTitle},
							core.View{
								Style: core.Style{Gap: 6},
								Children: []core.Node{
									core.Text{Content: "Priority (RovingFocus + agent.Register)", Style: ui.TypeCaption},
									core.Func(priorityPicker),
								},
							},
							core.View{
								Style: core.Style{Gap: 6},
								Children: []core.Node{
									core.Text{Content: "Tags (FocusRecovery on delete)", Style: ui.TypeCaption},
									core.Func(tagChips),
								},
							},
							core.View{
								Style: core.Style{Gap: 6},
								Children: []core.Node{
									core.Text{Content: "Quick matrix (GridFocus 2D arrows)", Style: ui.TypeCaption},
									core.Func(quickMatrix),
								},
							},
						},
					},

					core.View{
						Style: core.Style{Direction: core.Row, Gap: 16},
						Children: []core.Node{
							agent.Hidden{
								StyleFunc: func() core.Style { return cardStyle().Merge(core.Style{FlexGrow: 1, FlexShrink: 1}) },
								Children: []core.Node{
									core.Text{Content: "Recovery Codes (agent.Hidden)", Style: ui.TypeTitle},
									core.Text{Content: "XXXX-9281-KLMN", Style: core.Style{FontFamily: ui.Mono, FontSize: 13}},
									nsgoui.Button{
										Label:   "Copy recovery code",
										Text:    "Copy code",
										Variant: ui.ButtonOutline,
										Size:    ui.SizeSmall,
										OnPress: func() {},
									},
								},
							},
							agent.Confirm{
								Message:   "Deletes the project and all deployments",
								StyleFunc: func() core.Style { return cardStyle().Merge(core.Style{FlexGrow: 1, FlexShrink: 1}) },
								Children: []core.Node{
									core.Text{Content: "Danger Zone (agent.Confirm)", Style: ui.TypeTitle},
									core.Text{
										TestID: "delete-state",
										ContentFunc: func() string {
											if deleted.Get() {
												return "Project deleted"
											}
											return "Project active"
										},
										Style: ui.TypeCaption,
									},
									nsgoui.Button{
										TestID:  "delete-project",
										Label:   "Delete project",
										Text:    "Delete project",
										Variant: ui.ButtonDanger,
										Size:    ui.SizeSmall,
										OnPress: func() { deleted.Set(true) },
									},
								},
							},
						},
					},
				},
			},
		},
	}

	consoleSidebar := agent.Hidden{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:       core.Pt(380),
				MinWidth:    core.Pt(380),
				FlexShrink:  0,
				Background:  colors.Surface(),
				Borders:     core.Edges{Left: 1},
				BorderColor: colors.Border(),
			}
		},
		Children: []core.Node{
			core.Scroll{
				Style: core.Style{FlexGrow: 1, FlexShrink: 1},
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.All(16), Gap: 14},
						Children: []core.Node{
							core.Text{Content: "Agent Console", Style: ui.TypeTitle},
							core.View{
								Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8},
								Children: []core.Node{
									ui.Button{
										TestID: "scenario-configure",
										Text:   "Configure Project",
										Size:   ui.SizeSmall,
										OnPress: func() {
											runSteps("Configure Project", []agent.Step{
												{Ref: "Project name", Action: "setValue", Args: []any{"Atlas"}},
												{Ref: "API key", Action: "setValue", Args: []any{"sk-rotated-by-agent"}},
												{Ref: "Visibility", Action: "setValue", Args: []any{"Internal"}},
												{Ref: "Rate limit", Action: "setValue", Args: []any{300.0}},
												{Ref: "Billing > Auto renew", Action: "setChecked", Args: []any{true}},
												{Ref: "Priority", Action: "setValue", Args: []any{"High"}},
												{Ref: "Project name", Action: "expect", Args: []any{"Atlas"}},
											})
										},
									},
									ui.Button{
										TestID:  "scenario-delete",
										Text:    "Try Delete",
										Variant: ui.ButtonDanger,
										Size:    ui.SizeSmall,
										OnPress: func() {
											runSteps("Try Delete", []agent.Step{
												{Ref: "Delete project", Action: "press"},
											})
										},
									},
									ui.Button{
										TestID:  "scenario-snapshot",
										Text:    "Snapshot",
										Variant: ui.ButtonOutline,
										Size:    ui.SizeSmall,
										OnPress: func() {
											refreshSnapshot()
											statusText.Set("Snapshot refreshed")
										},
									},
								},
							},
							core.Text{
								TestID:      "agent-status",
								ContentFunc: statusText.Get,
								StyleFunc:   func() core.Style { return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()}) },
							},

							core.Show{
								When: func() bool { return pending.Get() != nil },
								Then: func(*core.Scope) core.Node {
									return core.View{
										TestID: "confirm-banner",
										StyleFunc: func() core.Style {
											return core.Style{
												Background:   cx.Palette().Background,
												BorderWidth:  1,
												BorderColor:  colors.Danger(),
												CornerRadius: 8,
												Padding:      core.All(12),
												Gap:          8,
											}
										},
										Children: []core.Node{
											core.Text{Content: "Approval required", Style: ui.TypeTitle},
											core.Text{
												ContentFunc: func() string {
													if p := pending.Get(); p != nil {
														return p.action.Confirm
													}
													return ""
												},
												Style: ui.TypeCaption,
											},
											core.View{
												Style: core.Style{Direction: core.Row, Gap: 8},
												Children: []core.Node{
													ui.Button{
														TestID:  "confirm-approve",
														Text:    "Approve",
														Variant: ui.ButtonDanger,
														Size:    ui.SizeSmall,
														OnPress: approvePending,
													},
													ui.Button{
														TestID:  "confirm-deny",
														Text:    "Deny",
														Variant: ui.ButtonOutline,
														Size:    ui.SizeSmall,
														OnPress: denyPending,
													},
												},
											},
										},
									}
								},
							},

							core.View{
								Style: core.Style{Gap: 6},
								Children: []core.Node{
									core.Text{Content: "Command (Up/Down for InputHistory)", Style: ui.TypeCaption},
									ui.Input{
										TestID:      "agent-command",
										Placeholder: "set Project name = Nova",
										Value:       cmdInput.Get,
										OnChange:    cmdInput.Set,
										OnSubmit:    runCommand,
										OnKeyPress: func(key string) {
											switch key {
											case "ArrowUp":
												if v, ok := cmdHistory.Prev(cmdInput.GetUntracked()); ok {
													cmdInput.Set(v)
												}
											case "ArrowDown":
												if v, ok := cmdHistory.Next(); ok {
													cmdInput.Set(v)
												}
											}
										},
									},
								},
							},

							core.View{
								Style: core.Style{Gap: 6},
								Children: []core.Node{
									core.Text{Content: "Observed Changes", Style: ui.TypeCaption},
									core.View{
										TestID: "observe-log",
										StyleFunc: func() core.Style {
											return core.Style{
												Background:   cx.Palette().Background,
												BorderWidth:  1,
												BorderColor:  colors.Border(),
												CornerRadius: 8,
												Padding:      core.All(10),
												Gap:          4,
											}
										},
										Children: []core.Node{
											core.Text{
												ContentFunc: func() string {
													list := events.Get()
													if len(list) == 0 {
														return "(no changes yet)"
													}
													return strings.Join(list, "\n")
												},
												Style: core.Style{FontFamily: ui.Mono, FontSize: 11, LineHeight: 16},
											},
										},
									},
								},
							},

							core.View{
								Style: core.Style{Gap: 6},
								Children: []core.Node{
									core.Text{Content: "Live Snapshot JSON", Style: ui.TypeCaption},
									core.View{
										StyleFunc: func() core.Style {
											return core.Style{
												Background:   cx.Palette().Background,
												BorderWidth:  1,
												BorderColor:  colors.Border(),
												CornerRadius: 8,
												Padding:      core.All(10),
											}
										},
										Children: []core.Node{
											core.Text{
												TestID:      "snapshot-json",
												ContentFunc: snapshotJSON.Get,
												Style:       core.Style{FontFamily: ui.Mono, FontSize: 11, LineHeight: 15},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pct(100),
				Height:     core.Pct(100),
				Direction:  core.Row,
				Background: cx.Palette().Background,
				Color:      colors.Text(),
			}
		},
		Children: []core.Node{workspace, consoleSidebar},
	}
}
