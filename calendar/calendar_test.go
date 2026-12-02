package calendar_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/calendar"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/form"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

func d(s string) date.ISODate { return date.MustParseISO(s) }

func id(s string) string { return "id:" + s }

// grid is a Grid at offset whose days are identified by their ISO dates,
// "<offset>/<date>" past the first.
func grid(offset int, testID string, probe *contract.DataProbe) calendar.Grid {
	return calendar.Grid{Offset: offset, View: core.View{TestID: testID, Children: []core.Node{
		calendar.Weekdays{View: core.View{TestID: testID + "-weekdays"}},
		calendar.Weeks{Day: func(cx *core.Scope, day date.ISODate) core.Node {
			name := day.String()
			if offset > 0 {
				name = testID + "/" + name
			}
			v := core.View{TestID: name, Style: core.Style{Width: core.Pt(30), Height: core.Pt(30)}}
			if probe != nil {
				v = probe.Bind(v)
			}
			return calendar.Day{Date: day, View: v}
		}},
	}}}
}

// cal fills c with en-US, today 2026-11-25 (a Wednesday) and the parts.
func cal(c calendar.Root) calendar.Root { return probed(c, nil) }

// probed is cal with probe bound to every day.
func probed(c calendar.Root, probe *contract.DataProbe) calendar.Root {
	if c.Locale == "" {
		c.Locale = "en-US"
	}
	if c.Today == nil {
		c.Today = func() date.ISODate { return d("2026-11-25") }
	}
	c.View.TestID = "cal"
	kids := []core.Node{
		calendar.Previous{View: core.View{TestID: "prev", Children: []core.Node{core.Text{Content: "‹"}}}},
		calendar.Heading{View: core.View{TestID: "heading"}},
		calendar.Next{View: core.View{TestID: "next", Children: []core.Node{core.Text{Content: "›"}}}},
		grid(0, "grid", probe),
	}
	for i := 1; i < c.Months; i++ {
		kids = append(kids, grid(i, "grid"+string(rune('0'+i)), probe))
	}
	c.View.Children = append(kids, c.View.Children...)
	return c
}

func start(t *testing.T, c calendar.Root) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(*core.Scope) core.Node { return cal(c) }, contract.Desktop)
}

func heading(app *nsgotest.App) string { return textOf(app.Find(id("heading"))) }

// textOf is the text v shows.
func textOf(v *nsgotest.View) string {
	s := v.Text
	for _, c := range v.Children {
		s += textOf(c)
	}
	return s
}

// stops lists the days that are Tab stops.
func stops(app *nsgotest.App) []string {
	var out []string
	var walk func(v *nsgotest.View)
	walk = func(v *nsgotest.View) {
		if v.Props.Role == core.RoleButton && v.Props.Focusable && !v.Props.NoFocus && len(v.Props.TestID) >= 10 && v.Props.TestID[4] == '-' {
			out = append(out, v.Props.TestID)
		}
		for _, c := range v.Children {
			walk(c)
		}
	}
	walk(app.Find(id("cal")))
	return out
}

func checkStop(t *testing.T, app *nsgotest.App, want string) {
	t.Helper()
	if got := stops(app); !slices.Equal(got, []string{want}) {
		t.Fatalf("Tab stops = %v, want [%s]", got, want)
	}
}

func TestKeyboardMovesByDayWeekMonthAndYear(t *testing.T) {
	var got []date.ISODate
	var reasons []string
	app := start(t, calendar.Root{OnValueCommit: func(v []date.ISODate, det *primitive.Details) {
		got = v
		reasons = append(reasons, det.Reason.String()+"/"+det.Source.String())
	}})
	if heading(app) != "November 2026" {
		t.Fatalf("heading = %q", heading(app))
	}
	checkStop(t, app, "2026-11-25")
	app.Focus(id("2026-11-25"))
	for _, step := range []struct{ key, want, heading string }{
		{"right", "2026-11-26", "November 2026"},
		{"left", "2026-11-25", "November 2026"},
		{"down", "2026-12-02", "December 2026"},
		{"up", "2026-11-25", "November 2026"},
		{"end", "2026-11-28", "November 2026"},
		{"home", "2026-11-22", "November 2026"},
		{"pagedown", "2026-12-22", "December 2026"},
		{"shift+pagedown", "2027-12-22", "December 2027"},
		{"shift+pageup", "2026-12-22", "December 2026"},
		{"pageup", "2026-11-22", "November 2026"},
	} {
		app.Key(step.key)
		contract.CheckFocus(t, app, id(step.want))
		checkStop(t, app, step.want)
		if heading(app) != step.heading {
			t.Fatalf("%s: heading %q, want %q", step.key, heading(app), step.heading)
		}
	}
	contract.Announced(t, app, "December 2026", "November 2026", "December 2026", "December 2027", "December 2026", "November 2026")
	app.Key("enter")
	if !slices.Equal(got, []date.ISODate{d("2026-11-22")}) || reasons[0] != "itemPress/keyboard" {
		t.Fatalf("Enter picked %v for %v", got, reasons)
	}
	if !app.Find(id("2026-11-22")).Props.Selected {
		t.Fatal("the picked day is not selected")
	}
	app.Key("end")
	app.Key("pagedown")
	contract.CheckFocus(t, app, id("2026-12-28"))
}

func TestTabStopFallsOnSelectedThenTodayThenFirstAvailable(t *testing.T) {
	app := start(t, calendar.Root{DefaultValue: []date.ISODate{d("2026-11-03")}})
	checkStop(t, app, "2026-11-03")

	app = start(t, calendar.Root{Unavailable: []calendar.Matcher{calendar.Before(d("2026-11-27"))}})
	checkStop(t, app, "2026-11-27")
	if !app.Find(id("2026-11-25")).Props.Disabled && app.Find(id("2026-11-25")).Props.Selected {
		t.Fatal("today is unavailable")
	}

	app = start(t, calendar.Root{DefaultMonth: d("2027-02-10")})
	checkStop(t, app, "2027-02-01")
	if heading(app) != "February 2027" {
		t.Fatalf("heading = %q", heading(app))
	}
}

func TestPointerPicksAndDeselects(t *testing.T) {
	var reasons []string
	var value *core.Signal[[]date.ISODate]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignalFunc[[]date.ISODate](cx, nil, slices.Equal)
		return cal(calendar.Root{Value: value.Get, OnValueChange: func(v []date.ISODate, det *primitive.Details) {
			reasons = append(reasons, det.Reason.String()+"/"+det.Source.String())
			value.Set(v)
		}})
	}, contract.Desktop)
	app.Press(id("2026-11-10"))
	if !slices.Equal(value.GetUntracked(), []date.ISODate{d("2026-11-10")}) || reasons[0] != "itemPress/touch" {
		t.Fatalf("value %v, reasons %v", value.GetUntracked(), reasons)
	}
	checkStop(t, app, "2026-11-10")
	app.Press(id("2026-11-10"))
	if len(value.GetUntracked()) != 1 {
		t.Fatal("pressing the selected date cleared it without Deselectable")
	}
	app.Post(func() { value.Set([]date.ISODate{d("2026-11-12")}) })
	app.Settle()
	if !app.Find(id("2026-11-12")).Props.Selected || app.Find(id("2026-11-10")).Props.Selected {
		t.Fatal("a controlled value did not show")
	}

	app = start(t, calendar.Root{Deselectable: true, DefaultValue: []date.ISODate{d("2026-11-10")}})
	app.Press(id("2026-11-10"))
	if app.Find(id("2026-11-10")).Props.Selected {
		t.Fatal("Deselectable did not clear the date")
	}
}

func TestMultipleTogglesDates(t *testing.T) {
	var got []date.ISODate
	app := start(t, calendar.Root{Mode: calendar.Multiple, OnValueCommit: func(v []date.ISODate, _ *primitive.Details) { got = v }})
	app.Press(id("2026-11-12"))
	app.Press(id("2026-11-03"))
	app.Press(id("2026-11-20"))
	if want := []date.ISODate{d("2026-11-03"), d("2026-11-12"), d("2026-11-20")}; !slices.Equal(got, want) {
		t.Fatalf("value %v, want %v", got, want)
	}
	app.Press(id("2026-11-12"))
	if want := []date.ISODate{d("2026-11-03"), d("2026-11-20")}; !slices.Equal(got, want) {
		t.Fatalf("value %v, want %v", got, want)
	}
	if !app.Find(id("grid")).Props.MultiSelectable {
		t.Fatal("the grid of a multiple calendar is not multiselectable")
	}
}

func TestRangeDraftsPreviewsAndCancels(t *testing.T) {
	var probe *contract.DataProbe
	var got []date.ISODate
	var commits int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return probed(calendar.Root{Mode: calendar.Range, OnValueCommit: func(v []date.ISODate, _ *primitive.Details) { got = v; commits++ }}, probe)
	}, contract.Desktop)
	day := func(s string) string { return id("2026-11-" + s) }
	bind := func(s string) string { return day(s) }

	app.Press(day("10"))
	if commits != 0 {
		t.Fatal("the first pick of a range reported a value")
	}
	probe.CheckData(t, app, bind("10"), []string{"selected"})
	app.Hover(day("14"))
	for _, s := range []string{"10", "12", "14"} {
		probe.CheckData(t, app, bind(s), []string{"preview"})
	}
	probe.CheckData(t, app, bind("15"), nil, "preview")
	app.Press(day("14"))
	if want := []date.ISODate{d("2026-11-10"), d("2026-11-14")}; !slices.Equal(got, want) {
		t.Fatalf("range %v, want %v", got, want)
	}
	probe.CheckData(t, app, bind("10"), []string{"selected", "range-start"}, "range-middle", "preview")
	probe.CheckData(t, app, bind("12"), []string{"selected", "range-middle"})
	probe.CheckData(t, app, bind("14"), []string{"selected", "range-end"})

	// A second draft hides the range; Escape brings it back.
	app.Press(day("20"))
	probe.CheckData(t, app, bind("12"), nil, "selected", "range-middle")
	app.Focus(day("20"))
	app.Key("left")
	probe.CheckData(t, app, bind("19"), []string{"preview"})
	app.Key("escape")
	probe.CheckData(t, app, bind("12"), []string{"selected", "range-middle"}, "preview")
	if commits != 1 {
		t.Fatalf("canceling the draft reported %d values", commits)
	}

	// Picked backwards, the range runs forwards.
	app.Press(day("20"))
	app.Press(day("17"))
	if want := []date.ISODate{d("2026-11-17"), d("2026-11-20")}; !slices.Equal(got, want) {
		t.Fatalf("range %v, want %v", got, want)
	}
}

func TestRangeConstraints(t *testing.T) {
	var probe *contract.DataProbe
	var got []date.ISODate
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return probed(calendar.Root{Mode: calendar.Range, MinDays: 3, MaxDays: 5,
			Unavailable:   []calendar.Matcher{calendar.On(d("2026-11-16"))},
			OnValueCommit: func(v []date.ISODate, _ *primitive.Details) { got = v }}, probe)
	}, contract.Desktop)
	day := func(s string) string { return id("2026-11-" + s) }
	probe.CheckData(t, app, day("16"), []string{"unavailable"}, "disabled")
	app.Press(day("10"))
	probe.CheckData(t, app, day("11"), []string{"unavailable"})
	probe.CheckData(t, app, day("12"), nil, "unavailable")
	probe.CheckData(t, app, day("14"), nil, "unavailable")
	probe.CheckData(t, app, day("15"), []string{"unavailable"})
	probe.CheckData(t, app, day("09"), []string{"unavailable"})
	probe.CheckData(t, app, day("08"), nil, "unavailable")
	app.Press(day("11"))
	if got != nil {
		t.Fatalf("a 2-day range was picked: %v", got)
	}
	app.Focus(day("10"))
	app.Key("escape")
	probe.CheckData(t, app, day("11"), nil, "unavailable")
	// 13 to 17 crosses the unavailable 16th.
	app.Press(day("13"))
	probe.CheckData(t, app, day("17"), []string{"unavailable"})
	app.Press(day("17"))
	if got != nil {
		t.Fatalf("a range over an unavailable day was picked: %v", got)
	}
	app.Press(day("15"))
	if want := []date.ISODate{d("2026-11-13"), d("2026-11-15")}; !slices.Equal(got, want) {
		t.Fatalf("range %v, want %v", got, want)
	}

	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return cal(calendar.Root{Mode: calendar.Range, AllowUnavailable: true,
			Unavailable:   []calendar.Matcher{calendar.DaysOfWeek(time.Saturday, time.Sunday)},
			OnValueCommit: func(v []date.ISODate, _ *primitive.Details) { got = v }})
	}, contract.Desktop)
	app.Press(day("13"))
	app.Press(day("16"))
	if want := []date.ISODate{d("2026-11-13"), d("2026-11-16")}; !slices.Equal(got, want) {
		t.Fatalf("AllowUnavailable range %v, want %v", got, want)
	}
}

func TestMinMaxBoundTheDaysAndMonths(t *testing.T) {
	app := start(t, calendar.Root{Min: d("2026-11-05"), Max: d("2026-12-20")})
	if !app.Find(id("2026-11-04")).Props.Disabled || app.Find(id("2026-11-05")).Props.Disabled {
		t.Fatal("days before Min must be disabled")
	}
	if app.Enabled(id("prev")) || !app.Enabled(id("next")) {
		t.Fatal("Previous must be disabled on Min's month")
	}
	app.Focus(id("2026-11-25"))
	app.Key("pagedown")
	contract.CheckFocus(t, app, id("2026-12-20"))
	if app.Enabled(id("next")) {
		t.Fatal("Next must be disabled on Max's month")
	}
	app.Key("shift+pageup")
	contract.CheckFocus(t, app, id("2026-11-05"))
}

func TestMonthStateAndPaging(t *testing.T) {
	var months []string
	cancel := false
	app := start(t, calendar.Root{Months: 2, OnMonthChange: func(m date.ISODate, det *primitive.Details) {
		if cancel {
			det.Cancel()
			return
		}
		months = append(months, m.String()+"/"+det.Reason.String())
	}})
	if !app.Exists(id("grid1/2026-12-01")) || app.Find(id("grid1")).Props.Label != "December 2026" {
		t.Fatal("the second grid does not show December")
	}
	app.Press(id("next"))
	if heading(app) != "January 2027" || app.Find(id("grid1")).Props.Label != "February 2027" {
		t.Fatalf("Next by the visible months shows %q", heading(app))
	}
	contract.Announced(t, app, "January – February 2027")
	cancel = true
	app.Press(id("prev"))
	if heading(app) != "January 2027" {
		t.Fatal("a canceled month change turned the months")
	}
	if !slices.Equal(months, []string{"2027-01-01/itemPress"}) {
		t.Fatalf("month changes %v", months)
	}

	app = start(t, calendar.Root{Months: 2, PageBy: calendar.PageSingle})
	app.Press(id("next"))
	if heading(app) != "December 2026" {
		t.Fatalf("PageSingle shows %q", heading(app))
	}
	// The keyboard leaving the second month turns one month.
	app.Focus(id("2026-12-01"))
	app.Key("pagedown")
	contract.CheckFocus(t, app, id("grid1/2027-01-01"))
	app.Key("pagedown")
	if heading(app) != "January 2027" {
		t.Fatalf("Page Down from the last month shows %q", heading(app))
	}

	var month *core.Signal[date.ISODate]
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		month = core.NewSignal(cx, d("2026-03-14"))
		return cal(calendar.Root{Month: month.Get, OnMonthChange: func(m date.ISODate, _ *primitive.Details) { month.Set(m) }})
	}, contract.Desktop)
	if heading(app) != "March 2026" {
		t.Fatalf("controlled month shows %q", heading(app))
	}
	app.Press(id("next"))
	if month.GetUntracked() != d("2026-04-01") {
		t.Fatalf("month = %v", month.GetUntracked())
	}
}

func TestWeeksAndOutsideDays(t *testing.T) {
	count := func(app *nsgotest.App) int {
		n := 0
		for _, c := range app.Find(id("grid")).Children {
			if c.Props.Role == core.RoleRowGroup {
				n = len(c.Children)
			}
		}
		return n
	}
	app := start(t, calendar.Root{})
	if n := count(app); n != 5 {
		t.Fatalf("November 2026 has %d weeks, want 5", n)
	}
	if v := app.Find(id("2026-12-01")); !v.Props.ElementsHidden || textOf(v) != "" {
		t.Fatalf("an outside day shows without ShowOutsideDays: %+v", v.Props)
	}
	app = start(t, calendar.Root{FixedWeeks: true, ShowOutsideDays: true})
	if n := count(app); n != 6 {
		t.Fatalf("FixedWeeks shows %d weeks, want 6", n)
	}
	if v := app.Find(id("2026-12-01")); v.Props.ElementsHidden || textOf(v) != "1" {
		t.Fatalf("ShowOutsideDays hides the day: %+v", v.Props)
	}
	app.Press(id("2026-12-01"))
	if heading(app) != "December 2026" || !app.Find(id("2026-12-01")).Props.Selected {
		t.Fatalf("pressing an outside day shows %q", heading(app))
	}
}

func TestLocaleWeekStartAndNames(t *testing.T) {
	weekdays := func(app *nsgotest.App) (labels, texts []string) {
		for _, c := range app.Find(id("grid-weekdays")).Children {
			labels = append(labels, c.Props.Label)
			texts = append(texts, textOf(c))
		}
		return
	}
	app := start(t, calendar.Root{})
	labels, texts := weekdays(app)
	if labels[0] != "Sunday" || texts[0] != "Su" || app.Find(id("2026-11-25")).Props.Label != "Wednesday, November 25, 2026" {
		t.Fatalf("en-US: %v %v %q", labels, texts, app.Find(id("2026-11-25")).Props.Label)
	}
	app = start(t, calendar.Root{Locale: "de", WeekdayFormat: calendar.WeekdayNarrow})
	labels, texts = weekdays(app)
	if labels[0] != "Montag" || texts[0] != "M" || heading(app) != "November 2026" {
		t.Fatalf("de: %v %v %q", labels, texts, heading(app))
	}
	app = start(t, calendar.Root{Locale: "zh-Hans", WeekStartsOn: 3})
	labels, _ = weekdays(app)
	if labels[0] != "星期三" || heading(app) != "2026年11月" {
		t.Fatalf("zh-Hans: %v %q", labels, heading(app))
	}
}

func TestTodayFollowsTheTimeZone(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		c := probed(calendar.Root{TimeZone: "Asia/Shanghai", Locale: "en-US"}, probe)
		c.Today = nil
		return c
	}, contract.Desktop, nsgotest.WallTime(time.Date(2026, 11, 25, 20, 0, 0, 0, time.UTC)))
	probe.CheckData(t, app, id("2026-11-26"), []string{"today"})
	probe.CheckData(t, app, id("2026-11-25"), nil, "today")
	checkStop(t, app, "2026-11-26")
}

func TestReadOnlyAndDisabled(t *testing.T) {
	var commits int
	app := start(t, calendar.Root{ReadOnly: func() bool { return true }, DefaultValue: []date.ISODate{d("2026-11-03")},
		OnValueCommit: func([]date.ISODate, *primitive.Details) { commits++ }})
	app.Press(id("2026-11-10"))
	app.Focus(id("2026-11-03"))
	app.Key("right")
	contract.CheckFocus(t, app, id("2026-11-04"))
	app.Key("enter")
	if commits != 0 {
		t.Fatal("a read-only calendar changed")
	}
	app = start(t, calendar.Root{View: core.View{Disabled: func() bool { return true }}})
	if len(stops(app)) != 0 || app.Enabled(id("next")) || app.Enabled(id("2026-11-10")) {
		t.Fatal("a disabled calendar has enabled parts")
	}
}

func TestAgentActions(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return cal(calendar.Root{Mode: calendar.Range, View: core.View{Label: "Stay"}, Min: d("2026-01-01"),
			Unavailable: []calendar.Matcher{calendar.On(d("2026-11-30"))}})
	}, contract.Desktop)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Stay"},
		Components: []contract.ComponentCheck{{
			Ref: "Stay", Kind: "calendar", Actions: []string{"select", "setValue", "clear", "setMonth", "next", "previous"},
			State: map[string]any{"month": "2026-11", "mode": "range"},
		}},
	})
	log := contract.Changes(app, bridge)
	act := func(steps ...agent.Step) agent.ActResult {
		var res agent.ActResult
		app.Post(func() { res = bridge.Act(context.Background(), steps) })
		app.Settle()
		return res
	}
	if res := act(agent.Step{Ref: "Stay", Action: "select", Args: []any{"2026-12-03"}}, agent.Step{Ref: "Stay", Action: "select", Args: []any{"2026-12-06"}}); !res.OK {
		t.Fatalf("select: %+v", res)
	}
	log.Expect(t, contract.ChangeCheck{Label: "Stay", Key: "value", After: []string{"2026-12-03", "2026-12-06"}, Reason: "imperative", Source: "agent"})
	if heading(app) != "December 2026" {
		t.Fatalf("select did not show its month: %q", heading(app))
	}
	if res := act(agent.Step{Ref: "Stay", Action: "select", Args: []any{"2026-11-30"}}); res.OK {
		t.Fatal("an agent picked an unavailable day")
	}
	if res := act(agent.Step{Ref: "Stay", Action: "setMonth", Args: []any{"2025-06"}}); !res.OK || heading(app) != "January 2026" {
		t.Fatalf("setMonth before Min: %+v %q", res, heading(app))
	}
	if res := act(agent.Step{Ref: "Stay", Action: "previous"}); res.OK {
		t.Fatal("previous on Min's month succeeded")
	}
	if res := act(agent.Step{Ref: "Stay", Action: "next"}); !res.OK || heading(app) != "February 2026" {
		t.Fatalf("next: %+v %q", res, heading(app))
	}
	if res := act(agent.Step{Ref: "Stay", Action: "setValue", Args: []any{[]any{"2026-02-09", "2026-02-02"}}}); !res.OK {
		t.Fatalf("setValue: %+v", res)
	}
	log.Expect(t, contract.ChangeCheck{Key: "value", After: []string{"2026-02-02", "2026-02-09"}, Source: "agent"})
	if res := act(agent.Step{Ref: "Stay", Action: "clear"}); !res.OK {
		t.Fatalf("clear: %+v", res)
	}
	log.Expect(t, contract.ChangeCheck{Key: "value", After: []string{}, Source: "agent"})
}

func TestController(t *testing.T) {
	ctrl := calendar.NewController()
	if err := ctrl.Next(); err != primitive.ErrNotMounted {
		t.Fatalf("Next before mounting: %v", err)
	}
	app := start(t, calendar.Root{Mode: calendar.Range, Controller: ctrl})
	app.Post(func() {
		if err := ctrl.Select(d("2027-01-04")); err != nil {
			t.Fatal(err)
		}
		if !ctrl.CancelRange() {
			t.Fatal("CancelRange dropped no anchor")
		}
		_ = ctrl.Select(d("2027-01-04"))
		_ = ctrl.Select(d("2027-01-08"))
		if v := ctrl.Value(); !slices.Equal(v, []date.ISODate{d("2027-01-04"), d("2027-01-08")}) {
			t.Fatalf("Value = %v", v)
		}
		if err := ctrl.Previous(); err != nil || ctrl.Month() != d("2026-12-01") {
			t.Fatalf("Previous: %v %v", err, ctrl.Month())
		}
		if err := ctrl.SetMonth(d("2030-05-17")); err != nil || ctrl.Month() != d("2030-05-01") {
			t.Fatalf("SetMonth: %v %v", err, ctrl.Month())
		}
	})
	app.Settle()
	if heading(app) != "May 2030" {
		t.Fatalf("heading = %q", heading(app))
	}
}

func TestFormSubmitsTheDates(t *testing.T) {
	var values primitive.FormValues
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{OnSubmit: func(v primitive.FormValues, _ *primitive.Details) { values = v }, View: core.View{Children: []core.Node{
			cal(calendar.Root{Mode: calendar.Range, Name: "stay", DefaultValue: []date.ISODate{d("2026-11-02"), d("2026-11-06")}}),
			calendar.Root{Mode: calendar.Multiple, Name: "days", DefaultValue: []date.ISODate{d("2026-11-09"), d("2026-11-03")}, Locale: "en-US"},
			form.Submit{View: core.View{TestID: "submit", Children: []core.Node{core.Text{Content: "Submit"}}}},
		}}}
	}, contract.Desktop)
	app.Press(id("submit"))
	if values.String("stay") != "2026-11-02/2026-11-06" || !slices.Equal(values.All("days"), []any{"2026-11-03", "2026-11-09"}) {
		t.Fatalf("submitted %+v", values)
	}
}

func TestSelectsJumpToAMonthAndYear(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return cal(calendar.Root{Min: d("2020-03-10"), Max: d("2030-12-31"), View: core.View{Children: []core.Node{
			calendar.MonthSelect{View: core.View{TestID: "month"}},
			calendar.YearSelect{View: core.View{TestID: "year"}},
		}}})
	}, contract.Desktop)
	app.Press(id("month"))
	app.Press("text:March")
	if heading(app) != "March 2026" {
		t.Fatalf("MonthSelect shows %q", heading(app))
	}
	app.Press(id("year"))
	app.Press("text:2020")
	if heading(app) != "March 2020" {
		t.Fatalf("YearSelect shows %q", heading(app))
	}
	app.Press(id("month"))
	if !app.Find("text:February").Props.Disabled && !app.Find("text:February").Parent.Props.Disabled {
		t.Fatal("a month before Min is enabled")
	}
}
