// Package otpinput is a headless one-time code input: a row of single
// character slots.
//
// A Root holds the code, a string of at most Length characters, and
// registers an "otpinput" component with the active agent.Bridge. Its parts
// are Slot (a text field showing one character), optional Group and
// Separator parts for visually grouping slots, and an optional Caret part
// showing a fake caret when an empty slot has the focus:
//
//	otpinput.Root{
//		Length:     6,
//		Pattern:    otpinput.PatternDigits,
//		OnComplete: verify,
//		View: core.View{Label: "Verification code", Children: []core.Node{
//			otpinput.Group{View: core.View{Children: []core.Node{
//				otpinput.Slot{Index: 0}, otpinput.Slot{Index: 1}, otpinput.Slot{Index: 2},
//			}}},
//			otpinput.Separator{View: core.View{Children: []core.Node{core.Text{Content: "-"}}}},
//			otpinput.Group{View: core.View{Children: []core.Node{
//				otpinput.Slot{Index: 3}, otpinput.Slot{Index: 4}, otpinput.Slot{Index: 5},
//			}}},
//		}},
//	}
//
// The code has no gaps: focusing a slot past its end moves the focus to the
// first empty slot, and Tab from the first empty slot leaves the code.
// Typing a character fills the focused slot, replacing what it held, and
// moves to the next one; a character refused by Accept (or Pattern when
// Accept is nil) is ignored, and only ASCII digits are accepted by default.
// Backspace clears the focused slot, or on an empty slot the one before it,
// and moves back. Left and Right move between the filled slots (mirrored in
// RTL). Mod+Z undoes and Mod+Shift+Z (or Ctrl+Y off Apple platforms) redoes
// edits through behavior.UndoStack. Pasting, or the platform's one-time code
// autofill, spreads the text across the slots from the focused one, after
// removing spaces and dashes; a text with a refused character is ignored as
// a whole, and one of Length characters or more replaces the code.
// OnValueCommit and OnComplete run each time a change leaves every slot
// filled. Inside a field.Root the slots take the field's label, description,
// error and invalid, required and disabled states.
//
// The code is an agent.Secret unless Public is set: agents read only
// "length" and "complete", and act with "setValue", which sets the whole
// code at once, and "clear".
package otpinput

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// DefaultLength is the slot count of a Root whose Length is 0 or less.
const DefaultLength = 6

// Pattern is a preset character filter for Root.Pattern.
type Pattern uint8

const (
	// PatternDigits accepts ASCII digits 0-9 (the default).
	PatternDigits Pattern = iota
	// PatternLetters accepts ASCII letters A-Z and a-z.
	PatternLetters
	// PatternAlphanumeric accepts ASCII digits and letters.
	PatternAlphanumeric
)

// SlotState describes the reactive state of one slot, including whether it
// should display a fake caret (focused, empty, enabled and editable).
type SlotState struct {
	Char         string
	Focused      bool
	Filled       bool
	HasFakeCaret bool
}

var rootKey = core.NewKey[*root]("nsgo-ui/otpinput.root", nil)

// Root is a one-time code input. Its View is the element holding the
// slots; View.Label names the input for agents and the slots (the enclosing
// field's label when empty) and View.Disabled disables every slot.
type Root struct {
	View core.View
	// Length is the number of characters; DefaultLength when 0 or less.
	Length int
	// Value makes the code controlled; OnValueChange must store accepted
	// codes.
	Value func() string
	// DefaultValue is the initial code when Value is nil.
	DefaultValue string
	// OnValueChange runs before each change; Details.Cancel keeps the code.
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports the code when a change leaves every slot filled;
	// it cannot cancel it.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and sets the code from outside.
	Controller *primitive.StateController[string]
	// Name is what an enclosing form.Root submits the value under; empty
	// takes the enclosing field.Root's Name. A code with empty slots fails
	// with primitive.TooShort.
	Name string
	// ReadOnly makes the slots read-only and stops a person or an agent from
	// changing the code.
	ReadOnly func() bool
	// OnComplete runs after a change leaves the code Length characters long.
	OnComplete func(value string)
	// Pattern selects a preset character filter when Accept is nil:
	// PatternDigits (default), PatternLetters, or PatternAlphanumeric.
	Pattern Pattern
	// Accept reports whether a slot takes r; overrides Pattern when non-nil.
	Accept func(r rune) bool
	// Masked hides the slots' characters.
	Masked bool
	// Public lets agents read the code, which is otherwise a secret.
	Public bool
}

type root struct {
	cx         *core.Scope
	comp       *primitive.Component
	state      *primitive.State[string]
	undo       *behavior.UndoStack[string]
	undoing    bool
	length     int
	pattern    Pattern
	accept     func(rune) bool
	customAcc  bool
	onComplete func(string)
	labelled   bool
	masked     bool
	digits     bool
	slots      map[int]*core.Ref
	focused    *core.Signal[int]
	// blurred is the slot that has just lost the focus, or -1.
	blurred int
}

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("otpinput." + part + " must be rendered inside otpinput.Root")
	}
	return r
}

func isDigit(r rune) bool        { return r >= '0' && r <= '9' }
func isLetter(r rune) bool       { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }
func isAlphanumeric(r rune) bool { return isDigit(r) || isLetter(r) }

// SlotStateOf returns a reactive reader of the SlotState for slot index
// inside an otpinput.Root.
func SlotStateOf(cx *core.Scope, index int) func() SlotState {
	r := use(cx, "SlotStateOf")
	return func() SlotState {
		return r.slotState(index)
	}
}

func (r *root) slotState(index int) SlotState {
	code := r.code()
	var ch string
	filled := index >= 0 && index < len(code)
	if filled {
		ch = string(code[index])
	}
	focused := r.focused.Get() == index
	fakeCaret := focused && !filled && !r.comp.Disabled() && !r.comp.ReadOnly()
	return SlotState{
		Char:         ch,
		Focused:      focused,
		Filled:       filled,
		HasFakeCaret: fakeCaret,
	}
}

// Render implements core.Node.
func (o Root) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "otpinput",
		Label:     o.View.Label,
		LabelFunc: o.View.LabelFunc,
		Ref:       primitive.RefOr(o.View.Ref),
		Disabled:  o.View.Disabled,
		ReadOnly:  o.ReadOnly,
		Secret:    !o.Public,
	})
	r := &root{
		cx:         cx,
		comp:       comp,
		length:     o.Length,
		pattern:    o.Pattern,
		accept:     o.Accept,
		customAcc:  o.Accept != nil,
		onComplete: o.OnComplete,
		labelled:   o.View.Label != "" || o.View.LabelFunc != nil,
		masked:     o.Masked,
		digits:     o.Accept == nil && o.Pattern == PatternDigits,
		slots:      map[int]*core.Ref{},
		focused:    core.NewSignal(cx, -1),
		blurred:    -1,
	}
	if r.length <= 0 {
		r.length = DefaultLength
	}
	if r.accept == nil {
		switch r.pattern {
		case PatternLetters:
			r.accept = isLetter
		case PatternAlphanumeric:
			r.accept = isAlphanumeric
		default:
			r.accept = isDigit
		}
	}
	var onCommit func(string, *primitive.Details)
	if o.OnValueCommit != nil {
		onCommit = func(v string, d *primitive.Details) {
			if len([]rune(v)) == r.length {
				o.OnValueCommit(v, d)
			}
		}
	}
	r.state = primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    o.Value,
		Default:  r.fit(o.DefaultValue),
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: o.OnValueChange,
		OnCommit: onCommit,
	})
	r.undo = behavior.NewUndoStack(cx, behavior.UndoOptions[string]{
		Initial:  r.state.Peek(),
		Equal:    func(a, b string) bool { return a == b },
		Disabled: primitive.Any(comp.Disabled, comp.ReadOnly),
		OnRestore: func(code string, reason behavior.Reason) {
			r.undoing = true
			defer func() { r.undoing = false }()
			if r.apply(code, reason) == nil {
				r.focus(min(len([]rune(r.state.Peek())), r.length-1))
			}
		},
	})
	o.Controller.Attach(cx, r.state)
	primitive.RegisterState(comp, r.state, primitive.FormValue{
		Name: o.Name,
		Check: func() []primitive.ValidityKey {
			if n := len(r.code()); n > 0 && n < r.length {
				return []primitive.ValidityKey{primitive.TooShort}
			}
			return nil
		},
		Reset: func() bool {
			changed := r.state.Reset()
			r.undo.Reset(r.state.Peek())
			return changed
		},
		Focus: func() { r.focus(min(len(r.peek()), r.length-1)) },
	})
	rootKey.Provide(cx, r)

	primitive.Expose(comp, "value", r.state)
	comp.SetState(func() map[string]any {
		return map[string]any{"length": r.length, "complete": len(r.code()) == r.length}
	})
	comp.Action("setValue", func(args []any) (any, error) {
		text, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		code, err := r.clean(text)
		if err != nil {
			return nil, err
		}
		if len(code) > r.length {
			return nil, fmt.Errorf("the code has %d characters, more than the %d slots", len(code), r.length)
		}
		return nil, r.apply(string(code), behavior.ReasonImperative)
	})
	comp.Action("clear", func([]any) (any, error) {
		return nil, r.apply("", behavior.ReasonImperative)
	})

	v := o.View
	v.Ref = comp.Ref()
	v.Children = append(v.Children[:len(v.Children):len(v.Children)], r.keys())
	return comp.Root(v)
}

// code returns the code's characters, tracked inside reactive computations.
func (r *root) code() []rune { return []rune(r.state.Get()) }

func (r *root) peek() []rune { return []rune(r.state.Peek()) }

// fit keeps the characters of an initial code the slots accept, up to
// Length.
func (r *root) fit(text string) string {
	var out []rune
	for _, c := range text {
		if r.accept(c) && len(out) < r.length {
			out = append(out, c)
		}
	}
	return string(out)
}

// clean removes spaces and dashes from text, reporting an error when another
// character is one the slots refuse. The error never repeats the text.
func (r *root) clean(text string) ([]rune, error) {
	var out []rune
	for _, c := range text {
		switch {
		case unicode.IsSpace(c) || c == '-' || c >= '‐' && c <= '―':
		case r.accept(c):
			out = append(out, c)
		default:
			if !r.customAcc {
				switch r.pattern {
				case PatternDigits:
					return nil, errors.New("the code may only hold digits")
				case PatternLetters:
					return nil, errors.New("the code may only hold letters")
				case PatternAlphanumeric:
					return nil, errors.New("the code may only hold letters and digits")
				}
			}
			return nil, errors.New("the code holds a character the slots do not accept")
		}
	}
	return out, nil
}

// apply requests code for reason, runs OnComplete when it fills every slot,
// records to the undo stack, and reports why it did not take.
func (r *root) apply(code string, reason behavior.Reason) error {
	if !r.state.Set(code, reason) {
		if r.state.Peek() == code {
			return nil
		}
		if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
			return err
		}
		return primitive.ErrCanceled
	}
	now := r.state.Peek()
	if !r.undoing {
		r.undo.Record(now, "")
	}
	if r.onComplete != nil && len([]rune(now)) == r.length {
		r.onComplete(now)
	}
	return nil
}

// insert writes chars over the code from slot at, replacing the whole code
// when they fill every slot, and moves the focus after them.
func (r *root) insert(at int, chars []rune, reason behavior.Reason) {
	if len(chars) == 0 || core.Untracked(r.cx, r.comp.Disabled) {
		return
	}
	code := r.peek()
	at = min(at, len(code))
	var next []rune
	if len(chars) >= r.length {
		next = chars[:r.length]
		at = 0
	} else {
		next = append(next, code[:at]...)
		next = append(next, chars...)
		if end := at + len(chars); end < len(code) {
			next = append(next, code[end:]...)
		}
		next = next[:min(len(next), r.length)]
	}
	if r.apply(string(next), reason) == nil {
		r.focus(min(at+len(chars), r.length-1))
	}
}

// remove deletes the character in slot at and focuses slot focus.
func (r *root) remove(at, focus int) {
	code := r.peek()
	if at < 0 || at >= len(code) || core.Untracked(r.cx, r.comp.Disabled) {
		return
	}
	next := append(code[:at:at], code[at+1:]...)
	if r.apply(string(next), behavior.ReasonInputChange) == nil {
		r.focus(focus)
	}
}

func (r *root) focus(i int) {
	if ref := r.slots[max(i, 0)]; ref != nil {
		r.cx.Post(ref.Focus)
	}
}

// keys binds Left, Right, Undo and Redo while a slot has the focus.
func (r *root) keys() core.Node {
	return core.Show{
		When: func() bool { return r.focused.Get() >= 0 && !r.comp.Disabled() },
		Then: func(cx *core.Scope) core.Node {
			move := func(key string, delta int) {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: true}, primitive.KeyHandler(cx, func() {
					d := delta
					if cx.Env().RTL() {
						d = -d
					}
					i := r.focused.GetUntracked() + d
					if i >= 0 && i <= min(len(r.peek()), r.length-1) {
						r.focus(i)
					}
				}))
			}
			move("left", -1)
			move("right", 1)
			cx.OnKeyWith("mod+z", core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, func() {
				r.undo.Undo()
			}))
			cx.OnKeyWith("mod+shift+z", core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, func() {
				r.undo.Redo()
			}))
			if !cx.Env().AppleKeys() {
				cx.OnKeyWith("ctrl+y", core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, func() {
					r.undo.Redo()
				}))
			}
			return nil
		},
	}
}

// Group groups a subset of slots with core.RoleGroup, for example two groups
// of three slots separated by a Separator.
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	r := use(cx, "Group")
	return primitive.Part{
		Role:     core.RoleGroup,
		Disabled: r.comp.Disabled,
	}.Bind(g.View)
}

// Separator is a decorative divider between slot groups, hidden from
// assistive technology and out of the Tab order.
type Separator struct {
	View core.View
}

// Render implements core.Node.
func (s Separator) Render(cx *core.Scope) core.Node {
	_ = use(cx, "Separator")
	v := s.View
	v.Label, v.LabelFunc, v.LabelledBy = "", nil, nil
	v.ImportantForAccessibility = core.ImportantNoHideDescendants
	return primitive.Part{
		NoFocus: true,
		Hidden:  func() bool { return true },
	}.Bind(v)
}

// Caret renders its View as a fake caret while slot Index has the focus, is
// empty, and is neither disabled nor read-only.
type Caret struct {
	Index int
	View  core.View
}

// Render implements core.Node.
func (c Caret) Render(cx *core.Scope) core.Node {
	r := use(cx, "Caret")
	i := c.Index
	return core.Show{
		When: func() bool { return r.slotState(i).HasFakeCaret },
		Then: func(cx *core.Scope) core.Node {
			v := c.View
			v.AccessibilityElementsHidden = func() bool { return true }
			v.PointerEvents = core.PointerEventsNone
			v.NoFocus = true
			v.PartStates = func() core.PartStates {
				return core.PartStates{Focused: true, Data: []string{"caret"}}
			}
			return v
		},
	}
}

// Slot is the text field of the character at Index, counted from 0. The
// Root owns its Value; OnChange, OnFocus and OnBlur run after the Root's
// own handling. Name a slot with View.Label; the Root's label when empty.
type Slot struct {
	Index int
	View  core.Input
}

// Render implements core.Node.
func (s Slot) Render(cx *core.Scope) core.Node {
	r := use(cx, "Slot")
	i := s.Index
	in := s.View
	if i == 0 {
		in.Ref = r.comp.Field().ClaimRef(cx, in.Ref)
	} else {
		in.Ref = primitive.RefOr(in.Ref)
	}
	ref := in.Ref
	r.slots[i] = ref
	cx.Cleanup(func() {
		if r.slots[i] == ref {
			delete(r.slots, i)
		}
	})
	char := func() string {
		if code := r.code(); i < len(code) {
			return string(code[i])
		}
		return ""
	}
	p := primitive.Part{
		Ref:      ref,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnFocus: func() {
			if end := min(len(r.peek()), r.length-1); i > end {
				if r.blurred == i-1 {
					// The focus moves on from the slot before, as Tab
					// does: it goes past the slots after the code, which
					// would send it back and keep it from leaving.
					core.MoveFocus(r.cx, core.FocusDirNext, true)
					return
				}
				r.focus(end)
				return
			}
			r.focused.Set(i)
		},
		OnBlur: func() {
			// The focus moving on from this slot reaches the next one in
			// the same turn.
			r.blurred = i
			r.cx.Post(func() {
				if r.blurred == i {
					r.blurred = -1
				}
			})
			if r.focused.GetUntracked() == i {
				r.focused.Set(-1)
			}
		},
	}
	if r.labelled || r.comp.Field() == nil {
		p.LabelFunc = r.comp.Label
	}
	in = r.comp.Field().Control(p).BindInput(in)
	in.Value = char
	in.Masked = in.Masked || r.masked
	in.PasteBehavior = core.PasteReport
	if r.digits && in.KeyboardType == core.KeyboardDefault && in.KeyboardTypeFunc == nil {
		in.KeyboardType = core.KeyboardNumber
	}
	if i == 0 && in.AutoComplete == core.AutoCompleteDefault {
		in.AutoComplete = core.AutoCompleteOneTimeCode
	}
	in.NoAutoCorrect = true
	in.AutoCapitalize = core.AutoCapitalizeNone
	in.OnChange = primitive.Chain(func(text string) { r.typed(i, char(), text) }, in.OnChange)
	in.OnPaste = primitive.Chain(func(ev core.PasteEvent) {
		if chars, err := r.clean(ev.Text); err == nil {
			r.insert(i, chars, behavior.ReasonPaste)
		}
	}, in.OnPaste)
	in.OnKeyPress = primitive.Chain(func(key string) {
		if key == "Backspace" && i >= len(r.peek()) && i > 0 {
			r.remove(i-1, i-1)
		}
	}, in.OnKeyPress)
	return in
}

// typed applies the edit of slot i from old to text: an emptied slot
// removes its character, and the characters typed besides old fill the
// slots from i.
func (r *root) typed(i int, old, text string) {
	if text == "" {
		r.remove(i, i)
		return
	}
	added := text
	if old != "" && text != old {
		if s, ok := strings.CutPrefix(text, old); ok {
			added = s
		} else if s, ok := strings.CutSuffix(text, old); ok {
			added = s
		}
	}
	chars, err := r.clean(added)
	if err != nil {
		return
	}
	r.insert(i, chars, behavior.ReasonInputChange)
}
