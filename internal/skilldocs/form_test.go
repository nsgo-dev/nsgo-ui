package skilldocs

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var created form.Values

// SignUp is a form that validates, submits and resets its fields.
func SignUp(cx *core.Scope) core.Node {
	required := func() bool { return true }
	return form.Root{
		OnSubmit: func(values form.Values, _ *primitive.Details) { created = values },
		View: core.View{Label: "Sign up", Style: core.Style{Gap: 8}, Children: []core.Node{
			field.Root{Name: "email", Label: "Email", Type: "email", Required: required,
				View: core.View{Children: []core.Node{
					field.Label{},
					nsgoui.Input{TestID: "email"},
					field.Error{Match: form.ValueMissing, View: core.View{Children: text("Enter your email.")}},
					field.Error{Match: form.TypeMismatch, View: core.View{Children: text("That is not an email.")}},
				}}},
			field.Root{Label: "Seats", Validate: func(v any, all form.Values) string {
				if all.String("plan") == "free" && v.(float64) > 1 {
					return "The free plan has one seat."
				}
				return ""
			}, View: core.View{Children: []core.Node{
				numberinput.Root{Name: "seats", Min: 1, Max: 50, DefaultValue: 1,
					View: core.View{Children: []core.Node{numberinput.Input{View: core.Input{TestID: "seats"}}}}},
				field.Error{},
			}}},
			field.FieldSet{Label: "Plan", View: core.View{Children: []core.Node{
				field.Legend{},
				radiogroup.Root{Name: "plan", DefaultValue: "free", View: core.View{Label: "Plan", Children: []core.Node{
					radiogroup.Item{Value: "free", View: core.View{TestID: "free", Label: "Free", Children: text("Free")}},
					radiogroup.Item{Value: "team", View: core.View{TestID: "team", Label: "Team", Children: text("Team")}},
				}}},
			}}},
			form.Submit{View: core.View{TestID: "create", Children: text("Create account")}},
			form.ResetButton{View: core.View{TestID: "reset", Children: text("Reset")}},
		}},
	}
}

func TestSignUpForm(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return SignUp(cx)
	}, contract.Desktop)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{RequiredLabels: []string{"Sign up", "Email", "Seats", "Plan"}})
	app.Press("id:create")
	if created != nil || !app.Find("id:email").Focused || !app.Find("id:email").Props.Invalid {
		t.Fatal("an empty email blocks the submit and takes the focus")
	}
	app.Type("id:email", "ada@example.com")
	app.Clear("id:seats")
	app.Type("id:seats", "3")
	app.Submit("id:seats")
	if created != nil || !app.Find("id:seats").Props.Invalid {
		t.Fatal("three seats on the free plan fail Validate")
	}
	app.Press("id:team")
	app.Press("id:create")
	if created.String("email") != "ada@example.com" || created.Get("seats") != 3.0 || created.String("plan") != "team" {
		t.Fatalf("values = %v", created)
	}
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Sign up", Action: "reset"}}); !res.OK {
			t.Errorf("reset: %+v", res)
		}
	})
	app.Settle()
	if app.Find("id:email").Text != "" || app.Find("id:seats").Text != "1" || !app.Find("id:free").Props.Checked {
		t.Fatal("reset puts the defaults back")
	}
}
