// Package triggermenu is a headless menu of suggestions at the caret of a
// text field, opened by a trigger character such as "@" for people, "/"
// for commands or "#" for channels.
//
// A Root holds the field's text and the Triggers, and registers a
// "triggermenu" component with the active agent.Bridge. Its parts are the
// Input, a Content overlay placed at the caret while a match shows
// suggestions, a List of them (a row per Suggestion, under a GroupLabel per
// group, a Separator between groups), each an Item with an optional
// ItemIcon, an Empty shown while nothing matches, a Status for loading and
// errors and a Hint showing, at the caret, the arguments of a command
// still to type:
//
//	triggermenu.Root{
//		Triggers: []triggermenu.Trigger{
//			{Char: "@", Items: people},
//			{Char: "/", Boundary: triggermenu.BoundaryStart, Items: commands},
//		},
//		View: core.View{Label: "Message", Children: []core.Node{
//			triggermenu.Input{},
//			triggermenu.Hint{},
//			triggermenu.Content{View: core.Overlay{Children: []core.Node{
//				triggermenu.Empty{View: core.View{...}},
//				triggermenu.List{},
//			}}},
//		}},
//	}
//
// Triggers are data. A match starts at a trigger's Char where Boundary
// allows (after a space, punctuation or the start of the text by default;
// mid-word it does not), and lasts while the query typed after it holds no
// more spaces than Spaces, only characters Pattern allows and no more than
// MaxLength. A trigger's suggestions are Items (or ItemsFunc), filtered by
// Filter or FilterFunc, or Load, an asynchronous loader whose results show
// as they are. Choosing one replaces the trigger and the query with what
// Insert returns, the trigger, the label and a space by default; After then
// closes the menu (AfterCompose), keeps it open for the same trigger's
// suggestions for the text typed next (AfterContinue) or submits the field
// (AfterSubmit). A Suggestion with Args is a command: its arguments are
// typed next, with their Hint shown at the caret and their own suggestions
// listed, and OnSelect hears the command once every required argument has
// a value.
//
// The keyboard focus stays in the field. Typing a trigger opens the menu;
// Up and Down move the highlight (the first suggestion is highlighted unless
// NoAutoHighlight), Enter or a press chooses it, Tab chooses it, or takes
// an argument and moves to the next, without ever submitting, and Escape
// closes the menu and dismisses the match: typing in it does not open it
// again, Control+Space (Shortcut) does. Moving the caret out of the match,
// a press outside or the focus leaving closes the menu. Mod+Z right after a
// choice puts the query back. Nothing opens or takes keys while an input
// method composes text.
//
// Inside a tokeninput.Root the Input is the token input's own: choosing a
// suggestion adds a token rather than text, and with Resolve the token is
// pending until it resolves.
//
// Agents read the text as "value" (outside a token input), "open",
// "trigger", "query", "argument", "loading", "error" and "pending", the
// suggestions shown as Items, and act with "setValue", "open" (typing a
// trigger at the caret), "close", "select" (a suggestion's value or label,
// then the command's arguments) and "insert" (text in place of the match).
package triggermenu

import (
	stdcontext "context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo/core"
)

// Reasons of the changes only a trigger menu makes.
var (
	// ReasonCaretMove is the caret moving out of the match.
	ReasonCaretMove = behavior.NewReason("caretMove")
	// ReasonShortcut is the Shortcut reopening a match.
	ReasonShortcut = behavior.NewReason("shortcut")
)

// Boundary is where a trigger may start a match.
type Boundary uint8

const (
	// BoundaryWord starts a match at the start of the text or after a
	// space, punctuation, a symbol or a character of a script written
	// without spaces (Han, Kana, Thai, ...), not in the middle of a word.
	BoundaryWord Boundary = iota
	// BoundaryStart starts a match only at the start of the text, as a
	// command's "/": a leading space escapes it.
	BoundaryStart
	// BoundaryLine starts a match only at the start of a line.
	BoundaryLine
	// BoundaryAny starts a match anywhere, mid-word too.
	BoundaryAny
)

// SpacesAny lets a query hold any number of spaces (Trigger.Spaces).
const SpacesAny = -1

// After is what follows a suggestion chosen with Enter or a press.
type After uint8

const (
	// AfterDefault takes the trigger's After, or AfterCompose.
	AfterDefault After = iota
	// AfterCompose closes the menu after the insertion.
	AfterCompose
	// AfterContinue keeps the menu open and lists the same trigger's
	// suggestions for the text typed after the insertion, as the next part
	// of a path.
	AfterContinue
	// AfterSubmit submits the field after the insertion, as Enter would
	// without the menu. Tab never submits.
	AfterSubmit
)

// Suggestion is one entry a trigger lists.
type Suggestion struct {
	// Value identifies the suggestion, as OnSelect and agents report it.
	Value string
	// Label is what shows, is matched and is inserted; Value when empty.
	Label string
	// Keywords are more words the filter matches the suggestion by.
	Keywords []string
	// Disabled suggestions show but are skipped and cannot be chosen.
	Disabled bool
	// Group is the heading of the group the suggestion is in: suggestions
	// next to one another with the same Group form one group.
	Group string
	// After overrides the trigger's After for this suggestion.
	After After
	// Args make the suggestion a command whose arguments are typed after
	// it, in order.
	Args []Arg
	// Data is anything the app keeps with the suggestion.
	Data any
}

func (s Suggestion) label() string {
	if s.Label != "" {
		return s.Label
	}
	return s.Value
}

// Arg is an argument of a command, typed after it and separated by spaces.
type Arg struct {
	// Name is the key OnSelect reads the argument's value under.
	Name string
	// Hint is the ghost text Hint shows at the caret until the argument is
	// typed; "<Name>" when empty.
	Hint string
	// Required arguments need a value before Enter finishes the command.
	Required bool
	// Items, or Load, are the argument's suggestions; without them it is
	// free text and no list shows.
	Items []string
	Load  behavior.AsyncLoad[string]
	// AllowCustomValue accepts text that is none of Items; without it the
	// value must be one of them.
	AllowCustomValue bool
}

func (a Arg) hint() string {
	if a.Hint != "" {
		return a.Hint
	}
	return "<" + a.Name + ">"
}

// InsertDetails tell Trigger.Insert what it replaces.
type InsertDetails struct {
	Match Match
	// Args are a command's arguments by name.
	Args map[string]string
}

// Trigger describes a character that starts a match and what it suggests.
type Trigger struct {
	// Char starts a match: "@", "/", "#" or several characters, "[[".
	Char string
	// Boundary is where a match may start.
	Boundary Boundary
	// Spaces is how many spaces the query may hold, SpacesAny for any;
	// none by default. A space right after Char never starts a query.
	Spaces int
	// Pattern, when set, must match each character of the query but the
	// spaces, as `[\p{L}.'-]`; a character it refuses ends the match.
	Pattern *regexp.Regexp
	// MaxLength is the longest query in characters, past which the match
	// ends; 0 sets none.
	MaxLength int
	// Items, or ItemsFunc when non-nil, are the trigger's suggestions,
	// narrowed by the query.
	Items     []Suggestion
	ItemsFunc func() []Suggestion
	// Load, when set, loads the suggestions for the query once typing
	// pauses (Root.Debounce), in place of Items; they show as loaded, not
	// filtered again.
	Load behavior.AsyncLoad[Suggestion]
	// Filter is how the query matches a suggestion's label and keywords:
	// contains (default), word start or fuzzy. FilterFunc, when set,
	// decides in its place.
	Filter     behavior.FilterMode
	FilterFunc func(s Suggestion, query string) bool
	// Insert returns the text that replaces the trigger and the query;
	// Char, the label and a space when nil (no space with AfterContinue,
	// and no Char for a continued match).
	Insert func(s Suggestion, d InsertDetails) string
	// After is what follows a suggestion chosen; AfterCompose by default.
	After After
}

// Selection is a suggestion chosen, reported to OnSelect.
type Selection struct {
	// Trigger is the Char of the trigger the suggestion is of.
	Trigger    string
	Value      string
	Suggestion Suggestion
	// Query is the text typed after the trigger.
	Query string
	// Args are a command's arguments by name.
	Args map[string]string
}

// Query is the text typed in a match, as OnQueryChange reports it.
type Query struct {
	// Trigger is the Char of the matched trigger; empty when no match is
	// open.
	Trigger string
	Text    string
	// Argument is the name of the command's argument being typed; empty
	// for the trigger's own query.
	Argument string
}

// DefaultShortcut reopens a dismissed match.
const DefaultShortcut = "ctrl+space"

// CountAnnounceDelay is how long the number of suggestions has to stay the
// same before it is announced.
const CountAnnounceDelay = 500 * time.Millisecond

// Root is a trigger menu over a text field. Its View is the element holding
// the parts; View.Label names the field for agents and assistive
// technology, and View.Disabled disables every part.
type Root struct {
	View     core.View
	Triggers []Trigger
	// Value makes the field's text controlled; OnValueChange must store
	// accepted text. Inside a tokeninput.Root the text is the token
	// input's draft.
	Value func() string
	// DefaultValue is the initial text when Value is nil.
	DefaultValue string
	// OnValueChange runs before each change of the text; Details.Cancel
	// keeps it.
	OnValueChange func(text string, details *primitive.Details)
	// Controller, when set, reads and drives the menu from outside.
	Controller *Controller
	// Name is what an enclosing form.Root submits the text under; empty
	// takes the enclosing field.Root's Name.
	Name string
	// ReadOnly makes the field read-only: no match opens.
	ReadOnly func() bool
	// OnOpenChange runs before the menu opens or closes; Details.Cancel
	// keeps it as it is.
	OnOpenChange func(open bool, details *primitive.Details)
	// OnQueryChange reports the query as it changes.
	OnQueryChange func(query Query, reason behavior.Reason)
	// OnSelect runs as a suggestion is chosen, once a command has its
	// required arguments, before the insertion; Details.Cancel skips the
	// insertion.
	OnSelect func(sel Selection, details *primitive.Details)
	// Resolve, when set, finishes a selection later, as creating the
	// thing a suggestion names: call done once, from any goroutine, with
	// the text to insert in place of the default one, "" to keep it, or
	// an error. Meanwhile the default text stands in the field, or inside
	// a tokeninput.Root a pending token, which an error removes.
	Resolve func(sel Selection, details *primitive.Details, done func(insert string, err error))
	// PendingAnnouncement is what screen readers hear once Resolve has
	// been pending for a second; "Loading" when empty.
	PendingAnnouncement string
	// OnSubmit runs for AfterSubmit with the text; without it the
	// enclosing form submits. Inside a tokeninput.Root the token input's
	// form submits.
	OnSubmit func(text string)
	// NoAutoHighlight highlights nothing until an arrow key does, so
	// Enter and Tab choose only then.
	NoAutoHighlight bool
	// Loop wraps the highlight from the last suggestion to the first.
	Loop bool
	// PageSize is how many suggestions Page Up and Page Down move; 10
	// when 0.
	PageSize int
	// Shortcut reopens a match Escape dismissed, with the caret in it;
	// DefaultShortcut when empty.
	Shortcut string
	// Dismissible, when set, decides whether Escape and a press outside
	// may close the menu; OnDismissAttempt hears those it refuses.
	Dismissible      func() bool
	OnDismissAttempt func(reason behavior.Reason)
	// Loading and Error report suggestions the app loads itself, as a
	// trigger's Load does its own.
	Loading func() bool
	Error   func() error
	// Debounce is how long typing pauses before a Load runs;
	// behavior.DefaultAsyncDebounce when 0, none when negative.
	Debounce time.Duration
	// CountMessage is what screen readers hear as the number of
	// suggestions changes while the menu is open; English ("3 results")
	// when nil. NoCountAnnouncement says nothing.
	CountMessage        func(count int) string
	NoCountAnnouncement bool
}

var rootKey = core.NewKey[*root]("nsgo-ui/triggermenu.root", nil)

// command is a command whose arguments are being typed: its text from
// start to base, then the arguments to the caret.
type command struct {
	trigger int
	match   Match
	item    Suggestion
	// start and base are UTF-16 offsets: where the command's text starts
	// and where its arguments do; text is the command's text between.
	start, base int
	text        string
	// dismissed is the start of the argument whose list Escape closed, or
	// -1.
	dismissed int
}

// context is what the list shows: a trigger's suggestions for the match's
// query, or a command argument's for the text typed of it.
type context struct {
	ok    bool
	match Match
	// arg is the index of the argument, or -1.
	arg      int
	argStart int
	query    string
	// src identifies where the suggestions come from.
	src string
}

func (c context) equal(o context) bool { return c == o }

// loaded is a suggestion a Load returned for src.
type loaded struct {
	src string
	s   Suggestion
}

// record is a choice Mod+Z undoes.
type record struct {
	before      string
	beforeCaret int
	start       int
	after       string
	remove      func() bool
	token       bool
}

type root struct {
	cx   *core.Scope
	opts Root
	comp *primitive.Component
	host *tokeninput.Host

	text      *primitive.State[string]
	open      *primitive.State[bool]
	caret     *core.Signal[int]
	collapsed *core.Signal[bool]
	focused   *core.Signal[bool]
	composing *core.Signal[bool]
	bounds    *core.Signal[core.Bounds]
	armed     *core.Signal[int]
	cmd       *core.Signal[*command]
	cont      *core.Signal[continued]
	undo      *core.Signal[*record]
	hasEmpty  *core.Signal[bool]
	// dismissed is the start of the match Escape dismissed, or -1.
	dismissed int
	// composed reports an edit made while an input method composed, and
	// frozen is what the list showed as the composition started.
	composed bool
	frozen   context
	// last is the text as the menu last saw it, to tell the app's changes
	// from the user's.
	last  string
	cause behavior.Reason

	ctx     *core.Memo[context]
	rows    *core.Memo[[]behavior.ListRow[string]]
	lb      *behavior.Listbox[string]
	async   *behavior.AsyncOptions[loaded]
	loaders sync.Map
	dismiss *behavior.Dismiss
	resolve *primitive.Action
	job     *resolveJob

	rootRef, inputRef, panelRef *core.Ref
	refs                        map[string][]*core.Ref
	// itemHooks are the OnSelect of the mounted Item parts.
	itemHooks map[string]func(*primitive.Details)
}

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("triggermenu: " + part + " must be inside a triggermenu.Root")
	}
	return r
}

// Render implements core.Node.
func (t Root) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "triggermenu",
		Label:     t.View.Label,
		LabelFunc: t.View.LabelFunc,
		Ref:       primitive.RefOr(t.View.Ref),
		Disabled:  t.View.Disabled,
		ReadOnly:  t.ReadOnly,
	})
	r := &root{
		cx:        cx,
		opts:      t,
		comp:      comp,
		host:      tokeninput.HostOf(cx),
		caret:     core.NewSignal(cx, 0),
		collapsed: core.NewSignal(cx, true),
		focused:   core.NewSignal(cx, false),
		composing: core.NewSignal(cx, false),
		bounds:    core.NewSignal(cx, core.Bounds{}),
		armed:     core.NewSignal(cx, -1),
		cmd:       core.NewSignalFunc[*command](cx, nil, func(a, b *command) bool { return a == b }),
		cont:      core.NewSignal(cx, continued{start: -1}),
		undo:      core.NewSignalFunc[*record](cx, nil, func(a, b *record) bool { return a == b }),
		hasEmpty:  core.NewSignal(cx, false),
		dismissed: -1,
		rootRef:   comp.Ref(),
		inputRef:  new(core.Ref),
		panelRef:  new(core.Ref),
		refs:      map[string][]*core.Ref{},
		itemHooks: map[string]func(*primitive.Details){},
	}
	r.text = primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    t.Value,
		Default:  t.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: t.OnValueChange,
	})
	r.open = primitive.NewState(cx, primitive.StateOptions[bool]{OnChange: t.OnOpenChange})
	r.last = r.getText()
	r.caret.Set(core.UTF16Len(r.last))
	r.resolve = primitive.NewAction(cx, primitive.ActionOptions{PendingAnnouncement: t.PendingAnnouncement, Run: r.runResolve})
	r.ctx = core.NewMemoFunc(cx, r.context, context.equal)
	r.async = behavior.NewAsyncOptions(cx, behavior.AsyncOptionsConfig[loaded]{
		Query:     r.loadQuery,
		Load:      r.load,
		Debounce:  t.Debounce,
		MinLength: 1,
	})
	r.rows = core.NewMemoFunc(cx, r.match, func(a, b []behavior.ListRow[string]) bool {
		return slices.EqualFunc(a, b, func(x, y behavior.ListRow[string]) bool {
			return x.Kind == y.Kind && x.Key == y.Key && x.Label == y.Label && x.Group == y.Group &&
				x.Disabled == y.Disabled && slices.Equal(x.Matches, y.Matches)
		})
	})
	r.lb = behavior.NewListbox(cx, behavior.ListboxOptions[string]{
		Items:         r.listItems,
		Focus:         behavior.ListFocusVirtual,
		Loop:          t.Loop,
		PageSize:      t.PageSize,
		AutoHighlight: !t.NoAutoHighlight,
		Announce:      true,
		OnSelect: func(key string, reason behavior.Reason) {
			if reason == behavior.ReasonSelect {
				reason = behavior.ReasonItemPress
			}
			_ = r.choose(key, reason, false)
		},
		Reveal: r.reveal,
	})
	r.dismiss = behavior.NewDismiss(cx, behavior.DismissOptions{
		Open:             r.open.Get,
		Trigger:          r.rootRef,
		Panel:            r.panelRef,
		ReturnFocus:      func() *core.Ref { return r.ref() },
		NoCloseOnEscape:  true,
		Dismissible:      t.Dismissible,
		OnDismissAttempt: t.OnDismissAttempt,
		OnDismiss: func(reason behavior.Reason) {
			r.disarm(reason)
		},
	})
	if r.host == nil {
		primitive.RegisterState(comp, r.text, primitive.FormValue{Name: t.Name, Focus: func() { r.ref().Focus() }})
	}
	rootKey.Provide(cx, r)
	t.Controller.attach(cx, r)
	r.followText()
	r.followOpen()
	r.followQuery()
	r.announceCount()
	r.register()

	v := t.View
	v.Ref = r.rootRef
	v.Children = append(slices.Clip(v.Children), r.keys())
	return comp.Root(v)
}

// getText returns the field's text, the token input's draft inside one.
// Tracked.
func (r *root) getText() string {
	if r.host != nil {
		return r.host.Draft()
	}
	return r.text.Get()
}

func (r *root) peekText() string { return core.Untracked(r.cx, r.getText) }

// setText requests text for reason and reports whether it took.
func (r *root) setText(text string, reason behavior.Reason) bool {
	// The menu's own change is no change of the app's (followText).
	r.last = text
	if r.host != nil {
		r.host.SetDraft(text)
	} else {
		r.text.Set(text, reason)
	}
	r.last = r.peekText()
	return r.last == text
}

// blocked reports whether the field takes no menu: disabled or read-only.
func (r *root) blocked() bool {
	return core.Untracked(r.cx, r.comp.Disabled) || core.Untracked(r.cx, r.comp.ReadOnly)
}

// followText follows text the app set, as a draft it cleared on sending:
// the match the user typed ends with it.
func (r *root) followText() {
	r.cx.Effect(func() {
		t := r.getText()
		r.cx.Untrack(func() {
			if t == r.last || r.host != nil && r.host.Editing() {
				return
			}
			r.last = t
			r.dismissed = -1
			r.cmd.Set(nil)
			r.cont.Set(continued{start: -1})
			r.undo.Set(nil)
			r.caret.Set(min(r.caret.GetUntracked(), core.UTF16Len(t)))
			r.disarm(behavior.ReasonProgrammatic)
		})
	})
}

// edited follows the user's edit of the text from old to next.
func (r *root) edited(old, next string, reason behavior.Reason) {
	if next == old {
		return
	}
	_, _, caret := diff(old, next)
	r.dismissed = mapOffset(r.dismissed, old, next)
	if c := r.cont.GetUntracked(); c.start >= 0 {
		if c.start = mapEnd(c.start, old, next); c.start < 0 || caret < c.start {
			c = continued{start: -1}
		}
		r.cont.Set(c)
	}
	if c := r.cmd.GetUntracked(); c != nil {
		start, base := mapOffset(c.start, old, next), mapEnd(c.base, old, next)
		if start < 0 || base < 0 || slice(next, start, base) != c.text {
			r.cmd.Set(nil)
		} else if start != c.start || base != c.base {
			n := *c
			n.start, n.base = start, base
			r.cmd.Set(&n)
		}
	}
	if u := r.undo.GetUntracked(); u != nil && u.after != next {
		r.undo.Set(nil)
	}
	r.collapsed.Set(true)
	r.caret.Set(caret)
	if r.composing.GetUntracked() {
		// What an input method commits is typed as its composition ends.
		r.composed = true
		return
	}
	r.evaluate(true, reason)
}

// compose follows an input method's composition: an edit made while it
// lasted is typed once it ends.
func (r *root) compose(c core.Composition) {
	if c.Composing && !r.composing.GetUntracked() {
		r.frozen = r.ctx.GetUntracked()
	}
	r.composing.Set(c.Composing)
	if !c.Composing && r.composed {
		r.composed = false
		r.evaluate(true, behavior.ReasonInputChange)
	}
}

// moved follows the caret or the selection moving to sel.
func (r *root) moved(sel core.TextRange) {
	if r.composing.GetUntracked() {
		// The marked text moves the selection; the menu waits for the
		// composition's end.
		return
	}
	if sel.End > core.UTF16Len(r.last) {
		// Platforms may report the selection of an edit, or of the marked
		// text an input method starts, before the edit's text: the edit
		// places the caret.
		return
	}
	r.collapsed.Set(sel.Start == sel.End)
	if r.caret.GetUntracked() == sel.End {
		if sel.Start != sel.End {
			r.disarm(ReasonCaretMove)
		}
		return
	}
	r.caret.Set(sel.End)
	if c := r.cmd.GetUntracked(); c != nil && sel.End < c.base {
		r.cmd.Set(nil)
	}
	if c := r.cont.GetUntracked(); c.start >= 0 && sel.End < c.start {
		r.cont.Set(continued{start: -1})
	}
	r.evaluate(false, ReasonCaretMove)
}

// evaluate arms or disarms the match at the caret after an edit (typed)
// or a caret move.
func (r *root) evaluate(typed bool, reason behavior.Reason) {
	if r.blocked() || !r.collapsed.GetUntracked() {
		r.disarm(reason)
		return
	}
	m, ok := r.find()
	armed := r.armed.GetUntracked()
	switch {
	case !ok:
		r.disarm(reason)
	case m.Start == r.dismissed:
		r.disarm(reason)
	case typed:
		r.dismissed = -1
		r.arm(m.Start, reason)
	case armed != m.Start:
		r.disarm(reason)
	}
}

func (r *root) find() (Match, bool) {
	if r.cmd.GetUntracked() != nil {
		return Match{}, false
	}
	return find(r.opts.Triggers, r.last, r.caret.GetUntracked(), r.cont.GetUntracked())
}

func (r *root) arm(start int, reason behavior.Reason) {
	r.cause = reason
	r.armed.Set(start)
	// Open now rather than as followOpen runs, which a batch delays, so
	// the change is the step's (an agent's open takes at once).
	if !r.open.Peek() && core.Untracked(r.cx, r.wantOpen) {
		r.open.Set(true, reason)
	}
}

func (r *root) disarm(reason behavior.Reason) {
	if r.armed.GetUntracked() < 0 && !r.open.Peek() {
		return
	}
	r.cause = reason
	r.armed.Set(-1)
	if r.open.Peek() {
		r.open.Set(false, reason)
	}
}

// dismissMatch closes the menu for Escape: the match stays closed while
// it lasts; a command's argument list stays closed while it is typed.
func (r *root) dismissMatch() {
	if c := r.cmd.GetUntracked(); c != nil {
		ctx := r.ctx.GetUntracked()
		if ctx.ok && ctx.arg >= 0 && r.open.Peek() {
			n := *c
			n.dismissed = ctx.argStart
			r.cmd.Set(&n)
			return
		}
		r.cmd.Set(nil)
		r.disarm(behavior.ReasonEscapeKey)
		return
	}
	if a := r.armed.GetUntracked(); a >= 0 {
		r.dismissed = a
	}
	r.cont.Set(continued{start: -1})
	r.disarm(behavior.ReasonEscapeKey)
}

// reopen opens the match the caret is in for the Shortcut, dismissed or
// not, and reports whether there was one.
func (r *root) reopen() bool {
	if c := r.cmd.GetUntracked(); c != nil {
		if c.dismissed < 0 {
			return false
		}
		n := *c
		n.dismissed = -1
		r.cause = ReasonShortcut
		r.cmd.Set(&n)
		return true
	}
	if r.blocked() || !r.collapsed.GetUntracked() {
		return false
	}
	m, ok := find(r.opts.Triggers, r.last, r.caret.GetUntracked(), r.cont.GetUntracked())
	if !ok {
		return false
	}
	r.dismissed = -1
	r.arm(m.Start, ReasonShortcut)
	return true
}

// context returns what the list shows. Tracked.
func (r *root) context() context {
	if r.composing.Get() && r.frozen.ok {
		// The list stays as it was while an input method composes.
		return r.frozen
	}
	text, caret := r.getText(), r.caret.Get()
	if !r.focused.Get() || !r.collapsed.Get() || caret > core.UTF16Len(text) {
		return context{arg: -1}
	}
	if c := r.cmd.Get(); c != nil {
		if caret < c.base || c.base > core.UTF16Len(text) {
			return context{arg: -1}
		}
		idx, start, partial := args(text, c.base, caret)
		if idx >= len(c.item.Args) || c.dismissed == start {
			return context{arg: -1}
		}
		a := c.item.Args[idx]
		if a.Items == nil && a.Load == nil {
			return context{arg: -1}
		}
		return context{ok: true, match: c.match, arg: idx, argStart: start, query: partial,
			src: fmt.Sprintf("a%d/%s/%d", c.trigger, c.item.Value, idx)}
	}
	armed := r.armed.Get()
	if armed < 0 {
		return context{arg: -1}
	}
	m, ok := find(r.opts.Triggers, text, caret, r.cont.Get())
	if !ok || m.Start != armed {
		return context{arg: -1}
	}
	return context{ok: true, match: m, arg: -1, query: m.Query, src: fmt.Sprintf("t%d", m.Trigger)}
}

// args parses a command's arguments typed from base to caret: the index
// of the one at the caret, where it starts and the text typed of it.
func args(text string, base, caret int) (idx, start int, partial string) {
	typed := slice(text, base, caret)
	start = base
	for {
		i := strings.IndexByte(typed, ' ')
		if i < 0 {
			return idx, start, typed
		}
		start += core.UTF16Len(typed[:i+1])
		typed = typed[i+1:]
		idx++
	}
}

// values returns a command's arguments typed from base to caret by name.
func (c *command) values(text string, caret int) map[string]string {
	out := map[string]string{}
	fields := strings.Split(slice(text, c.base, caret), " ")
	for i, a := range c.item.Args {
		if i < len(fields) && fields[i] != "" {
			out[a.Name] = fields[i]
		}
	}
	return out
}

// source returns the suggestions ctx lists before filtering, and whether
// they load.
func (r *root) source(ctx context) ([]Suggestion, bool) {
	if ctx.arg >= 0 {
		c := r.cmd.Get()
		if c == nil || ctx.arg >= len(c.item.Args) {
			return nil, false
		}
		a := c.item.Args[ctx.arg]
		if a.Load != nil {
			return nil, true
		}
		out := make([]Suggestion, len(a.Items))
		for i, it := range a.Items {
			out[i] = Suggestion{Value: it}
		}
		return out, false
	}
	t := r.opts.Triggers[ctx.match.Trigger]
	switch {
	case t.Load != nil:
		return nil, true
	case t.ItemsFunc != nil:
		return t.ItemsFunc(), false
	}
	return t.Items, false
}

// filter returns the filter of ctx's suggestions.
func (r *root) filter(ctx context) (behavior.FilterMode, func(Suggestion, string) bool) {
	t := r.opts.Triggers[ctx.match.Trigger]
	if ctx.arg >= 0 {
		return t.Filter, nil
	}
	return t.Filter, t.FilterFunc
}

// suggestions returns what ctx lists, filtered. Tracked.
func (r *root) suggestions(ctx context) []Suggestion {
	src, loads := r.source(ctx)
	if loads {
		var out []Suggestion
		for _, l := range r.async.Items() {
			if l.src == ctx.src {
				out = append(out, l.s)
			}
		}
		return out
	}
	return src
}

// match returns the rows the list shows: suggestions and the headings of
// their groups.
func (r *root) match() []behavior.ListRow[string] {
	ctx := r.ctx.Get()
	if !ctx.ok {
		return nil
	}
	list := r.suggestions(ctx)
	_, loads := r.source(ctx)
	mode, fn := r.filter(ctx)
	items := make([]behavior.ListItem[string], 0, len(list))
	for _, s := range list {
		if fn != nil && ctx.query != "" && !fn(s, ctx.query) {
			continue
		}
		items = append(items, behavior.ListItem[string]{Key: s.Value, Label: s.label(), Keywords: s.Keywords, Group: s.Group, Disabled: s.Disabled})
	}
	if loads || fn != nil || strings.TrimSpace(ctx.query) == "" {
		rows := behavior.ListRows(items, "", mode, nil)
		if ctx.query != "" {
			for i := range rows {
				if rows[i].Kind == behavior.ListRowOption {
					rows[i].Matches = behavior.MatchRanges(ctx.query, rows[i].Label, mode)
				}
			}
		}
		return rows
	}
	return behavior.ListRows(items, ctx.query, mode, nil)
}

// suggestion returns the suggestion of key the list shows. Tracked.
func (r *root) suggestion(key string) (Suggestion, bool) {
	ctx := r.ctx.Get()
	if !ctx.ok {
		return Suggestion{}, false
	}
	for _, s := range r.suggestions(ctx) {
		if s.Value == key {
			return s, true
		}
	}
	return Suggestion{}, false
}

func (r *root) listItems() []behavior.ListItem[string] {
	var out []behavior.ListItem[string]
	for _, row := range r.rows.Get() {
		if row.Kind == behavior.ListRowOption {
			out = append(out, behavior.ListItem[string]{Key: row.Key, Label: row.Label, Disabled: row.Disabled, Group: row.Group})
		}
	}
	return out
}

// count is the number of suggestions shown. Tracked.
func (r *root) count() int {
	n := 0
	for _, row := range r.rows.Get() {
		if row.Kind == behavior.ListRowOption {
			n++
		}
	}
	return n
}

// loading reports suggestions loading. Tracked.
func (r *root) loading() bool {
	if r.opts.Loading != nil && r.opts.Loading() {
		return true
	}
	ctx := r.ctx.Get()
	if !ctx.ok {
		return false
	}
	_, loads := r.source(ctx)
	return loads && r.async.Loading()
}

// loadError returns the error suggestions failed to load with. Tracked.
func (r *root) loadError() error {
	if r.opts.Error != nil {
		if err := r.opts.Error(); err != nil {
			return err
		}
	}
	ctx := r.ctx.Get()
	if !ctx.ok {
		return nil
	}
	if _, loads := r.source(ctx); loads {
		return r.async.Err()
	}
	return nil
}

// loadQuery is the query the AsyncOptions loads for: the source and the
// text, or nothing while the list's suggestions do not load.
func (r *root) loadQuery() string {
	ctx := r.ctx.Get()
	if !ctx.ok {
		return ""
	}
	if ctx.arg >= 0 {
		c := r.cmd.Get()
		if c == nil || ctx.arg >= len(c.item.Args) || c.item.Args[ctx.arg].Load == nil {
			return ""
		}
		l := c.item.Args[ctx.arg].Load
		r.loaders.Store(ctx.src, behavior.AsyncLoad[Suggestion](func(cx stdcontext.Context, q string, page int) ([]Suggestion, bool, error) {
			items, more, err := l(cx, q, page)
			out := make([]Suggestion, len(items))
			for i, it := range items {
				out[i] = Suggestion{Value: it}
			}
			return out, more, err
		}))
	} else {
		t := r.opts.Triggers[ctx.match.Trigger]
		if t.Load == nil {
			return ""
		}
		r.loaders.Store(ctx.src, t.Load)
	}
	return ctx.src + "\x00" + ctx.query
}

// load runs the loader of the source q names.
func (r *root) load(cx stdcontext.Context, q string, page int) ([]loaded, bool, error) {
	src, query, ok := strings.Cut(q, "\x00")
	if !ok {
		return nil, false, nil
	}
	l, ok := r.loaders.Load(src)
	if !ok {
		return nil, false, nil
	}
	items, more, err := l.(behavior.AsyncLoad[Suggestion])(cx, query, page)
	out := make([]loaded, len(items))
	for i, s := range items {
		out[i] = loaded{src: src, s: s}
	}
	return out, more, err
}

// wantOpen reports whether the menu should show: a match or an argument
// with suggestions to show, loading, or an Empty to show. Tracked.
func (r *root) wantOpen() bool {
	if !r.ctx.Get().ok {
		return false
	}
	return r.count() > 0 || r.loading() || r.hasEmpty.Get()
}

// followOpen opens and closes the menu as what it shows comes and goes.
func (r *root) followOpen() {
	r.cx.Effect(func() {
		want := r.wantOpen()
		r.cx.Untrack(func() {
			if want == r.open.Peek() {
				return
			}
			reason := r.cause
			if reason == 0 {
				reason = behavior.ReasonInputChange
			}
			r.open.Set(want, reason)
		})
	})
	r.cx.Effect(func() {
		open := r.open.Get()
		typing := r.cmd.Get() != nil
		r.cx.Untrack(func() {
			if r.host != nil {
				r.host.SetMenuOpen(open || typing)
			}
			if !open {
				r.lb.ClearHighlight(behavior.ReasonProgrammatic)
			}
		})
	})
}

// followQuery reports the query to OnQueryChange as it changes.
func (r *root) followQuery() {
	if r.opts.OnQueryChange == nil {
		return
	}
	var last Query
	r.cx.Effect(func() {
		q := r.query()
		r.cx.Untrack(func() {
			if q == last {
				return
			}
			last = q
			reason := r.cause
			if reason == 0 {
				reason = behavior.ReasonInputChange
			}
			r.opts.OnQueryChange(q, reason)
		})
	})
}

// query returns the query of the open match. Tracked.
func (r *root) query() Query {
	ctx := r.ctx.Get()
	if !ctx.ok && r.cmd.Get() == nil {
		return Query{}
	}
	if c := r.cmd.Get(); c != nil {
		idx, _, partial := args(r.getText(), c.base, max(r.caret.Get(), c.base))
		q := Query{Trigger: c.match.Char, Text: partial}
		if idx < len(c.item.Args) {
			q.Argument = c.item.Args[idx].Name
		}
		return q
	}
	return Query{Trigger: ctx.match.Char, Text: ctx.query}
}

// announceCount tells screen readers the number of suggestions once it has
// stayed the same for CountAnnounceDelay while the menu is open.
func (r *root) announceCount() {
	if r.opts.NoCountAnnouncement {
		return
	}
	var stop func() bool
	said := -1
	r.cx.Effect(func() {
		n := r.count()
		open := r.open.Get()
		loading := r.loading()
		r.cx.Untrack(func() {
			if stop != nil {
				stop()
				stop = nil
			}
			if !open {
				said = -1
				return
			}
			if loading || n == said {
				return
			}
			stop = r.cx.AfterFunc(CountAnnounceDelay, func() {
				stop = nil
				said = n
				behavior.Announce(r.cx, r.countMessage(n), behavior.Polite)
			})
		})
	})
}

func (r *root) countMessage(n int) string {
	if r.opts.CountMessage != nil {
		return r.opts.CountMessage(n)
	}
	switch n {
	case 0:
		return "No results"
	case 1:
		return "1 result"
	}
	return fmt.Sprintf("%d results", n)
}

// reveal brings Listbox row index into view.
func (r *root) reveal(index int) {
	rows := r.lb.Rows()
	if index < 0 || index >= len(rows) {
		return
	}
	if refs := r.refs[rows[index].Key]; len(refs) > 0 {
		refs[len(refs)-1].Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest})
	}
}

// keys binds the keys of the field while it has the focus and no input
// method composes.
func (r *root) keys() core.Node {
	return core.Show{
		When: func() bool { return r.focused.Get() && !r.composing.Get() && !r.comp.Disabled() },
		Then: func(cx *core.Scope) core.Node {
			bind := func(cx *core.Scope, key string, repeat bool, fn func()) {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: repeat}, primitive.KeyHandler(cx, fn))
			}
			shortcut := r.opts.Shortcut
			if shortcut == "" {
				shortcut = DefaultShortcut
			}
			bind(cx, shortcut, false, func() { r.reopen() })
			highlighted := func() bool { _, ok := r.lb.Highlighted(); return ok }
			return core.Group{
				core.Show{
					When: r.open.Get,
					Then: func(cx *core.Scope) core.Node {
						bind(cx, "down", true, func() { r.lb.Move(behavior.StepNext) })
						bind(cx, "up", true, func() { r.lb.Move(behavior.StepPrevious) })
						bind(cx, "pagedown", true, func() { r.lb.MovePage(1) })
						bind(cx, "pageup", true, func() { r.lb.MovePage(-1) })
						return nil
					},
				},
				core.Show{
					When: func() bool { return r.open.Get() && highlighted() || r.cmd.Get() != nil },
					Then: func(cx *core.Scope) core.Node {
						bind(cx, "enter", false, func() { r.enter() })
						return nil
					},
				},
				core.Show{
					When: func() bool { return r.open.Get() && highlighted() || r.canTakeArg() },
					Then: func(cx *core.Scope) core.Node {
						bind(cx, "tab", false, func() { r.tab() })
						return nil
					},
				},
				core.Show{
					When: func() bool { return r.open.Get() || r.cmd.Get() != nil },
					Then: func(cx *core.Scope) core.Node {
						bind(cx, "escape", false, r.dismissMatch)
						return nil
					},
				},
				core.Show{
					When: func() bool { u := r.undo.Get(); return u != nil && u.after == r.getText() },
					Then: func(cx *core.Scope) core.Node {
						bind(cx, "mod+z", false, func() { r.undoChoice() })
						return nil
					},
				},
			}
		},
	}
}

// canTakeArg reports whether Tab takes the text typed of a command's
// argument as its value. Tracked.
func (r *root) canTakeArg() bool {
	c := r.cmd.Get()
	if c == nil {
		return false
	}
	idx, _, partial := args(r.getText(), c.base, max(r.caret.Get(), c.base))
	return idx < len(c.item.Args) && partial != "" && c.allows(idx, partial)
}

// allows reports whether value may be argument idx.
func (c *command) allows(idx int, value string) bool {
	a := c.item.Args[idx]
	if a.AllowCustomValue || a.Items == nil {
		return true
	}
	return slices.Contains(a.Items, value)
}

// enter chooses the highlighted suggestion, or finishes the command whose
// arguments are typed.
func (r *root) enter() {
	if k, ok := r.highlighted(); ok && r.open.Peek() {
		_ = r.choose(k, behavior.ReasonSelect, false)
		return
	}
	if r.cmd.GetUntracked() != nil {
		r.cx.Run(func() { _ = r.finish(behavior.ReasonSelect, false) })
	}
}

// tab chooses the highlighted suggestion, or takes the text typed of an
// argument, without submitting.
func (r *root) tab() {
	if k, ok := r.highlighted(); ok && r.open.Peek() {
		_ = r.choose(k, behavior.ReasonSelect, true)
		return
	}
	c := r.cmd.GetUntracked()
	if c == nil {
		return
	}
	text := r.peekText()
	idx, start, partial := args(text, c.base, r.caret.GetUntracked())
	if idx < len(c.item.Args) && partial != "" && c.allows(idx, partial) {
		r.takeArg(start, partial, behavior.ReasonSelect)
	}
}

func (r *root) highlighted() (string, bool) {
	var (
		k  string
		ok bool
	)
	r.cx.Untrack(func() { k, ok = r.lb.Highlighted() })
	return k, ok
}

// choose chooses the suggestion key the list shows, for reason; tab keeps
// it from submitting.
func (r *root) choose(key string, reason behavior.Reason, tab bool) (err error) {
	// The Root owns what the choice starts (Resolve's action, timers of
	// the app's callbacks), not the key binding or row that chose it,
	// which go as the menu closes.
	r.cx.Run(func() { err = r.chooseNow(key, reason, tab) })
	return err
}

func (r *root) chooseNow(key string, reason behavior.Reason, tab bool) error {
	if r.blocked() {
		return fmt.Errorf("%s %q is disabled or read-only", r.comp.Kind(), r.comp.Label())
	}
	ctx := r.ctx.GetUntracked()
	if !ctx.ok {
		return fmt.Errorf("%s %q has no open match", r.comp.Kind(), r.comp.Label())
	}
	s, ok := core.Untracked(r.cx, func() Suggestion { s, _ := r.suggestion(key); return s }), false
	for _, row := range core.Untracked(r.cx, r.rows.Get) {
		if row.Kind == behavior.ListRowOption && row.Key == key {
			ok = !row.Disabled
		}
	}
	if !ok {
		return fmt.Errorf("%s %q shows no suggestion %q", r.comp.Kind(), r.comp.Label(), key)
	}
	if ctx.arg >= 0 {
		c := r.cmd.GetUntracked()
		r.takeArg(ctx.argStart, s.label(), reason)
		if !tab {
			if idx, _, _ := args(r.peekText(), c.base, r.caret.GetUntracked()); idx >= len(c.item.Args) || !c.needs(idx) {
				return r.finish(reason, false)
			}
		}
		return nil
	}
	return r.pick(ctx.match, s, reason, tab, nil)
}

// needs reports whether an argument from idx on is required.
func (c *command) needs(idx int) bool {
	for _, a := range c.item.Args[idx:] {
		if a.Required {
			return true
		}
	}
	return false
}

// pick chooses suggestion s of match m for reason: a command starts
// taking its arguments; anything else runs OnSelect and is inserted.
func (r *root) pick(m Match, s Suggestion, reason behavior.Reason, tab bool, values []string) error {
	t := r.opts.Triggers[m.Trigger]
	if len(s.Args) > 0 {
		text := s.label() + " "
		if !m.Continued {
			text = t.Char + text
		}
		before := r.peekText()
		if !r.replace(m.Start, m.End, text, reason) {
			return primitive.ErrCanceled
		}
		r.undo.Set(&record{before: before, beforeCaret: m.End, start: m.Start, after: r.last})
		r.cont.Set(continued{start: -1})
		c := &command{trigger: m.Trigger, match: m, item: s, start: m.Start, base: m.Start + core.UTF16Len(text), text: text, dismissed: -1}
		r.cmd.Set(c)
		r.disarm(reason)
		if values == nil {
			return nil
		}
		for _, v := range values {
			idx, start, _ := args(r.peekText(), c.base, r.caret.GetUntracked())
			if idx >= len(s.Args) {
				return fmt.Errorf("the command %q takes %d arguments", s.label(), len(s.Args))
			}
			if !c.allows(idx, v) {
				return fmt.Errorf("%q is not a value of the argument %q", v, s.Args[idx].Name)
			}
			r.takeArg(start, v, reason)
		}
		return r.finish(reason, true)
	}
	sel := Selection{Trigger: m.Char, Value: s.Value, Suggestion: s, Query: m.Query}
	after := s.After
	if after == AfterDefault {
		after = t.After
	}
	if after == AfterDefault {
		after = AfterCompose
	}
	if tab && after == AfterSubmit {
		after = AfterCompose
	}
	d := primitive.NewDetails(r.cx, reason)
	if hook := r.itemHooks[s.Value]; hook != nil {
		hook(d)
	}
	if !d.Canceled() && r.opts.OnSelect != nil {
		r.opts.OnSelect(sel, d)
	}
	if d.Canceled() {
		r.dismissed = m.Start
		r.disarm(reason)
		return nil
	}
	text := r.insertText(t, m, s, InsertDetails{Match: m}, after)
	return r.insert(m.Start, m.End, text, sel, after, m.Trigger, reason)
}

// insertText returns what replaces match m for s.
func (r *root) insertText(t Trigger, m Match, s Suggestion, d InsertDetails, after After) string {
	if t.Insert != nil {
		return t.Insert(s, d)
	}
	text := s.label()
	if !m.Continued {
		text = t.Char + text
	}
	if after != AfterContinue {
		text += " "
	}
	return text
}

// insert replaces from to to with text for sel, then does after.
func (r *root) insert(from, to int, text string, sel Selection, after After, trigger int, reason behavior.Reason) error {
	before := r.peekText()
	rec := &record{before: before, beforeCaret: to, start: from}
	if r.host != nil && after != AfterContinue {
		pre, post := slice(before, 0, from), slice(before, to, core.UTF16Len(before))
		if pre == "" || strings.HasSuffix(pre, " ") {
			post = strings.TrimLeft(post, " ")
		}
		remaining := pre + post
		token := strings.TrimSpace(text)
		if r.opts.Resolve != nil {
			remove, err := r.host.InsertPending(token, func(d *primitive.Details, done func(string, error)) {
				r.opts.Resolve(sel, d, func(ins string, err error) {
					if strings.TrimSpace(ins) == "" {
						ins = token
					}
					done(ins, err)
				})
			}, reason)
			if err != nil {
				return err
			}
			rec.remove = remove
		} else if err := r.host.Insert(token, reason); err != nil {
			return err
		}
		rec.token = true
		r.host.SetDraft(remaining)
		r.last = r.peekText()
		caret := min(from, core.UTF16Len(r.last))
		r.caret.Set(caret)
		r.ref().SetSelection(caret, caret)
	} else {
		if !r.replace(from, to, text, reason) {
			return primitive.ErrCanceled
		}
		if r.opts.Resolve != nil {
			r.startResolve(sel, from, text, reason)
		}
	}
	rec.after = r.last
	r.undo.Set(rec)
	end := from + core.UTF16Len(text)
	switch after {
	case AfterContinue:
		r.cont.Set(continued{trigger: trigger, start: end})
		r.dismissed = -1
		r.arm(end, reason)
		return nil
	case AfterSubmit:
		r.dismissed = from
		r.cont.Set(continued{start: -1})
		r.disarm(reason)
		r.submit()
		return nil
	}
	r.dismissed = from
	if rec.token {
		// The trigger went with the token.
		r.dismissed = -1
	}
	r.cont.Set(continued{start: -1})
	r.disarm(reason)
	return nil
}

// replace replaces the text from to to with s for reason and puts the
// caret after it.
func (r *root) replace(from, to int, s string, reason behavior.Reason) bool {
	text := r.peekText()
	if from < 0 || to < from || to > core.UTF16Len(text) {
		return false
	}
	if !r.setText(splice(text, from, to, s), reason) {
		return false
	}
	caret := from + core.UTF16Len(s)
	r.caret.Set(caret)
	r.collapsed.Set(true)
	r.ref().SetSelection(caret, caret)
	return true
}

// resolveJob is the selection Resolve runs for.
type resolveJob struct {
	sel      Selection
	mu       sync.Mutex
	resolved string
}

// startResolve runs Resolve for sel, whose default text was inserted at
// from: the text it returns replaces it while it is still there. A
// selection made while another resolves keeps its default text.
func (r *root) startResolve(sel Selection, from int, text string, reason behavior.Reason) {
	job := &resolveJob{sel: sel}
	r.job = job
	r.resolve.Start(reason, func(d *primitive.Details, err error) {
		job.mu.Lock()
		ins := job.resolved
		job.mu.Unlock()
		if err != nil || d.Canceled() || ins == "" || ins == text {
			return
		}
		cur := r.peekText()
		to := from + core.UTF16Len(text)
		if to > core.UTF16Len(cur) || slice(cur, from, to) != text {
			return
		}
		caret := r.caret.GetUntracked()
		if r.setText(splice(cur, from, to, ins), d.Reason) && caret >= to {
			caret += core.UTF16Len(ins) - core.UTF16Len(text)
			r.caret.Set(caret)
			r.ref().SetSelection(caret, caret)
		}
	})
}

// runResolve is the resolve action: Resolve for the job startResolve set.
func (r *root) runResolve(d *primitive.Details, done func(error)) {
	job := r.job
	r.opts.Resolve(job.sel, d, func(ins string, err error) {
		job.mu.Lock()
		job.resolved = ins
		job.mu.Unlock()
		done(err)
	})
}

// takeArg puts value as the argument of c starting at start, up to the
// caret, followed by a space.
func (r *root) takeArg(start int, value string, reason behavior.Reason) {
	caret := max(r.caret.GetUntracked(), start)
	text := r.peekText()
	end := caret
	// The rest of the argument after the caret goes too.
	rest := slice(text, caret, core.UTF16Len(text))
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		end += core.UTF16Len(rest[:i])
	} else {
		end = core.UTF16Len(text)
	}
	if r.replace(start, end, value+" ", reason) {
		r.undo.Set(nil)
	}
}

// finish runs a command whose arguments are typed: OnSelect with them,
// then the trigger's Insert in place of the command's text, then After.
// It refuses one whose required arguments are missing, or with a value an
// argument does not allow.
func (r *root) finish(reason behavior.Reason, tab bool) error {
	c := r.cmd.GetUntracked()
	if c == nil {
		return fmt.Errorf("%s %q types no command", r.comp.Kind(), r.comp.Label())
	}
	text := r.peekText()
	caret := r.caret.GetUntracked()
	end := core.UTF16Len(text)
	if caret < end {
		rest := slice(text, caret, end)
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			end = caret + core.UTF16Len(rest[:i])
		}
	}
	vals := c.values(text, end)
	for i, a := range c.item.Args {
		v, ok := vals[a.Name]
		switch {
		case !ok && a.Required:
			return fmt.Errorf("the command %q needs the argument %q", c.item.label(), a.Name)
		case ok && !c.allows(i, v):
			return fmt.Errorf("%q is not a value of the argument %q", v, a.Name)
		}
	}
	t := r.opts.Triggers[c.trigger]
	sel := Selection{Trigger: c.match.Char, Value: c.item.Value, Suggestion: c.item, Query: c.match.Query, Args: vals}
	after := c.item.After
	if after == AfterDefault {
		after = t.After
	}
	if after == AfterDefault || after == AfterContinue || tab && after == AfterSubmit {
		after = AfterCompose
	}
	d := primitive.NewDetails(r.cx, reason)
	if hook := r.itemHooks[c.item.Value]; hook != nil {
		hook(d)
	}
	if !d.Canceled() && r.opts.OnSelect != nil {
		r.opts.OnSelect(sel, d)
	}
	r.cmd.Set(nil)
	if d.Canceled() {
		r.disarm(reason)
		return nil
	}
	cmdEnd := end
	ins := slice(text, c.start, cmdEnd)
	if t.Insert != nil {
		ins = t.Insert(c.item, InsertDetails{Match: c.match, Args: vals})
	} else if !strings.HasSuffix(ins, " ") {
		ins += " "
	}
	if r.host == nil && t.Insert == nil && r.opts.Resolve == nil {
		// The command's text stays as typed.
		if !strings.HasSuffix(slice(text, c.start, cmdEnd), " ") {
			r.replace(cmdEnd, cmdEnd, " ", reason)
		}
		r.dismissed = c.start
		r.disarm(reason)
		if after == AfterSubmit {
			r.submit()
		}
		return nil
	}
	return r.insert(c.start, cmdEnd, ins, sel, after, c.trigger, reason)
}

// submit submits the field for AfterSubmit.
func (r *root) submit() {
	if r.opts.OnSubmit != nil {
		r.opts.OnSubmit(r.peekText())
		return
	}
	if r.host != nil {
		r.host.Submit()
		return
	}
	primitive.ImplicitSubmit(r.cx)
}

// undoChoice puts back the text a choice replaced, the query with it, and
// opens the match again.
func (r *root) undoChoice() bool {
	u := r.undo.GetUntracked()
	if u == nil || u.after != r.peekText() {
		return false
	}
	r.undo.Set(nil)
	if u.token {
		if u.remove == nil || !u.remove() {
			r.host.Undo()
		}
	}
	r.cmd.Set(nil)
	r.cont.Set(continued{start: -1})
	if !r.setText(u.before, behavior.ReasonUndo) {
		return false
	}
	r.caret.Set(u.beforeCaret)
	r.collapsed.Set(true)
	r.ref().SetSelection(u.beforeCaret, u.beforeCaret)
	r.dismissed = -1
	if m, ok := r.find(); ok && m.Start == u.start {
		r.arm(m.Start, behavior.ReasonUndo)
	}
	return true
}

// close closes the menu without dismissing the match: typing opens it
// again.
func (r *root) close(reason behavior.Reason) bool {
	if !r.open.Peek() && r.cmd.GetUntracked() == nil {
		return false
	}
	r.cmd.Set(nil)
	r.disarm(reason)
	return !r.open.Peek()
}

// openTrigger opens trigger char at the caret, typing it unless the caret
// is in one of its matches already.
func (r *root) openTrigger(char string, reason behavior.Reason) error {
	if r.blocked() {
		return fmt.Errorf("%s %q is disabled or read-only", r.comp.Kind(), r.comp.Label())
	}
	idx := -1
	for i, t := range r.opts.Triggers {
		if char == "" || t.Char == char {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("%s %q has no trigger %q", r.comp.Kind(), r.comp.Label(), char)
	}
	if m, ok := r.find(); ok && m.Trigger == idx {
		r.dismissed = -1
		r.arm(m.Start, reason)
		return nil
	}
	t := r.opts.Triggers[idx]
	text := r.peekText()
	caret := min(r.caret.GetUntracked(), core.UTF16Len(text))
	ins := t.Char
	if before := slice(text, 0, caret); before != "" && !t.boundary(before) {
		if t.Boundary != BoundaryWord {
			return fmt.Errorf("the trigger %q cannot start here", t.Char)
		}
		ins = " " + ins
	}
	if !r.replace(caret, caret, ins, reason) {
		return primitive.ErrCanceled
	}
	r.cmd.Set(nil)
	r.dismissed = -1
	r.evaluate(true, reason)
	return nil
}

// insertAt replaces the open match with s, or inserts s at the caret.
func (r *root) insertAt(s string, reason behavior.Reason) error {
	if r.blocked() {
		return fmt.Errorf("%s %q is disabled or read-only", r.comp.Kind(), r.comp.Label())
	}
	from, to := r.caret.GetUntracked(), r.caret.GetUntracked()
	if ctx := r.ctx.GetUntracked(); ctx.ok && ctx.arg < 0 {
		from, to = ctx.match.Start, ctx.match.End
	}
	if !r.replace(from, to, s, reason) {
		return primitive.ErrCanceled
	}
	r.dismissed = from
	r.cont.Set(continued{start: -1})
	r.disarm(reason)
	return nil
}

func (r *root) register() {
	if r.host == nil {
		primitive.Expose(r.comp, "value", r.text)
	}
	primitive.Expose(r.comp, "open", r.open)
	r.comp.SetItems(func() []agent.Item {
		var out []agent.Item
		for _, row := range r.rows.Get() {
			if row.Kind == behavior.ListRowOption {
				out = append(out, agent.Item{Value: row.Key, Label: row.Label, Disabled: row.Disabled})
			}
		}
		return out
	})
	r.comp.SetState(func() map[string]any {
		st := map[string]any{}
		if q := r.query(); q.Trigger != "" {
			st["trigger"] = q.Trigger
			st["query"] = q.Text
			if q.Argument != "" {
				st["argument"] = q.Argument
			}
		}
		if r.loading() {
			st["loading"] = true
		}
		if err := r.loadError(); err != nil {
			st["error"] = err.Error()
		}
		return r.resolve.State(st)
	})
	if r.host == nil {
		r.comp.Action("setValue", func(args []any) (any, error) {
			want, err := primitive.ArgString(args, "setValue")
			if err != nil {
				return nil, err
			}
			if !r.text.Set(want, behavior.ReasonImperative) {
				if r.text.Peek() == want {
					return want, nil
				}
				if err := primitive.Blocked(r.comp, r.text, behavior.ReasonImperative); err != nil {
					return nil, err
				}
				return nil, primitive.ErrCanceled
			}
			return want, nil
		})
	}
	r.comp.Action("open", func(args []any) (any, error) {
		char := ""
		if len(args) > 0 {
			var err error
			if char, err = primitive.ArgString(args, "open"); err != nil {
				return nil, err
			}
		}
		r.focus()
		return nil, r.openTrigger(char, behavior.ReasonImperative)
	})
	r.comp.Action("close", func([]any) (any, error) {
		r.close(behavior.ReasonImperative)
		return nil, nil
	})
	r.comp.Action("select", func(args []any) (any, error) {
		list, err := primitive.ArgStrings(args, "select")
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, fmt.Errorf("select requires a suggestion")
		}
		return nil, r.agentSelect(list[0], list[1:])
	})
	r.comp.Action("insert", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "insert")
		if err != nil {
			return nil, err
		}
		return nil, r.insertAt(want, behavior.ReasonImperative)
	})
}

// focus gives the field the focus, as an agent acting on it does.
func (r *root) focus() {
	if !r.focused.GetUntracked() {
		r.focused.Set(true)
		r.ref().Focus()
	}
}

// agentSelect chooses the suggestion want (a value or a label) the list
// shows, with values for a command's arguments.
func (r *root) agentSelect(want string, values []string) error {
	ctx := r.ctx.GetUntracked()
	if !ctx.ok {
		return fmt.Errorf("%s %q has no open match", r.comp.Kind(), r.comp.Label())
	}
	items := core.Untracked(r.cx, r.comp.Items)
	i := primitive.FindItem(items, want)
	if i < 0 {
		return fmt.Errorf("%s %q shows no suggestion %q", r.comp.Kind(), r.comp.Label(), want)
	}
	key := items[i].Value
	if ctx.arg >= 0 {
		return r.choose(key, behavior.ReasonImperative, false)
	}
	s := core.Untracked(r.cx, func() Suggestion { s, _ := r.suggestion(key); return s })
	if items[i].Disabled {
		return fmt.Errorf("the suggestion %q is disabled", want)
	}
	if len(s.Args) == 0 && len(values) > 0 {
		return fmt.Errorf("the suggestion %q takes no arguments", want)
	}
	var err error
	r.cx.Run(func() { err = r.pick(ctx.match, s, behavior.ReasonImperative, false, values) })
	return err
}
