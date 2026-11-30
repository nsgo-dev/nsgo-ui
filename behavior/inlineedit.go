package behavior

import (
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
)

// InlineEditOptions configures an InlineEdit.
type InlineEditOptions struct {
	// Value returns the saved text the editor starts from. Tracked.
	Value func() string
	// OnCommit saves text, returning false to refuse it: the editor stays
	// open with the text, and keeps the focus. Reason is ReasonKeyboard for
	// Enter and Tab, ReasonBlur for the focus leaving, ReasonImperative for
	// Save. Nil accepts every text.
	OnCommit func(text string, reason Reason) bool
	// OnCancel runs as editing ends without saving: ReasonEscapeKey, or
	// ReasonImperative for Cancel.
	OnCancel func(reason Reason)
	// OnEditingChange reports editing starting and ending with why.
	OnEditingChange func(editing bool, reason Reason)
	// Disabled keeps editing from starting.
	Disabled func() bool
	// StartOnPress starts editing on a single press instead of a double
	// one.
	StartOnPress bool
	// KeyHandler, when set, wraps the handlers of Escape, Tab and
	// Shift+Tab, as primitive.KeyHandler does so the changes they make
	// report the keyboard as their source.
	KeyHandler func(cx *core.Scope, fn func()) func()
	// KeepSelection leaves the caret at the end instead of selecting the
	// text as editing starts.
	KeepSelection bool
}

// InlineEdit is text shown in place that turns into an input to edit it,
// as a renamable row or a title: Enter, F2 or a double press on the
// preview start editing; Enter saves, Escape cancels, Tab saves and moves
// on to the next Tab stop (Shift+Tab to the previous), and the focus
// leaving saves. OnCommit may refuse a text, keeping the editor open.
// After Enter or Escape the focus returns to the preview. Render it with
// Node, or bind your own views with Preview and Input.
type InlineEdit struct {
	cx      *core.Scope
	opts    InlineEditOptions
	editing *core.Signal[bool]
	draft   *core.Signal[string]
	focused *core.Signal[bool]
	preview *core.Ref
	input   *core.Ref
	// ending is set while editing ends on purpose, so the blur that
	// follows does not save again; refused after Enter saved a text
	// OnCommit refused, for the platforms that blur an input on Enter.
	ending, refused bool
}

// NewInlineEdit creates an InlineEdit owned by cx.
func NewInlineEdit(cx *core.Scope, opts InlineEditOptions) *InlineEdit {
	if opts.Value == nil {
		opts.Value = func() string { return "" }
	}
	return &InlineEdit{
		cx:      cx,
		opts:    opts,
		editing: core.NewSignal(cx, false),
		draft:   core.NewSignal(cx, ""),
		focused: core.NewSignal(cx, false),
		preview: new(core.Ref),
		input:   new(core.Ref),
	}
}

// Editing reports whether the editor is open. Tracked.
func (e *InlineEdit) Editing() bool { return e.editing.Get() }

// Draft returns the text being edited. Tracked.
func (e *InlineEdit) Draft() string { return e.draft.Get() }

// SetDraft replaces the text being edited.
func (e *InlineEdit) SetDraft(text string) { e.draft.Set(text) }

func (e *InlineEdit) disabled() bool {
	return e.opts.Disabled != nil && core.Untracked(e.cx, e.opts.Disabled)
}

func (e *InlineEdit) setEditing(on bool, reason Reason) {
	e.editing.Set(on)
	if e.opts.OnEditingChange != nil {
		e.opts.OnEditingChange(on, reason)
	}
}

// Start opens the editor with the saved text and focuses it; false while
// disabled or already editing.
func (e *InlineEdit) Start(reason Reason) bool {
	if e.editing.GetUntracked() || e.disabled() {
		return false
	}
	text := core.Untracked(e.cx, e.opts.Value)
	e.draft.Set(text)
	e.setEditing(true, reason)
	e.cx.Post(func() {
		if !e.editing.GetUntracked() {
			return
		}
		e.input.Focus()
		if !e.opts.KeepSelection {
			e.input.SetSelection(0, utf8.RuneCountInString(text))
		}
	})
	return true
}

// Save commits the draft for reason and closes the editor, unless
// OnCommit refuses it; it reports whether it closed.
func (e *InlineEdit) Save(reason Reason) bool {
	if !e.editing.GetUntracked() {
		return false
	}
	if e.opts.OnCommit != nil && !e.opts.OnCommit(e.draft.GetUntracked(), reason) {
		return false
	}
	e.setEditing(false, reason)
	return true
}

// Cancel closes the editor without saving.
func (e *InlineEdit) Cancel(reason Reason) {
	if !e.editing.GetUntracked() {
		return
	}
	e.setEditing(false, reason)
	if e.opts.OnCancel != nil {
		e.opts.OnCancel(reason)
	}
}

// end closes the editor by a key, then focuses the preview again.
func (e *InlineEdit) end(save bool, reason Reason) {
	e.ending = true
	defer func() { e.ending = false }()
	if save {
		if !e.Save(reason) {
			e.keep()
			return
		}
	} else {
		e.Cancel(reason)
	}
	e.cx.Post(func() { e.preview.Focus() })
}

// keep keeps the focus in the editor after a refused save.
func (e *InlineEdit) keep() {
	e.refused = true
	e.cx.Post(func() {
		e.refused = false
		if e.editing.GetUntracked() && !e.input.HoldsFocus() {
			e.input.Focus()
		}
	})
}

// move saves, then moves the focus to the next or previous Tab stop.
func (e *InlineEdit) move(back bool) {
	e.ending = true
	defer func() { e.ending = false }()
	if !e.Save(ReasonKeyboard) {
		return
	}
	dir := core.FocusDirNext
	if back {
		dir = core.FocusDirPrev
	}
	core.MoveFocus(e.cx, dir, true)
}

// Preview binds v as the text shown while not editing: a focusable
// button (unless v has a role) that Enter, F2 or a double press (a single
// one with StartOnPress) turn into the editor.
func (e *InlineEdit) Preview(v core.View) core.View {
	if v.Ref != nil {
		e.preview = v.Ref
	}
	v.Ref = e.preview
	if v.Role == core.RoleNone {
		v.Role = core.RoleButton
	}
	if v.Disabled == nil {
		v.Disabled = e.opts.Disabled
	}
	onPress, onKey := v.OnPress, v.OnKeyDown
	v.OnPress = func(ev core.PressEvent) {
		if onPress != nil {
			onPress(ev)
		}
		switch {
		case ev.Keyboard:
			e.Start(ReasonKeyboard)
		case e.opts.StartOnPress || ev.Clicks >= 2:
			e.Start(ReasonItemPress)
		}
	}
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if onKey != nil && onKey(ev) {
			return true
		}
		if ev.Key == "f2" && !ev.Modifiers.Shift && !ev.Modifiers.Control && !ev.Modifiers.Alt && !ev.Modifiers.Platform {
			return e.Start(ReasonKeyboard)
		}
		return false
	}
	return v
}

// Input binds in as the editor: the draft as its value, Enter saving
// (SubmitBehaviorSubmit unless in sets one),
// the focus leaving saving, and its Ref kept or made. Escape and Tab are
// bound by Keys, which Node places.
func (e *InlineEdit) Input(in core.Input) core.Input {
	if in.Ref != nil {
		e.input = in.Ref
	}
	in.Ref = e.input
	in.Value = e.draft.Get
	if in.SubmitBehavior == core.SubmitBehaviorDefault {
		// Enter saves without the platform taking the focus away, so a
		// refused text keeps it.
		in.SubmitBehavior = core.SubmitBehaviorSubmit
	}
	onChange, onSubmit, onFocus, onBlur := in.OnChange, in.OnSubmit, in.OnFocus, in.OnBlur
	in.OnChange = func(text string) {
		e.draft.Set(text)
		if onChange != nil {
			onChange(text)
		}
	}
	in.OnSubmit = func(text string) {
		e.draft.Set(text)
		if onSubmit != nil {
			onSubmit(text)
		}
		e.end(true, ReasonKeyboard)
	}
	in.OnFocus = func() {
		e.focused.Set(true)
		if onFocus != nil {
			onFocus()
		}
	}
	in.OnBlur = func() {
		e.focused.Set(false)
		if onBlur != nil {
			onBlur()
		}
		if e.ending || e.refused || !e.editing.GetUntracked() {
			return
		}
		if !e.Save(ReasonBlur) {
			e.keep()
		}
	}
	return in
}

// Keys returns a node binding Escape, Tab and Shift+Tab while the editor
// has the focus.
func (e *InlineEdit) Keys() core.Node {
	return core.Show{
		When: func() bool { return e.editing.Get() && e.focused.Get() },
		Then: func(cx *core.Scope) core.Node {
			bind := func(key string, fn func()) {
				if e.opts.KeyHandler != nil {
					fn = e.opts.KeyHandler(cx, fn)
				}
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways}, fn)
			}
			bind("escape", func() { e.end(false, ReasonEscapeKey) })
			bind("tab", func() { e.move(false) })
			bind("shift+tab", func() { e.move(true) })
			return nil
		},
	}
}

// Node renders preview while not editing and input while editing, both
// bound, with the keys.
func (e *InlineEdit) Node(preview core.View, input core.Input) core.Node {
	return core.Group{
		core.Show{
			When: e.editing.Get,
			Then: func(*core.Scope) core.Node { return e.Input(input) },
			Else: func(*core.Scope) core.Node { return e.Preview(preview) },
		},
		e.Keys(),
	}
}
