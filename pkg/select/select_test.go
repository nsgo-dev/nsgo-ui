package selectctl_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	selectctl "github.com/nsgo-dev/nsgo-ui/pkg/select"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func id(s string) string { return "id:" + s }

var fruit = []selectctl.Option[string]{
	{Value: "apple", Label: "Apple", Group: "Pome"},
	{Value: "pear", Label: "Pear", Group: "Pome", Disabled: true},
	{Value: "plum", Label: "Plum", Group: "Stone"},
	{Value: "peach", Label: "Peach", Group: "Stone"},
	{Value: "cherry", Label: "Cherry", Group: "Stone"},
}

var desktop = nsgotest.Environment(core.Environment{Locale: "en-US", OS: core.OSMacOS, Idiom: core.IdiomDesktop})

type opts struct {
	probe  *contract.DataProbe
	search bool
	extra  []core.Node
}

// fill gives r the fruit, the label "Fruit" and every part, each named
// by its TestID.
func fill(r selectctl.Root[string], o opts) selectctl.Root[string] {
	bind := func(v core.View) core.View {
		if o.probe != nil {
			return o.probe.Bind(v)
		}
		return v
	}
	if r.Items == nil && r.ItemsFunc == nil {
		r.Items = fruit
	}
	r.View.TestID = "root"
	r.View = bind(r.View)
	content := []core.Node{}
	if o.search {
		content = append(content, selectctl.Input{View: core.Input{TestID: "search"}})
	}
	if r.Multiple {
		content = append(content, selectctl.SelectAll{View: bind(core.View{TestID: "all", Children: []core.Node{core.Text{Content: "All"}}})})
	}
	content = append(content,
		selectctl.Arrow{View: bind(core.View{TestID: "arrow", Style: core.Style{Width: core.Pt(10), Height: core.Pt(5)}})},
		selectctl.List{View: bind(core.View{TestID: "list"}), Item: func(cx *core.Scope) core.Node {
			it := selectctl.ItemOf[string](cx)
			v := core.Untracked(cx, it).Value
			return selectctl.Item{View: bind(core.View{TestID: "row-" + v, Style: core.Style{Height: core.Pt(24)}, Children: []core.Node{
				selectctl.ItemText{},
				selectctl.ItemIndicator{View: bind(core.View{TestID: "mark-" + v})},
			}})}
		}, Group: func(cx *core.Scope) core.Node {
			title := core.Untracked(cx, selectctl.GroupOf(cx))
			return selectctl.Group{View: bind(core.View{TestID: "group-" + title})}
		}},
		selectctl.Separator{View: bind(core.View{TestID: "sep"})},
		selectctl.Empty{View: bind(core.View{TestID: "empty", Children: []core.Node{core.Text{Content: "No fruit"}}})},
		selectctl.Status{View: bind(core.View{TestID: "status"})},
	)
	content = append(content, o.extra...)
	r.View.Children = append([]core.Node{
		selectctl.Label{View: bind(core.View{TestID: "label", Children: []core.Node{core.Text{Content: "Fruit"}}})},
		selectctl.Trigger{View: bind(core.View{TestID: "trigger", Style: core.Style{Width: core.Pt(160), Height: core.Pt(30)}, Children: []core.Node{
			selectctl.Value{Text: core.Text{TestID: "value"}, Placeholder: "Pick a fruit"},
			selectctl.ValueIcon{View: bind(core.View{TestID: "icon"})},
		}})},
		selectctl.Clear{View: bind(core.View{TestID: "clear", Label: "Clear fruit", Children: []core.Node{core.Text{Content: "×"}}})},
		selectctl.Content{View: bind(core.View{TestID: "content", Children: content})},
	}, r.View.Children...)
	if r.View.Label == "" {
		r.View.Label = "Fruit"
	}
	return r
}

func start(t *testing.T, r selectctl.Root[string], o opts) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(*core.Scope) core.Node {
		return core.View{Children: []core.Node{fill(r, o), core.View{TestID: "outside", OnPress: func(core.PressEvent) {},
			Children: []core.Node{core.Text{Content: "Outside"}}}}}
	}, desktop)
}

type change struct{ value, reason string }

func recorder(log *[]change) func([]string, *primitive.Details) {
	return func(v []string, d *primitive.Details) {
		*log = append(*log, change{strings.Join(v, ","), d.Reason.String() + "/" + d.Source.String()})
	}
}

func last(t *testing.T, log []change) change {
	t.Helper()
	if len(log) == 0 {
		t.Fatal("no change")
	}
	return log[len(log)-1]
}

func TestPattern(t *testing.T) {
	var log []change
	app := start(t, selectctl.Root[string]{OnValueChange: recorder(&log)}, opts{})
	contract.CheckPattern(t, app, contract.PatternSelect, contract.PatternOptions{
		Trigger: id("trigger"), Content: id("content"),
		Items:    []string{id("row-apple"), id("row-pear"), id("row-plum")},
		Disabled: []string{id("row-pear")},
	})
	contract.CheckPattern(t, app, contract.PatternCombobox, contract.PatternOptions{
		Trigger: id("trigger"), Content: id("content"),
		Items:    []string{id("row-apple"), id("row-pear"), id("row-plum")},
		Disabled: []string{id("row-pear")},
	})
}

func TestKeyboardPointerAndReasons(t *testing.T) {
	var log []change
	app := start(t, selectctl.Root[string]{OnValueChange: recorder(&log)}, opts{})
	if got := app.Find(id("value")).Text; got != "Pick a fruit" {
		t.Fatalf("value shows %q", got)
	}
	app.Press(id("trigger"))
	app.Press(id("row-plum"))
	if got := last(t, log); got.value != "plum" || got.reason != "itemPress/touch" {
		t.Fatalf("press: %v", got)
	}
	if app.Exists(id("content")) {
		t.Fatal("a choice left the list open")
	}
	if got := app.Find(id("value")).Text; got != "Plum" {
		t.Fatalf("value shows %q", got)
	}
	if !app.Find(id("trigger")).Focused {
		t.Fatal("the focus did not go back to the trigger")
	}
	app.Key("down")
	app.Key("down")
	app.Key("enter")
	if got := last(t, log); got.value != "peach" || got.reason != "keyboard/keyboard" {
		t.Fatalf("Return: %v", got)
	}
	// Typeahead on the closed trigger chooses.
	app.Focus(id("trigger"))
	app.Key("c")
	if got := last(t, log); got.value != "cherry" || got.reason != "typeahead/keyboard" {
		t.Fatalf("typeahead: %v", got)
	}
	if app.Exists(id("content")) {
		t.Fatal("typeahead opened the list")
	}
	app.Press(id("clear"))
	if got := last(t, log); got.value != "" || !strings.HasPrefix(got.reason, "clearPress/") {
		t.Fatalf("clear: %v", got)
	}
	// Escape and a press outside close it without a choice.
	n := len(log)
	app.Press(id("trigger"))
	app.Key("escape")
	if app.Exists(id("content")) || len(log) != n {
		t.Fatal("Escape did not close the list, or chose")
	}
	app.Press(id("trigger"))
	app.Press(id("outside"))
	if app.Exists(id("content")) || len(log) != n {
		t.Fatal("a press outside did not close the list, or chose")
	}
}

func TestPressDragRelease(t *testing.T) {
	var log []change
	app := start(t, selectctl.Root[string]{NoItemAlign: true, OnValueChange: recorder(&log)}, opts{})
	app.MouseDown(id("trigger"), core.MouseButtonLeft)
	if !app.Exists(id("row-plum")) {
		t.Fatal("the button going down did not open the list")
	}
	app.Hover(id("row-plum"))
	app.MouseUp(id("row-plum"), core.MouseButtonLeft)
	if got := last(t, log); got.value != "plum" || got.reason != "itemPress/mouse" {
		t.Fatalf("release on a row: %v", got)
	}
	if app.Exists(id("row-plum")) {
		t.Fatal("the release left the list open")
	}
}

func TestControlledCancelAndMultiple(t *testing.T) {
	var value []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v := core.NewSignalFunc(cx, []string{"apple"}, slices.Equal)
		return fill(selectctl.Root[string]{Value: v.Get,
			OnValueChange: func(next []string, d *primitive.Details) {
				if slices.Contains(next, "cherry") {
					d.Cancel()
					return
				}
				value = next
				v.Set(next)
			}}, opts{})
	}, desktop)
	app.Press(id("trigger"))
	app.Press(id("row-cherry"))
	if got := app.Find(id("value")).Text; got != "Apple" {
		t.Fatalf("a canceled choice shows %q", got)
	}
	app.Press(id("trigger"))
	app.Press(id("row-plum"))
	if got := app.Find(id("value")).Text; got != "Plum" || !slices.Equal(value, []string{"plum"}) {
		t.Fatalf("controlled: %q %v", got, value)
	}

	var log []change
	app = start(t, selectctl.Root[string]{Multiple: true, OnValueChange: recorder(&log)}, opts{})
	app.Press(id("trigger"))
	app.Press(id("row-plum"))
	app.Press(id("row-apple"))
	if !app.Exists(id("content")) {
		t.Fatal("a choice of several closed the list")
	}
	if got := last(t, log); got.value != "plum,apple" {
		t.Fatalf("multiple: %v", got)
	}
	app.Press(id("all"))
	if got := last(t, log); got.value != "plum,apple,peach,cherry" || !strings.HasPrefix(got.reason, "selectAll/") {
		t.Fatalf("select all: %v", got)
	}
	app.Press(id("all"))
	if got := last(t, log); got.value != "" {
		t.Fatalf("clear all: %v", got)
	}
}

func TestMaxLabels(t *testing.T) {
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return selectctl.Root[string]{Items: fruit, Multiple: true, DefaultValue: []string{"apple", "plum", "peach"}, View: core.View{Label: "Fruit", Children: []core.Node{
			selectctl.Trigger{View: core.View{TestID: "trigger", Children: []core.Node{
				selectctl.Value{Text: core.Text{TestID: "value"}, MaxLabels: 1},
			}}},
		}}}
	}, desktop)
	if got := app.Find(id("value")).Text; got != "Apple +2" {
		t.Fatalf("value shows %q", got)
	}
	if got := app.Find(id("trigger")).Props.Value.Text; got != "Apple, Plum, Peach" {
		t.Fatalf("the trigger's value is %q", got)
	}
}

func TestSearchAsyncAndEmpty(t *testing.T) {
	var load int
	var failed error
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		busy := core.NewSignal(cx, true)
		items := core.NewSignalFunc[[]selectctl.Option[string]](cx, nil, slices.Equal)
		return core.View{Children: []core.Node{
			fill(selectctl.Root[string]{
				ItemsFunc:    items.Get,
				Loading:      busy.Get,
				Error:        func() error { return failed },
				OnLoadMore:   func() { load++ },
				DefaultValue: []string{"kiwi"},
				ValueLabel:   func(k string) string { return strings.ToUpper(k[:1]) + k[1:] },
			}, opts{search: true}),
			core.View{TestID: "load", Style: core.Style{Height: core.Pt(10)}, OnPress: func(core.PressEvent) { items.Set(fruit); busy.Set(false) }},
		}}
	}, desktop)
	if got := app.Find(id("value")).Text; got != "Kiwi" {
		t.Fatalf("a value no item has shows %q", got)
	}
	app.Press(id("trigger"))
	if !app.Exists(id("status")) || app.Exists(id("empty")) {
		t.Fatal("loading items show no status, or show empty")
	}
	app.Press(id("load"))
	app.Press(id("trigger"))
	if app.Exists(id("status")) || !app.Exists(id("row-apple")) {
		t.Fatal("loaded items did not show")
	}
	app.Type(id("search"), "ch")
	if app.Exists(id("row-apple")) || !app.Exists(id("row-peach")) || !app.Exists(id("row-cherry")) {
		t.Fatal("the search did not filter the rows")
	}
	app.Type(id("search"), "zz")
	if !app.Exists(id("empty")) {
		t.Fatal("no match shows no Empty")
	}
}

func TestSlotsAndStates(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return fill(selectctl.Root[string]{NoItemAlign: true}, opts{probe: probe})
	}, desktop)
	app.Settle()
	probe.CheckData(t, app, id("root"), []string{"slot=select", "closed", "placeholder"}, "open", "filled")
	probe.CheckData(t, app, id("label"), []string{"slot=select-label"})
	probe.CheckData(t, app, id("trigger"), []string{"slot=select-trigger", "placeholder"}, "popup-open")
	probe.CheckData(t, app, id("icon"), []string{"slot=select-value-icon"})
	app.Press(id("trigger"))
	app.Settle()
	probe.CheckData(t, app, id("trigger"), []string{"popup-open"})
	probe.CheckData(t, app, id("icon"), []string{"popup-open"})
	probe.CheckData(t, app, id("content"), []string{"slot=select-content", "open", "side=bottom", "align=start"})
	probe.CheckData(t, app, id("list"), []string{"slot=select-list"})
	probe.CheckData(t, app, id("group-Pome"), []string{"slot=select-group"})
	probe.CheckData(t, app, id("arrow"), []string{"slot=select-arrow", "side=bottom"})
	probe.CheckData(t, app, id("sep"), []string{"slot=select-separator"})
	probe.CheckData(t, app, id("row-pear"), []string{"slot=select-item", "disabled"})
	app.Key("down")
	probe.CheckData(t, app, id("row-apple"), []string{"highlighted"})
	app.Press(id("row-plum"))
	probe.CheckData(t, app, id("root"), []string{"filled"}, "placeholder")
	app.Press(id("trigger"))
	probe.CheckData(t, app, id("row-plum"), []string{"selected"})
	probe.CheckData(t, app, id("mark-plum"), []string{"slot=select-item-indicator"})
	if app.Exists(id("mark-apple")) {
		t.Fatal("an item not chosen shows its indicator")
	}
}

func TestRTL(t *testing.T) {
	app := start(t, selectctl.Root[string]{NoItemAlign: true}, opts{})
	app.Press(id("trigger"))
	contract.CheckRTL(t, app, contract.PatternOptions{Trigger: id("trigger"), Content: id("content"), LayoutOnly: true})
}

func TestFormAgentAndController(t *testing.T) {
	var values primitive.FormValues
	var bridge *agent.Bridge
	ctrl := primitive.NewStateController[[]string]()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return form.Root{OnSubmit: func(v primitive.FormValues, _ *primitive.Details) { values = v }, View: core.View{Label: "Order", Children: []core.Node{
			fill(selectctl.Root[string]{Name: "fruit", Controller: ctrl, DefaultValue: []string{"apple"}}, opts{}),
			form.Submit{View: core.View{TestID: "submit", Children: []core.Node{core.Text{Content: "Submit"}}}},
		}}}
	}, desktop)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Fruit"},
		Components: []contract.ComponentCheck{{
			Ref: "Fruit", Kind: "select", Actions: []string{"setValue", "toggle", "clear", "open", "close", "setOpen"},
			State: map[string]any{"value": "apple", "open": false, "multiple": false},
		}},
	})
	log := contract.Changes(app, bridge)
	act := func(steps ...agent.Step) agent.ActResult {
		var res agent.ActResult
		app.Post(func() { res = bridge.Act(context.Background(), steps) })
		app.Settle()
		return res
	}
	if res := act(agent.Step{Ref: "Fruit", Action: "setValue", Args: []any{"Plum"}}); !res.OK {
		t.Fatalf("setValue: %+v", res)
	}
	log.Expect(t, contract.ChangeCheck{Label: "Fruit", Key: "value", After: "plum", Reason: "imperative", Source: "agent"})
	if res := act(agent.Step{Ref: "Fruit", Action: "setValue", Args: []any{"Pear"}}); res.OK {
		t.Fatal("an agent chose a disabled item")
	}
	if got := app.Find(id("value")).Text; got != "Plum" {
		t.Fatalf("value shows %q", got)
	}
	app.Press(id("submit"))
	if values.String("fruit") != "plum" {
		t.Fatalf("submitted %+v", values)
	}
	app.Post(func() {
		if err := ctrl.SetValue([]string{"cherry"}); err != nil {
			t.Fatal(err)
		}
	})
	app.Settle()
	if got := app.Find(id("value")).Text; got != "Cherry" {
		t.Fatalf("the controller's value shows %q", got)
	}
	if res := act(agent.Step{Ref: "Fruit", Action: "open"}); !res.OK || !app.Exists(id("content")) {
		t.Fatalf("open: %+v", res)
	}
}

func TestReadOnlyAndSheet(t *testing.T) {
	var log []change
	app := start(t, selectctl.Root[string]{ReadOnly: func() bool { return true }, OnValueChange: recorder(&log)}, opts{})
	app.Press(id("trigger"))
	if app.Exists(id("content")) {
		t.Fatal("a read-only select opened")
	}
	app.Focus(id("trigger"))
	app.Key("c")
	if len(log) != 0 {
		t.Fatalf("a read-only select changed: %v", log)
	}
	if app.Exists(id("clear")) {
		t.Fatal("a read-only select shows Clear")
	}

	var probe *contract.DataProbe
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return fill(selectctl.Root[string]{Presentation: behavior.PresentSheet}, opts{probe: probe})
	}, desktop)
	app.Press(id("trigger"))
	probe.CheckData(t, app, id("content"), []string{"presentation=sheet", "open"})
}

// windowFrame is v's frame in the window.
func windowFrame(v *nsgotest.View) core.Bounds {
	b := v.Frame
	for p := v.Parent; p != nil; p = p.Parent {
		b.Origin.X += p.Frame.Origin.X
		b.Origin.Y += p.Frame.Origin.Y
	}
	return b
}

func TestPlacement(t *testing.T) {
	for _, itemAlign := range []bool{false, true} {
		app := nsgotest.Start(t, func(*core.Scope) core.Node {
			return core.View{Children: []core.Node{
				core.View{Style: core.Style{Height: core.Pt(300)}},
				fill(selectctl.Root[string]{NoItemAlign: !itemAlign, DefaultValue: []string{"plum"}}, opts{}),
			}}
		}, desktop)
		app.Press(id("trigger"))
		app.Settle()
		trigger, content, row := windowFrame(app.Find(id("trigger"))), windowFrame(app.Find(id("content"))), windowFrame(app.Find(id("row-plum")))
		if content.Size.Width != trigger.Size.Width {
			t.Errorf("the popup is %v wide, the trigger %v", content.Size.Width, trigger.Size.Width)
		}
		if !itemAlign {
			if content.Origin.Y != trigger.Origin.Y+trigger.Size.Height {
				t.Errorf("the popup at y %v is not below the trigger ending at %v", content.Origin.Y, trigger.Origin.Y+trigger.Size.Height)
			}
			continue
		}
		if mid, want := row.Origin.Y+row.Size.Height/2, trigger.Origin.Y+trigger.Size.Height/2; mid < want-1 || mid > want+1 {
			t.Errorf("the chosen row's middle is at y %v, the trigger's at %v", mid, want)
		}
	}
}

func TestOpenListKeys(t *testing.T) {
	var log []change
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return fill(selectctl.Root[string]{NoItemAlign: true, OnValueChange: recorder(&log)}, opts{probe: probe})
	}, desktop)
	app.Focus(id("trigger"))
	app.Key("up")
	probe.CheckData(t, app, id("row-cherry"), []string{"highlighted"})
	app.Key("home")
	probe.CheckData(t, app, id("row-apple"), []string{"highlighted"})
	// Letters jump the highlight in a list without a search field, past
	// the disabled Pear.
	app.Key("p")
	probe.CheckData(t, app, id("row-plum"), []string{"highlighted"})
	app.Key("space")
	if got := last(t, log); got.value != "plum" || got.reason != "keyboard/keyboard" {
		t.Fatalf("Space: %v", got)
	}
}

func TestFocusRestoresOnceOnClose(t *testing.T) {
	var (
		open    *core.Signal[bool]
		focuses int
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			selectctl.Root[string]{
				Items:        fruit,
				Open:         open.Get,
				OnOpenChange: func(v bool, _ *primitive.Details) { open.Set(v) },
				View: core.View{Label: "Fruit", Children: []core.Node{
					selectctl.Trigger{View: core.View{
						TestID:  "trigger",
						Style:   core.Style{Width: core.Pt(160), Height: core.Pt(30)},
						OnFocus: func() { focuses++ },
						Children: []core.Node{
							selectctl.Value{Text: core.Text{TestID: "value"}, Placeholder: "Pick a fruit"},
						},
					}},
					selectctl.Content{View: core.View{TestID: "content", Children: []core.Node{
						selectctl.Input{View: core.Input{TestID: "search"}},
						selectctl.List{Item: func(cx *core.Scope) core.Node {
							v := core.Untracked(cx, selectctl.ItemOf[string](cx)).Value
							return selectctl.Item{View: core.View{TestID: "row-" + v, Style: core.Style{Height: core.Pt(24)}}}
						}},
					}}},
				}},
			},
			core.View{TestID: "outside", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "Outside"}}},
		}}
	}, desktop)

	openByKeyboard := func() {
		app.Focus(id("trigger"))
		app.Key("down")
		if !app.Find(id("search")).Focused {
			t.Fatal("opening searchable select by keyboard did not focus search input")
		}
		focuses = 0
	}

	// 1. Escape closes and returns focus to trigger cleanly once.
	openByKeyboard()
	app.Key("escape")
	if app.Exists(id("content")) || !app.Find(id("trigger")).Focused {
		t.Fatalf("escape close: open=%v focused=%v", app.Exists(id("content")), app.Find(id("trigger")).Focused)
	}
	if focuses != 1 {
		t.Fatalf("escape close fired trigger OnFocus %d times, want 1", focuses)
	}

	// 2. Selecting an item closes and returns focus cleanly once.
	openByKeyboard()
	app.Press(id("row-plum"))
	if app.Exists(id("content")) || !app.Find(id("trigger")).Focused {
		t.Fatalf("item select close: open=%v focused=%v", app.Exists(id("content")), app.Find(id("trigger")).Focused)
	}
	if focuses != 1 {
		t.Fatalf("item select close fired trigger OnFocus %d times, want 1", focuses)
	}

	// 3. Toggling the trigger closes and returns focus cleanly once.
	openByKeyboard()
	app.Press(id("trigger"))
	if app.Exists(id("content")) || !app.Find(id("trigger")).Focused {
		t.Fatalf("trigger toggle close: open=%v focused=%v", app.Exists(id("content")), app.Find(id("trigger")).Focused)
	}
	if focuses != 1 {
		t.Fatalf("trigger toggle close fired trigger OnFocus %d times, want 1", focuses)
	}

	// 4. Outside press closes without pulling focus back to trigger.
	openByKeyboard()
	app.Press(id("outside"))
	if app.Exists(id("content")) {
		t.Fatal("outside press did not close select")
	}
	if app.Find(id("trigger")).Focused || focuses != 0 {
		t.Fatalf("outside press restored focus to trigger: focused=%v focuses=%d", app.Find(id("trigger")).Focused, focuses)
	}
}
