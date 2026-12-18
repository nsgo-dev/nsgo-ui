package form_test

import (
	"context"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func yes() bool { return true }

type submit struct {
	values form.Values
	reason string
	source agent.ChangeSource
}

type harness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	ctl     *form.Controller
	submits []submit
	resets  int
	changes []string
}

func (h *harness) post(fn func()) {
	h.app.Post(fn)
	h.app.Settle()
}

func (h *harness) onSubmit(v form.Values, d *primitive.Details) {
	h.submits = append(h.submits, submit{values: v, reason: d.Reason.String(), source: d.Source})
}

// account is a form with a required email, a ranged number and a custom
// validated username.
func account(t *testing.T) *harness {
	t.Helper()
	h := &harness{ctl: form.NewController()}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		seats := core.NewSignal(cx, 8.0)
		return form.Root{
			Controller: h.ctl,
			OnSubmit:   h.onSubmit,
			OnReset:    func(*primitive.Details) { h.resets++ },
			View: core.View{Label: "Account", TestID: "form", Children: []core.Node{
				field.Root{Name: "email", Label: "Email", Type: "email", Required: yes,
					View: core.View{TestID: "email-field", Children: []core.Node{
						field.Label{View: core.View{TestID: "email-label"}},
						nsgoui.Input{TestID: "email"},
						field.Error{Match: form.ValueMissing, View: core.View{TestID: "email-missing", Children: []core.Node{core.Text{Content: "Enter an email"}}}},
						field.Error{Match: form.TypeMismatch, View: core.View{TestID: "email-type", Children: []core.Node{core.Text{Content: "Not an email"}}}},
					}}},
				field.Root{Label: "Seats", Max: 5,
					View: core.View{Children: []core.Node{
						numberinput.Root{Name: "seats", Min: 1, Max: 10,
							Value: seats.Get,
							OnValueChange: func(v float64, d *primitive.Details) {
								h.changes = append(h.changes, "seats:"+d.Reason.String())
								seats.Set(v)
							},
							View: core.View{Children: []core.Node{numberinput.Input{View: core.Input{TestID: "seats"}}}}},
						field.Error{View: core.View{TestID: "seats-error"}},
					}}},
				field.Root{Name: "username", Label: "Username",
					Validate: func(v any, all form.Values) string {
						if v == "admin" {
							return "That name is taken"
						}
						return ""
					},
					View: core.View{Children: []core.Node{
						nsgoui.Input{TestID: "username", DefaultValue: "admin"},
						field.Error{View: core.View{TestID: "username-error"}},
					}}},
				form.Submit{View: core.View{TestID: "submit", Label: "Create", Children: []core.Node{core.Text{Content: "Create"}}}},
				form.ResetButton{View: core.View{TestID: "reset", Label: "Reset", Children: []core.Node{core.Text{Content: "Reset"}}}},
			}},
		}
	}, contract.Desktop)
	return h
}

// capture records the field context it is rendered in.
type capture struct{ f **primitive.FieldContext }

func (c capture) Render(cx *core.Scope) core.Node {
	*c.f = primitive.FieldOf(cx)
	return nil
}

func textOf(v *nsgotest.View) string {
	if v == nil || len(v.Children) == 0 {
		return ""
	}
	return v.Children[0].Text
}

func TestSubmitBlocksFocusesFirstInvalidAndResets(t *testing.T) {
	h := account(t)
	app := h.app
	if app.Exists("id:email-missing") || app.Find("id:email").Props.Invalid {
		t.Fatal("errors show only after a submit attempt")
	}
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{RequiredLabels: []string{"Account", "Email", "Seats", "Username"}})

	app.Press("id:submit")
	if len(h.submits) != 0 {
		t.Fatal("an invalid form must not submit")
	}
	if !app.Find("id:email").Focused {
		t.Fatal("a failed submit focuses the first invalid control")
	}
	if !app.Exists("id:email-missing") || app.Exists("id:email-type") || !app.Find("id:email").Props.Invalid {
		t.Fatal("the email shows its missing value")
	}
	if textOf(app.Find("id:seats-error")) != "" || !app.Exists("id:seats-error") || !app.Find("id:seats").Props.Invalid {
		t.Fatal("the seats show invalid (rangeOverflow) without a message")
	}
	if textOf(app.Find("id:username-error")) != "That name is taken" {
		t.Fatalf("custom error = %q", textOf(app.Find("id:username-error")))
	}

	// The errors update as the values change.
	app.Type("id:email", "someone")
	if app.Exists("id:email-missing") || !app.Exists("id:email-type") {
		t.Fatal("typing replaces valueMissing with typeMismatch")
	}
	app.Type("id:email", "@example.com")
	if app.Exists("id:email-type") || app.Find("id:email").Props.Invalid {
		t.Fatal("a valid address clears the error")
	}

	app.Press("id:submit")
	if len(h.submits) != 0 || !app.Find("id:seats").Focused {
		t.Fatal("the next invalid control takes the focus")
	}
	app.Clear("id:seats")
	app.Type("id:seats", "3")
	app.Submit("id:seats") // Enter commits and submits; username still fails
	if len(h.submits) != 0 || !app.Find("id:username").Focused || app.Exists("id:seats-error") {
		t.Fatalf("seats fixed, username blocks: submits %v", h.submits)
	}
	app.Clear("id:username")
	app.Type("id:username", "ada")
	app.Submit("id:username")
	if len(h.submits) != 1 {
		t.Fatal("a valid form submits on Enter")
	}
	s := h.submits[0]
	if s.reason != "submit" || s.source != agent.SourceKeyboard {
		t.Fatalf("submit details = %+v", s)
	}
	if s.values.String("email") != "someone@example.com" || s.values.Get("seats") != 3.0 || s.values.String("username") != "ada" || len(s.values) != 3 {
		t.Fatalf("values = %+v", s.values)
	}

	h.changes = nil
	app.Press("id:reset")
	if h.resets != 1 || !slices.Equal(h.changes, []string{"seats:reset"}) {
		t.Fatalf("resets %d changes %v", h.resets, h.changes)
	}
	if app.Find("id:email").Text != "" || app.Find("id:seats").Text != "8" || app.Find("id:username").Text != "admin" {
		t.Fatal("reset puts the defaults back")
	}
	if app.Exists("id:email-missing") || app.Exists("id:seats-error") || app.Exists("id:username-error") {
		t.Fatal("reset hides the errors until the next submit")
	}
	h.changes = nil
	app.Press("id:reset")
	if len(h.changes) != 0 {
		t.Fatalf("a reset of default values reports nothing: %v", h.changes)
	}
}

func TestSubmitSourcesControllerAndAgent(t *testing.T) {
	h := &harness{ctl: form.NewController()}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return form.Root{Controller: h.ctl, OnSubmit: h.onSubmit,
			View: core.View{Label: "Search", Children: []core.Node{
				field.Root{Name: "q", Label: "Query", Required: yes, View: core.View{Children: []core.Node{nsgoui.Input{TestID: "q"}}}},
				form.Submit{View: core.View{TestID: "go", Label: "Go", Children: []core.Node{core.Text{Content: "Go"}}}},
			}}}
	}, contract.Desktop)
	app := h.app

	h.post(func() {
		res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Search", Action: "submit"}})
		if res.OK || !strings.Contains(res.Error.Message, "Query (valueMissing)") {
			t.Errorf("agent submit of an invalid form: %+v", res.Error)
		}
		res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Search", Action: "validate"}})
		if !res.OK {
			t.Errorf("validate: %+v", res)
		}
		if got := h.ctl.Validate(); len(got) != 1 || !got["q"].Has(form.ValueMissing) {
			t.Errorf("controller validate = %v", got)
		}
	})
	h.post(func() {
		for _, c := range h.bridge.Snapshot() {
			if c.Label == "Query" && (c.State["invalid"] != true || !slices.Equal(c.State["validity"].([]string), []string{"valueMissing"})) {
				t.Errorf("query state = %v", c.State)
			}
		}
	})
	app.Type("id:q", "nsgo")
	app.MouseDown("id:go", core.MouseButtonLeft)
	app.Press("id:go")
	app.MouseUp("id:go", core.MouseButtonLeft)
	app.Touch("id:go", core.Point{X: 2, Y: 2}).Lift()
	h.post(func() {
		if !h.ctl.Submit() {
			t.Error("controller submit")
		}
		h.bridge.Act(context.Background(), []agent.Step{{Ref: "Search", Action: "submit"}})
	})
	var got []agent.ChangeSource
	for _, s := range h.submits {
		got = append(got, s.source)
		if s.values.String("q") != "nsgo" {
			t.Errorf("values = %v", s.values)
		}
	}
	want := []agent.ChangeSource{agent.SourceMouse, agent.SourceTouch, agent.SourceProgrammatic, agent.SourceAgent}
	if !slices.Equal(got, want) {
		t.Fatalf("sources = %v, want %v", got, want)
	}
}

func TestDisabledReadOnlyAndMultipleValues(t *testing.T) {
	h := &harness{ctl: form.NewController()}
	var setOff *core.Signal[bool]
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		setOff = core.NewSignal(cx, false)
		return form.Root{Controller: h.ctl, OnSubmit: h.onSubmit, View: core.View{Children: []core.Node{
			field.Root{Name: "a", Label: "A", Disabled: yes, Required: yes, View: core.View{Children: []core.Node{nsgoui.Input{DefaultValue: "x"}}}},
			field.Root{Name: "b", Label: "B", ReadOnly: yes, View: core.View{Children: []core.Node{nsgoui.Input{DefaultValue: "y"}}}},
			field.Root{Name: "n", Label: "N", View: core.View{Children: []core.Node{
				numberinput.Root{DefaultValue: math.NaN(), View: core.View{Children: []core.Node{numberinput.Input{}}}},
			}}},
			field.FieldSet{Label: "Shipping", Disabled: setOff.Get, View: core.View{TestID: "set", Children: []core.Node{
				field.Legend{View: core.View{TestID: "legend"}},
				field.Root{Name: "city", Label: "City", Required: yes, View: core.View{Children: []core.Node{nsgoui.Input{TestID: "city", DefaultValue: "Oslo"}}}},
				nsgoui.Checkbox{TestID: "gift", Label: "Gift", Checked: yes},
			}}},
			field.Root{Name: "tags", Label: "Tags", MinLength: 2, View: core.View{Children: []core.Node{
				field.Control{Value: func() any { return []string{"go", "ui"} }, View: core.View{TestID: "tags"}},
			}}},
			form.Submit{View: core.View{TestID: "submit", Label: "Save", Children: []core.Node{core.Text{Content: "Save"}}}},
		}}}
	}, contract.Desktop)
	app := h.app
	if textOf(app.Find("id:legend")) != "Shipping" || app.Find("id:set").Props.Role != core.RoleGroup || app.Find("id:set").Props.Label != "Shipping" {
		t.Fatalf("fieldset props = %+v", app.Find("id:set").Props)
	}
	app.Press("id:submit")
	if len(h.submits) != 1 {
		t.Fatal("the disabled required field does not block")
	}
	v := h.submits[0].values
	if v.Has("a") || v.String("b") != "y" || v.Has("n") || v.String("city") != "Oslo" || !slices.Equal(v.All("tags"), []any{"go", "ui"}) {
		t.Fatalf("values = %+v", v)
	}
	h.post(func() { setOff.Set(true) })
	if !app.Find("id:city").Props.Disabled || !app.Find("id:gift").Props.Disabled {
		t.Fatal("a disabled fieldset disables its controls")
	}
	app.Press("id:submit")
	if v := h.submits[1].values; v.Has("city") || len(v) != 3 {
		t.Fatalf("a disabled fieldset submits nothing: %+v", v)
	}
}

func TestServerErrorsAndFieldStates(t *testing.T) {
	h := &harness{ctl: form.NewController()}
	var (
		user, colorField *primitive.FieldContext
		errs             *core.Signal[map[string]string]
		forced           *core.Signal[bool]
		color            *core.Signal[any]
	)
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		errs = core.NewSignalFunc(cx, map[string]string(nil), func(a, b map[string]string) bool { return false })
		forced = core.NewSignal(cx, false)
		color = core.NewSignal[any](cx, "red")
		return form.Root{Controller: h.ctl, OnSubmit: h.onSubmit, Errors: errs.Get, View: core.View{Children: []core.Node{
			field.Root{Name: "user", Label: "User", Required: yes, Pattern: regexp.MustCompile(`[a-z]+`),
				View: core.View{TestID: "user-field", Children: []core.Node{
					field.Label{View: core.View{TestID: "user-label"}},
					capture{&user},
					nsgoui.Input{TestID: "user"},
					field.Error{View: core.View{TestID: "user-error"}},
				}}},
			field.Root{Name: "color", Label: "Color", Invalid: forced.Get,
				View: core.View{TestID: "color-field", Children: []core.Node{
					field.Label{},
					capture{&colorField},
					field.Group{View: core.View{TestID: "group", Children: []core.Node{
						field.Control{Value: color.Get, OnValueChange: func(v any, d *primitive.Details) {
							h.changes = append(h.changes, "color:"+d.Reason.String())
							color.Set(v)
						}, View: core.View{TestID: "color", Focusable: yes, Style: core.Style{Height: core.Pt(20)}}},
					}}},
					field.Error{View: core.View{TestID: "color-error"}, Match: ""},
				}}},
		}}}
	}, contract.Desktop)
	app := h.app
	states := func(f **primitive.FieldContext) core.PartStates {
		var ps core.PartStates
		h.post(func() { ps = (*f).PartStates() })
		return ps
	}
	data := func(f **primitive.FieldContext) []string { return states(f).Data }
	if d := data(&user); !slices.Contains(d, "required") || slices.Contains(d, "filled") || slices.Contains(d, "valid") {
		t.Fatalf("user data = %v", d)
	}
	app.Focus("id:user")
	if !states(&user).Focused {
		t.Fatal("the field is focused while its control is")
	}
	app.Type("id:user", "Ada")
	h.post(func() { h.ctl.Submit() })
	if len(h.submits) != 0 || !states(&user).Invalid {
		t.Fatal("a pattern mismatch blocks")
	}
	app.Clear("id:user")
	app.Type("id:user", "ada")
	if d := data(&user); !slices.Contains(d, "filled") || !slices.Contains(d, "valid") {
		t.Fatalf("user data = %v", d)
	}
	if d := data(&colorField); !slices.Contains(d, "valid") {
		t.Fatalf("a field forced valid shows valid: %v", d)
	}

	h.post(func() { errs.Set(map[string]string{"user": "Already registered"}) })
	if textOf(app.Find("id:user-error")) != "Already registered" {
		t.Fatal("a server error shows on its control")
	}
	h.post(func() { h.ctl.Submit() })
	if len(h.submits) != 0 {
		t.Fatal("a server error blocks the submit")
	}
	app.Type("id:user", "x")
	if app.Exists("id:user-error") {
		t.Fatal("changing the value clears the server error")
	}

	h.post(func() { forced.Set(true) })
	if !app.Exists("id:color-error") || !app.Find("id:color").Props.Invalid || !states(&colorField).Invalid {
		t.Fatal("a field forced invalid shows it")
	}
	if app.Find("id:group").Props.Role != core.RoleGroup || app.Find("id:group").Props.Label != "Color" || app.Find("id:color").Props.Label != "Color" {
		t.Fatal("the group and control are named by the field")
	}
	h.post(func() { forced.Set(false); color.Set("blue") })
	h.changes = nil
	h.post(func() { h.ctl.Reset() })
	if !slices.Equal(h.changes, []string{"color:reset"}) || app.Exists("id:color-error") {
		t.Fatalf("control reset = %v", h.changes)
	}
}

func TestResetCancelAndAgentReset(t *testing.T) {
	h := &harness{ctl: form.NewController()}
	cancel := true
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return form.Root{Controller: h.ctl,
			OnReset: func(d *primitive.Details) {
				h.changes = append(h.changes, "reset:"+d.Source.String())
				if cancel {
					d.Cancel()
				}
			},
			View: core.View{Label: "Profile", Children: []core.Node{
				field.Root{Name: "name", Label: "Name", View: core.View{Children: []core.Node{nsgoui.Input{TestID: "name", DefaultValue: "Ada"}}}},
			}}}
	}, contract.Desktop)
	app := h.app
	app.Clear("id:name")
	app.Type("id:name", "Grace")
	h.post(func() {
		if h.ctl.Reset() {
			t.Error("a canceled reset reports false")
		}
	})
	if app.Find("id:name").Text != "Grace" {
		t.Fatalf("a canceled reset keeps the values: %q", app.Find("id:name").Text)
	}
	cancel = false
	var changes []agent.Change
	h.post(func() {
		h.bridge.Observe(func(c agent.Change) { changes = append(changes, c) })
		if res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Profile", Action: "reset"}}); !res.OK {
			t.Errorf("agent reset: %+v", res)
		}
	})
	if app.Find("id:name").Text != "Ada" || len(changes) != 1 || changes[0].Reason != "reset" || changes[0].Source != "agent" {
		t.Fatalf("agent reset changes = %+v", changes)
	}
	if !slices.Equal(h.changes, []string{"reset:programmatic", "reset:agent"}) {
		t.Fatalf("reset sources = %v", h.changes)
	}
}

func TestSubmitCommitsNumberDraft(t *testing.T) {
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{OnSubmit: h.onSubmit, View: core.View{Children: []core.Node{
			numberinput.Root{Name: "n", DefaultValue: 1, View: core.View{Label: "N", Children: []core.Node{numberinput.Input{View: core.Input{TestID: "n"}}}}},
			form.Submit{View: core.View{TestID: "go", Children: []core.Node{core.Text{Content: "Go"}}}},
		}}}
	}, contract.Desktop)
	h.app.Clear("id:n")
	h.app.Type("id:n", "7")
	h.app.Press("id:go") // the input keeps the focus
	if len(h.submits) != 1 || h.submits[0].values.Get("n") != 7.0 {
		t.Fatalf("submits = %+v", h.submits)
	}
}

// Enter in a single-line input blurs it after submitting; a blocked submit
// whose first invalid control is that input focuses it again.
func TestEnterSubmitRefocusesTheInputItBlurs(t *testing.T) {
	h := account(t)
	app := h.app
	app.Focus("id:email")
	app.Submit("id:email")
	if len(h.submits) != 0 {
		t.Fatal("an invalid form must not submit")
	}
	if !app.Find("id:email").Focused {
		t.Fatal("a failed Enter submit focuses the input Enter blurred")
	}
	if !app.Exists("id:email-missing") {
		t.Fatal("the email shows its error")
	}

	// A number input commits on Enter and blurs the same way.
	app.Type("id:email", "someone@example.com")
	app.Focus("id:seats")
	app.Submit("id:seats")
	if len(h.submits) != 0 || !app.Find("id:seats").Focused {
		t.Fatal("a failed Enter submit focuses the number input Enter blurred")
	}

	// Typing on and tabbing away later keeps the focus where it goes.
	app.Focus("id:username")
	if app.Find("id:seats").Focused || !app.Find("id:username").Focused {
		t.Fatal("the focus comes back only after the blur Enter caused")
	}
}

// An input that keeps the focus on Enter keeps it after a blocked submit.
func TestEnterSubmitKeepingFocus(t *testing.T) {
	var submits int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{
			OnSubmit: func(form.Values, *primitive.Details) { submits++ },
			View: core.View{Label: "Search", Children: []core.Node{
				field.Root{Name: "q", Label: "Query", Required: yes, View: core.View{Children: []core.Node{
					nsgoui.Input{TestID: "q", SubmitBehavior: core.SubmitBehaviorSubmit},
				}}},
				nsgoui.Input{TestID: "other"},
			}},
		}
	}, contract.Desktop)
	app.Focus("id:q")
	app.Submit("id:q")
	if submits != 0 || !app.Find("id:q").Focused {
		t.Fatal("the input that keeps the focus stays focused")
	}
	app.Focus("id:other")
	if app.Find("id:q").Focused {
		t.Fatal("a later blur is not undone")
	}
}
