package main

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo/core"
)

// invites is the data of the Invite section: a form whose fields validate
// on submit, one address the "server" refuses, and the last outcome.
type invites struct {
	errors *core.Signal[map[string]string]
	status *core.Signal[string]
	locked *core.Signal[bool]
}

func newInvites(cx *core.Scope) *invites {
	return &invites{
		errors: core.NewSignalFunc(cx, map[string]string(nil), func(a, b map[string]string) bool { return false }),
		status: core.NewSignal(cx, "Nothing sent"),
		locked: core.NewSignal(cx, false),
	}
}

// taken is an address the server already knows.
const taken = "ada@example.com"

func (iv *invites) submit(values form.Values, d *primitive.Details) {
	email := values.String("email")
	if strings.EqualFold(email, taken) {
		iv.errors.Set(map[string]string{"email": "Already a member"})
		iv.status.Set("Server refused " + email)
		return
	}
	iv.status.Set(fmt.Sprintf("Invited %s as %s, %s seats, welcome %v · %s", email, values.String("role"),
		values.String("seats"), values.Get("welcome"), d.Source))
}

// inviteSection shows form.Root with field constraints, a fieldset, errors
// per validity key, a server error and reset.
func inviteSection(t theme, s *state) core.Node {
	iv := s.invites
	danger := t.caption().Merge(core.Style{Color: t.Danger()})
	errorText := func(id string, key form.ValidityKey, msg string) core.Node {
		v := core.View{TestID: id, Style: danger}
		if msg != "" {
			v.Children = text(msg)
		}
		return field.Error{Match: key, View: v}
	}
	required := always
	return form.Root{
		OnSubmit: iv.submit,
		OnReset:  func(*primitive.Details) { iv.status.Set("Form reset") },
		Errors:   iv.errors.Get,
		View: core.View{Label: "Invite member", Style: t.card(), Children: []core.Node{
			title("Invite member"),
			field.Root{Name: "email", Label: "Member email", Type: "email", Required: required,
				Description: "Try " + taken + " to see a server error.",
				View: core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
					field.Label{View: core.View{Style: t.caption()}},
					nsgoui.Input{TestID: "invite-email", Placeholder: "name@example.com"},
					field.Description{View: core.View{Style: t.caption()}},
					errorText("invite-email-missing", form.ValueMissing, "Enter an email address."),
					errorText("invite-email-type", form.TypeMismatch, "That is not an email address."),
					errorText("invite-email-server", form.CustomError, ""),
				}}},
			field.Root{Label: "Seats", Max: 10,
				View: core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
					field.Label{View: core.View{Style: t.caption()}},
					numberinput.Root{Name: "seats", Min: 1, Max: 50, DefaultValue: 1,
						View: core.View{Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
							numberinput.Decrement{View: core.View{Label: "Fewer seats", Style: t.control(), Children: text("−")}},
							numberinput.Input{View: core.Input{TestID: "invite-seats", Style: core.Style{Width: core.Pt(80)}}},
							numberinput.Increment{View: core.View{Label: "More seats", Style: t.control(), Children: text("+")}},
						}}},
					errorText("invite-seats-error", form.RangeOverflow, "At most 10 seats per invite."),
				}}},
			field.FieldSet{Label: "Access", Disabled: iv.locked.Get, View: core.View{TestID: "invite-access", Style: core.Style{Gap: 8}, Children: []core.Node{
				field.Legend{View: core.View{Style: t.caption()}},
				field.Root{Label: "Member role", Required: required, View: core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
					radiogroup.Root{Name: "role", View: core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
						radiogroup.Item{Value: "viewer", View: core.View{TestID: "invite-viewer", Label: "Viewer", Style: t.control(), Children: text("Viewer")}},
						radiogroup.Item{Value: "editor", View: core.View{TestID: "invite-editor", Label: "Editor", Style: t.control(), Children: text("Editor")}},
					}}},
					errorText("invite-role-error", form.ValueMissing, "Pick a role."),
				}}},
				field.Root{Name: "welcome", Label: "Send welcome email", View: core.View{Children: []core.Node{
					nsgoui.Checkbox{TestID: "invite-welcome", Text: "Send welcome email", Checked: s.inviteWelcome.Get, OnChange: s.inviteWelcome.Set},
				}}},
			}}},
			hstack(8,
				form.Submit{View: core.View{TestID: "invite-send", Style: t.control(), Children: text("Send invite")}},
				form.ResetButton{View: core.View{TestID: "invite-reset", Style: t.control(), Children: text("Reset")}},
				nsgoui.Switch{TestID: "invite-lock", Label: "Lock access", Checked: iv.locked.Get, OnChange: iv.locked.Set},
			),
			core.Text{TestID: "invite-status", ContentFunc: iv.status.Get, Style: t.caption()},
		}},
	}
}
