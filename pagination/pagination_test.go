package pagination_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/pagination"
	"github.com/oneo-me/nsgo-ui/primitive"
)

func button(id, text string) core.View {
	return core.View{TestID: id, Children: []core.Node{core.Text{Content: text}}}
}

func pager(p pagination.Root) pagination.Root {
	p.View.Style = core.Style{Direction: core.Row}
	p.View.Children = []core.Node{
		pagination.First{View: button("first", "«")},
		pagination.Previous{View: button("prev", "‹")},
		pagination.Pages{Item: func(cx *core.Scope, item behavior.PageItem) core.Node {
			if item.Ellipsis {
				id := "gap-end"
				if item.Start {
					id = "gap-start"
				}
				return pagination.Ellipsis{View: button(id, "…")}
			}
			return pagination.Page{Page: item.Page, View: button(fmt.Sprintf("p%d", item.Page), fmt.Sprint(item.Page))}
		}},
		pagination.Next{View: button("next", "›")},
		pagination.Last{View: button("last", "»")},
	}
	return p
}

// entries lists the TestIDs of the rendered page entries in order.
func entries(app *nsgotest.App) []string {
	var out []string
	for _, c := range app.Find("id:pager").Children {
		id := c.Props.TestID
		if id != "first" && id != "prev" && id != "next" && id != "last" {
			out = append(out, id)
		}
	}
	return out
}

func TestPaginationPagesButtonsAndAgent(t *testing.T) {
	var (
		bridge  *agent.Bridge
		changes []agent.Change
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		bridge.Observe(func(c agent.Change) { changes = append(changes, c) })
		return pager(pagination.Root{
			Count: func() int { return 10 },
			View:  core.View{TestID: "pager"},
		})
	}, contract.Desktop)

	if v := app.Find("id:pager"); v.Props.Role != core.RoleNavigation || v.Props.Label != "Pagination" {
		t.Fatalf("root props: role %v label %q", v.Props.Role, v.Props.Label)
	}
	if got, want := entries(app), []string{"p1", "p2", "p3", "p4", "p5", "gap-end", "p10"}; !slices.Equal(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	if app.Enabled("id:first") || app.Enabled("id:prev") || !app.Enabled("id:next") || !app.Enabled("id:last") {
		t.Fatal("First and Previous must be disabled on the first page")
	}
	if v := app.Find("id:p1"); !v.Props.Selected || v.Props.Label != "Page 1" || v.Props.Role != core.RoleButton {
		t.Fatalf("current page props = %+v", v.Props)
	}
	if v := app.Find("id:prev"); v.Props.Label != "Previous page" {
		t.Fatalf("previous label = %q", v.Props.Label)
	}
	if v := app.Find("id:gap-end"); !v.Props.ElementsHidden || !v.Props.NoFocus {
		t.Fatalf("ellipsis must be hidden and unfocusable: %+v", v.Props)
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Pagination"},
		Components: []contract.ComponentCheck{{
			Ref: "Pagination", Kind: "pagination", Actions: []string{"setPage", "next", "previous"},
			State: map[string]any{"page": 1, "count": 10},
		}},
	})

	app.Press("id:next")
	if !app.Find("id:p2").Props.Selected {
		t.Fatal("Next should move to page 2")
	}
	app.Press("id:p5")
	if got, want := entries(app), []string{"p1", "gap-start", "p4", "p5", "p6", "gap-end", "p10"}; !slices.Equal(got, want) {
		t.Fatalf("entries on page 5 = %v, want %v", got, want)
	}
	app.Focus("id:p5")
	app.Key("tab")
	contract.CheckFocus(t, app, "id:p6")
	app.Press("id:last")
	if !app.Find("id:p10").Props.Selected || app.Enabled("id:next") || app.Enabled("id:last") || !app.Enabled("id:prev") {
		t.Fatal("Next and Last must be disabled on the last page")
	}

	app.Post(func() {
		changes = nil
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Pagination", Action: "setPage", Args: []any{7}}})
		if !res.OK || len(changes) != 1 || changes[0].Before != 10 || changes[0].After != 7 || changes[0].Source != "agent" {
			t.Fatalf("setPage: %+v %+v", res, changes)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Pagination", Action: "setPage", Args: []any{"3"}}}); !res.OK {
			t.Fatalf("setPage with numeric text: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Pagination", Action: "next"}, {Ref: "Pagination", Action: "previous"}, {Ref: "Pagination", Action: "previous"}}); !res.OK {
			t.Fatalf("next/previous: %+v", res)
		}
		for _, arg := range []any{0, 11, 2.5, "two"} {
			if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Pagination", Action: "setPage", Args: []any{arg}}}); res.OK {
				t.Fatalf("setPage %v should fail", arg)
			}
		}
	})
	app.Settle()
	if !app.Find("id:p2").Props.Selected {
		t.Fatal("agent page change not rendered")
	}
	opts := contract.PatternOptions{
		Selector: "id:pager",
		Items:    []string{"id:p1", "id:p2", "id:p3"},
		Next:     "id:next",
		Previous: "id:prev",
	}
	contract.CheckPattern(t, app, contract.PatternPagination, opts)
	opts.LayoutOnly = true
	contract.CheckRTL(t, app, opts)
}

func TestPaginationBoundsControlledAndDisabled(t *testing.T) {
	var (
		bridge   *agent.Bridge
		page     *core.Signal[int]
		count    *core.Signal[int]
		disabled *core.Signal[bool]
		veto     bool
		seen     []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		page = core.NewSignal(cx, 3)
		count = core.NewSignal(cx, 3)
		disabled = core.NewSignal(cx, false)
		return pager(pagination.Root{
			Page: page.Get,
			OnPageChange: func(next int, d *primitive.Details) {
				seen = append(seen, fmt.Sprintf("%d:%s", next, d.Reason))
				if veto {
					d.Cancel()
					return
				}
				page.Set(next)
			},
			Count:      count.Get,
			Siblings:   -1,
			Boundaries: -1,
			View:       core.View{TestID: "pager", Label: "Results", Disabled: disabled.Get},
		})
	}, contract.Desktop)

	if got, want := entries(app), []string{"p1", "p2", "p3"}; !slices.Equal(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Results", Action: "next"}}); res.OK {
			t.Fatal("next on the last page should fail")
		}
	})
	veto = true
	app.Press("id:prev")
	if page.GetUntracked() != 3 {
		t.Fatal("canceled change applied")
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Results", Action: "previous"}}); res.OK {
			t.Fatal("canceled agent change reported OK")
		}
		veto = false
	})
	app.Post(func() { count.Set(20) })
	app.Settle()
	if got, want := entries(app), []string{"gap-start", "p3", "gap-end"}; !slices.Equal(got, want) {
		t.Fatalf("entries without siblings or boundaries = %v, want %v", got, want)
	}
	app.Post(func() { count.Set(2) })
	app.Settle()
	if !app.Find("id:p2").Props.Selected || app.Enabled("id:next") {
		t.Fatal("a page past the count should show as the last page")
	}
	app.Post(func() { disabled.Set(true) })
	app.Settle()
	if app.Enabled("id:p1") || app.Enabled("id:prev") || app.Enabled("id:first") {
		t.Fatal("disabled root must disable every button")
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Results", Action: "setPage", Args: []any{1}}}); res.OK {
			t.Fatal("disabled pagination changed by agent")
		}
	})
	if want := []string{"2:itemPress", "2:imperative"}; !slices.Equal(seen, want) {
		t.Fatalf("changes = %v, want %v", seen, want)
	}
}
