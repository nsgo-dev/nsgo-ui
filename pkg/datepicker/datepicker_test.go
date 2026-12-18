package datepicker_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/calendar"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/datepicker"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func d(s string) date.ISODate { return date.MustParseISO(s) }

func id(s string) string { return "id:" + s }

func day(s string) string {
	return "label:" + date.FormatDate(d(s), "en-US", date.FormatOptions{Style: date.Full})
}

type opts struct {
	presentation behavior.Presentation
	probe        *contract.DataProbe
}

// picker fills r with en-US, the parts and a calendar showing November
// 2026 (today 2026-11-25).
func picker(r datepicker.Root, o opts) datepicker.Root {
	bind := func(v core.View) core.View {
		if o.probe != nil {
			return o.probe.Bind(v)
		}
		return v
	}
	if o.presentation != 0 {
		r.Presentation = o.presentation
	}
	if r.View.Label == "" {
		r.View.Label = "Check-in"
	}
	r.View.TestID = "root"
	r.View = bind(r.View)
	kids := []core.Node{datepicker.Input{View: core.Input{TestID: "input"}}}
	if r.Mode == datepicker.Range {
		kids = append(kids, datepicker.Input{Index: 1, View: core.Input{TestID: "end"}})
	}
	kids = append(kids,
		datepicker.Trigger{View: bind(core.View{TestID: "trigger", Children: []core.Node{core.Text{Content: "▾"}}})},
		datepicker.Clear{View: bind(core.View{TestID: "clear", Children: []core.Node{core.Text{Content: "×"}}})},
		datepicker.Hint{View: bind(core.View{TestID: "hint"})},
		datepicker.Content{View: bind(core.View{TestID: "content", Children: []core.Node{
			datepicker.Preset{Value: []date.ISODate{d("2026-12-24"), d("2026-12-26")}, View: bind(core.View{TestID: "xmas",
				Children: []core.Node{core.Text{Content: "Christmas"}}})},
			calendar.Root{Today: func() date.ISODate { return d("2026-11-25") }, View: core.View{Children: []core.Node{
				calendar.Grid{View: core.View{TestID: "grid"}, Day: func(cx *core.Scope) core.Node {
					return calendar.Day{View: core.View{Style: core.Style{Width: core.Pt(30), Height: core.Pt(30)}}}
				}},
			}}},
		}})},
	)
	r.View.Children = append(kids, r.View.Children...)
	return r
}

// env is an American desktop on 2026-11-25.
var env = []nsgotest.Option{nsgotest.Environment(core.Environment{Locale: "en-US", OS: core.OSMacOS, Idiom: core.IdiomDesktop}),
	nsgotest.WallTime(time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC))}

// pressOutside presses the page beside the popup, which lies over the
// middle of the view "outside".
func pressOutside(app *nsgotest.App) {
	app.PressAt(id("outside"), core.Point{X: 380, Y: 8})
}

func start(t *testing.T, r datepicker.Root) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(*core.Scope) core.Node {
		return core.View{Children: []core.Node{picker(r, opts{}), core.View{TestID: "outside", OnPress: func(core.PressEvent) {},
			Children: []core.Node{core.Text{Content: "Outside"}}}}}
	}, env...)
}

// retype replaces the text of the field selector names.
func retype(app *nsgotest.App, selector, text string) {
	app.Clear(selector)
	if text != "" {
		app.Type(selector, text)
	}
}

type change struct{ value, reason string }

func recorder(log *[]change) func([]date.ISODate, *primitive.Details) {
	return func(v []date.ISODate, det *primitive.Details) {
		s := ""
		for i, x := range v {
			if i > 0 {
				s += "/"
			}
			s += x.String()
		}
		*log = append(*log, change{s, det.Reason.String() + "/" + det.Source.String()})
	}
}

func TestTypedTextParsesOnEnterAndBlur(t *testing.T) {
	var log []change
	app := start(t, datepicker.Root{OnValueChange: recorder(&log), Max: d("2030-12-31")})
	if app.Find(id("input")).Input.Placeholder != "MM/DD/YYYY" {
		t.Fatalf("placeholder %q", app.Find(id("input")).Input.Placeholder)
	}
	for _, tc := range []struct{ typed, want, shows string }{
		{"2026-11-25", "2026-11-25", "11/25/2026"},
		{"3/4/27", "2027-03-04", "03/04/2027"},
		{"12312026", "2026-12-31", "12/31/2026"},
		{"Jan 5 2028", "2028-01-05", "01/05/2028"},
	} {
		retype(app, id("input"), tc.typed)
		app.Key("enter")
		if got := log[len(log)-1]; got.value != tc.want || got.reason != "submit/keyboard" {
			t.Fatalf("Enter after %q: %v", tc.typed, got)
		}
		if got := app.Find(id("input")).Text; got != tc.shows {
			t.Fatalf("%q shows %q, want %q", tc.typed, got, tc.shows)
		}
	}
	n := len(log)
	retype(app, id("input"), "not a date")
	app.Key("enter")
	if len(log) != n || !app.Find(id("input")).Props.Invalid {
		t.Fatalf("text that does not read changed the value or left the input valid: %v", log[n:])
	}
	if app.Find(id("input")).Text != "not a date" {
		t.Fatal("the invalid text is gone")
	}
	retype(app, id("input"), "2031-01-01")
	app.Key("enter")
	if len(log) != n || !app.Find(id("input")).Props.Invalid {
		t.Fatal("a date after Max was taken")
	}
	retype(app, id("input"), "11/26/2026")
	app.Focus(id("trigger"))
	if got := log[len(log)-1]; got.value != "2026-11-26" || got.reason != "blur/keyboard" {
		t.Fatalf("blur: %v", got)
	}
	if app.Find(id("input")).Props.Invalid {
		t.Fatal("a date that reads left the input invalid")
	}
}

func TestPickingADayClosesAndFillsTheInput(t *testing.T) {
	var log []change
	app := start(t, datepicker.Root{OnValueChange: recorder(&log)})
	contract.CheckPattern(t, app, contract.PatternDatePickerDialog, contract.PatternOptions{
		Selector: id("input"), Trigger: id("trigger"), Content: id("content"), Items: []string{day("2026-11-10")}})
	if got := log[len(log)-1]; got.value != "2026-11-10" || !strings.HasPrefix(got.reason, "itemPress/") {
		t.Fatalf("pick: %v", got)
	}
	if app.Find(id("input")).Text != "11/10/2026" {
		t.Fatalf("the input shows %q", app.Find(id("input")).Text)
	}

	app = start(t, datepicker.Root{NoCloseOnSelect: true})
	app.Press(id("trigger"))
	app.Press(day("2026-11-12"))
	if !app.Exists(id("content")) || app.Find(id("input")).Text != "11/12/2026" {
		t.Fatal("NoCloseOnSelect closed the popup or left the input")
	}
}

func TestRangeStaysOpenAfterTheStart(t *testing.T) {
	var log []change
	var attempts []string
	app := start(t, datepicker.Root{Mode: datepicker.Range, NoDismissWhileIncomplete: true, OnValueChange: recorder(&log),
		OnDismissAttempt: func(r behavior.Reason) { attempts = append(attempts, r.String()) }})
	app.Press(id("trigger"))
	app.Press(day("2026-11-10"))
	if !app.Exists(id("content")) || len(log) != 0 {
		t.Fatalf("the start of a range closed the popup or changed the value: %v", log)
	}
	pressOutside(app)
	if !app.Exists(id("content")) || !slices.Equal(attempts, []string{"outsidePress"}) {
		t.Fatalf("an incomplete range was dismissed: %v", attempts)
	}
	app.Press(day("2026-11-14"))
	if app.Exists(id("content")) || len(log) != 1 || log[0].value != "2026-11-10/2026-11-14" {
		t.Fatalf("the end of a range: open %v, %v", app.Exists(id("content")), log)
	}
	if app.Find(id("input")).Text != "11/10/2026" || app.Find(id("end")).Text != "11/14/2026" {
		t.Fatalf("the inputs show %q and %q", app.Find(id("input")).Text, app.Find(id("end")).Text)
	}
	// Typed ends: the value waits for both.
	retype(app, id("end"), "")
	app.Key("enter")
	if log[len(log)-1].value != "" {
		t.Fatalf("an emptied end: %v", log)
	}
	retype(app, id("end"), "11/20/2026")
	app.Key("enter")
	if got := log[len(log)-1]; got.value != "2026-11-10/2026-11-20" || got.reason != "submit/keyboard" {
		t.Fatalf("a typed end: %v", got)
	}
}

func TestPresetClearAndSheet(t *testing.T) {
	var log []change
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return picker(datepicker.Root{Mode: datepicker.Range, OnValueChange: recorder(&log)},
			opts{presentation: behavior.PresentSheet, probe: probe})
	}, env...)
	app.Settle()
	probe.CheckData(t, app, id("root"), []string{"slot=datepicker", "closed"}, "open", "filled")
	probe.CheckData(t, app, id("hint"), []string{"slot=datepicker-hint"})
	if app.Exists(id("clear")) {
		t.Fatal("Clear shows with no date")
	}
	app.Press(id("trigger"))
	probe.CheckData(t, app, id("trigger"), []string{"slot=datepicker-trigger", "popup-open"})
	probe.CheckData(t, app, id("content"), []string{"slot=datepicker-content", "open", "presentation=sheet"})
	app.Press(id("xmas"))
	if app.Exists(id("content")) || log[0].value != "2026-12-24/2026-12-26" || !strings.HasPrefix(log[0].reason, "select/") {
		t.Fatalf("preset: %v", log)
	}
	probe.CheckData(t, app, id("root"), []string{"filled"})
	app.Press(id("trigger"))
	probe.CheckData(t, app, id("xmas"), []string{"slot=datepicker-preset", "selected"})
	app.Key("escape")
	app.Press(id("clear"))
	if log[len(log)-1].value != "" || !strings.HasPrefix(log[len(log)-1].reason, "clearPress/") {
		t.Fatalf("clear: %v", log)
	}
}

func TestFormAgentAndController(t *testing.T) {
	var values primitive.FormValues
	var bridge *agent.Bridge
	ctrl := primitive.NewStateController[[]date.ISODate]()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return form.Root{OnSubmit: func(v primitive.FormValues, _ *primitive.Details) { values = v }, View: core.View{Label: "Booking", Children: []core.Node{
			picker(datepicker.Root{Name: "checkin", Controller: ctrl, Min: d("2026-01-01")}, opts{}),
			form.Submit{View: core.View{TestID: "submit", Children: []core.Node{core.Text{Content: "Submit"}}}},
		}}}
	}, env...)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Check-in"},
		Components: []contract.ComponentCheck{{
			Ref: "Check-in", Kind: "datepicker", Actions: []string{"setValue", "clear", "open", "close", "setOpen", "toggle"},
			State: map[string]any{"mode": "single", "open": false},
		}},
	})
	log := contract.Changes(app, bridge)
	act := func(steps ...agent.Step) agent.ActResult {
		var res agent.ActResult
		app.Post(func() { res = bridge.Act(context.Background(), steps) })
		app.Settle()
		return res
	}
	if res := act(agent.Step{Ref: "Check-in", Action: "setValue", Args: []any{"2026-12-01"}}); !res.OK {
		t.Fatalf("setValue: %+v", res)
	}
	log.Expect(t, contract.ChangeCheck{Label: "Check-in", Key: "value", After: []string{"2026-12-01"}, Reason: "imperative", Source: "agent"})
	if res := act(agent.Step{Ref: "Check-in", Action: "setValue", Args: []any{"2025-12-01"}}); res.OK {
		t.Fatal("an agent picked a date before Min")
	}
	app.Press(id("submit"))
	if values.String("checkin") != "2026-12-01" {
		t.Fatalf("submitted %+v", values)
	}
	retype(app, id("input"), "garbage")
	app.Key("tab")
	values = nil
	app.Press(id("submit"))
	if values != nil {
		t.Fatalf("a picker with text that does not read submitted %v", values)
	}
	app.Post(func() {
		if err := ctrl.SetValue([]date.ISODate{d("2027-02-03")}); err != nil {
			t.Fatal(err)
		}
	})
	app.Settle()
	if app.Find(id("input")).Text != "02/03/2027" || app.Find(id("input")).Props.Invalid {
		t.Fatalf("the controller's date shows %q", app.Find(id("input")).Text)
	}
}

func TestEscapeDropsTheStartThenCloses(t *testing.T) {
	app := start(t, datepicker.Root{Mode: datepicker.Range, NoDismissWhileIncomplete: true})
	app.Press(id("trigger"))
	app.Focus(day("2026-11-25"))
	app.Key("enter")
	pressOutside(app)
	if !app.Exists(id("content")) {
		t.Fatal("an incomplete range was dismissed")
	}
	app.Focus(day("2026-11-25"))
	app.Key("escape")
	if !app.Exists(id("content")) {
		t.Fatal("the first Escape closed the popup instead of dropping the start")
	}
	pressOutside(app)
	if app.Exists(id("content")) {
		t.Fatal("the popup stayed once the start was dropped")
	}
}
