package pagination_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/pagination"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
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
			Ref: "Pagination", Kind: "pagination", Actions: []string{"setPage", "next", "previous", "first", "last"},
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

func TestPaginationTotalPageSizeAndBoundaries(t *testing.T) {
	var total *core.Signal[int]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		total = core.NewSignal(cx, 115)
		return pager(pagination.Root{
			Total:       total.Get,
			PageSize:    10,
			Boundaries:  2,
			DefaultPage: 6,
			View:        core.View{TestID: "pager", Label: "Catalog"},
		})
	}, contract.Desktop)

	// 115 items / 10 per page = 12 pages. With boundaries=2, siblings=1, page=6:
	// 1, 2, ..., 5, 6, 7, ..., 11, 12
	if got, want := entries(app), []string{"p1", "p2", "gap-start", "p5", "p6", "p7", "gap-end", "p11", "p12"}; !slices.Equal(got, want) {
		t.Fatalf("entries(total=115, pageSize=10, boundaries=2) = %v, want %v", got, want)
	}
	app.Post(func() { total.Set(25) })
	app.Settle()
	// 25 items / 10 per page = 3 pages; page 6 clamps to 3.
	if got, want := entries(app), []string{"p1", "p2", "p3"}; !slices.Equal(got, want) {
		t.Fatalf("entries(total=25) = %v, want %v", got, want)
	}
	if !app.Find("id:p3").Props.Selected {
		t.Fatal("page past new Total-derived count should clamp to page 3")
	}
}

func TestPaginationKeepFocusWhenRangeMoves(t *testing.T) {
	// Rebuild page buttons via core.Dynamic on every page change to prove
	// behavior.KeepFocus restores focus onto the pressed page after the range moves.
	var page *core.Signal[int]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page = core.NewSignal(cx, 1)
		return pagination.Root{
			Page:         page.Get,
			OnPageChange: func(next int, _ *primitive.Details) { page.Set(next) },
			Count:        func() int { return 12 },
			View: core.View{
				TestID: "pager",
				Style:  core.Style{Direction: core.Row},
				Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						items := behavior.PageRange(page.Get(), 12, 1, 1)
						var nodes []core.Node
						for _, item := range items {
							if item.Ellipsis {
								id := "gap-end"
								if item.Start {
									id = "gap-start"
								}
								nodes = append(nodes, pagination.Ellipsis{View: button(id, "…")})
								continue
							}
							nodes = append(nodes, pagination.Page{
								Page: item.Page,
								View: button(fmt.Sprintf("p%d", item.Page), fmt.Sprint(item.Page)),
							})
						}
						return core.Group(nodes)
					}),
				},
			},
		}
	}, contract.Desktop)

	app.Focus("id:p5")
	contract.CheckFocus(t, app, "id:p5")
	app.Key("enter")
	app.Settle()
	if !app.Find("id:p5").Props.Selected {
		t.Fatal("Enter on page 5 should select page 5")
	}
	if got, want := entries(app), []string{"p1", "gap-start", "p4", "p5", "p6", "gap-end", "p12"}; !slices.Equal(got, want) {
		t.Fatalf("entries after moving to page 5 = %v, want %v", got, want)
	}
	contract.CheckFocus(t, app, "id:p5")
}

func TestPaginationOnNavigateAndController(t *testing.T) {
	ctrl := pagination.NewController()
	if ctrl.Mounted() || ctrl.Page() != 0 || ctrl.Count() != 0 {
		t.Fatalf("unmounted controller: mounted=%v page=%d count=%d", ctrl.Mounted(), ctrl.Page(), ctrl.Count())
	}
	if err := ctrl.First(); err != primitive.ErrNotMounted {
		t.Fatalf("unmounted First() = %v, want ErrNotMounted", err)
	}
	if err := ctrl.Last(); err != primitive.ErrNotMounted {
		t.Fatalf("unmounted Last() = %v, want ErrNotMounted", err)
	}

	var (
		bridge *agent.Bridge
		veto   bool
		navs   []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return pager(pagination.Root{
			Total:       func() int { return 42 },
			PageSize:    10,
			DefaultPage: 2,
			Controller:  ctrl,
			OnPageChange: func(_ int, d *primitive.Details) {
				if veto {
					d.Cancel()
				}
			},
			OnNavigate: func(p int, d *primitive.Details) {
				navs = append(navs, fmt.Sprintf("%d:%s:%s", p, d.Reason, d.Source))
			},
			View: core.View{TestID: "pager", Label: "Posts"},
		})
	}, contract.Desktop)

	if !ctrl.Mounted() || ctrl.Page() != 2 || ctrl.Count() != 5 {
		t.Fatalf("mounted controller: mounted=%v page=%d count=%d", ctrl.Mounted(), ctrl.Page(), ctrl.Count())
	}
	for _, id := range []string{"id:first", "id:prev", "id:p1", "id:p2", "id:next", "id:last"} {
		if role := app.Find(id).Props.Role; role != core.RoleLink {
			t.Fatalf("%s role = %v, want RoleLink when OnNavigate is set", id, role)
		}
	}

	// Pressing current page does not navigate.
	app.Press("id:p2")
	if len(navs) != 0 {
		t.Fatalf("pressing current page navigated: %v", navs)
	}

	// Pointer/touch press navigates.
	app.Press("id:p3")
	if ctrl.Page() != 3 {
		t.Fatalf("page = %d, want 3", ctrl.Page())
	}

	// Keyboard activation navigates with keyboard source.
	app.Focus("id:p4")
	app.Key("enter")
	if ctrl.Page() != 4 {
		t.Fatalf("page = %d, want 4", ctrl.Page())
	}

	// Controller First / Last / Next / Previous.
	app.Post(func() {
		if err := ctrl.Last(); err != nil {
			t.Fatalf("Last() = %v", err)
		}
		if ctrl.Page() != 5 {
			t.Fatalf("after Last(), page = %d, want 5", ctrl.Page())
		}
		if err := ctrl.First(); err != nil {
			t.Fatalf("First() = %v", err)
		}
		if ctrl.Page() != 1 {
			t.Fatalf("after First(), page = %d, want 1", ctrl.Page())
		}
		if err := ctrl.Next(); err != nil {
			t.Fatalf("Next() = %v", err)
		}
		if err := ctrl.Previous(); err != nil {
			t.Fatalf("Previous() = %v", err)
		}
	})
	app.Settle()

	// Vetoed controller call does not fire OnNavigate.
	veto = true
	app.Post(func() {
		if err := ctrl.Last(); err != primitive.ErrCanceled {
			t.Fatalf("vetoed Last() = %v, want ErrCanceled", err)
		}
		veto = false
	})
	app.Settle()

	// Agent first/last actions.
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Posts", Action: "last"}, {Ref: "Posts", Action: "first"}}); !res.OK {
			t.Fatalf("agent last/first: %+v", res)
		}
	})
	app.Settle()

	wantNavs := []string{
		"3:itemPress:touch",
		"4:itemPress:keyboard",
		"5:imperative:programmatic",
		"1:imperative:programmatic",
		"2:imperative:programmatic",
		"1:imperative:programmatic",
		"5:imperative:agent",
		"1:imperative:agent",
	}
	if !slices.Equal(navs, wantNavs) {
		t.Fatalf("navs = %v, want %v", navs, wantNavs)
	}
}
