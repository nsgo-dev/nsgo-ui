package pagination_test

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/pagination"
)

func TestPaginationSlotsAndStates(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		b := func(id, text string) core.View { return probe.Bind(button(id, text)) }
		return pagination.Root{Count: func() int { return 20 }, View: probe.Bind(core.View{TestID: "root", Style: core.Style{Direction: core.Row}, Children: []core.Node{
			pagination.First{View: b("first", "«")},
			pagination.Previous{View: b("prev", "‹")},
			pagination.Pages{Item: func(cx *core.Scope, item behavior.PageItem) core.Node {
				if item.Ellipsis {
					return pagination.Ellipsis{View: b("gap", "…")}
				}
				return pagination.Page{Page: item.Page, View: b(fmt.Sprintf("p%d", item.Page), fmt.Sprint(item.Page))}
			}},
			pagination.Next{View: b("next", "›")},
			pagination.Last{View: b("last", "»")},
		}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:root", []string{"slot=pagination"})
	probe.CheckData(t, app, "id:first", []string{"slot=pagination-first", "disabled"})
	probe.CheckData(t, app, "id:prev", []string{"slot=pagination-previous", "disabled"})
	probe.CheckData(t, app, "id:next", []string{"slot=pagination-next"}, "disabled")
	probe.CheckData(t, app, "id:last", []string{"slot=pagination-last"}, "disabled")
	probe.CheckData(t, app, "id:p1", []string{"slot=pagination-page", "current"})
	probe.CheckData(t, app, "id:p2", []string{"slot=pagination-page"}, "current")
	probe.CheckData(t, app, "id:gap", []string{"slot=pagination-ellipsis"})
	if v := app.Find("id:root"); v.Props.Role != core.RoleNavigation {
		t.Fatalf("the root, a base.Pagination, has role %v", v.Props.Role)
	}
	if v := app.Find("id:next"); v.Props.Role != core.RoleButton || v.Props.Label != "Next page" {
		t.Fatalf("Next, a base.Button, has role %v and label %q", v.Props.Role, v.Props.Label)
	}

	app.Press("id:p2")
	probe.CheckData(t, app, "id:p2", []string{"current"})
	probe.CheckData(t, app, "id:prev", nil, "disabled")
}
