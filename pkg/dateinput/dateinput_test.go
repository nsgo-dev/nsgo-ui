package dateinput_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dateinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func d(s string) date.ISODate { return date.MustParseISO(s) }

func val(s string) dateinput.Value {
	v, err := dateinput.ParseValue(s)
	if err != nil {
		panic(err)
	}
	return v
}

// seg selects the segment named name.
func seg(name string) string { return "label:" + name }

// field renders r in en-US with a test ID on every segment.
func field(r dateinput.Root) dateinput.Root {
	if r.View.Label == "" {
		r.View.Label = "Birthday"
	}
	r.View.TestID = "root"
	r.View.Children = append([]core.Node{dateinput.Segments{View: core.View{TestID: "segments",
		Style: core.Style{Direction: core.Row}}}}, r.View.Children...)
	return r
}

// env is a desktop in locale.
func env(locale string) nsgotest.Option {
	return nsgotest.Environment(core.Environment{Locale: locale, OS: core.OSMacOS, Idiom: core.IdiomDesktop})
}

func start(t *testing.T, r dateinput.Root) *nsgotest.App {
	t.Helper()
	return startIn(t, "en-US", r)
}

func startIn(t *testing.T, locale string, r dateinput.Root) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(*core.Scope) core.Node { return field(r) }, env(locale),
		nsgotest.WallTime(time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)))
}

func text(app *nsgotest.App, name string) string {
	return app.Find(seg(name)).Props.Value.Text
}

type change struct {
	value  string
	reason string
}

func recorder(log *[]change) func(dateinput.Value, *primitive.Details) {
	return func(v dateinput.Value, det *primitive.Details) {
		*log = append(*log, change{v.String(), det.Reason.String() + "/" + det.Source.String()})
	}
}

func TestSegmentsFollowTheLocale(t *testing.T) {
	for _, tc := range []struct {
		locale string
		want   []string
	}{
		{"en-US", []string{"Month", "Day", "Year"}},
		{"de", []string{"Day", "Month", "Year"}},
		{"zh-Hans", []string{"Year", "Month", "Day"}},
	} {
		app := startIn(t, tc.locale, dateinput.Root{})
		var got []string
		for _, v := range app.Find("id:segments").Children {
			if v.Props.Role == core.RoleSpinButton {
				got = append(got, v.Props.Label)
			}
		}
		if len(got) != 3 || got[0] != tc.want[0] || got[1] != tc.want[1] || got[2] != tc.want[2] {
			t.Errorf("%s: segments %v, want %v", tc.locale, got, tc.want)
		}
	}
}

func TestTypingFillsAndAdvances(t *testing.T) {
	var log []change
	app := start(t, dateinput.Root{OnValueChange: recorder(&log)})
	app.Focus(seg("Month"))
	app.Key("1")
	contract.CheckFocus(t, app, seg("Month"))
	app.Key("2")
	contract.CheckFocus(t, app, seg("Day"))
	app.Key("3")
	// 30 and 31 could follow: the day waits for another digit.
	contract.CheckFocus(t, app, seg("Day"))
	app.Key("backspace")
	app.Key("0")
	app.Key("3")
	contract.CheckFocus(t, app, seg("Year"))
	for _, k := range []string{"2", "0", "2", "6"} {
		app.Key(k)
	}
	if text(app, "Month") != "12" || text(app, "Day") != "03" || text(app, "Year") != "2026" {
		t.Fatalf("segments %q %q %q", text(app, "Month"), text(app, "Day"), text(app, "Year"))
	}
	if n := len(log); n != 1 || log[0].value != "2026-12-03" || log[0].reason != "inputChange/keyboard" {
		t.Fatalf("changes %v", log)
	}
}

func TestStepsWrapAndPage(t *testing.T) {
	var log []change
	app := start(t, dateinput.Root{DefaultValue: val("2026-12-31"), OnValueChange: recorder(&log)})
	app.Focus(seg("Month"))
	app.Key("up")
	if text(app, "Month") != "01" {
		t.Fatalf("Up from December wrapped to %q", text(app, "Month"))
	}
	app.Key("down")
	app.Key("pagedown")
	if text(app, "Month") != "10" {
		t.Fatalf("Page Down from December: %q", text(app, "Month"))
	}
	if text(app, "Day") != "31" {
		t.Fatalf("day %q", text(app, "Day"))
	}
	app.Key("down")
	// September has 30 days: the day follows.
	if text(app, "Day") != "30" {
		t.Fatalf("day after September: %q", text(app, "Day"))
	}
	app.Key("home")
	app.Focus(seg("Day"))
	app.Key("end")
	if text(app, "Day") != "31" {
		t.Fatalf("End in January: %q", text(app, "Day"))
	}
	if log[len(log)-1].value != "2026-01-31" || log[len(log)-1].reason != "stepKey/keyboard" {
		t.Fatalf("last change %v", log[len(log)-1])
	}
}

func TestBackspaceEmptiesThenMovesBack(t *testing.T) {
	var log []change
	app := start(t, dateinput.Root{DefaultValue: val("2026-11-25"), OnValueChange: recorder(&log)})
	app.Focus(seg("Day"))
	app.Key("backspace")
	if v := app.Find(seg("Day")).Props.Value; !v.NoNow || v.Text != "Empty" {
		t.Fatalf("Backspace left %+v", v)
	}
	if len(log) != 1 || log[0].value != "" {
		t.Fatalf("an emptied segment empties the value: %v", log)
	}
	contract.CheckFocus(t, app, seg("Day"))
	app.Key("backspace")
	contract.CheckFocus(t, app, seg("Month"))
	// An empty segment steps to a value again.
	app.Focus(seg("Day"))
	app.Key("up")
	if got := log[len(log)-1]; got.value == "" || got.reason != "stepKey/keyboard" {
		t.Fatalf("Up on an empty day: %q, %v", text(app, "Day"), log)
	}
}

func TestPasteFillsEverySegment(t *testing.T) {
	var log []change
	app := start(t, dateinput.Root{OnValueChange: recorder(&log)})
	for _, tc := range []struct{ clip, want string }{
		{"2027-03-04", "2027-03-04"},
		{"3/5/27", "2027-03-05"},
		{"March 6, 2027", "2027-03-06"},
	} {
		app.Clipboard = tc.clip
		app.Focus(seg("Month"))
		app.Key("mod+v")
		app.Settle()
		if got := log[len(log)-1]; got.value != tc.want || got.reason != "paste/keyboard" {
			t.Fatalf("pasting %q: %v", tc.clip, got)
		}
	}
	app.Clipboard = "not a date"
	app.Key("mod+v")
	app.Settle()
	if got := log[len(log)-1].value; got != "2027-03-06" {
		t.Fatalf("a paste that does not read changed the value to %q", got)
	}
}

func TestTimeSegmentsAndPeriod(t *testing.T) {
	var log []change
	app := start(t, dateinput.Root{Granularity: dateinput.Minute, HourCycle: date.H12,
		DefaultValue: val("2026-11-25T09:30"), OnValueChange: recorder(&log)})
	if text(app, "Hour") != "09" || text(app, "AM/PM") != "AM" {
		t.Fatalf("hour %q period %q", text(app, "Hour"), text(app, "AM/PM"))
	}
	app.Focus(seg("Hour"))
	app.Key("p")
	if text(app, "AM/PM") != "PM" || log[0].value != "2026-11-25T21:30" {
		t.Fatalf("P: %q, %v", text(app, "AM/PM"), log)
	}
	app.Focus(seg("AM/PM"))
	app.Key("a")
	if log[len(log)-1].value != "2026-11-25T09:30" {
		t.Fatalf("A: %v", log)
	}
}

func TestControlledAndCanceled(t *testing.T) {
	var app *nsgotest.App
	var value *core.Signal[dateinput.Value]
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignal(cx, val("2026-11-25"))
		return field(dateinput.Root{Value: value.Get, OnValueChange: func(v dateinput.Value, det *primitive.Details) {
			if v.Date.Year > 2030 {
				det.Cancel()
				return
			}
			value.Set(v)
		}})
	}, env("en-US"))
	app.Focus(seg("Year"))
	app.Key("pageup")
	// Page Up steps five years, past what the app takes: canceled, the
	// segments show the value again.
	if value.GetUntracked() != val("2026-11-25") || text(app, "Year") != "2026" {
		t.Fatalf("a canceled step left %v showing %q", value.GetUntracked(), text(app, "Year"))
	}
	app.Post(func() { value.Set(val("2027-01-02")) })
	app.Settle()
	if text(app, "Year") != "2027" || text(app, "Month") != "01" {
		t.Fatalf("controlled value shows %q-%q", text(app, "Year"), text(app, "Month"))
	}
}

func TestSpinButtonSegments(t *testing.T) {
	app := start(t, dateinput.Root{DefaultValue: val("2026-11-25")})
	contract.CheckPattern(t, app, contract.PatternSpinButton, contract.PatternOptions{Selector: seg("Month")})
	contract.CheckPattern(t, app, contract.PatternSpinButtonSegments, contract.PatternOptions{
		Selector: "id:root", Items: []string{seg("Month"), seg("Day"), seg("Year")}, Text: "11252026"})
	contract.CheckRTL(t, app, contract.PatternOptions{Items: []string{seg("Month"), seg("Day"), seg("Year")}})
}
