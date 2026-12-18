package tokeninput_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCodecClipboardAndForm(t *testing.T) {
	codec := tokeninput.DelimitedCodec(",", '\\')
	if got := codec.Format([]string{"a,b", "c\\d"}); got != `a\,b, c\\d` {
		t.Fatalf("Format = %q", got)
	}
	if got := codec.Parse(`a\,b, c\\d`); !slices.Equal(got, []string{"a,b", "c\\d"}) {
		t.Fatalf("Parse = %q", got)
	}

	var (
		submitted primitive.FormValues
		formCtl   = form.NewController()
		tokCtl    = primitive.NewStateController[[]string]()
		rootScope *core.Scope
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rootScope = cx
		return form.Root{
			Controller: formCtl,
			OnSubmit: func(v primitive.FormValues, _ *primitive.Details) {
				submitted = v
			},
			View: core.View{Children: []core.Node{
				tokeninput.Root{
					Name:       "tags",
					Codec:      &codec,
					Controller: tokCtl,
					View:       core.View{Label: "Tags", Children: parts()},
				},
			}},
		}
	}, contract.Desktop)

	// Paste uses Codec.Parse, preserving escaped commas inside tokens.
	app.Focus("id:input")
	app.Paste("id:input", core.PasteEvent{Text: `a\,b, c`})
	if got := tokCtl.Value(); !slices.Equal(got, []string{"a,b", "c"}) {
		t.Fatalf("after codec paste = %q", got)
	}

	// Form submit serializes with Codec.Format.
	app.Post(func() { formCtl.Submit() })
	app.Settle()
	if got := submitted.String("tags"); got != `a\,b, c` {
		t.Fatalf("form submitted tags = %q, want %q", got, `a\,b, c`)
	}

	// Mod+C copies formatted tokens to clipboard.
	app.Key("mod+c")
	var clip string
	app.Post(func() {
		rootScope.ReadClipboard(func(text string) { clip = text })
	})
	app.Settle()
	if clip != `a\,b, c` {
		t.Fatalf("clipboard = %q, want %q", clip, `a\,b, c`)
	}
}

func TestTokenDeletionModes(t *testing.T) {
	// DeleteWhole removes immediately on a single Backspace.
	whole := start(t, tokeninput.Root{
		DefaultValue: []string{"one", "two"},
		Deletion:     tokeninput.DeleteWhole,
	})
	whole.app.Focus("id:input")
	whole.app.KeyPress("id:input", "Backspace")
	whole.want(t, "one")

	// DeleteRevert removes the last token and puts its text back in Input.
	revert := start(t, tokeninput.Root{
		DefaultValue: []string{"alpha", "beta"},
		Deletion:     tokeninput.DeleteRevert,
	})
	revert.app.Focus("id:input")
	revert.app.KeyPress("id:input", "Backspace")
	revert.want(t, "alpha")
	if got := revert.app.Find("id:input").Text; got != "beta" {
		t.Fatalf("revert draft = %q, want beta", got)
	}
}

func TestUndoRedoAndAnnouncements(t *testing.T) {
	ctl := primitive.NewStateController[[]string]()
	var reasons []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return tokeninput.Root{
			Controller: ctl,
			OnValueChange: func(_ []string, d *primitive.Details) {
				reasons = append(reasons, d.Reason.String())
			},
			View: core.View{Label: "Tags", Children: parts()},
		}
	}, contract.Desktop)

	app.Type("id:input", "go")
	app.Submit("id:input")
	contract.Announced(t, app, "Added go")
	app.Type("id:input", "rust")
	app.Submit("id:input")
	if got := ctl.Value(); !slices.Equal(got, []string{"go", "rust"}) {
		t.Fatalf("tokens = %q", got)
	}
	contract.Announced(t, app, "Added rust")

	// Remove announces removal.
	app.Press("id:rm-rust")
	contract.Announced(t, app, "Removed rust")

	// Undo restores removed token, Redo removes it again.
	app.Focus("id:input")
	app.Key("mod+z")
	if got := ctl.Value(); !slices.Equal(got, []string{"go", "rust"}) {
		t.Fatalf("after undo = %q, want [go rust]", got)
	}
	app.Key("mod+shift+z")
	if got := ctl.Value(); !slices.Equal(got, []string{"go"}) {
		t.Fatalf("after redo = %q, want [go]", got)
	}
	if !slices.Contains(reasons, "undo") || !slices.Contains(reasons, "redo") {
		t.Fatalf("reasons = %v", reasons)
	}
}

func TestPendingAndUnresolvedTokens(t *testing.T) {
	var (
		bridge   *agent.Bridge
		ctl      = primitive.NewStateController[[]string]()
		finishOK func(string, error)
		finishEr func(string, error)
		infos    = map[string]func() tokeninput.TokenInfo{}
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return tokeninput.Root{
			Controller: ctl,
			Resolve: func(tok string, _ *primitive.Details, done func(string, error)) {
				if tok == "good" {
					finishOK = done
				} else {
					finishEr = done
				}
			},
			View: core.View{Label: "Members", Children: []core.Node{
				tokeninput.List{
					View: core.View{TestID: "list"},
					Row: func(cx *core.Scope, token func() string) core.Node {
						tok := token()
						infos[tok] = tokeninput.TokenInfoOf(cx)
						return tokeninput.Token{View: core.View{
							TestID: "tok-" + tok,
							Class:  "data-pending:opacity-50 data-unresolved:opacity-25",
							Children: []core.Node{
								core.Text{ContentFunc: token},
								tokeninput.Remove{View: core.View{TestID: "rm-" + tok, Label: "Remove " + tok, Children: []core.Node{core.Text{Content: "x"}}}},
							},
						}}
					},
				},
				tokeninput.Input{View: core.Input{TestID: "input"}},
			}},
		}
	}, contract.Desktop)

	app.Type("id:input", "good")
	app.Submit("id:input")
	app.Type("id:input", "bad")
	app.Submit("id:input")

	// Both start pending: Busy and data-pending.
	if !app.Find("id:tok-good").Props.Busy || app.Find("id:tok-good").Style.Opacity != 0.5 {
		t.Fatal("good token should be pending and busy")
	}
	if len(ctl.Value()) != 0 {
		t.Fatalf("pending tokens must not be in value yet: %q", ctl.Value())
	}

	// Resolve "good" -> joins value.
	finishOK("good@example.com", nil)
	app.Settle()
	if got := ctl.Value(); !slices.Equal(got, []string{"good@example.com"}) {
		t.Fatalf("resolved value = %q", got)
	}

	// Fail "bad" -> becomes unresolved with error and Invalid state.
	finishEr("", errors.New("unknown user"))
	app.Settle()
	badView := app.Find("id:tok-bad")
	if !badView.Props.Invalid || badView.Style.Opacity != 0.25 {
		t.Fatalf("unresolved token: invalid=%v opacity=%v", badView.Props.Invalid, badView.Style.Opacity)
	}
	var info tokeninput.TokenInfo
	app.Post(func() { info = infos["bad"]() })
	app.Settle()
	if info.Status != tokeninput.TokenUnresolved || info.Error == nil {
		t.Fatalf("bad info = %+v", info)
	}
	app.Post(func() {
		st := bridge.Snapshot()[0].State
		if u, _ := st["unresolved"].([]string); !slices.Equal(u, []string{"bad"}) {
			t.Errorf("agent state unresolved = %v", st["unresolved"])
		}
	})
	app.Settle()

	// Remove button dismisses the unresolved token.
	app.Press("id:rm-bad")
	if app.Exists("id:tok-bad") {
		t.Fatal("remove should dismiss unresolved token")
	}
}

func TestSubmitShortcutModEnter(t *testing.T) {
	var (
		submitted bool
		ctl       = primitive.NewStateController[[]string]()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{
			OnSubmit: func(primitive.FormValues, *primitive.Details) { submitted = true },
			View: core.View{Children: []core.Node{
				tokeninput.Root{
					Name:           "tags",
					Controller:     ctl,
					SubmitShortcut: tokeninput.SubmitModEnter,
					View:           core.View{Label: "Tags", Children: parts()},
				},
			}},
		}
	}, contract.Desktop)

	app.Focus("id:input")
	app.Type("id:input", "go")
	// Plain Enter does not commit under SubmitModEnter.
	app.Submit("id:input")
	if len(ctl.Value()) != 0 || app.Find("id:input").Text != "go" {
		t.Fatalf("plain Enter committed under SubmitModEnter: value=%q text=%q", ctl.Value(), app.Find("id:input").Text)
	}
	// Mod+Enter commits the draft.
	app.Key("mod+enter")
	if got := ctl.Value(); !slices.Equal(got, []string{"go"}) {
		t.Fatalf("mod+enter value = %q, want [go]", got)
	}
	// Mod+Enter on empty draft submits the enclosing form.
	app.Key("mod+enter")
	if !submitted {
		t.Fatal("mod+enter on empty draft should submit form")
	}
}

func TestHostInterfaceForTriggerMenu(t *testing.T) {
	var (
		host *tokeninput.Host
		ctl  = primitive.NewStateController[[]string]()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return tokeninput.Root{
			Controller: ctl,
			View: core.View{Label: "Assignees", Children: append(parts(), core.Func(func(cx *core.Scope) core.Node {
				host = tokeninput.HostOf(cx)
				return nil
			}))},
		}
	}, contract.Desktop)

	if host == nil || host.InputRef() == nil {
		t.Fatal("HostOf should return a host with InputRef")
	}
	app.Focus("id:input")
	app.Type("id:input", "@al")

	var draft string
	var focused bool
	app.Post(func() {
		draft = host.Draft()
		focused = host.Focused()
		host.SetMenuOpen(true)
	})
	app.Settle()
	if draft != "@al" || !focused || !app.Find("id:input").Props.Expanded {
		t.Fatalf("host state: draft=%q focused=%v expanded=%v", draft, focused, app.Find("id:input").Props.Expanded)
	}

	// While menu is open, Enter does not commit the draft as a raw token.
	app.Submit("id:input")
	if len(ctl.Value()) != 0 {
		t.Fatalf("Enter should be suspended while menu is open: %q", ctl.Value())
	}

	// Trigger menu inserts resolved token and clears draft.
	app.Post(func() {
		if err := host.ReplaceDraft("@alice", "", behavior.ReasonSelect); err != nil {
			t.Errorf("ReplaceDraft: %v", err)
		}
		host.SetMenuOpen(false)
	})
	app.Settle()
	if got := ctl.Value(); !slices.Equal(got, []string{"@alice"}) || app.Find("id:input").Text != "" {
		t.Fatalf("after ReplaceDraft: value=%q text=%q", got, app.Find("id:input").Text)
	}
	if app.Find("id:input").Props.Expanded {
		t.Fatal("Expanded should clear when menu closes")
	}
}
