// Package textarea is a headless, unstyled multi-line text input built on
// base.Input, which can grow with its text and submit with a shortcut.
//
//	textarea.Root{
//		View:       core.Input{Label: "Message", Placeholder: "Write a message"},
//		AutoResize: true, MinHeight: 40, MaxHeight: 160,
//		OnSubmit:   func(text string, _ *primitive.Details) { send(text) },
//	}
//
// A Root owns its text as an input.Root does: controlled through Value or
// uncontrolled from DefaultValue, OnValueChange runs before each change with
// its Reason and Source and can cancel it, and a refused change puts the
// text and the caret back. Inside a field.Root and a form.Root it takes the
// field's label and states and submits its text under Name. It shows
// data-slot "textarea" and the states an input.Root shows; inside an
// input.Group the group shows them too, and an input.Clear empties it.
//
// With AutoResize the textarea grows with its lines from MinHeight to
// MaxHeight and scrolls past it; without it the textarea keeps MinHeight
// unless its style sizes it.
//
// OnSubmit makes SubmitShortcut submit the text: Mod+Enter by default
// (SubmitModEnter), leaving Enter for new lines, or Enter with
// SubmitEnter, leaving Shift+Enter for new lines. Without OnSubmit the
// shortcut submits an enclosing form.Root, and does nothing outside one.
// The shortcut never submits while an input method is composing text, whose
// Enter commits the composition.
//
// It registers a "textarea" component with the active agent.Bridge
// exposing "value" with the "setValue", "clear" and "submit" actions.
package textarea

import (
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/textfield"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// SubmitShortcut is the key that submits a textarea.
type SubmitShortcut uint8

const (
	// SubmitModEnter submits on Mod+Enter (Command on Apple platforms,
	// Control elsewhere); Enter inserts a new line. It is the default.
	SubmitModEnter SubmitShortcut = iota
	// SubmitEnter submits on Enter, the software keyboard's return key
	// included; Shift+Enter inserts a new line.
	SubmitEnter
)

// Root is a multi-line text input. Its View is the platform field
// (base.Input, always Multiline); View.Label names it (the enclosing
// field's label, else its placeholder, when empty) and View.Disabled
// disables it. The Root owns View.Value and View.DefaultValue;
// View.OnChange runs after the Root took the text.
type Root struct {
	View core.Input
	// Value makes the text controlled; OnValueChange must store accepted
	// values.
	Value func() string
	// DefaultValue is the initial text when Value is nil.
	DefaultValue string
	// OnValueChange runs before each change; Details.Cancel keeps the text.
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and sets the text from outside.
	Controller *primitive.StateController[string]
	// Name is what an enclosing form.Root submits the text under; empty
	// takes the enclosing field.Root's Name.
	Name string
	// ReadOnly keeps the textarea focusable and its text selectable and
	// submitted, but stops a person or an agent from changing it.
	ReadOnly func() bool
	// ClearOnEscape makes Escape empty the filled textarea while it has the
	// focus, before an enclosing dialog closes.
	ClearOnEscape bool
	// AutoResize grows the textarea with its lines from MinHeight to
	// MaxHeight; past MaxHeight it scrolls.
	AutoResize bool
	// MinHeight is the textarea's least height, and its height without
	// AutoResize; MaxHeight caps AutoResize. 0 sets none.
	MinHeight, MaxHeight core.Points
	// OnSubmit runs with the text when SubmitShortcut is pressed, for
	// behavior.ReasonSubmit, or for an agent's "submit".
	OnSubmit func(value string, details *primitive.Details)
	// SubmitShortcut picks the key that submits.
	SubmitShortcut SubmitShortcut
}

// Render implements core.Node.
func (r Root) Render(cx *core.Scope) core.Node {
	in := r.View
	if in.Value != nil && r.Value == nil {
		r.Value = in.Value
	}
	if r.DefaultValue == "" {
		r.DefaultValue = in.DefaultValue
	}
	f := textfield.New(cx, textfield.Options{
		Kind:          "textarea",
		Slot:          primitive.Slot("textarea", ""),
		Input:         in,
		Value:         r.Value,
		DefaultValue:  r.DefaultValue,
		OnValueChange: r.OnValueChange,
		OnValueCommit: r.OnValueCommit,
		Controller:    r.Controller,
		Name:          r.Name,
		ReadOnly:      r.ReadOnly,
		ClearOnEscape: r.ClearOnEscape,
	})
	in = f.Bind(in)
	in.Multiline = true
	in.Style = r.size().Merge(in.Style)
	f.Comp.SetState(func() map[string]any {
		st := map[string]any{"autoResize": r.AutoResize}
		if core.Untracked(cx, f.Filled) {
			st["filled"] = true
		}
		return st
	})

	submits := r.OnSubmit != nil || primitive.FormOf(cx) != nil
	submit := func(reason behavior.Reason) bool {
		if !submits || core.Untracked(cx, f.Composing) {
			return false
		}
		if r.OnSubmit == nil {
			return primitive.ImplicitSubmit(cx)
		}
		r.OnSubmit(f.State.Peek(), primitive.NewDetails(cx, reason))
		return true
	}
	if submits && r.SubmitShortcut == SubmitEnter {
		if in.SubmitBehavior == core.SubmitBehaviorDefault {
			in.SubmitBehavior = core.SubmitBehaviorSubmit
		}
		own := in.OnSubmit
		in.OnSubmit = func(text string) {
			if own != nil {
				own(text)
			}
			primitive.KeyHandler(cx, func() { submit(behavior.ReasonSubmit) })()
		}
	}
	f.Comp.Action("submit", func([]any) (any, error) {
		v := f.State.Peek()
		if r.OnSubmit != nil {
			r.OnSubmit(v, primitive.NewDetails(cx, behavior.ReasonSubmit))
		} else {
			primitive.ImplicitSubmit(cx)
		}
		return v, nil
	})

	if submits {
		f.OnKey(func(ev core.KeyEvent) bool {
			if ev.Key != "enter" || ev.Modifiers.Alt {
				return false
			}
			switch {
			case r.SubmitShortcut == SubmitModEnter && f.IsMod(ev) && !ev.Modifiers.Shift:
				return submit(behavior.ReasonSubmit)
			case r.SubmitShortcut == SubmitEnter && ev.Modifiers.Shift && !ev.Modifiers.Control && !ev.Modifiers.Platform:
				newLine(f)
				return true
			}
			return false
		})
	}
	return in
}

// size is the textarea's height: between MinHeight and MaxHeight with
// AutoResize, else MinHeight.
func (r Root) size() core.Style {
	var st core.Style
	if r.MinHeight > 0 {
		st.MinHeight = core.Pt(r.MinHeight)
		if !r.AutoResize {
			st.Height = core.Pt(r.MinHeight)
		}
	}
	if r.AutoResize && r.MaxHeight > 0 {
		st.MaxHeight = core.Pt(r.MaxHeight)
	}
	return st
}

// newLine puts a line break in place of the selection, as Shift+Enter does
// while Enter submits.
func newLine(f *textfield.Field) {
	if !core.Untracked(f.Comp.Scope(), f.Editable) {
		return
	}
	text := utf16.Encode([]rune(f.State.Peek()))
	sel := f.Selection()
	start, end := min(sel.Start, len(text)), min(sel.End, len(text))
	if start > end {
		start, end = end, start
	}
	next := string(utf16.Decode(text[:start])) + "\n" + string(utf16.Decode(text[end:]))
	if f.State.Set(next, behavior.ReasonInputChange) && f.State.Peek() == next {
		f.Comp.Scope().Post(func() { f.Ref.SetSelection(start+1, start+1) })
	}
}
