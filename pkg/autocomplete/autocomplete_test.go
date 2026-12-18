package autocomplete_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/autocomplete"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func id(s string) string { return "id:" + s }

var cities = []autocomplete.Option{
	{Value: "Amsterdam", Group: "Europe"},
	{Value: "Athens", Group: "Europe"},
	{Value: "Austin", Group: "America", Disabled: true},
	{Value: "Berlin", Group: "Europe"},
	{Value: "Boston", Group: "America"},
}

var desktop = nsgotest.Environment(core.Environment{Locale: "en-US", OS: core.OSMacOS, Idiom: core.IdiomDesktop})

type opts struct {
	probe *contract.DataProbe
}

// fill gives r the cities, the label "City" and every part, each named by
// its TestID.
func fill(r autocomplete.Root, o opts) autocomplete.Root {
	bind := func(v core.View) core.View {
		if o.probe != nil {
			return o.probe.Bind(v)
		}
		return v
	}
	if r.Items == nil && r.ItemsFunc == nil {
		r.Items = cities
	}
	if r.View.Label == "" {
		r.View.Label = "City"
	}
	r.View.TestID = "root"
	r.View = bind(r.View)
	r.View.Children = []core.Node{
		autocomplete.Label{View: bind(core.View{TestID: "label", Children: []core.Node{core.Text{Content: "City"}}})},
		autocomplete.Input{View: core.Input{TestID: "input", Placeholder: "Search cities"}},
		autocomplete.Trigger{View: bind(core.View{TestID: "trigger", Children: []core.Node{core.Text{Content: "▾"}}})},
		autocomplete.Clear{View: bind(core.View{TestID: "clear", Children: []core.Node{core.Text{Content: "×"}}})},
		autocomplete.Content{View: bind(core.View{TestID: "content", Children: []core.Node{
			autocomplete.List{View: bind(core.View{TestID: "list"}), Item: func(cx *core.Scope) core.Node {
				v := core.Untracked(cx, autocomplete.ItemOf(cx)).Value
				return autocomplete.Item{View: bind(core.View{TestID: "row-" + v, Style: core.Style{Height: core.Pt(24)}, Children: []core.Node{
					autocomplete.ItemText{Text: core.Text{TestID: "text-" + v}},
				}})}
			}, Group: func(cx *core.Scope) core.Node {
				return autocomplete.Group{View: bind(core.View{TestID: "group-" + core.Untracked(cx, autocomplete.GroupOf(cx))})}
			}},
			autocomplete.Empty{View: bind(core.View{TestID: "empty", Children: []core.Node{core.Text{Content: "No city"}}})},
			autocomplete.Status{View: bind(core.View{TestID: "status"})},
		}})},
	}
	return r
}

func start(t *testing.T, r autocomplete.Root) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(*core.Scope) core.Node {
		// Above the root, which the popup, as wide as the root, does not
		// cover below it.
		return core.View{Children: []core.Node{core.View{TestID: "outside", OnPress: func(core.PressEvent) {},
			Children: []core.Node{core.Text{Content: "Outside"}}}, fill(r, opts{})}}
	}, desktop)
}

type change struct{ value, reason string }

func recorder(log *[]change) func(string, *primitive.Details) {
	return func(v string, d *primitive.Details) {
		*log = append(*log, change{v, d.Reason.String() + "/" + d.Source.String()})
	}
}

func last(t *testing.T, log []change) change {
	t.Helper()
	if len(log) == 0 {
		t.Fatal("no change")
	}
	return log[len(log)-1]
}

func TestComboboxRolesAndKeys(t *testing.T) {
	app := start(t, autocomplete.Root{})
	in := app.Find(id("input"))
	if in.Props.Role != core.RoleCombobox || in.Props.Label != "City" {
		t.Fatalf("the input is a %v named %q", in.Props.Role, in.Props.Label)
	}
	if app.Exists(id("content")) {
		t.Fatal("the list starts open")
	}
	app.Focus(id("input"))
	app.Key("down")
	if !app.Exists(id("content")) || !app.Find(id("input")).Props.Expanded {
		t.Fatal("Down did not open the list")
	}
	if app.Find(id("row-Amsterdam")).Props.Role != core.RoleOption || !app.Find(id("row-Austin")).Props.Disabled {
		t.Fatal("the rows are not options, or the disabled one is enabled")
	}
	app.Key("escape")
	if app.Exists(id("content")) || !app.Find(id("input")).Focused {
		t.Fatal("Escape did not close the list, or took the focus off the input")
	}
	app.Press(id("trigger"))
	app.Press(id("outside"))
	if app.Exists(id("content")) {
		t.Fatal("a press outside did not close the list")
	}
}

func TestFreeTextAndChoices(t *testing.T) {
	var log []change
	var submitted []string
	app := start(t, autocomplete.Root{OnValueChange: recorder(&log), OnSubmit: func(s string) { submitted = append(submitted, s) }})
	app.Type(id("input"), "zurich")
	if got := last(t, log); got.value != "zurich" || got.reason != "inputChange/keyboard" {
		t.Fatalf("typing: %v", got)
	}
	if !app.Exists(id("empty")) {
		t.Fatal("text no item matches shows no Empty")
	}
	app.Key("enter")
	if !slices.Equal(submitted, []string{"zurich"}) || app.Exists(id("content")) {
		t.Fatalf("Return with nothing highlighted: %v", submitted)
	}
	app.Clear(id("input"))
	app.Type(id("input"), "b")
	if app.Exists(id("row-Amsterdam")) || !app.Exists(id("row-Berlin")) {
		t.Fatal("typing did not filter")
	}
	app.Press(id("row-Boston"))
	if got := last(t, log); got.value != "Boston" || got.reason != "itemPress/touch" {
		t.Fatalf("press: %v", got)
	}
	if app.Find(id("input")).Text != "Boston" || app.Exists(id("content")) {
		t.Fatal("a choice did not fill the input or close the list")
	}
	app.Clear(id("input"))
	app.Type(id("input"), "a")
	app.Key("down")
	app.Key("enter")
	if got := last(t, log); got.value != "Amsterdam" || got.reason != "select/keyboard" {
		t.Fatalf("Return on a row: %v", got)
	}
	app.Press(id("clear"))
	if got := last(t, log); got.value != "" || !strings.HasPrefix(got.reason, "clearPress/") {
		t.Fatalf("clear: %v", got)
	}
}

func TestInlineComplete(t *testing.T) {
	var log []change
	app := start(t, autocomplete.Root{InlineComplete: true, OnValueChange: recorder(&log)})
	app.Type(id("input"), "b")
	if got := app.Find(id("input")).Text; got != "berlin" {
		t.Fatalf("the input shows %q, not the completion", got)
	}
	if got := last(t, log); got.value != "b" {
		t.Fatalf("the completion changed the value: %v", got)
	}
	app.Key("end")
	if got := last(t, log); got.value != "berlin" || got.reason != "inputChange/keyboard" {
		t.Fatalf("End: %v", got)
	}
	app.Clear(id("input"))
	app.Type(id("input"), "b")
	app.Key("backspace")
	if got := app.Find(id("input")).Text; got != "b" {
		t.Fatalf("Backspace left %q", got)
	}
	if got := last(t, log); got.value != "b" {
		t.Fatalf("Backspace changed the value: %v", got)
	}
	// The completion is the first item starting with the text, even when
	// an earlier one holds it.
	app = start(t, autocomplete.Root{InlineComplete: true, Items: []autocomplete.Option{{Value: "Amsterdam"}, {Value: "Tokyo"}}})
	app.Type(id("input"), "t")
	if got := app.Find(id("input")).Text; got != "tokyo" {
		t.Fatalf("the input shows %q, not Tokyo's completion", got)
	}
}

func TestSubmitOnSelectOpenOnFocusAndEmptyItems(t *testing.T) {
	var submitted []string
	var values primitive.FormValues
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return form.Root{OnSubmit: func(v primitive.FormValues, _ *primitive.Details) { values = v }, View: core.View{Label: "Trip", Children: []core.Node{
			fill(autocomplete.Root{Name: "city", SubmitOnSelect: true, OpenOnFocus: true,
				EmptyItems: []autocomplete.Option{{Value: "Paris"}},
				OnSubmit:   func(s string) { submitted = append(submitted, s) }}, opts{}),
		}}}
	}, desktop)
	app.Focus(id("input"))
	if !app.Exists(id("content")) {
		t.Fatal("OpenOnFocus did not open the list")
	}
	if !app.Exists(id("row-Paris")) || app.Exists(id("row-Berlin")) {
		t.Fatal("an empty input does not list the EmptyItems")
	}
	app.Press(id("row-Paris"))
	if !slices.Equal(submitted, []string{"Paris"}) || values.String("city") != "Paris" {
		t.Fatalf("SubmitOnSelect: %v %+v", submitted, values)
	}
}

func TestFilterModesAndMatch(t *testing.T) {
	app := start(t, autocomplete.Root{Filter: autocomplete.FilterPrefix})
	app.Type(id("input"), "st")
	if app.Exists(id("row-Austin")) || app.Exists(id("row-Boston")) {
		t.Fatal("a prefix filter matched inside a word")
	}
	app = start(t, autocomplete.Root{Filter: autocomplete.FilterFuzzy})
	app.Type(id("input"), "bln")
	if !app.Exists(id("row-Berlin")) {
		t.Fatal("a fuzzy filter missed Berlin")
	}
	app = start(t, autocomplete.Root{Match: func(o autocomplete.Option, text string) bool { return o.Group == "America" }})
	app.Type(id("input"), "x")
	if !app.Exists(id("row-Boston")) || app.Exists(id("row-Berlin")) {
		t.Fatal("Match was not used")
	}
	if !app.Exists(id("group-America")) {
		t.Fatal("the group shows no header")
	}
}

func TestAsyncStatusAndCancel(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		busy := core.NewSignal(cx, true)
		fail := core.NewSignal[string](cx, "")
		return core.View{Children: []core.Node{
			fill(autocomplete.Root{Loading: busy.Get, Error: func() error {
				if f := fail.Get(); f != "" {
					return errors.New(f)
				}
				return nil
			}}, opts{}),
			core.View{TestID: "fail", Style: core.Style{Height: core.Pt(10)}, OnPress: func(core.PressEvent) { busy.Set(false); fail.Set("Offline") }},
		}}
	}, desktop)
	app.Type(id("input"), "a")
	if !app.Exists(id("status")) || app.Exists(id("empty")) {
		t.Fatal("loading items show no status")
	}
	app.Press(id("fail"))
	app.Type(id("input"), "m")
	if got := app.Find(id("status")); len(got.Children) == 0 || got.Children[0].Text != "Offline" {
		t.Fatal("the failure shows no message")
	}

	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v := core.NewSignal(cx, "")
		return fill(autocomplete.Root{Value: v.Get, OnValueChange: func(s string, d *primitive.Details) {
			if strings.Contains(s, "!") {
				d.Cancel()
				return
			}
			v.Set(s)
		}}, opts{})
	}, desktop)
	app.Type(id("input"), "ab!")
	if got := app.Find(id("input")).Text; got != "ab" {
		t.Fatalf("a canceled edit shows %q", got)
	}
}

func TestSlotsAndStates(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return fill(autocomplete.Root{}, opts{probe: probe})
	}, desktop)
	app.Settle()
	probe.CheckData(t, app, id("root"), []string{"slot=autocomplete", "closed"}, "open", "filled")
	probe.CheckData(t, app, id("label"), []string{"slot=autocomplete-label"})
	app.Type(id("input"), "a")
	app.Settle()
	probe.CheckData(t, app, id("root"), []string{"open", "filled"})
	probe.CheckData(t, app, id("trigger"), []string{"slot=autocomplete-trigger", "popup-open"})
	probe.CheckData(t, app, id("content"), []string{"slot=autocomplete-content", "open", "side=bottom", "align=start"})
	probe.CheckData(t, app, id("list"), []string{"slot=autocomplete-list"})
	probe.CheckData(t, app, id("group-Europe"), []string{"slot=autocomplete-group"})
	probe.CheckData(t, app, id("row-Austin"), []string{"slot=autocomplete-item", "disabled"})
	app.Key("down")
	probe.CheckData(t, app, id("row-Amsterdam"), []string{"highlighted"})
	if spans := app.Find(id("text-Amsterdam")).Spans; len(spans) < 2 {
		t.Fatalf("the match is not marked: %+v", spans)
	}
}

func TestRTL(t *testing.T) {
	app := start(t, autocomplete.Root{})
	app.Type(id("input"), "a")
	contract.CheckRTL(t, app, contract.PatternOptions{Trigger: id("input"), Content: id("content"), LayoutOnly: true})
}

func TestAgentReadOnlyAndSheet(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return fill(autocomplete.Root{DefaultValue: "Rome"}, opts{})
	}, desktop)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"City"},
		Components: []contract.ComponentCheck{{
			Ref: "City", Kind: "autocomplete", Actions: []string{"setValue", "clear", "open", "close", "setOpen"},
			State: map[string]any{"value": "Rome", "open": false},
		}},
	})
	log := contract.Changes(app, bridge)
	var res agent.ActResult
	app.Post(func() {
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "City", Action: "setValue", Args: []any{"Oslo"}}})
	})
	app.Settle()
	if !res.OK || app.Find(id("input")).Text != "Oslo" {
		t.Fatalf("setValue: %+v", res)
	}
	log.Expect(t, contract.ChangeCheck{Label: "City", Key: "value", After: "Oslo", Reason: "imperative", Source: "agent"})

	var changes []change
	app = start(t, autocomplete.Root{ReadOnly: func() bool { return true }, DefaultValue: "Rome", OnValueChange: recorder(&changes)})
	app.Press(id("trigger"))
	if app.Exists(id("content")) || app.Exists(id("clear")) {
		t.Fatal("a read-only autocomplete opened or shows Clear")
	}

	var probe *contract.DataProbe
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return fill(autocomplete.Root{Presentation: behavior.PresentSheet}, opts{probe: probe})
	}, desktop)
	app.Press(id("trigger"))
	probe.CheckData(t, app, id("content"), []string{"presentation=sheet", "open"})
}

func TestPopupUnderTheRoot(t *testing.T) {
	app := start(t, autocomplete.Root{})
	app.Type(id("input"), "a")
	app.Settle()
	frame := func(sel string) core.Bounds {
		v := app.Find(sel)
		b := v.Frame
		for p := v.Parent; p != nil; p = p.Parent {
			b.Origin.X += p.Frame.Origin.X
			b.Origin.Y += p.Frame.Origin.Y
		}
		return b
	}
	root, content := frame(id("root")), frame(id("content"))
	if content.Size.Width != root.Size.Width || content.Origin.Y != root.Origin.Y+root.Size.Height {
		t.Fatalf("the popup at %+v is not under the root at %+v, as wide", content, root)
	}
	if !app.Find(id("input")).Focused {
		t.Fatal("the open list took the focus off the input")
	}
}
