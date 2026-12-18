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
// SubmitShortcut (Enter by default, or Mod+Enter with SubmitModEnter), or
// typing or pasting a delimiter (a comma by default), commits the Input's
// text as tokens, trimmed of spaces. A token that is empty, already
// present (unless AllowDuplicates), refused by Validate or past Max is not
// added and its text stays in the Input to be corrected. With Resolve set,
// committed tokens enter the list as pending (TokenPending) while Resolve
// runs through primitive.Action, resolving into the value or becoming
// unresolved (TokenUnresolved) on error.
//
// Codec customizes formatting, parsing and escaping for clipboard copy/cut,
// paste and form submission. TokenDeletion controls Backspace in an empty
// Input: DeleteSelect (default, select then remove), DeleteWhole (remove
// immediately), or DeleteRevert (remove and put the token text back in the
// Input). Mod+Z undoes and Mod+Shift+Z (or Ctrl+Y off Apple platforms)
// redoes token history through behavior.UndoStack. Adding and removing
// tokens announces changes through behavior.Announce. HostOf exposes a
// Host handle so a trigger menu rendered inside Root can read the draft,
// anchor to the Input, insert tokens and suspend submit/escape keys while
// open.
//
// The keyboard focus stays in the Input. While a token is selected, Left
// and Right move the selection (mirrored in RTL), Right past the last token
// goes back to the Input, Backspace and Delete remove the token, and Escape
// or typing clears the selection. Pressing a token selects it and a Remove
// button removes its token. Inside a field.Root the parts take the field's
// label, description, error and invalid, required and disabled states.
//
// The parts show their slot as data-slot: "token-input", then
// "token-input-list", "token-input-token" and "token-input-remove" (a
// pressable button); the Input, a core.Input, takes no part states.
//
// Agents read "value", the list of tokens, and act with "setValue" (a whole
// list), "add" and "remove" (one token or several) and "clear". A list with
// a token the input would refuse is refused as a whole.
package tokeninput

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// ReasonDelimiter is the reason of tokens committed as a delimiter is typed
// or pasted after them; Enter commits with behavior.ReasonKeyboard.
var ReasonDelimiter = behavior.NewReason("delimiter")

// TokenDeletion controls what Backspace in an empty Input does to the last
// token.
type TokenDeletion uint8

const (
	// DeleteSelect selects the last token on the first Backspace and
	// removes it on the second (the default).
	DeleteSelect TokenDeletion = iota
	// DeleteWhole removes the last token immediately on one Backspace.
	DeleteWhole
	// DeleteRevert removes the last token and puts its text back into the
	// Input for editing.
	DeleteRevert
)

// SubmitShortcut selects which shortcut commits the Input's draft as a
// token (and submits an enclosing form when the draft is empty).
type SubmitShortcut uint8

const (
	// SubmitEnter commits on Enter (the default).
	SubmitEnter SubmitShortcut = iota
	// SubmitModEnter commits on Mod+Enter, leaving plain Enter free.
	SubmitModEnter
)

// TokenStatus is the resolution state of a token row in List.
type TokenStatus uint8

const (
	// TokenResolved is a committed token present in the Root's value.
	TokenResolved TokenStatus = iota
	// TokenPending is a token whose async Resolve action is still running.
	TokenPending
	// TokenUnresolved is a token whose async Resolve action failed.
	TokenUnresolved
)

// TokenInfo describes a row rendered by List, read inside List.Row with
// TokenInfoOf.
type TokenInfo struct {
	Value  string
	Status TokenStatus
	Error  error
}

// Codec formats, parses and escapes tokens for clipboard operations and
// form submission.
type Codec struct {
	// Format serializes tokens to a string for clipboard copy/cut and form
	// submission. When nil, tokens are escaped (if Escape is set) and
	// joined with the first delimiter and a space.
	Format func(tokens []string) string
	// Parse deserializes pasted text into tokens. When nil, pasting splits
	// on Root.Delimiters.
	Parse func(text string) []string
	// Escape escapes a single token for Format when Format is nil, or for
	// callers building custom serializers.
	Escape func(token string) string
}

// DelimitedCodec returns a Codec that separates tokens with sep (default
// ",") and escapes occurrences of sep and escape with escape (default '\\').
func DelimitedCodec(sep string, escape rune) Codec {
	if sep == "" {
		sep = ","
	}
	if escape == 0 {
		escape = '\\'
	}
	escStr := string(escape)
	esc := func(tok string) string {
		s := strings.ReplaceAll(tok, escStr, escStr+escStr)
		return strings.ReplaceAll(s, sep, escStr+sep)
	}
	return Codec{
		Escape: esc,
		Format: func(tokens []string) string {
			out := make([]string, len(tokens))
			for i, tok := range tokens {
				out[i] = esc(tok)
			}
			return strings.Join(out, sep+" ")
		},
		Parse: func(text string) []string {
			var (
				out     []string
				cur     strings.Builder
				escaped bool
			)
			sepRunes := []rune(sep)
			runes := []rune(text)
			for i := 0; i < len(runes); i++ {
				r := runes[i]
				if escaped {
					cur.WriteRune(r)
					escaped = false
					continue
				}
				if r == escape {
					escaped = true
					continue
				}
				if len(sepRunes) > 0 && i+len(sepRunes) <= len(runes) && slices.Equal(runes[i:i+len(sepRunes)], sepRunes) {
					if tok := strings.TrimSpace(cur.String()); tok != "" {
						out = append(out, tok)
					}
					cur.Reset()
					i += len(sepRunes) - 1
					continue
				}
				cur.WriteRune(r)
			}
			if escaped {
				cur.WriteRune(escape)
			}
			if tok := strings.TrimSpace(cur.String()); tok != "" {
				out = append(out, tok)
			}
			return out
		},
	}
}

// AnnounceKind classifies a token change announcement.
type AnnounceKind uint8

const (
	AnnounceAdd AnnounceKind = iota
	AnnounceRemove
	AnnounceClear
)

// Announcement describes a token addition or removal for Root.Announce.
type Announcement struct {
	Kind   AnnounceKind
	Tokens []string
}

// Host is the handle a child inside Root—such as a trigger menu—uses to
// read and update the Input's draft, anchor a popup to the Input, insert
// tokens (pending ones too), undo, submit, and suspend Root's
// submit/escape handling while a menu is open.
type Host struct {
	r *root
}

// HostOf returns the Host of the enclosing tokeninput.Root, or nil outside
// one.
func HostOf(cx *core.Scope) *Host {
	r := rootKey.Use(cx)
	if r == nil {
		return nil
	}
	return &Host{r: r}
}

// InputRef returns the Input's element Ref for anchoring a trigger menu.
func (h *Host) InputRef() *core.Ref { return h.r.inputRef }

// Focused reports whether the Input has the keyboard focus. Tracked.
func (h *Host) Focused() bool { return h.r.focused.Get() }

// Draft returns the current draft text in the Input. Tracked.
func (h *Host) Draft() string { return h.r.draft.Get() }

// SetDraft replaces the Input's draft text.
func (h *Host) SetDraft(text string) { h.r.draft.Set(text) }

// Insert validates and commits token for reason (defaulting to
// behavior.ReasonSelect), running Resolve when configured.
func (h *Host) Insert(token string, reason behavior.Reason) error {
	if reason == 0 {
		reason = behavior.ReasonSelect
	}
	tok := strings.TrimSpace(token)
	if h.r.opts.Resolve != nil {
		if tok == "" {
			return fmt.Errorf("a token cannot be empty")
		}
		h.r.startResolve(tok, reason)
		return nil
	}
	list := slices.Clone(h.r.state.Peek())
	if err := h.r.check(list, tok); err != nil {
		return err
	}
	list = append(list, tok)
	return h.r.apply(list, reason)
}

// ReplaceDraft inserts token and sets the remaining draft text in the Input.
func (h *Host) ReplaceDraft(token, remaining string, reason behavior.Reason) error {
	if err := h.Insert(token, reason); err != nil {
		return err
	}
	h.r.draft.Set(remaining)
	h.r.selected.Set(-1)
	return nil
}

// InsertPending adds token as a pending token (TokenPending) while resolve
// runs through primitive.Action, in place of the Root's Resolve: on a nil
// error the resolved text joins the value, as a Resolve's does, and on an
// error the token is removed. The returned function removes the token
// while it is still pending and reports whether it did.
func (h *Host) InsertPending(token string, resolve func(d *primitive.Details, done func(resolved string, err error)), reason behavior.Reason) (remove func() bool, err error) {
	if reason == 0 {
		reason = behavior.ReasonSelect
	}
	tok := strings.TrimSpace(token)
	switch {
	case tok == "":
		return nil, fmt.Errorf("a token cannot be empty")
	case core.Untracked(h.r.cx, h.r.comp.Disabled) || core.Untracked(h.r.cx, h.r.comp.ReadOnly):
		return nil, fmt.Errorf("%s %q is disabled or read-only", h.r.comp.Kind(), h.r.comp.Label())
	}
	ae := h.r.startResolveWith(tok, reason, resolve, true)
	return func() bool {
		if ae.status != TokenPending || !slices.Contains(h.r.async.GetUntracked(), ae) {
			return false
		}
		h.r.dropAsync(ae)
		return true
	}, nil
}

// Undo undoes the last change of the tokens, as Mod+Z in the empty Input
// does, and reports whether there was one.
func (h *Host) Undo() bool { return h.r.undo.Undo() }

// Submit submits the form around the Root, as Enter in its empty Input
// does, and reports whether the form took the values.
func (h *Host) Submit() bool { return primitive.ImplicitSubmit(h.r.cx) }

// Editing reports whether the Input is applying an edit of the user's, so
// a change of the draft is theirs rather than the app's.
func (h *Host) Editing() bool { return h.r.editing }

// SetMenuOpen tells Root whether a hosted trigger menu is currently open.
// While open, Root suspends its own Enter submit and Escape deselection so
// the menu can handle those keys.
func (h *Host) SetMenuOpen(open bool) { h.r.menuOpen.Set(open) }

// MenuOpen reports whether a hosted trigger menu is open. Tracked.
func (h *Host) MenuOpen() bool { return h.r.menuOpen.Get() }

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
	// nil.
	Delimiters []rune
	// Validate reports whether token may join tokens, the current list.
	Validate func(token string, tokens []string) bool
	// AllowDuplicates accepts a token equal to one already present.
	AllowDuplicates bool
	// Max caps the number of tokens; 0 sets no cap.
	Max int
	// Codec serializes and deserializes tokens for clipboard copy/cut,
	// paste and form submission.
	Codec *Codec
	// Deletion controls what Backspace in an empty Input does: DeleteSelect
	// (default), DeleteWhole, or DeleteRevert.
	Deletion TokenDeletion
	// SubmitShortcut selects whether Enter (default) or Mod+Enter commits
	// the Input's draft as a token.
	SubmitShortcut SubmitShortcut
	// Resolve, when set, asynchronously resolves newly committed tokens
	// through primitive.Action before they join the value: while running
	// the token shows as TokenPending, on nil error the resolved text joins
	// the value, and on error the token stays in List as TokenUnresolved.
	Resolve func(token string, details *primitive.Details, done func(resolved string, err error))
	// Announce formats screen-reader announcements when tokens are added or
	// removed; nil uses default English announcements ("Added x",
	// "Removed x"). Return "" to silence an announcement.
	Announce func(Announcement) string
}

type asyncEntry struct {
	id     int
	raw    string
	status TokenStatus
	err    error
	action *primitive.Action
	reason behavior.Reason
}

type root struct {
	cx       *core.Scope
	comp     *primitive.Component
	state    *primitive.State[[]string]
	undo     *behavior.UndoStack[[]string]
	undoing  bool
	editing  bool
	opts     Root
	labelled bool
	draft    *core.Signal[string]
	selected *core.Signal[int]
	focused  *core.Signal[bool]
	menuOpen *core.Signal[bool]
	inputRef *core.Ref
	async    *core.Signal[[]*asyncEntry]
	nextID   int
	reverted string
}

type row struct {
	token  func() string
	index  func() int
	info   func() TokenInfo
	async  func() *asyncEntry
	action func() *primitive.Action
}

type entry struct {
	key    string
	token  string
	nth    int
	status TokenStatus
	async  *asyncEntry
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

// TokenInfoOf returns a reactive reader of the current List row's TokenInfo
// (value, status and error). Must be called inside List.Row.
func TokenInfoOf(cx *core.Scope) func() TokenInfo {
	_, w := useRow(cx, "TokenInfoOf")
	return w.info
}

// Render implements core.Node.
func (t Root) Render(cx *core.Scope) core.Node {
	if t.Delimiters == nil {
		t.Delimiters = []rune{','}
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "tokeninput",
		Slot:      primitive.Slot("token-input", ""),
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
		menuOpen: core.NewSignal(cx, false),
		inputRef: new(core.Ref),
		async:    core.NewSignalFunc[[]*asyncEntry](cx, nil, func(a, b []*asyncEntry) bool { return false }),
		state: primitive.NewStateFunc(cx, primitive.StateOptions[[]string]{
			Value:    t.Value,
			Default:  slices.Clone(t.DefaultValue),
			Disabled: comp.Disabled,
			ReadOnly: comp.ReadOnly,
			OnChange: t.OnValueChange,
			OnCommit: t.OnValueCommit,
		}, slices.Equal[[]string]),
	}
	r.undo = behavior.NewUndoStack(cx, behavior.UndoOptions[[]string]{
		Initial:  slices.Clone(r.state.Peek()),
		Equal:    slices.Equal[[]string],
		Disabled: primitive.Any(comp.Disabled, comp.ReadOnly),
		OnRestore: func(tokens []string, reason behavior.Reason) {
			r.undoing = true
			defer func() { r.undoing = false }()
			_ = r.apply(slices.Clone(tokens), reason)
		},
	})
	t.Controller.Attach(cx, r.state)
	fv := primitive.FormValue{
		Name: t.Name,
		Reset: func() bool {
			changed := r.state.Reset()
			r.async.Set(nil)
			r.undo.Reset(slices.Clone(r.state.Peek()))
			return changed
		},
		Focus: func() { r.inputRef.Focus() },
	}
	if t.Codec != nil {
		fv.Entries = func() []any {
			list := r.state.Get()
			if len(list) == 0 {
				return nil
			}
			return []any{r.formatTokens(list)}
		}
	}
	primitive.RegisterState(comp, r.state, fv)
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
	r.comp.SetState(func() map[string]any {
		entries := core.Untracked(r.cx, r.async.Get)
		if len(entries) == 0 {
			return nil
		}
		var pending, unresolved []string
		for _, e := range entries {
			switch e.status {
			case TokenPending:
				pending = append(pending, e.raw)
			case TokenUnresolved:
				unresolved = append(unresolved, e.raw)
			}
		}
		st := map[string]any{}
		if len(pending) > 0 {
			st["pending"] = pending
		}
		if len(unresolved) > 0 {
			st["unresolved"] = unresolved
		}
		return st
	})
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
		r.async.Set(nil)
		return []string{}, r.apply([]string{}, behavior.ReasonImperative)
	})
}

func (r *root) formatTokens(tokens []string) string {
	if c := r.opts.Codec; c != nil {
		if c.Format != nil {
			return c.Format(slices.Clone(tokens))
		}
		if c.Escape != nil {
			out := make([]string, len(tokens))
			for i, tok := range tokens {
				out[i] = c.Escape(tok)
			}
			return strings.Join(out, r.sep())
		}
	}
	return strings.Join(tokens, r.sep())
}

func (r *root) sep() string {
	if len(r.opts.Delimiters) > 0 {
		return string(r.opts.Delimiters[0]) + " "
	}
	return ", "
}

func (r *root) announce(before, after []string, reason behavior.Reason) {
	if reason == behavior.ReasonUndo || reason == behavior.ReasonRedo {
		return
	}
	var a Announcement
	switch {
	case len(after) == 0 && len(before) > 0:
		if len(before) == 1 {
			a = Announcement{Kind: AnnounceRemove, Tokens: slices.Clone(before)}
		} else {
			a = Announcement{Kind: AnnounceClear, Tokens: slices.Clone(before)}
		}
	case len(after) > len(before):
		added := diffTokens(after, before)
		if len(added) == 0 {
			return
		}
		a = Announcement{Kind: AnnounceAdd, Tokens: added}
	case len(after) < len(before):
		removed := diffTokens(before, after)
		if len(removed) == 0 {
			return
		}
		a = Announcement{Kind: AnnounceRemove, Tokens: removed}
	default:
		return
	}
	var msg string
	if r.opts.Announce != nil {
		msg = r.opts.Announce(a)
	} else {
		msg = defaultAnnounce(a)
	}
	behavior.Announce(r.cx, msg, behavior.Polite)
}

func diffTokens(more, less []string) []string {
	counts := make(map[string]int, len(less))
	for _, t := range less {
		counts[t]++
	}
	var out []string
	for _, t := range more {
		if counts[t] > 0 {
			counts[t]--
			continue
		}
		out = append(out, t)
	}
	return out
}

func defaultAnnounce(a Announcement) string {
	switch a.Kind {
	case AnnounceAdd:
		if len(a.Tokens) == 1 {
			return "Added " + a.Tokens[0]
		}
		return fmt.Sprintf("Added %d tokens", len(a.Tokens))
	case AnnounceRemove:
		if len(a.Tokens) == 1 {
			return "Removed " + a.Tokens[0]
		}
		return fmt.Sprintf("Removed %d tokens", len(a.Tokens))
	case AnnounceClear:
		return "Cleared tokens"
	}
	return ""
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

// apply requests next for reason, records undo history, announces changes,
// and reports why it did not take.
func (r *root) apply(next []string, reason behavior.Reason) error {
	before := slices.Clone(r.state.Peek())
	if !r.state.Set(next, reason) {
		if slices.Equal(r.state.Peek(), next) {
			return nil
		}
		if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
			return err
		}
		return primitive.ErrCanceled
	}
	after := slices.Clone(r.state.Peek())
	if !r.undoing {
		r.undo.Record(after, "")
	}
	r.announce(before, after, reason)
	return nil
}

func (r *root) startResolve(raw string, reason behavior.Reason) {
	if core.Untracked(r.cx, r.comp.Disabled) || core.Untracked(r.cx, r.comp.ReadOnly) {
		return
	}
	r.startResolveWith(raw, reason, func(d *primitive.Details, done func(string, error)) {
		r.opts.Resolve(raw, d, done)
	}, false)
}

// startResolveWith adds raw as a pending token that resolve resolves; a
// failure removes it when dropOnError, and else leaves it unresolved.
func (r *root) startResolveWith(raw string, reason behavior.Reason, resolve func(*primitive.Details, func(string, error)), dropOnError bool) *asyncEntry {
	r.nextID++
	ae := &asyncEntry{
		id:     r.nextID,
		raw:    raw,
		status: TokenPending,
		reason: reason,
	}
	var resolved string
	cur := append(slices.Clone(r.async.GetUntracked()), ae)
	r.async.Set(cur)
	// The Root owns the action and what resolve creates (its timers), not
	// the key binding or handler that started it, which may go first.
	r.cx.Run(func() {
		ae.action = primitive.NewAction(r.cx, primitive.ActionOptions{
			Run: func(d *primitive.Details, done func(error)) {
				resolve(d, func(res string, err error) {
					resolved = res
					done(err)
				})
			},
		})
		ae.action.Start(reason, func(_ *primitive.Details, err error) {
			// Ensure entry was not removed while pending.
			entries := r.async.GetUntracked()
			idx := slices.Index(entries, ae)
			if idx < 0 {
				return
			}
			if err != nil {
				if dropOnError {
					r.async.Set(slices.Delete(slices.Clone(entries), idx, idx+1))
					return
				}
				ae.status = TokenUnresolved
				ae.err = err
				r.async.Set(slices.Clone(entries))
				return
			}
			// Remove from async list and commit resolved token into value.
			r.async.Set(slices.Delete(slices.Clone(entries), idx, idx+1))
			tok := strings.TrimSpace(resolved)
			if tok == "" {
				return
			}
			list := slices.Clone(r.state.Peek())
			if checkErr := r.check(list, tok); checkErr != nil {
				ae.status = TokenUnresolved
				ae.err = checkErr
				r.async.Set(append(slices.Clone(r.async.GetUntracked()), ae))
				return
			}
			list = append(list, tok)
			_ = r.apply(list, ae.reason)
		})
	})
	return ae
}

// dropAsync removes pending or unresolved token ae.
func (r *root) dropAsync(ae *asyncEntry) {
	entries := r.async.GetUntracked()
	if idx := slices.Index(entries, ae); idx >= 0 {
		r.async.Set(slices.Delete(slices.Clone(entries), idx, idx+1))
	}
}

func (r *root) removeAsync(ae *asyncEntry) {
	if ae == nil || core.Untracked(r.cx, r.comp.Disabled) || core.Untracked(r.cx, r.comp.ReadOnly) {
		return
	}
	entries := r.async.GetUntracked()
	idx := slices.Index(entries, ae)
	if idx < 0 {
		return
	}
	r.async.Set(slices.Delete(slices.Clone(entries), idx, idx+1))
}

func (r *root) delimiter(c rune) bool { return slices.Contains(r.opts.Delimiters, c) }

// commit adds the tokens of parts, the texts between delimiters, that the
// input accepts and returns the refused ones.
func (r *root) commit(parts []string, reason behavior.Reason) []string {
	if r.opts.Resolve != nil {
		for _, p := range parts {
			tok := strings.TrimSpace(p)
			if tok == "" {
				continue
			}
			r.startResolve(tok, reason)
		}
		return nil
	}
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
	sep := r.sep()
	if tail == "" {
		return strings.Join(refused, sep)
	}
	return strings.Join(refused, sep) + sep + tail
}

// typed takes text the user typed or pasted: the parts before its last
// delimiter are committed and the rest stays in the Input.
func (r *root) typed(text string, reason behavior.Reason) {
	r.editing = true
	defer func() { r.editing = false }()
	if r.reverted != "" {
		rev := r.reverted
		r.reverted = ""
		runes := []rune(rev)
		if len(runes) > 0 && text == string(runes[:len(runes)-1]) {
			r.draft.Set(rev)
			return
		}
	}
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

// submit commits the Input's whole text on submit shortcut.
func (r *root) submit() {
	text := r.draft.GetUntracked()
	if strings.TrimSpace(text) == "" {
		return
	}
	var parts []string
	if r.opts.Codec != nil && r.opts.Codec.Parse != nil {
		parts = r.opts.Codec.Parse(text)
	} else {
		parts = strings.FieldsFunc(text, r.delimiter)
	}
	r.draft.Set(r.joined(r.commit(parts, behavior.ReasonKeyboard), ""))
}

// removeAt removes the token at i and selects sel afterwards.
func (r *root) removeAt(i, sel int, reason behavior.Reason) bool {
	list := r.state.Peek()
	if i < 0 || i >= len(list) || core.Untracked(r.cx, r.comp.Disabled) {
		return false
	}
	if r.apply(slices.Delete(slices.Clone(list), i, i+1), reason) == nil {
		if sel >= len(r.state.Peek()) {
			sel = -1
		}
		r.selected.Set(sel)
		return true
	}
	return false
}

// backspace runs on Backspace in the Input: with the Input empty it acts
// according to Root.Deletion (DeleteSelect, DeleteWhole, or DeleteRevert).
func (r *root) backspace() {
	if r.draft.GetUntracked() != "" || core.Untracked(r.cx, r.comp.Disabled) {
		return
	}
	list := r.state.Peek()
	n := len(list)
	if sel := r.selected.GetUntracked(); sel >= 0 && sel < n {
		tok := list[sel]
		if r.removeAt(sel, -1, behavior.ReasonKeyboard) && r.opts.Deletion == DeleteRevert {
			r.reverted = tok
			r.draft.Set(tok)
		}
		return
	}
	if n == 0 {
		return
	}
	switch r.opts.Deletion {
	case DeleteWhole:
		r.removeAt(n-1, -1, behavior.ReasonKeyboard)
	case DeleteRevert:
		tok := list[n-1]
		if r.removeAt(n-1, -1, behavior.ReasonKeyboard) {
			r.reverted = tok
			r.draft.Set(tok)
		}
	default:
		r.selected.Set(n - 1)
	}
}

func (r *root) copySelected(cut bool) {
	list := r.state.Peek()
	sel := r.selected.GetUntracked()
	if sel >= 0 && sel < len(list) {
		r.cx.SetClipboard(r.formatTokens([]string{list[sel]}))
		if cut && !core.Untracked(r.cx, r.comp.Disabled) && !core.Untracked(r.cx, r.comp.ReadOnly) {
			r.removeAt(sel, -1, behavior.ReasonKeyboard)
		}
		return
	}
	if r.draft.GetUntracked() == "" && len(list) > 0 {
		r.cx.SetClipboard(r.formatTokens(list))
		if cut && !core.Untracked(r.cx, r.comp.Disabled) && !core.Untracked(r.cx, r.comp.ReadOnly) {
			_ = r.apply([]string{}, behavior.ReasonKeyboard)
		}
	}
}

// keys binds token navigation, undo/redo, clipboard and Mod+Enter while the
// Input has the focus.
func (r *root) keys() core.Node {
	bind := func(cx *core.Scope, key string, fn func()) {
		cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: true}, primitive.KeyHandler(cx, fn))
	}
	bindOnce := func(cx *core.Scope, key string, fn func()) {
		cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, fn))
	}
	return core.Show{
		When: func() bool { return r.focused.Get() && !r.comp.Disabled() },
		Then: func(cx *core.Scope) core.Node {
			if r.opts.SubmitShortcut == SubmitModEnter {
				bindOnce(cx, "mod+enter", func() {
					if r.menuOpen.GetUntracked() {
						return
					}
					if strings.TrimSpace(r.draft.GetUntracked()) == "" {
						primitive.ImplicitSubmit(cx)
						return
					}
					r.submit()
				})
			}
			return core.Group{
				// Undo / Redo and Copy / Cut when a token is selected or the
				// draft is empty (so non-empty draft keeps native text undo/copy).
				core.Show{
					When: func() bool { return r.selected.Get() >= 0 || r.draft.Get() == "" },
					Then: func(cx *core.Scope) core.Node {
						bindOnce(cx, "mod+z", func() { r.undo.Undo() })
						bindOnce(cx, "mod+shift+z", func() { r.undo.Redo() })
						if !cx.Env().AppleKeys() {
							bindOnce(cx, "ctrl+y", func() { r.undo.Redo() })
						}
						bindOnce(cx, "mod+c", func() { r.copySelected(false) })
						bindOnce(cx, "mod+x", func() { r.copySelected(true) })
						return nil
					},
				},
				core.Show{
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
						bind(cx, "escape", func() {
							if !r.menuOpen.GetUntracked() {
								r.selected.Set(-1)
							}
						})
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
		Expanded: r.menuOpen.Get,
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
	if r.opts.Codec != nil && r.opts.Codec.Parse != nil {
		in.PasteBehavior = core.PasteReport
		in.OnPaste = primitive.Chain(func(ev core.PasteEvent) {
			r.selected.Set(-1)
			parts := r.opts.Codec.Parse(ev.Text)
			r.draft.Set(r.joined(r.commit(parts, behavior.ReasonPaste), ""))
		}, in.OnPaste)
		in.OnChange = primitive.Chain(func(text string) {
			r.typed(text, behavior.ReasonInputChange)
		}, in.OnChange)
	} else {
		pasting := false
		in.OnPaste = primitive.Chain(func(core.PasteEvent) { pasting = true }, in.OnPaste)
		in.OnChange = primitive.Chain(func(text string) {
			reason := behavior.ReasonInputChange
			if pasting {
				reason, pasting = behavior.ReasonPaste, false
			}
			r.typed(text, reason)
		}, in.OnChange)
	}
	if r.opts.SubmitShortcut == SubmitModEnter && in.SubmitBehavior == core.SubmitBehaviorDefault {
		in.SubmitBehavior = core.SubmitBehaviorSubmit
	}
	in, enter := primitive.BindEnterSubmit(cx, in)
	in.OnSubmit = primitive.Chain(func(string) {
		if r.menuOpen.GetUntracked() {
			return
		}
		if r.opts.SubmitShortcut == SubmitModEnter {
			return
		}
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

// List renders a Row per token (including pending and unresolved tokens)
// after the View's own children.
type List struct {
	View core.View
	Row  func(cx *core.Scope, token func() string) core.Node
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	r := use(cx, "List")
	v := primitive.Part{Slot: primitive.Slot("token-input", "list"), Role: core.RoleListbox, LabelFunc: r.comp.Label}.Bind(l.View)
	if l.Row == nil {
		return v
	}
	entries := func() []entry {
		seen := map[string]int{}
		list := r.state.Get()
		asyncList := r.async.Get()
		out := make([]entry, 0, len(list)+len(asyncList))
		for _, tok := range list {
			nth := seen[tok]
			seen[tok]++
			out = append(out, entry{
				key:    fmt.Sprintf("v:%d:%s", nth, tok),
				token:  tok,
				nth:    nth,
				status: TokenResolved,
			})
		}
		for _, ae := range asyncList {
			out = append(out, entry{
				key:    fmt.Sprintf("a:%d", ae.id),
				token:  ae.raw,
				status: ae.status,
				async:  ae,
			})
		}
		return out
	}
	v.Children = append(v.Children[:len(v.Children):len(v.Children)], core.Each(entries,
		func(e entry) string { return e.key },
		func(cx *core.Scope, e func() entry, index func() int) core.Node {
			w := &row{
				token: func() string { return e().token },
				index: index,
				info: func() TokenInfo {
					cur := e()
					info := TokenInfo{Value: cur.token, Status: cur.status}
					if cur.async != nil {
						info.Error = cur.async.err
					}
					return info
				},
				async: func() *asyncEntry { return e().async },
				action: func() *primitive.Action {
					if ae := e().async; ae != nil {
						return ae.action
					}
					return nil
				},
			}
			rowKey.Provide(cx, w)
			return l.Row(cx, func() string { return e().token })
		}))
	return v
}

// Token is the element of a List row's token. Pressing it selects the token
// and keeps the focus in the Input; it is Selected, with the "selected"
// data attribute, while selected. Pending tokens are Busy with the
// "pending" data attribute; unresolved tokens are Invalid with "invalid",
// "unresolved" and "error" data attributes, and every token shows
// "disabled" while the input is. View.Label names it; the token when
// empty.
type Token struct {
	View core.View
}

// Render implements core.Node.
func (t Token) Render(cx *core.Scope) core.Node {
	r, w := useRow(cx, "Token")
	selected := func() bool {
		return w.async() == nil && r.selected.Get() == w.index()
	}
	own := primitive.LabelOf(t.View, "")
	v := primitive.Part{
		Slot:  primitive.Slot("token-input", "token"),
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
		Invalid:       func() bool { return w.info().Status == TokenUnresolved },
		NoFocus:       true,
		PartStates: func() core.PartStates {
			var st core.PartStates
			if selected() {
				st.Selected = true
				st.Data = append(st.Data, primitive.DataSelected)
			}
			if r.comp.Disabled() {
				st.Data = append(st.Data, primitive.DataDisabled)
			}
			switch w.info().Status {
			case TokenPending:
				st.Data = append(st.Data, primitive.DataPending)
			case TokenUnresolved:
				st.Invalid = true
				st.Data = append(st.Data, primitive.DataInvalid, "unresolved", "error")
			}
			return st
		},
		OnPress: func(core.PressEvent) {
			if core.Untracked(r.cx, r.comp.Disabled) || w.async() != nil {
				return
			}
			r.selected.Set(w.index())
			r.inputRef.Focus()
		},
	}.Bind(t.View)
	v.Busy = primitive.Any(func() bool { return w.info().Status == TokenPending }, v.Busy)
	return v
}

// Remove is a button in a List row removing its token (whether resolved,
// pending or unresolved). It takes no keyboard focus; name it with
// View.Label.
type Remove struct {
	View core.View
}

// Render implements core.Node.
func (b Remove) Render(cx *core.Scope) core.Node {
	r, w := useRow(cx, "Remove")
	return primitive.Part{
		Slot:     primitive.Slot("token-input", "remove"),
		Scope:    cx,
		Disabled: primitive.Any(r.comp.Disabled, r.comp.ReadOnly),
		NoFocus:  true,
		OnPress: func(core.PressEvent) {
			if ae := w.async(); ae != nil {
				r.removeAsync(ae)
				return
			}
			r.removeAt(w.index(), -1, behavior.ReasonClosePress)
		},
	}.Bind(primitive.Pressable(b.View))
}
