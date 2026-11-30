// Package tokeninput is a headless input of text tokens, such as tags or
// recipients, with a text field for adding them.
//
// A Root holds the tokens and registers a "tokeninput" component with the
// active agent.Bridge. Its parts are the Input the user types tokens in, a
// List rendering a Row per token, and in each row a Token and an optional
// Remove button:
//
//	tokeninput.Root{
//		Validate: func(tok string, _ []string) bool { return strings.Contains(tok, "@") },
//		View: core.View{Label: "Recipients", Children: []core.Node{
//			tokeninput.List{Row: func(cx *core.Scope, token func() string) core.Node {
//				return tokeninput.Token{View: core.View{Children: []core.Node{
//					core.Text{ContentFunc: token},
//					tokeninput.Remove{View: core.View{Label: "Remove", ...}},
//				}}}
//			}},
//			tokeninput.Input{},
//		}},
//	}
//
// Enter, or typing or pasting a delimiter (a comma by default), commits the
// Input's text as tokens, trimmed of spaces. A token that is empty, already
// present (unless AllowDuplicates), refused by Validate or past Max is not
// added and its text stays in the Input to be corrected.
//
// The keyboard focus stays in the Input. Backspace in the empty Input
// selects the last token and, pressed again, removes it; Left in the empty
// Input selects the last token too. While a token is selected, Left and
// Right move the selection (mirrored in RTL), Right past the last token goes
// back to the Input, Backspace and Delete remove the token, and Escape or
// typing clears the selection. Pressing a token selects it and a Remove
// button removes its token. Inside a field.Root the parts take the field's
// label, description, error and invalid, required and disabled states.
//
// Agents read "value", the list of tokens, and act with "setValue" (a whole
// list), "add" and "remove" (one token or several) and "clear". A list with
// a token the input would refuse is refused as a whole.
package tokeninput

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// ReasonDelimiter is the reason of tokens committed as a delimiter is typed
// or pasted after them; Enter commits with behavior.ReasonKeyboard.
var ReasonDelimiter = behavior.NewReason("delimiter")

var (
	rootKey = core.NewKey[*root]("nsgo-ui/tokeninput.root", nil)
	rowKey  = core.NewKey[*row]("nsgo-ui/tokeninput.row", nil)
)

// Root is a token input. Its View is the element holding the parts;
// View.Label names the input for agents and assistive technology (the
// enclosing field's label when empty) and View.Disabled disables every
// part.
type Root struct {
	View core.View
	// Value makes the tokens controlled; OnValueChange must store accepted
	// lists.
	Value func() []string
	// DefaultValue is the initial list when Value is nil.
	DefaultValue []string
	// OnValueChange runs before each change; Details.Cancel keeps the list.
	OnValueChange func(value []string, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value []string, details *primitive.Details)
	// Controller, when set, reads and sets the tokens from outside.
	Controller *primitive.StateController[[]string]
	// Name is what an enclosing form.Root submits each token under; empty
	// takes the enclosing field.Root's Name.
	Name string
	// ReadOnly makes the input read-only and stops a person or an agent from
	// adding or removing tokens.
	ReadOnly func() bool
	// Delimiters commit the text typed before them as a token; a comma when
	// nil. Enter always commits.
	Delimiters []rune
	// Validate reports whether token may join tokens, the current list.
	Validate func(token string, tokens []string) bool
	// AllowDuplicates accepts a token equal to one already present.
	AllowDuplicates bool
	// Max caps the number of tokens; 0 sets no cap.
	Max int
}

type root struct {
	cx       *core.Scope
	comp     *primitive.Component
	state    *primitive.State[[]string]
	opts     Root
	labelled bool
	draft    *core.Signal[string]
	selected *core.Signal[int]
	focused  *core.Signal[bool]
	inputRef *core.Ref
}

type row struct {
	token func() string
	index func() int
}

type entry struct {
	token string
	nth   int
}

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("tokeninput." + part + " must be rendered inside tokeninput.Root")
	}
	return r
}

func useRow(cx *core.Scope, part string) (*root, *row) {
	r := use(cx, part)
	w := rowKey.Use(cx)
	if w == nil {
		panic("tokeninput." + part + " must be rendered in a tokeninput.List row")
	}
	return r, w
}

// Render implements core.Node.
func (t Root) Render(cx *core.Scope) core.Node {
	if t.Delimiters == nil {
		t.Delimiters = []rune{','}
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "tokeninput",
		Label:     t.View.Label,
		LabelFunc: t.View.LabelFunc,
		Ref:       primitive.RefOr(t.View.Ref),
		Disabled:  t.View.Disabled,
		ReadOnly:  t.ReadOnly,
	})
	r := &root{
		cx:       cx,
		comp:     comp,
		opts:     t,
		labelled: t.View.Label != "" || t.View.LabelFunc != nil,
		draft:    core.NewSignal(cx, ""),
		selected: core.NewSignal(cx, -1),
		focused:  core.NewSignal(cx, false),
		inputRef: new(core.Ref),
		state: primitive.NewStateFunc(cx, primitive.StateOptions[[]string]{
			Value:    t.Value,
			Default:  slices.Clone(t.DefaultValue),
			Disabled: comp.Disabled,
			ReadOnly: comp.ReadOnly,
			OnChange: t.OnValueChange,
			OnCommit: t.OnValueCommit,
		}, slices.Equal[[]string]),
	}
	t.Controller.Attach(cx, r.state)
	primitive.RegisterState(comp, r.state, primitive.FormValue{Name: t.Name, Focus: func() { r.inputRef.Focus() }})
	rootKey.Provide(cx, r)
	// A selection past the end, after the list shrank, goes back to the
	// Input.
	cx.Effect(func() {
		n := len(r.state.Get())
		cx.Untrack(func() {
			if r.selected.GetUntracked() >= n {
				r.selected.Set(-1)
			}
		})
	})
	r.register()

	v := t.View
	v.Ref = comp.Ref()
	v.Children = append(v.Children[:len(v.Children):len(v.Children)], r.keys())
	return comp.Root(v)
}

func (r *root) register() {
	primitive.ExposeAs(r.comp, "value", r.state, func(v []string) any { return slices.Clone(v) })
	r.comp.Action("setValue", func(args []any) (any, error) {
		list, err := primitive.ArgStrings(args, "setValue")
		if err != nil {
			return nil, err
		}
		next := []string{}
		for _, tok := range list {
			tok = strings.TrimSpace(tok)
			if err := r.check(next, tok); err != nil {
				return nil, err
			}
			next = append(next, tok)
		}
		return next, r.apply(next, behavior.ReasonImperative)
	})
	r.comp.Action("add", func(args []any) (any, error) {
		list, err := primitive.ArgStrings(args, "add")
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, fmt.Errorf("add requires a token")
		}
		next := slices.Clone(r.state.Peek())
		for _, tok := range list {
			tok = strings.TrimSpace(tok)
			if err := r.check(next, tok); err != nil {
				return nil, err
			}
			next = append(next, tok)
		}
		return next, r.apply(next, behavior.ReasonImperative)
	})
	r.comp.Action("remove", func(args []any) (any, error) {
		list, err := primitive.ArgStrings(args, "remove")
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, fmt.Errorf("remove requires a token")
		}
		next := slices.Clone(r.state.Peek())
		for _, tok := range list {
			i := slices.Index(next, strings.TrimSpace(tok))
			if i < 0 {
				return nil, fmt.Errorf("%s %q has no token %q", r.comp.Kind(), r.comp.Label(), tok)
			}
			next = slices.Delete(next, i, i+1)
		}
		return next, r.apply(next, behavior.ReasonImperative)
	})
	r.comp.Action("clear", func([]any) (any, error) {
		return []string{}, r.apply([]string{}, behavior.ReasonImperative)
	})
}

// check reports why tok cannot join list.
func (r *root) check(list []string, tok string) error {
	switch {
	case tok == "":
		return fmt.Errorf("a token cannot be empty")
	case r.opts.Max > 0 && len(list) >= r.opts.Max:
		return fmt.Errorf("%s %q holds at most %d tokens", r.comp.Kind(), r.comp.Label(), r.opts.Max)
	case !r.opts.AllowDuplicates && slices.Contains(list, tok):
		return fmt.Errorf("%s %q already has the token %q", r.comp.Kind(), r.comp.Label(), tok)
	case r.opts.Validate != nil && !r.opts.Validate(tok, slices.Clone(list)):
		return fmt.Errorf("%s %q does not accept the token %q", r.comp.Kind(), r.comp.Label(), tok)
	}
	return nil
}

// apply requests next for reason and reports why it did not take.
func (r *root) apply(next []string, reason behavior.Reason) error {
	if r.state.Set(next, reason) || slices.Equal(r.state.Peek(), next) {
		return nil
	}
	if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
		return err
	}
	return primitive.ErrCanceled
}

func (r *root) delimiter(c rune) bool { return slices.Contains(r.opts.Delimiters, c) }

// commit adds the tokens of parts, the texts between delimiters, that the
// input accepts and returns the refused ones.
func (r *root) commit(parts []string, reason behavior.Reason) []string {
	list := slices.Clone(r.state.Peek())
	var refused []string
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if tok == "" {
			continue
		}
		if r.check(list, tok) != nil {
			refused = append(refused, tok)
			continue
		}
		list = append(list, tok)
	}
	if len(list) != len(r.state.Peek()) && r.apply(list, reason) != nil {
		return parts
	}
	return refused
}

// joined is the text of refused parts left in the Input, before tail.
func (r *root) joined(refused []string, tail string) string {
	if len(refused) == 0 {
		return tail
	}
	sep := string(r.opts.Delimiters[0]) + " "
	if tail == "" {
		return strings.Join(refused, sep)
	}
	return strings.Join(refused, sep) + sep + tail
}

// typed takes text the user typed or pasted: the parts before its last
// delimiter are committed and the rest stays in the Input.
func (r *root) typed(text string, reason behavior.Reason) {
	r.selected.Set(-1)
	parts := strings.FieldsFunc(text, r.delimiter)
	if len(r.opts.Delimiters) == 0 || !strings.ContainsFunc(text, r.delimiter) {
		r.draft.Set(text)
		return
	}
	tail := ""
	if last := []rune(text); !r.delimiter(last[len(last)-1]) && len(parts) > 0 {
		tail = strings.TrimLeft(parts[len(parts)-1], " ")
		parts = parts[:len(parts)-1]
	}
	if reason == behavior.ReasonInputChange {
		reason = ReasonDelimiter
	}
	r.draft.Set(r.joined(r.commit(parts, reason), tail))
}

// submit commits the Input's whole text on Enter.
func (r *root) submit() {
	text := r.draft.GetUntracked()
	if strings.TrimSpace(text) == "" {
		return
	}
	r.draft.Set(r.joined(r.commit(strings.FieldsFunc(text, r.delimiter), behavior.ReasonKeyboard), ""))
}

// removeAt removes the token at i and selects sel afterwards.
func (r *root) removeAt(i, sel int, reason behavior.Reason) {
	list := r.state.Peek()
	if i < 0 || i >= len(list) || core.Untracked(r.cx, r.comp.Disabled) {
		return
	}
	if r.apply(slices.Delete(slices.Clone(list), i, i+1), reason) == nil {
		if sel >= len(r.state.Peek()) {
			sel = -1
		}
		r.selected.Set(sel)
	}
}

// backspace runs on Backspace in the Input: with the Input empty it selects
// the last token, or removes the selected one.
func (r *root) backspace() {
	if r.draft.GetUntracked() != "" || core.Untracked(r.cx, r.comp.Disabled) {
		return
	}
	n := len(r.state.Peek())
	switch sel := r.selected.GetUntracked(); {
	case sel >= 0:
		r.removeAt(sel, -1, behavior.ReasonKeyboard)
	case n > 0:
		r.selected.Set(n - 1)
	}
}

// keys binds token navigation while the Input has the focus.
func (r *root) keys() core.Node {
	bind := func(cx *core.Scope, key string, fn func()) {
		cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: true}, primitive.KeyHandler(cx, fn))
	}
	return core.Show{
		When: func() bool { return r.focused.Get() && !r.comp.Disabled() },
		Then: func(cx *core.Scope) core.Node {
			return core.Show{
				When: func() bool { return r.selected.Get() >= 0 },
				Then: func(cx *core.Scope) core.Node {
					move := func(key string, delta int) {
						bind(cx, key, func() {
							d := delta
							if cx.Env().RTL() {
								d = -d
							}
							i := r.selected.GetUntracked() + d
							switch n := len(r.state.Peek()); {
							case i >= n:
								r.selected.Set(-1)
							case i >= 0:
								r.selected.Set(i)
							}
						})
					}
					move("left", -1)
					move("right", 1)
					bind(cx, "delete", func() {
						i := r.selected.GetUntracked()
						r.removeAt(i, i, behavior.ReasonKeyboard)
					})
					bind(cx, "escape", func() { r.selected.Set(-1) })
					return nil
				},
				Else: func(cx *core.Scope) core.Node {
					return core.Show{
						When: func() bool { return r.draft.Get() == "" && len(r.state.Get()) > 0 },
						Then: func(cx *core.Scope) core.Node {
							key := "left"
							if cx.Env().RTL() {
								key = "right"
							}
							bind(cx, key, func() { r.selected.Set(len(r.state.Peek()) - 1) })
							return nil
						},
					}
				},
			}
		},
	}
}

// Input is the text field new tokens are typed in. The Root owns its Value;
// OnChange, OnSubmit, OnPaste, OnFocus and OnBlur run after the Root's own
// handling.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (i Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	in := i.View
	r.inputRef = r.comp.Field().ClaimRef(cx, in.Ref)
	p := primitive.Part{
		Ref:      r.inputRef,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnFocus:  func() { r.focused.Set(true) },
		OnBlur: func() {
			r.focused.Set(false)
			r.selected.Set(-1)
		},
	}
	if r.labelled || r.comp.Field() == nil {
		p.LabelFunc = r.comp.Label
	}
	in = r.comp.Field().Control(p).BindInput(in)
	in.Value = r.draft.Get
	pasting := false
	in.OnPaste = primitive.Chain(func(core.PasteEvent) { pasting = true }, in.OnPaste)
	in.OnChange = primitive.Chain(func(text string) {
		reason := behavior.ReasonInputChange
		if pasting {
			reason, pasting = behavior.ReasonPaste, false
		}
		r.typed(text, reason)
	}, in.OnChange)
	in, enter := primitive.BindEnterSubmit(cx, in)
	in.OnSubmit = primitive.Chain(func(string) {
		if strings.TrimSpace(r.draft.GetUntracked()) == "" {
			enter.Submit()
			return
		}
		r.submit()
	}, in.OnSubmit)
	in.OnKeyPress = primitive.Chain(func(key string) {
		if key == "Backspace" {
			r.backspace()
		}
	}, in.OnKeyPress)
	return in
}

// List renders a Row per token after the View's own children.
type List struct {
	View core.View
	Row  func(cx *core.Scope, token func() string) core.Node
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	r := use(cx, "List")
	v := primitive.Part{Role: core.RoleListbox, LabelFunc: r.comp.Label}.Bind(l.View)
	if l.Row == nil {
		return v
	}
	entries := func() []entry {
		seen := map[string]int{}
		list := r.state.Get()
		out := make([]entry, len(list))
		for i, tok := range list {
			out[i] = entry{token: tok, nth: seen[tok]}
			seen[tok]++
		}
		return out
	}
	v.Children = append(v.Children[:len(v.Children):len(v.Children)], core.Each(entries,
		func(e entry) entry { return e },
		func(cx *core.Scope, e func() entry, index func() int) core.Node {
			rowKey.Provide(cx, &row{token: func() string { return e().token }, index: index})
			return l.Row(cx, func() string { return e().token })
		}))
	return v
}

// Token is the element of a List row's token. Pressing it selects the token
// and keeps the focus in the Input; it is Selected, with the "selected"
// data attribute, while selected. View.Label names it; the token when empty.
type Token struct {
	View core.View
}

// Render implements core.Node.
func (t Token) Render(cx *core.Scope) core.Node {
	r, w := useRow(cx, "Token")
	selected := func() bool { return r.selected.Get() == w.index() }
	own := primitive.LabelOf(t.View, "")
	return primitive.Part{
		Scope: cx,
		Role:  core.RoleOption,
		LabelFunc: func() string {
			if l := own(); l != "" {
				return l
			}
			return w.token()
		},
		Disabled:      r.comp.Disabled,
		Selected:      selected,
		SelectionItem: func() bool { return true },
		NoFocus:       true,
		PartStates: func() core.PartStates {
			if !selected() {
				return core.PartStates{}
			}
			return core.PartStates{Selected: true, Data: []string{"selected"}}
		},
		OnPress: func(core.PressEvent) {
			if core.Untracked(r.cx, r.comp.Disabled) {
				return
			}
			r.selected.Set(w.index())
			r.inputRef.Focus()
		},
	}.Bind(t.View)
}

// Remove is a button in a List row removing its token. It takes no keyboard
// focus; name it with View.Label.
type Remove struct {
	View core.View
}

// Render implements core.Node.
func (b Remove) Render(cx *core.Scope) core.Node {
	r, w := useRow(cx, "Remove")
	return primitive.Part{
		Scope:    cx,
		Role:     core.RoleButton,
		Disabled: primitive.Any(r.comp.Disabled, r.comp.ReadOnly),
		NoFocus:  true,
		OnPress: func(core.PressEvent) {
			r.removeAt(w.index(), -1, behavior.ReasonClosePress)
		},
	}.Bind(b.View)
}
