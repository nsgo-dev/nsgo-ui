package form_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/combobox"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/listbox"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/otpinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/passwordinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func sized(id, text string) core.View {
	return core.View{TestID: id, Label: text, Children: []core.Node{core.Text{Content: text}}}
}

// every renders one of each value control in a form.
func every(t *testing.T) *harness {
	t.Helper()
	h := &harness{ctl: form.NewController()}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		on := core.NewSignal(cx, false)
		agree := core.NewSignal(cx, true)
		size := core.NewSignal(cx, "m")
		volume := core.NewSignal(cx, 30.0)
		track := func(name string) func(v any, d *primitive.Details) {
			return func(v any, d *primitive.Details) { h.changes = append(h.changes, name+":"+d.Reason.String()) }
		}
		var tokens []core.Node
		tokens = append(tokens, tokeninput.List{Row: func(cx *core.Scope, token func() string) core.Node {
			return tokeninput.Token{View: core.View{Children: []core.Node{core.Text{ContentFunc: token}}}}
		}}, tokeninput.Input{View: core.Input{TestID: "tags"}})
		var slots []core.Node
		for i := range 4 {
			slots = append(slots, otpinput.Slot{Index: i, View: core.Input{TestID: fmt.Sprint("code", i), Style: core.Style{Width: core.Pt(20)}}})
		}
		return form.Root{Controller: h.ctl, OnSubmit: h.onSubmit, View: core.View{Label: "Everything", Children: []core.Node{
			field.Root{Label: "Password", Required: yes, MinLength: 8, View: core.View{Children: []core.Node{
				passwordinput.Root{Name: "password", OnValueChange: func(v string, d *primitive.Details) { track("password")(v, d) },
					View: core.View{Children: []core.Node{passwordinput.Input{View: core.Input{TestID: "password"}}}}},
			}}},
			field.Root{Label: "Code", View: core.View{Children: []core.Node{
				otpinput.Root{Name: "code", Length: 4, Public: true, View: core.View{Children: slots}},
			}}},
			field.Root{Name: "tags", Label: "Tags", MinLength: 2, View: core.View{Children: []core.Node{
				tokeninput.Root{DefaultValue: []string{"go"}, View: core.View{Children: tokens}},
			}}},
			field.Root{Label: "Plan", Required: yes, View: core.View{Children: []core.Node{
				radiogroup.Root{Name: "plan", View: core.View{Children: []core.Node{
					radiogroup.Item{Value: "free", View: sized("plan-free", "Free")},
					radiogroup.Item{Value: "pro", View: sized("plan-pro", "Pro")},
				}}},
			}}},
			field.Root{Name: "view", Label: "View", View: core.View{Children: []core.Node{
				segmented.Root{DefaultValue: "list", OnValueChange: func(v string, d *primitive.Details) { track("view")(v, d) },
					View: core.View{Children: []core.Node{
						segmented.Item{Value: "list", View: sized("view-list", "List")},
						segmented.Item{Value: "grid", View: sized("view-grid", "Grid")},
					}}},
			}}},
			field.Root{Label: "Fruits", Required: yes, View: core.View{Children: []core.Node{
				listbox.Root[string]{Name: "fruits", Multiple: true, View: core.View{Children: []core.Node{
					listbox.Option[string]{Value: "apple", View: sized("apple", "Apple")},
					listbox.Option[string]{Value: "pear", View: sized("pear", "Pear")},
				}}},
			}}},
			field.Root{Name: "city", Label: "City", View: core.View{Children: []core.Node{
				combobox.Root[string]{Items: []combobox.Item[string]{{Value: "oslo", Label: "Oslo"}, {Value: "rome", Label: "Rome"}},
					DefaultValue: []string{"oslo"},
					View: core.View{Children: []core.Node{
						combobox.Input{View: core.Input{TestID: "city"}},
						combobox.Content{View: core.Overlay{Children: []core.Node{combobox.List[string]{
							Row: func(cx *core.Scope, item func() combobox.Item[string]) core.Node {
								it := item()
								return combobox.Option[string]{Value: it.Value, View: sized("city-"+it.Value, it.Label)}
							},
						}}}},
					}}},
			}}},
			field.Root{Name: "news", Label: "News", Required: yes, View: core.View{Children: []core.Node{
				nsgoui.Switch{TestID: "news", Checked: on.Get, OnChange: on.Set},
			}}},
			field.Root{Name: "terms", Label: "Terms", View: core.View{Children: []core.Node{
				nsgoui.Checkbox{TestID: "terms", Text: "I agree", Checked: agree.Get, OnChange: agree.Set},
			}}},
			field.Root{Name: "size", Label: "Size", View: core.View{Children: []core.Node{
				nsgoui.Select[string]{TestID: "size", Value: size.Get, OnChange: size.Set,
					Options: []ui.Option[string]{{Value: "s", Label: "Small"}, {Value: "m", Label: "Medium"}}},
			}}},
			field.Root{Name: "volume", Label: "Volume", Step: 10, View: core.View{Children: []core.Node{
				nsgoui.Slider{TestID: "volume", Value: volume.Get, OnChange: volume.Set, Min: 0, Max: 100, Step: 5},
			}}},
		}}}
	}, contract.Desktop)
	return h
}

func (h *harness) submitOnce(t *testing.T) bool {
	t.Helper()
	ok := false
	h.post(func() { ok = h.ctl.Submit() })
	return ok
}

func (h *harness) act(t *testing.T, ref, action string, args ...any) {
	t.Helper()
	h.post(func() {
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: ref, Action: action, Args: args}}); !res.OK {
			t.Errorf("%s %s: %+v", ref, action, res.Error)
		}
	})
}

func TestEveryValueControlTakesPart(t *testing.T) {
	h := every(t)
	app := h.app
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{RequiredLabels: []string{"Password", "Code", "Tags", "Plan", "Fruits", "News"}})

	steps := []struct {
		focus string
		fix   func()
	}{
		{"id:password", func() { app.Type("id:password", "correct horse") }},
		{"id:code1", func() { h.act(t, "Code", "setValue", "1234") }},
		{"id:tags", func() { app.Type("id:tags", "ui"); app.Submit("id:tags") }},
		{"id:plan-free", func() { app.Press("id:plan-pro") }},
		{"id:apple", func() { app.Press("id:apple"); app.Press("id:pear") }},
		{"id:news", func() { app.Press("id:news") }},
		{"id:volume-thumb", func() { h.act(t, "Volume", "setValue", 40.0) }},
	}
	app.Type("id:code0", "1")
	h.act(t, "Volume", "setValue", 35.0)
	for _, s := range steps {
		if h.submitOnce(t) {
			t.Fatalf("submitted before %s was valid", s.focus)
		}
		if !app.Find(s.focus).Focused {
			t.Fatalf("expected %s focused\n%s", s.focus, app.Dump())
		}
		s.fix()
	}
	if !h.submitOnce(t) {
		t.Fatal("every control is valid now")
	}
	v := h.submits[0].values
	want := map[string][]any{
		"password": {"correct horse"}, "code": {"1234"}, "tags": {"go", "ui"}, "plan": {"pro"}, "view": {"list"},
		"fruits": {"apple", "pear"}, "city": {"oslo"}, "news": {true}, "terms": {true}, "size": {"m"}, "volume": {40.0},
	}
	for name, w := range want {
		if got := v.All(name); !slices.Equal(got, w) {
			t.Errorf("%s = %v, want %v", name, got, w)
		}
	}
	if len(v) != 13 {
		t.Errorf("values = %v", v)
	}

	app.Press("id:view-grid")
	app.Type("id:city", "x")
	h.changes = nil
	h.post(func() { h.ctl.Reset() })
	if !slices.Contains(h.changes, "password:reset") || !slices.Contains(h.changes, "view:reset") {
		t.Fatalf("reset changes = %v", h.changes)
	}
	var values form.Values
	h.post(func() { values = h.ctl.Values() })
	for name, w := range map[string][]any{"password": {""}, "code": {""}, "tags": {"go"}, "view": {"list"}, "city": {"oslo"}, "news": {false},
		"volume": {30.0}} {
		if got := values.All(name); !slices.Equal(got, w) {
			t.Errorf("after reset %s = %v, want %v", name, got, w)
		}
	}
	if values.Has("fruits") || values.Has("plan") {
		t.Errorf("after reset values = %v", values)
	}
	if app.Find("id:city").Text != "" {
		t.Errorf("combobox input after reset = %q", app.Find("id:city").Text)
	}
}

func TestPatternsHoldInsideForms(t *testing.T) {
	h := every(t)
	contract.CheckPattern(t, h.app, contract.PatternRadioGroup, contract.PatternOptions{Items: []string{"id:plan-free", "id:plan-pro"}})
	contract.CheckRTL(t, h.app, contract.PatternOptions{Items: []string{"id:view-list", "id:view-grid"}})
}
