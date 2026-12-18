package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/otpinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/passwordinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo/core"
)

// formInputsSection showcases the v0.5 additions to numberinput, otpinput,
// passwordinput and tokeninput: scrub area and cursor, slot groups and fake
// carets, caps lock and re-hide on submit/reset, codecs, revert deletion,
// Mod+Enter submit and async token resolution.
func formInputsSection(t theme) core.Node {
	return agent.Section{
		Label: "Form inputs",
		Style: t.card(),
		Children: []core.Node{
			title("Form inputs"),
			core.Func(formInputs),
		},
	}
}

func formInputs(cx *core.Scope) core.Node {
	t := newTheme(cx)
	scale := core.NewSignal(cx, 1.0)
	scaleCommitted := core.NewSignal(cx, "1")
	otpCommitted := core.NewSignal(cx, "")
	secretSubmitted := core.NewSignal(cx, "")
	codec := tokeninput.DelimitedCodec(",", '\\')

	// Number input with ScrubArea, ScrubAreaCursor, Group, SmallStep and at-bound steppers.
	numInput := numberinput.Root{
		Min:           0.5,
		Max:           4.0,
		Step:          0.5,
		SmallStep:     0.1,
		Value:         scale.Get,
		OnValueChange: func(v float64, _ *primitive.Details) { scale.Set(v) },
		OnValueCommit: func(v float64, d *primitive.Details) {
			scaleCommitted.Set(fmt.Sprintf("%.1f (%s)", v, d.Reason))
		},
		View: core.View{
			Label: "Zoom scale",
			Style: core.Style{Gap: 6},
			Children: []core.Node{
				numberinput.ScrubArea{
					PixelsPerStep: 8,
					View: core.View{
						TestID: "fi-scrub",
						Style:  core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter},
						Children: []core.Node{
							core.Text{Content: "Zoom (drag to scrub, Alt for 0.1)"},
							core.Text{TestID: "fi-scale-committed", Style: t.caption(), ContentFunc: scaleCommitted.Get},
							numberinput.ScrubAreaCursor{View: core.View{
								TestID: "fi-scrub-cursor",
								Style:  core.Style{Width: core.Pt(12), Height: core.Pt(12), Background: t.Accent()},
							}},
						},
					},
				},
				numberinput.Group{View: core.View{
					TestID: "fi-num-group",
					Style:  core.Style{Direction: core.Row, Gap: 4, AlignItems: core.AlignCenter},
					Children: []core.Node{
						numberinput.Decrement{View: core.View{TestID: "fi-dec", Label: "Decrease zoom", Class: "data-at-bound:opacity-50", Style: t.control(), Children: text("−")}},
						numberinput.Input{View: core.Input{TestID: "fi-num", Style: t.control().Merge(core.Style{Width: core.Pt(72)})}},
						numberinput.Increment{View: core.View{TestID: "fi-inc", Label: "Increase zoom", Class: "data-at-bound:opacity-50", Style: t.control(), Children: text("+")}},
					},
				}},
			},
		},
	}

	// OTP input with Group, Separator, Caret, PatternAlphanumeric and OnValueCommit.
	slotWithCaret := func(i int) core.Node {
		return core.View{
			Style: core.Style{Width: core.Pt(34), Height: core.Pt(34), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			Children: []core.Node{
				otpinput.Slot{Index: i, View: core.Input{TestID: fmt.Sprintf("fi-otp-%d", i), Style: t.control().Merge(core.Style{Width: core.Pt(34)})}},
				otpinput.Caret{Index: i, View: core.View{
					TestID: fmt.Sprintf("fi-caret-%d", i),
					Style:  core.Style{Width: core.Pt(2), Height: core.Pt(16), Background: t.Accent()},
				}},
			},
		}
	}
	otpInput := otpinput.Root{
		Length:  6,
		Pattern: otpinput.PatternAlphanumeric,
		Public:  true,
		OnValueCommit: func(v string, _ *primitive.Details) {
			otpCommitted.Set(v)
		},
		View: core.View{
			Label: "Recovery key",
			Style: core.Style{Gap: 6},
			Children: []core.Node{
				hstack(8,
					core.Text{Content: "Recovery key (alphanumeric, Mod+Z undo)"},
					core.Text{TestID: "fi-otp-committed", Style: t.caption(), ContentFunc: otpCommitted.Get},
				),
				hstack(6,
					otpinput.Group{View: core.View{TestID: "fi-otp-g1", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
						slotWithCaret(0), slotWithCaret(1), slotWithCaret(2),
					}}},
					otpinput.Separator{View: core.View{TestID: "fi-otp-sep", Children: text("–")}},
					otpinput.Group{View: core.View{TestID: "fi-otp-g2", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
						slotWithCaret(3), slotWithCaret(4), slotWithCaret(5),
					}}},
				),
			},
		},
	}

	// Password input inside a form: CapsLock indicator and re-hide on submit/reset.
	pwdForm := form.Root{
		OnSubmit: func(vals primitive.FormValues, _ *primitive.Details) {
			secretSubmitted.Set(fmt.Sprintf("submitted (%d chars)", len(vals.String("secret"))))
		},
		View: core.View{
			Label: "Secret form",
			Style: core.Style{Gap: 6},
			Children: []core.Node{
				passwordinput.Root{
					Name:         "secret",
					DefaultValue: "hunter2",
					View: core.View{
						Label: "Signing secret",
						Style: core.Style{Gap: 4},
						Children: []core.Node{
							hstack(6,
								passwordinput.Input{View: core.Input{TestID: "fi-pwd", Style: t.control().Merge(core.Style{Width: core.Pt(180)})}},
								passwordinput.Toggle{View: core.View{TestID: "fi-pwd-toggle", Label: "Toggle signing secret", Style: t.control(), Children: text("Show")}},
								form.Submit{View: core.View{TestID: "fi-pwd-submit", Style: t.control(), Children: text("Save")}},
								form.ResetButton{View: core.View{TestID: "fi-pwd-reset", Style: t.control(), Children: text("Reset")}},
							),
							passwordinput.CapsLock{View: core.View{TestID: "fi-caps", Style: t.caption(), Children: text("Caps Lock is on")}},
							core.Text{TestID: "fi-pwd-status", Style: t.caption(), ContentFunc: secretSubmitted.Get},
						},
					},
				},
			},
		},
	}

	// Token input with Codec, DeleteRevert, SubmitModEnter and async Resolve.
	tokInput := tokeninput.Root{
		DefaultValue:   []string{"ops@example.com"},
		Codec:          &codec,
		Deletion:       tokeninput.DeleteRevert,
		SubmitShortcut: tokeninput.SubmitModEnter,
		Resolve: func(tok string, _ *primitive.Details, done func(string, error)) {
			cx.AfterFunc(120*time.Millisecond, func() {
				if !strings.Contains(tok, "@") {
					done("", errors.New("must be an email"))
					return
				}
				done(strings.ToLower(tok), nil)
			})
		},
		View: core.View{
			Label: "Reviewers",
			Style: core.Style{Gap: 6},
			Children: []core.Node{
				core.Text{Content: "Reviewers (Mod+Enter to add, Backspace reverts)"},
				hstack(6,
					tokeninput.List{
						View: core.View{TestID: "fi-tok-list", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 4}},
						Row: func(cx *core.Scope, token func() string) core.Node {
							tok := token()
							return tokeninput.Token{View: core.View{
								TestID: "fi-tok-" + tok,
								Class:  "data-pending:opacity-50 data-unresolved:opacity-25",
								Style:  t.control().Merge(core.Style{Direction: core.Row, Gap: 4}),
								Children: []core.Node{
									core.Text{ContentFunc: token},
									tokeninput.Remove{View: core.View{TestID: "fi-rm-" + tok, Label: "Remove " + tok, Children: text("×")}},
								},
							}}
						},
					},
					tokeninput.Input{View: core.Input{TestID: "fi-tok-input", Placeholder: "name@example.com", Style: t.control().Merge(core.Style{Width: core.Pt(180)})}},
				),
			},
		},
	}

	return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{
		numInput,
		otpInput,
		pwdForm,
		tokInput,
	}}
}
