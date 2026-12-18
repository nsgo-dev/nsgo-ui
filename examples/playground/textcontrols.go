package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/button"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/input"
	"github.com/nsgo-dev/nsgo-ui/pkg/label"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/textarea"
	"github.com/nsgo-dev/nsgo/core"
)

// textControlsSection shows the headless button, input, textarea and label:
// a searchable input with Clear and Escape, an input refusing digits, an
// auto-resizing textarea that submits with Mod+Enter, submit and reset
// buttons with a slow action, and a disabled button kept focusable.
func textControlsSection(t theme) core.Node {
	return agent.Section{
		Label: "Text controls",
		Style: t.card(),
		Children: []core.Node{
			title("Text controls"),
			core.Func(textControls),
		},
	}
}

func textControls(cx *core.Scope) core.Node {
	t := newTheme(cx)
	sent := core.NewSignal(cx, "Nothing sent yet")
	refused := core.NewSignal(cx, "")
	cityRef := new(core.Ref)
	box := t.control().Merge(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4})

	return form.Root{
		OnSubmit: func(v form.Values, d *primitive.Details) {
			sent.Set(fmt.Sprintf("Sent %q from %s (%s)", v.String("message"), v.String("city"), d.Source))
		},
		View: core.View{Label: "Message form", Style: core.Style{Gap: 8}, Children: []core.Node{
			field.Root{Label: "Search", View: core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
				label.Root{View: core.View{Style: t.caption()}, Text: "Search (Escape clears, then closes)"},
				input.Group{View: core.View{TestID: "tc-search-group", Style: box, Class: "data-focused:opacity-100 opacity-90",
					Children: []core.Node{
						core.Text{Content: "⌕"},
						input.Root{View: core.Input{TestID: "tc-search", Placeholder: "Search", Style: core.Style{FlexGrow: 1}}, ClearOnEscape: true},
						input.Clear{View: core.View{TestID: "tc-search-clear", Label: "Clear search", Children: text("×")}},
					}}},
			}}},
			label.Root{For: cityRef, Text: "City (letters only)", View: core.View{TestID: "tc-city-label", Style: t.caption()}},
			input.Root{Name: "city", DefaultValue: "Oslo",
				View: core.Input{Ref: cityRef, TestID: "tc-city", Style: t.control()},
				OnValueChange: func(v string, d *primitive.Details) {
					if strings.ContainsAny(v, "0123456789") {
						d.Cancel()
						refused.Set("Digits are refused; the caret stays where it was")
						return
					}
					refused.Set("")
				}},
			core.Text{TestID: "tc-city-refused", Style: t.caption(), ContentFunc: refused.Get},
			field.Root{Label: "Message", Name: "message", Required: always, MaxLength: 280, View: core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
				field.Label{View: core.View{Style: t.caption()}},
				textarea.Root{View: core.Input{TestID: "tc-message", Placeholder: "Write a message (Mod+Enter sends)", Style: t.control()},
					AutoResize: true, MinHeight: 48, MaxHeight: 120},
				field.Error{View: core.View{Style: t.caption().Merge(core.Style{Color: t.Danger()})}},
			}}},
			hstack(8,
				button.Root{Type: button.Submit,
					View: core.View{TestID: "tc-send", Label: "Send", Style: t.control(), Class: "data-pending:opacity-60", Children: text("Send")},
					OnAction: func(_ *primitive.Details, done func(error)) {
						cx.AfterFunc(300*time.Millisecond, func() { done(nil) })
					},
					PendingAnnouncement: "Sending"},
				button.Root{Type: button.Reset, View: core.View{TestID: "tc-reset", Label: "Reset", Style: t.control(), Children: text("Reset")}},
				button.Root{FocusableWhenDisabled: true,
					View: core.View{TestID: "tc-archive", Label: "Archive", Disabled: always, Style: t.control(),
						Class: "data-disabled:opacity-50", Children: text("Archive")}},
			),
			core.Text{TestID: "tc-sent", Style: t.caption(), ContentFunc: sent.Get},
		}},
	}
}
