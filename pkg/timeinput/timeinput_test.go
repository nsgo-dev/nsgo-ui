package timeinput_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/timeinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func at(h, m, s int) timeinput.Value {
	return timeinput.Of(date.TimeOfDay{Hour: h, Minute: m, Second: s})
}

func seg(name string) string { return "label:" + name }

func field0(r timeinput.Root, probe *contract.DataProbe) timeinput.Root {
	if r.View.Label == "" {
		r.View.Label = "Alarm"
	}
	r.View.TestID = "root"
	box := core.View{TestID: "segments", Style: core.Style{Direction: core.Row}}
	var segment func(cx *core.Scope) core.Node
	if probe != nil {
		r.View = probe.Bind(r.View)
		box = probe.Bind(box)
		segment = func(cx *core.Scope) core.Node {
			st := timeinput.StateOf(cx)
			return timeinput.Segment{View: probe.Bind(core.View{TestID: "seg-" + timeinput.SegmentTypeName(st().Kind)})}
		}
	}
	r.View.Children = append([]core.Node{timeinput.Segments{View: box, Segment: segment}}, r.View.Children...)
	return r
}

// env is a desktop in locale.
func env(locale string) nsgotest.Option {
	return nsgotest.Environment(core.Environment{Locale: locale, OS: core.OSMacOS, Idiom: core.IdiomDesktop})
}

func start(t *testing.T, r timeinput.Root) *nsgotest.App {
	t.Helper()
	return startIn(t, "en-US", r)
}

func startIn(t *testing.T, locale string, r timeinput.Root) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(*core.Scope) core.Node { return field0(r, nil) }, env(locale))
}

func text(app *nsgotest.App, name string) string { return app.Find(seg(name)).Props.Value.Text }

func labels(app *nsgotest.App) []string {
	var out []string
	for _, v := range app.Find("id:segments").Children {
		if v.Props.Role == core.RoleSpinButton {
			out = append(out, v.Props.Label)
		}
	}
	return out
}

func TestHourCyclesAndOrder(t *testing.T) {
	for _, tc := range []struct {
		locale string
		cycle  date.HourCycle
		want   []string
		hour   string
	}{
		{"en-US", "", []string{"Hour", "Minute", "AM/PM"}, "01"},
		{"en-US", date.H23, []string{"Hour", "Minute"}, "13"},
		{"de", "", []string{"Hour", "Minute"}, "13"},
		{"ko", "", []string{"AM/PM", "Hour", "Minute"}, "01"},
		{"zh-Hans", date.H12, []string{"AM/PM", "Hour", "Minute"}, "01"},
	} {
		app := startIn(t, tc.locale, timeinput.Root{HourCycle: tc.cycle, DefaultValue: at(13, 4, 0)})
		if got := labels(app); !slices.Equal(got, tc.want) || text(app, "Hour") != tc.hour {
			t.Errorf("%s %s: segments %v hour %q, want %v %q", tc.locale, tc.cycle, got, text(app, "Hour"), tc.want, tc.hour)
		}
	}
	app := startIn(t, "zh-Hans", timeinput.Root{HourCycle: date.H12, DefaultValue: at(13, 4, 0)})
	if text(app, "AM/PM") != "下午" {
		t.Fatalf("the day period in Chinese: %q", text(app, "AM/PM"))
	}
}

func TestKeyboard(t *testing.T) {
	var log []string
	app := start(t, timeinput.Root{Granularity: timeinput.Second, HourCycle: date.H12,
		OnValueChange: func(v timeinput.Value, det *primitive.Details) {
			log = append(log, v.String()+" "+det.Reason.String()+"/"+det.Source.String())
		}})
	app.Focus(seg("Hour"))
	for _, k := range []string{"9", "4", "5", "0", "7"} {
		app.Key(k)
	}
	contract.CheckFocus(t, app, seg("AM/PM"))
	if len(log) != 0 {
		t.Fatalf("a time without AM or PM changed the value: %v", log)
	}
	app.Key("p")
	if !slices.Equal(log, []string{"21:45:07 inputChange/keyboard"}) {
		t.Fatalf("P: %v", log)
	}
	app.Focus(seg("Minute"))
	app.Key("pageup")
	app.Key("up")
	if text(app, "Minute") != "01" {
		t.Fatalf("Page Up and Up from 45 wrap to %q", text(app, "Minute"))
	}
	app.Key("end")
	app.Key("pagedown")
	if text(app, "Minute") != "44" {
		t.Fatalf("End and Page Down: %q", text(app, "Minute"))
	}
	app.Focus(seg("Hour"))
	app.Key("home")
	if text(app, "Hour") != "01" || log[len(log)-1] != "13:44:07 stepKey/keyboard" {
		t.Fatalf("Home on a 12-hour clock: %q %v", text(app, "Hour"), log)
	}
	app.Key("down")
	if text(app, "Hour") != "12" || log[len(log)-1] != "12:44:07 stepKey/keyboard" {
		t.Fatalf("Down from 1 PM: %q %v", text(app, "Hour"), log)
	}
	app.Focus(seg("Second"))
	app.Key("delete")
	app.Key("backspace")
	contract.CheckFocus(t, app, seg("Minute"))
	if log[len(log)-1] != " inputChange/keyboard" {
		t.Fatalf("Delete empties the value: %v", log)
	}
	app.Clipboard = "8:15:30 am"
	app.Key("mod+v")
	app.Settle()
	if log[len(log)-1] != "08:15:30 paste/keyboard" {
		t.Fatalf("paste: %v", log)
	}
}

func TestSlotsStatesAndBounds(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return field0(timeinput.Root{HourCycle: date.H23, Min: at(9, 0, 0), Max: at(17, 0, 0),
			DefaultValue: at(18, 30, 0)}, probe)
	}, env("en-US"))
	app.Settle()
	probe.CheckData(t, app, "id:root", []string{"slot=timeinput", "invalid", "filled"}, "disabled", "focused")
	probe.CheckData(t, app, "id:segments", []string{"slot=timeinput-segments", "invalid"})
	probe.CheckData(t, app, "id:seg-hour", []string{"slot=timeinput-segment", "type=hour", "invalid"}, "placeholder")
	probe.CheckData(t, app, "id:seg-literal", []string{"slot=timeinput-segment", "type=literal"}, "invalid")
	app.Focus(seg("Hour"))
	app.Key("down")
	app.Key("down")
	probe.CheckData(t, app, "id:root", []string{"focused"}, "invalid")
	probe.CheckData(t, app, "id:seg-hour", []string{"focused"}, "invalid")
	app.Key("backspace")
	probe.CheckData(t, app, "id:seg-hour", []string{"placeholder"})
}

func TestSpinButtonPattern(t *testing.T) {
	app := start(t, timeinput.Root{Granularity: timeinput.Second, HourCycle: date.H23})
	contract.CheckPattern(t, app, contract.PatternSpinButton, contract.PatternOptions{Selector: seg("Minute")})
	contract.CheckPattern(t, app, contract.PatternSpinButtonSegments, contract.PatternOptions{
		Selector: "id:root", Items: []string{seg("Hour"), seg("Minute"), seg("Second")}, Text: "134507"})
	contract.CheckRTL(t, app, contract.PatternOptions{Items: []string{seg("Hour"), seg("Minute"), seg("Second")}})
}

func TestPointerFocusesASegment(t *testing.T) {
	app := start(t, timeinput.Root{HourCycle: date.H23})
	app.Press(seg("Minute"))
	contract.CheckFocus(t, app, seg("Minute"))
	app.Key("7")
	if text(app, "Minute") != "07" {
		t.Fatalf("a pressed segment took %q", text(app, "Minute"))
	}
}

func TestDisabledAndReadOnly(t *testing.T) {
	app := start(t, timeinput.Root{View: core.View{Disabled: func() bool { return true }}, HourCycle: date.H23})
	if app.Find(seg("Hour")).Props.Focusable && !app.Find(seg("Hour")).Props.Disabled {
		t.Fatal("a disabled time takes the focus")
	}
	var changed bool
	app = start(t, timeinput.Root{ReadOnly: func() bool { return true }, HourCycle: date.H23, DefaultValue: at(10, 0, 0),
		OnValueChange: func(timeinput.Value, *primitive.Details) { changed = true }})
	app.Focus(seg("Hour"))
	app.Key("up")
	app.Key("right")
	contract.CheckFocus(t, app, seg("Minute"))
	if changed || text(app, "Hour") != "10" {
		t.Fatal("a read-only time changed")
	}
}

func TestFormAndField(t *testing.T) {
	var values primitive.FormValues
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{OnSubmit: func(v primitive.FormValues, _ *primitive.Details) { values = v }, View: core.View{Children: []core.Node{
			field.Root{Name: "alarm", Label: "Alarm", Required: func() bool { return true }, View: core.View{Children: []core.Node{
				field0(timeinput.Root{HourCycle: date.H23}, nil),
			}}},
			form.Submit{View: core.View{TestID: "submit", Children: []core.Node{core.Text{Content: "Submit"}}}},
		}}}
	}, env("en-US"))
	app.Press("id:submit")
	if values != nil {
		t.Fatalf("an empty required time submitted %v", values)
	}
	contract.CheckFocus(t, app, seg("Hour"))
	app.Key("7")
	app.Press("id:submit")
	if values != nil {
		t.Fatalf("a partly filled time submitted %v", values)
	}
	app.Focus(seg("Minute"))
	app.Key("3")
	app.Key("0")
	app.Press("id:submit")
	if values.String("alarm") != "07:30" {
		t.Fatalf("submitted %+v", values)
	}
}

func TestAgentAndController(t *testing.T) {
	var bridge *agent.Bridge
	ctrl := primitive.NewStateController[timeinput.Value]()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return field0(timeinput.Root{HourCycle: date.H12, Controller: ctrl}, nil)
	}, env("en-US"))
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Alarm"},
		Components: []contract.ComponentCheck{{
			Ref: "Alarm", Kind: "timeinput", Actions: []string{"setValue", "clear"},
		}},
	})
	log := contract.Changes(app, bridge)
	act := func(steps ...agent.Step) agent.ActResult {
		var res agent.ActResult
		app.Post(func() { res = bridge.Act(context.Background(), steps) })
		app.Settle()
		return res
	}
	if res := act(agent.Step{Ref: "Alarm", Action: "setValue", Args: []any{"6:45 pm"}}); !res.OK {
		t.Fatalf("setValue: %+v", res)
	}
	log.Expect(t, contract.ChangeCheck{Label: "Alarm", Key: "value", After: "18:45", Reason: "imperative", Source: "agent"})
	if text(app, "Hour") != "06" || text(app, "AM/PM") != "PM" {
		t.Fatalf("the agent's time shows %q %q", text(app, "Hour"), text(app, "AM/PM"))
	}
	if res := act(agent.Step{Ref: "Alarm", Action: "setValue", Args: []any{"teatime"}}); res.OK {
		t.Fatal("an agent set a time that does not read")
	}
	if res := act(agent.Step{Ref: "Alarm", Action: "clear"}); !res.OK {
		t.Fatalf("clear: %+v", res)
	}
	log.Expect(t, contract.ChangeCheck{Key: "value", After: "", Source: "agent"})
	app.Post(func() {
		if err := ctrl.SetValue(at(7, 5, 0)); err != nil {
			t.Fatal(err)
		}
	})
	app.Settle()
	if text(app, "Minute") != "05" || ctrl.Value() != at(7, 5, 0) {
		t.Fatalf("the controller's time shows %q", text(app, "Minute"))
	}
}
