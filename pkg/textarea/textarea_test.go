package textarea_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/input"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/textarea"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestAutoResize(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			textarea.Root{View: core.Input{TestID: "grow", Label: "Grow"}, AutoResize: true, MinHeight: 40, MaxHeight: 80},
			textarea.Root{View: core.Input{TestID: "fixed", Label: "Fixed"}, MinHeight: 40},
		}}
	}, contract.Desktop)
	height := func(id string) core.Points { return app.Find("id:" + id).Frame.Size.Height }

	if height("grow") != 40 || height("fixed") != 40 {
		t.Fatalf("empty heights = %v, %v; want 40", height("grow"), height("fixed"))
	}
	if !app.Find("id:grow").Input.Multiline {
		t.Fatal("a textarea is a single line")
	}
	app.Type("id:grow", "a\nb\nc")
	if h := height("grow"); h <= 40 || h >= 80 {
		t.Fatalf("three lines are %v high, want between 40 and 80", h)
	}
	app.Type("id:grow", "\nd\ne\nf\ng\nh")
	if h := height("grow"); h != 80 {
		t.Fatalf("eight lines are %v high, want MaxHeight 80", h)
	}
	app.Type("id:fixed", "a\nb\nc\nd")
	if h := height("fixed"); h != 40 {
		t.Fatalf("a textarea without AutoResize grew to %v", h)
	}
}

func TestSubmitModEnter(t *testing.T) {
	var sent []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return textarea.Root{View: core.Input{TestID: "msg", Label: "Message"},
			OnSubmit: func(v string, d *primitive.Details) {
				sent = append(sent, v+":"+d.Reason.String()+":"+d.Source.String())
			}}
	}, contract.Desktop)

	app.Type("id:msg", "hi")
	app.Key("enter")
	if v := app.Find("id:msg"); v.Text != "hi\n" || len(sent) != 0 {
		t.Fatalf("Enter submitted %v or left %q", sent, v.Text)
	}
	app.Compose("id:msg", "に")
	app.Key("mod+enter")
	if len(sent) != 0 {
		t.Fatalf("Mod+Enter submitted while composing: %v", sent)
	}
	app.Compose("id:msg", "")
	app.Key("mod+enter")
	if !slices.Equal(sent, []string{"hi\n:submit:keyboard"}) {
		t.Fatalf("Mod+Enter sent %v", sent)
	}
}

func TestSubmitEnter(t *testing.T) {
	var sent []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return textarea.Root{View: core.Input{TestID: "msg", Label: "Message"}, SubmitShortcut: textarea.SubmitEnter,
			OnSubmit: func(v string, d *primitive.Details) { sent = append(sent, v+":"+d.Source.String()) }}
	}, contract.Desktop)

	app.Type("id:msg", "ab")
	app.Select("id:msg", 1, 1)
	app.Key("shift+enter")
	if v := app.Find("id:msg"); v.Text != "a\nb" || v.Selection != (core.TextRange{Start: 2, End: 2}) {
		t.Fatalf("Shift+Enter left %q with %v", v.Text, v.Selection)
	}
	app.Compose("id:msg", "か")
	app.Key("enter")
	if len(sent) != 0 {
		t.Fatalf("Enter submitted while composing: %v", sent)
	}
	app.Compose("id:msg", "")
	app.Key("enter")
	if !slices.Equal(sent, []string{"a\nb:keyboard"}) {
		t.Fatalf("Enter sent %v", sent)
	}
	if v := app.Find("id:msg"); strings.Count(v.Text, "\n") != 1 {
		t.Fatalf("a submitting Enter put a line break: %q", v.Text)
	}
}

func TestFormAndAgent(t *testing.T) {
	var (
		bridge    *agent.Bridge
		probe     *contract.DataProbe
		submitted []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		probe = contract.NewDataProbe(cx)
		return form.Root{OnSubmit: func(v form.Values, d *primitive.Details) {
			submitted = append(submitted, v.String("bio")+":"+d.Source.String())
		}, View: core.View{Label: "Profile", Children: []core.Node{
			field.Root{Label: "Bio", Name: "bio", MaxLength: 20, View: core.View{Children: []core.Node{
				field.Label{},
				input.Group{View: probe.Bind(core.View{TestID: "group", Children: []core.Node{
					textarea.Root{View: core.Input{TestID: "bio"}, DefaultValue: "Hi", ClearOnEscape: true},
					input.Clear{View: core.View{TestID: "clear", Children: []core.Node{core.Text{Content: "×"}}}},
				}})},
			}}},
		}}}
	}, contract.Desktop)

	probe.CheckData(t, app, "id:group", []string{"slot=input-group", primitive.DataFilled}, primitive.DataInvalid)
	app.Focus("id:bio")
	app.Key("mod+enter")
	if !slices.Equal(submitted, []string{"Hi:keyboard"}) {
		t.Fatalf("Mod+Enter in a form submitted %v", submitted)
	}
	app.Type("id:bio", " there, this is too long")
	app.Key("mod+enter")
	probe.CheckData(t, app, "id:group", []string{primitive.DataInvalid, primitive.DataFocused})
	app.Key("escape")
	if v := app.Find("id:bio"); v.Text != "" {
		t.Fatalf("Escape left %q", v.Text)
	}
	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Bio", Action: "setValue", Args: []any{"Line one\nLine two"}},
			{Ref: "Bio", Action: "submit"},
		})
		if !res.OK {
			t.Errorf("agent: %+v", res.Error)
		}
	})
	app.Settle()
	if got := submitted[len(submitted)-1]; got != "Line one\nLine two:agent" {
		t.Fatalf("the agent submitted %q", got)
	}
	if !app.Exists("id:clear") {
		t.Fatal("Clear is not shown for a filled textarea")
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Bio", Kind: "textarea", Actions: []string{"setValue", "clear", "submit"},
			State: map[string]any{"value": "Line one\nLine two", "autoResize": false, "filled": true}}},
	})
}

func TestNoSubmitOutsideForm(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return textarea.Root{View: core.Input{TestID: "notes", Label: "Notes"}, SubmitShortcut: textarea.SubmitEnter}
	}, contract.Desktop)
	app.Type("id:notes", "a")
	app.Key("enter")
	if v := app.Find("id:notes"); v.Text != "a\n" {
		t.Fatalf("Enter without OnSubmit or a form left %q", v.Text)
	}
}

func TestCancel(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return textarea.Root{View: core.Input{TestID: "t", Label: "Short"}, DefaultValue: "abc",
			OnValueChange: func(v string, d *primitive.Details) {
				if len(v) > 3 {
					d.Cancel()
				}
			}}
	}, contract.Desktop)
	app.Select("id:t", 1, 2)
	app.Paste("id:t", core.PasteEvent{Text: "zz"})
	app.Settle()
	if v := app.Find("id:t"); v.Text != "abc" || v.Selection != (core.TextRange{Start: 1, End: 2}) {
		t.Fatalf("a refused edit left %q with %v", v.Text, v.Selection)
	}
}

func TestStatesOnTheGroup(t *testing.T) {
	var probe *contract.DataProbe
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		return field.Root{Label: "Notes", Required: func() bool { return true }, View: core.View{Children: []core.Node{
			input.Group{View: probe.Bind(core.View{TestID: "group", Children: []core.Node{
				textarea.Root{View: core.Input{TestID: "notes"}},
			}})},
		}}}
	}, contract.Desktop)
	probe.CheckData(t, app, "id:group", []string{"slot=input-group", primitive.DataRequired}, primitive.DataFilled)
	app.Type("id:notes", "a\nb")
	probe.CheckData(t, app, "id:group", []string{primitive.DataFilled, primitive.DataFocused})
}
