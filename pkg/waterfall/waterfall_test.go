package waterfall_test

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/waterfall"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func spans() []waterfall.Item[string] {
	return []waterfall.Item[string]{
		{Key: "doc", Label: "document", Start: 0, Duration: 400, Children: []waterfall.Item[string]{
			{Key: "css", Label: "styles.css", Start: 100, Duration: 120},
			{Key: "js", Label: "app.js", Start: 120, Duration: 300, Children: []waterfall.Item[string]{
				{Key: "api", Label: "api/user", Start: 300, Duration: 200},
			}},
		}},
		{Key: "font", Label: "font.woff2", Start: 450, Duration: 150},
		{Key: "off", Label: "offline", Start: 480, Duration: 20, Disabled: true},
		{Key: "img", Label: "hero.png", Start: 500, Duration: 500},
		{Key: "beacon", Label: "beacon", Start: 1950, Duration: 50},
	}
}

type fixture struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	ctl     *waterfall.Controller[string]
	probe   *contract.DataProbe
	changes []string
	vars    map[string]func() float64
	rows    map[string]waterfall.RowData[string]
}

// row is the test's row: TestIDs from the item's key.
func (f *fixture) row(row waterfall.RowData[string]) core.Node {
	id := row.Item.Key
	f.rows[id] = row
	return waterfall.Row{View: f.probe.Bind(core.View{TestID: id, Style: core.Style{Height: core.Pt(24)}, Children: []core.Node{
		waterfall.RowHeader{View: f.probe.Bind(core.View{TestID: id + "-name", Style: core.Style{Width: core.Pt(120), Direction: core.Row}, Children: []core.Node{
			waterfall.Indicator{View: f.probe.Bind(core.View{TestID: id + "-ind", Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}})},
			core.Text{Content: row.Item.Label},
			core.Func(func(cx *core.Scope) core.Node {
				f.vars[id+":level"] = primitive.Var(cx, "waterfall-level")
				return nil
			}),
		}})},
		waterfall.Cell{View: f.probe.Bind(core.View{TestID: id + "-cell", Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{
			waterfall.Bar{View: f.probe.Bind(core.View{TestID: id + "-bar", Style: core.Style{Height: core.Pt(8)}, Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
				f.vars[id+":start"] = primitive.Var(cx, "waterfall-start")
				f.vars[id+":size"] = primitive.Var(cx, "waterfall-size")
				return nil
			})}})},
		}})},
	}})}
}

func start(t *testing.T, root waterfall.Root[string], opts ...nsgotest.Option) *fixture {
	t.Helper()
	f := &fixture{ctl: waterfall.NewController[string](), vars: map[string]func() float64{}, rows: map[string]waterfall.RowData[string]{}}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.bridge = agent.New(cx, agent.Options{})
		f.probe = contract.NewDataProbe(cx)
		if root.Items == nil {
			root.Items = spans
		}
		if root.Row == nil {
			root.Row = f.row
		}
		root.Controller = f.ctl
		log := func(what string) func([]string, *primitive.Details) {
			return func(v []string, d *primitive.Details) {
				f.changes = append(f.changes, fmt.Sprintf("%s %v %s:%s", what, v, d.Reason, d.Source))
			}
		}
		if root.OnValueChange == nil && root.Value == nil {
			root.OnValueChange = log("value")
		}
		if root.OnExpandedChange == nil && root.Expanded == nil {
			root.OnExpandedChange = log("expanded")
		}
		if root.View.Label == "" {
			root.View.Label = "Requests"
		}
		root.View.TestID = "wf"
		root.View = f.probe.Bind(root.View)
		root.View.Children = []core.Node{
			waterfall.HeaderRow{View: f.probe.Bind(core.View{TestID: "header", Children: []core.Node{
				waterfall.ColumnHeader{View: f.probe.Bind(core.View{TestID: "name-header", Style: core.Style{Width: core.Pt(120)}, Children: []core.Node{core.Text{Content: "Name"}}})},
				waterfall.ColumnHeader{View: f.probe.Bind(core.View{TestID: "time-header", Style: core.Style{Width: core.Pt(200)}, Children: []core.Node{
					waterfall.Axis{View: f.probe.Bind(core.View{TestID: "axis", Style: core.Style{Width: core.Pt(200), Height: core.Pt(20)}}), Tick: func(tick waterfall.TickData) core.Node {
						return waterfall.Tick{View: f.probe.Bind(core.View{TestID: fmt.Sprintf("tick-%g", tick.Value), Children: []core.Node{
							core.Text{Content: tick.Label},
							core.Func(func(cx *core.Scope) core.Node {
								f.vars[fmt.Sprintf("tick-%g", tick.Value)] = primitive.Var(cx, "waterfall-tick")
								return nil
							}),
						}})}
					}},
					waterfall.Mark{At: 1500, View: f.probe.Bind(core.View{TestID: "load", Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
						f.vars["mark"] = primitive.Var(cx, "waterfall-mark")
						return nil
					})}})},
				}})},
			}})},
		}
		if root.List.Style.Height == (core.Length{}) {
			root.List.Style.Height = core.Pt(400)
		}
		return root
	}, append([]nsgotest.Option{contract.Desktop}, opts...)...)
	f.app.Settle()
	return f
}

// click presses sel with the mouse's left button.
func click(app *nsgotest.App, sel string) {
	app.MouseDown(sel, core.MouseButtonLeft)
	app.Press(sel)
	app.MouseUp(sel, core.MouseButtonLeft)
}

func (f *fixture) expectFocus(t *testing.T, sel, after string) {
	t.Helper()
	if !f.app.Find(sel).Focused {
		t.Fatalf("%q is not focused after %s\n%s", sel, after, f.app.Dump())
	}
}

func (f *fixture) expectChanges(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(f.changes, want) {
		t.Fatalf("changes = %q, want %q", f.changes, want)
	}
	f.changes = nil
}

func TestWaterfallPatternRTLAndAgentReady(t *testing.T) {
	f := start(t, waterfall.Root[string]{})
	top := []string{"id:doc", "id:font", "id:off", "id:img", "id:beacon"}
	contract.CheckPattern(t, f.app, contract.PatternTreeGrid, contract.PatternOptions{
		Selector: "id:wf", Items: top, Disabled: []string{"id:off"},
	})
	// The cells take the Tab stop once the focus is on one.
	f.app.Focus("id:doc")
	f.app.Key("down")
	f.app.Key("right")
	contract.CheckRTL(t, f.app, contract.PatternOptions{Items: []string{"id:font-name", "id:font-cell"}})
	contract.CheckAgentReady(t, f.app, f.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Requests"},
		Components: []contract.ComponentCheck{{
			Ref: "Requests", Kind: "waterfall",
			Actions: []string{"setValue", "clear", "expand", "collapse", "expandAll", "collapseAll", "setRange", "zoom", "pan", "fit"},
			Items:   []string{"doc", "font", "off", "img", "beacon"},
		}},
	})
	if p := f.app.Find("id:wf").Props; p.Role != core.RoleTreeGrid || p.Label != "Requests" || p.Position.RowCount != 6 {
		t.Fatalf("root role %v label %q rows %d, want a tree grid named Requests of 6 rows (the header's and 5)", p.Role, p.Label, p.Position.RowCount)
	}
	if p := f.app.Find("id:font-name").Props; p.Role != core.RoleRowHeader {
		t.Fatalf("row header role %v", p.Role)
	}
	if at := f.app.Find("id:img").Props.Position; at.RowIndex != 5 || at.PosInSet != 4 || at.SetSize != 5 {
		t.Fatalf("hero.png reports %+v, want row 5 (after the header), 4 of 5", at)
	}
	if p := f.app.Find("id:name-header").Props; p.Role != core.RoleColumnHeader {
		t.Fatalf("column header role %v", p.Role)
	}
	if p := f.app.Find("id:doc").Props; p.Label != "document" || !p.SelectionItem {
		t.Fatalf("row label %q selection item %v", p.Label, p.SelectionItem)
	}
}

func TestWaterfallKeyboard(t *testing.T) {
	f := start(t, waterfall.Root[string]{DefaultExpanded: []string{"doc"}})
	app := f.app
	if !app.Find("id:doc").Props.Focusable {
		t.Fatal("the first row is not the Tab stop")
	}
	app.Focus("id:doc")
	// Right on an expanded row enters its cells; Right and Left move
	// between them; Left on the first cell goes back to the row.
	app.Key("right")
	f.expectFocus(t, "id:doc-name", "right on an expanded row")
	app.Key("right")
	f.expectFocus(t, "id:doc-cell", "right on the row header")
	app.Key("right")
	f.expectFocus(t, "id:doc-cell", "right on the last cell")
	app.Key("home")
	f.expectFocus(t, "id:doc-name", "home on a cell")
	app.Key("end")
	f.expectFocus(t, "id:doc-cell", "end on a cell")
	// Down keeps the column.
	app.Key("down")
	f.expectFocus(t, "id:css-cell", "down from a cell")
	app.Key("left")
	app.Key("left")
	f.expectFocus(t, "id:css", "left back to the row")
	// Left on a child row goes to its parent.
	app.Key("left")
	f.expectFocus(t, "id:doc", "left on a child row")
	// Right on a collapsed branch expands it, keeping the focus.
	app.Key("down")
	app.Key("down")
	f.expectFocus(t, "id:js", "down twice")
	app.Key("right")
	f.expectFocus(t, "id:js", "expanding it")
	if !app.Find("id:js").Props.Expanded || !app.Exists("id:api") {
		t.Fatal("Right did not expand app.js")
	}
	if l := app.Find("id:api").Props.Level; l != 3 {
		t.Fatalf("api/user level %d, want 3", l)
	}
	app.Key("left")
	if app.Find("id:js").Props.Expanded {
		t.Fatal("Left did not collapse app.js")
	}
	// Disabled rows are skipped; End and Mod+Home go to the edges.
	app.Key("end")
	f.expectFocus(t, "id:beacon", "end")
	app.Key("up")
	app.Key("up")
	f.expectFocus(t, "id:font", "up past the disabled row")
	app.Key("mod+home")
	f.expectFocus(t, "id:doc", "mod+home")
	app.Key("pagedown")
	if app.Find("id:doc").Focused {
		t.Fatal("Page Down did not move")
	}
	app.Key("pageup")
	f.expectFocus(t, "id:doc", "pageup")
	// Typeahead moves to the next row whose label starts with the text.
	app.Key("h")
	f.expectFocus(t, "id:img", "typing h")
	app.Key("e")
	f.expectFocus(t, "id:img", "typing e after h")
	app.Advance(2e9)
	app.Key("s")
	f.expectFocus(t, "id:css", "typing s")
	// Enter and Space select the focused row, from the keyboard.
	app.Key("enter")
	f.expectChanges(t, "expanded [doc js] keyboard:keyboard", "expanded [doc] keyboard:keyboard", "value [css] keyboard:keyboard")
	if !app.Find("id:css").Props.Selected {
		t.Fatal("Enter did not select styles.css")
	}
	app.Key("down")
	app.Key("space")
	f.expectChanges(t, "value [js] keyboard:keyboard")
}

func TestWaterfallMultipleAndPointer(t *testing.T) {
	f := start(t, waterfall.Root[string]{Multiple: true})
	app := f.app
	if !app.Find("id:wf").Props.MultiSelectable {
		t.Fatal("a Multiple waterfall is not multiselectable")
	}
	click(app, "id:font")
	f.expectFocus(t, "id:font", "pressing it")
	click(app, "id:img-cell")
	f.expectChanges(t, "value [font] itemPress:mouse", "value [font img] itemPress:mouse")
	app.Touch("id:font-name", core.Point{X: 40, Y: 8}).Lift()
	f.expectChanges(t, "value [img] itemPress:touch")
	// A press on the Indicator expands and collapses the row.
	click(app, "id:doc-ind")
	f.expectChanges(t, "expanded [doc] triggerPress:mouse")
	if !app.Exists("id:css") {
		t.Fatal("pressing the indicator did not expand document")
	}
	app.Press("id:doc-ind")
	f.expectChanges(t, "expanded [] triggerPress:touch")
	if p := app.Find("id:off").Props; !p.Disabled {
		t.Fatal("the disabled row is not disabled")
	}
}

func TestWaterfallControlledAndCanceled(t *testing.T) {
	var value, expanded *core.Signal[[]string]
	deny := false
	var reasons []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignalFunc(cx, []string{"font"}, slices.Equal[[]string])
		expanded = core.NewSignalFunc(cx, []string(nil), slices.Equal[[]string])
		return waterfall.Root[string]{
			View:  core.View{TestID: "wf", Label: "Requests"},
			List:  core.List{Style: core.Style{Height: core.Pt(300)}},
			Items: spans,
			Value: value.Get,
			OnValueChange: func(v []string, d *primitive.Details) {
				reasons = append(reasons, d.Reason.String())
				if deny {
					d.Cancel()
					return
				}
				value.Set(v)
			},
			Expanded: expanded.Get,
			OnExpandedChange: func(v []string, d *primitive.Details) {
				if !deny {
					expanded.Set(v)
				}
			},
			Row: func(row waterfall.RowData[string]) core.Node {
				return waterfall.Row{View: core.View{TestID: row.Item.Key, Style: core.Style{Height: core.Pt(20)}}}
			},
		}
	}, contract.Desktop)
	app.Settle()
	if !app.Find("id:font").Props.Selected || !app.Find("id:font").Props.Focusable {
		t.Fatal("the controlled selection is not shown or does not hold the Tab stop")
	}
	app.Post(func() { value.Set([]string{"img"}); expanded.Set([]string{"doc"}) })
	app.Settle()
	if !app.Find("id:img").Props.Selected || app.Find("id:font").Props.Selected || !app.Exists("id:css") {
		t.Fatal("the rows do not follow the controlled value and expansion")
	}
	deny = true
	app.Press("id:css")
	app.Key("left")
	if app.Find("id:css").Props.Selected || !app.Find("id:img").Props.Selected || !app.Exists("id:css") {
		t.Fatal("a canceled change applied")
	}
	if !slices.Equal(reasons, []string{"itemPress"}) {
		t.Fatalf("reasons %q", reasons)
	}
}

func TestWaterfallSlotsStatesAndVars(t *testing.T) {
	f := start(t, waterfall.Root[string]{DefaultExpanded: []string{"doc"}, DefaultValue: []string{"css"}, DefaultRange: waterfall.Range{Start: 0, End: 1000}})
	app, probe := f.app, f.probe
	probe.CheckData(t, app, "id:wf", []string{"slot=waterfall"})
	probe.CheckData(t, app, "id:header", []string{"slot=waterfall-header-row"})
	probe.CheckData(t, app, "id:name-header", []string{"slot=waterfall-column-header"})
	probe.CheckData(t, app, "id:axis", []string{"slot=waterfall-axis"})
	probe.CheckData(t, app, "id:tick-200", []string{"slot=waterfall-tick"})
	probe.CheckData(t, app, "id:load", []string{"slot=waterfall-mark", "outside"})
	probe.CheckData(t, app, "id:doc", []string{"slot=waterfall-row", "level=1", "branch", "expanded"}, "selected", "outside")
	probe.CheckData(t, app, "id:doc-name", []string{"slot=waterfall-row-header", "level=1", "branch", "expanded"})
	probe.CheckData(t, app, "id:doc-ind", []string{"slot=waterfall-indicator", "branch", "expanded"})
	probe.CheckData(t, app, "id:css", []string{"slot=waterfall-row", "level=2", "selected"}, "branch", "expanded")
	probe.CheckData(t, app, "id:js", []string{"level=2", "branch"}, "expanded")
	probe.CheckData(t, app, "id:css-cell", []string{"slot=waterfall-cell", "selected"})
	probe.CheckData(t, app, "id:css-bar", []string{"slot=waterfall-bar", "level=2", "selected"}, "outside")
	probe.CheckData(t, app, "id:off", []string{"disabled"})
	probe.CheckData(t, app, "id:beacon", []string{"outside"})
	probe.CheckData(t, app, "id:beacon-bar", []string{"outside"})
	probe.CheckData(t, app, "id:beacon-name", nil, "outside")

	near := func(name string, want float64) {
		t.Helper()
		fn := f.vars[name]
		if fn == nil {
			t.Fatalf("%s is not provided", name)
		}
		if got := fn(); math.Abs(got-want) > 1e-9 {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
	}
	near("css:level", 2)
	near("doc:level", 1)
	near("css:start", 10)
	near("css:size", 12)
	near("tick-200", 20)
	near("mark", 150)
	ticks := waterfall.Ticks(waterfall.Range{Start: 0, End: 1000}, 5)
	if !slices.Equal(ticks, []float64{0, 200, 400, 600, 800, 1000}) {
		t.Fatalf("ticks %v", ticks)
	}
	if err := f.ctl.SetRange(waterfall.Range{Start: 1000, End: 2000}); err != nil {
		t.Fatal(err)
	}
	app.Settle()
	probe.CheckData(t, app, "id:load", []string{"slot=waterfall-mark"}, "outside")
	probe.CheckData(t, app, "id:beacon", nil, "outside")
	probe.CheckData(t, app, "id:css", []string{"outside"})
	near("mark", 50)
	near("css:start", -90)
	if !app.Exists("id:tick-1200") || app.Exists("id:tick-200") {
		t.Fatal("the ticks do not follow the Range")
	}
}

func TestWaterfallRangeFormatAndBarLabel(t *testing.T) {
	var ranges, commits []string
	f := start(t, waterfall.Root[string]{
		OnRangeChange: func(r waterfall.Range, d *primitive.Details) {
			ranges = append(ranges, fmt.Sprintf("%g-%g %s:%s", r.Start, r.End, d.Reason, d.Source))
		},
		OnRangeCommit: func(r waterfall.Range, d *primitive.Details) {
			commits = append(commits, fmt.Sprintf("%g-%g %s", r.Start, r.End, d.Reason))
		},
	})
	app := f.app
	// The zero Range is the items' extent.
	if r := f.ctl.Range(); r != (waterfall.Range{Start: 0, End: 2000}) {
		t.Fatalf("Range %v, want the extent 0-2000", r)
	}
	if got := app.Find("id:font-bar").Props.Label; got != "Start 450 ms, duration 150 ms" {
		t.Fatalf("bar label %q", got)
	}
	if !app.Exists("id:tick-1000") {
		t.Fatalf("no tick at 1 s\n%s", app.Dump())
	}
	if got := app.Find("id:tick-1000").Children[0].Props.Label; got != "" && got != "1 s" {
		t.Fatalf("tick label %q", got)
	}
	if err := f.ctl.Zoom(2); err != nil {
		t.Fatal(err)
	}
	if err := f.ctl.PanBy(100); err != nil {
		t.Fatal(err)
	}
	if err := f.ctl.ZoomBy(0.5, 600); err != nil {
		t.Fatal(err)
	}
	want := []string{"500-1500 imperative:programmatic", "600-1600 imperative:programmatic", "600-2600 imperative:programmatic"}
	if !slices.Equal(ranges, want) {
		t.Fatalf("ranges %q, want %q", ranges, want)
	}
	if len(commits) != 3 {
		t.Fatalf("commits %q", commits)
	}
	// Control and the wheel zoom the axis; the wheel alone pans it, for
	// the wheel.
	ranges = nil
	app.Wheel("id:axis", core.Point{X: 0, Y: -20}, core.Modifiers{Control: true})
	if len(ranges) == 0 || !strings.HasSuffix(ranges[len(ranges)-1], "wheel:mouse") {
		t.Fatalf("Control+wheel on the axis: %q", ranges)
	}
	if r := f.ctl.Range(); !(r.Span() < 2000) {
		t.Fatalf("Control+wheel did not zoom in: %v", r)
	}
	if err := f.ctl.Fit(); err != nil {
		t.Fatal(err)
	}
	if r := f.ctl.Range(); r != (waterfall.Range{Start: 0, End: 2000}) {
		t.Fatalf("Fit left %v", r)
	}
	// Zooming in stops at MinSpan.
	if err := f.ctl.Zoom(1e9); err != nil {
		t.Fatal(err)
	}
	if s := f.ctl.Range().Span(); math.Abs(s-0.2) > 1e-9 {
		t.Fatalf("span %v, want the minimum 0.2", s)
	}

	if got := waterfall.FormatMilliseconds(1250, "de"); got != "1,25 s" {
		t.Fatalf("FormatMilliseconds(1250, de) = %q", got)
	}
	if got := waterfall.FormatMilliseconds(42.36, "en"); got != "42.4 ms" {
		t.Fatalf("FormatMilliseconds(42.36, en) = %q", got)
	}
}

func TestWaterfallCustomFormatAndLocale(t *testing.T) {
	f := start(t, waterfall.Root[string]{
		Locale: "fr",
		Format: func(v float64, locale string) string {
			return fmt.Sprintf("%g%s", v/1000, map[string]string{"fr": " s"}[locale])
		},
		GetBarLabel: func(it waterfall.Item[string], start, duration string) string {
			return it.Label + " : début " + start + ", durée " + duration
		},
	})
	if got := f.app.Find("id:font-bar").Props.Label; got != "font.woff2 : début 0.45 s, durée 0.15 s" {
		t.Fatalf("bar label %q", got)
	}
}

func TestWaterfallAgentAndController(t *testing.T) {
	f := start(t, waterfall.Root[string]{})
	app, bridge := f.app, f.bridge
	log := contract.Changes(app, bridge)
	act := func(action string, args ...any) error {
		t.Helper()
		res := bridge.Act(context.Background(), []agent.Step{{Ref: "Requests", Action: action, Args: args}})
		app.Settle()
		if !res.OK {
			return fmt.Errorf("%s: %+v", action, res.Error)
		}
		return nil
	}
	if err := act("expand", "doc"); err != nil {
		t.Fatal(err)
	}
	if !app.Exists("id:css") {
		t.Fatal("expand did not show the children")
	}
	if err := act("setValue", "js"); err != nil {
		t.Fatal(err)
	}
	if err := act("setValue", "off"); err == nil {
		t.Fatal("selecting a disabled row succeeded")
	}
	if err := act("setValue", "nope"); err == nil {
		t.Fatal("selecting a missing row succeeded")
	}
	if err := act("setRange", 100, 300); err != nil {
		t.Fatal(err)
	}
	if err := act("pan", 50); err != nil {
		t.Fatal(err)
	}
	if err := act("zoom", 2); err != nil {
		t.Fatal(err)
	}
	if err := act("expandAll"); err != nil {
		t.Fatal(err)
	}
	if !app.Exists("id:api") {
		t.Fatal("expandAll did not expand app.js")
	}
	snap := bridge.Snapshot()
	var state map[string]any
	for _, c := range snap {
		if c.Component == "waterfall" {
			state = c.State
		}
	}
	if fmt.Sprint(state["value"]) != "[js]" || fmt.Sprint(state["range"]) != "map[end:300 start:200]" || state["rowCount"] != 8 {
		t.Fatalf("agent state %v", state)
	}
	if err := act("collapse", "doc"); err != nil {
		t.Fatal(err)
	}
	if err := act("clear"); err != nil {
		t.Fatal(err)
	}
	if err := act("fit"); err != nil {
		t.Fatal(err)
	}
	log.Expect(t,
		contract.ChangeCheck{Label: "Requests", Key: "expanded", After: "[doc]", Reason: "imperative", Source: "agent"},
		contract.ChangeCheck{Label: "Requests", Key: "value", After: "[js]", Reason: "imperative", Source: "agent"},
		contract.ChangeCheck{Label: "Requests", Key: "range", Reason: "imperative", Source: "agent"},
		contract.ChangeCheck{Label: "Requests", Key: "value", After: "[]", Reason: "imperative", Source: "agent"},
	)

	// The controller.
	if n := f.ctl.RowCount(); n != 5 {
		t.Fatalf("RowCount %d, want 5", n)
	}
	if err := f.ctl.Reveal("api"); err != nil {
		t.Fatal(err)
	}
	app.Settle()
	if i := f.ctl.RowIndex("api"); i != 3 {
		t.Fatalf("RowIndex(api) %d, want 3", i)
	}
	if r := f.rows["api"]; r.Index != 3 || r.Level != 3 || r.Position != 1 || r.Size != 1 || r.Count() != 8 {
		t.Fatalf("row data %+v", r)
	}
	if got := slices.Sorted(slices.Values(f.ctl.Expanded())); !slices.Equal(got, []string{"doc", "js"}) {
		t.Fatalf("Expanded %v", f.ctl.Expanded())
	}
	if err := f.ctl.Collapse("doc"); err != nil {
		t.Fatal(err)
	}
	if err := f.ctl.SetValue([]string{"img"}); err != nil {
		t.Fatal(err)
	}
	app.Settle()
	if !app.Find("id:img").Props.Selected || app.Exists("id:css") {
		t.Fatal("the controller's calls did not apply")
	}
	if err := f.ctl.CollapseAll(); err != nil {
		t.Fatal(err)
	}
	if err := f.ctl.ExpandAll(); err != nil {
		t.Fatal(err)
	}
	if n := f.ctl.RowCount(); n != 8 {
		t.Fatalf("RowCount after ExpandAll %d", n)
	}
	var nilCtl *waterfall.Controller[string]
	if err := nilCtl.Expand("doc"); err != primitive.ErrNotMounted {
		t.Fatalf("a nil controller: %v", err)
	}
}

func TestWaterfallReadOnlyAndDisabled(t *testing.T) {
	f := start(t, waterfall.Root[string]{ReadOnly: func() bool { return true }})
	f.app.Press("id:font")
	f.app.Key("right")
	if f.app.Find("id:font").Props.Selected {
		t.Fatal("a read-only waterfall selected a row")
	}
	f.app.Key("left")
	f.app.Key("mod+home")
	f.app.Key("right")
	if !f.app.Find("id:doc").Props.Expanded {
		t.Fatal("a read-only waterfall did not expand")
	}
	if res := f.bridge.Act(context.Background(), []agent.Step{{Ref: "Requests", Action: "setValue", Args: []any{"font"}}}); res.OK {
		t.Fatal("an agent selected in a read-only waterfall")
	}
}

func TestWaterfallVirtualizesRows(t *testing.T) {
	var items []waterfall.Item[string]
	for i := range 1000 {
		items = append(items, waterfall.Item[string]{Key: fmt.Sprint("r", i), Label: fmt.Sprint("request ", i), Start: float64(i), Duration: 10})
	}
	f := start(t, waterfall.Root[string]{Items: func() []waterfall.Item[string] { return items }})
	app := f.app
	if app.Exists("id:r900") {
		t.Fatal("a row far below the viewport is rendered")
	}
	if n := f.ctl.RowCount(); n != 1000 {
		t.Fatalf("RowCount %d", n)
	}
	app.Focus("id:r0")
	app.Key("mod+end")
	app.Settle()
	f.expectFocus(t, "id:r999", "mod+end")
	if r := f.rows["r999"]; r.Index != 999 || r.Count() != 1000 {
		t.Fatalf("row data %+v", r)
	}
	app.Key("mod+home")
	app.Settle()
	f.expectFocus(t, "id:r0", "mod+home")
	app.Key("pagedown")
	app.Settle()
	if app.Find("id:r0").Focused {
		t.Fatal("Page Down did not move")
	}
}
