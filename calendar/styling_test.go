package calendar_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/calendar"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/value/date"
)

func TestSlotsAndStates(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		b := func(testID string) core.View {
			return probe.Bind(core.View{TestID: testID, Children: []core.Node{core.Text{Content: testID}}})
		}
		return calendar.Root{Locale: "en-US", Today: func() date.ISODate { return d("2026-11-25") }, Min: d("2026-11-02"),
			ReadOnly: func() bool { return true }, ShowOutsideDays: true, DefaultValue: []date.ISODate{d("2026-11-10")},
			View: probe.Bind(core.View{TestID: "cal", Children: []core.Node{
				calendar.Previous{View: b("prev")},
				calendar.Heading{View: probe.Bind(core.View{TestID: "heading"})},
				calendar.Next{View: b("next")},
				calendar.MonthSelect{View: b("month")},
				calendar.YearSelect{View: b("year")},
				calendar.Grid{View: probe.Bind(core.View{TestID: "grid", Children: []core.Node{
					calendar.Weekdays{View: probe.Bind(core.View{TestID: "weekdays"}), Weekday: func(cx *core.Scope, day time.Weekday) core.Node {
						return calendar.Weekday{Day: day, View: probe.Bind(core.View{TestID: fmt.Sprint("wd", int(day))})}
					}},
					calendar.Weeks{View: probe.Bind(core.View{TestID: "weeks"}),
						Week: func(cx *core.Scope, days [7]date.ISODate) core.View {
							return probe.Bind(core.View{TestID: "week-" + days[0].String(), Style: core.Style{Direction: core.Row}})
						},
						Day: func(cx *core.Scope, day date.ISODate) core.Node {
							return calendar.Day{Date: day, View: b(day.String())}
						}},
				}})},
			}})}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:cal", []string{"slot=calendar", "readonly"}, "disabled")
	probe.CheckData(t, app, "id:prev", []string{"slot=calendar-previous", "disabled"})
	probe.CheckData(t, app, "id:next", []string{"slot=calendar-next"}, "disabled")
	probe.CheckData(t, app, "id:heading", []string{"slot=calendar-heading"})
	probe.CheckData(t, app, "id:month", []string{"slot=calendar-month-select"})
	probe.CheckData(t, app, "id:year", []string{"slot=calendar-year-select"})
	probe.CheckData(t, app, "id:grid", []string{"slot=calendar-grid"})
	probe.CheckData(t, app, "id:weekdays", []string{"slot=calendar-weekdays"})
	probe.CheckData(t, app, "id:wd0", []string{"slot=calendar-weekday"})
	probe.CheckData(t, app, "id:weeks", []string{"slot=calendar-weeks"})
	probe.CheckData(t, app, "id:week-2026-11-01", []string{"slot=calendar-week"})
	probe.CheckData(t, app, "id:2026-11-10", []string{"slot=calendar-day", "selected"}, "today", "disabled", "outside")
	probe.CheckData(t, app, "id:2026-11-25", []string{"today"}, "selected")
	probe.CheckData(t, app, "id:2026-11-01", []string{"disabled"})
	probe.CheckData(t, app, "id:2026-12-01", []string{"outside"}, "disabled")
	if v := app.Find("id:grid"); v.Props.Role != core.RoleGrid || v.Props.Label != "November 2026" {
		t.Fatalf("the grid has role %v and label %q", v.Props.Role, v.Props.Label)
	}
	if v := app.Find("id:prev"); v.Props.Role != core.RoleButton || v.Props.Label != "Previous month" {
		t.Fatalf("Previous, a base.Button, has role %v and label %q", v.Props.Role, v.Props.Label)
	}
	if v := app.Find("id:month"); v.Props.Role != core.RoleCombobox || v.Props.Label != "Month" {
		t.Fatalf("MonthSelect, a base.Select, has role %v and label %q", v.Props.Role, v.Props.Label)
	}
	if v := app.Find("id:wd0"); v.Props.Role != core.RoleColumnHeader || v.Props.Label != "Sunday" {
		t.Fatalf("a weekday has role %v and label %q", v.Props.Role, v.Props.Label)
	}
}

func TestDateGridPattern(t *testing.T) {
	var items, week []string
	for i := 1; i <= 14; i++ {
		items = append(items, id(fmt.Sprintf("2026-11-%02d", i)))
	}
	app := start(t, calendar.Root{})
	contract.CheckPattern(t, app, contract.PatternDateGrid, contract.PatternOptions{
		Selector: id("grid"), Items: items, Next: id("next"), Previous: id("prev"),
	})

	week = items[7:]
	app = start(t, calendar.Root{DefaultValue: []date.ISODate{d("2026-11-09")}})
	contract.CheckRTL(t, app, contract.PatternOptions{Items: week})
}
