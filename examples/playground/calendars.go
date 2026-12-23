package main

import (
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/calendar"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
)

// calendarsSection shows calendar: a date picked with month and year
// selects, and a stay of two to fourteen nights picked as a range over two
// months from today, Sundays unavailable.
func calendarsSection(t theme) core.Node {
	return agent.Section{
		Label: "Calendars",
		Style: t.card(),
		Children: []core.Node{
			title("Calendars"),
			core.Func(calendars),
		},
	}
}

// dayClass styles a calendar day by its data states.
const dayClass = "rounded-md data-outside:opacity-40 data-today:font-bold data-unavailable:line-through data-unavailable:opacity-40 " +
	"data-preview:bg-blue-500/15 data-range-middle:bg-blue-500/20 data-selected:bg-blue-500 data-selected:text-white " +
	"data-range-middle:text-inherit data-disabled:opacity-30"

func calendarParts(t theme, prefix string, months int, selects bool) []core.Node {
	button := func(id, label string) core.View {
		s := t.control()
		s.Padding = core.Symmetric(4, 10)
		return core.View{TestID: prefix + "-" + id, Style: s, Children: text(label)}
	}
	header := []core.Node{calendar.Previous{View: button("prev", "‹")}}
	if selects {
		header = append(header,
			calendar.MonthSelect{View: core.View{TestID: prefix + "-month"}},
			calendar.YearSelect{View: core.View{TestID: prefix + "-year"}})
	} else {
		header = append(header, calendar.Heading{View: core.View{TestID: prefix + "-heading", Style: core.Style{FlexGrow: 1}}})
	}
	header = append(header, calendar.Next{View: button("next", "›")})
	grids := make([]core.Node, months)
	for i := range grids {
		var head core.Node = core.Group{}
		if selects && i > 0 || !selects && months > 1 {
			head = calendar.Heading{Offset: i, View: core.View{Style: t.caption()}}
		}
		grids[i] = core.View{Style: core.Style{Gap: 6}, Children: []core.Node{head, calendar.Grid{
			Offset: i,
			// Each grid is told apart by its month's offset.
			View: core.View{TestID: prefix + "-grid-" + strconv.Itoa(i)},
			Weekday: func(cx *core.Scope, day time.Weekday) core.Node {
				return calendar.Weekday{View: core.View{Style: core.Style{Width: core.Pt(32)}.Merge(t.caption())}}
			},
			Day: func(cx *core.Scope) core.Node {
				return calendar.Day{View: core.View{
					Class: dayClass,
					Style: core.Style{Width: core.Pt(32), Height: core.Pt(32), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
						Active: &core.Style{Background: t.Pressed()}, FocusVisible: t.focusRing()},
				}}
			},
		}}}
	}
	if months > 1 && !selects {
		header = []core.Node{header[0], core.View{Style: core.Style{FlexGrow: 1}}, header[len(header)-1]}
	}
	return []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: header},
		core.View{Style: core.Style{Direction: core.Row, Gap: 16, Wrap: core.Wrap}, Children: grids},
	}
}

func calendars(cx *core.Scope) core.Node {
	t := newTheme(cx)
	due := core.NewSignalFunc[[]date.ISODate](cx, nil, slices.Equal)
	today := date.FromTime(cx.WallTime())
	return core.View{
		Style: core.Style{Direction: core.Row, Gap: 24, Wrap: core.Wrap},
		Children: []core.Node{
			labelled(t, "Due date (single, month and year selects)", calendar.Root{
				Value:         due.Get,
				OnValueChange: func(v []date.ISODate, _ *primitive.Details) { due.Set(v) },
				Deselectable:  true,
				View:          core.View{Label: "Due date", TestID: "due", Style: core.Style{Gap: 8}, Children: calendarParts(t, "due", 1, true)},
			}),
			labelled(t, "Stay (range over two months)", calendar.Root{
				Mode: calendar.Range, Months: 2, Min: today, MinDays: 3, MaxDays: 15,
				Unavailable: []calendar.Matcher{calendar.DaysOfWeek(time.Sunday)},
				FixedWeeks:  true,
				View:        core.View{Label: "Stay", TestID: "stay", Style: core.Style{Gap: 8}, Children: calendarParts(t, "stay", 2, false)},
			}),
		},
	}
}
