package main

import (
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/calendar"
	"github.com/nsgo-dev/nsgo-ui/pkg/dateinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/datepicker"
	"github.com/nsgo-dev/nsgo-ui/pkg/timeinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
)

// dateTimesSection shows dateinput, timeinput and datepicker: a birthday
// and a meeting typed a segment at a time, a 12-hour alarm, a check-in date
// typed or picked with presets, and a stay picked as a range in a popup
// that does not close while it has a start alone, a sheet on phones.
func dateTimesSection(t theme) core.Node {
	return agent.Section{
		Label: "Dates and times",
		Style: t.card(),
		Children: []core.Node{
			title("Dates and times"),
			core.Func(dateTimes),
		},
	}
}

// segmentClass styles a segment by its data states.
const segmentClass = "rounded px-0.5 data-placeholder:opacity-50 data-focused:bg-blue-500 data-focused:text-white " +
	"[&[data-type=literal]]:px-0 data-invalid:text-red-500"

// segments is a field's box of segments.
func segments(t theme, testID string, segment func(cx *core.Scope) core.Node) core.Node {
	return dateinput.Segments{View: core.View{TestID: testID, Style: segmentsStyle(t), Class: "data-invalid:border-red-500"}, Segment: segment}
}

func dateSegment(cx *core.Scope) core.Node {
	return dateinput.Segment{View: core.View{Class: segmentClass}}
}

func timeSegment(cx *core.Scope) core.Node {
	return timeinput.Segment{View: core.View{Class: segmentClass}}
}

func pickerParts(t theme, prefix string, rng bool, presets []core.Node) []core.Node {
	inputStyle := t.control()
	inputStyle.Width = core.Pt(120)
	button := func(id, label string) core.View {
		s := t.control()
		s.Padding = core.Symmetric(4, 10)
		return core.View{TestID: prefix + "-" + id, Style: s, Children: text(label)}
	}
	row := []core.Node{datepicker.Input{View: core.Input{TestID: prefix + "-input", Style: inputStyle}}}
	if rng {
		row = append(row, core.Text{Content: "–"}, datepicker.Input{Index: 1, View: core.Input{TestID: prefix + "-end", Style: inputStyle}})
	}
	trigger := button("trigger", "▾")
	trigger.Label = "Choose dates"
	clear := button("clear", "×")
	row = append(row, datepicker.Trigger{View: trigger}, datepicker.Clear{View: clear})
	panel := t.panel()
	panel.Gap = 8
	parts := calendarParts(t, prefix+"-cal", 1, false)
	return []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: row},
		datepicker.Hint{View: core.View{Style: t.caption()}},
		datepicker.Content{View: core.View{TestID: prefix + "-content", Style: panel, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Gap: 6, Wrap: core.Wrap}, Children: presets},
			calendar.Root{View: core.View{Style: core.Style{Gap: 8}, Children: parts}},
		}}},
	}
}

func dateTimes(cx *core.Scope) core.Node {
	t := newTheme(cx)
	today := date.FromTime(cx.WallTime())
	preset := func(prefix, label string, v ...date.ISODate) core.Node {
		s := t.control()
		s.Padding = core.Symmetric(4, 10)
		return datepicker.Preset{Value: v, View: core.View{TestID: prefix + "-" + label, Class: "data-selected:font-bold", Style: s, Children: text(label)}}
	}
	return core.View{
		Style: core.Style{Direction: core.Row, Gap: 24, Wrap: core.Wrap},
		Children: []core.Node{
			labelled(t, "Birthday (date)", dateinput.Root{
				Max:  dateinput.Value{Date: today},
				View: core.View{Label: "Birthday", TestID: "birthday", Children: []core.Node{segments(t, "birthday-segments", dateSegment)}},
			}),
			labelled(t, "Meeting (date and time, no Sundays)", dateinput.Root{
				Granularity: dateinput.Minute,
				Unavailable: func(d date.ISODate) bool { return date.Weekday(d) == time.Sunday },
				View:        core.View{Label: "Meeting", TestID: "meeting", Children: []core.Node{segments(t, "meeting-segments", dateSegment)}},
			}),
			labelled(t, "Alarm (12-hour, seconds)", timeinput.Root{
				Granularity: timeinput.Second, HourCycle: date.H12,
				DefaultValue: timeinput.Of(date.TimeOfDay{Hour: 7, Minute: 30}),
				View: core.View{Label: "Alarm", TestID: "alarm", Children: []core.Node{
					timeinput.Segments{View: core.View{TestID: "alarm-segments", Style: segmentsStyle(t), Class: "data-invalid:border-red-500"}, Segment: timeSegment},
				}},
			}),
			labelled(t, "Check-in (typed or picked)", datepicker.Root{
				Min: today, Presentation: behavior.PresentAuto,
				View: core.View{Label: "Check-in", TestID: "checkin", Style: core.Style{Gap: 4}, Children: pickerParts(t, "checkin", false, []core.Node{
					preset("checkin", "Today", today),
					preset("checkin", "Tomorrow", date.AddDays(today, 1)),
				})},
			}),
			labelled(t, "Stay (range, open until it ends)", datepicker.Root{
				Mode: datepicker.Range, Min: today, NoDismissWhileIncomplete: true, Presentation: behavior.PresentAuto,
				View: core.View{Label: "Stay", TestID: "staypicker", Style: core.Style{Gap: 4}, Children: pickerParts(t, "staypicker", true, []core.Node{
					preset("staypicker", "This week", today, date.EndOfWeek(today, date.FirstDayOfWeek(i18n.Language(cx)))),
					preset("staypicker", "Next 7 days", today, date.AddDays(today, 6)),
				})},
			}),
		},
	}
}

func segmentsStyle(t theme) core.Style {
	s := t.control()
	s.Direction = core.Row
	s.AlignItems = core.AlignCenter
	s.Padding = core.Symmetric(6, 8)
	return s
}
