package main

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/command"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/drawer"
	"github.com/nsgo-dev/nsgo-ui/pkg/hovercard"
	"github.com/nsgo-dev/nsgo-ui/pkg/meter"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/otpinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/pagination"
	"github.com/nsgo-dev/nsgo-ui/pkg/passwordinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/progress"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo-ui/pkg/separator"
	"github.com/nsgo-dev/nsgo-ui/pkg/toast"
	"github.com/nsgo-dev/nsgo-ui/pkg/toggle"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo-ui/pkg/tooltip"
	"github.com/nsgo-dev/nsgo-ui/pkg/tree"
	textmatch "github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/ui"
)

// files is the project tree's data: each folder's children, "" holding the
// top level, which moves change.
type files struct {
	kids *core.Signal[map[string][]string]
}

func newFiles(cx *core.Scope) *files {
	return &files{kids: core.NewSignalFunc(cx, map[string][]string{
		"":     {"docs", "src", "README.md"},
		"docs": {"guide.md"},
		"src":  {"main.go", "app.go"},
	}, func(a, b map[string][]string) bool { return false })}
}

// move applies a tree.Move to the data.
func (f *files) move(m tree.Move[string], _ *primitive.Details) {
	kids := map[string][]string{}
	for p, ks := range f.kids.GetUntracked() {
		kids[p] = slices.DeleteFunc(slices.Clone(ks), func(k string) bool { return k == m.Key })
	}
	kids[m.Parent] = slices.Insert(kids[m.Parent], min(m.Index, len(kids[m.Parent])), m.Key)
	f.kids.Set(kids)
}

// parent returns the folder holding key, "" for the top level.
func (f *files) parent(key string) string {
	for p, ks := range f.kids.Get() {
		if slices.Contains(ks, key) {
			return p
		}
	}
	return ""
}

// controlsSection shows the toggle, toggle group, segmented control,
// separator, progress bar, meter and pagination.
func controlsSection(t theme, s *state) core.Node {
	align := func(value, label string, disabled bool) core.Node {
		v := core.View{TestID: "align-" + value, Label: label, Style: t.control(), Children: text(label)}
		if disabled {
			v.Disabled = always
		}
		return toggle.Item{Value: value, View: v}
	}
	segment := func(value, label string, disabled bool) core.Node {
		v := core.View{TestID: "priority-" + value, Label: label, Style: t.control(), Children: text(label)}
		if disabled {
			v.Disabled = always
		}
		return segmented.Item{Value: value, View: v}
	}
	pageButton := func(id, label string) core.View {
		return core.View{TestID: id, Style: t.control(), Children: text(label)}
	}
	return agent.Section{
		Label: "Controls",
		Style: t.card(),
		Children: []core.Node{
			title("Controls"),
			hstack(16,
				labelled(t, "Toggle (toggle)", toggle.Root{
					Pressed:         s.pinned.Get,
					OnPressedChange: func(on bool, _ *primitive.Details) { s.pinned.Set(on) },
					View:            core.View{TestID: "pin", Label: "Pin project", Style: t.control(), Children: text("📌 Pin")},
				}),
				labelled(t, "Toggle group (toggle)", toggle.Group{
					Value:         s.align.Get,
					OnValueChange: func(v []string, _ *primitive.Details) { s.align.Set(v) },
					View: core.View{TestID: "alignment", Label: "Alignment", Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
						align("left", "Left", false),
						align("center", "Center", false),
						align("justify", "Justify", true),
						align("right", "Right", false),
					}},
				}),
				labelled(t, "Priority (segmented)", segmented.Root{
					Value:         s.priority.Get,
					OnValueChange: func(v string, _ *primitive.Details) { s.priority.Set(v) },
					View: core.View{TestID: "priority", Label: "Priority", Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
						segment("low", "Low", false),
						segment("medium", "Medium", false),
						segment("urgent", "Urgent", true),
						segment("high", "High", false),
					}},
				}),
			),
			separator.Root{View: core.View{TestID: "controls-separator", Style: core.Style{Height: core.Pt(1), Background: t.LineFaint()}}},
			hstack(16,
				core.View{Style: core.Style{Width: core.Pt(220), Gap: 6}, Children: []core.Node{
					progress.Root{
						Value:  s.deploy.Get,
						Locale: i18n.Language(t.cx),
						GetValueLabel: func(formatted string, raw float64) string {
							return fmt.Sprintf("%s (%g/100)", formatted, raw)
						},
						View: core.View{TestID: "deploy-progress", Style: core.Style{Gap: 4}, Children: []core.Node{
							progress.Label{View: core.View{Children: []core.Node{core.Text{Content: "Deploy progress", Style: t.caption()}}}},
							progress.Track{View: core.View{Style: core.Style{Height: core.Pt(6), CornerRadius: 3, Background: t.LineFaint()}, Children: []core.Node{
								progress.Indicator{View: core.View{Style: core.Style{Height: core.Pt(6), CornerRadius: 3, Background: t.Accent()}}},
							}}},
							progress.Value{Text: core.Text{TestID: "deploy-progress-text", Style: t.caption()}},
						}},
					},
				}},
				core.View{Style: core.Style{Width: core.Pt(220), Gap: 6}, Children: []core.Node{
					meter.Root{
						Value: s.storage.Get, Max: 50, High: new(40.0), Optimum: new(0.0),
						Locale: i18n.Language(t.cx),
						GetValueLabel: func(formatted string, raw float64) string {
							return fmt.Sprintf("%s (%g / 50 GB)", formatted, raw)
						},
						View: core.View{TestID: "storage", Style: core.Style{Gap: 4}, Children: []core.Node{
							meter.Label{View: core.View{Children: []core.Node{core.Text{Content: "Storage", Style: t.caption()}}}},
							meter.Track{View: core.View{Style: core.Style{Height: core.Pt(6), CornerRadius: 3, Background: t.LineFaint()}, Children: []core.Node{
								meter.Indicator{View: core.View{Style: core.Style{Height: core.Pt(6), CornerRadius: 3, Background: t.Accent()}}},
							}}},
							meter.Value{Text: core.Text{Style: t.caption()}},
						}},
					},
				}},
			),
			labelled(t, "Deployments (pagination)", pagination.Root{
				Page:         s.page.Get,
				OnPageChange: func(p int, _ *primitive.Details) { s.page.Set(p) },
				Total:        func() int { return 118 },
				PageSize:     10,
				Boundaries:   1,
				View: core.View{TestID: "deployments", Label: "Deployments", Style: core.Style{Direction: core.Row, Gap: 4, AlignItems: core.AlignCenter}, Children: []core.Node{
					pagination.First{View: pageButton("page-first", "«")},
					pagination.Previous{View: pageButton("page-prev", "‹")},
					pagination.Pages{Item: func(cx *core.Scope, item behavior.PageItem) core.Node {
						if item.Ellipsis {
							return pagination.Ellipsis{View: core.View{Style: core.Style{Padding: core.Symmetric(6, 4)}, Children: text("…")}}
						}
						return pagination.Page{Page: item.Page, View: pageButton(fmt.Sprint("page-", item.Page), fmt.Sprint(item.Page))}
					}},
					pagination.Next{View: pageButton("page-next", "›")},
					pagination.Last{View: pageButton("page-last", "»")},
				}},
			}),
		},
	}
}

// inputsSection shows the number, password, one-time code and token inputs.
func inputsSection(t theme, s *state) core.Node {
	field := core.Style{
		Padding:      core.Symmetric(6, 10),
		MinHeight:    core.Pt(sizeMd),
		CornerRadius: radiusControl,
		BorderWidth:  1,
		BorderColor:  t.LineStrong(),
		Background:   t.Surface1(),
		Color:        t.Ink(),
		FocusVisible: t.focusRing(),
	}
	var slots []core.Node
	for i := range 6 {
		slots = append(slots, otpinput.Slot{Index: i, View: core.Input{
			TestID: fmt.Sprint("code-", i),
			Style:  field.Merge(core.Style{Width: core.Pt(34), TextAlign: core.TextAlignCenter}),
		}})
	}
	return agent.Section{
		Label: "Inputs",
		Style: t.card(),
		Children: []core.Node{
			title("Inputs"),
			hstack(16,
				labelled(t, "Replicas (numberinput)", numberinput.Root{
					Min: 1, Max: 10, Step: 1,
					Value:         s.replicas.Get,
					OnValueChange: func(v float64, _ *primitive.Details) { s.replicas.Set(v) },
					View: core.View{Label: "Replicas", Style: core.Style{Direction: core.Row, Gap: 4, AlignItems: core.AlignCenter}, Children: []core.Node{
						numberinput.Decrement{View: core.View{TestID: "replicas-dec", Label: "Fewer replicas", Style: t.control(), Children: text("−")}},
						numberinput.Input{View: core.Input{TestID: "replicas", Style: field.Merge(core.Style{Width: core.Pt(56), TextAlign: core.TextAlignCenter})}},
						numberinput.Increment{View: core.View{TestID: "replicas-inc", Label: "More replicas", Style: t.control(), Children: text("+")}},
					}},
				}),
				labelled(t, "Database password (passwordinput)", passwordinput.Root{
					Value:         s.dbPassword.Get,
					OnValueChange: func(v string, _ *primitive.Details) { s.dbPassword.Set(v) },
					View: core.View{Label: "Database password", Style: core.Style{Direction: core.Row, Gap: 4, AlignItems: core.AlignCenter}, Children: []core.Node{
						passwordinput.Input{View: core.Input{TestID: "db-password", Style: field.Merge(core.Style{Width: core.Pt(180)})}},
						passwordinput.Toggle{View: core.View{TestID: "db-password-toggle", Label: "Show password", Style: t.control(), Children: text("👁")}},
					}},
				}),
			),
			labelled(t, "Verification code (otpinput)", hstack(10,
				otpinput.Root{
					Length:        6,
					Value:         s.code.Get,
					OnValueChange: func(v string, _ *primitive.Details) { s.code.Set(v) },
					OnComplete:    func(string) { s.verified.Set(true) },
					View:          core.View{TestID: "code", Label: "Verification code", Style: core.Style{Direction: core.Row, Gap: 6}, Children: slots},
				},
				core.Text{
					TestID: "code-state",
					ContentFunc: func() string {
						if s.verified.Get() {
							return "Code verified"
						}
						return "Waiting for code"
					},
					Style: t.caption(),
				},
			)),
			labelled(t, "Domains (tokeninput)", tokeninput.Root{
				Value:         s.domains.Get,
				OnValueChange: func(v []string, _ *primitive.Details) { s.domains.Set(v) },
				View: core.View{Label: "Domains", Style: field.Merge(core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6, AlignItems: core.AlignCenter}), Children: []core.Node{
					tokeninput.List{
						View: core.View{TestID: "domains", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}},
						Row: func(cx *core.Scope, token func() string) core.Node {
							return tokeninput.Token{View: core.View{
								Style: t.control().Merge(core.Style{Padding: core.Symmetric(2, 8), CornerRadius: 999}),
								Children: []core.Node{
									core.Text{ContentFunc: token, Style: ui.TypeCaption},
									tokeninput.Remove{View: core.View{LabelFunc: func() string { return "Remove " + token() }, Children: text("×")}},
								},
							}}
						},
					},
					tokeninput.Input{View: core.Input{TestID: "domain-input", Placeholder: "Add a domain", Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(120)}}},
				}},
			}),
		},
	}
}

// feedbackSection shows a tooltip, a hover card, a drawer and the button
// adding toasts.
func feedbackSection(t theme, s *state) core.Node {
	return agent.Section{
		Label: "Feedback",
		Style: t.card(),
		Children: []core.Node{
			title("Feedback"),
			hstack(10,
				tooltip.Root{Label: "Copies the deploy URL", Children: []core.Node{
					tooltip.Trigger{View: core.View{TestID: "copy-url-trigger", Children: []core.Node{
						nsgoui.Button{TestID: "copy-url", Label: "Copy URL", Text: "Copy URL (tooltip)", Variant: ui.ButtonOutline, Size: ui.SizeSmall, OnPress: func() {}},
					}}},
					tooltip.Content{Side: behavior.SideTop, SideOffset: 6, View: core.View{TestID: "copy-url-tip", Style: t.panel().Merge(core.Style{Padding: core.Symmetric(4, 8)}), Children: []core.Node{
						core.Text{Content: "Copies the deploy URL", Style: ui.TypeCaption},
					}}},
				}},
				hovercard.Root{Label: "Ada Lovelace", Children: []core.Node{
					hovercard.Trigger{View: core.View{Children: []core.Node{
						nsgoui.Button{TestID: "owner", Label: "Owner @ada", Text: "@ada (hovercard)", Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: func() {}},
					}}},
					hovercard.Content{Side: behavior.SideBottom, SideOffset: 6, View: core.View{TestID: "owner-card", Style: t.panel().Merge(core.Style{Width: core.Pt(220)}), Children: []core.Node{
						core.Text{Content: "Ada Lovelace", Style: ui.TypeTitle},
						core.Text{Content: "Owner since 2024", Style: t.caption()},
						nsgoui.Button{Label: "Message owner", Text: "Message", Size: ui.SizeSmall, OnPress: func() { s.messaged.Set(true) }},
					}}},
				}},
				drawer.Root{
					Label:        "Environment",
					Open:         s.envOpen.Get,
					OnOpenChange: func(open bool, _ *primitive.Details) { s.envOpen.Set(open) },
					Children: []core.Node{
						drawer.Trigger{View: core.View{TestID: "environment", Style: t.control(), Children: text("Environment… (drawer)")}},
						drawer.Backdrop{View: core.View{Style: t.backdrop()}},
						drawer.Content{Side: drawer.SideEnd, View: core.View{TestID: "environment-panel", Style: t.panel().Merge(core.Style{Width: core.Pt(300), CornerRadius: 0}), Children: []core.Node{
							drawer.Title{View: core.View{Style: ui.TypeTitle, Children: text("Environment")}},
							drawer.Description{View: core.View{Style: t.caption(), Children: text("Swipe toward the edge or press Done to close.")}},
							core.View{
								Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter},
								Children: []core.Node{
									core.Text{Content: "Preview deployments", Style: ui.TypeBody},
									nsgoui.Switch{TestID: "previews", Label: "Preview deployments", Checked: s.previews.Get, OnChange: s.previews.Set},
								},
							},
							drawer.Close{View: core.View{TestID: "environment-done", Style: t.control(), Children: text("Done")}},
						}}},
					},
				},
				nsgoui.Button{TestID: "deploy", Label: "Deploy", Text: "Deploy (toast)", Size: ui.SizeSmall, OnPress: func() {
					s.undone.Set(false)
					s.toasts.Add(toast.Message{
						Title:       "Deployed",
						Description: "Production is live.",
						Action:      &toast.MessageAction{Label: "Undo", OnPress: func() { s.undone.Set(true) }},
					})
				}},
			),
			core.Text{
				TestID: "deploy-state",
				ContentFunc: func() string {
					if s.undone.Get() {
						return "Deploy undone"
					}
					return "Deploy kept"
				},
				Style: t.caption(),
			},
		},
	}
}

// commandItem is one command of the palette.
type commandItem struct{ id, label string }

var commandGroups = []struct {
	label string
	items []commandItem
}{
	{"Project", []commandItem{{"cmd-duplicate", "Duplicate project"}, {"cmd-archive", "Archive project"}, {"cmd-transfer", "Transfer project"}}},
	{"View", []commandItem{{"cmd-environment", "Open environment"}, {"cmd-theme", "Toggle theme"}}},
}

// highlight shows label with the parts query matches in bold, as the palette
// filters its commands.
func highlight(t theme, label string, query func() string) core.Node {
	return core.Text{SpansFunc: func() []core.Span {
		var spans []core.Span
		for _, seg := range textmatch.MatchSegments(label, textmatch.MatchRanges(query(), label, textmatch.Contains)) {
			span := core.Span{Content: seg.Text}
			if seg.Match {
				span.Style = core.Style{FontWeight: core.FontWeightBold, Color: t.Accent()}
			}
			spans = append(spans, span)
		}
		return spans
	}}
}

// commandSection shows the Mod+K command palette and the reorderable file
// tree.
func commandSection(t theme, s *state) core.Node {
	var groups []core.Node
	for _, g := range commandGroups {
		children := []core.Node{core.Text{Content: g.label, Style: t.caption().Merge(core.Style{Padding: core.Symmetric(4, 10)})}}
		for _, it := range g.items {
			v := core.View{TestID: it.id, Label: it.label, Style: t.row(), Children: []core.Node{highlight(t, it.label, s.commandQuery.Get)}}
			if it.id == "cmd-transfer" {
				v.Disabled = always
			}
			children = append(children, command.Item{
				OnSelect: func(value string, _ *primitive.Details) {
					s.lastCommand.Set(value)
					if it.id == "cmd-environment" {
						s.envOpen.Set(true)
					}
				},
				View: v,
			})
		}
		groups = append(groups, command.Group{View: core.View{Label: g.label, Children: children}})
	}
	palette := command.Root{
		Query:         s.commandQuery.Get,
		OnQueryChange: func(q string, _ *primitive.Details) { s.commandQuery.Set(q) },
		View: core.View{Label: "Commands", Style: core.Style{Gap: 8}, Children: []core.Node{
			command.Input{View: core.Input{TestID: "command-input", Placeholder: "Type a command", Style: core.Style{Padding: core.Symmetric(6, 8)}}},
			command.List{View: core.View{TestID: "command-list", Style: core.Style{Gap: 2}, Children: append([]core.Node{
				command.Empty{View: core.View{Style: t.row().Merge(t.caption()), Children: text("No command matches")}},
			}, groups...)}},
		}}}

	var item func(key string) core.Node
	item = func(key string) core.Node {
		children := []core.Node{core.View{Style: t.row().Merge(core.Style{Gap: 6}), Children: []core.Node{
			tree.Toggle{View: core.View{Style: core.Style{Width: core.Pt(14)}, Children: text("▸")}},
			core.Text{Content: key, Style: ui.TypeBody},
		}}}
		if kids := s.files.kids.Get()[key]; len(kids) > 0 {
			var nodes []core.Node
			for _, k := range kids {
				nodes = append(nodes, item(k))
			}
			children = append(children, tree.Group{View: core.View{Style: core.Style{Padding: core.Edges{Left: 16}}, Children: nodes}})
		}
		return tree.Item[string]{Value: key, View: core.View{TestID: "file-" + key, Label: key, Children: children}}
	}
	return agent.Section{
		Label: "Command and Tree",
		Style: t.card(),
		Children: []core.Node{
			title("Command and Tree"),
			hstack(16,
				command.Dialog{Label: "Command palette", Children: []core.Node{
					dialog.Trigger{View: core.View{TestID: "command-open", Style: t.control(), Children: text("Commands ⌘K (command)")}},
					dialog.Backdrop{View: core.View{Style: t.backdrop()}},
					dialog.Content{View: core.View{TestID: "command-dialog", Style: t.panel().Merge(core.Style{Width: core.Pt(360)}), Children: []core.Node{palette}}},
				}},
				core.Text{
					TestID: "last-command",
					ContentFunc: func() string {
						if c := s.lastCommand.Get(); c != "" {
							return "Last command: " + c
						}
						return "No command yet"
					},
					Style: t.caption(),
				},
			),
			labelled(t, "Files (tree) — drag or Space, arrows, Enter to move", tree.Root[string]{
				OnMove: s.files.move,
				View: core.View{TestID: "files", Label: "Files", Style: t.list().Merge(core.Style{Width: core.Pt(280)}), Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						var nodes []core.Node
						for _, k := range s.files.kids.Get()[""] {
							nodes = append(nodes, item(k))
						}
						return core.Group(nodes)
					}),
				}},
			}),
			core.Text{
				TestID:      "readme-place",
				ContentFunc: func() string { return "README.md is in " + cmp.Or(s.files.parent("README.md"), "the top level") },
				Style:       t.caption(),
			},
		},
	}
}
