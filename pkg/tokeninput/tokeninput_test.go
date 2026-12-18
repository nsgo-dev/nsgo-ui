package tokeninput_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func parts() []core.Node {
	return []core.Node{
		tokeninput.List{
			View: core.View{TestID: "list"},
			Row: func(cx *core.Scope, token func() string) core.Node {
				tok := token()
				return tokeninput.Token{View: core.View{TestID: "tok-" + tok, Children: []core.Node{
					core.Text{ContentFunc: token},
					tokeninput.Remove{View: core.View{TestID: "rm-" + tok, Label: "Remove " + tok, Children: []core.Node{core.Text{Content: "x"}}}},
				}}}
			},
		},
		tokeninput.Input{View: core.Input{TestID: "input"}},
	}
}

type harness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	value   *core.Signal[[]string]
	reasons []string
}

func start(t *testing.T, r tokeninput.Root) *harness {
	t.Helper()
	h := &harness{}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		h.value = core.NewSignalFunc(cx, r.DefaultValue, slices.Equal[[]string])
		r.Value = h.value.Get
		r.OnValueChange = func(v []string, d *primitive.Details) {
			h.reasons = append(h.reasons, d.Reason.String())
			h.value.Set(v)
		}
		if r.View.Label == "" {
			r.View.Label = "Tags"
		}
		r.View.Children = parts()
		return r
	}, contract.Desktop)
	return h
}

func (h *harness) tokens() []string {
	var v []string
	h.app.Post(func() { v = h.value.GetUntracked() })
	h.app.Settle()
	return v
}

func (h *harness) want(t *testing.T, want ...string) {
	t.Helper()
	if got := h.tokens(); !slices.Equal(got, want) && !(len(got) == 0 && len(want) == 0) {
		t.Fatalf("tokens %q, want %q", got, want)
	}
	for _, tok := range want {
		if !h.app.Exists("id:tok-" + tok) {
			t.Fatalf("token %q not rendered", tok)
		}
	}
}

func (h *harness) selected() string {
	for _, tok := range h.tokens() {
		if h.app.Find("id:tok-" + tok).Props.Selected {
			return tok
		}
	}
	return ""
}

func TestCommitAndValidate(t *testing.T) {
	h := start(t, tokeninput.Root{
		Validate: func(tok string, _ []string) bool { return !strings.Contains(tok, " ") },
		Max:      4,
	})
	app := h.app
	app.Type("id:input", "go")
	h.want(t)
	app.Submit("id:input")
	h.want(t, "go")
	if app.Find("id:input").Text != "" || h.reasons[0] != "keyboard" {
		t.Fatalf("enter: text %q reasons %v", app.Find("id:input").Text, h.reasons)
	}
	app.Type("id:input", " rust, zig,")
	h.want(t, "go", "rust", "zig")
	if app.Find("id:input").Text != "" {
		t.Fatalf("delimiter: text %q", app.Find("id:input").Text)
	}
	// Duplicates and invalid tokens stay in the input.
	app.Type("id:input", "go,")
	h.want(t, "go", "rust", "zig")
	if app.Find("id:input").Text != "go" {
		t.Fatalf("a duplicate should stay in the input: %q", app.Find("id:input").Text)
	}
	app.Clear("id:input")
	app.Type("id:input", "two words")
	app.Submit("id:input")
	h.want(t, "go", "rust", "zig")
	if app.Find("id:input").Text != "two words" {
		t.Fatalf("an invalid token should stay in the input: %q", app.Find("id:input").Text)
	}
	app.Clear("id:input")
	app.Paste("id:input", core.PasteEvent{Text: "c,d,e"})
	h.want(t, "go", "rust", "zig", "c")
	if app.Find("id:input").Text != "d, e" {
		t.Fatalf("paste: Max should leave d in the input before e, text %q", app.Find("id:input").Text)
	}
	if h.reasons[len(h.reasons)-1] != "paste" {
		t.Fatalf("reasons %v", h.reasons)
	}
}

func TestBackspaceAndNavigation(t *testing.T) {
	h := start(t, tokeninput.Root{DefaultValue: []string{"a", "b", "c"}})
	app := h.app
	app.Focus("id:input")
	app.KeyPress("id:input", "Backspace")
	if h.selected() != "c" {
		t.Fatalf("first backspace should select the last token, got %q", h.selected())
	}
	app.KeyPress("id:input", "Backspace")
	h.want(t, "a", "b")
	if h.selected() != "" {
		t.Fatalf("selection after removal: %q", h.selected())
	}

	app.Key("left")
	if h.selected() != "b" {
		t.Fatalf("left in the empty input: %q", h.selected())
	}
	app.Key("left")
	app.Key("left")
	if h.selected() != "a" {
		t.Fatalf("left stops at the first token: %q", h.selected())
	}
	app.Key("right")
	if h.selected() != "b" {
		t.Fatalf("right: %q", h.selected())
	}
	app.Key("right")
	if h.selected() != "" {
		t.Fatalf("right past the last token returns to the input: %q", h.selected())
	}
	app.Key("left")
	app.Key("left")
	app.Key("delete")
	h.want(t, "b")
	if h.selected() != "b" {
		t.Fatalf("delete selects the next token: %q", h.selected())
	}
	app.Key("escape")
	if h.selected() != "" {
		t.Fatal("escape should clear the selection")
	}
	app.Key("left")
	app.Type("id:input", "x")
	if h.selected() != "" {
		t.Fatal("typing should clear the selection")
	}
	if !app.Find("id:input").Focused {
		t.Fatal("the focus should stay in the input")
	}
}

func TestPressTokenAndRemove(t *testing.T) {
	h := start(t, tokeninput.Root{DefaultValue: []string{"a", "b"}})
	app := h.app
	app.Press("id:tok-a")
	if h.selected() != "a" || !app.Find("id:input").Focused {
		t.Fatalf("press token: selected %q", h.selected())
	}
	if app.Find("id:tok-a").Props.Label != "a" || app.Find("id:list").Props.Role != core.RoleListbox {
		t.Fatal("token label and list role")
	}
	app.Press("id:rm-b")
	h.want(t, "a")
	if h.reasons[0] != "closePress" {
		t.Fatalf("reasons %v", h.reasons)
	}
}

func TestTokenInputPattern(t *testing.T) {
	h := start(t, tokeninput.Root{DefaultValue: []string{"go", "zig"}})
	contract.CheckPattern(t, h.app, contract.PatternTokenInput, contract.PatternOptions{Trigger: "id:input", Content: "id:list", Text: "rust"})
	h.want(t, "go", "zig")
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Tags", Kind: "tokeninput", State: map[string]any{"value": []string{"go", "zig"}}}},
	})
}

func TestAgent(t *testing.T) {
	h := start(t, tokeninput.Root{
		DefaultValue: []string{"go"},
		Validate:     func(tok string, _ []string) bool { return tok != "bad" },
	})
	app := h.app
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Tags"},
		Components: []contract.ComponentCheck{{
			Ref:     "Tags",
			Kind:    "tokeninput",
			Actions: []string{"setValue", "add", "remove", "clear"},
			State:   map[string]any{"value": []string{"go"}},
		}},
	})
	act := func(action string, args ...any) agent.ActResult {
		var res agent.ActResult
		app.Post(func() {
			res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Tags", Action: action, Args: args}})
		})
		app.Settle()
		return res
	}
	if res := act("add", "rust", "zig"); !res.OK {
		t.Fatalf("add: %+v", res)
	}
	h.want(t, "go", "rust", "zig")
	if res := act("add", "go"); res.OK {
		t.Fatal("a duplicate add should fail")
	}
	if res := act("setValue", []any{"a", "bad"}); res.OK {
		t.Fatal("an invalid list should fail as a whole")
	}
	h.want(t, "go", "rust", "zig")
	if res := act("remove", "rust"); !res.OK {
		t.Fatalf("remove: %+v", res)
	}
	if res := act("remove", "nope"); res.OK {
		t.Fatal("removing a missing token should fail")
	}
	if res := act("setValue", []any{"x", "y"}); !res.OK {
		t.Fatalf("setValue: %+v", res)
	}
	h.want(t, "x", "y")
	if res := act("clear"); !res.OK || len(h.tokens()) != 0 {
		t.Fatalf("clear: %+v", res)
	}
}

func TestField(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return field.Root{
			Label:    "Labels",
			Invalid:  func() bool { return true },
			Disabled: func() bool { return true },
			View: core.View{Children: []core.Node{
				field.Label{},
				tokeninput.Root{DefaultValue: []string{"a"}, View: core.View{Children: parts()}},
			}},
		}
	}, contract.Desktop)
	in := app.Find("id:input")
	if in.Props.Label != "Labels" || !in.Props.Invalid || !in.Props.Disabled || !app.Find("id:rm-a").Props.Disabled {
		t.Fatalf("field states %+v", in.Props)
	}
}
