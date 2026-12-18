package main

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
)

func TestPlaygroundInviteForm(t *testing.T) {
	app, bridge := mountConsole(t, inviteSection)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{RequiredLabels: []string{"Invite member", "Member email", "Seats", "Member role"}})
	status := func() string { return app.Find("id:invite-status").Text }

	// A blocked submit focuses the first invalid control and shows its error.
	app.Press("id:invite-send")
	if status() != "Nothing sent" || !app.Find("id:invite-email").Focused || !app.Exists("id:invite-email-missing") || !app.Exists("id:invite-role-error") {
		t.Fatalf("blocked submit: status %q", status())
	}
	app.Type("id:invite-email", "ada")
	if !app.Exists("id:invite-email-type") || app.Exists("id:invite-email-missing") {
		t.Fatal("the error follows the value")
	}
	app.Type("id:invite-email", "@example.com")
	app.Clear("id:invite-seats")
	app.Type("id:invite-seats", "12")
	app.Press("id:invite-editor") // the seats commit as they lose the focus
	app.Press("id:invite-send")
	if !app.Find("id:invite-seats").Focused || !app.Exists("id:invite-seats-error") {
		t.Fatal("twelve seats overflow the field's Max")
	}
	app.Clear("id:invite-seats")
	app.Type("id:invite-seats", "2")
	app.Submit("id:invite-seats")
	if status() != "Server refused ada@example.com" || app.Find("id:invite-email-server").Children[0].Text != "Already a member" {
		t.Fatalf("server error: status %q", status())
	}
	app.Clear("id:invite-email")
	app.Type("id:invite-email", "lin@example.com")
	if app.Exists("id:invite-email-server") {
		t.Fatal("editing clears the server error")
	}
	app.Press("id:invite-send")
	if got := status(); got != "Invited lin@example.com as editor, 2 seats, welcome true · mouse" &&
		got != "Invited lin@example.com as editor, 2 seats, welcome true · touch" {
		t.Fatalf("status = %q", got)
	}

	// Locking the fieldset drops its values; reset restores the defaults.
	app.Press("id:invite-lock")
	if !app.Find("id:invite-editor").Props.Disabled || !app.Find("id:invite-welcome").Props.Disabled {
		t.Fatal("a disabled fieldset disables its controls")
	}
	app.Press("id:invite-send")
	if got := status(); !strings.HasPrefix(got, "Invited lin@example.com as , 2 seats, welcome <nil>") {
		t.Fatalf("locked status = %q", got)
	}
	app.Press("id:invite-lock")
	app.Press("id:invite-reset")
	if status() != "Form reset" || app.Find("id:invite-email").Text != "" || app.Find("id:invite-seats").Text != "1" || app.Find("id:invite-editor").Props.Checked {
		t.Fatal("reset puts the defaults back")
	}

	// The Agent Console fills and submits the form.
	app.Press("id:scenario-invite")
	if got := status(); got != "Invited grace@example.com as editor, 3 seats, welcome true · agent" {
		t.Fatalf("agent status = %q", got)
	}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, contract.PatternOptions{Items: ids("invite-viewer", "invite-editor")})
}

func TestPlaygroundInviteFormControl(t *testing.T) {
	app, bridge := mount(t, inviteSection)
	changes := contract.Changes(app, bridge)
	contract.CheckPattern(t, app, contract.PatternFormControl, contract.PatternOptions{
		Selector: "id:invite-email", Trigger: "id:invite-send", Text: "ada@example.com",
	})
	changes.Expect(t, contract.ChangeCheck{Label: "Member email", Key: "value", After: "ada@example.com", Reason: "inputChange", Source: "keyboard"})
}
