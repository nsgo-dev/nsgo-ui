package skilldocs

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/button"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/input"
	"github.com/nsgo-dev/nsgo-ui/pkg/label"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/textarea"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var posted []string

// Compose is a message form of headless text controls: a search with a
// Clear button, a growing message that sends on Mod+Enter, and buttons
// that send after a slow action or reset the form.
func Compose(cx *core.Scope) core.Node {
	toRef := new(core.Ref)
	return form.Root{
		OnSubmit: func(v form.Values, _ *primitive.Details) {
			posted = append(posted, v.String("to")+": "+v.String("body"))
		},
		View: core.View{Label: "New message", Style: core.Style{Gap: 8}, Children: []core.Node{
			label.Root{For: toRef, Text: "To"},
			input.Group{View: core.View{Class: "data-focused:ring-2 data-invalid:ring-red-500", Style: core.Style{Direction: core.Row}, Children: []core.Node{
				input.Root{Name: "to", ClearOnEscape: true, View: core.Input{Ref: toRef, TestID: "to", Style: core.Style{FlexGrow: 1}}},
				input.Clear{View: core.View{TestID: "clear-to", Label: "Clear recipient", Children: text("×")}},
			}}},
			field.Root{Label: "Message", Name: "body", Required: func() bool { return true }, View: core.View{Children: []core.Node{
				field.Label{},
				textarea.Root{AutoResize: true, MinHeight: 48, MaxHeight: 160,
					View: core.Input{TestID: "body", Placeholder: "Mod+Enter sends"}},
			}}},
			button.Root{Type: button.Submit, View: core.View{TestID: "send", Class: "data-pending:opacity-50", Children: text("Send")},
				OnAction: primitive.Go(func() error { return nil })},
			button.Root{Type: button.Reset, View: core.View{TestID: "discard", Children: text("Discard")}},
		}},
	}
}

func TestComposeTextControls(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Compose(cx)
	}, contract.Desktop)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "To", Kind: "input"}, {Ref: "Message", Kind: "textarea"},
			{Ref: "Send", Kind: "button", State: map[string]any{"type": "submit"}},
		},
	})
	app.Type("id:to", "ada")
	app.Key("escape")
	app.Type("id:to", "grace")
	app.Type("id:body", "Hi\nthere")
	app.Key("mod+enter")
	if !slices.Equal(posted, []string{"grace: Hi\nthere"}) {
		t.Fatalf("posted %v", posted)
	}
	app.Press("id:discard")
	app.Press("id:send")
	app.WaitUntil(5e9, func() bool { return app.Find("id:body").Focused })
	if len(posted) != 1 {
		t.Fatal("an empty message was sent")
	}
}
